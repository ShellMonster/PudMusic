// 全屏播放器的顶栏三态切换器、歌词舞台左栏 / 窄窗紧凑头、MV 影院舞台与频谱 EQ 工作台。
//
// 数值对齐 PC 声学工作台原型 `styles.css`：
// `.full-top` / `.full-seg` / `.full-lyrics-grid` / `.full-art` / `.cinema-wrap` / `.spectrum-bars`。
package ui

import (
	"strconv"
	"time"

	"github.com/ShellMonster/PudMusic/internal/app"
	"github.com/ShellMonster/PudMusic/internal/service/audio"
	"github.com/ShellMonster/PudMusic/internal/service/lyrics"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/imgcache"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/motion"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/pud"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/scale"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/shadow"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/space"
	tclean "github.com/ShellMonster/PudMusic/internal/ui/widgets/title"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/tok"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/typo"
	"github.com/egoist/mygo/ui"
)

// fullCoverPausedScale 是暂停时封面缩到的比例（原型 `.full-art.paused { transform: scale(0.93) }`），
// 过渡 500ms ease-out。
const fullCoverPausedScale = 0.93

var fullCoverAnim = ui.Animation{Duration: 500 * time.Millisecond, Ease: motion.EaseOut}

// viewFullTop 是顶栏：左（收起键 + 轻提示 NOW PLAYING · i / n）、中（三态玻璃分段药丸）、右（译 / 封面墙 / 评论 / 队列）。
//
// 🔴 **左边必须让开红黄绿**：隐藏标题栏的窗口里系统控件叠在内容**上面**，而满屏把普通顶栏
// 整条盖住了——所以左边留白是 `TitleBar().Left + 20`。同一条顶栏还要能拖窗口。
func (s *Shell) viewFullTop(c *ui.Context, st app.State, g fullGeo) {
	tb := c.TitleBar()
	p := tok.OfFull(c.Theme())
	q := s.app.Queue()
	idx, n := q.CurrentIndex(), q.Len()
	nowLabel := s.full.txt.nowPlaying(idx, n)
	hasTrans := st.HasTrack && lyricsHaveTranslation(s.app.Lyrics().Rows)

	ui.Row(c).Key("full-top").
		Absolute().Left(0).Right(0).Top(0).Height(max(tb.Height, fullTopH)).
		Padding(space.Px16, fullTopPadX, space.Px16, tb.Left+fullTopPadX).Gap(space.Px12).AlignItems(ui.Center).DragWindow().
		Children(func() {
			// 左组：收起键 + 轻量 NOW PLAYING · i / n 元数据。
			ui.Row(c).Key("full-top-left").Grow(1).MinWidth(0).Gap(space.Px12).AlignItems(ui.Center).Children(func() {
				if pud.IconBtn(c, "full:close", "down", "收起满屏播放器", pud.IconOpts{Color: p.Text, HoverColor: p.Text}).Clicked() {
					s.closeFullPlayer()
				}
				if g.winW == 0 || g.winW >= 820 {
					fullMono(c, nowLabel, scale.Size11, 500, 11*0.14, p.Text3).Ellipsis("…")
				}
			})

			// 中组：暗玻璃药丸三态切换器（歌词舞台 | MV 影院 | 频谱与 EQ）。
			if st.HasTrack {
				s.viewFullModeSeg(c)
			}

			// 右组：译 / 封面墙 / 评论 / 队列。
			ui.Row(c).Key("full-top-right").Grow(1).MinWidth(0).Gap(space.Px6).Justify(ui.End).AlignItems(ui.Center).Children(func() {
				if st.HasTrack {
					s.viewFullTopTransToggle(c, hasTrans, p)
					wallOn := s.full.wall.open
					if s.withTip(c, pud.IconBtn(c, "full:wall", "wall", wallKeyLabel(wallOn),
						pud.IconOpts{On: wallOn, Color: p.Text, HoverColor: p.Text}), wallKeyLabel(wallOn)).Clicked() {
						if !wallOn && (s.full.mode == fullModeMV || s.app.VideoPhase() != app.VideoOff) {
							s.stopFullVideo()
						}
						s.full.wall.toggle()
					}
					if s.app.CommentsWorthAsking() {
						count := s.app.CommentCount()
						b := pud.IconBtn(c, "full:comments", "comment", commentsKeyLabel(count),
							pud.IconOpts{Color: p.Text, HoverColor: p.Text, Count: playbarCountText(count)})
						if s.withTip(c, b, commentsKeyTip(count)).Clicked() {
							s.openCommentsDrawer()
						}
					}
				}
				if s.withTip(c, pud.IconBtn(c, "full:queue", "queue", "打开播放列表",
					pud.IconOpts{Color: p.Text, HoverColor: p.Text}), drawerTip(s.drawerOpen)).Clicked() {
					s.toggleQueueDrawer()
				}
			})
		})
}

// viewFullModeSeg 是顶栏居中的暗玻璃药丸三态切换器（原型 `.full-seg`）：
// 「歌词舞台 | MV 影院 | 频谱与 EQ」，激活态为 `#FFFFFF` 底 + `#09090B` 深字。
func (s *Shell) viewFullModeSeg(c *ui.Context) {
	ui.Row(c).Key("full-seg").Shrink(0).
		Background(ui.RGBA(255, 255, 255, 0.09)).
		Border(1, ui.RGBA(255, 255, 255, 0.08)).
		Padding(space.Px4).Radius(tok.Pill).Gap(space.Px2).AlignItems(ui.Center).
		Role(ui.RoleTabList).Label("满屏模式切换").
		Children(func() {
			s.viewFullSegItem(c, "full:mode:lyrics", "歌词舞台", fullModeLyrics)
			s.viewFullSegItem(c, "full:mode:mv", "MV 影院", fullModeMV)
			s.viewFullSegItem(c, "full:mode:studio", "频谱与 EQ", fullModeStudio)
		})
}

func (s *Shell) viewFullSegItem(c *ui.Context, key, label string, mode fullStageMode) {
	active := !s.full.wall.open && s.full.mode == mode
	b := ui.ButtonBase(c).Key(key).Label(label).Role(ui.RoleTab).
		Height(28).PaddingX(space.Px16).Radius(tok.Pill).Shrink(0).
		AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer)
	fg := ui.RGBA(255, 255, 255, 0.68)
	if active {
		b = b.Background(ui.Hex("#FFFFFF"))
		fg = ui.Hex("#09090B")
	} else if b.Hovered() {
		b = b.Background(ui.RGBA(255, 255, 255, 0.10))
		fg = ui.Hex("#FFFFFF")
	}
	b.Children(func() {
		ui.Text(c, label).FontSize(scale.Font(c, scale.Size13)).FontWeight(600).TextColor(fg).SingleLine()
	})
	if b.Clicked() {
		s.setFullMode(mode)
	}
}

// viewFullTopTransToggle 是顶栏右侧的「译」快捷开关（同步 `s.full.lyTrans`）。
func (s *Shell) viewFullTopTransToggle(c *ui.Context, hasTrans bool, p tok.Palette) {
	on := s.full.lyTrans && hasTrans
	b := ui.ButtonBase(c).Key("full:top:trans").Label("开关歌词翻译").
		Size(tok.IconHit, tok.IconHit).Radius(tok.R8).Shrink(0).
		AlignItems(ui.Center).Justify(ui.Center).Disabled(!hasTrans)
	fg := p.Text
	if on {
		b = b.Background(ui.RGBA(255, 255, 255, 0.16))
		fg = ui.Hex("#FFFFFF")
	} else if b.Hovered() && hasTrans {
		b = b.Background(p.Hover)
	}
	if !hasTrans {
		b = b.Opacity(0.5)
	}
	b.Children(func() {
		ui.Text(c, "译").FontSize(scale.Font(c, scale.Size12)).FontWeight(700).TextColor(fg).SingleLine()
	})
	if s.withTip(c, b, "开关歌词翻译").Clicked() {
		s.full.lyTrans = !s.full.lyTrans
	}
}

// viewFullLeft 是歌词舞台宽窗左栏：封面 + 下面的歌名 / 歌手 / 音质与 MV 切换胶囊。
func (s *Shell) viewFullLeft(c *ui.Context, st app.State, g fullGeo, prefs app.FullPlayerPrefs) {
	if g.cover.W > 0 {
		s.full.coverRect = g.cover
		s.viewFullCoverBox(c, st, g.cover, fullCoverRadius, true)
	}
	s.viewFullInfo(c, st, g)
}

// viewFullNarrowHeader 是窄窗（winW <= 1024）歌词舞台顶部的紧凑曲目头（64×64 封面 + 标题 + 歌手 + 徽章），
// 堆叠在下方通栏同步歌词之上，确保窄窗始终可见同步歌词。
func (s *Shell) viewFullNarrowHeader(c *ui.Context, st app.State, g fullGeo, prefs app.FullPlayerPrefs) {
	p := tok.OfFull(c.Theme())
	r := g.narrowHeader
	if g.cover.W > 0 {
		s.full.coverRect = g.cover
		s.viewFullCoverBox(c, st, g.cover, tok.R10, false)
	}
	textX := r.X
	textW := r.W
	if g.cover.W > 0 {
		textX = g.cover.X + g.cover.W + space.Px14
		textW = max(r.W-g.cover.W-space.Px14, 120)
	}
	ui.Row(c).Key("full-narrow-header").Absolute().Left(textX).Top(r.Y).Width(textW).Height(r.H).
		Gap(space.Px12).AlignItems(ui.Center).Children(func() {
		ui.Column(c).Grow(1).MinWidth(0).Gap(space.Px4).Children(func() {
			typo.Display(ui.Text(c, tclean.Clean(st.Title).Title), scale.Font(c, 18)).
				FixedLineHeight(scale.Font(c, 18) * 1.25).TextColor(p.Text).SingleLine().Ellipsis("…")
			ui.Row(c).FillWidth().Gap(space.Px8).AlignItems(ui.Center).Children(func() {
				if st.Artist != "" {
					ui.Text(c, st.Artist).FontSize(scale.Font(c, scale.Size13)).TextColor(p.Text2).SingleLine().Ellipsis("…")
				}
				s.viewFullTrackMetaBadges(c, st, p, false)
			})
		})
		if s.app.VideoAvailable() {
			s.viewFullSwitchMVBtn(c, "full:narrow:mv")
		}
	})
}

// viewFullCover 兼容外部测试调用签名的满屏封面入口。
func (s *Shell) viewFullCover(c *ui.Context, st app.State, r ui.Rect, _ app.VideoPhase) {
	s.viewFullCoverBox(c, st, r, fullCoverRadius, true)
}

// viewFullCoverBox 是满屏封面——宽窗下和播放条封面做共享元素转场，暂停时缩到 0.93，右键开封面菜单。
func (s *Shell) viewFullCoverBox(c *ui.Context, st app.State, r ui.Rect, radius float32, animateScale bool) {
	scaleTo := float32(1)
	if animateScale && !st.Playing {
		scaleTo = fullCoverPausedScale
	}
	box := shadow.FullCover(ui.Box(c).Key("full-cover").
		Absolute().Left(r.X).Top(r.Y).Size(r.W, r.H).Radius(radius).
		Background(ui.RGBA(255, 255, 255, 0.06))).
		// 🔴 **可聚焦**：没有它，键盘（菜单键 / Shift+F10）够不着这一份菜单。
		// ⚠️ 名字不能叫「当前封面」：里面那张图已经有一个了。
		Focusable().Label(copyCoverActionsLabel)
	if animateScale {
		// 锚定到封面左下角缩放：暂停与播放时封面左缘始终与下方标题严格齐平，底边到标题的间距保持恒定。
		dx := -(r.W * (1 - scaleTo) / 2)
		dy := r.H * (1 - scaleTo) / 2
		box = box.AnimatePose(ui.Pose{X: dx, Y: dy, Scale: scaleTo}, fullCoverAnim)
	}
	box.Children(func() {
		if st.CoverURL == "" || !s.pageImages().GetSized(st.CoverURL, r.W, r.H).Ready() {
			ui.Box(c).Key("full-cover-empty").Size(r.W, r.H).Center().Label("当前封面").Children(func() {
				ui.Icon(c, pud.Icon("image")).FontSize(max(r.W*0.22, 20)).TextColor(tok.Full.Text3)
			})
			return
		}
		id := coverIdentity(s, st)
		cover := imgcache.ViewFlat(c, s.pageImages(), st.CoverURL, r.W, r.H, radius).
			Label("当前封面").Key(s.fullCoverKeyFor(st.CoverURL))
		cover.Transition(s.fullCoverMatchFor(id))
	})
	// 右键 / 菜单键开封面弹层，内容和播放条封面是同一份。
	if box.RightClicked() {
		s.coverMenuOpen = !s.coverMenuOpen
	}
	s.coverMenuShortcut(box)
	if s.coverMenuOpen {
		ui.PopoverBase(c, box, &s.coverMenuOpen, func(panel ui.Element) {
			pud.PopStyle(c, panel, "full-pop-cover", tok.PopMinW).
				AttachTo(box, ui.AnchorBottomStart, ui.AnchorTopStart).
				Margin(space.Px12, space.None, space.None, space.None)
			ui.Column(c).Children(func() { s.viewCoverMenu(c, st) })
		})
	}
}

// fullCoverKeyFor 是满屏封面格子的键（带封面地址）。拼出来的字符串缓存着，地址不变就不再拼。
func (s *Shell) fullCoverKeyFor(url string) any {
	if s.fullCoverKey == nil || s.fullCoverKeyURL != url {
		s.fullCoverKeyURL, s.fullCoverKey = url, "full-cover-art:"+url
	}
	return s.fullCoverKey
}

// fullCoverGhost 是封面进场的起点和退场的终点：全透明。
var fullCoverGhost = ui.Motion{Opacity: 0}

// fullCoverMatchFor 是「共享元素 + 淡入淡出」的转场。按身份缓存，身份不变就原样返回。
func (s *Shell) fullCoverMatchFor(id string) ui.ElementTransition {
	if s.fullCoverTrID != id || s.fullCoverTr.Match == nil {
		s.fullCoverTrID, s.fullCoverTr = id, coverTransition(id)
		s.fullCoverTr.Enter, s.fullCoverTr.Exit = &fullCoverGhost, &fullCoverGhost
	}
	return s.fullCoverTr
}

// coverIdentity 是共享元素这一次的身份：当前这一首的判重标识。
//
// 认不出是哪一首时退回按播放状态拼一个。**不能留空**：空串能和任何一首的空串对上，
// 转场就变成了「从随便哪张封面飞过来」。
func coverIdentity(s *Shell, st app.State) string {
	if cur, ok := s.pageInput().Current, s.pageInput().HasCurrent; ok {
		if id := cur.Identity(); id != "" {
			return id
		}
	}
	return "state:" + st.Path
}

// fullTitleSize 是宽窗左栏歌名字号（对齐原型 22–26px 现代粗体无衬线）。
func fullTitleSize(winW float32) float32 { return min(max(winW*0.022, 22), 28) }

// viewFullInfo 是宽窗封面下面那一块：粗体无衬线歌名、歌手、音质/码率徽章 + 「切换看 MV →」胶囊。
func (s *Shell) viewFullInfo(c *ui.Context, st app.State, g fullGeo) {
	p := tok.OfFull(c.Theme())
	size := fullTitleSize(g.winW)
	ui.Column(c).Key("full-info").Absolute().Left(g.info.X).Top(g.info.Y).Width(g.info.W).
		Gap(space.Px4).Children(func() {
		typo.Display(ui.Text(c, tclean.Clean(st.Title).Title), scale.Font(c, size)).
			FixedLineHeight(scale.Font(c, size) * 1.25).TextColor(p.Text).SingleLine().Ellipsis("…")
		s.viewFullArtist(c, st, p)
		s.viewFullMetaRow(c, st, p)
	})
}

// viewFullMetaRow 是左栏信息区的音质徽章、弹幕数与「切换看 MV →」胶囊行。
func (s *Shell) viewFullMetaRow(c *ui.Context, st app.State, p tok.Palette) {
	hasVideo := s.app.VideoAvailable()
	hasQuality := st.Quality != ""
	localFmt := ""
	if !hasQuality && st.Source == app.SourceLocal {
		localFmt = s.full.txt.formatBadge(st.Path)
	}
	dmCount := len(s.app.Danmaku().Items)
	if !hasVideo && !hasQuality && localFmt == "" && dmCount == 0 {
		return
	}
	ui.Row(c).Key("full-meta-row").FillWidth().Margin(space.Px6, space.None, space.None, space.None).
		Gap(space.Px8).AlignItems(ui.Center).Children(func() {
		s.viewFullTrackMetaBadges(c, st, p, true)
		if dmCount > 0 {
			ui.Row(c).Gap(space.Px4).AlignItems(ui.Center).Children(func() {
				ui.Icon(c, pud.Icon("danmaku")).FontSize(12).TextColor(p.Text3)
				fullMono(c, playCountText(int64(dmCount)), scale.Size11, 400, 0, p.Text3)
			})
		}
		if hasVideo {
			s.viewFullSwitchMVBtn(c, "full:switch-mv")
		}
	})
}

// viewFullTrackMetaBadges 画音质徽章与码率/格式文字（无额外分配）。
func (s *Shell) viewFullTrackMetaBadges(c *ui.Context, st app.State, p tok.Palette, showNote bool) {
	if st.Quality != "" {
		badge, hires, note := s.full.txt.qualityMeta(st.Quality)
		bg, fg, border := ui.RGBA(255, 255, 255, 0.08), p.Text2, ui.RGBA(255, 255, 255, 0.14)
		if hires {
			bg, fg, border = p.AccentSoft, p.AccentText, p.AccentBorder
		}
		ui.Box(c).Height(20).PaddingX(space.Px6).Radius(tok.R4).
			Background(bg).Border(1, border).Center().Shrink(0).Children(func() {
			fullMono(c, badge, 10, 700, 0.4, fg)
		})
		if showNote && note != "" && note != badge {
			fullMono(c, note, scale.Size11, 400, 0, ui.RGBA(255, 255, 255, 0.52))
		}
		return
	}
	if st.Source == app.SourceLocal {
		if fmtLabel := s.full.txt.formatBadge(st.Path); fmtLabel != "" {
			ui.Box(c).Height(20).PaddingX(space.Px6).Radius(tok.R4).
				Background(ui.RGBA(52, 211, 153, 0.14)).Border(1, ui.RGBA(52, 211, 153, 0.28)).
				Center().Shrink(0).Children(func() {
				fullMono(c, fmtLabel, 10, 700, 0.4, p.Ok)
			})
		}
	}
}

// viewFullSwitchMVBtn 是原型里的「切换看 MV →」胶囊按钮：点击直接切入 MV 影院模式并启动视频。
func (s *Shell) viewFullSwitchMVBtn(c *ui.Context, key string) {
	b := ui.ButtonBase(c).Key(key).Label("切换看 MV →").
		Height(26).PaddingX(space.Px10).Radius(tok.Pill).Shrink(0).
		AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer)
	bg := ui.RGBA(255, 255, 255, 0.12)
	if b.Hovered() {
		bg = ui.RGBA(255, 255, 255, 0.22)
	}
	b = b.Background(bg)
	b.Children(func() {
		ui.Text(c, "切换看 MV →").FontSize(scale.Font(c, scale.Size12)).FontWeight(600).TextColor(ui.Hex("#FFFFFF")).SingleLine()
	})
	if b.Clicked() {
		s.setFullMode(fullModeMV)
	}
}

// viewFullArtist 是歌手那一行（次要色，UP 名可点）。
func (s *Shell) viewFullArtist(c *ui.Context, st app.State, p tok.Palette) {
	if st.Artist == "" {
		return
	}
	row := ui.Row(c).Key("full-artist").FillWidth().Height(22).AlignItems(ui.Center)
	row.Children(func() {
		if st.ArtistMid <= 0 {
			ui.Text(c, st.Artist).FontSize(scale.Font(c, scale.Size14)).TextColor(ui.RGBA(255, 255, 255, 0.68)).SingleLine().Ellipsis("…")
			return
		}
		b := ui.ButtonBase(c).Key("full:artist").Label("打开 UP 主空间 " + st.Artist).Cursor(ui.CursorPointer)
		col := ui.RGBA(255, 255, 255, 0.68)
		if b.Hovered() {
			col = p.Text
		}
		b.Children(func() {
			ui.Text(c, st.Artist).FontSize(scale.Font(c, scale.Size14)).TextColor(col).SingleLine().Ellipsis("…")
		})
		if b.Clicked() {
			s.closeFullPlayer()
			s.openPage(upPathPrefix + strconv.FormatInt(st.ArtistMid, 10))
		}
	})
}

// viewFullHeart 是「喜欢」心形键（底栏居中主控区左侧）：用户自己的喜欢歌单绑定入口。
func (s *Shell) viewFullHeart(c *ui.Context) {
	p := tok.OfFull(c.Theme())
	faved := s.playingFavorite()
	ic := "heart"
	col := ui.RGBA(255, 255, 255, 0.75)
	if faved {
		ic = "heart-on"
		col = p.Heart
	}
	b := pud.IconBtn(c, "full:heart", ic, heartLabel(faved), pud.IconOpts{Color: col, HoverColor: p.Text})
	if s.withTip(c, b, favTooltip(faved)).Clicked() {
		s.likeCurrentSet(!faved)
	}
}

// ---- 模式 2：MV 影院 ----

// viewFullCinema 是 MV 影院模式（原型 `.cinema-wrap`）：
//   - 有视频时：居中 16:9 画布 + 右上角悬浮弹幕开关/画质切换药丸 + 底部双行同步/译文歌词；
//   - 无视频（如本地音频）时：居中暗玻璃工作室提示卡 + 「返回歌词舞台」按钮。
func (s *Shell) viewFullCinema(c *ui.Context, st app.State, g fullGeo, phase app.VideoPhase) {
	if !s.app.VideoAvailable() {
		s.viewFullCinemaUnavailable(c, g)
		return
	}
	s.full.coverRect = g.cinema
	ui.Box(c).Key("full-cinema").
		Absolute().Left(g.cinema.X).Top(g.cinema.Y).Size(g.cinema.W, g.cinema.H).
		Radius(tok.R14).Background(ui.Hex("#090B10")).
		Border(1, ui.RGBA(255, 255, 255, 0.12)).Clip().
		Children(func() {
			s.viewVideoWindow(c, phase, g.cinema.W, g.cinema.H, true)
		})

	// 底部双行卡拉 OK / 译文歌词（锚定在 16:9 画布下方）。
	snap := s.app.Lyrics()
	rows := snap.Rows
	at := lyricNow(st.Position, snap.OffsetMS)
	active := lyrics.ActiveAt(rows, at)
	primary := tclean.Clean(st.Title).Title
	secondary := st.Artist
	if active >= 0 && active < len(rows) {
		primary = rows[active].Text
		if s.full.lyTrans && rows[active].Translation != "" {
			secondary = rows[active].Translation
		} else if active+1 < len(rows) {
			secondary = rows[active+1].Text
		} else {
			secondary = ""
		}
	}
	ui.Column(c).Key("full-karaoke").
		Absolute().Left(g.karaoke.X).Top(g.karaoke.Y).Width(g.karaoke.W).Height(g.karaoke.H).
		Center().Gap(space.Px4).Children(func() {
		typo.Display(ui.Text(c, primary), scale.Font(c, 20)).
			FixedLineHeight(scale.Font(c, 20) * 1.3).
			TextColor(tok.Full.LyricCurrent).SingleLine().Ellipsis("…")
		if secondary != "" {
			subCol := ui.RGBA(255, 255, 255, 0.65)
			if !(active >= 0 && s.full.lyTrans && rows[active].Translation != "") {
				subCol = ui.RGBA(255, 255, 255, 0.48)
			}
			ui.Text(c, secondary).FontSize(scale.Font(c, scale.Size13)).
				TextColor(subCol).SingleLine().Ellipsis("…")
		}
	})
}

// viewFullCinemaUnavailable 是当前曲目没有视频（如本地音频）时 MV 影院展示的干净提示卡。
func (s *Shell) viewFullCinemaUnavailable(c *ui.Context, g fullGeo) {
	p := tok.OfFull(c.Theme())
	cardW := min(float32(480), max(g.winW-2*g.padX, 260))
	ui.Box(c).Key("full-cinema-empty").
		Absolute().Left(0).Top(g.mainTop).Width(g.winW).Height(max(g.mainBottom-g.mainTop, 200)).
		Center().Children(func() {
		ui.Column(c).Width(cardW).Padding(space.Px28).Gap(space.Px12).Radius(tok.R14).
			Background(ui.RGBA(255, 255, 255, 0.06)).Border(1, ui.RGBA(255, 255, 255, 0.10)).
			AlignItems(ui.Center).Children(func() {
			ui.Icon(c, pud.Icon("video")).FontSize(32).TextColor(p.Text3)
			typo.Display(ui.Text(c, "当前曲目无视频画面"), scale.Font(c, 18)).TextColor(p.Text).SingleLine()
			ui.Text(c, "本地音频或纯音频流暂不支持 MV 影院模式").
				FontSize(scale.Font(c, scale.Size13)).TextColor(ui.RGBA(255, 255, 255, 0.62)).SingleLine()
			back := ui.ButtonBase(c).Key("full:mv:back-lyrics").Label("返回歌词舞台").
				Margin(space.Px8, space.None, space.None, space.None).
				Height(34).PaddingX(space.Px20).Radius(tok.Pill).
				Background(ui.Hex("#FFFFFF")).Center().Cursor(ui.CursorPointer)
			back.Children(func() {
				ui.Text(c, "返回歌词舞台").FontSize(scale.Font(c, scale.Size13)).FontWeight(600).
					TextColor(ui.Hex("#09090B")).SingleLine()
			})
			if back.Clicked() {
				s.setFullMode(fullModeLyrics)
			}
		})
	})
}

// ---- 模式 3：频谱与 EQ（声学工作台）----

// viewFullStudio 是频谱与 EQ 模式：紧凑曲目头 + 实时频谱柱 + 内联半透明十段 EQ 卡片。
func (s *Shell) viewFullStudio(c *ui.Context, st app.State, g fullGeo, prefs app.FullPlayerPrefs) {
	r := g.studio
	compact := r.H < 470
	coverSz := float32(96)
	specH := float32(fullStudioSpecH)
	sliderH := float32(96)
	gap := float32(space.Px20)
	if compact {
		coverSz = 64
		specH = 68
		sliderH = 72
		gap = space.Px12
	}

	ui.Column(c).Key("full-studio").
		Absolute().Left(r.X).Top(r.Y).Width(r.W).Height(r.H).
		Justify(ui.Center).AlignItems(ui.Center).Gap(gap).
		Children(func() {
			s.viewFullStudioHeader(c, st, coverSz)
			s.viewFullStudioSpectrum(c, st, min(float32(fullStudioSpecMaxW), r.W), specH, prefs)
			s.viewFullStudioEQ(c, r.W, sliderH)
		})
}

// viewFullStudioHeader 是频谱与 EQ 顶部的紧凑曲目头（封面 + 标题 + 歌手 + 音质/格式）。
func (s *Shell) viewFullStudioHeader(c *ui.Context, st app.State, coverSz float32) {
	p := tok.OfFull(c.Theme())
	ui.Row(c).Key("full-studio-header").Gap(space.Px16).AlignItems(ui.Center).Children(func() {
		ui.Box(c).Key("full-studio-cover").Size(coverSz, coverSz).Radius(tok.R14).
			Background(ui.RGBA(255, 255, 255, 0.08)).Shrink(0).Center().Clip().Children(func() {
			if st.CoverURL != "" && s.pageImages().GetSized(st.CoverURL, coverSz, coverSz).Ready() {
				imgcache.ViewFlat(c, s.pageImages(), st.CoverURL, coverSz, coverSz, tok.R14).Label("当前封面")
			} else {
				ui.Icon(c, pud.Icon("disc")).FontSize(coverSz * 0.34).TextColor(tok.Full.Text3)
			}
		})
		ui.Column(c).Gap(space.Px6).MinWidth(0).Children(func() {
			typo.Display(ui.Text(c, tclean.Clean(st.Title).Title), scale.Font(c, 22)).
				FixedLineHeight(scale.Font(c, 22) * 1.25).TextColor(p.Text).SingleLine().Ellipsis("…")
			ui.Row(c).Gap(space.Px8).AlignItems(ui.Center).Children(func() {
				if st.Artist != "" {
					ui.Text(c, st.Artist).FontSize(scale.Font(c, scale.Size13)).
						TextColor(ui.RGBA(255, 255, 255, 0.65)).SingleLine().Ellipsis("…")
				}
				s.viewFullTrackMetaBadges(c, st, p, true)
			})
		})
	})
}

// fullStudioZeroBars 是频谱与 EQ 模式在暂停时绘制静止基线柱的零值缓冲（每帧零分配，不触碰 App.SpectrumBars）。
var fullStudioZeroBars [fullStudioSpecBars]float32

// viewFullStudioSpectrum 是频谱与 EQ 模式里的多柱实时频谱可视化（原型 `.spectrum-bars`）。
// 隐藏、暂停、退场或偏好关闭频谱时立刻停止向 App 申报 SpectrumFull、不调用 SpectrumBars 也不请求绘制帧。
func (s *Shell) viewFullStudioSpectrum(c *ui.Context, st app.State, w, h float32, prefs app.FullPlayerPrefs) {
	p := tok.OfFull(c.Theme())
	area := ui.Box(c).Key("full-spectrum").Width(w).Height(h).Shrink(0).
		Role(ui.RoleImage).Label("频谱")
	if s.app == nil {
		return
	}
	want := s.wantFullSpectrum(st, prefs)
	s.app.SetSpectrumWantedFor(app.SpectrumFull, want)
	if !want {
		if prefs.ShowSpectrum && s.presence.seen() && !s.fullClosing() {
			col := s.fullStudioSpectrumColor(p)
			area.Draw(func(painter *ui.Painter, r ui.Rect) {
				paintStudioSpectrum(painter, r, fullStudioZeroBars[:], col)
			})
		}
		return
	}
	bars := s.app.SpectrumBars(fullStudioSpecBars, h)
	col := s.fullStudioSpectrumColor(p)
	area.Draw(func(painter *ui.Painter, r ui.Rect) {
		paintStudioSpectrum(painter, r, bars, col)
		painter.AnimationFrame()
	})
}

// fullStudioSpectrumColor 返回频谱与 EQ 模式里更醒目的频谱柱色（若用户在偏好里挑了色则尊重偏好）。
func (s *Shell) fullStudioSpectrumColor(p tok.Palette) ui.Color {
	if hex := s.pagePrefs().SpectrumColor; hex != "" {
		if col, ok := parseHexColor(hex); ok {
			return col
		}
	}
	return ui.Hex("#FFFFFF").Mix(p.Accent, 0.25).Alpha(0.78)
}

// viewFullStudioEQ 是频谱与 EQ 模式下方的内联半透明十段均衡器卡片，复用 eq_panel.go 的预设与写入逻辑。
func (s *Shell) viewFullStudioEQ(c *ui.Context, w, sliderH float32) {
	p := tok.OfFull(c.Theme())
	st := s.app.SettingsSnapshot()
	ro := s.app.SettingsReadOnly()
	gains := st.EQGains()
	cur := eqCurrentSelectValue(st)

	ui.Column(c).Key("full-studio-eq").Width(w).
		Background(ui.RGBA(255, 255, 255, 0.06)).
		Border(1, ui.RGBA(255, 255, 255, 0.10)).
		Radius(tok.R14).Padding(space.Px16, space.Px20).Gap(space.Px12).
		Children(func() {
			// 头部：标题 + 预设快选胶囊。
			ui.Row(c).FillWidth().Justify(ui.SpaceBetween).AlignItems(ui.Center).Gap(space.Px8).Children(func() {
				ui.Text(c, "实时十段均衡器（EQ）").FontSize(scale.Font(c, scale.Size13)).FontWeight(700).
					TextColor(p.Text).SingleLine().Shrink(0)
				ui.Row(c).Wrap().Gap(space.Px6).Justify(ui.End).Children(func() {
					for _, preset := range audio.EQPresets {
						s.fullStudioEQPill(c, "full:studio:eq:pre:"+preset.ID, preset.Name, preset.ID, cur == preset.ID, ro, st)
					}
					for _, custom := range st.EQCustomPresets {
						val := eqCustomPresetValue(custom.Name)
						s.fullStudioEQPill(c, "full:studio:eq:pre:"+val, custom.Name, val, cur == val, ro, st)
					}
				})
			})

			// 10 段竖滑杆网格：dB 读数 + 竖滑杆 + 频率标签。
			ui.Row(c).Key("full:studio:eq:bands").FillWidth().Gap(space.Px6).Children(func() {
				for i := range gains {
					band := i
					ui.Column(c).Grow(1).MinWidth(0).AlignItems(ui.Center).Gap(space.Px4).Children(func() {
						v := gains[band]
						dbCol := ui.RGBA(255, 255, 255, 0.58)
						if v != 0 {
							dbCol = p.AccentText
						}
						fullMono(c, eqGainLabel(v), scale.Size10, 500, 0, dbCol)
						sl := fullStudioEQSlider(c, "full:studio:eq:band:"+strconv.Itoa(band), &v, sliderH, ro).
							Label("声学均衡器 " + strconv.FormatFloat(audio.EQBands[band], 'f', -1, 64) + " Hz")
						if sl.Changed() {
							s.applyEQBand(band, v)
						}
						fullMono(c, eqBandLabels[band], scale.Size10, 500, 0, ui.RGBA(255, 255, 255, 0.72))
					})
				}
			})
		})
}

func (s *Shell) fullStudioEQPill(c *ui.Context, key, label, val string, active, ro bool, st app.Settings) {
	b := ui.ButtonBase(c).Key(key).Label("声学预设 " + label).
		Height(24).PaddingX(space.Px10).Radius(tok.Pill).
		AlignItems(ui.Center).Justify(ui.Center).Disabled(ro).Cursor(ui.CursorPointer)
	bg, fg := ui.RGBA(255, 255, 255, 0.10), ui.Hex("#FFFFFF")
	if active {
		bg, fg = ui.Hex("#FFFFFF"), ui.Hex("#09090B")
	} else if b.Hovered() && !ro {
		bg = ui.RGBA(255, 255, 255, 0.18)
	}
	b = b.Background(bg)
	b.Children(func() {
		ui.Text(c, label).FontSize(scale.Font(c, scale.Size11)).FontWeight(600).TextColor(fg).SingleLine()
	})
	if b.Clicked() {
		s.applyEQSelect(st, val)
	}
}

// fullStudioEQSlider 是声学工作台 EQ 卡片里的单段竖滑杆（暗玻璃底、0dB 中线、Accent 填充）。
func fullStudioEQSlider(c *ui.Context, key string, v *float64, h float32, ro bool) ui.Element {
	p := tok.OfFull(c.Theme())
	const thumb float32 = 14
	s := ui.SliderBase(c.Key(key), v, audio.EQGainMin, audio.EQGainMax).
		Label(key).Step(audio.EQGainStep).Vertical().Disabled(ro).FocusRing(false).
		Size(22, h).PaddingY(thumb / 2)
	s.Draw(func(pp *ui.Painter, r ui.Rect) {
		const trackW float32 = 4
		tx := r.X + (r.W-trackW)/2
		track := ui.Rect{X: tx, Y: r.Y + thumb/2, W: trackW, H: r.H - thumb}
		pp.Fill(track, ui.RGBA(255, 255, 255, 0.16), trackW/2)
		midY := track.Y + track.H/2
		pp.Fill(ui.Rect{X: tx - 2, Y: midY - 0.5, W: trackW + 4, H: 1}, ui.RGBA(255, 255, 255, 0.28), 0)

		at := float32((*v - audio.EQGainMin) / (audio.EQGainMax - audio.EQGainMin))
		at = max(0, min(1, at))
		cy := track.Y + track.H*(1-at)
		if cy < midY {
			pp.Fill(ui.Rect{X: tx, Y: cy, W: trackW, H: midY - cy}, p.Accent, trackW/2)
		} else if cy > midY {
			pp.Fill(ui.Rect{X: tx, Y: midY, W: trackW, H: cy - midY}, p.Accent, trackW/2)
		}
		knob := ui.Rect{X: r.X + (r.W-thumb)/2, Y: cy - thumb/2, W: thumb, H: thumb}
		pp.Fill(knob, ui.Hex("#FFFFFF"), thumb/2)
	})
	return s
}
