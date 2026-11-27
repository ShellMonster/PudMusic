// 探索首页 Section 1：「快速续播与常听」（PC 声学工作台原型 `viewDiscover` 的 `.quick-grid`）。
//
// 用高信息密度的 2×3（窄屏 2 列）横向快捷卡取代旧版占满首屏的 48pt 问候语与 64pt 大主视觉：
//   - 卡 1：继续播放当前/上次曲目（带底部微进度条），空闲时回落到当日精选领衔曲目；
//   - 卡 2：每日推荐（点击即播每日推荐）；
//   - 卡 3：我喜欢的音乐（红心徽章，跳转绑定收藏夹或打开绑定流）；
//   - 卡 4：本地无损库（显示本地曲目数，跳转 `/local-music`）；
//   - 卡 5–6：用户侧栏收藏夹前 2 个（尊重隐藏菜单设置），未登录或不足时补位推荐曲目。
package ui

import (
	"strconv"
	"time"

	"github.com/ShellMonster/PudMusic/internal/app"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/imgcache"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/leading"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/list"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/pud"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/scale"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/space"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/tok"
	"github.com/egoist/mygo/ui"
)

// heroTrackCount 是当日领衔挑几首（供空闲态回落和旧测试口径复用）。
const heroTrackCount = 2

// quickGridCols 报当前中心舞台宽度下快捷续播网格排几列（原型 `@container stage (max-width: 820px)` 切 2 列）。
func quickGridCols(stageW float32) int {
	if stageW < 820 {
		return 2
	}
	return 3
}

// heroPlayable 报一条能当当日领衔的候选：有封面、放得了。
func heroPlayable(m list.Music) bool { return m.Cover != "" && m.Item.Bvid != "" }

// heroPick 从 songs 里按日期确定性选出领衔曲目（最多 heroTrackCount 首）。
func heroPick(songs []list.Music, day time.Time) []list.Music {
	n := 0
	for _, m := range songs {
		if heroPlayable(m) {
			n++
		}
	}
	all := n == 0
	if all {
		n = len(songs)
	}
	if n == 0 {
		return nil
	}
	y, mo, d := day.Date()
	idx := (y*372 + int(mo)*31 + d) % n
	at := func(i int) list.Music {
		for _, m := range songs {
			if all || heroPlayable(m) {
				if i == 0 {
					return m
				}
				i--
			}
		}
		return list.Music{}
	}
	out := []list.Music{at(idx)}
	if n > 1 && heroTrackCount > 1 {
		out = append(out, at((idx+1)%n))
	}
	return out
}

// heroKey 是当日领衔选取的缓存键。
type heroKey struct {
	day   int
	chart bool
	n     int
	first string
	rev   uint64
}

// heroSongs 返回当日领衔曲目（每日推荐优先，没有则回落热榜），按日期与 feed revision 缓存。
func (h *homePage) heroSongs() []list.Music {
	src, chart := h.feed.sec[homeDaily].songs, false
	if len(src) == 0 {
		src, chart = h.feed.sec[homeChart].songs, true
	}
	y, mo, d := h.day.Date()
	k := heroKey{day: y*10000 + int(mo)*100 + d, chart: chart, n: len(src), rev: h.feed.revision}
	if len(src) > 0 {
		k.first = src[0].ID
	}
	if h.heroOK && h.heroFor == k {
		return h.hero
	}
	h.hero, h.heroFor, h.heroOK = heroPick(src, h.day), k, true
	return h.hero
}

// 静态快捷卡 key（预装箱为 any，避免每帧 string -> any 堆分配）。
var (
	keyQuickSec    any = "home:quick:sec"
	keyQuickGrid   any = "home:quick:grid"
	keyQuickRow0   any = "home:quick:r0"
	keyQuickRow1   any = "home:quick:r1"
	keyQuickRow2   any = "home:quick:r2"
	keyQuickResume any = "home:quick:resume"
	keyQuickDaily  any = "home:quick:daily"
	keyQuickLiked  any = "home:quick:liked"
	keyQuickLocal  any = "home:quick:local"
	keyQuickSlot4  any = "home:quick:slot4"
	keyQuickSlot5  any = "home:quick:slot5"
	quickRowKeys       = [3]any{keyQuickRow0, keyQuickRow1, keyQuickRow2}
	quickSlotKeys      = [2]any{keyQuickSlot4, keyQuickSlot5}
)

type quickThumbKind uint8

const (
	quickThumbCover quickThumbKind = iota
	quickThumbHeart
	quickThumbLocal
	quickThumbFolder
	quickThumbDisc
)

// quickCardSpec 描述一张快捷续播卡的只读展示数据（零分配值传递）。
type quickCardSpec struct {
	key        any
	label      string
	title      string
	sub        string
	coverURL   string
	thumbKind  quickThumbKind
	progress   float32 // 0..1；> 0 时画底部微进度条
	showProg   bool
	onClick    func()
	accessible string
}

// refreshCurrentQuickCache 仅在当前播放曲目或播放秒数变化时更新卡 1 文案，避免每帧拼字符串。
func (h *homePage) refreshCurrentQuickCache(in pageInput) {
	st := in.Playback
	sec := int(st.Position / time.Second)
	if h.curQuickReady && h.curQuickBvid == in.Current.Bvid &&
		h.curQuickRawTitle == st.Title && h.curQuickSec == sec &&
		h.curQuickDur == st.Duration {
		return
	}
	h.curQuickReady = true
	h.curQuickBvid = in.Current.Bvid
	h.curQuickRawTitle = st.Title
	h.curQuickSec = sec
	h.curQuickDur = st.Duration
	if !in.HasCurrent || st.Title == "" {
		h.curQuickTitle = ""
		h.curQuickSub = ""
		h.curQuickCover = ""
		h.curQuickPct = 0
		return
	}
	clean := h.cleanTitle(st.Title)
	h.curQuickTitle = "继续 · " + clean
	artist := st.Artist
	if artist == "" {
		artist = in.Current.Artist
	}
	posText := clockText(st.Position)
	switch {
	case artist != "" && posText != "":
		h.curQuickSub = artist + " · " + posText
	case artist != "":
		h.curQuickSub = artist
	case posText != "":
		h.curQuickSub = posText
	default:
		h.curQuickSub = "点击继续播放"
	}
	cover := st.CoverURL
	if cover == "" {
		cover = in.Current.Cover
	}
	h.curQuickCover = imgcache.FormatURLProtocol(cover)
	if st.Duration > 0 && st.Position > 0 {
		pct := float32(st.Position) / float32(st.Duration)
		if pct > 1 {
			pct = 1
		}
		h.curQuickPct = pct
	} else {
		h.curQuickPct = 0
	}
}

// refreshLocalAndLikedMeta 缓存本地曲目数与红心歌单文案，仅在数值变动时重拼字符串。
func (h *homePage) refreshLocalAndLikedMeta(s *Shell) (localCount int, likedCount int, hasLiked bool, likedID int64) {
	if s.app.LocalMusicMounted() {
		localCount = len(s.app.LocalMusicState().Tracks)
	}
	if !h.localSubReady || h.localSubCount != localCount {
		h.localSubReady = true
		h.localSubCount = localCount
		if localCount > 0 {
			h.localSubText = strconv.Itoa(localCount) + " 首本地 · FLAC / WAV"
		} else {
			h.localSubText = "原生无损解码 · 点击管理"
		}
	}

	bound, ok := s.app.LikedFolder()
	hasLiked = ok && bound.ID > 0
	if hasLiked {
		likedID = bound.ID
		likedCount = s.likedFolderCount()
	}
	if !h.likedSubReady || h.likedSubBound != hasLiked || h.likedSubCount != likedCount {
		h.likedSubReady = true
		h.likedSubBound = hasLiked
		h.likedSubCount = likedCount
		switch {
		case hasLiked && likedCount > 0:
			h.likedSubText = strconv.Itoa(likedCount) + " 首红心 · 同步收藏夹"
		case hasLiked:
			h.likedSubText = "同步收藏夹"
		default:
			h.likedSubText = "绑定收藏夹 · 同步红心"
		}
	}
	return localCount, likedCount, hasLiked, likedID
}

// collectQuickFolders 取出前 2 个可见收藏夹（自建在前、收藏在后，遵守隐藏菜单设置）。
// 当完全没有收藏夹时不读取设置、零堆分配。
func (h *homePage) collectQuickFolders(s *Shell) (out [2]homeFolder, n int) {
	created := s.app.SideFavorites(app.FavoritesCreated)
	collected := s.app.SideFavorites(app.FavoritesCollected)
	if len(created) == 0 && len(collected) == 0 {
		return out, 0
	}
	hidden := hiddenMenuKeys(s.app.HiddenMenuKeySet())
	for _, f := range visibleFavorites(created, hidden) {
		out[n] = homeFolder{g: app.FavoritesCreated, f: f}
		n++
		if n == 2 {
			return out, n
		}
	}
	for _, f := range visibleFavorites(collected, hidden) {
		out[n] = homeFolder{g: app.FavoritesCollected, f: f}
		n++
		if n == 2 {
			return out, n
		}
	}
	return out, n
}

// viewQuickSection 画探索首页第 1 块：快速续播与常听（2×3 响应式网格）。
func (h *homePage) viewQuickSection(c *ui.Context, s *Shell, stageW, inner float32, in pageInput) {
	p := tok.Of(c.Theme())
	h.refreshCurrentQuickCache(in)
	_, _, hasLiked, likedID := h.refreshLocalAndLikedMeta(s)

	ui.Column(c).Key(keyQuickSec).FillWidth().Children(func() {
		// Section Head: 左标题 + 周听歌副题，右「漫游连播全部」按钮。
		ui.Row(c).FillWidth().AlignItems(ui.Center).Justify(ui.SpaceBetween).Gap(space.Px12).
			Margin(space.None, space.None, space.Px12, space.None).Children(func() {
			ui.Row(c).Grow(1).Shrink(1).MinWidth(0).AlignItems(ui.Baseline).Gap(space.Px10).Children(func() {
				ui.Text(c, "快速续播与常听").FontSize(scale.Font(c, scale.Size16)).FontWeight(700).
					TextColor(p.Text).SingleLine().Shrink(0)
				if stageW >= 540 {
					ui.Text(c, h.weekSub).FontSize(scale.Font(c, scale.Size12)).
						TextColor(p.Text3).SingleLine().Ellipsis("…").Shrink(1)
				}
			})
			if pud.Button(c, "home:roam-all", pud.Ghost, pud.Sm, "漫游连播全部", "play").Clicked() {
				h.playRoamAll(s)
			}
		})

		// 组装 6 张快捷卡（固定数组，零切片分配）。
		var cards [6]quickCardSpec

		// Card 1: 继续播放当前曲目，空闲时回落到当日精选领衔曲目。
		if in.HasCurrent && h.curQuickTitle != "" {
			cards[0] = quickCardSpec{
				key:       keyQuickResume,
				label:     h.curQuickTitle,
				title:     h.curQuickTitle,
				sub:       h.curQuickSub,
				coverURL:  h.curQuickCover,
				thumbKind: quickThumbCover,
				progress:  h.curQuickPct,
				showProg:  in.Playback.Position > 0 && in.Playback.Duration > 0,
				onClick: func() {
					if !in.Playback.Playing {
						s.runShortcut("togglePlay")
					}
				},
			}
		} else if h.rc.leadReady {
			lead := h.rc.lead
			cards[0] = quickCardSpec{
				key:       keyQuickResume,
				label:     lead.quickTitle,
				title:     lead.quickTitle,
				sub:       lead.owner,
				coverURL:  lead.coverURL,
				thumbKind: quickThumbCover,
				onClick: func() {
					h.playFrom(s, h.feed.sec[lead.kind].songs, lead.songIdx)
				},
			}
		} else {
			cards[0] = quickCardSpec{
				key:       keyQuickResume,
				label:     "继续播放",
				title:     "快速续播",
				sub:       "播放记录将显示在这里",
				thumbKind: quickThumbDisc,
				onClick: func() {
					h.playRoamAll(s)
				},
			}
		}

		// Card 2: 每日推荐。
		dailyCover := ""
		if len(h.rc.daily) > 0 {
			dailyCover = h.rc.daily[0].coverURL
		}
		cards[1] = quickCardSpec{
			key:       keyQuickDaily,
			label:     "每日推荐",
			title:     "每日推荐",
			sub:       h.rc.dailySub,
			coverURL:  dailyCover,
			thumbKind: quickThumbCover,
			onClick: func() {
				if len(h.feed.sec[homeDaily].songs) > 0 {
					h.playFrom(s, h.feed.sec[homeDaily].songs, 0)
				} else {
					h.playRoamAll(s)
				}
			},
		}
		if dailyCover == "" {
			cards[1].thumbKind = quickThumbDisc
		}

		// Card 3: 我喜欢的音乐。
		cards[2] = quickCardSpec{
			key:       keyQuickLiked,
			label:     "我喜欢的音乐",
			title:     "我喜欢的音乐",
			sub:       h.likedSubText,
			thumbKind: quickThumbHeart,
			onClick: func() {
				if hasLiked {
					s.navigate(collectionPath(likedID))
					return
				}
				s.openLikeBind(nil)
			},
		}

		// Card 4: 本地无损库。
		cards[3] = quickCardSpec{
			key:       keyQuickLocal,
			label:     "本地无损库",
			title:     "本地无损库",
			sub:       h.localSubText,
			thumbKind: quickThumbLocal,
			onClick: func() {
				s.navigate(localMusicPath)
			},
		}

		// Cards 5–6: 侧栏收藏夹前 2 个，不足时补位推荐单曲或常用入口。
		folders, fn := h.collectQuickFolders(s)
		for slot := 0; slot < 2; slot++ {
			idx := 4 + slot
			if slot < fn {
				hf := folders[slot]
				cover := ""
				thumb := quickThumbFolder
				if hf.f.Cover != "" {
					cover = imgcache.FormatURLProtocol(imgcache.CoverURL(hf.f.Cover, imgcache.ParamsCover))
					thumb = quickThumbCover
				}
				cards[idx] = quickCardSpec{
					key:       quickSlotKeys[slot],
					label:     hf.f.Title,
					title:     hf.f.Title,
					sub:       homeFolderSub(hf.f),
					coverURL:  cover,
					thumbKind: thumb,
					onClick: func() {
						s.navigate(collectionPathOf(hf.f))
					},
				}
				continue
			}
			// 未登录或收藏夹不足 2 个：用缓存的补位推荐曲目填充。
			fbIdx := slot - fn
			if fbIdx < h.rc.quickFallbacksN {
				fb := h.rc.quickFallbacks[fbIdx]
				cards[idx] = quickCardSpec{
					key:       quickSlotKeys[slot],
					label:     fb.title,
					title:     fb.title,
					sub:       fb.sub,
					coverURL:  fb.coverURL,
					thumbKind: quickThumbCover,
					onClick: func() {
						h.playFrom(s, h.feed.sec[fb.kind].songs, fb.songIdx)
					},
				}
			} else if slot == 0 {
				cards[idx] = quickCardSpec{
					key:       quickSlotKeys[slot],
					label:     "最近播放",
					title:     "最近播放",
					sub:       "回听最近听过的音乐",
					thumbKind: quickThumbDisc,
					onClick:   func() { s.navigate(historyPath) },
				}
			} else {
				cards[idx] = quickCardSpec{
					key:       quickSlotKeys[slot],
					label:     "稍后再看",
					title:     "稍后再看",
					sub:       "随时继续未听完的内容",
					thumbKind: quickThumbFolder,
					onClick:   func() { s.navigate(laterPath) },
				}
			}
		}

		cols := quickGridCols(stageW)
		gap := float32(space.Px10)
		cardW := cellW(inner, cols, gap)
		rows := (len(cards) + cols - 1) / cols
		ui.Column(c).Key(keyQuickGrid).FillWidth().Gap(gap).Children(func() {
			for r := 0; r < rows; r++ {
				start := r * cols
				end := min(start+cols, len(cards))
				ui.Row(c).Key(quickRowKeys[r]).FillWidth().Gap(gap).Children(func() {
					for i := start; i < end; i++ {
						h.viewQuickCard(c, cards[i], cardW)
					}
				})
			}
		})
	})
}

// viewQuickCard 画一张横向快捷卡（48×48 封面 + 标题/副题 + 悬停圆形播放键 + 可选底部微进度条）。
func (h *homePage) viewQuickCard(c *ui.Context, card quickCardSpec, w float32) {
	p := tok.Of(c.Theme())
	b := ui.ButtonBase(c).Key(card.key).Label(card.label).Width(w).Height(64).
		Radius(tok.R10).Background(p.Surface).Clip().
		Padding(space.Px8, space.Px10, space.Px8, space.Px8).
		Gap(space.Px10).AlignItems(ui.Center)
	hot := b.Hovered()
	border := p.Line
	if hot {
		border = p.LineStrong
	}
	b = b.Border(1, border)
	b.Children(func() {
		h.viewQuickThumb(c, card, p)
		ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Children(func() {
			ui.Text(c, card.title).FontSize(scale.Font(c, scale.Size13)).FontWeight(600).
				LineHeight(leading.Compact).TextColor(p.Text).SingleLine().Ellipsis("…")
			if card.sub != "" {
				ui.Text(c, card.sub).FontSize(scale.Font(c, scale.Size11)).
					LineHeight(leading.Compact).TextColor(p.Text3).SingleLine().Ellipsis("…").
					Margin(space.Px2, space.None, space.None, space.None)
			}
		})
		if hot {
			ui.Box(c).Size(32, 32).Radius(tok.Pill).Background(p.PrimaryBg).
				AlignItems(ui.Center).Justify(ui.Center).Shrink(0).Children(func() {
				ui.Icon(c, pud.Icon("play")).FontSize(13).TextColor(p.PrimaryFg)
			})
		}
		if card.showProg && card.progress > 0 {
			ui.Box(c).Absolute().Left(0).Right(0).Bottom(0).Height(2.5).Background(p.LineSoft).Children(func() {
				fillW := w * card.progress
				if fillW < 2 {
					fillW = 2
				}
				ui.Box(c).Absolute().Left(0).Top(0).Bottom(0).Width(fillW).Background(p.Accent)
			})
		}
	})
	if b.Clicked() && card.onClick != nil {
		card.onClick()
	}
}

// viewQuickThumb 画快捷卡左侧的 48×48 封面或图标徽章。
func (h *homePage) viewQuickThumb(c *ui.Context, card quickCardSpec, p tok.Palette) {
	switch card.thumbKind {
	case quickThumbHeart:
		ui.Box(c).Size(48, 48).Radius(tok.R6).Background(p.Heart).Shrink(0).
			AlignItems(ui.Center).Justify(ui.Center).Children(func() {
			ui.Icon(c, pud.Icon("heart-on")).FontSize(22).TextColor(ui.RGB(255, 255, 255))
		})
	case quickThumbLocal:
		ui.Box(c).Size(48, 48).Radius(tok.R6).Background(p.AccentSoft).Border(1, p.AccentBorder).Shrink(0).
			AlignItems(ui.Center).Justify(ui.Center).Children(func() {
			ui.Icon(c, pud.Icon("folder")).FontSize(20).TextColor(p.AccentText)
		})
	case quickThumbFolder:
		ui.Box(c).Size(48, 48).Radius(tok.R6).Background(p.Surface2).Shrink(0).
			AlignItems(ui.Center).Justify(ui.Center).Children(func() {
			ui.Icon(c, pud.Icon("folder")).FontSize(20).TextColor(p.Text2)
		})
	case quickThumbDisc:
		ui.Box(c).Size(48, 48).Radius(tok.R6).Background(p.Surface2).Shrink(0).
			AlignItems(ui.Center).Justify(ui.Center).Children(func() {
			ui.Icon(c, pud.Icon("disc")).FontSize(20).TextColor(p.Text2)
		})
	default:
		ui.Box(c).Size(48, 48).Radius(tok.R6).Background(p.Surface2).Clip().Shrink(0).Children(func() {
			if card.coverURL != "" {
				imgcache.ViewRadius(c, h.cache, card.coverURL, 48, 48, tok.R6)
			} else {
				ui.Box(c).Fill().AlignItems(ui.Center).Justify(ui.Center).Children(func() {
					ui.Icon(c, pud.Icon("disc")).FontSize(20).TextColor(p.Text3)
				})
			}
		})
	}
}
