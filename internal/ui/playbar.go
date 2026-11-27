package ui

import (
	"fmt"
	"strconv"
	"sync/atomic"
	"time"

	"github.com/ShellMonster/PudMusic/internal/app"
	"github.com/ShellMonster/PudMusic/internal/notice"
	"github.com/ShellMonster/PudMusic/internal/platform"
	"github.com/ShellMonster/PudMusic/internal/service/bili"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/flat"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/imgcache"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/list"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/pud"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/scale"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/scrim"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/shadow"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/space"
	tclean "github.com/ShellMonster/PudMusic/internal/ui/widgets/title"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/tok"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/typo"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// 底部播放坞（Player Dock）尺寸与结构（对齐原型 `.player-dock-wrap` / `.player-dock`）：
//
//	总高 72px        `playbarHeight = tok.BarH`（原型 `--dock-h: 72px`）
//	左右内边距 20px  `playbarPadX = space.Px20`
//	顶部通栏进度条   12px 命中区（3px 轨道，悬停/拖动展开到 6px + 12px 圆形旋钮 + 悬浮时间气泡）
//	封面 48×48       圆角 `tok.R8`（8px），悬停暗遮罩 + 展开图标，点击打开全屏舞台
//	左列三段         封面 │ 歌名 + (UP名 · 等宽时间) │ 喜欢心形 + 加入歌单(+)
//	中列居中         播放模式 · 上一首 · 40×40 主播放键 · 下一首 · 倍速与定时合并入口
//	右列右对齐       音质·EQ 药丸 · 静音+76px音量 · (分集) · (下载) · 词 · (评论) · 队列
const (
	// playbarHeight 是底部播放坞总高，单一真源对齐 tok.BarH（72px，原型 `--dock-h`）。
	playbarHeight = tok.BarH
	playbarPadX   = space.Px20
	coverSize     = 48
	coverGap      = space.Px12
	coverRadius   = tok.R8

	// trackRowGap 是歌名与第二行（UP 名 · 时间 / 状态）之间的垂直间距。
	trackRowGap = space.Px2

	// dockPlayBtn 是居中主播放键直径（原型 `.play-main-btn { width: 40px; height: 40px }`）。
	dockPlayBtn float32 = 40

	// dockIconHit 是底部播放坞图标键命中尺寸（原型 `.icon-btn { width: 32px; height: 32px }`）。
	dockIconHit = tok.IconHitRow

	// 顶部通栏精准进度条尺寸（原型 `.scrubber-hit` / `.scrubber-rail` / `.scrubber-thumb`）。
	scrubberHitH     float32 = 12
	scrubberRailIdle float32 = 3
	scrubberRailHot  float32 = 6
	scrubberThumb    float32 = 12

	// playbarRightGap 是右列控件间标准缝。
	playbarRightGap = space.Px6

	// artistMinW 是 UP 名在窄宽度下的保底宽度，防止被挤成 0 宽。
	artistMinW = 48

	// playbarActionsW 是左列动作区（喜欢心形 + 加入歌单）的宽度参考。
	playbarActionsW = 2 * iconHitMd

	// trackTextMinW 是左列文字列保底宽。
	trackTextMinW = 76

	// playbarLeftMinW 是左列保底宽（封面 + 缝 + 文字列 + 缝 + 动作区）。
	playbarLeftMinW = coverSize + coverGap + trackTextMinW + coverGap + playbarActionsW
)

// drawerTip 是播放列表开关悬停提示。
func drawerTip(open bool) string {
	if open {
		return "收起播放列表"
	}
	return "打开播放列表"
}

// viewTrackText 是封面右边那一列文字：
// 第一行 13.5px semi-bold 单行截断歌名（有歌时点击打开沉浸全屏）；
// 第二行 UP 名（可点进空间）· 等宽时间读数 `01:29 / 05:12`（重连/停止时干净显示状态）。
func (s *Shell) viewTrackText(c *ui.Context, st app.State, t *ui.Theme) {
	p := tok.Of(t)
	title := tclean.Clean(st.Title).Title
	artist, artistMid := st.Artist, st.ArtistMid

	if st.Err != "" && st.FailedTitle != "" {
		title = tclean.Clean(st.FailedTitle).Title
		artist, artistMid = st.FailedArtist, 0
	} else if !st.HasTrack {
		title = "还没有打开文件"
		if st.Starting {
			title = "正在启动应用…"
		}
	}

	ui.Column(c).Grow(1).MinWidth(0).Gap(trackRowGap).Children(func() {
		ui.Row(c).Gap(space.Px6).AlignItems(ui.Center).MinWidth(0).Children(func() {
			name := ui.Text(c, title).FontSize(scale.Font(c, scale.Size14)).FontWeight(600).FixedLineHeight(19.5).
				TextColor(textColor(t, st.HasTrack)).
				MaxLines(1).Ellipsis("…")
			if st.HasTrack {
				name = name.OnClick(func() { s.openFullPlayer() })
				if name.Hovered() {
					name = name.Underline()
				}
			}
		})

		// 第二行：出错时不在此处堆第三行碎片文案（出错信号与详情在红底播放键上）；
		// 重连 / 停止显示对应状态；常规态显示「UP 名 · 01:29 / 05:12」。
		switch {
		case st.Err != "":
			if st.HasTrack && artist != "" {
				s.viewArtist(c, artist, artistMid, t)
			}
		case st.Reconnecting:
			s.viewTrackReconnecting(c, st, t)
		case st.Stopped:
			s.viewTrackStopped(c, st, t)
		case st.HasTrack:
			ui.Row(c).Gap(space.Px6).AlignItems(ui.Center).MinWidth(0).Children(func() {
				if artist != "" {
					s.viewArtist(c, artist, artistMid, t)
					ui.Text(c, "·").FontSize(scale.Font(c, scale.Size12)).TextColor(p.Text3).Shrink(0)
				}
				typo.Mono(ui.Text(c, dockTimeText(st.Position, st.Duration))).
					FontSize(scale.Font(c, scale.Size11)).TextColor(p.Text3).
					SingleLine().Shrink(0)
			})
		}
	})
}

// viewTrackReconnecting 是播放坞里「正在重连」那一行（带转圈和完整悬停提示）。
func (s *Shell) viewTrackReconnecting(c *ui.Context, st app.State, t *ui.Theme) {
	msg := "正在重连"
	tip := "网络不稳，正在重连"
	if st.ReconnectAttempt > 0 {
		tip += fmt.Sprintf("（第 %d 次）", st.ReconnectAttempt)
	}
	tip += "…"
	ui.Row(c).Gap(space.Px4).AlignItems(ui.Center).Children(func() {
		ui.Spinner(c).Size(statusLineSpinnerSize, statusLineSpinnerSize).Label("正在重连")
		s.withTip(c, ui.Text(c, msg).FontSize(scale.Font(c, scale.Size12)).
			TextColor(t.TextMuted).MaxLines(1).Ellipsis("…").Grow(1), tip)
	})
}

// viewTrackStopped 是播放坞里「已停止 / 这一串放完了」状态行。
func (s *Shell) viewTrackStopped(c *ui.Context, st app.State, t *ui.Theme) {
	msg := "已停止"
	if st.QueueFinished {
		msg = "这一串放完了"
	}
	ui.Text(c, msg).FontSize(scale.Font(c, scale.Size12)).
		TextColor(t.TextMuted).MaxLines(1).Ellipsis("…")
}

// viewTrackActions 是左列文字右边的动作区：
// 心形喜欢按钮（已喜欢用 `p.Heart` 玫瑰红）+ `+` 加入歌单按钮（在线曲目打开收藏夹选择弹窗）。
func (s *Shell) viewTrackActions(c *ui.Context, st app.State) {
	likeable := s.app.Likeable()
	canAddFolder := st.HasTrack && st.Source != app.SourceLocal
	if !likeable && !canAddFolder {
		return
	}
	p := tok.Of(c.Theme())
	ui.Row(c).Gap(space.Px2).AlignItems(ui.Center).Shrink(0).Children(func() {
		if likeable {
			faved := s.playingFavorite()
			name, label := "heart", "喜欢"
			opts := pbDockBtnOpts{}
			if faved {
				name, label = "heart-on", "取消喜欢"
				opts.Color = p.Heart
				opts.HoverColor = p.Heart
			}
			if s.withTip(c, pbDockIconBtn(c, "pb-like", name, label, opts), favTooltip(faved)).Clicked() {
				s.likeCurrentSet(!faved)
			}
		}
		if canAddFolder {
			if s.withTip(c, pbDockIconBtn(c, "pb-add-folder", "plus", "加入歌单", pbDockBtnOpts{}), "添加到歌单").Clicked() {
				if it, ok := s.app.PlayingItem(); ok {
					s.openFolderSelect(it)
				} else if it, ok := s.app.CurrentItem(); ok {
					s.openFolderSelect(it)
				} else {
					s.addToast("这一首还没有取回来，加不进歌单", notice.Warning)
				}
			}
		}
	})
}

// retryPlay 重试上一次失败的那一首。
func (s *Shell) retryPlay() {
	if err := s.app.Retry(); err != nil {
		s.addToast(err.Error(), notice.Danger)
	}
}

// openExternalURL 把一个网址交给默认浏览器。
func (s *Shell) openExternalURL(url string) {
	open := s.openExternal
	if open == nil {
		open = systemOpenLink
	}
	if err := open(url); err != nil {
		s.addToast("打不开："+err.Error(), notice.Danger)
	}
}

// viewArtist 是左列第二行的 UP 名（有编号时可点进空间、悬停下划线，无编号时为普通文字）。
func (s *Shell) viewArtist(c *ui.Context, name string, mid int64, t *ui.Theme) {
	if mid <= 0 {
		ui.Text(c, name).MinWidth(artistMinW).Shrink(1).FontSize(scale.Font(c, scale.Size12)).FixedLineHeight(17).
			TextColor(t.TextMuted).MaxLines(1).Ellipsis("…")
		return
	}
	if s.withTip(c, flatLink(c, name).Shrink(1).MinWidth(artistMinW).
		FontSize(scale.Font(c, scale.Size12)).FixedLineHeight(17).TextColor(t.TextMuted).
		MaxLines(1).Ellipsis("…"), list.OwnerTipText(name)).Clicked() {
		s.navigate(upPathPrefix + strconv.FormatInt(mid, 10))
	}
}

// heartLabel 是心形的无障碍名字 / 提示。
func heartLabel(faved bool) string {
	if faved {
		return "取消喜欢"
	}
	return "喜欢"
}

// favTooltip 是「喜欢」心形悬停提示。
func favTooltip(faved bool) string {
	return heartLabel(faved)
}

// qualitySwitchToast 在用户切到无损 / 杜比时提示自动降档规则。
func qualitySwitchToast(s *Shell, q bili.AudioQuality) {
	switch q {
	case bili.AudioLossless:
		s.addToast("已选无损：有些歌没有无损，会自动降档播放", notice.Success)
	case bili.AudioDolby:
		s.addToast("已选杜比全景声：有些歌没有杜比，会自动降档播放", notice.Success)
	}
}

// qualityChoices 是音质档位列表（从最高到省流量）。
var qualityChoices = []bili.AudioQuality{
	bili.AudioLossless,
	bili.AudioDolby,
	bili.AudioHigh,
	bili.AudioMedium,
	bili.AudioLow,
}

// errPlayKeyLabel 是出错且不可重试时播放键的无障碍名字。
const errPlayKeyLabel = "这一首放不出来，出错了"

// viewErrorPlayKey 是出错态的 40×40 圆形危险色播放键（可重试直接重试；不可重试打开错误详情弹层）。
func (s *Shell) viewErrorPlayKey(c *ui.Context, st app.State) ui.Element {
	t := c.Theme()

	tip := "打不开：" + errFullBody(st)
	if s.errDetailOpen {
		tip = ""
	}

	var b ui.Element
	if st.CanRetry {
		b = ui.ButtonBase(c).Label("重试这一首").
			Size(dockPlayBtn, dockPlayBtn).Padding(space.None, space.None).Radius(dockPlayBtn / 2).
			Background(t.Danger).
			OnClick(func() { s.retryPlay() })
		b.Children(func() {
			ic := ui.Icon(c, icon(iconRefresh)).FontSize(18).
				TextColor(readableOn(t.Danger, ui.RGB(255, 255, 255)))
			ic = flat.PressScale(ic, b.Pressed(), false)
		})
		b = s.withTip(c, b, tip)
		return b
	}

	b = ui.ButtonBase(c).Label(errPlayKeyLabel).
		Size(dockPlayBtn, dockPlayBtn).Padding(space.None, space.None).Radius(dockPlayBtn / 2).
		Background(t.Danger).
		OnClick(func() { s.errDetailOpen = !s.errDetailOpen })
	b.Children(func() {
		ic := ui.Icon(c, icon(iconWarning)).FontSize(18).
			TextColor(readableOn(t.Danger, ui.RGB(255, 255, 255)))
		ic = flat.PressScale(ic, b.Pressed(), false)
	})
	b = s.withTip(c, b, tip)
	s.pbPopover(c, b, &s.errDetailOpen, "错误详情", func() {
		s.guardAt("错误详情", func(c *ui.Context) { s.viewErrorDetail(c, st) })(c)
	})
	return b
}

// viewCover 是播放坞左侧 48×48 封面（圆角 `tok.R8`）。点它打开全屏舞台，悬停浮出暗罩 + 展开图标。
func (s *Shell) viewCover(c *ui.Context, st app.State) {
	if !st.HasTrack {
		return
	}
	wrap := ui.Row(c).Key("playbar-cover").Size(coverSize, coverSize).
		Focusable().
		Label(copyCoverActionsLabel)
	s.coverMenuShortcut(wrap)
	wrap.Children(func() {
		imgcache.ViewPlaceholderTitled(c, s.images, st.CoverURL, st.Title, coverSize, coverSize, coverRadius,
			icon(iconEmptyMusic)).
			Label("当前封面").
			Transition(coverTransition(coverIdentity(s, st)))

		if wrap.Hovered() {
			ui.Row(c).Absolute().Left(0).Top(0).Right(0).Bottom(0).Radius(coverRadius).
				PassThrough().Center().Background(ui.RGBA(0, 0, 0, scrim.Cover)).Children(func() {
				ui.Icon(c, pud.Icon("expand")).FontSize(18).
					TextColor(ui.RGBA(255, 255, 255, scrim.OnScrim)).
					PassThrough()
			})
		}
	})

	if wrap.RightClicked() {
		s.coverMenuOpen = !s.coverMenuOpen
	}
	s.pbPopover(c, wrap, &s.coverMenuOpen, "封面菜单", func() {
		s.guardAt("封面菜单", func(c *ui.Context) { s.viewCoverMenu(c, st) })(c)
	})

	if wrap.Clicked() {
		s.openFullPlayer()
	}
}

// viewPrevButton / viewNextButton 留给全屏播放器等调用方复用。
func (s *Shell) viewPrevButton(c *ui.Context) { s.viewPrevButtonOn(c, flat.ThemeBase) }

func (s *Shell) viewPrevButtonOn(c *ui.Context, base flat.Base) {
	if iconKeyOnBase(c, iconPrev, "上一首", iconSkip, !s.app.CanPrev(), base).
		Size(iconHitMd, iconHitMd).Padding(space.None, space.Px5).Clicked() {
		s.app.Prev()
	}
}

func (s *Shell) viewNextButton(c *ui.Context) { s.viewNextButtonOn(c, flat.ThemeBase) }

func (s *Shell) viewNextButtonOn(c *ui.Context, base flat.Base) {
	if iconKeyOnBase(c, iconNext, "下一首", iconSkip, !s.app.CanNext(), base).
		Size(iconHitMd, iconHitMd).Padding(space.None, space.Px5).Clicked() {
		s.app.Next()
	}
}

// viewPlayMode 是播放模式切换键（32×32，非顺序档亮起），左键循环切换、右键弹出四档菜单。
func (s *Shell) viewPlayMode(c *ui.Context, st app.State) {
	name := "order"
	switch st.PlayMode {
	case app.PlayModeLoop:
		name = "repeat"
	case app.PlayModeSingle:
		name = "repeat1"
	case app.PlayModeRandom:
		name = "shuffle"
	}
	btn := s.withTip(c, pbDockIconBtn(c, "pb-mode", name, "播放模式",
		pbDockBtnOpts{On: st.PlayMode != app.PlayModeSequence}), st.PlayMode.Desc())

	if btn.Clicked() {
		s.app.CyclePlayMode()
		s.refreshMenuChecked(s.app.Snapshot())
	}

	btn.ContextMenu(func(m *ui.Menu) {
		now := s.app.Snapshot()
		for _, mode := range app.PlayModes {
			if m.Item(mode.Desc()).Checked(mode == now.PlayMode).Chosen() {
				s.app.SetPlayMode(mode)
			}
		}
		if now.PlayMode == app.PlayModeRandom {
			m.Separator()
			if m.Item("保持分集顺序").Checked(now.KeepPagesOrderInRandom).Chosen() {
				s.app.SetKeepPagesOrderInRandom(!now.KeepPagesOrderInRandom)
			}
		}
	})
}

// pickAndEnqueue 弹文件框，把选中的歌加到队列尾部。
func (s *Shell) pickAndEnqueue() {
	win := s.win
	pick := s.pickAudio
	go func() {
		paths, err := pick(win)
		if err != nil {
			s.addToast("打不开文件框："+err.Error(), notice.Danger)
			return
		}
		if len(paths) == 0 {
			return
		}
		s.enqueuePicked(paths)
	}()
}

// pickAudioFile 是真的那一份文件框。
func pickAudioFile(win *mygo.Window) ([]string, error) {
	return platform.PickAudioFile(win)
}

// scrubberBufferedColor 是顶部通栏进度条已缓冲段颜色（浅/深双主题下均与空轨清晰区分）。
func scrubberBufferedColor(p tok.Palette) ui.Color {
	if p.Dark {
		return p.BgElevated.Mix(p.Text3, 0.72)
	}
	return p.LineStrong.Mix(p.Text3, 0.48)
}

// viewTopScrubber 是横跨窗口全宽的顶部精准进度条（原型 `.scrubber-hit`）。
//
//   - 12px 高命中区紧贴播放坞顶部，全宽无左右内边距；
//   - 轨道常态 3px，悬停 / 拖动 / 获焦时平滑展开到 6px，出现 12px 圆形旋钮；
//   - 支持已缓冲进度（`st.Buffered`）、点缀色渐变已播进度、章节竖线刻度；
//   - 悬停 / 拖动时在指针正上方浮出高对比气泡显示 `mm:ss`（落在章节内附带章节名）；
//   - 播放中通过 `Painter.AnimationFrame()` 在绘制期直读 `PlayPosition()`，暂停或失焦停止要帧；
//   - 拖动严格使用 `Pressed()`，绝不累加 `Dragged()` 位移；键盘获焦时 `←`/`→` 同步 seek。
func (s *Shell) viewTopScrubber(c *ui.Context, st app.State) {
	known := st.Duration > 0
	chs := st.Chapters
	p := tok.Of(c.Theme())

	sl := ui.SliderBase(c.Key("playbar-scrubber"), &s.scrub, 0, 1).
		Label("播放进度").Disabled(!known).FocusRing(false).
		Absolute().Left(0).Right(0).Top(0).Height(scrubberHitH)

	// 按下/松手/键盘方向键状态机（必须在建好滑块后、算 frac 之前更新 s.scrub）。
	switch held := sl.Pressed(); {
	case held && !s.held:
		s.held = true
		s.scrubPressX, _, _ = sl.PointerPosition()
		s.scrubPressPos = st.Position
		s.app.ScrubStart()
	case !held && s.held:
		s.held = false
		s.app.ScrubEnd(snappedScrub(sl, s.scrub, s.scrubPressX, s.scrubPressPos, st.Duration, chs))
	case !s.held && sl.Changed() && known:
		// 键盘聚焦在进度条上按 ←/→ 时立即 seek。
		s.app.SeekTo(time.Duration(min(max(s.scrub, 0), 1) * float64(st.Duration)))
	case !s.held && known:
		s.scrub = float64(st.Position) / float64(st.Duration)
	}

	frac := float32(0)
	if known {
		frac = min(max(float32(s.scrub), 0), 1)
	}

	focus := sl.FocusVisible()
	hovered := !sl.IsDisabled() && sl.Hovered()
	hotTarget := float32(0)
	if hovered || s.held || focus {
		hotTarget = 1
	}
	heat := sl.Animate("scrubber-heat", hotTarget, 140*time.Millisecond)

	var bufFrac float32
	if known && st.Buffered > 0 && st.Buffered < st.Duration {
		bufFrac = min(max(float32(float64(st.Buffered)/float64(st.Duration)), 0), 1)
	}
	livePlaying := known && st.Playing
	dur := st.Duration
	durFloat := float64(dur)
	railCol := p.Line
	bufCol := scrubberBufferedColor(p)
	accentFrom := p.Accent
	accentTo := p.Accent2
	tickCol := p.BgElevated.Alpha(0.85)
	knobFill := p.PrimaryBg
	knobStroke := p.BgElevated

	sl.Draw(func(pp *ui.Painter, r ui.Rect) {
		curFrac := frac
		if livePlaying && !sl.Pressed() && !sl.IsDisabled() {
			curFrac = min(max(float32(float64(s.app.PlayPosition())/durFloat), 0), 1)
			if s.presence.seen() {
				pp.AnimationFrame()
			}
		}

		hot := heat
		if sl.IsDisabled() {
			hot = 0
		}
		railH := scrubberRailIdle + (scrubberRailHot-scrubberRailIdle)*hot
		cy := r.Y + r.H/2
		railY := cy - railH/2
		rail := ui.Rect{X: r.X, Y: railY, W: r.W, H: railH}
		pp.Fill(rail, railCol, 0)

		// 已缓冲进度段
		if bufFrac > 0 && !sl.IsDisabled() {
			pp.Fill(ui.Rect{X: r.X, Y: railY, W: r.W * bufFrac, H: railH}, bufCol, 0)
		}

		// 已播进度段（点缀色渐变）
		fillW := r.W * curFrac
		if fillW > 0 && !sl.IsDisabled() {
			pp.FillGradient(ui.Rect{X: r.X, Y: railY, W: fillW, H: railH},
				ui.LinearGradient{From: accentFrom, To: accentTo, Angle: 90}, 0)
		}

		// 章节刻度竖线（无额外切片分配）
		if known && len(chs) >= 2 {
			for _, ch := range chs {
				if ch.At <= 0 || ch.At >= dur {
					continue
				}
				tx := r.X + r.W*float32(float64(ch.At)/durFloat)
				pp.Fill(ui.Rect{X: tx - 1, Y: railY, W: 2, H: railH}, tickCol, 0)
			}
		}

		// 悬停 / 拖动 / 键盘获焦时绘制 12px 圆形旋钮
		if !sl.IsDisabled() && (hovered || s.held || focus || hot > 0.05) {
			alpha := max(hot, boolAlpha(hovered || s.held || focus))
			rad := scrubberThumb / 2
			cx := min(max(r.X+fillW, r.X+rad), r.X+r.W-rad)
			knob := ui.Rect{X: cx - rad, Y: cy - rad, W: scrubberThumb, H: scrubberThumb}
			pp.Shadow(knob, rad, 0, 1, 4, 0, ui.RGBA(0, 0, 0, 0.30*alpha))
			pp.Fill(knob, knobFill.Alpha(alpha), rad)
			pp.Stroke(knob, knobStroke.Alpha(alpha), rad, 2)
			if focus {
				pp.FocusRing(knob, [4]float32{rad, rad, rad, rad})
			}
		}
	})

	// 悬停 / 拖动悬浮时间气泡（仅在交互态才请求 PointerPosition，零空闲分配）
	if known && (hovered || s.held) {
		s.viewScrubberTooltip(c, sl, st, p)
	}
}

// viewScrubberTooltip 在顶部进度条指针上方绘制 `mm:ss`（及当前章节名）悬浮气泡。
func (s *Shell) viewScrubberTooltip(c *ui.Context, sl ui.Element, st app.State, p tok.Palette) {
	r := sl.Bounds()
	if r.W <= 0 {
		return
	}
	hoverFrac := min(max(float32(s.scrub), 0), 1)
	if !s.held {
		if px, _, ok := sl.PointerPosition(); ok {
			hoverFrac = min(max(px/r.W, 0), 1)
		}
	}
	hoverDur := time.Duration(float64(hoverFrac) * float64(st.Duration))
	tip := scrubberTimeText(hoverDur)
	if chTitle := activeChapterTitle(st.Chapters, hoverDur); chTitle != "" {
		tip += " · " + chTitle
	}

	tw, th := c.MeasureText(0, ui.Span{Text: tip, Size: scale.Size11, Weight: 600})
	boxW := max(tw+float32(space.Px16), 44)
	boxH := max(th+float32(space.Px6), 22)
	winW := windowW(c)
	if winW <= 0 {
		winW = r.X + r.W
	}
	cx := r.X + hoverFrac*r.W
	leftX := min(max(cx-boxW/2, space.Px8), max(float32(space.Px8), winW-boxW-space.Px8))
	topY := r.Y - boxH - space.Px6
	if topY < space.Px4 {
		topY = r.Y + scrubberHitH + space.Px4
	}

	ui.Overlay(c, func() {
		bubble := ui.Box(c).Key("pb-scrubber-tip").
			Absolute().Left(leftX).Top(topY).
			Padding(space.Px3, space.Px8).Radius(tok.R6).
			Background(p.PrimaryBg).
			PassThrough().Role(ui.RoleTooltip)
		shadow.Pop(bubble, c.Theme()).Children(func() {
			typo.Mono(ui.Text(c, tip)).FontSize(scale.Size11).FontWeight(600).
				TextColor(p.PrimaryFg).SingleLine()
		})
	})
}

// activeChapterTitle 返回时刻 at 命中的章节标题；未命中或无章节返回空串。
func activeChapterTitle(chapters []app.Chapter, at time.Duration) string {
	if len(chapters) == 0 {
		return ""
	}
	cur := -1
	for i, ch := range chapters {
		if ch.At <= at {
			cur = i
		} else {
			break
		}
	}
	if cur < 0 {
		return ""
	}
	if end := chapters[cur].End; end > 0 && at > end {
		return ""
	}
	return chapters[cur].Title
}

// textColor 是一条曲目名该用的颜色：没歌的时候用弱化的，别让人以为能点。
func textColor(t *ui.Theme, has bool) ui.Color {
	if has {
		return t.Text
	}
	return t.TextMuted
}

// titleClickable 报在线稿件是否有可跳的 B 站视频页（供错误详情等处复用）。
func titleClickable(st app.State) bool {
	return st.HasTrack && st.Source != app.SourceLocal && st.BiliURL != ""
}

// clock 把时长写成 m:ss；超过一小时写成 hh:mm:ss。
func clock(d time.Duration) string {
	if d <= 0 {
		return "0:00"
	}
	s := int(d.Seconds())
	if s >= 3600 {
		return fmt.Sprintf("%02d:%02d:%02d", s/3600, (s%3600)/60, s%60)
	}
	return fmt.Sprintf("%d:%02d", s/60, s%60)
}

// clockOrDash 是单个时间读数：读不到时写 `-:--`。
func clockOrDash(d time.Duration) string {
	if d <= 0 {
		return "-:--"
	}
	return clock(d)
}

// scrubberTimeText 把进度条气泡时间写成 `mm:ss`（超一小时写成 `hh:mm:ss`）。
func scrubberTimeText(d time.Duration) string {
	if d <= 0 {
		return "00:00"
	}
	s := int(d.Seconds())
	if s >= 3600 {
		return fmt.Sprintf("%02d:%02d:%02d", s/3600, (s%3600)/60, s%60)
	}
	return fmt.Sprintf("%02d:%02d", s/60, s%60)
}

type dockTimeCacheEntry struct {
	posSec int64
	durSec int64
	text   string
}

var dockTimeCache atomic.Pointer[dockTimeCacheEntry]

// appendTwoDigits 将 0..99 格式化为两位十进制数字追加到 dst。
func appendTwoDigits(dst []byte, n int64) []byte {
	return append(dst, byte('0'+n/10), byte('0'+n%10))
}

// appendClockSec 按整秒格式化时长：>= 1 小时写 hh:mm:ss，否则按 padMin 写 mm:ss 或 m:ss。
func appendClockSec(dst []byte, sec int64, padMin bool) []byte {
	if sec < 0 {
		sec = 0
	}
	if sec >= 3600 {
		h := sec / 3600
		if h < 100 {
			dst = appendTwoDigits(dst, h)
		} else {
			dst = strconv.AppendInt(dst, h, 10)
		}
		dst = append(dst, ':')
		dst = appendTwoDigits(dst, (sec%3600)/60)
		dst = append(dst, ':')
		return appendTwoDigits(dst, sec%60)
	}
	m := sec / 60
	if padMin && m < 10 {
		dst = appendTwoDigits(dst, m)
	} else {
		dst = strconv.AppendInt(dst, m, 10)
	}
	dst = append(dst, ':')
	return appendTwoDigits(dst, sec%60)
}

// dockTimeText 格式化底部播放坞左列等宽时间读数（原型 `01:29 / 05:12`）。
// 按整秒缓存最近一次结果，同一秒内逐帧重绘零分配。
func dockTimeText(pos, dur time.Duration) string {
	if dur <= 0 {
		return "-:-- / -:--"
	}
	posSec := int64(pos / time.Second)
	if posSec < 0 {
		posSec = 0
	}
	durSec := int64(dur / time.Second)
	if e := dockTimeCache.Load(); e != nil && e.posSec == posSec && e.durSec == durSec {
		return e.text
	}
	padMin := durSec < 3600 && posSec < 3600
	var buf [32]byte
	b := appendClockSec(buf[:0], posSec, padMin)
	b = append(b, " / "...)
	b = appendClockSec(b, durSec, padMin)
	text := string(b)
	dockTimeCache.Store(&dockTimeCacheEntry{posSec: posSec, durSec: durSec, text: text})
	return text
}
