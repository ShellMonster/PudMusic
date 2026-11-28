// 全屏播放器（「深夜唱片行」§0′.T4）：结构、弹层、偏好、歌词旋钮。
//
// 走 MyGo 的 Tester：和真窗口一模一样的 layout 与 paint，只是画到内存里。数值是原型
// `index.html` 的 CSS 值，**写死字面量**，不去用 fullplayer.go 里的同名常量（常量一改两边
// 一起跟着变，测试就发现不了了）。等动画用 `settleFull`（推钟 + 问 `FramePending`），不数帧。
package ui

import (
	"math"
	"path/filepath"
	"testing"
	"time"

	"github.com/ShellMonster/PudMusic/internal/app"
	mygoui "github.com/egoist/mygo/ui"
)

// openFullDirect 不点封面，直接开全屏（本测试组关心的是满屏本身）。
func openFullDirect(t *testing.T, s *Shell, tt *mygoui.Tester) {
	t.Helper()
	s.openFullPlayer()
	tt.Frame()
	settleFull(t, tt)
	if !s.full.open || !tt.HasText("NOW PLAYING · 1 / 1") {
		t.Fatalf("满屏没开出来：open=%v 文字 %q", s.full.open, tt.Texts())
	}
}

func within(a, b, tol float32) bool { return math.Abs(float64(a-b)) <= float64(tol) }

// TestTheFullPlayerHasEveryControlOfThePrototype：顶栏三态切换器、底栏三组控制都在。
func TestTheFullPlayerHasEveryControlOfThePrototype(t *testing.T) {
	s, tt, _ := fullLyricsTester(t)
	openFullDirect(t, s, tt)
	mode := "切换播放模式：" + s.app.Snapshot().PlayMode.Desc()
	for _, label := range []string{
		mode, "收起满屏播放器", "打开播放列表",
		"歌词舞台", "MV 影院", "频谱与 EQ", "开关歌词翻译",
		"倍速", "显示弹幕", "桌面悬浮歌词",
		"上一首", "播放", "下一首", "睡眠定时",
		"均衡器", "满屏播放器偏好", "切换到迷你播放器",
		"播放进度", "歌词提前 0.5 秒", "歌词延后 0.5 秒", "歌词字号减小", "歌词字号增大", "找歌词",
	} {
		if _, ok := tt.Find(label); !ok {
			t.Errorf("满屏上没有 %q，文字有 %q", label, tt.Texts())
		}
	}
}

// TestTheFullPlayerLaysOutLikeThePrototype：1200×800 下各块的位置（对齐 PC 声学工作台三态原型）。
//
//	收起键 x=20 / y=16；封面 400 见方（暂停左下锚定缩 0.93 → 372），x=80 y=120；
//	播放与暂停态、以及高度收窄（1200×640，side < leftW）时封面左缘与下方歌名严格左对齐；
//	播放键 52 见方、中心在窗口正中 x=600；右栏旋钮行在 y=600。
//	曾经出错的行为：暂停时中心缩放导致封面左缘比标题偏右 14px；窗口较矮时封面居中而信息块留在 leftX。
func TestTheFullPlayerLaysOutLikeThePrototype(t *testing.T) {
	s, tt, _ := fullLyricsTester(t)
	openFullDirect(t, s, tt)

	if r, ok := tt.Find("收起满屏播放器"); !ok || !within(r.X, 20, 1) || !within(r.Y, 16, 1) || !within(r.W, 36, 1) {
		t.Errorf("收起键 = %+v，want x=20 y=16 36 见方", r)
	}
	play, ok := tt.Find("播放")
	if !ok {
		t.Fatalf("没有播放键：%q", tt.Texts())
	}
	if !within(play.W, 52, 1) || !within(play.H, 52, 1) {
		t.Errorf("播放键 %.1f×%.1f，want 52×52", play.W, play.H)
	}
	if cx := play.X + play.W/2; !within(cx, 600, 1) {
		t.Errorf("播放键中心 x=%.1f，want 窗口正中 600", cx)
	}
	cover, ok := tt.Find("当前封面")
	if !ok {
		t.Fatalf("没有封面：%q", tt.Texts())
	}
	// 暂停时封面锚定左下角缩到 0.93：400×0.93 = 372，x = 80（与信息块左缘齐平），y = 92 + 28 = 120（底边仍在 492）。
	if !within(cover.W, 372, 1) || !within(cover.H, 372, 1) || !within(cover.X, 80, 1) || !within(cover.Y, 120, 1) {
		t.Errorf("封面 = %+v，want 372 见方（左下锚定缩 0.93）x=80 y=120", cover)
	}
	titleRect, ok := tt.Find(flacBaseName)
	if !ok {
		t.Fatalf("没有歌名 %q：%q", flacBaseName, tt.Texts())
	}
	if !within(cover.X, titleRect.X, 1) {
		t.Errorf("暂停态封面左缘 x=%.1f 与歌名左缘 x=%.1f 未对齐", cover.X, titleRect.X)
	}
	off, _ := tt.Find("歌词提前 0.5 秒")
	if !within(off.Y, 600, 1) || !within(off.W, 32, 1) {
		t.Errorf("歌词旋钮 = %+v，want y=600、32 见方", off)
	}

	// 播放态：封面回到 400×400，左缘与歌名左缘仍严格对齐，且封面底边到歌名顶边间距不变。
	pausedGap := titleRect.Y - (cover.Y + cover.H)
	s.app.Play()
	tt.Frame()
	settleFull(t, tt)
	playCover, ok := tt.Find("当前封面")
	if !ok {
		t.Fatalf("播放态没有封面：%q", tt.Texts())
	}
	playTitle, ok := tt.Find(flacBaseName)
	if !ok {
		t.Fatalf("播放态没有歌名 %q：%q", flacBaseName, tt.Texts())
	}
	if !within(playCover.W, 400, 1) || !within(playCover.X, 80, 1) || !within(playCover.Y, 92, 1) {
		t.Errorf("播放态封面 = %+v，want 400×400 x=80 y=92", playCover)
	}
	if !within(playCover.X, playTitle.X, 1) {
		t.Errorf("播放态封面左缘 x=%.1f 与歌名左缘 x=%.1f 未对齐", playCover.X, playTitle.X)
	}
	if playGap := playTitle.Y - (playCover.Y + playCover.H); !within(playGap, pausedGap, 1) {
		t.Errorf("播放态封面底到歌名间距 %.1f 与暂停态 %.1f 不一致", playGap, pausedGap)
	}

	// 高度收窄（1200×640，side < leftW）：暂停态与播放态封面与歌名均严格左对齐。
	s.app.Pause()
	tt.SetSize(1200, 640)
	tt.Frame()
	settleFull(t, tt)
	shortCover, ok := tt.Find("当前封面")
	if !ok {
		t.Fatalf("1200×640 暂停态没有封面：%q", tt.Texts())
	}
	shortTitle, ok := tt.Find(flacBaseName)
	if !ok {
		t.Fatalf("1200×640 暂停态没有歌名 %q：%q", flacBaseName, tt.Texts())
	}
	if shortCover.X <= 80+1 {
		t.Fatalf("1200×640 应当由高度限制收窄封面（side < leftW），实测 cover=%+v", shortCover)
	}
	if !within(shortCover.X, shortTitle.X, 1) {
		t.Errorf("1200×640 暂停态封面左缘 x=%.1f 与歌名左缘 x=%.1f 未对齐", shortCover.X, shortTitle.X)
	}
	s.app.Play()
	tt.Frame()
	settleFull(t, tt)
	shortPlayCover, ok := tt.Find("当前封面")
	if !ok {
		t.Fatalf("1200×640 播放态没有封面：%q", tt.Texts())
	}
	shortPlayTitle, ok := tt.Find(flacBaseName)
	if !ok {
		t.Fatalf("1200×640 播放态没有歌名 %q：%q", flacBaseName, tt.Texts())
	}
	if !within(shortPlayCover.X, shortPlayTitle.X, 1) {
		t.Errorf("1200×640 播放态封面左缘 x=%.1f 与歌名左缘 x=%.1f 未对齐", shortPlayCover.X, shortPlayTitle.X)
	}
	s.app.Pause()
}

// TestEscapeClosesTheFullPlayer：Esc 关满屏；弹层开着时先关弹层（框架浮层自己管）。
func TestEscapeClosesTheFullPlayer(t *testing.T) {
	s, tt, _ := fullTester(t)
	openFullDirect(t, s, tt)
	tt.Key(0, mygoui.KeyEscape)
	tt.Frame()
	if !s.full.open || s.full.phase != fullOut {
		t.Fatalf("按 Esc 后应进入退场：open=%v phase=%v", s.full.open, s.full.phase)
	}
	settleFull(t, tt)
	if s.full.open {
		t.Error("退场动画完成后满屏还开着")
	}
}

// TestTheCloseKeyClosesTheFullPlayer：点收起键关掉，并且复位那一摊状态。
func TestTheCloseKeyClosesTheFullPlayer(t *testing.T) {
	s, tt, _ := fullTester(t)
	openFullDirect(t, s, tt)
	s.full.popRate = true
	if err := tt.Click("收起满屏播放器"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !s.full.open || s.full.phase != fullOut {
		t.Fatalf("点收起后没有进入退场：open=%v phase=%v", s.full.open, s.full.phase)
	}
	settleFull(t, tt)
	if s.full.open || s.full.popRate {
		t.Errorf("退场完成后没关干净：open=%v popRate=%v", s.full.open, s.full.popRate)
	}
}

// TestTheFullPlayerKeepsItsTreeUntilExitSettles 锁定退场期间依赖元素仍在树上，
// 动画完成后才清理 full 状态。
func TestTheFullPlayerKeepsItsTreeUntilExitSettles(t *testing.T) {
	s, tt, _ := fullTester(t)
	openFullDirect(t, s, tt)

	s.closeFullPlayer()
	tt.Frame()
	if !s.full.open || s.full.phase != fullOut {
		t.Fatalf("关闭后应保留满屏树：open=%v phase=%v", s.full.open, s.full.phase)
	}
	if _, ok := tt.Find("播放进度"); !ok {
		t.Fatalf("退场期间进度条已经被拆掉：文字 %q", tt.Texts())
	}

	settleFull(t, tt)
	if s.full.open || s.full.phase != fullGone {
		t.Fatalf("退场完成后状态未清理：open=%v phase=%v", s.full.open, s.full.phase)
	}
}

// TestTheFullPlayerExitHonoursReduceMotion 锁定系统要求减少动态效果时，关闭
// 在提交退场那一帧直接完成。
func TestTheFullPlayerExitHonoursReduceMotion(t *testing.T) {
	s, tt, _ := fullTester(t)
	openFullDirect(t, s, tt)
	tt.SetPreferences(mygoui.Preferences{ReduceMotion: true, TextScale: 1})

	s.closeFullPlayer()
	tt.Frame()
	if s.full.open || s.full.phase != fullGone {
		t.Fatalf("减少动态效果时没有立即清理：open=%v phase=%v", s.full.open, s.full.phase)
	}
}

// TestThePopsOpenAboveTheirButtonsAndPickingChangesTheState：倍速弹层在按钮上方 12，选一档生效并收起。
func TestThePopsOpenAboveTheirButtonsAndPickingChangesTheState(t *testing.T) {
	s, tt, _ := fullTester(t)
	openFullDirect(t, s, tt)
	btn, _ := tt.Find("倍速")
	if err := tt.Click("倍速"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	settleFull(t, tt)
	if !s.full.popRate {
		t.Fatalf("点倍速没开弹层：文字 %q", tt.Texts())
	}
	panel, ok := tt.Find("full-pop-rate")
	if !ok {
		t.Fatalf("找不到弹层：%q", tt.Texts())
	}
	if gap := btn.Y - (panel.Y + panel.H); !within(gap, 12, 1.5) {
		t.Errorf("弹层离按钮 %.1f，want 12（按钮 y=%.1f，弹层 %+v）", gap, btn.Y, panel)
	}
	if err := tt.Click("1.5×"); err != nil {
		t.Fatalf("点不了 1.5×：%v（文字 %q）", err, tt.Texts())
	}
	tt.Frame()
	settleFull(t, tt)
	if got := s.app.Snapshot().Rate; got != 1.5 {
		t.Errorf("倍速 = %v，want 1.5", got)
	}
	if s.full.popRate {
		t.Error("选完弹层没收起")
	}
}

// TestPressingAPopButtonAgainClosesIt：再按一下同一个按钮是收起，不是「关了又开」。
func TestPressingAPopButtonAgainClosesIt(t *testing.T) {
	s, tt, _ := fullTester(t)
	openFullDirect(t, s, tt)
	for i, want := range []bool{true, false, true} {
		if err := tt.Click("睡眠定时"); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		settleFull(t, tt)
		if s.full.popSleep != want {
			t.Fatalf("第 %d 次点睡眠：popSleep = %v，want %v", i+1, s.full.popSleep, want)
		}
	}
}

// TestOnlyOnePopIsOpenAtATime：开着睡眠再点倍速，睡眠收起。
func TestOnlyOnePopIsOpenAtATime(t *testing.T) {
	s, tt, _ := fullTester(t)
	openFullDirect(t, s, tt)
	_ = tt.Click("睡眠定时")
	tt.Frame()
	_ = tt.Click("倍速")
	tt.Frame()
	settleFull(t, tt)
	if s.full.popSleep || !s.full.popRate {
		t.Errorf("popSleep=%v popRate=%v，want false/true", s.full.popSleep, s.full.popRate)
	}
}

// TestTheSleepPopListsTheTimerStepsLikeThePrototype：睡眠弹层：N 分钟后暂停 + 放完这一首就停。
func TestTheSleepPopListsTheTimerStepsLikeThePrototype(t *testing.T) {
	s, tt, _ := fullTester(t)
	openFullDirect(t, s, tt)
	_ = tt.Click("睡眠定时")
	tt.Frame()
	settleFull(t, tt)
	for _, want := range []string{"睡眠定时", "15 分钟后暂停", "放完这一首就停"} {
		if !tt.HasText(want) {
			t.Errorf("睡眠弹层没有 %q，文字 %q", want, tt.Texts())
		}
	}
	if err := tt.Click("15 分钟后暂停"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if st := s.app.Snapshot(); st.SleepAt.IsZero() {
		t.Error("点了 15 分钟之后没定上睡眠")
	}
	if !tt.HasText("将在 15 分钟后暂停播放") {
		t.Errorf("满屏里设了定时没说一句，文字有 %q", tt.Texts())
	}
}

// TestThePrefsPopTogglesEveryPrototypeSwitch：偏好弹层里的开关真的管画面。
func TestThePrefsPopTogglesEveryPrototypeSwitch(t *testing.T) {
	s, tt, _ := fullLyricsTester(t)
	s.app.PutLyrics(fullTestLRC, "")
	openFullDirect(t, s, tt)
	if !tt.HasText("第二句") {
		t.Fatalf("没有歌词：%q", tt.Texts())
	}
	_ = tt.Click("满屏播放器偏好")
	tt.Frame()
	settleFull(t, tt)
	for _, want := range []string{"满屏播放器", "显示歌词", "显示频谱图", "显示封面", "显示虚化背景", "显示弹幕"} {
		if !tt.HasText(want) {
			t.Errorf("偏好弹层缺 %q，文字 %q", want, tt.Texts())
		}
	}
	// 关封面：封面不画、弹幕区清掉。
	if err := tt.Click("开关：显示封面"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	settleFull(t, tt)
	if _, ok := tt.Find("当前封面"); ok {
		t.Error("关了「显示封面」封面还在")
	}
	if s.full.coverRect.W != 0 {
		t.Errorf("没有封面时弹幕区应当清空：%+v", s.full.coverRect)
	}
	// 关歌词：歌词不画。
	if err := tt.Click("开关：显示歌词"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	settleFull(t, tt)
	if tt.HasText("第二句") {
		t.Error("关了「显示歌词」歌词还在")
	}
	// 颜色块只在对应开关开着时出现：歌词关了，歌词的三色块跟着没了。
	if _, ok := tt.Find("纸白"); ok {
		t.Error("歌词关着，歌词色块还在")
	}
}

// TestTheLyricKnobsAdjustOffsetAndSize：偏移步长 0.5 秒（延后为正），字号 ±2。
func TestTheLyricKnobsAdjustOffsetAndSize(t *testing.T) {
	s, tt, _ := fullLyricsTester(t)
	s.app.PutLyrics(fullTestLRC, "")
	openFullDirect(t, s, tt)
	if !tt.HasText("0.0s") {
		t.Fatalf("偏移读数不是 0.0s：%q", tt.Texts())
	}
	_ = tt.Click("歌词延后 0.5 秒")
	tt.Frame()
	if !tt.HasText("+0.5s") {
		t.Errorf("延后一下之后读数应当是 +0.5s：%q", tt.Texts())
	}
	_ = tt.Click("歌词提前 0.5 秒")
	_ = tt.Click("歌词提前 0.5 秒")
	tt.Frame()
	if !tt.HasText("−0.5s") {
		t.Errorf("再提前两下之后读数应当是 −0.5s：%q", tt.Texts())
	}
	before := s.app.Lyrics().FontSize
	_ = tt.Click("歌词字号增大")
	tt.Frame()
	if got := s.app.Lyrics().FontSize; got != before+2 {
		t.Errorf("A+ 之后字号 = %v，want %v", got, before+2)
	}
}

// TestTheTranslationChipIsDisabledWithoutTranslations：没有译文时「歌词原文」chip 禁用；有译文才能切。
func TestTheTranslationChipIsDisabledWithoutTranslations(t *testing.T) {
	s, tt, _ := fullLyricsTester(t)
	s.app.PutLyrics(fullTestLRC, "")
	openFullDirect(t, s, tt)
	if err := tt.Click("歌词原文"); err != nil {
		t.Fatalf("找不到 chip：%v", err)
	}
	tt.Frame()
	if s.full.lyTrans {
		t.Error("没有译文时点 chip 不该切换")
	}
	s.app.PutLyrics(fullTestLRC, "[00:01.00]Second\n")
	tt.Frame()
	settleFull(t, tt)
	_ = tt.Click("歌词原文")
	tt.Frame()
	settleFull(t, tt)
	if !s.full.lyTrans || !tt.HasText("歌词翻译") || !tt.HasText("Second") {
		t.Errorf("有译文时点 chip 应当切到翻译：lyTrans=%v 文字 %q", s.full.lyTrans, tt.Texts())
	}
}

// TestClickingALyricSeeksToIt：点一句歌词跳到那一句（原型 `seek-line`）。
func TestClickingALyricSeeksToIt(t *testing.T) {
	s, tt, _ := fullLyricsTester(t)
	s.app.PutLyrics(fullTestLRC, "")
	openFullDirect(t, s, tt)
	line, ok := tt.Find("第四句")
	if !ok {
		t.Fatalf("没有第四句：%q", tt.Texts())
	}
	tt.ClickAt(line.X+line.W/2, line.Y+line.H/2)
	tt.Frame()
	if pos := s.app.Snapshot().Position; pos < 2900*time.Millisecond {
		t.Errorf("点了第四句（03.00）之后位置 = %v", pos)
	}
}

// TestTheSpectrumRowIsAlwaysThereAndRestsAtThreePixels：歌词舞台极简频谱行在底栏占位（高 18），
// 关闭频谱偏好后位置不变；频谱与 EQ 模式展示 96 高的多柱频谱。
func TestTheSpectrumRowIsAlwaysThereAndRestsAtThreePixels(t *testing.T) {
	s, tt, _ := fullLyricsTester(t)
	openFullDirect(t, s, tt)
	r, ok := tt.Find("频谱")
	if !ok {
		t.Fatalf("没有频谱：%q", tt.Texts())
	}
	if !within(r.H, 18, 0.5) {
		t.Errorf("底栏极简频谱高 %.1f，want 18", r.H)
	}
	// 频谱关了：位置不变。
	p := s.app.FullPlayerPrefs()
	p.ShowSpectrum = false
	s.app.SetFullPlayerPrefs(p)
	tt.Frame()
	if r2, ok := tt.Find("频谱"); ok && !within(r2.Y, r.Y, 0.5) {
		t.Errorf("关了频谱之后那一行挪了位置：%.1f → %.1f", r.Y, r2.Y)
	}
	if got := fullBottomH; got != 156 {
		t.Errorf("底栏总高 = %d，want 156", got)
	}
}

// TestFullPlayerThreeModeStageSwitching 锁定三态舞台切换（歌词舞台 / MV 影院 / 频谱与 EQ）：
// 本地音频切入 MV 影院展示无视频提示与「返回歌词舞台」按钮；切入「频谱与 EQ」展示多柱频谱与十段 EQ，
// 点选预设实时写入设置；切回「歌词舞台」恢复同步歌词。
func TestFullPlayerThreeModeStageSwitching(t *testing.T) {
	s, tt, _ := fullLyricsTester(t)
	if err := s.app.MountSettings(filepath.Join(t.TempDir(), app.SettingsFileName)); err != nil {
		t.Fatal(err)
	}
	s.app.PutLyrics(fullTestLRC, "[00:00.00]First\n")
	openFullDirect(t, s, tt)

	// 1. 默认：歌词舞台
	if s.full.mode != fullModeLyrics || !tt.HasText("第一句") {
		t.Fatalf("默认应为歌词舞台且显示同步歌词：mode=%v texts=%q", s.full.mode, tt.Texts())
	}

	// 2. 切到 MV 影院（本地音频无视频 → 提示卡 + 返回歌词舞台）
	if err := tt.Click("MV 影院"); err != nil {
		t.Fatalf("点不了 MV 影院：%v", err)
	}
	tt.Frame()
	if s.full.mode != fullModeMV {
		t.Fatalf("点 MV 影院后 mode=%v，want fullModeMV", s.full.mode)
	}
	if !tt.HasText("当前曲目无视频画面") {
		t.Errorf("无视频曲目切到 MV 影院应显示提示卡：%q", tt.Texts())
	}
	if err := tt.Click("返回歌词舞台"); err != nil {
		t.Fatalf("点不了返回歌词舞台：%v", err)
	}
	tt.Frame()
	if s.full.mode != fullModeLyrics || !tt.HasText("第一句") {
		t.Fatalf("点返回歌词舞台后未回到歌词舞台：mode=%v texts=%q", s.full.mode, tt.Texts())
	}

	// 3. 切到 频谱与 EQ
	if err := tt.Click("频谱与 EQ"); err != nil {
		t.Fatalf("点不了频谱与 EQ：%v", err)
	}
	tt.Frame()
	if s.full.mode != fullModeStudio {
		t.Fatalf("点频谱与 EQ 后 mode=%v，want fullModeStudio", s.full.mode)
	}
	specRect, ok := tt.Find("频谱")
	if !ok || !within(specRect.H, 96, 1) {
		t.Errorf("频谱与 EQ 模式下应展示 96 高的多柱频谱：ok=%v rect=%+v", ok, specRect)
	}
	if !tt.HasText("实时十段均衡器（EQ）") {
		t.Errorf("频谱与 EQ 模式下缺少十段 EQ 卡片：%q", tt.Texts())
	}
	if _, ok := tt.Find("声学均衡器 31 Hz"); !ok {
		t.Errorf("缺少十段 EQ 滑杆：%q", tt.Texts())
	}
	if err := tt.Click("声学预设 摇滚"); err != nil {
		t.Fatalf("点不了声学 EQ 预设：%v（文字 %q）", err, tt.Texts())
	}
	tt.Frame()
	if got := s.app.SettingsSnapshot().EQPreset; got != "rock" {
		t.Errorf("点选摇滚预设后 EQPreset=%q，want rock", got)
	}

	// 4. 切回歌词舞台
	if err := tt.Click("歌词舞台"); err != nil {
		t.Fatalf("切回歌词舞台失败：%v", err)
	}
	tt.Frame()
	if s.full.mode != fullModeLyrics || !tt.HasText("第一句") {
		t.Fatalf("切回歌词舞台后歌词未恢复：mode=%v texts=%q", s.full.mode, tt.Texts())
	}
}

// TestFullPlayerNarrowWindowKeepsSyncedLyricsVisible 锁定窄窗（≤1024）下不再隐藏歌词：
// 顶部展示 64×64 紧凑曲目头，下方通栏保留同步歌词且仍可点击跳转。
// 曾经出错的行为：窗口 ≤1024 时整个右栏歌词不画。
func TestFullPlayerNarrowWindowKeepsSyncedLyricsVisible(t *testing.T) {
	for _, tc := range []struct {
		name string
		w, h int
	}{
		{"900x700", 900, 700},
		{"760x640", 760, 640},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s, tt, _ := fullLyricsTester(t)
			tt.SetSize(tc.w, tc.h)
			s.app.PutLyrics(fullTestLRC, "")
			s.openFullPlayer()
			tt.Frame()
			settleFull(t, tt)

			cover, ok := tt.Find("当前封面")
			if !ok {
				t.Fatalf("窄窗 %s 缺少紧凑曲目头封面：%q", tc.name, tt.Texts())
			}
			if !within(cover.W, 64, 1) || !within(cover.H, 64, 1) {
				t.Errorf("窄窗 %s 封面 %.1f×%.1f，want 64×64", tc.name, cover.W, cover.H)
			}
			lyBox, ok := tt.Find("满屏歌词")
			if !ok {
				t.Fatalf("窄窗 %s 隐藏了同步歌词框：%q", tc.name, tt.Texts())
			}
			if !tt.HasText("第二句") {
				t.Fatalf("窄窗 %s 看不到同步歌词内容：%q", tc.name, tt.Texts())
			}
			if lyBox.Y < cover.Y+cover.H {
				t.Errorf("窄窗 %s 歌词框顶 %.1f 压进了紧凑封面底 %.1f", tc.name, lyBox.Y, cover.Y+cover.H)
			}
			// 点击视口内可见的歌词行（第二句，01.00）照样跳转。
			line, ok := tt.Find("第二句")
			if !ok {
				t.Fatalf("窄窗 %s 找不到第二句：%q", tc.name, tt.Texts())
			}
			tt.ClickAt(line.X+line.W/2, line.Y+line.H/2)
			tt.Frame()
			if pos := s.app.Snapshot().Position; pos < 900*time.Millisecond {
				t.Errorf("窄窗 %s 点第二句后位置 = %v，want >= 0.9s（line=%+v lyBox=%+v）", tc.name, pos, line, lyBox)
			}
		})
	}
}

// TestFullPlayerStudioSpectrumStopsWhenPausedOrHidden 锁定频谱与 EQ 模式下：
// 播放且可见时申报 SpectrumFull 并要帧；窗口不可见或暂停后停止申报 SpectrumFull 且不再要帧。
func TestFullPlayerStudioSpectrumStopsWhenPausedOrHidden(t *testing.T) {
	s, tt, _ := fullTester(t)
	s.openFullPlayer()
	tt.Frame()
	if err := tt.Click("频谱与 EQ"); err != nil {
		t.Fatalf("切不到频谱与 EQ：%v", err)
	}
	// 走完进场动画，避免进场动画干扰 FramePending 判定。
	for range 5 {
		tt.Advance(300 * time.Millisecond)
		tt.Frame()
	}

	// 1. 播放中 + 窗口可见：申报频谱且要帧。
	if !s.app.SpectrumWantedFor(app.SpectrumFull) {
		t.Fatal("播放且可见的频谱与 EQ 模式没有申报 SpectrumFull")
	}
	if !tt.FramePending() {
		t.Fatal("播放且可见的频谱与 EQ 模式没有请求下一帧")
	}

	// 2. 窗口不可见（失焦）：停申报且停帧。
	s.noteWindow(func(p *windowPresence) { p.focused = false })
	tt.Frame()
	if s.app.SpectrumWantedFor(app.SpectrumFull) {
		t.Error("窗口不可见时频谱与 EQ 模式仍在申报 SpectrumFull")
	}
	if tt.FramePending() {
		t.Error("窗口不可见时频谱与 EQ 模式仍在请求帧")
	}

	// 3. 窗口恢复可见，但暂停播放：停申报且停帧。
	s.noteWindow(func(p *windowPresence) { p.focused = true })
	s.app.Pause()
	tt.Frame()
	settleFull(t, tt)
	tt.Frame()
	if s.app.SpectrumWantedFor(app.SpectrumFull) {
		t.Error("暂停时频谱与 EQ 模式仍在申报 SpectrumFull")
	}
	if tt.FramePending() {
		t.Error("暂停时频谱与 EQ 模式仍在请求帧")
	}
	if _, ok := tt.Find("频谱"); !ok {
		t.Error("暂停时频谱与 EQ 模式丢失了频谱占位框")
	}

	// 4. 恢复播放后开始退场（fullClosing）：立刻停申报 SpectrumFull。
	s.app.Play()
	tt.Frame()
	if !s.app.SpectrumWantedFor(app.SpectrumFull) {
		t.Fatal("恢复播放后频谱与 EQ 模式未重新申报 SpectrumFull")
	}
	s.closeFullPlayer()
	tt.Frame()
	if !s.fullClosing() {
		t.Fatal("closeFullPlayer 后应处于 fullClosing 退场状态")
	}
	if s.app.SpectrumWantedFor(app.SpectrumFull) {
		t.Error("退场动画期间频谱与 EQ 模式仍在申报 SpectrumFull")
	}
}

// TestFullPlayerMiniSpectrumStopsWhenPausedHiddenOrClosing 锁定歌词舞台底栏频谱的严格门控：
// 暂停、窗口不可见或退场时停止申报 SpectrumFull 且不请求动画帧，同时保持占位框高度稳定。
// 曾经出错的行为：暂停或隐藏时仍调用 SpectrumBars。
func TestFullPlayerMiniSpectrumStopsWhenPausedHiddenOrClosing(t *testing.T) {
	s, tt, _ := fullTester(t)
	s.app.SetFullPlayerPrefs(app.FullPlayerPrefs{ShowSpectrum: true})
	s.openFullPlayer()
	for range 5 {
		tt.Advance(300 * time.Millisecond)
		tt.Frame()
	}
	if !s.app.SpectrumWantedFor(app.SpectrumFull) || !tt.FramePending() {
		t.Fatalf("播放且可见时底栏频谱未启动：wanted=%v pending=%v",
			s.app.SpectrumWantedFor(app.SpectrumFull), tt.FramePending())
	}

	// 1. 窗口不可见：停申报、停帧。
	s.noteWindow(func(p *windowPresence) { p.focused = false })
	tt.Frame()
	if s.app.SpectrumWantedFor(app.SpectrumFull) || tt.FramePending() {
		t.Errorf("窗口不可见时底栏频谱未停：wanted=%v pending=%v",
			s.app.SpectrumWantedFor(app.SpectrumFull), tt.FramePending())
	}

	// 2. 窗口可见但暂停：停申报、停帧，占位框仍存在。
	s.noteWindow(func(p *windowPresence) { p.focused = true })
	s.app.Pause()
	tt.Frame()
	settleFull(t, tt)
	tt.Frame()
	if s.app.SpectrumWantedFor(app.SpectrumFull) || tt.FramePending() {
		t.Errorf("暂停时底栏频谱未停：wanted=%v pending=%v",
			s.app.SpectrumWantedFor(app.SpectrumFull), tt.FramePending())
	}
	if _, ok := tt.Find("频谱"); !ok {
		t.Error("暂停时底栏频谱占位框丢失")
	}

	// 3. 恢复播放后开始退场：立刻停申报 SpectrumFull。
	s.app.Play()
	tt.Frame()
	if !s.app.SpectrumWantedFor(app.SpectrumFull) {
		t.Fatal("恢复播放后底栏频谱未重新申报 SpectrumFull")
	}
	s.closeFullPlayer()
	tt.Frame()
	if !s.fullClosing() {
		t.Fatal("closeFullPlayer 后应处于 fullClosing 退场状态")
	}
	if s.app.SpectrumWantedFor(app.SpectrumFull) {
		t.Error("退场动画期间底栏频谱仍在申报 SpectrumFull")
	}

	// 4. wantFullSpectrum 在 s.app == nil 时安全返回 false。
	nilShell := &Shell{}
	if nilShell.wantFullSpectrum(app.State{Playing: true}, app.FullPlayerPrefs{ShowSpectrum: true}) {
		t.Error("s.app 为 nil 时 wantFullSpectrum 应当返回 false")
	}
}

// TestAFullPlayerWithNoTrackShowsAnEmptyStateInsteadOfVanishing：换歌那几百毫秒 HasTrack 是 false，
// 满屏不能把自己关掉。
func TestAFullPlayerWithNoTrackShowsAnEmptyStateInsteadOfVanishing(t *testing.T) {
	s, tt := newShell(t)
	s.full.open = true
	tt.Frame()
	if !s.full.open || !tt.HasText(fullNothing.Title) {
		t.Errorf("没歌时满屏应当留着并说一句：open=%v 文字 %q", s.full.open, tt.Texts())
	}
	if !tt.HasText("") && false {
		t.Fatal()
	}
	_ = app.State{}
}

// TestPartRowsAreKeyedByTheirCid：分集行（播放条上的分集抽屉共用）的 key 是 cid，不是行号。
func TestPartRowsAreKeyedByTheirCid(t *testing.T) {
	rows := partRowsFor(multiParts(), app.Item{Cid: "778"})
	if len(rows) != 3 || rows[0].key != "part:777" || !rows[1].active || rows[2].title != "第 3 集" {
		t.Errorf("rows = %+v", rows)
	}
}

// TestFullPlayerDesktopLyricsButtonTogglesWindowAndPersists 锁定全屏播放器底栏「词」键走
// toggleDesktopLyrics：既持久化 DesktopLyricsOpen，也同步驱动独立桌面悬浮歌词窗生命周期。
func TestFullPlayerDesktopLyricsButtonTogglesWindowAndPersists(t *testing.T) {
	s, tt, _ := fullLyricsTester(t)
	if err := s.app.MountSettings(filepath.Join(t.TempDir(), app.SettingsFileName)); err != nil {
		t.Fatalf("挂载临时设置文件：%v", err)
	}
	t.Cleanup(func() {
		s.dropDesktopLyrics()
		_ = s.app.CloseSettings()
	})
	openFullDirect(t, s, tt)

	if err := tt.Click("桌面悬浮歌词"); err != nil {
		t.Fatalf("满屏上点不到「桌面悬浮歌词」：%v", err)
	}
	tt.Frame()
	if !s.app.SettingsSnapshot().DesktopLyricsOpen || !s.desktopLyricsOpenNow() {
		t.Fatalf("点满屏「词」后桌面悬浮歌词未开启：settings=%v now=%v",
			s.app.SettingsSnapshot().DesktopLyricsOpen, s.desktopLyricsOpenNow())
	}
	if s.desktopLyrics == nil {
		t.Fatal("点满屏「词」未创建独立桌面歌词外壳")
	}

	if err := tt.Click("桌面悬浮歌词"); err != nil {
		t.Fatalf("满屏上再次点不到「桌面悬浮歌词」：%v", err)
	}
	tt.Frame()
	if s.app.SettingsSnapshot().DesktopLyricsOpen || s.desktopLyricsOpenNow() {
		t.Fatalf("再次点满屏「词」后桌面悬浮歌词未关闭：settings=%v now=%v",
			s.app.SettingsSnapshot().DesktopLyricsOpen, s.desktopLyricsOpenNow())
	}
	if s.desktopLyrics != nil {
		t.Fatal("再次点满屏「词」未销毁独立桌面歌词外壳")
	}
}
