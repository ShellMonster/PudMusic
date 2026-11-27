// 右侧上下文工作栏（Context Rail，PC 声学工作台原型 `.inspector`）：
// 统一承载「队列 / 歌词 / 评论 / 分集（多 P 时出现）」四个页签。
//
// 布局自适应三种场景：
//   - 宽窗（winW >= 1060）且未开全屏：直接停靠在 `drawUnderlay` 主 Row 的第三列
//     （宽 `tok.InspectorW = 320`，底色 `p.Inspector`，左缘 1px `p.Line`，无暗遮罩，不阻塞浏览主舞台）；
//   - 窄窗（winW < 1060）且未开全屏：退回为右侧浮层（位于播放条上方 `tok.BarH`，带遮罩与滑入动画，
//     点击遮罩或按 Esc 收起，不挡播放条）；
//   - 满屏播放器打开时：队列/评论由 `fullplayer.go` 继续叠画在满屏上方。
package ui

import (
	"strconv"

	"github.com/ShellMonster/PudMusic/internal/app"
	"github.com/ShellMonster/PudMusic/internal/notice"
	"github.com/ShellMonster/PudMusic/internal/service/bili"
	"github.com/ShellMonster/PudMusic/internal/service/lyrics"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/motion"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/pud"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/scale"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/scrim"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/shadow"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/space"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/tok"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/typo"
	"github.com/egoist/mygo/ui"
)

const (
	// inspectorDockMinW 是宽窗内联停靠与窄窗浮层退回的分界宽。
	inspectorDockMinW float32 = 1060
	// inspectorSlideKey 是窄窗浮层滑入/滑出的动画键。
	inspectorSlideKey = "inspector-overlay:slide"
	// inspectorPanelLabel 是右侧上下文工作栏的无障碍名字。
	inspectorPanelLabel = "右侧工作栏"
	// inspectorCloseLabel 是收起右侧工作栏按钮的无障碍名字。
	inspectorCloseLabel = "收起右侧工作栏"
)

// inspectorDocksInline 报当前窗口宽下 Context Rail 是否内联停靠在主工作区第三列。
func inspectorDocksInline(winW float32) bool {
	return winW >= inspectorDockMinW
}

// mirrorInspectorPhases 把 Context Rail 的显示阶段同步到兼容字段 drawerPhase / commentsPhase，
// 让依赖阶段判断的现有逻辑与测试继续成立。
func (s *Shell) mirrorInspectorPhases(phase drawerPhase) {
	s.drawerPhase = drawerGone
	s.commentsPhase = drawerGone
	if phase == drawerGone {
		return
	}
	switch s.inspectorTab {
	case app.InspectorTabQueue:
		s.drawerPhase = phase
	case app.InspectorTabComments:
		s.commentsPhase = phase
	}
}

// syncInspectorPhase 推进窄窗浮层模式下的阶段机，返回这一帧是否刚刚开始滑入。
func (s *Shell) syncInspectorPhase() bool {
	switch s.inspectorPhase {
	case drawerGone:
		if !s.inspectorOpen {
			return false
		}
		s.inspectorPhase = drawerIn
		return true
	case drawerIn, drawerShown:
		if !s.inspectorOpen {
			s.inspectorPhase = drawerOut
		}
	case drawerOut:
		if s.inspectorOpen {
			s.inspectorPhase = drawerIn
		}
	}
	return false
}

// viewInspectorDocked 在宽窗（winW >= 1060）下将 Context Rail 作为第三列直接停靠在主 Row 内。
func (s *Shell) viewInspectorDocked(c *ui.Context, st app.State) {
	winW, _ := c.Size()
	if s.full.open || !inspectorDocksInline(winW) {
		return
	}
	s.inspectorPhase = drawerGone
	if !s.inspectorOpen {
		s.mirrorInspectorPhases(drawerGone)
		s.queueClearOpen = false
		s.inspectorDrawnW = 0
		return
	}
	s.mirrorInspectorPhases(drawerShown)
	s.inspectorDrawnW = tok.InspectorW

	p := tok.Of(c.Theme())
	ui.Column(c).Key("inspector-docked").
		Width(tok.InspectorW).AlignSelf(ui.Stretch).Shrink(0).
		Background(p.Inspector).BorderWidth(0, 0, 0, 1).BorderColor(p.Line).
		Label(inspectorPanelLabel).
		Children(func() {
			s.viewInspectorContent(c, st)
		})
}

// viewInspectorOverlay 在窄窗（winW < 1060）下将 Context Rail 渲染为播放条上方的右侧浮层。
func (s *Shell) viewInspectorOverlay(c *ui.Context, st app.State) {
	winW, _ := c.Size()
	if inspectorDocksInline(winW) {
		return
	}
	justIn := s.syncInspectorPhase()
	s.mirrorInspectorPhases(s.inspectorPhase)
	if s.inspectorPhase == drawerGone {
		s.queueClearOpen = false
		return
	}

	t := c.Theme()
	p := tok.Of(t)
	ui.Overlay(c, func() {
		bottomInset := tok.BarH
		width := min(tok.InspectorW, winW)

		fade := float32(0)
		if s.inspectorPhase == drawerOut {
			fade = 1
		}
		ui.Box(c).Key("inspector-scrim").Absolute().Left(0).Top(0).Right(0).Bottom(bottomInset).
			Background(ui.RGBA(0, 0, 0, scrim.Drawer)).PassThrough().Transition(motion.ScrimIn).
			AnimatePose(ui.Pose{Fade: fade}, queueSlideOutAnim)

		back := ui.Row(c).Key("inspector-backdrop").
			Absolute().Left(0).Top(0).Right(0).Bottom(bottomInset)
		if s.inspectorPhase == drawerOut {
			back = back.PassThrough()
		} else {
			back = back.Modal()
		}
		back.Children(func() {
			panel := shadow.Pop(ui.Column(c).Key("inspector-overlay").
				Absolute().Top(0).Bottom(0).Width(width).
				Background(p.Inspector).BorderStartWidth(1).BorderColor(p.Line), t)
			panel.Role(ui.RoleDialog).Label(inspectorPanelLabel).
				Children(func() {
					s.viewInspectorContent(c, st)
				})

			if justIn {
				panel.Jump(inspectorSlideKey, -width)
			}
			target := float32(0)
			if s.inspectorPhase == drawerOut {
				target = -width
			}
			slide := panel.AnimateTo(inspectorSlideKey, target, drawerSlide(target))
			panel = panel.Right(slide)

			if panel.Settled(inspectorSlideKey) {
				switch s.inspectorPhase {
				case drawerIn:
					s.inspectorPhase = drawerShown
				case drawerOut:
					s.inspectorPhase = drawerGone
				}
				s.mirrorInspectorPhases(s.inspectorPhase)
			}
		})

		if back.Clicked() || back.OverlayShortcut(0, ui.KeyEscape) {
			s.closeInspector()
		}
	})
}

type inspectorTabSpec struct {
	id    string
	label string
	count string
}

// viewInspectorContent 画 Context Rail 顶部分段页签栏与当前页签正文。
func (s *Shell) viewInspectorContent(c *ui.Context, st app.State) {
	p := tok.Of(c.Theme())
	parts := s.app.Parts()
	hasParts := len(parts) > 1
	// 本地曲目没有 B 站评论，播放本地文件时隐藏「评论」页签并自动回落到「歌词」。
	hasComments := !st.HasTrack || s.app.CommentsWorthAsking()
	if !hasParts && s.inspectorTab == app.InspectorTabParts {
		s.inspectorTab = app.InspectorTabLyrics
	}
	if !hasComments && s.inspectorTab == app.InspectorTabComments {
		s.inspectorTab = app.InspectorTabLyrics
	}

	qLen := s.app.Queue().Snapshot().Len()
	qCount := ""
	if qLen > 0 {
		qCount = strconv.Itoa(qLen)
	}
	tabs := []inspectorTabSpec{
		{id: app.InspectorTabQueue, label: "队列", count: qCount},
		{id: app.InspectorTabLyrics, label: "歌词"},
	}
	if hasComments {
		tabs = append(tabs, inspectorTabSpec{id: app.InspectorTabComments, label: "评论"})
	}
	if hasParts {
		tabs = append(tabs, inspectorTabSpec{
			id:    app.InspectorTabParts,
			label: "分集 " + strconv.Itoa(len(parts)) + "P",
		})
	}

	// 顶部页签栏 + 收起键（原型 `.inspector-head`）。
	ui.Row(c).Key("inspector-head").FillWidth().Shrink(0).
		Padding(space.Px10, space.Px12).Gap(space.Px8).AlignItems(ui.Center).
		BorderWidth(0, 0, 1, 0).BorderColor(p.Line).Children(func() {
		ui.Row(c).Key("inspector-tabs").Grow(1).MinWidth(0).
			Background(p.Surface2).Padding(space.Px3).Radius(tok.R8).Gap(space.Px2).
			AlignItems(ui.Center).Children(func() {
			for _, tb := range tabs {
				active := s.inspectorTab == tb.id
				btn := ui.ButtonBase(c).Key("inspector-tab:" + tb.id).Label(tb.label).
					Grow(1).MinWidth(0).Height(26).Radius(tok.R6).Gap(space.Px4).
					AlignItems(ui.Center).Justify(ui.Center)
				fg := p.Text2
				switch {
				case active:
					btn = btn.Background(p.ActiveBg).Border(1, p.LineSoft)
					fg = p.Text
				case btn.Hovered():
					fg = p.Text
				}
				btn.Children(func() {
					txt := ui.Text(c, tb.label).FontSize(scale.Font(c, scale.Size12)).TextColor(fg).SingleLine()
					if active {
						txt.FontWeight(600)
					} else {
						txt.FontWeight(500)
					}
					if tb.count != "" && len(tabs) <= 3 {
						typo.Mono(ui.Text(c, tb.count)).FontSize(10.5).TextColor(p.Text3).SingleLine()
					}
				})
				if btn.Clicked() {
					s.setInspectorTab(tb.id)
				}
			}
		})
		closeLabel := inspectorCloseLabel
		switch s.inspectorTab {
		case app.InspectorTabQueue:
			closeLabel = "关闭播放列表"
		case app.InspectorTabComments:
			closeLabel = "关闭评论"
		}
		closeBtn := pud.IconBtn(c, "inspector:close", "x", closeLabel, pud.IconOpts{
			Row: true, Size: tok.IconSm,
		})
		if s.withMenuTip(c, closeBtn, closeLabel).Clicked() {
			s.closeInspector()
		}
	})

	// 页签正文区。
	ui.Column(c).Key("inspector-body:" + s.inspectorTab).Grow(1).FillWidth().MinHeight(0).Children(func() {
		switch s.inspectorTab {
		case app.InspectorTabQueue:
			s.viewInspectorQueue(c, st)
		case app.InspectorTabLyrics:
			s.viewInspectorLyrics(c, st)
		case app.InspectorTabComments:
			s.viewInspectorComments(c)
		case app.InspectorTabParts:
			s.viewInspectorParts(c, st, parts)
		}
	})
}

// syncQueueRowsSnapshot 同步队列绘制行缓存，供 Context Rail 与满屏队列抽屉共用。
func (s *Shell) syncQueueRowsSnapshot(qSnapshot app.QueueSnapshot) {
	if s.queueRowsRevision != qSnapshot.Revision() {
		nextRows := queueRowsForSnapshot(qSnapshot, &s.queueRowIDs)
		if !queueRowsSameShape(s.queueRows, nextRows) {
			s.queueGroupOpen = map[string]bool{}
			s.queueGroupGen++
		}
		s.queueRows = nextRows
		s.queueRowsRevision = qSnapshot.Revision()
	}
}

// viewInspectorQueue 画 Context Rail 的「队列」页签，复用队列列表、分组开合、拖拽重排与清空确认。
func (s *Shell) viewInspectorQueue(c *ui.Context, st app.State) {
	s.builds.drawer++
	qSnapshot := s.app.Queue().Snapshot()
	s.syncQueueRowsSnapshot(qSnapshot)

	t := c.Theme()
	p := tok.Of(t)
	n := queueSongCount(s.queueRows)

	// 元信息栏：曲数 + 播放模式，右侧「仅播第1首」（队列存在分组时）与「清空播放列表」。
	var firstGroup *queueGroup
	for _, r := range s.queueRows {
		if r.group != nil && r.item.GroupKey == "" {
			firstGroup = r.group
			break
		}
	}

	ui.Row(c).Key("inspector:queue-meta").FillWidth().Shrink(0).
		Padding(space.Px8, space.Px12).Gap(space.Px8).AlignItems(ui.Center).
		BorderWidth(0, 0, 1, 0).BorderColor(p.LineSoft).Children(func() {
		typo.Mono(ui.Text(c, s.queueCountText(n)+" · "+st.PlayMode.Desc())).
			FontSize(scale.Font(c, scale.Size11)).TextColor(p.Text3).SingleLine().Grow(1).Ellipsis("…")
		if firstGroup != nil {
			lbl := "仅播第1首"
			if firstGroup.Limited {
				lbl = "✓ 仅播第1首"
			}
			lim := ui.ButtonBase(c).Key("inspector:queue-limit").Label(lbl).
				Padding(space.Px2, space.Px6).Radius(tok.R4).AlignItems(ui.Center)
			fg := p.Text3
			if firstGroup.Limited {
				fg = p.AccentText
				lim = lim.Background(p.AccentSoft)
			} else if lim.Hovered() {
				fg = p.Text
				lim = lim.Background(p.Hover)
			}
			lim.Children(func() {
				ui.Text(c, lbl).FontSize(scale.Font(c, scale.Size11)).TextColor(fg).SingleLine()
			})
			if lim.Clicked() {
				s.app.SetCollectionGroupLimited(firstGroup.Key, !firstGroup.Limited)
			}
		}
		clear := pud.ButtonDisabled(c, "queue:clear", pud.Quiet, pud.Sm, "清空播放列表", "", n == 0)
		if clear.Clicked() {
			s.queueClearOpen = true
		}
	})

	s.viewQueueBody(c, t, qSnapshot)
}

// viewInspectorLyrics 画 Context Rail 的「歌词」页签：同步滚动、点句跳转、译文开关、±0.5s 调轴、换源、全屏歌词。
func (s *Shell) viewInspectorLyrics(c *ui.Context, st app.State) {
	p := tok.Of(c.Theme())
	snap := s.app.Lyrics()
	lv := &s.inspectorLyric
	lv.onSong(snap.Key)

	hasTrans := lyricsHaveTranslation(snap.Rows)
	origin := lyricOriginText(snap.Origin)
	if origin == "" {
		origin = "同步歌词"
	}

	// 顶部来源 + 「译」+ 「换源」。
	ui.Row(c).Key("inspector:ly-head").FillWidth().Shrink(0).
		Padding(space.Px8, space.Px12).Gap(space.Px6).AlignItems(ui.Center).
		BorderWidth(0, 0, 1, 0).BorderColor(p.LineSoft).Children(func() {
		ui.Text(c, origin).FontSize(scale.Font(c, scale.Size11)).TextColor(p.Text3).
			SingleLine().Ellipsis("…").Grow(1)
		transOn := !s.inspectorLyTransOff && hasTrans
		transBtn := ui.ButtonBase(c).Key("inspector:ly-trans").Label("译").
			Disabled(!hasTrans).Padding(space.Px2, space.Px8).Radius(tok.Pill).AlignItems(ui.Center)
		tBg, tFg := p.Surface2, p.Text2
		if transOn {
			tBg, tFg = p.AccentSoft, p.AccentText
		} else if transBtn.Hovered() && hasTrans {
			tFg = p.Text
		}
		transBtn = transBtn.Background(tBg)
		transBtn.Children(func() {
			txt := ui.Text(c, "译").FontSize(scale.Font(c, scale.Size11)).TextColor(tFg).SingleLine()
			if transOn {
				txt.FontWeight(600)
			}
		})
		if transBtn.Clicked() {
			s.inspectorLyTransOff = !s.inspectorLyTransOff
		}

		srcBtn := ui.ButtonBase(c).Key("inspector:ly-search").Label("换源").
			Padding(space.Px2, space.Px8).Radius(tok.Pill).Background(p.Surface2).AlignItems(ui.Center)
		sFg := p.Text2
		if srcBtn.Hovered() {
			sFg = p.Text
		}
		srcBtn.Children(func() {
			ui.Text(c, "换源").FontSize(scale.Font(c, scale.Size11)).TextColor(sFg).SingleLine()
		})
		if srcBtn.Clicked() {
			s.openLyricSearch()
		}
	})

	// 中部歌词滚动区。
	at := lyricNow(st.Position, snap.OffsetMS)
	active := lyrics.ActiveAt(snap.Rows, at)
	if active < 0 {
		lv.forget()
		ui.Column(c).Key("inspector:ly-empty").Grow(1).FillWidth().Center().
			Padding(space.Px24, space.Px16).Gap(space.Px10).Children(func() {
			if snap.Loading {
				ui.Spinner(c).Size(loadingSpinnerSize, loadingSpinnerSize).Label(lyricsLoadingText)
				return
			}
			ui.Text(c, "纯音乐或暂无歌词").FontSize(scale.Font(c, scale.Size13)).TextColor(p.Text3)
			if pud.Button(c, "inspector:ly-manual", pud.Ghost, pud.Sm, "搜索歌词", "").Clicked() {
				s.openLyricSearch()
			}
		})
	} else {
		railSnap := snap
		railSnap.FontSize = 14
		s.viewLyricLines(c, lv, railSnap, active, at, lyricStyle{
			color:       p.Text,
			activeColor: p.AccentText,
			muted:       p.Text3,
			fade:        p.Inspector,
			area:        "inspector:lyrics:area",
			ns:          "inspector",
			padX:        space.Px8,
			padY:        space.Px6,
			gap:         space.Px6,
			activeScale: 1.12,
			idleAlpha:   0.45,
			hoverAlpha:  0.80,
			hideOrigin:  true,
			hideTrans:   s.inspectorLyTransOff,
			pick:        s.fullLyricPick,
		})
		lv.centre(c, active, lyricShapeOf(snap.Rows), railSnap.FontSize, s.snapScroll)
	}

	// 底部调轴与「全屏歌词 ↗」。
	ui.Row(c).Key("inspector:ly-foot").FillWidth().Shrink(0).
		Padding(space.Px8, space.Px12).Gap(space.Px6).AlignItems(ui.Center).
		Justify(ui.SpaceBetween).BorderWidth(1, 0, 0, 0).BorderColor(p.LineSoft).Children(func() {
		ui.Row(c).Gap(space.Px4).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "调轴").FontSize(scale.Font(c, scale.Size11)).TextColor(p.Text3).SingleLine()
			minus := ui.ButtonBase(c).Key("inspector:ly-off-minus").Label("-0.5s").
				Padding(space.Px2, space.Px6).Radius(tok.Pill).Background(p.Surface2).AlignItems(ui.Center)
			minus.Children(func() {
				typo.Mono(ui.Text(c, "-0.5s")).FontSize(10.5).TextColor(p.Text2).SingleLine()
			})
			if minus.Clicked() {
				s.app.SetLyricsOffset(snap.OffsetMS + fullLyricOffsetStepMS)
			}
			typo.Mono(ui.Text(c, fullOffsetText(snap.OffsetMS))).FontSize(11).TextColor(p.Text3).
				MinWidth(34).TextAlign(ui.Center).SingleLine()
			plus := ui.ButtonBase(c).Key("inspector:ly-off-plus").Label("+0.5s").
				Padding(space.Px2, space.Px6).Radius(tok.Pill).Background(p.Surface2).AlignItems(ui.Center)
			plus.Children(func() {
				typo.Mono(ui.Text(c, "+0.5s")).FontSize(10.5).TextColor(p.Text2).SingleLine()
			})
			if plus.Clicked() {
				s.app.SetLyricsOffset(snap.OffsetMS - fullLyricOffsetStepMS)
			}
		})
		fullBtn := pud.Button(c, "inspector:ly-full", pud.Quiet, pud.Sm, "全屏歌词 ↗", "")
		if fullBtn.Clicked() {
			s.openFullPlayer()
		}
	})
}

// viewInspectorComments 画 Context Rail 的「评论」页签，复用既有评论视图。
func (s *Shell) viewInspectorComments(c *ui.Context) {
	s.viewCommentsContent(c, c.Theme())
}

// viewInspectorParts 画 Context Rail 的「分集」页签，点击一键切集播放。
func (s *Shell) viewInspectorParts(c *ui.Context, st app.State, parts []bili.VideoPart) {
	p := tok.Of(c.Theme())
	cur, _ := s.app.CurrentItem()

	ui.Row(c).Key("inspector:parts-head").FillWidth().Shrink(0).
		Padding(space.Px8, space.Px12).BorderWidth(0, 0, 1, 0).BorderColor(p.LineSoft).Children(func() {
		ui.Text(c, "共 "+strconv.Itoa(len(parts))+" 个分集，点击直接切集播放").
			FontSize(scale.Font(c, scale.Size12)).TextColor(p.Text3).SingleLine()
	})

	ui.Scroll(c).Key("inspector:parts-scroll").Grow(1).FillWidth().
		TrackScroll(&s.inspectorPartScroll).Children(func() {
		ui.Column(c).FillWidth().Padding(space.Px8, space.Px10).Gap(space.Px4).Children(func() {
			for _, pt := range parts {
				active := pt.Cid == cur.Cid
				title := partTitle(pt)
				row := ui.ButtonBase(c).Key("ins-part:"+pt.Cid).Label(title).FillWidth().
					Padding(space.Px8, space.Px10).Gap(space.Px8).Radius(tok.R6).AlignItems(ui.Center)
				switch {
				case active:
					row = row.Background(p.ActiveBg).Border(1, p.LineSoft)
				case row.Hovered():
					row = row.Background(p.Hover)
				}
				row.Children(func() {
					badgeBg, badgeFg := p.Surface2, p.Text3
					if active {
						badgeBg, badgeFg = p.AccentSoft, p.AccentText
					}
					ui.Box(c).Padding(space.Px2, space.Px6).Radius(tok.R4).Background(badgeBg).Shrink(0).Children(func() {
						typo.Mono(ui.Text(c, "P"+strconv.Itoa(pt.Page))).FontSize(10.5).FontWeight(600).
							TextColor(badgeFg).SingleLine()
					})
					ui.Column(c).Grow(1).MinWidth(0).AlignItems(ui.Start).Children(func() {
						titleCol := p.Text
						weight := 500
						if active {
							titleCol = p.AccentText
							weight = 600
						}
						ui.Text(c, title).FontSize(scale.Font(c, scale.Size12)).FontWeight(weight).
							TextColor(titleCol).SingleLine().Ellipsis("…")
						if pt.Duration > 0 {
							typo.Mono(ui.Text(c, clock(pt.Duration))).
								FontSize(10.5).TextColor(p.Text3).SingleLine()
						}
					})
					if active {
						pud.EqBars(c, "ins-part:eq", st.Playing)
					}
				})
				if row.Clicked() {
					if err := s.app.PlayPart(pt.Cid); err != nil {
						s.addToast("换不了这一集："+err.Error(), notice.Danger)
					}
				}
			}
		})
	})
}
