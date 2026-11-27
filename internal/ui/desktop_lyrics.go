// 桌面悬浮歌词窗口：独立于主窗口 / 迷你播放器 / 刘海的第三伴生窗口。
//
// # 多窗铁律
//
//  1. 视图入口包在 `guardAt("桌面歌词", ...)` 里，每帧最开头调用 `applyFrameTheme`；
//  2. 窗口为 `Transparent: true`，未锁定时自己绘制半透明深色玻璃底与描边，
//     锁定时底与控制栏完全隐藏、只留带深色投影的高对比歌词文字并开启点击穿透；
//  3. 逐窗口通过 `App.AddWake` 登记唤醒，收尾只走 `closePerWindow()`，绝不调 `Close()`
//     （否则会停止正在播放的歌曲与关闭全局设置）；
//  4. 位置通过 `StateKey: "desktop-lyrics"` 持久化，故不设 `DisableResize`。
package ui

import (
	"github.com/ShellMonster/PudMusic/internal/app"
	"github.com/ShellMonster/PudMusic/internal/service/lyrics"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/pud"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/scale"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/space"
	tclean "github.com/ShellMonster/PudMusic/internal/ui/widgets/title"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/tok"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

const (
	desktopLyricsWidth     = 560
	desktopLyricsHeight    = 104
	desktopLyricsMinWidth  = 360
	desktopLyricsMinHeight = 84
	desktopLyricsRadius    = 14
	desktopLyricsBottomGap = 48
)

var (
	desktopLyricsBackdrop = ui.RGBA(15, 17, 22, 0.78)
	desktopLyricsBorder   = ui.RGBA(255, 255, 255, 0.14)
	desktopLyricsShadow   = ui.RGBA(0, 0, 0, 0.85)
	desktopLyricsStroke   = ui.RGBA(0, 0, 0, 0.55)
	desktopLyricsMainInk  = ui.RGB(255, 255, 255)
	desktopLyricsSubInk   = ui.RGBA(255, 255, 255, 0.82)
	desktopLyricsCtrlInk  = ui.RGBA(255, 255, 255, 0.88)
	desktopLyricsPillBg   = ui.RGBA(255, 255, 255, 0.12)
	desktopLyricsPillHov  = ui.RGBA(255, 255, 255, 0.22)
	desktopLyricsDiv      = ui.RGBA(255, 255, 255, 0.18)
)

// desktopLyricsWindow 是桌面悬浮歌词窗口的窄接口，便于无头测试验证点击穿透与生命周期。
type desktopLyricsWindow interface {
	SetIgnoreMouseEvents(ignore bool)
	ShowInactive()
	Hide()
	Close()
	IsDestroyed() bool
	Native() *mygo.Window
}

type desktopLyricsWindowOf struct{ w *mygo.Window }

func (d desktopLyricsWindowOf) SetIgnoreMouseEvents(ignore bool) { d.w.SetIgnoreMouseEvents(ignore) }
func (d desktopLyricsWindowOf) ShowInactive()                    { d.w.ShowInactive() }
func (d desktopLyricsWindowOf) Hide()                            { d.w.Hide() }
func (d desktopLyricsWindowOf) Close()                           { d.w.Close() }
func (d desktopLyricsWindowOf) IsDestroyed() bool                { return d.w.IsDestroyed() }
func (d desktopLyricsWindowOf) Native() *mygo.Window             { return d.w }

// DesktopLyricsWindowOptions 返回桌面悬浮歌词独立窗口的配置：无边框、透明、置顶 Panel，
// 默认 560×104，不设 DisableResize 以确保 macOS StateKey 能记住用户拖动后的位置。
func DesktopLyricsWindowOptions(view func(*ui.Context)) mygo.WindowOptions {
	return mygo.WindowOptions{
		Title:             "布丁音乐桌面歌词",
		Width:             desktopLyricsWidth,
		Height:            desktopLyricsHeight,
		MinWidth:          desktopLyricsMinWidth,
		MinHeight:         desktopLyricsMinHeight,
		Transparent:       true,
		AlwaysOnTop:       true,
		SkipTaskbar:       true,
		Panel:             true,
		Frameless:         true,
		DisableMinimize:   true,
		DisableMaximize:   true,
		DisableFullScreen: true,
		DisableShadow:     true,
		StateKey:          "desktop-lyrics",
		Content:           ui.View(view),
	}
}

// desktopLyricsFirstPosition 计算桌面歌词首次显示时的默认位置（工作区底部居中）。
func desktopLyricsFirstPosition(work mygo.Rectangle) (x, y int) {
	if work.Width <= 0 || work.Height <= 0 {
		return 0, 0
	}
	x = work.X + (work.Width-desktopLyricsWidth)/2
	y = work.Y + work.Height - desktopLyricsHeight - desktopLyricsBottomGap
	if y < work.Y {
		y = work.Y
	}
	return x, y
}

// NewDesktopLyrics 创建桌面悬浮歌词窗口外壳，与主窗口共享同一个 App、封面缓存与快捷键存储。
func NewDesktopLyrics(a *app.App, main *Shell) *Shell {
	s := newShellWithImages(a, "")
	s.presence.update(func(p *windowPresence) { p.freeWhileBlurred = true })
	if main != nil {
		s.adoptShared(main)
	}
	s.draw = s.guardAt("桌面歌词", s.viewDesktopLyrics)
	return s
}

// newDesktopLyricsShell 在主外壳上创建或复用唯一的桌面歌词子外壳（不建原生窗口）。
func (s *Shell) newDesktopLyricsShell() *Shell {
	if s.main != nil {
		return s.main.newDesktopLyricsShell()
	}
	if s.desktopLyrics != nil {
		return s.desktopLyrics
	}
	dl := NewDesktopLyrics(s.app, s)
	dl.main = s
	s.desktopLyrics = dl
	dl.bindDesktopLyricsWindow()
	return dl
}

// bindDesktopLyricsWindow 登记桌面歌词窗口的逐窗口唤醒句柄（幂等）。
func (s *Shell) bindDesktopLyricsWindow() {
	if s.wakeRemove != nil {
		return
	}
	s.wakeRemove = s.app.AddWake(s.wake.invalidate)
}

// openDesktopLyrics 打开桌面悬浮歌词窗口（不影响主窗口或迷你播放器）。
func (s *Shell) openDesktopLyrics() {
	if s.main != nil {
		s.main.openDesktopLyrics()
		return
	}
	if s.desktopLyrics == nil {
		s.newDesktopLyricsShell()
		s.ensureDesktopLyricsWindow()
		return
	}
	if w := s.desktopLyrics.dlWin; w != nil && !w.IsDestroyed() {
		w.ShowInactive()
	}
}

// ensureDesktopLyricsWindow 在事件循环就绪后创建桌面歌词原生窗口。
func (s *Shell) ensureDesktopLyricsWindow() {
	dl := s.desktopLyrics
	mygo.App.WhenReady(func() {
		if dl == nil || s.desktopLyrics != dl || dl.dlWin != nil {
			return
		}
		opts := DesktopLyricsWindowOptions(dl.View)
		work := mygo.Screen.PrimaryDisplay().WorkArea
		opts.X, opts.Y = desktopLyricsFirstPosition(work)
		w := mygo.NewWindow(opts)
		dl.attachDesktopLyricsWindow(w)
	})
}

// attachDesktopLyricsWindow 将原生窗口挂到桌面歌词外壳上。
func (s *Shell) attachDesktopLyricsWindow(w *mygo.Window) {
	s.attachDesktopLyricsWindowTo(desktopLyricsWindowOf{w: w})
}

// attachDesktopLyricsWindowTo 将实现 desktopLyricsWindow 接口的窗口挂到外壳上。
func (s *Shell) attachDesktopLyricsWindowTo(w desktopLyricsWindow) {
	if w == nil {
		return
	}
	native := w.Native()
	s.win = native
	s.dlWin = w
	s.dlWinPassingKnown = false
	s.bindDesktopLyricsWindow()

	locked, _ := s.desktopLyricsPrefs()
	s.applyDesktopLyricsClickThrough(locked)

	if native == nil {
		return
	}
	s.watchWindow(native)
	native.OnClosed(func() {
		if s.win == native {
			s.win = nil
		}
		if _, ok := s.dlWin.(desktopLyricsWindowOf); ok {
			s.dlWin = nil
		}
		s.releaseDesktopLyrics()
		if s.main != nil && s.main.desktopLyrics == s {
			s.main.desktopLyrics = nil
			if !s.main.quitting {
				s.main.dlCachedOpen = false
				_, _ = s.main.app.UpdateSettings(func(set *app.Settings) {
					set.DesktopLyricsOpen = false
				})
				s.main.refreshMenuChecked(s.main.app.Snapshot())
			}
		}
	})
}

// releaseDesktopLyrics 只清理桌面歌词窗口自身资源，绝不调 Shell.Close()。
func (s *Shell) releaseDesktopLyrics() {
	s.closePerWindow()
}

// dropDesktopLyrics 关掉桌面悬浮歌词窗口并释放逐窗口资源，返回之前是否开着。
func (s *Shell) dropDesktopLyrics() bool {
	if s.main != nil {
		return s.main.dropDesktopLyrics()
	}
	dl := s.desktopLyrics
	if dl == nil {
		return false
	}
	s.desktopLyrics = nil
	dl.main = nil
	if w := dl.dlWin; w != nil && !w.IsDestroyed() {
		w.Close()
		if w.Native() == nil {
			dl.releaseDesktopLyrics()
		}
		return true
	}
	if w := dl.win; w != nil && !w.IsDestroyed() {
		w.Close()
		return true
	}
	dl.releaseDesktopLyrics()
	return true
}

// applyDesktopLyricsClickThrough 按锁定态同步窗口点击穿透（有变化时才下发）。
func (s *Shell) applyDesktopLyricsClickThrough(locked bool) {
	if s.dlWin == nil || s.dlWin.IsDestroyed() {
		return
	}
	if s.dlWinPassingKnown && s.dlWinPassing == locked {
		return
	}
	s.dlWinPassingKnown = true
	s.dlWinPassing = locked
	s.dlWin.SetIgnoreMouseEvents(locked)
}

// desktopLyricsPrefs 读取当前生效的锁定状态与行数（1 或 2）。
func (s *Shell) desktopLyricsPrefs() (locked bool, lines int) {
	main := s.mainShell()
	if main.dlFallbackActive {
		lines = main.dlFallbackLines
		if lines != 1 {
			lines = app.DefaultDesktopLyricsLines
		}
		return main.dlCachedLocked, lines
	}
	set := s.app.SettingsSnapshot()
	lines = set.DesktopLyricsLines
	if lines != 1 {
		lines = app.DefaultDesktopLyricsLines
	}
	return set.DesktopLyricsLocked, lines
}

// desktopLyricsOpenNow 零分配返回桌面歌词是否处于打开状态（供顶栏和菜单每帧刷新调用）。
func (s *Shell) desktopLyricsOpenNow() bool {
	main := s.mainShell()
	return main.desktopLyrics != nil || main.dlCachedOpen
}

// desktopLyricsLockedNow 零分配返回桌面歌词是否处于锁定穿透状态（供菜单每帧刷新调用）。
func (s *Shell) desktopLyricsLockedNow() bool {
	return s.mainShell().dlCachedLocked
}

// syncDesktopLyricsWindow 将设置中的桌面歌词开关与锁定态同步到伴生窗口。
func (s *Shell) syncDesktopLyricsWindow() {
	if s.main != nil {
		s.main.syncDesktopLyricsWindow()
		return
	}
	set := s.app.SettingsSnapshot()
	if !s.dlFallbackActive {
		s.dlCachedOpen = set.DesktopLyricsOpen
		s.dlCachedLocked = set.DesktopLyricsLocked
	}
	open := s.dlCachedOpen
	locked := s.dlCachedLocked
	if open {
		if s.desktopLyrics == nil {
			s.openDesktopLyrics()
		} else if w := s.desktopLyrics.dlWin; w != nil && !w.IsDestroyed() {
			w.ShowInactive()
		}
		if s.desktopLyrics != nil {
			s.desktopLyrics.applyDesktopLyricsClickThrough(locked)
			s.desktopLyrics.wake.invalidate()
		}
		return
	}
	if s.desktopLyrics != nil {
		s.dropDesktopLyrics()
	}
}

// toggleDesktopLyrics 开关桌面悬浮歌词窗口，并将状态写入持久化设置。
func (s *Shell) toggleDesktopLyrics() {
	if s.main != nil {
		s.main.toggleDesktopLyrics()
		return
	}
	nextOpen := !s.desktopLyricsOpenNow()
	if _, err := s.app.UpdateSettings(func(set *app.Settings) {
		set.DesktopLyricsOpen = nextOpen
	}); err != nil {
		// 设置尚未挂载（如无头单测未挂 SettingsStore）：退回到外壳本地状态。
		s.dlFallbackActive = true
		s.dlCachedOpen = nextOpen
		if s.dlFallbackLines == 0 {
			s.dlFallbackLines = app.DefaultDesktopLyricsLines
		}
	} else {
		s.dlFallbackActive = false
	}
	s.syncDesktopLyricsWindow()
	st := s.app.Snapshot()
	s.refreshMenuChecked(st)
	s.refreshTrayMenu(st)
	s.wake.invalidate()
}

// setDesktopLyricsOpen 明确设置桌面悬浮歌词开或关。
func (s *Shell) setDesktopLyricsOpen(open bool) {
	if s.main != nil {
		s.main.setDesktopLyricsOpen(open)
		return
	}
	if s.desktopLyricsOpenNow() == open {
		return
	}
	s.toggleDesktopLyrics()
}

// toggleDesktopLyricsLock 切换桌面歌词锁定穿透态。
func (s *Shell) toggleDesktopLyricsLock() {
	if s.main != nil {
		s.main.toggleDesktopLyricsLock()
		return
	}
	curLocked, _ := s.desktopLyricsPrefs()
	nextLocked := !curLocked
	if _, err := s.app.UpdateSettings(func(set *app.Settings) {
		set.DesktopLyricsLocked = nextLocked
	}); err != nil {
		s.dlFallbackActive = true
		s.dlCachedLocked = nextLocked
		if s.dlFallbackLines == 0 {
			s.dlFallbackLines = app.DefaultDesktopLyricsLines
		}
	} else {
		s.dlFallbackActive = false
	}
	s.syncDesktopLyricsWindow()
	st := s.app.Snapshot()
	s.refreshMenuChecked(st)
	s.refreshTrayMenu(st)
	s.wake.invalidate()
}

// toggleDesktopLyricsLines 在单行（1）与双行（2）之间切换桌面歌词显示行数。
func (s *Shell) toggleDesktopLyricsLines() {
	if s.main != nil {
		s.main.toggleDesktopLyricsLines()
		return
	}
	_, curLines := s.desktopLyricsPrefs()
	nextLines := 1
	if curLines == 1 {
		nextLines = 2
	}
	if _, err := s.app.UpdateSettings(func(set *app.Settings) {
		set.DesktopLyricsLines = nextLines
	}); err != nil {
		s.dlFallbackActive = true
		s.dlFallbackLines = nextLines
	} else {
		s.dlFallbackActive = false
	}
	if s.desktopLyrics != nil {
		s.desktopLyrics.wake.invalidate()
	}
	s.wake.invalidate()
}

// desktopLyricsContent 计算当前帧桌面歌词的主行、副行与逐字卡拉OK行数据。
func desktopLyricsContent(st app.State, snap app.LyricsSnapshot, lines int) (mainText, subText string, row lyrics.Row, at int64, hasRow bool) {
	now := lyricNow(st.Position, snap.OffsetMS)
	active := lyrics.ActiveAt(snap.Rows, now)
	if active >= 0 {
		r := snap.Rows[active]
		mainText = r.Text
		if lines >= 2 {
			switch {
			case r.Translation != "":
				subText = r.Translation
			case active+1 < len(snap.Rows):
				subText = snap.Rows[active+1].Text
			}
		}
		return mainText, subText, r, now.Milliseconds(), true
	}
	if st.HasTrack {
		mainText = tclean.Clean(st.Title).Title
		if mainText == "" {
			mainText = st.Title
		}
		if lines >= 2 {
			if st.Artist != "" {
				subText = st.Artist
			} else {
				subText = "暂无同步歌词"
			}
		}
		return mainText, subText, lyrics.Row{}, 0, false
	}
	mainText = nothingPlaying.Title
	if lines >= 2 {
		subText = "打开歌曲后同步显示歌词"
	}
	return mainText, subText, lyrics.Row{}, 0, false
}

// viewDesktopLyrics 绘制桌面悬浮歌词窗口的每一帧。
func (s *Shell) viewDesktopLyrics(c *ui.Context) {
	// 铁律二：每帧第一件事应用主题，确保深浅与强调色预设实时生效。
	s.applyFrameTheme(c)
	s.images.BeginFrame(c.Now())
	s.viewShortcuts(c)
	s.drainMainLikedResults()

	c.Root().Background(ui.Transparent)

	st := s.app.Snapshot()
	snap := s.app.Lyrics()
	locked, lines := s.desktopLyricsPrefs()
	s.applyDesktopLyricsClickThrough(locked)

	accent := tok.OfFull(c.Theme()).Accent
	mainText, subText, row, atMS, hasRow := desktopLyricsContent(st, snap, lines)

	root := ui.Column(c).Key("dlyrics-root").Fill().Radius(desktopLyricsRadius).Clip().
		Padding(space.Px8, space.Px16).AlignItems(ui.Center).Justify(ui.Center).Gap(space.Px4)
	if !locked {
		root = root.Background(desktopLyricsBackdrop).
			Border(1, desktopLyricsBorder).
			DragWindow()
	} else {
		root = root.Background(ui.Transparent)
	}

	root.Children(func() {
		if !locked {
			pud.WithFull(func() {
				s.viewDesktopLyricsControls(c, st, lines)
			})
		}

		ui.Column(c).Key("dlyrics-body").FillWidth().AlignItems(ui.Center).Justify(ui.Center).Gap(space.Px2).
			Children(func() {
				mainSize := scale.Font(c, 20)
				if hasRow {
					at := lyricNow(st.Position, snap.OffsetMS)
					if spans, ok := karaokeSpans(row, at, mainSize, 700, "", accent, desktopLyricsMainInk); ok {
						ui.RichText(c, spans...).Key("dlyrics-main-karaoke").
							FixedLineHeight(28).TextAlign(ui.Center).
							TextShadow(0, 2, 6, desktopLyricsShadow).
							TextStroke(0.8, desktopLyricsStroke)
					} else {
						ui.Text(c, mainText).Key("dlyrics-main").
							FontSize(mainSize).FontWeight(700).FixedLineHeight(28).
							TextColor(desktopLyricsMainInk).TextAlign(ui.Center).
							MaxLines(1).Ellipsis("…").
							TextShadow(0, 2, 6, desktopLyricsShadow).
							TextStroke(0.8, desktopLyricsStroke)
					}
					_ = atMS
				} else {
					ui.Text(c, mainText).Key("dlyrics-main").
						FontSize(mainSize).FontWeight(700).FixedLineHeight(28).
						TextColor(desktopLyricsMainInk).TextAlign(ui.Center).
						MaxLines(1).Ellipsis("…").
						TextShadow(0, 2, 6, desktopLyricsShadow).
						TextStroke(0.8, desktopLyricsStroke)
				}

				if lines >= 2 && subText != "" {
					ui.Text(c, subText).Key("dlyrics-sub").
						FontSize(scale.Font(c, scale.Size13)).FontWeight(500).FixedLineHeight(19).
						TextColor(desktopLyricsSubInk).TextAlign(ui.Center).
						MaxLines(1).Ellipsis("…").
						TextShadow(0, 1, 4, desktopLyricsShadow)
				}
			})
	})
}

// viewDesktopLyricsControls 绘制解锁态顶部的紧凑微控制栏（播放控制、单/双行、锁定穿透、关闭）。
func (s *Shell) viewDesktopLyricsControls(c *ui.Context, st app.State, lines int) {
	ui.Row(c).Key("dlyrics-ctrl").Height(24).Gap(space.Px4).AlignItems(ui.Center).Justify(ui.Center).
		Children(func() {
			if desktopLyricsMiniIconBtn(c, "dl-prev", "prev", "上一首", !s.app.CanPrev()).Clicked() {
				s.app.Prev()
				s.refreshDockMenuFromApp()
			}
			playIcon := "play"
			if st.Playing {
				playIcon = "pause"
			}
			if desktopLyricsMiniIconBtn(c, "dl-play", playIcon, transportLabel(st.Playing), !st.HasTrack && !st.Playing).Clicked() {
				s.runShortcut("togglePlay")
			}
			if desktopLyricsMiniIconBtn(c, "dl-next", "next", "下一首", !s.app.CanNext()).Clicked() {
				s.app.Next()
				s.refreshDockMenuFromApp()
			}

			ui.Box(c).Key("dl-div-1").Size(1, 12).Margin(space.None, space.Px4, space.None, space.Px4).Background(desktopLyricsDiv)

			linesText := "双行"
			if lines == 1 {
				linesText = "单行"
			}
			if desktopLyricsPillBtn(c, "dl-lines", "", linesText, linesText).Clicked() {
				s.toggleDesktopLyricsLines()
			}
			if desktopLyricsPillBtn(c, "dl-lock", "lock", "锁定穿透", "锁定穿透").Clicked() {
				s.toggleDesktopLyricsLock()
			}

			ui.Box(c).Key("dl-div-2").Size(1, 12).Margin(space.None, space.Px2, space.None, space.Px2).Background(desktopLyricsDiv)

			if desktopLyricsMiniIconBtn(c, "dl-close", "x", "关闭桌面歌词", false).Clicked() {
				s.setDesktopLyricsOpen(false)
			}
		})
}

// 桌面悬浮歌词微控条按钮的固定几何尺寸：
// 圆形图标键与胶囊按钮属于独立浮窗形状，刻意不随全局主题圆角变化。
const (
	desktopLyricsMiniBtnSize = 24
	desktopLyricsPillHeight  = 22
)

func desktopLyricsMiniIconBtn(c *ui.Context, key, icon, label string, disabled bool) ui.Element {
	b := ui.ButtonBase(c).Key(key).Size(desktopLyricsMiniBtnSize, desktopLyricsMiniBtnSize).
		Radius(desktopLyricsMiniBtnSize / 2).
		AlignItems(ui.Center).Justify(ui.Center).Shrink(0).
		FocusRing(false).Label(label).Disabled(disabled)
	if disabled {
		b = b.Opacity(0.35)
	} else if b.Hovered() {
		b = b.Background(desktopLyricsPillHov)
	}
	b.Children(func() {
		ui.Icon(c, pud.Icon(icon)).FontSize(13).TextColor(desktopLyricsCtrlInk)
	})
	return b
}

func desktopLyricsPillBtn(c *ui.Context, key, icon, text, label string) ui.Element {
	b := ui.ButtonBase(c).Key(key).Height(desktopLyricsPillHeight).PaddingX(space.Px8).
		Radius(desktopLyricsPillHeight / 2).
		Gap(space.Px4).AlignItems(ui.Center).Justify(ui.Center).Shrink(0).
		FocusRing(false).Label(label)
	bg := desktopLyricsPillBg
	if b.Hovered() {
		bg = desktopLyricsPillHov
	}
	b = b.Background(bg)
	b.Children(func() {
		if icon != "" {
			ui.Icon(c, pud.Icon(icon)).FontSize(11).TextColor(desktopLyricsCtrlInk)
		}
		ui.Text(c, text).FontSize(11).FontWeight(500).TextColor(desktopLyricsCtrlInk).SingleLine()
	})
	return b
}
