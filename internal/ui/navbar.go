// 顶栏（PC 声学工作台原型 `.topbar`）：极简统一顶栏。
//
// 高 `tok.TopH`（52），左右内边距 20，缝 12；仅在主内容区滚过 4px 时在底边露出 1px `p.Line`。
// 从左到右：后退 / 前进、统一搜索框（含 `⌘K` 命令面板入口与即时搜索浮层）、弹性空白、
// 浅/深色快速切换、迷你播放器开关、用户头像胶囊（未登录时为主色「扫码登录」按钮）。
//
// 动态未读轮询仍在 `underlay.go` 的 `syncFeedDot` 中每帧驱动，用于点亮侧栏「关注动态」的主色点；
// 顶栏不再重复摆单独的铃铛图标。
package ui

import (
	"github.com/ShellMonster/PudMusic/internal/app"
	"github.com/ShellMonster/PudMusic/internal/notice"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/pud"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/space"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/tok"
	"github.com/egoist/mygo/ui"
)

const (
	navBackLabel    = "后退"
	navForwardLabel = "前进"
	// navMinHeight 是顶栏高，单一真源对齐 tok.TopH（52，原型 `--top-h`）。
	navMinHeight = tok.TopH
)

// viewNav 是顶栏。
func (s *Shell) viewNav(c *ui.Context) {
	back := func() { s.clearToasts(); s.crash = nil }
	bar := c.TitleBar()

	nav := ui.Row(c).Key("nav").Height(max(bar.Height, tok.TopH)).
		Padding(space.None, bar.Right+space.Px20, space.None, space.Px20).
		Gap(space.Px12).AlignItems(ui.Center)
	if !s.searchSuggest && !s.avatarMenuOpen {
		nav = nav.DragWindow()
	}
	// 平时下边框透明，内容区滚过 4px 才露出 1px `p.Line`。
	if s.pageScrolled() {
		line := tok.Of(c.Theme()).Line
		nav = nav.DrawOver(func(pp *ui.Painter, r ui.Rect) {
			pp.Fill(ui.Rect{X: r.X, Y: r.Y + r.H - 1, W: r.W, H: 1}, line, 0)
		})
	}
	nav.Children(func() {
		ui.Row(c).Key("nav-arrows").Gap(space.Px2).AlignItems(ui.Center).Shrink(0).Children(func() {
			s.viewNavBack(c, back)
			s.viewNavForward(c, back)
		})
		searchSlot := ui.Row(c).Key("nav-search-slot").Grow(1).Shrink(1).MinWidth(0).AlignItems(ui.Center)
		if !s.searchSuggest && !s.avatarMenuOpen {
			searchSlot = searchSlot.DragWindow()
		}
		searchSlot.Children(func() {
			s.viewSearchBox(c)
		})
		ui.Row(c).Key("nav-actions").Gap(space.Px6).AlignItems(ui.Center).Shrink(0).Children(func() {
			themeIcon, themeTip := "moon", "切换到深色"
			if c.Theme().Dark {
				themeIcon, themeTip = "sun", "切换到浅色"
			}
			if s.withTip(c, pud.IconBtn(c, "nav-theme-btn", themeIcon, themeTip, pud.IconOpts{}), themeTip).Clicked() {
				s.toggleDarkLight(c.Theme().Dark)
			}
			if s.withTip(c, pud.IconBtn(c, "nav-dlyrics-btn", "lyrics", "桌词", pud.IconOpts{On: s.desktopLyricsOpenNow()}), "桌面悬浮歌词").Clicked() {
				s.toggleDesktopLyrics()
			}
			if s.withTip(c, pud.IconBtn(c, "nav-mini-btn", "mini", "迷你", pud.IconOpts{}), "迷你播放器").Clicked() {
				s.toggleMiniPlayer()
			}
			s.viewAvatar(c)
		})
	})
}

// toggleDarkLight 是顶栏上的深浅切换：把设置里的主题模式落成和现在相反的那一档。
func (s *Shell) toggleDarkLight(nowDark bool) {
	mode := app.ThemeModeDark
	if nowDark {
		mode = app.ThemeModeLight
	}
	if _, err := s.app.UpdateSettings(func(st *app.Settings) { st.ThemeMode = mode }); err != nil {
		s.addToast("主题存不住："+err.Error(), notice.Danger)
	}
	s.wake.invalidate()
}

// viewNavBack 是后退键。
func (s *Shell) viewNavBack(c *ui.Context, back func()) {
	b := pud.IconBtn(c, "nav-back", "left", navBackLabel, pud.IconOpts{Disabled: !s.router.CanGoBack()})
	if s.withTip(c, b, navBackLabel).Clicked() {
		back()
		s.router.Back()
	}
}

// viewNavForward 是前进键。
func (s *Shell) viewNavForward(c *ui.Context, back func()) {
	b := pud.IconBtn(c, "nav-forward", "right", navForwardLabel, pud.IconOpts{Disabled: !s.router.CanGoForward()})
	if s.withTip(c, b, navForwardLabel).Clicked() {
		back()
		s.router.Forward()
	}
}
