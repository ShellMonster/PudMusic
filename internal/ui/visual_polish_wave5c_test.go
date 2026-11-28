package ui

import (
	"testing"
	"time"

	"github.com/ShellMonster/PudMusic/internal/app"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/space"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/tok"
	mygoui "github.com/egoist/mygo/ui"
)

// TestTopBarLoginPillNeverTruncatesAndSearchAvoidsKbdAt1200 锁定 1200px 宽带停靠右侧工作栏时，
// 顶栏「扫码登录」按钮不被挤压截断，且搜索框输入区不与右侧「⌘K」键帽重叠。
// 曾经因顶栏头像列缺 Shrink(0) 且搜索输入框写成 Shrink(0)，1200px 下「扫码登录」被挤成「扫…」，
// 占位字撞上「⌘K」。
func TestTopBarLoginPillNeverTruncatesAndSearchAvoidsKbdAt1200(t *testing.T) {
	st := app.DefaultSettings("")
	st.InspectorOpen = true
	b := newTestShell(t, withSettings(st))
	s, tt := b.s, b.tt
	tt.SetFocused(true)
	tt.Frame()
	if !s.inspectorOpen || s.inspectorDrawnW <= 0 {
		t.Fatalf("1200px 宽带停靠右侧工作栏用例要求工作栏已停靠展开：open=%v drawnW=%.1f", s.inspectorOpen, s.inspectorDrawnW)
	}

	loginBtn, ok := tt.Find("登录")
	if !ok {
		t.Fatalf("顶栏上没有「登录」按钮，文字有 %q", tt.Texts())
	}
	if loginBtn.W < 84 {
		t.Errorf("1200px 下「扫码登录」按钮被挤成 %.1f 宽（want ≥ 84），按钮框 %v", loginBtn.W, loginBtn)
	}

	field, ok := tt.Find(searchLabel)
	if !ok {
		t.Fatalf("顶栏上没有搜索框 %q", searchLabel)
	}
	pal, ok := tt.Find("命令面板（⌘K）")
	if !ok {
		t.Fatalf("顶栏上没有「命令面板（⌘K）」键帽")
	}
	if field.W < 80 {
		t.Errorf("1200px 下搜索输入框过窄：%.1f（want ≥ 80）", field.W)
	}
	if field.X+field.W > pal.X+1 {
		t.Errorf("搜索输入框右缘 %.1f 与「⌘K」键帽左缘 %.1f 重叠", field.X+field.W, pal.X)
	}
}

// TestStatsKPISingleLineAndArtistBarReadableAt1200 锁定 1200px 带停靠右侧工作栏时，
// 统计页「累计收听时长」卡片的「5 小时 57 分」保持单行不把「分」折到第二行，
// 且「最常听的歌手」进度条有清晰可见宽度（≥ 48px，不再被挤成 4px 小点）。
func TestStatsKPISingleLineAndArtistBarReadableAt1200(t *testing.T) {
	now := time.Now()
	today := now.Format("2006-01-02")
	fiveH57m := int64((5*time.Hour + 57*time.Minute) / time.Millisecond)
	m179 := int64(179 * time.Minute / time.Millisecond)

	st := app.DefaultSettings("")
	st.InspectorOpen = true
	s, tt := statsShotShellOpts(t, true, func(a *app.App) {
		a.SeedListeningStatsForTest(app.ListeningStats{
			Days: map[string]*app.StatsDayStat{
				today: {
					Ms: fiveH57m, Plays: 42, Completed: 35,
					Tracks: map[string]*app.StatsTrackStat{
						"mv:BVstat1|c1": {Ms: m179, Plays: 20, Title: "海阔天空", Artist: "星海音乐电台", ArtistMid: 101},
						"mv:BVstat2|c2": {Ms: fiveH57m - m179, Plays: 22, Title: "晴天", Artist: "周杰伦精选", ArtistMid: 102},
					},
				},
			},
			Tracks: map[string]*app.StatsTrackStat{
				"mv:BVstat1|c1": {Ms: m179, Plays: 20, Title: "海阔天空", Artist: "星海音乐电台", ArtistMid: 101},
				"mv:BVstat2|c2": {Ms: fiveH57m - m179, Plays: 22, Title: "晴天", Artist: "周杰伦精选", ArtistMid: 102},
			},
			Artists: map[int64]*app.StatsArtistStat{
				101: {Name: "星海音乐电台", Ms: m179, Plays: 20},
				102: {Name: "周杰伦精选", Ms: fiveH57m - m179, Plays: 22},
			},
		})
	}, withSettings(st))
	if !s.inspectorOpen || s.inspectorDrawnW <= 0 {
		t.Fatalf("1200px 带停靠右侧工作栏用例要求工作栏已停靠展开：open=%v drawnW=%.1f", s.inspectorOpen, s.inspectorDrawnW)
	}

	// 定位「累计收听时长」卡片里的「5」「小时」「57」「分」，确认同一行不折行。
	kpiHead, ok := tt.Find("累计收听时长")
	if !ok {
		t.Fatalf("统计页上没有「累计收听时长」，文字有 %q", tt.Texts())
	}
	findNearKPI := func(text string) mygoui.Rect {
		t.Helper()
		for _, a := range tt.AccessAll() {
			if a.Role != mygoui.RoleText || a.Name != text {
				continue
			}
			b := a.Bounds
			if b.X >= kpiHead.X-8 && b.X <= kpiHead.X+160 && b.Y >= kpiHead.Y && b.Y <= kpiHead.Y+80 {
				return b
			}
		}
		t.Fatalf("在「累计收听时长」卡片 %v 内找不到 %q", kpiHead, text)
		return mygoui.Rect{}
	}
	rHourNum := findNearKPI("5")
	rMinUnit := findNearKPI("分")
	if dy := absF32((rMinUnit.Y + rMinUnit.H) - (rHourNum.Y + rHourNum.H)); dy > 8 {
		t.Errorf("「累计收听时长」的「分」(%v) 与「5」(%v) 不在同一基线上（底边差 %.1f）——发生了折行",
			rMinUnit, rHourNum, dy)
	}

	bar, ok := tt.Find("歌手时长条：星海音乐电台")
	if !ok {
		t.Fatalf("统计页上找不到歌手时长条，文字有 %q", tt.Texts())
	}
	if bar.W < 48 {
		t.Errorf("1200px 下「最常听的歌手」进度条宽只有 %.1f（want ≥ 48）——被艺人名列挤扁了", bar.W)
	}
}

// TestSettingsShortcutRecorderColumnsHaveHorizontalGap 锁定设置页快捷键 Tab 两列录制格之间有清晰间距
// （≥ space.Px8），不再 0px 贴死。
func TestSettingsShortcutRecorderColumnsHaveHorizontalGap(t *testing.T) {
	tt, s, _, _ := shellOnSettings(t, app.DefaultSettings(""))
	openSettingsTab(t, tt, "快捷键")

	inCell := settingRect(t, tt, s, "应用内快捷键：播放/暂停")
	globalCell := settingRect(t, tt, s, "全局快捷键：播放/暂停")
	gap := globalCell.X - (inCell.X + inCell.W)
	if gap < float32(space.Px8)-0.5 {
		t.Errorf("应用内快捷键 (%v) 与全局快捷键 (%v) 水平间距只有 %.1f（want ≥ %d）",
			inCell, globalCell, gap, space.Px8)
	}
}

// TestSettingsSearchInputHasNoInnerFillArtifact 锁定设置页「搜索设置项」内层输入框透明无边框，
// 只由外层胶囊统一画底色和描边，不再出现双重填充矩形。
func TestSettingsSearchInputHasNoInnerFillArtifact(t *testing.T) {
	for _, dark := range []bool{false, true} {
		name := "浅色"
		if dark {
			name = "深色"
		}
		t.Run(name, func(t *testing.T) {
			tt, s, _, _ := shellOnSettings(t, app.DefaultSettings(""), systemIsDark(dark))
			tt.Move(600, 600)
			tt.Frame()

			r, ok := tt.Find(settingsSearchLabel)
			if !ok {
				t.Fatalf("设置页上找不到 %q", settingsSearchLabel)
			}
			th := BuildTheme(s.app.SettingsSnapshot(), dark)
			wantBg := rgb(tok.Of(th).Surface)
			img := tt.Image()

			// 输入框内右侧无字处与外层胶囊内侧留白（输入框正上方 2px）的像素都应一致为 p.Surface，
			// 不能因为内层 ui.TextInput 自带底色/描边而出现明显色差矩形。
			insideInput := img.RGBAAt(clampX(img, int(r.X+r.W-4)), clampY(img, int(r.Y+r.H/2)))
			outerPill := img.RGBAAt(clampX(img, int(r.X+r.W-4)), clampY(img, int(r.Y-3)))
			if d := maxDiff(insideInput, wantBg); d > 3 {
				t.Errorf("设置搜索框内像素是 %v，want 外层胶囊底色 %v（差 %d）——内层输入框残留独立填充",
					insideInput, wantBg, d)
			}
			if d := maxDiff(insideInput, outerPill); d > 3 {
				t.Errorf("设置搜索框内像素 %v 与外层胶囊内边距 %v 不一致（差 %d）——出现双层底色矩形",
					insideInput, outerPill, d)
			}
		})
	}
}
