// 侧栏（PC 声学工作台原型 `.sidebar`）：可调宽 / 可折叠的分组导航 + 收藏夹 + 固定底栏。
//
// 展开宽 190..340（默认 236），收起宽 68（`app.Settings.SideMenuWidth` /
// `SideMenuCollapsed` 持久化，窗口宽 ≤ 1024 自动收起）。右缘一条 6px 拖拽调宽把手，
// 遵循 MyGo 拖动铁律：用 `Dragged()` 判按住、`side.PointerPosition()` 取绝对 X，
// 不碰 `Dragging()` 也不累加位移。
//
// 导航按三组排布：
//   - 探索：探索首页（`/`）、关注动态（`/dynamic-feed`，同时高亮 `/follow` 与 `/user/*`，有新动态亮主色点）
//   - 我的音乐：♥ 我喜欢的（跳转绑定歌单或弹出绑定框）、本地音乐、最近播放、稍后再看
//   - 我的歌单：可折叠的「自建收藏夹」（含 + 新建）与「收藏的合集」
//
// 底部固定栏：左下载管理/下载中胶囊（`/download-list`），右听歌统计（`/stats`）与设置（`/settings`）。
package ui

import (
	"fmt"
	"math"
	"runtime"
	"slices"
	"strconv"
	"strings"

	"github.com/ShellMonster/PudMusic/internal/app"
	"github.com/ShellMonster/PudMusic/internal/notice"
	"github.com/ShellMonster/PudMusic/internal/service/download"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/hover"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/motion"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/pud"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/scale"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/space"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/tok"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/typo"
	"github.com/egoist/mygo/ui"
)

const (
	// sideIconSize 是导航图标的边长（原型 `.nav-item svg { 16px }`）。
	sideIconSize = tok.IconSm
	// sideNavRowH 是侧栏导航行高（原型 `.nav-item { height: 36px }`）。
	sideNavRowH = 36
	// sideCollapsedNavW / sideCollapsedNavH 是收起态居中图标按钮尺寸（原型 44×40）。
	sideCollapsedNavW = 44
	sideCollapsedNavH = 40
	// sideIconCell 是收起后收藏夹行的命中高度。
	sideIconCell = 40
	// sideResizerW 是右缘拖拽调宽把手宽（原型 `.side-resizer { width: 6px }`）。
	sideResizerW = 6
	// sideCollapseLabel / sideExpandLabel 是折叠/展开侧栏控件的无障碍名字。
	sideCollapseLabel = "折叠侧栏"
	sideExpandLabel   = "展开侧栏"
)

// sideCollapsedAt 报侧栏这一帧是不是收起的：设置里的开关，或窗口宽 ≤ 1024。
func sideCollapsedAt(st app.Settings, winW float32) bool {
	return st.SideMenuCollapsed || (winW > 0 && winW <= tok.AutoCollapseBelow)
}

// sideTargetWidth 是**只看设置**时侧栏该多宽（190..340 或 68）。
func sideTargetWidth(st app.Settings) float64 {
	if st.SideMenuCollapsed {
		return app.CollapsedSideMenuWidth
	}
	if st.SideMenuWidth > 0 {
		return app.ClampSideMenuWidth(st.SideMenuWidth)
	}
	return app.DefaultSideMenuWidth
}

// sideDragWidth 把拖动中的原始宽度折算为：当前绘制宽、松手落盘宽与是否折叠。
func sideDragWidth(raw float64) (view, persist float64, collapsed bool) {
	v := min(max(raw, app.CollapsedSideMenuWidth), app.MaxSideMenuWidth)
	persist = max(v, app.MinSideMenuWidth)
	if v < app.MinSideMenuWidth {
		return app.CollapsedSideMenuWidth, persist, true
	}
	return v, persist, false
}

// sideDrawnWidth 是**这一帧左右常驻工作栏合计占多宽**（左侧栏 + 宽窗内联停靠的右侧 Context Rail）。
// 内容区（`spaceContentWidth` / `pudPage` / `loginprompt`）用 `winW - sideDrawnWidth(st)` 算中心舞台宽度。
func (s *Shell) sideDrawnWidth(st app.Settings) float32 {
	sideW := s.sideDrawnW
	if sideW <= 0 {
		sideW = float32(sideTargetWidth(st))
	}
	return sideW + s.inspectorDrawnW
}

// viewSide 是左侧栏。
func (s *Shell) viewSide(c *ui.Context, st app.State) {
	settings := s.app.SettingsSnapshot()
	p := tok.Of(c.Theme())
	winW, _ := c.Size()

	target := sideTargetWidth(settings)
	collapsed := sideCollapsedAt(settings, winW)
	w := float32(target)
	if collapsed {
		w = tok.SideCollapsedW
	}
	if s.sideDragging {
		collapsed = s.sideWidth < app.MinSideMenuWidth
		w = float32(s.sideWidth)
	}
	// 🔴 记下这一帧真正参与布局的宽（内容区、横幅、设置页拿它算宽）。
	s.sideDrawnW = w

	side := ui.Column(c).Key("side")
	// 焦点在侧栏里的任何一处按 ↓，就把焦点交给内容区。
	side.Bind(&s.sideHandle)
	if side.Shortcut(0, ui.KeyDown) {
		s.focusContent()
	}
	side.Width(w).AlignSelf(ui.Stretch).Background(p.Side).
		BorderWidth(0, 1, 0, 0).BorderColor(p.Line).
		Children(func() {
			s.viewSideChrome(c, collapsed)
			s.viewSideBrand(c, st, collapsed)
			// 导航和收藏夹一起滚（原型 `.side-scroll`）。
			sideScroll := ui.Scroll(c).Key("side-scroll").Grow(1).FillWidth()
			sideScroll.Children(func() {
				padX := float32(space.Px10)
				if collapsed {
					padX = space.None
				}
				ui.Column(c).FillWidth().Padding(space.None, padX, space.Px12, padX).Children(func() {
					s.viewSideMenu(c, settings, collapsed)
					s.viewFavorites(c, settings, collapsed)
				})
			})
			s.viewSideFooter(c, settings, collapsed)

			// 6px 右缘调宽把手：绝对定位在侧栏右沿内部，避免被右侧内容列遮挡。
			resizer := ui.Box(c).Key("side-resizer").Label("调整侧栏宽度").
				Absolute().Top(0).Right(0).Bottom(0).Width(sideResizerW).
				Cursor(ui.CursorResizeColumn)
			if resizer.Hovered() || s.sideDragging {
				resizer.Background(p.Accent.Alpha(0.35))
			}
			s.sideTrackDrag(side, resizer, float64(w))
		})
}

// sideTrackDrag 跟踪右缘调宽把手的拖动状态。
//
// ⚠️ 遵循 MyGo 拖动铁律：
//   - 用 `Dragged()` 判按住（不用 `Dragging()`，不用 `Pressed()`）；
//   - 用 `side.PointerPosition()` 取相对侧栏左缘（即窗口左缘 x=0）的绝对 X，
//     绝不累加 `Dragged()` 位移（单帧多 pass 会重复累加）。
func (s *Shell) sideTrackDrag(side, grip ui.Element, currentW float64) {
	_, _, held := grip.Dragged()
	if !held {
		if s.sideDragging {
			s.sideDragging = false
			s.commitSideWidth()
		}
		return
	}
	x, _, _ := side.PointerPosition()
	if !s.sideDragging {
		s.sideDragging = true
		s.sideDragFromX = x
		s.sideDragFromWidth = currentW
	}
	s.sideWidth, _, _ = sideDragWidth(s.sideDragFromWidth + float64(x-s.sideDragFromX))
}

// commitSideWidth 在松手那一刻把侧栏宽度与折叠态落盘。
func (s *Shell) commitSideWidth() {
	_, persist, collapsed := sideDragWidth(s.sideWidth)
	if _, err := s.app.UpdateSettings(func(st *app.Settings) {
		st.SideMenuCollapsed = collapsed
		st.SideMenuWidth = persist
	}); err != nil {
		s.addToast("侧栏宽度存不住："+err.Error(), notice.Danger)
	}
	s.refreshMenuChecked(s.app.Snapshot())
	s.wake.invalidate()
}

// viewSideChrome 是侧栏顶部的窗口栏：macOS 非全屏时给红黄绿交通灯留位，右侧放折叠按钮。
func (s *Shell) viewSideChrome(c *ui.Context, collapsed bool) {
	h := s.sideBrandTopPad()
	if h == 0 {
		h = 36
	}
	row := ui.Row(c).Key("side-chrome").FillWidth().Height(h).Shrink(0).
		Padding(space.None, space.Px10, space.None, space.Px14).
		AlignItems(ui.Center).Justify(ui.End).DragWindow()
	row.Children(func() {
		if collapsed {
			return
		}
		btn := pud.IconBtn(c, "side-collapse-btn", "left", sideCollapseLabel, pud.IconOpts{Row: true, Size: tok.IconSm})
		if s.withMenuTip(c, btn, sideCollapseLabel).Clicked() {
			s.toggleSidebar()
		}
	})
}

// viewSideBrand 是左上角品牌区（原型 `.brand-wrap`）：28×28 唱片标志 +「布丁音乐」+ `PUDMUSIC`。
// 收起态只剩居中的唱片标志；点击品牌块可展开/收起侧栏。
func (s *Shell) viewSideBrand(c *ui.Context, st app.State, collapsed bool) {
	p := tok.Of(c.Theme())
	label := sideCollapseLabel
	if collapsed {
		label = sideExpandLabel
	}
	btn := ui.ButtonBase(c).Key("side-brand").Label(label).FillWidth().Shrink(0).
		AlignItems(ui.Center).Gap(space.Px10).Cursor(ui.CursorPointer)
	if collapsed {
		btn = btn.Padding(space.Px4, space.None, space.Px12, space.None).Justify(ui.Center)
	} else {
		btn = btn.Padding(space.Px4, space.Px14, space.Px12, space.Px14).Justify(ui.Start)
	}
	btn.Children(func() {
		mark := ui.Box(c).Key("side-brand-mark").Size(28, 28).Shrink(0)
		moving := st.Playing && !motion.Reduced(c)
		var phase func(*ui.Painter) float32
		if moving {
			phase = hover.CycleRate(mark, motion.CoverSpinPeriod, 30)
		} else {
			hover.RestartCycle(mark)
		}
		visible := hover.VisibleFlag()
		mark.Draw(func(pp *ui.Painter, r ui.Rect) {
			if phase == nil || !visible.Load() {
				drawSideBrandMark(pp, r, p, 0, false)
				return
			}
			drawSideBrandMark(pp, r, p, phase(pp), true)
		})
		if collapsed {
			return
		}
		ui.Column(c).AlignItems(ui.Start).Children(func() {
			ui.Text(c, appName).FontSize(scale.Font(c, scale.Size14)).FontWeight(700).
				TextColor(p.Text).SingleLine()
			typo.Mono(ui.Text(c, "PUDMUSIC")).FontSize(10).LetterSpacing(1.4).
				TextColor(p.Text3).SingleLine()
		})
	})
	if collapsed {
		s.sideItemTip(c, btn, sideExpandLabel)
	}
	if btn.Clicked() {
		s.toggleSidebar()
	}
}

// drawSideBrandMark 画唱片标志，按矩形尺寸等比缩放（28×28 / 32×32 均适配）。
func drawSideBrandMark(p *ui.Painter, r ui.Rect, pal tok.Palette, phase float32, moving bool) {
	sc := r.W / 32
	if sc <= 0 {
		sc = 1
	}
	cx := r.X + r.W/2
	cy := r.Y + r.H/2
	circle := func(radius float32, col ui.Color) {
		rad := radius * sc
		p.Fill(ui.Rect{X: cx - rad, Y: cy - rad, W: 2 * rad, H: 2 * rad}, col, rad)
	}
	ring := func(radius float32, col ui.Color) {
		rad := radius * sc
		p.Stroke(ui.Rect{X: cx - rad, Y: cy - rad, W: 2 * rad, H: 2 * rad}, col, rad, max(1, sc))
	}
	circle(15, pal.PrimaryBg)
	groove, disc := pal.PrimaryFg.Alpha(0.28), float32(6)
	var pulse float32
	if moving {
		beatPos := phase * float32(motion.BrandBeatsPerTurn)
		beatIndex := int(math.Floor(float64(beatPos))) % motion.BrandBeatsPerTurn
		beat := beatPos - float32(math.Floor(float64(beatPos)))
		pulse = float32(math.Exp(-3 * float64(beat)))
		amp := float32(1.2)
		if beatIndex != 0 {
			amp = 0.9
		}
		glow := pulse * (amp / 1.2)
		groove = pal.PrimaryFg.Alpha(0.28 + 0.18*glow)
		disc = 6 + amp*pulse
	}
	ring(12, groove)
	ring(9.5, groove)
	circle(disc, pal.Accent)
	circle(1.6, pal.PrimaryBg)
	if !moving {
		return
	}
	const (
		orbit = 11.0
		trail = 12
		step  = 0.012
	)
	wrap := func(v float32) float32 { return v - float32(math.Floor(float64(v))) }
	dotAt := func(ph float32) (float32, float32) {
		ang := float64(ph) * 2 * math.Pi
		return float32(math.Sin(ang)) * orbit * sc, -float32(math.Cos(ang)) * orbit * sc
	}
	for i := trail; i >= 1; i-- {
		ph := wrap(phase - float32(i)*step)
		k := float32(i) / trail
		rad := 1.3 * (1 - 0.55*k) * sc
		alpha := 0.5*(1-k)*(1-k) + 0.02
		dx, dy := dotAt(ph)
		p.Fill(ui.Rect{X: cx + dx - rad, Y: cy + dy - rad, W: 2 * rad, H: 2 * rad}, pal.Accent.Alpha(alpha), rad)
	}
	dx, dy := dotAt(phase)
	rad := (1.4 + 0.2*pulse) * sc
	p.Fill(ui.Rect{X: cx + dx - rad, Y: cy + dy - rad, W: 2 * rad, H: 2 * rad}, pal.Accent, rad)
}

// sideBrandTopPad 是品牌区上面给 macOS 红黄绿让的那一格；全屏或非 macOS 返回 0。
func (s *Shell) sideBrandTopPad() float32 {
	if runtime.GOOS == "darwin" && !s.fullScreen {
		return 44
	}
	return 0
}

// toggleSidebar 翻侧栏的折叠状态并持久化。
func (s *Shell) toggleSidebar() {
	st := s.app.SettingsSnapshot()
	if _, err := s.app.UpdateSettings(func(cur *app.Settings) {
		cur.SideMenuCollapsed = !st.SideMenuCollapsed
	}); err != nil {
		s.addToast("折叠状态存不住："+err.Error(), notice.Danger)
	}
	s.refreshMenuChecked(s.app.Snapshot())
	s.wake.invalidate()
}

// runningDownloads 是进行中（正在下 + 排队）的下载任务数。
func (s *Shell) runningDownloads() int {
	n := 0
	for _, d := range s.app.DownloadSnapshotList().Rows {
		if d.Status == download.StatusRunning || d.Status == download.StatusQueued {
			n++
		}
	}
	return n
}

// likedFolderCount 返回绑定「我喜欢的」收藏夹里的曲目数（未绑定或未知返回 0）。
func (s *Shell) likedFolderCount() int {
	bound, ok := s.app.LikedFolder()
	if !ok || bound.ID <= 0 {
		return 0
	}
	for _, f := range s.app.SideFavorites(app.FavoritesCreated) {
		if f.ID == bound.ID {
			return f.MediaCount
		}
	}
	return 0
}

// localTrackCount 返回本地曲库已扫描曲目数（未挂载返回 0）。
func (s *Shell) localTrackCount() int {
	if !s.app.LocalMusicMounted() {
		return 0
	}
	return len(s.app.LocalMusicState().Tracks)
}

type sideNavEntry struct {
	key       string
	title     string
	icon      string
	iconColor ui.Color
	selected  bool
	pill      string
	dotCount  int
	onClick   func()
}

// viewSideSectionTitle 是侧栏分组小标题（原型 `.side-group-title`：11 / 600 / text-3）。
func viewSideSectionTitle(c *ui.Context, key, title string) {
	p := tok.Of(c.Theme())
	ui.Row(c).Key(key).FillWidth().Padding(space.Px12, space.Px10, space.Px4, space.Px10).
		AlignItems(ui.Center).Children(func() {
		ui.Text(c, title).FontSize(scale.Font(c, scale.Size11)).FontWeight(600).
			TextColor(p.Text3).SingleLine()
	})
}

// viewSideMenu 画「探索」和「我的音乐」两组导航。
func (s *Shell) viewSideMenu(c *ui.Context, st app.Settings, collapsed bool) {
	p := tok.Of(c.Theme())
	cur := s.router.Path()
	loggedIn := s.app.LoggedIn()
	first := true

	hidden := func(path string) bool { return slices.Contains(st.HiddenMenuKeys, path) }
	bindFirst := func(item ui.Element) {
		if first {
			first = false
			s.sideFocusItem(item)
		}
	}

	// ── 探索 ──────────────────────────────────────────────────────────────
	var explore []sideNavEntry
	if !hidden(homePath) {
		explore = append(explore, sideNavEntry{
			key:      homePath,
			title:    "探索首页",
			icon:     pudDisc,
			selected: cur == homePath,
			onClick:  func() { s.navigate(homePath) },
		})
	}
	if loggedIn && !hidden(followPath) && !hidden(dynamicFeedPath) {
		active := cur == dynamicFeedPath || cur == followPath || strings.HasPrefix(cur, "/user/")
		explore = append(explore, sideNavEntry{
			key:      dynamicFeedPath,
			title:    "关注动态",
			icon:     pudUsers,
			selected: active,
			dotCount: s.feed.count,
			onClick: func() {
				s.feed.clear()
				if s.dynamicFeedOf().started {
					s.feed.catchUp()
				}
				s.navigate(dynamicFeedPath)
			},
		})
	}

	// ── 我的音乐 ──────────────────────────────────────────────────────────
	var library []sideNavEntry
	if !hidden("liked") {
		bound, hasBound := s.app.LikedFolder()
		likedActive := hasBound && bound.ID > 0 && cur == collectionPath(bound.ID)
		likedPill := ""
		if n := s.likedFolderCount(); n > 0 {
			likedPill = strconv.Itoa(n)
		}
		library = append(library, sideNavEntry{
			key:       "liked",
			title:     "我喜欢的",
			icon:      pudHeartOn,
			iconColor: p.Heart,
			selected:  likedActive,
			pill:      likedPill,
			onClick: func() {
				if b, ok := s.app.LikedFolder(); ok && b.ID > 0 {
					s.navigate(collectionPath(b.ID))
					return
				}
				s.openLikeBind(nil)
			},
		})
	}
	if !hidden(localMusicPath) {
		localPill := ""
		if n := s.localTrackCount(); n > 0 {
			localPill = strconv.Itoa(n)
		}
		library = append(library, sideNavEntry{
			key:      localMusicPath,
			title:    "本地音乐",
			icon:     pudFolder,
			selected: cur == localMusicPath,
			pill:     localPill,
			onClick:  func() { s.navigate(localMusicPath) },
		})
	}
	if loggedIn && !hidden(historyPath) {
		library = append(library, sideNavEntry{
			key:      historyPath,
			title:    "最近播放",
			icon:     pudHistory,
			selected: cur == historyPath,
			onClick:  func() { s.navigate(historyPath) },
		})
	}
	if loggedIn && !hidden(laterPath) {
		library = append(library, sideNavEntry{
			key:      laterPath,
			title:    "稍后再看",
			icon:     pudLater,
			selected: cur == laterPath,
			onClick:  func() { s.navigate(laterPath) },
		})
	}

	ui.Column(c).Key("side-menu").FillWidth().Gap(space.Px2).Children(func() {
		if len(explore) > 0 {
			if !collapsed {
				viewSideSectionTitle(c, "side-sec:explore", "探索")
			}
			for _, entry := range explore {
				item := s.sideNavItem(c, entry, collapsed)
				if item.Clicked() {
					entry.onClick()
				}
				bindFirst(item)
			}
		}
		if len(library) > 0 {
			if !collapsed {
				viewSideSectionTitle(c, "side-sec:library", "我的音乐")
			}
			for _, entry := range library {
				item := s.sideNavItem(c, entry, collapsed)
				if item.Clicked() {
					entry.onClick()
				}
				bindFirst(item)
			}
		}
	})
}

// sideNavItem 是侧栏里的一项导航（原型 `.nav-item`）。
func (s *Shell) sideNavItem(c *ui.Context, entry sideNavEntry, collapsed bool) ui.Element {
	p := tok.Of(c.Theme())
	b := ui.ButtonBase(c).Key("side-item:" + entry.key).Radius(tok.R6).AlignItems(ui.Center).Shrink(0)
	if collapsed {
		b = b.Label(entry.title).Size(sideCollapsedNavW, sideCollapsedNavH).
			AlignSelf(ui.Center).Justify(ui.Center)
	} else {
		b = b.FillWidth().Height(sideNavRowH).PaddingX(space.Px10).Gap(space.Px10)
	}
	fg := p.Text2
	switch {
	case entry.selected:
		b = b.Background(p.ActiveBg).Border(1, p.LineSoft)
		fg = p.Text
	case b.Hovered():
		b = b.Background(p.Hover)
		fg = p.Text
	}
	b.Children(func() {
		iconCol := fg
		if entry.iconColor.A != 0 {
			iconCol = entry.iconColor
		} else if entry.selected {
			iconCol = p.AccentText
		}
		ui.Icon(c, icon(entry.icon)).FontSize(sideIconSize).TextColor(iconCol)
		if collapsed {
			if entry.dotCount > 0 {
				ui.Box(c).Key("side-feed-dot-mini").Absolute().Top(8).Right(8).
					PassThrough().Size(6, 6).Radius(tok.Pill).Background(p.Accent).
					Label(fmt.Sprintf("%d 条新动态", entry.dotCount))
			}
			return
		}
		name := ui.Text(c, entry.title).FontSize(scale.Font(c, scale.Size13)).TextColor(fg).
			SingleLine().Ellipsis("…").Grow(1)
		if entry.selected {
			name.FontWeight(600)
		} else {
			name.FontWeight(500)
		}
		if entry.dotCount > 0 {
			ui.Box(c).Key("side-feed-dot").Size(6, 6).Radius(tok.Pill).Background(p.Accent).
				Shrink(0).Label(fmt.Sprintf("%d 条新动态", entry.dotCount))
		}
		if entry.pill != "" {
			ui.Box(c).Padding(space.Px1, space.Px6).Radius(tok.Pill).Background(p.Hover).Shrink(0).Children(func() {
				typo.Mono(ui.Text(c, entry.pill)).FontSize(10.5).TextColor(p.Text3).SingleLine()
			})
		}
	})
	if collapsed {
		s.sideItemTip(c, b, entry.title)
	}
	return b
}

// viewSideFooter 是固定在侧栏底部的工具栏（原型 `.side-footer`）：
// 左下载管理/下载中胶囊（`/download-list`），右听歌统计（`/stats`）与设置（`/settings`）。
func (s *Shell) viewSideFooter(c *ui.Context, st app.Settings, collapsed bool) {
	p := tok.Of(c.Theme())
	cur := s.router.Path()
	running := s.runningDownloads()
	showDL := !slices.Contains(st.HiddenMenuKeys, downloadListPath)
	showStats := !slices.Contains(st.HiddenMenuKeys, statsPath)
	showSettings := !slices.Contains(st.HiddenMenuKeys, settingsPath)

	if collapsed {
		ui.Column(c).Key("side-footer").FillWidth().Shrink(0).
			BorderWidth(1, 0, 0, 0).BorderColor(p.Line).
			Padding(space.Px10, space.None).Gap(space.Px6).AlignItems(ui.Center).Children(func() {
			if showDL {
				dlLabel := "下载管理"
				if running > 0 {
					dlLabel = "下载中 " + strconv.Itoa(running)
				}
				dlBtn := pud.IconBtn(c, "side-footer-dl", "download", dlLabel, pud.IconOpts{
					Row: true, Size: tok.IconSm, On: cur == downloadListPath || running > 0,
				})
				s.sideItemTip(c, dlBtn, dlLabel)
				if dlBtn.Clicked() {
					s.navigate(downloadListPath)
				}
			}
			if showStats {
				statsBtn := pud.IconBtn(c, "side-footer-stats", "stats", "听歌统计", pud.IconOpts{
					Row: true, Size: tok.IconSm, On: cur == statsPath,
				})
				s.sideItemTip(c, statsBtn, "听歌统计")
				if statsBtn.Clicked() {
					s.navigate(statsPath)
				}
			}
			if showSettings {
				setBtn := pud.IconBtn(c, "side-footer-settings", "settings", "设置", pud.IconOpts{
					Row: true, Size: tok.IconSm, On: cur == settingsPath,
				})
				s.sideItemTip(c, setBtn, "设置")
				if setBtn.Clicked() {
					s.navigate(settingsPath)
				}
			}
		})
		return
	}

	ui.Row(c).Key("side-footer").FillWidth().Shrink(0).
		BorderWidth(1, 0, 0, 0).BorderColor(p.Line).
		Padding(space.Px10).Gap(space.Px6).AlignItems(ui.Center).Justify(ui.SpaceBetween).Children(func() {
		if showDL {
			dlText := "下载管理"
			if running > 0 {
				dlText = "下载中 " + strconv.Itoa(running)
			}
			dlActive := cur == downloadListPath
			chip := ui.ButtonBase(c).Key("side-footer-dl").Label(lookup(downloadListPath).Title).Height(30).
				PaddingX(space.Px10).Gap(space.Px6).Radius(tok.R6).AlignItems(ui.Center).Shrink(1).MinWidth(0)
			bg, fg := p.Hover, p.Text2
			switch {
			case running > 0:
				bg, fg = p.AccentSoft, p.AccentText
			case dlActive:
				bg, fg = p.ActiveBg, p.Text
			case chip.Hovered():
				bg, fg = p.Surface2, p.Text
			}
			chip = chip.Background(bg)
			if dlActive && running == 0 {
				chip = chip.Border(1, p.LineSoft)
			}
			chip.Children(func() {
				ui.Icon(c, icon(pudDownload)).FontSize(14).TextColor(fg)
				txt := ui.Text(c, dlText).FontSize(scale.Font(c, scale.Size12)).TextColor(fg).
					SingleLine().Ellipsis("…")
				if running > 0 || dlActive {
					txt.FontWeight(600)
				}
			})
			if chip.Clicked() {
				s.navigate(downloadListPath)
			}
		} else {
			ui.Spacer(c)
		}
		ui.Row(c).Gap(space.Px2).AlignItems(ui.Center).Shrink(0).Children(func() {
			if showStats {
				statsBtn := pud.IconBtn(c, "side-footer-stats", "stats", "听歌统计", pud.IconOpts{
					Row: true, Size: tok.IconSm, On: cur == statsPath,
				})
				if s.withMenuTip(c, statsBtn, "听歌统计").Clicked() {
					s.navigate(statsPath)
				}
			}
			if showSettings {
				setBtn := pud.IconBtn(c, "side-footer-settings", "settings", "设置", pud.IconOpts{
					Row: true, Size: tok.IconSm, On: cur == settingsPath,
				})
				if s.withMenuTip(c, setBtn, "设置").Clicked() {
					s.navigate(settingsPath)
				}
			}
		})
	})
}

// sideItemTip 是折叠态侧栏那一项的悬停提示（贴在那一项的右边）。
func (s *Shell) sideItemTip(c *ui.Context, anchor ui.Element, text string) {
	s.tipAt(c, anchor, text, tipMenu, func(panel, anchor ui.Element, t *ui.Theme) {
		panel.AttachTo(anchor, ui.AnchorRight, ui.AnchorLeft).MarginStart(space.Px6)
	}, true)
}

// sideFocusable 是侧栏里可进入键盘焦点的统一出口。
func sideFocusable(e ui.Element) ui.Element {
	return e.Focusable()
}

// collectionPath 是一个收藏夹在侧栏里点进去的路由。
func collectionPath(id int64) string {
	return collectionPathPrefix + strconv.FormatInt(id, 10)
}
