package ui

import (
	"math"
	"path/filepath"
	"testing"

	"github.com/ShellMonster/PudMusic/internal/app"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/tok"
	mygoui "github.com/egoist/mygo/ui"
)

// TestInspectorDocksInlineWithoutScrimOnWideWindow 锁定宽窗（>= 1060）下右侧 Context Rail
// 直接作为第三列内联停靠、不盖模态遮罩，点击侧栏与主舞台照常生效。
func TestInspectorDocksInlineWithoutScrimOnWideWindow(t *testing.T) {
	b := newTestShell(t, at(1280, 800), withSettings(app.DefaultSettings("")))
	s, tt := b.s, b.tt
	tt.Frame()

	if !s.inspectorOpen {
		t.Fatal("宽窗默认应展开右侧工作栏")
	}
	if s.inspectorDrawnW != tok.InspectorW {
		t.Fatalf("宽窗停靠时 inspectorDrawnW = %.0f，want %.0f", s.inspectorDrawnW, tok.InspectorW)
	}
	panel, ok := tt.Find(inspectorPanelLabel)
	if !ok {
		t.Fatalf("宽窗画面上找不到右侧工作栏，文字有 %q", tt.Texts())
	}
	wantX := float32(1280) - tok.InspectorW
	if math.Abs(float64(panel.X-wantX)) > 2 || math.Abs(float64(panel.W-tok.InspectorW)) > 2 {
		t.Errorf("停靠栏位置 (x=%.1f, w=%.1f)，want (x=%.1f, w=%.1f)", panel.X, panel.W, wantX, tok.InspectorW)
	}
	wantBottom := float32(800) - tok.BarH
	if math.Abs(float64(panel.Y+panel.H-wantBottom)) > 2 {
		t.Errorf("停靠栏下缘 %.1f，want %.1f（让出底部播放条）", panel.Y+panel.H, wantBottom)
	}

	// 无遮罩阻塞：停靠栏开着时，直接点侧栏「本地音乐」可正常跳转。
	if err := tt.Click("本地音乐"); err != nil {
		t.Fatalf("右侧工作栏停靠时点不到侧栏「本地音乐」：%v", err)
	}
	tt.Frame()
	if got := s.router.Path(); got != localMusicPath {
		t.Fatalf("点侧栏「本地音乐」后停在 %q，want %q", got, localMusicPath)
	}
}

// TestInspectorFallsBackToOverlayOnNarrowWindow 锁定窄窗（< 1060）下 Context Rail
// 启动时不自动弹模态浮层挡住页面；主动打开时退回为播放条上方的右侧浮层，点外部或 Esc 收起。
func TestInspectorFallsBackToOverlayOnNarrowWindow(t *testing.T) {
	b := newTestShell(t, at(960, 800), withSettings(app.DefaultSettings("")))
	s, tt := b.s, b.tt
	tt.Frame()

	if s.inspectorOpen {
		t.Fatal("窄窗启动时不应自动弹出模态浮层挡住主内容")
	}
	if s.inspectorDrawnW != 0 {
		t.Fatalf("窄窗不内联停靠，inspectorDrawnW = %.0f，want 0", s.inspectorDrawnW)
	}

	// 主动打开队列：以右侧浮层形式滑入，且停在播放条之上。
	s.openQueueDrawer()
	settleDrawer(t, s, tt)

	if s.inspectorDrawnW != 0 {
		t.Fatalf("窄窗浮层态不占主列宽，inspectorDrawnW = %.0f，want 0", s.inspectorDrawnW)
	}
	panel, ok := tt.Find(inspectorPanelLabel)
	if !ok {
		t.Fatalf("窄窗打开后找不到右侧工作栏浮层，文字有 %q", tt.Texts())
	}
	wantBottom := float32(800) - tok.BarH
	if math.Abs(float64(panel.Y+panel.H-wantBottom)) > 2 {
		t.Errorf("窄窗浮层下缘 %.1f，want %.1f", panel.Y+panel.H, wantBottom)
	}

	// 点播放条「播放」按钮不会关掉浮层。
	play, ok := tt.Find("播放")
	if !ok {
		t.Fatalf("找不到播放条「播放」键，文字有 %q", tt.Texts())
	}
	tt.ClickAt(play.X+play.W/2, play.Y+play.H/2)
	tt.Frame()
	if !s.inspectorOpen {
		t.Fatal("点播放条「播放」键把窄窗浮层关掉了")
	}

	// 按 Esc 关闭浮层。
	tt.Key(0, mygoui.KeyEscape)
	tt.Frame()
	if s.inspectorOpen {
		t.Fatal("按 Esc 后窄窗浮层未关闭")
	}
	settleDrawer(t, s, tt)
	if s.inspectorPhase != drawerGone {
		t.Errorf("退场结束后 inspectorPhase = %d，want drawerGone", s.inspectorPhase)
	}
}

// TestInspectorTabSwitchingUpdatesStateAndPersists 锁定队列/歌词/评论/分集四页签切换
// 会同步更新当前状态、兼容标志与持久化设置（InspectorTab / InspectorOpen）。
func TestInspectorTabSwitchingUpdatesStateAndPersists(t *testing.T) {
	s, tt := onlineTester(t, multiPages(), false)
	if err := s.app.MountSettings(filepath.Join(t.TempDir(), "settings.json")); err != nil {
		t.Fatalf("挂载临时设置文件：%v", err)
	}
	partsReady(t, s, tt, 3)

	// 依次切换到队列、评论、分集 3P、歌词。
	cases := []struct {
		click        string
		wantTab      string
		wantDrawer   bool
		wantComments bool
	}{
		{click: "队列", wantTab: app.InspectorTabQueue, wantDrawer: true, wantComments: false},
		{click: "评论", wantTab: app.InspectorTabComments, wantDrawer: false, wantComments: true},
		{click: "分集 3P", wantTab: app.InspectorTabParts, wantDrawer: false, wantComments: false},
		{click: "歌词", wantTab: app.InspectorTabLyrics, wantDrawer: false, wantComments: false},
	}
	for _, tc := range cases {
		if err := tt.Click(tc.click); err != nil {
			t.Fatalf("点不到页签 %q：%v（文字：%q）", tc.click, err, tt.Texts())
		}
		tt.Frame()
		if s.inspectorTab != tc.wantTab {
			t.Errorf("点 %q 后 inspectorTab = %q，want %q", tc.click, s.inspectorTab, tc.wantTab)
		}
		if s.drawerOpen != tc.wantDrawer || s.commentsOpen != tc.wantComments {
			t.Errorf("点 %q 后兼容标志 drawerOpen=%v commentsOpen=%v，want %v/%v",
				tc.click, s.drawerOpen, s.commentsOpen, tc.wantDrawer, tc.wantComments)
		}
		got := s.app.SettingsSnapshot()
		if !got.InspectorOpen || got.InspectorTab != tc.wantTab {
			t.Errorf("点 %q 后设置未落盘：InspectorOpen=%v InspectorTab=%q，want true/%q",
				tc.click, got.InspectorOpen, got.InspectorTab, tc.wantTab)
		}
	}

	// 收起工作栏并验证持久化。
	if err := tt.Click(inspectorCloseLabel); err != nil {
		t.Fatalf("点不到收起按钮 %q：%v（文字：%q）", inspectorCloseLabel, err, tt.Texts())
	}
	tt.Frame()
	if s.inspectorOpen {
		t.Fatal("点收起按钮后工作栏仍开着")
	}
	if s.app.SettingsSnapshot().InspectorOpen {
		t.Error("收起工作栏后 Settings.InspectorOpen 仍为 true")
	}
}

// TestSidebarCollapseResizeAndFooterNavigation 锁定新版左侧栏的折叠/展开、右缘拖拽调宽
// （含持久化与上下限钳制）以及固定底栏「下载管理 / 听歌统计 / 设置」导航。
func TestSidebarCollapseResizeAndFooterNavigation(t *testing.T) {
	b := newTestShell(t, at(1280, 800), withSettings(app.DefaultSettings("")))
	s, tt := b.s, b.tt
	tt.Frame()

	// 1. 顶部折叠按钮 -> 折叠到 68px 并持久化；点品牌区再展开回来。
	if err := tt.Click(sideCollapseLabel); err != nil {
		t.Fatalf("点不到折叠侧栏按钮：%v（文字：%q）", err, tt.Texts())
	}
	tt.Frame()
	if !s.app.SettingsSnapshot().SideMenuCollapsed {
		t.Fatal("点折叠按钮后 SideMenuCollapsed 仍为 false")
	}
	if s.sideDrawnW != tok.SideCollapsedW {
		t.Errorf("折叠后 sideDrawnW = %.0f，want %.0f", s.sideDrawnW, tok.SideCollapsedW)
	}
	if err := tt.Click(sideExpandLabel); err != nil {
		t.Fatalf("折叠后点不到展开侧栏品牌区：%v（文字：%q）", err, tt.Texts())
	}
	tt.Frame()
	if s.app.SettingsSnapshot().SideMenuCollapsed {
		t.Fatal("点展开后 SideMenuCollapsed 仍为 true")
	}

	// 2. 右缘 6px 调宽把手拖拽到 300px 并落盘（验证绝对 X 跟踪，不漂移）。
	grip, ok := tt.Find("调整侧栏宽度")
	if !ok {
		t.Fatalf("找不到侧栏调宽把手，文字有 %q", tt.Texts())
	}
	startX, startY := grip.X+grip.W/2, grip.Y+grip.H/2
	dragFrom(tt, startX, startY, 300, startY)

	gotW := s.app.SettingsSnapshot().SideMenuWidth
	if math.Abs(gotW-300) > 6 {
		t.Errorf("拖到 x=300 松手后 SideMenuWidth = %.1f，want ~300", gotW)
	}
	if math.Abs(float64(s.sideDrawnW)-gotW) > 1 {
		t.Errorf("松手后 sideDrawnW = %.1f，want %.1f", s.sideDrawnW, gotW)
	}

	// 3. 底部工具栏三个入口导航：下载管理 -> 听歌统计 -> 设置。
	for _, nav := range []struct {
		label string
		path  string
	}{
		{"下载管理", downloadListPath},
		{"听歌统计", statsPath},
		{"设置", settingsPath},
	} {
		if err := tt.Click(nav.label); err != nil {
			t.Fatalf("点不到侧栏底栏「%s」：%v（文字：%q）", nav.label, err, tt.Texts())
		}
		tt.Frame()
		if got := s.router.Path(); got != nav.path {
			t.Errorf("点「%s」后停在 %q，want %q", nav.label, got, nav.path)
		}
	}
}
