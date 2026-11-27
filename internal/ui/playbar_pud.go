// 底部播放坞（Player Dock）排布与集成弹层（原型 `.player-dock` / `renderDock` / `openAudioPopover` / `openMorePopover`）。
//
// 高度 `tok.BarH`（72px），顶缘通栏精准进度条，底色 `p.BgElevated` 叠加左侧微弱封面氛围渐变，
// 三列（`1.25fr auto 1.25fr`，缝 16，左右内边距 20）：
//
//   - 左：48×48 封面（圆角 8，悬停暗遮罩+展开）、歌名 13.5/600 + (UP 名 · 等宽时间)、喜欢心形 + 加入歌单(+)；
//   - 中：播放模式、上一首、40×40 圆形主播放键（PrimaryBg/PrimaryFg）、下一首、倍速与睡眠定时合并键（带迷你角标）；
//   - 右：音质·EQ 药丸（带非平直激活点，点开音质+10段EQ统一弹层）、静音 + 76px 音量滑块、(分集)、(下载)、词、(评论)、队列。
package ui

import (
	"fmt"
	"time"

	"github.com/ShellMonster/PudMusic/internal/app"
	"github.com/ShellMonster/PudMusic/internal/notice"
	"github.com/ShellMonster/PudMusic/internal/service/audio"
	"github.com/ShellMonster/PudMusic/internal/service/bili"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/motion"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/pud"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/scale"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/shadow"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/space"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/tok"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/typo"
	"github.com/egoist/mygo/ui"
)

// 包级列/行轨道表，避免 viewPlayBar 每帧重复分配切片。
var (
	pbDockCols = []ui.Track{ui.Fr(1.25), ui.FitContent(), ui.Fr(1.25)}
	pbDockRows = []ui.Track{ui.Fixed(tok.BarH)}
)

// 窄窗响应断点：
//   - pbVolHideBelow（820）：极窄窗口隐藏 76px 音量滑块（保留静音键）；
//   - pbCompactRightBelow（960）：紧凑窗口把下载收进倍速与定时弹层，保证右列不挤压中列。
const (
	pbVolHideBelow      = 820
	pbCompactRightBelow = 960
)

func pbHideVolSlider(winW float32) bool { return winW > 0 && winW < pbVolHideBelow }
func pbCompactRight(winW float32) bool  { return winW > 0 && winW < pbCompactRightBelow }

// pbDockBtnOpts 是底部播放坞 32×32 图标键的可选项。
type pbDockBtnOpts struct {
	On         bool
	Disabled   bool
	Size       float32
	Color      ui.Color
	HoverColor ui.Color
}

// pbDockIconBtn 是底部播放坞 32×32 图标键（原型 `.icon-btn`：32×32、圆角 6、悬停 hover 底、激活 accent-soft + accent-text）。
// key 声明为 any，调用方传入字符串字面量时由编译器静态装箱，避免每帧字符串转 any 的堆分配。
func pbDockIconBtn(c *ui.Context, key any, iconName, label string, o pbDockBtnOpts) ui.Element {
	p := tok.Of(c.Theme())
	size := o.Size
	if size == 0 {
		size = tok.IconSm
	}
	b := ui.ButtonBase(c).Key(key).Label(label).Size(dockIconHit, dockIconHit).Radius(tok.R6).
		AlignItems(ui.Center).Justify(ui.Center).Shrink(0)
	if o.Disabled {
		b = b.Disabled(true)
	}
	fg := p.Text2
	if o.Color.A != 0 {
		fg = o.Color
	}
	hot := b.Hovered() && !o.Disabled
	if hot {
		b = b.Background(p.Hover)
		switch {
		case o.HoverColor.A != 0:
			fg = o.HoverColor
		case o.Color.A == 0:
			fg = p.Text
		}
	}
	if o.On {
		fg = p.AccentText
	}
	if o.Disabled {
		b = b.Opacity(0.7) // 框架对 Disabled 再乘 0.5 → 0.35
	}
	b = b.Transition(motion.Fade)
	b.Children(func() {
		g := ui.Icon(c, pud.Icon(iconName)).FontSize(size).TextColor(fg)
		if b.Pressed() && !o.Disabled {
			g.AnimatePose(ui.Pose{Scale: 0.92}, ui.Animation{Duration: motion.Fast, Ease: motion.EaseOut})
		}
	})
	return b
}

// pbKey 是播放坞上 32×32 图标键壳（供 comments_entry.go 评论键复用）。
func pbKey(c *ui.Context, label string) ui.Element {
	b := ui.ButtonBase(c).Label(label).Size(dockIconHit, dockIconHit).Radius(tok.R6).
		AlignItems(ui.Center).Justify(ui.Center).Shrink(0)
	if b.Hovered() && !b.IsDisabled() {
		b = b.Background(tok.Of(c.Theme()).Hover)
	}
	return b.Transition(motion.Fade)
}

// pbIconColor 是图标键图形颜色：平时次要色，悬停正文色，激活 accent-text。
func pbIconColor(c *ui.Context, hovered, on bool) ui.Color {
	p := tok.Of(c.Theme())
	switch {
	case on:
		return p.AccentText
	case hovered:
		return p.Text
	}
	return p.Text2
}

// pbPopover 开一层标准宽度播放坞弹层（点外面 / Esc 自动关）。
func (s *Shell) pbPopover(c *ui.Context, anchor ui.Element, open *bool, name string, body func()) {
	s.pbPopoverW(c, anchor, open, name, tok.PopMinW, space.Px8, body)
}

// pbPopoverW 开一层指定最小宽与内边距的播放坞弹层（原型 `.popover`）。
func (s *Shell) pbPopoverW(c *ui.Context, anchor ui.Element, open *bool, name string, minW, pad float32, body func()) {
	if !*open {
		return
	}
	c.Key("pb-pop:" + name)
	at, self := ui.AnchorBottomStart, ui.AnchorTopStart
	if pbPopAlignEnd(anchor.Bounds(), windowW(c), max(minW, pbPopEndGap)) {
		at, self = ui.AnchorBottomEnd, ui.AnchorTopEnd
	}
	ui.PopoverBase(c, anchor, open, func(panel ui.Element) {
		p := tok.Of(c.Theme())
		shadow.Pop(panel.
			AttachTo(anchor, at, self).
			Margin(space.Px12, space.None, space.None, space.None).
			MinWidth(minW).Padding(pad).Radius(tok.R14).
			Background(p.BgElevated).Border(1, p.Line).Transition(motion.PopIn).
			Label(name), c.Theme()).Children(body)
	})
}

// pbPopEndGap 是按钮右缘离窗口右边多近时改右对齐的最小阈值。
const pbPopEndGap = 320

// pbPopAlignEnd 报弹层要不要右对齐：按钮右缘落在窗口右边 threshold 以内。
func pbPopAlignEnd(btn ui.Rect, winW, threshold float32) bool {
	return btn.W > 0 && winW > 0 && btn.X+btn.W > winW-threshold
}

// dockAmbientWash 返回封面微氛围左端色；未取到封面色时 ok=false。
// 浅色 7.5% / 深色 11%，对齐原型 `--ambient-dock-alpha`。
func (s *Shell) dockAmbientWash(st app.State, p tok.Palette) (ui.Color, bool) {
	if st.CoverURL == "" {
		return ui.Color{}, false
	}
	if s.glowWake == nil {
		s.glowWake = s.wake.invalidate
	}
	col, ok := s.tint.glow(st.CoverURL, s.glowWake)
	if !ok {
		return ui.Color{}, false
	}
	alpha := float32(0.075)
	if p.Dark {
		alpha = 0.11
	}
	return p.BgElevated.Mix(col, alpha), true
}

// viewPlayBar 是整条 72px 底部播放坞：顶缘通栏精准进度条 + 3 列主控排布 + 封面左侧微氛围渐变。
func (s *Shell) viewPlayBar(c *ui.Context, st app.State) {
	s.builds.playbar++
	p := tok.Of(c.Theme())
	winW := windowW(c)

	bar := ui.Column(c).Key("playbar").Height(tok.BarH).FillWidth()
	if leftTint, ok := s.dockAmbientWash(st, p); ok {
		bar = bar.LinearGradient(ui.LinearGradient{
			From: leftTint, To: p.BgElevated,
			Angle: 90, Start: 0, End: 0.34,
		})
	} else {
		bar = bar.Background(p.BgElevated)
	}

	bar.Children(func() {
		ui.Grid(c).Fill().PaddingX(playbarPadX).ColumnTracks(pbDockCols...).GapX(space.Px16).
			RowTracks(pbDockRows...).Children(func() {
			// 左列：48×48 封面 + 歌名/UP名·时间 + 喜欢/加入歌单
			ui.Row(c).Gap(space.Px12).AlignItems(ui.Center).MinWidth(0).Children(func() {
				s.viewCover(c, st)
				s.viewTrackText(c, st, c.Theme())
				s.viewTrackActions(c, st)
			})
			// 中列：严格居中五键主控
			s.viewTransport(c, st, winW)
			// 右列：右对齐，无绝对定位 hack
			s.viewPlayBarRight(c, st, winW)
		})
		// 顶部通栏精准进度条（排在网格之后，顶缘 12px 命中优先）
		s.viewTopScrubber(c, st)
	})
}

// viewTransport 是中列严格居中的五键主控：播放模式 · 上一首 · 40×40 主播放键 · 下一首 · 倍速与定时。
func (s *Shell) viewTransport(c *ui.Context, st app.State, winW float32) {
	ui.Row(c).Gap(space.Px12).AlignItems(ui.Center).Justify(ui.Center).Children(func() {
		s.viewPlayMode(c, st)
		if pbDockIconBtn(c, "pb-prev", "prev", "上一首", pbDockBtnOpts{Size: 18, Disabled: !s.app.CanPrev()}).Clicked() {
			s.app.Prev()
		}
		s.viewPlayKey(c, st)
		if pbDockIconBtn(c, "pb-next", "next", "下一首", pbDockBtnOpts{Size: 18, Disabled: !s.app.CanNext()}).Clicked() {
			s.app.Next()
		}
		s.viewRateSleep(c, st, winW)
	})
}

// viewPlayKey 是 40×40 圆形主播放键（原型 `.play-main-btn`：PrimaryBg 底、PrimaryFg 图形，
// 悬停放大到 1.05、按下 0.95）。出错时切换为红色错误/重试键（`viewErrorPlayKey`）。
func (s *Shell) viewPlayKey(c *ui.Context, st app.State) {
	if st.Err != "" {
		s.viewErrorPlayKey(c, st)
		return
	}
	p := tok.Of(c.Theme())
	label, name := "播放", "play"
	if st.Playing {
		label, name = "暂停", "pause"
	}
	b := ui.ButtonBase(c).Key("pb-play").Label(label).Disabled(!st.HasTrack).
		Size(dockPlayBtn, dockPlayBtn).Radius(dockPlayBtn / 2).
		Background(p.PrimaryBg).AlignItems(ui.Center).Justify(ui.Center).Shrink(0)
	if !st.HasTrack {
		b = b.Opacity(0.7) // 框架对 Disabled 再乘 0.5 → 0.35
	}
	scaleTo := float32(1)
	switch {
	case b.Pressed() && st.HasTrack:
		scaleTo = 0.95
	case b.Hovered() && st.HasTrack:
		scaleTo = 1.05
	}
	b = b.AnimatePose(ui.Pose{Scale: scaleTo}, ui.Animation{Duration: motion.Fast, Ease: motion.EaseOut})
	b.Children(func() {
		ui.Icon(c, pud.Icon(name)).FontSize(17).TextColor(p.PrimaryFg)
	})
	b = s.withLoadHalo(c, b, st, dockPlayBtn, st.HasTrack)
	if b.Clicked() {
		s.runShortcut("togglePlay")
	}
}

// viewPlayBarRight 是右列：音质·EQ 药丸 · 静音+音量 · (分集) · (下载) · 词 · (评论) · 队列，右对齐无绝对定位 hack。
func (s *Shell) viewPlayBarRight(c *ui.Context, st app.State, winW float32) {
	ui.Row(c).Key("playbar-right").Gap(space.Px4).AlignItems(ui.Center).Justify(ui.End).MinWidth(0).Children(func() {
		s.viewAudioEQPill(c, st)
		s.viewVolumeButton(c, st, !pbHideVolSlider(winW))
		s.viewPartButton(c, st)
		if st.HasTrack && st.Source != app.SourceLocal && !pbCompactRight(winW) {
			s.viewDownloadButton(c, st)
		}
		s.viewLyricsKey(c, st)
		s.viewCommentsButton(c, st)
		if s.withTip(c, pbDockIconBtn(c, "pb-queue", "queue", "播放列表", pbDockBtnOpts{On: s.drawerOpen}),
			drawerTip(s.drawerOpen)).Clicked() {
			s.toggleQueueDrawer()
		}
	})
}

// viewLyricsKey 是右列「词」键（切换右侧工作栏的「歌词」页签；封面/歌名点击打开全屏舞台）。
func (s *Shell) viewLyricsKey(c *ui.Context, _ app.State) {
	p := tok.Of(c.Theme())
	on := s.inspectorOpen && s.inspectorTab == app.InspectorTabLyrics
	b := ui.ButtonBase(c).Key("pb-lyrics").Label("歌词").Size(dockIconHit, dockIconHit).Radius(tok.R6).
		AlignItems(ui.Center).Justify(ui.Center).Shrink(0)
	fg := p.Text2
	if on {
		bg := p.AccentSoft
		if b.Hovered() {
			bg = p.AccentSoft.Mix(p.Accent, 0.08)
		}
		b = b.Background(bg)
		fg = p.AccentText
	} else if b.Hovered() {
		b = b.Background(p.Hover)
		fg = p.Text
	}
	b = b.Transition(motion.Fade)
	b.Children(func() {
		ui.Text(c, "词").FontSize(12.5).FontWeight(700).TextColor(fg).SingleLine()
	})
	if s.withTip(c, b, "歌词").Clicked() {
		s.toggleInspectorTab(app.InspectorTabLyrics)
	}
}

// audioPillQualityText 返回音质·EQ 药丸左侧的紧凑音质文字；本地或未播放返回空串（药丸仅显示 `EQ`）。
func audioPillQualityText(st app.State) string {
	if st.Quality == "" {
		return ""
	}
	switch st.Quality {
	case "Hi-Res 无损":
		return "Hi-Res"
	case "无损 FLAC":
		return "FLAC"
	case "杜比全景声":
		return "Dolby"
	case "320K", "192K", "128K", "64K":
		return st.Quality
	default:
		return bili.ChipLabel(st.Quality)
	}
}

// qualityShortLabel 返回在线音质胶囊栏的短标签。
func qualityShortLabel(q bili.AudioQuality) string {
	if q == bili.AudioDolby {
		return "杜比"
	}
	return q.Label()
}

// audioPillLabels 返回音质·EQ 药丸的无障碍标签与悬停提示。
// 已知音质档位全部返回编译期静态字符串，消除稳态逐帧拼接分配。
func audioPillLabels(quality string) (a11yLabel, tip string) {
	switch quality {
	case "":
		return "音质与均衡器", "切换音质与 10 段均衡器"
	case "Hi-Res 无损":
		return "音质：Hi-Res 无损", "音质：Hi-Res 无损 · 10 段均衡器"
	case "无损 FLAC":
		return "音质：无损 FLAC", "音质：无损 FLAC · 10 段均衡器"
	case "杜比全景声":
		return "音质：杜比全景声", "音质：杜比全景声 · 10 段均衡器"
	case "320K":
		return "音质：320K", "音质：320K · 10 段均衡器"
	case "192K":
		return "音质：192K", "音质：192K · 10 段均衡器"
	case "128K":
		return "音质：128K", "音质：128K · 10 段均衡器"
	case "64K":
		return "音质：64K", "音质：64K · 10 段均衡器"
	case "未知音质":
		return "音质：未知音质", "音质：未知音质 · 10 段均衡器"
	default:
		return "音质：" + quality, "音质：" + quality + " · 10 段均衡器"
	}
}

// viewAudioEQPill 是声学音质 & EQ 药丸（原型 `.audio-pill`）及其统一弹层（复用 `s.qualityOpen`）。
//
// 药丸使用 `p.AccentSoft` 底 + `p.AccentBorder` 描边 + `p.AccentText` 字色；EQ 非平直时
// 右侧亮起一枚 5px 激活圆点。点开弹层同时提供在线音质档位切换与 10 段均衡器调节。
func (s *Shell) viewAudioEQPill(c *ui.Context, st app.State) {
	p := tok.Of(c.Theme())
	qText := audioPillQualityText(st)
	eqOn := !audio.EQFlat(s.app.SettingsSnapshot().EQGains())
	a11yLabel, tip := audioPillLabels(st.Quality)

	b := ui.ButtonBase(c).Key("pb-quality").Label(a11yLabel).Height(27).PaddingX(space.Px8).
		Radius(tok.R6).Background(p.AccentSoft).Border(1, p.AccentBorder).
		Gap(space.Px4).AlignItems(ui.Center).Justify(ui.Center).Shrink(0)
	if b.Hovered() {
		b = b.Background(p.AccentSoft.Mix(p.Accent, 0.08))
	}
	b = b.Transition(motion.Fade)
	b.Children(func() {
		if qText != "" {
			typo.Mono(ui.Text(c, qText)).FontSize(scale.Size11).FontWeight(700).TextColor(p.AccentText).SingleLine()
			typo.Mono(ui.Text(c, "· EQ")).FontSize(scale.Size11).FontWeight(700).TextColor(p.AccentText.Alpha(0.70)).SingleLine()
		} else {
			typo.Mono(ui.Text(c, "EQ")).FontSize(scale.Size11).FontWeight(700).TextColor(p.AccentText).SingleLine()
		}
		if eqOn {
			ui.Box(c).Key("pb-eq-dot").Size(5, 5).Radius(tok.Pill).Background(p.Accent).PassThrough()
		}
	})
	b = s.withTip(c, b, tip)
	if b.Clicked() {
		s.qualityOpen = !s.qualityOpen
		if s.qualityOpen {
			s.sleepOpen, s.dlOpen, s.partOpen = false, false, false
		}
	}

	s.pbPopoverW(c, b, &s.qualityOpen, "音质与均衡器", 392, space.Px14, func() {
		s.viewAudioEQPopover(c, st)
	})
}

// viewAudioEQPopover 画统一声学弹层：顶部在线音质档位分段栏 + 底部 10 段均衡器（共享 `eq_panel.go`）。
func (s *Shell) viewAudioEQPopover(c *ui.Context, st app.State) {
	p := tok.Of(c.Theme())
	ui.Column(c).Key("pb-pop-audio-body").FillWidth().Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Justify(ui.SpaceBetween).Margin(space.None, space.None, space.Px8, space.None).Children(func() {
			ui.Text(c, "在线音质档位").FontSize(scale.Font(c, scale.Size12)).FontWeight(700).TextColor(p.Text2).SingleLine()
			ui.Text(c, "切换后原位无缝续播").FontSize(scale.Font(c, scale.Size11)).TextColor(p.Text3).SingleLine()
		})

		// 分段音质药丸栏（映射至既有 `qualityChoices`）
		ui.Row(c).FillWidth().Padding(space.Px3).Gap(space.Px2).Radius(tok.R8).Background(p.Surface2).
			Margin(space.None, space.None, space.Px12, space.None).Children(func() {
			for _, q := range qualityChoices {
				on := app.BiliToPref(q) == st.QualityPref
				pill := ui.ButtonBase(c).Key("pb-q:" + q.Label()).Label(q.Label()).
					Grow(1).Height(28).PaddingX(space.Px6).Radius(tok.R6).
					AlignItems(ui.Center).Justify(ui.Center)
				fg := p.Text2
				weight := 500
				switch {
				case on:
					pill = pill.Background(p.ActiveBg)
					fg, weight = p.Text, 600
				case pill.Hovered():
					pill = pill.Background(p.Hover)
					fg = p.Text
				}
				pill = pill.Transition(motion.Fade)
				pill.Children(func() {
					ui.Text(c, qualityShortLabel(q)).FontSize(scale.Font(c, scale.Size12)).
						FontWeight(weight).TextColor(fg).SingleLine()
				})
				if pill.Clicked() && !on {
					s.app.SetAudioQuality(q)
					qualitySwitchToast(s, q)
				}
			}
		})

		pud.PopSep(c)
		ui.Box(c).Height(space.Px6)
		s.dockEQSection(c)
	})
}

// viewRateSleep 是中列最右侧的「倍速播放与睡眠定时」合并入口（原型 `#btn-pop-more`），复用 `s.sleepOpen`。
// 当倍速 != 1× 或睡眠定时生效时，按钮高亮并在右上角显示迷你角标（如 `1.25x` / `30m`）。
func (s *Shell) viewRateSleep(c *ui.Context, st app.State, winW float32) {
	p := tok.Of(c.Theme())
	rateOn := st.Rate > 0 && st.Rate != 1
	sleepOn := sleepActive(st)
	active := rateOn || sleepOn

	badge := ""
	switch {
	case rateOn:
		badge = rateBadgeLabel(st.Rate)
	case sleepOn:
		badge = sleepBadgeLabel(st)
	}

	b := ui.ButtonBase(c).Key("pb-rate-sleep").Label("倍速与定时").
		Size(dockIconHit, dockIconHit).Radius(tok.R6).
		AlignItems(ui.Center).Justify(ui.Center).Shrink(0)
	fg := p.Text2
	if active {
		b = b.Background(p.AccentSoft)
		fg = p.AccentText
	} else if b.Hovered() {
		b = b.Background(p.Hover)
		fg = p.Text
	}
	b = b.Transition(motion.Fade)
	b.Children(func() {
		g := ui.Icon(c, pud.Icon("history")).FontSize(tok.IconSm).TextColor(fg)
		if b.Pressed() {
			g.AnimatePose(ui.Pose{Scale: 0.92}, ui.Animation{Duration: motion.Fast, Ease: motion.EaseOut})
		}
		if badge != "" {
			ui.Box(c).Key("pb-rate-sleep-badge").
				Absolute().Top(space.Px1).Right(-space.Px2).
				Padding(space.None, space.Px4).Radius(tok.Pill).
				Background(p.Accent).PassThrough().Children(func() {
				typo.Mono(ui.Text(c, badge)).FontSize(9).FontWeight(700).FixedLineHeight(13).
					TextColor(p.AccentInk).SingleLine()
			})
		}
	})

	tip := "倍速播放与睡眠定时"
	if sleepOn {
		tip = "倍速 " + rateLabel(st.Rate) + " · 睡眠定时" + sleepRemaining(st)
	} else if rateOn {
		tip = "倍速 " + rateLabel(st.Rate) + " · 睡眠定时"
	}
	b = s.withTip(c, b, tip)
	if b.Clicked() {
		s.sleepOpen = !s.sleepOpen
		if s.sleepOpen {
			s.qualityOpen, s.dlOpen, s.partOpen = false, false, false
		}
	}

	s.pbPopoverW(c, b, &s.sleepOpen, "倍速与定时", 268, space.Px14, func() {
		s.viewRateSleepPopover(c, st, winW)
	})
}

// viewRateSleepPopover 画倍速播放 + 睡眠定时合并弹层（原型 `openMorePopover`）。
func (s *Shell) viewRateSleepPopover(c *ui.Context, st app.State, winW float32) {
	p := tok.Of(c.Theme())
	ui.Column(c).Key("pb-pop-more-body").FillWidth().Children(func() {
		// 1. 播放倍速
		ui.Text(c, "播放倍速").FontSize(scale.Font(c, scale.Size12)).FontWeight(700).
			TextColor(p.Text2).Margin(space.None, space.None, space.Px8, space.None).SingleLine()
		ui.Row(c).FillWidth().Wrap().Gap(space.Px6).Margin(space.None, space.None, space.Px12, space.None).Children(func() {
			for _, r := range app.RateSteps {
				on := r == st.Rate
				label := rateLabel(r)
				if pbPopTag(c, "pb-rate:"+label, label, "播放速率 "+label, on).Clicked() {
					s.app.SetRate(r)
				}
			}
		})

		pud.PopSep(c)

		// 2. 睡眠定时停止
		title := "睡眠定时停止"
		if sleepActive(st) {
			title += " · " + sleepRemaining(st)
		}
		ui.Text(c, title).FontSize(scale.Font(c, scale.Size12)).FontWeight(700).
			TextColor(p.Text2).Margin(space.Px6, space.None, space.Px8, space.None).SingleLine()
		ui.Row(c).FillWidth().Wrap().Gap(space.Px6).Children(func() {
			if pbPopTag(c, "pb-sleep:off", "关闭", "关闭定时", !sleepActive(st)).Clicked() {
				if sleepActive(st) {
					s.cancelSleepTimer()
				}
			}
			for _, d := range app.SleepTimerSteps {
				d := d
				label := fmt.Sprintf("%d 分钟", int(d/time.Minute))
				on := !st.SleepAt.IsZero() && st.SleepFor == d
				if pbPopTag(c, "pb-sleep:"+label, label, "睡眠定时 "+label, on).Clicked() {
					s.setSleepTimer(d)
				}
			}
			if pbPopTag(c, "pb-sleep:track", "放完这首", "睡眠定时 放完这一首就停", st.SleepAfterTrack).Clicked() {
				s.sleepAfterTrack()
			}
		})

		// 紧凑窗口下载键收起时，保留在更多弹层内方便触达
		if pbCompactRight(winW) && st.HasTrack && st.Source != app.SourceLocal {
			pud.PopSep(c)
			ui.Text(c, "下载当前歌曲").FontSize(scale.Font(c, scale.Size12)).FontWeight(700).
				TextColor(p.Text2).Margin(space.Px6, space.None, space.Px6, space.None).SingleLine()
			ui.Row(c).FillWidth().Gap(space.Px6).Children(func() {
				it, ok := s.app.PlayingItem()
				if pbPopTag(c, "pb-more-dl:audio", "下载音频", "下载音频", false).Clicked() {
					s.sleepOpen = false
					if !ok {
						s.addToast("这一首还没有取回来，下载不了", notice.Warning)
					} else {
						s.downloadLater(it, false, "下载音频")
					}
				}
				if pbPopTag(c, "pb-more-dl:video", "下载视频", "下载视频", false).Clicked() {
					s.sleepOpen = false
					if !ok {
						s.addToast("这一首还没有取回来，下载不了", notice.Warning)
					} else {
						s.downloadLater(it, true, "下载视频")
					}
				}
			})
		}
	})
}

// pbPopTag 是合并弹层里的胶囊选择标签（原型 `.sd-tag`）。
func pbPopTag(c *ui.Context, key, text, label string, active bool) ui.Element {
	p := tok.Of(c.Theme())
	b := ui.ButtonBase(c).Key(key).Label(label).Height(26).PaddingX(space.Px10).Radius(tok.Pill).
		AlignItems(ui.Center).Justify(ui.Center)
	bg, fg, weight := p.Surface2, p.Text2, 500
	switch {
	case active:
		bg, fg, weight = p.AccentSoft, p.AccentText, 700
	case b.Hovered():
		bg, fg = p.Hover, p.Text
	}
	b = b.Background(bg)
	if active {
		b = b.Border(1, p.AccentBorder)
	}
	b = b.Transition(motion.Fade)
	b.Children(func() {
		ui.Text(c, text).FontSize(scale.Font(c, scale.Size12)).FontWeight(weight).TextColor(fg).SingleLine()
	})
	return b
}

// viewDownloadButton 是下载键和它的弹层（下载音频 / 下载视频）。
func (s *Shell) viewDownloadButton(c *ui.Context, st app.State) {
	b := s.withTip(c, pbDockIconBtn(c, "pb-download", "download", "下载当前歌曲", pbDockBtnOpts{}), "下载当前歌曲")
	if b.Clicked() {
		s.dlOpen = !s.dlOpen
		if s.dlOpen {
			s.qualityOpen, s.sleepOpen, s.partOpen = false, false, false
		}
	}
	s.pbPopover(c, b, &s.dlOpen, "下载", func() {
		pud.PopHeading(c, "下载当前歌曲")
		it, ok := s.app.PlayingItem()
		if pud.PopItem(c, "pb-dl:audio", "下载音频", false).Clicked() {
			s.dlOpen = false
			if !ok {
				s.addToast("这一首还没有取回来，下载不了", notice.Warning)
			} else {
				s.downloadLater(it, false, "下载音频")
			}
		}
		if pud.PopItem(c, "pb-dl:video", "下载视频", false).Clicked() {
			s.dlOpen = false
			if !ok {
				s.addToast("这一首还没有取回来，下载不了", notice.Warning)
			} else {
				s.downloadLater(it, true, "下载视频")
			}
		}
	})
}

// pbScaleFont 是播放条上文字的字号（过系统缩放）。
func pbScaleFont(c *ui.Context, size float32) float32 { return scale.Font(c, size) }
