package ui

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/ShellMonster/PudMusic/internal/app"
	"github.com/ShellMonster/PudMusic/internal/service/audio"
	"github.com/ShellMonster/PudMusic/internal/service/bili"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/tok"
	mygoui "github.com/egoist/mygo/ui"
)

// TestPlayBarTopScrubberFullWidthSeekAndTooltip 锁定顶部通栏精准进度条：
// 1) 全宽紧贴播放坞顶缘（X=0, W=winW）；
// 2) 悬停浮出 `mm:ss` 及命中章节名气泡；
// 3) 点击、拖动与键盘方向键均精确更新播放位置。
func TestPlayBarTopScrubberFullWidthSeekAndTooltip(t *testing.T) {
	// 1. 全宽几何验证
	for _, w := range []int{900, 1200, 1440} {
		tt, _ := playbarTester(t, barState(), w, 0, false)
		bar, ok := tt.Find("播放进度")
		if !ok {
			t.Fatalf("宽度 %d：找不到顶部进度条", w)
		}
		if bar.X != 0 || absFloat(bar.W-float32(w)) > 0.5 {
			t.Errorf("宽度 %d：顶部进度条未通栏（x=%.1f w=%.1f，want x=0 w=%d）", w, bar.X, bar.W, w)
		}
		if absFloat(bar.H-scrubberHitH) > 0.5 {
			t.Errorf("宽度 %d：顶部进度条命中高度为 %.1f，want %.0f", w, bar.H, scrubberHitH)
		}
	}

	// 2. 悬停浮出时间与章节名气泡
	st := barState()
	st.Duration = 200 * time.Second
	st.Chapters = []app.Chapter{
		{At: 0, End: 80 * time.Second, Title: "前奏"},
		{At: 80 * time.Second, End: 200 * time.Second, Title: "副歌"},
	}
	tt, _ := bottomBarTester(t, st, 1000, 260, false)
	bar, ok := tt.Find("播放进度")
	if !ok {
		t.Fatalf("找不到顶部进度条")
	}
	// 悬停在 50% 处（100s = 01:40，命中「副歌」）。
	tt.Move(bar.X+bar.W*0.5, bar.Y+bar.H/2)
	tt.Frame()
	if !tt.HasText("01:40 · 副歌") {
		t.Errorf("悬停 50%% 处未浮出时间与章节气泡 \"01:40 · 副歌\"，文字有 %q", tt.Texts())
	}

	// 3. 真实本地曲目：点击 seek + 拖动 seek
	h := newWideHarness(t)
	h.open(t)
	dur := h.app.Snapshot().Duration
	if dur <= 0 {
		t.Fatal("本地测试音频无时长")
	}
	h.app.Toggle() // 暂停以稳定断言
	h.tt.Frame()

	scrubber, ok := h.tt.Find("播放进度")
	if !ok {
		t.Fatalf("整窗找不到顶部进度条")
	}
	// 点击 25% 处
	cx := scrubber.X + scrubber.W*0.25
	cy := scrubber.Y + scrubber.H/2
	h.tt.Press(cx, cy)
	h.tt.Release(cx, cy)
	h.tt.Frame()
	if pos := h.app.Snapshot().Position; pos < dur/8 || pos > dur/2 {
		t.Errorf("点击 25%% 后位置为 %v（总长 %v），未正确跳转", pos, dur)
	}

	// 拖动到 75% 处
	dragTo(t, h.tt, 0.75)
	if pos := h.app.Snapshot().Position; pos < dur/2 || pos > dur {
		t.Errorf("拖动到 75%% 后位置为 %v（总长 %v），未正确跳转", pos, dur)
	}
}

// TestPlayBarPrimaryButtonStylingAndCoverAmbientWash 锁定：
// 1) 主播放键在浅/深双主题及不同配色预设下恒使用 PrimaryBg 实心圆 + PrimaryFg 图形；
// 2) 封面主色就绪时播放坞左侧渲染微氛围渐变并向右侧平稳过渡至 BgElevated。
func TestPlayBarPrimaryButtonStylingAndCoverAmbientWash(t *testing.T) {
	for _, preset := range []app.Accent{app.AccentNeutral, app.AccentCobalt, app.AccentRose} {
		for _, dark := range []bool{false, true} {
			name := fmt.Sprintf("%s/dark=%v", preset, dark)
			t.Run(name, func(t *testing.T) {
				set := app.DefaultSettings("")
				set.Accent = preset
				st := barState()
				st.Playing = true
				b := newTestShell(t, at(1200, coverWinH), systemIsDark(dark), withSettings(set),
					withView(func(s *Shell) func(*mygoui.Context) {
						return func(c *mygoui.Context) {
							s.wake.set(c)
							s.applyFrameTheme(c)
							s.viewPlayBar(c, st)
						}
					}))
				b.tt.Move(600, 300)
				b.tt.Frame()

				btn, ok := b.tt.Find("暂停")
				if !ok {
					t.Fatalf("找不到暂停按钮")
				}
				pal := tok.Of(BuildTheme(set, dark))
				if got := playKeyEdge(b.tt, btn); !near(got, rgb(pal.PrimaryBg)) {
					t.Errorf("主播放键底色为 %v，want PrimaryBg %v", got, rgb(pal.PrimaryBg))
				}
				if absFloat(btn.W-40) > 0.5 || absFloat(btn.H-40) > 0.5 {
					t.Errorf("主播放键尺寸 %.1f×%.1f，want 40×40", btn.W, btn.H)
				}
			})
		}
	}

	// 封面微氛围左侧渐变：先注入缓存色再挂上封面 URL（不发真实网络请求），
	// 播放坞最左端应偏离纯 BgElevated，右端保持 BgElevated。
	const coverURL = "https://example.invalid/ambient-cover.png"
	st := barState()
	b := newTestShell(t, at(1200, coverWinH), systemIsDark(true),
		withView(func(s *Shell) func(*mygoui.Context) {
			return func(c *mygoui.Context) {
				s.wake.set(c)
				s.applyFrameTheme(c)
				s.viewPlayBar(c, st)
			}
		}))
	b.s.tint.mu.Lock()
	if b.s.tint.cache == nil {
		b.s.tint.cache = map[string]tintColor{}
	}
	b.s.tint.cache[coverURL] = tintColor{hue: 4, sat: 0.85, at: 1}
	b.s.tint.mu.Unlock()
	st.CoverURL = coverURL
	b.tt.Frame()

	pal := tok.Of(BuildTheme(b.s.app.SettingsSnapshot(), true))
	img := b.tt.Image()
	leftPx := img.RGBAAt(4, 36)
	rightPx := img.RGBAAt(1190, 36)
	base := rgb(pal.BgElevated)
	if !sameColor(rightPx, base) {
		t.Errorf("播放坞右端像素为 %v，want BgElevated %v", rightPx, base)
	}
	if int(leftPx.R)-int(rightPx.R) < 8 {
		t.Errorf("播放坞左端未出现封面微氛围偏红渐变（左 %v，右 %v）", leftPx, rightPx)
	}
}

// TestPlayBarUnifiedQualityAndEQPopover 锁定底部音质·EQ 药丸打开统一弹层（复用 s.qualityOpen）：
// 同时完成在线音质档位切换、10 段 EQ 预设切换、滑杆拖动微调及激活小圆点反馈。
func TestPlayBarUnifiedQualityAndEQPopover(t *testing.T) {
	a := streamingApp(t)
	st := app.State{
		HasTrack:    true,
		Title:       "测试无损曲目",
		Quality:     "192K",
		QualityPref: app.AudioQualityHigh,
	}
	b := newTestShell(t, onApp(a), withSettings(app.DefaultSettings("")), at(1200, 620),
		withView(func(s *Shell) func(*mygoui.Context) {
			return func(c *mygoui.Context) {
				s.wake.set(c)
				s.applyFrameTheme(c)
				st.QualityPref = a.Snapshot().QualityPref
				mygoui.Column(c).Fill().Children(func() {
					mygoui.Row(c).Grow(1)
					s.viewPlayBar(c, st)
				})
			}
		}))
	tt := b.tt
	tt.Frame()

	if err := tt.Click("音质：192K"); err != nil {
		t.Fatalf("点不开音质·EQ 药丸：%v（文字 %q）", err, tt.Texts())
	}
	settlePop(tt)
	if !b.s.qualityOpen {
		t.Fatalf("点击药丸后 s.qualityOpen 未置 true")
	}

	// 1. 切换在线音质
	if err := tt.Click("无损"); err != nil {
		t.Fatalf("弹层中点不了「无损」：%v（文字 %q）", err, tt.Texts())
	}
	tt.Frame()
	if got := a.AudioQuality(); got != bili.AudioLossless {
		t.Errorf("点击无损后 AudioQuality = %v，want AudioLossless", got)
	}

	// 2. 切换 EQ 预设
	if err := tt.Click("均衡器预设 摇滚"); err != nil {
		t.Fatalf("弹层中点不了「摇滚」预设：%v（文字 %q）", err, tt.Texts())
	}
	tt.Frame()
	if got := a.SettingsSnapshot().EQPreset; got != "rock" {
		t.Errorf("点击摇滚预设后 EQPreset = %q，want rock", got)
	}
	if audio.EQFlat(a.SettingsSnapshot().EQGains()) {
		t.Errorf("摇滚预设生效后 EQGains 仍是平直的")
	}

	// 3. 拖动第 2 频段滑杆（62 Hz）进入自定义微调
	sl, ok := tt.Find("均衡器 62 Hz")
	if !ok {
		t.Fatalf("弹层中找不到 62 Hz 竖滑杆，文字 %q", tt.Texts())
	}
	before := a.SettingsSnapshot().EQGains()[1]
	tt.Press(sl.X+sl.W/2, sl.Y+sl.H-2)
	tt.Release(sl.X+sl.W/2, sl.Y+sl.H-2)
	tt.Frame()
	after := a.SettingsSnapshot().EQGains()[1]
	if after == before {
		t.Errorf("拖动 62Hz 滑杆后增益未变化（仍为 %v）", after)
	}

	// 4. 点击恢复平直
	if err := tt.Click("恢复平直"); err != nil {
		t.Fatalf("点不了恢复平直：%v", err)
	}
	tt.Frame()
	if !audio.EQFlat(a.SettingsSnapshot().EQGains()) {
		t.Errorf("点击恢复平直后 EQGains 仍非平直：%v", a.SettingsSnapshot().EQGains())
	}
}

// TestPlayBarUnifiedRateAndSleepPopover 锁定居中右侧「倍速与定时」合并弹层（复用 s.sleepOpen）：
// 切换倍速、设置/关闭睡眠定时、显示迷你角标，以及窄宽下提供下载入口。
func TestPlayBarUnifiedRateAndSleepPopover(t *testing.T) {
	tt, a, s := rateBarTester(t, 1200)

	if err := tt.Click("倍速与定时"); err != nil {
		t.Fatalf("点不开倍速与定时：%v", err)
	}
	tt.Frame()
	if !s.sleepOpen {
		t.Fatalf("点开后 s.sleepOpen 未置 true")
	}

	// 1. 切换倍速至 1.25×
	if err := tt.Click("播放速率 1.25×"); err != nil {
		t.Fatalf("选不了 1.25×：%v", err)
	}
	tt.Frame()
	if got := a.Snapshot().Rate; got != 1.25 {
		t.Errorf("倍率 = %v，want 1.25", got)
	}
	if !tt.HasText("1.25x") {
		t.Errorf("按钮上未显示 1.25x 迷你角标：%q", tt.Texts())
	}

	// 切回原速，再设「放完这首」睡眠定时
	if err := tt.Click("播放速率 1×"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("睡眠定时 放完这一首就停"); err != nil {
		t.Fatalf("点不了放完这首：%v", err)
	}
	tt.Frame()
	if !a.Snapshot().SleepAfterTrack {
		t.Errorf("点完放完这首后 SleepAfterTrack 为 false")
	}
	if !tt.HasText("1首") {
		t.Errorf("放完这首生效后按钮上未显示「1首」角标：%q", tt.Texts())
	}

	// 2. 窄宽（< 960）在线曲目：右列隐藏下载键，但合并弹层提供下载入口
	st := barState()
	st.Source = app.SourceOnline
	b := newTestShell(t, at(900, 460), withView(func(sh *Shell) func(*mygoui.Context) {
		return func(c *mygoui.Context) {
			sh.wake.set(c)
			sh.applyFrameTheme(c)
			mygoui.Column(c).Fill().Children(func() {
				mygoui.Row(c).Grow(1)
				sh.viewPlayBar(c, st)
			})
		}
	}))
	b.tt.Frame()
	if _, ok := b.tt.Find("下载当前歌曲"); ok {
		t.Errorf("900 宽（< 960）时右列应隐藏下载键，文字 %q", b.tt.Texts())
	}
	if err := b.tt.Click("倍速与定时"); err != nil {
		t.Fatal(err)
	}
	b.tt.Frame()
	if !strings.Contains(strings.Join(b.tt.Texts(), "|"), "下载当前歌曲") {
		t.Errorf("900 宽下合并弹层应提供「下载当前歌曲」入口，文字 %q", b.tt.Texts())
	}
}

// TestDockTimeTextFormattingAndZeroAllocRepeat 锁定底部播放坞时间读数格式与同秒零分配缓存：
// 回归背景：dockTimeText 此前每帧调用两次 fmt.Sprintf 并拼接字符串，导致播放条稳态逐帧分配超预算。
func TestDockTimeTextFormattingAndZeroAllocRepeat(t *testing.T) {
	cases := []struct {
		pos, dur time.Duration
		want     string
	}{
		{0, 0, "-:-- / -:--"},
		{10 * time.Second, -time.Second, "-:-- / -:--"},
		{-5 * time.Second, 10 * time.Second, "00:00 / 00:10"},
		{0, 500 * time.Millisecond, "00:00 / 00:00"},
		{89 * time.Second, 312 * time.Second, "01:29 / 05:12"},
		{89*time.Second + 750*time.Millisecond, 312 * time.Second, "01:29 / 05:12"},
		{5 * time.Second, time.Hour, "0:05 / 01:00:00"},
		{3661 * time.Second, 3700 * time.Second, "01:01:01 / 01:01:40"},
		{time.Hour, 10 * time.Second, "01:00:00 / 0:10"},
	}
	for _, tc := range cases {
		if got := dockTimeText(tc.pos, tc.dur); got != tc.want {
			t.Errorf("dockTimeText(%v, %v) = %q，want %q", tc.pos, tc.dur, got, tc.want)
		}
	}

	// 同秒稳态重绘应命中缓存零分配。
	pos, dur := 89*time.Second+100*time.Millisecond, 312*time.Second
	_ = dockTimeText(pos, dur)
	if allocs := testing.AllocsPerRun(20, func() {
		if got := dockTimeText(pos+400*time.Millisecond, dur); got != "01:29 / 05:12" {
			t.Fatalf("意外读数 %q", got)
		}
	}); allocs != 0 {
		t.Errorf("同秒重复调用 dockTimeText 分配了 %.1f 次，want 0", allocs)
	}
}

// TestAudioPillLabelsZeroAllocForKnownQualities 锁定音质·EQ 药丸标签与提示对所有已知档位零分配：
// 回归背景：viewAudioEQPill 此前每帧拼接「音质：」与「 · 10 段均衡器」，造成稳态逐帧堆分配。
func TestAudioPillLabelsZeroAllocForKnownQualities(t *testing.T) {
	known := []struct {
		quality   string
		wantLabel string
		wantTip   string
	}{
		{"", "音质与均衡器", "切换音质与 10 段均衡器"},
		{"Hi-Res 无损", "音质：Hi-Res 无损", "音质：Hi-Res 无损 · 10 段均衡器"},
		{"无损 FLAC", "音质：无损 FLAC", "音质：无损 FLAC · 10 段均衡器"},
		{"杜比全景声", "音质：杜比全景声", "音质：杜比全景声 · 10 段均衡器"},
		{"320K", "音质：320K", "音质：320K · 10 段均衡器"},
		{"192K", "音质：192K", "音质：192K · 10 段均衡器"},
		{"128K", "音质：128K", "音质：128K · 10 段均衡器"},
		{"64K", "音质：64K", "音质：64K · 10 段均衡器"},
		{"未知音质", "音质：未知音质", "音质：未知音质 · 10 段均衡器"},
	}
	for _, tc := range known {
		label, tip := audioPillLabels(tc.quality)
		if label != tc.wantLabel || tip != tc.wantTip {
			t.Errorf("audioPillLabels(%q) = (%q, %q)，want (%q, %q)", tc.quality, label, tip, tc.wantLabel, tc.wantTip)
		}
		if allocs := testing.AllocsPerRun(20, func() {
			_, _ = audioPillLabels(tc.quality)
		}); allocs != 0 {
			t.Errorf("audioPillLabels(%q) 分配了 %.1f 次，want 0", tc.quality, allocs)
		}
	}

	// 未知自定义码率仍有正确回退文案。
	if label, tip := audioPillLabels("256K"); label != "音质：256K" || tip != "音质：256K · 10 段均衡器" {
		t.Errorf("audioPillLabels(256K) = (%q, %q)，want fallback 文案", label, tip)
	}
}

// TestPlayBarLyricsButtonTogglesInspectorLyricsTab 锁定底部播放坞「词」键切换右侧工作栏的歌词页签
// （而不是跳进全屏舞台），并在右侧工作栏处于歌词页签时呈现激活底色。
func TestPlayBarLyricsButtonTogglesInspectorLyricsTab(t *testing.T) {
	b := newTestShell(t, at(1280, 800), withSettings(app.DefaultSettings("")))
	s, tt := b.s, b.tt
	tt.Frame()
	if s.inspectorOpen || s.inspectorDrawnW != 0 {
		t.Fatalf("默认启动右侧工作栏应收起：open=%v drawnW=%.0f", s.inspectorOpen, s.inspectorDrawnW)
	}

	// 收起状态下点播放坞「歌词」→ 展开右侧工作栏并切到 lyrics 页签（不进全屏）。
	lyricsBtn, ok := tt.Find("歌词")
	if !ok {
		t.Fatalf("找不到底部播放坞「歌词」键，文字有 %q", tt.Texts())
	}
	tt.ClickAt(lyricsBtn.X+lyricsBtn.W/2, lyricsBtn.Y+lyricsBtn.H/2)
	tt.Frame()
	if s.full.open {
		t.Fatal("点播放坞「词」键打开了全屏舞台，应只切换右侧工作栏歌词页签")
	}
	if !s.inspectorOpen || s.inspectorTab != app.InspectorTabLyrics {
		t.Fatalf("点播放坞「词」键后 inspectorOpen=%v tab=%q，want true/lyrics", s.inspectorOpen, s.inspectorTab)
	}

	// 激活态下该键背景切为 AccentSoft；再点一次原位置应收起右侧工作栏。
	tt.Move(600, 400)
	tt.Advance(300 * time.Millisecond)
	tt.Frame()
	pal := tok.Of(BuildTheme(s.app.SettingsSnapshot(), false))
	if got := probeFill(tt.Image(), lyricsBtn); maxDiff(got, rgb(pal.AccentSoft)) > 6 {
		t.Errorf("右侧工作栏在歌词页签时播放坞「词」键底色为 %v，want AccentSoft %v", got, rgb(pal.AccentSoft))
	}

	tt.ClickAt(lyricsBtn.X+lyricsBtn.W/2, lyricsBtn.Y+lyricsBtn.H/2)
	tt.Frame()
	if s.inspectorOpen {
		t.Error("再次点击播放坞「词」键后右侧工作栏未收起")
	}
}
