// 收藏夹 / 合集 / 系列页的声学工作台头部与工具条（原型 `viewCollection` / `.hero-header` / `.sticky-toolbar`）。
//
//	头部     156×156 圆角封面（含封面微氛围底色与柔影）、Eyebrow（收藏夹 · 私密 / 我喜欢的音乐 / 自建收藏夹 / 视频合集 / 视频系列）、
//	         粗体无衬线标题、简介、等宽元信息（owner · N 首曲目 · 时长）、主/次动作键与 ⋯ 菜单
//	工具条   左侧多选提示 + 服务端排序下拉（CollectionSort），右侧歌单内联筛选（在歌单内筛选…）
//
// 这个文件只管**长什么样**；拉什么、怎么排、多选勾哪些仍在 `collectionpage.go` 和 `collectionbatch.go`。
package ui

import (
	"math/rand/v2"
	"strconv"
	"strings"
	"time"

	"github.com/ShellMonster/PudMusic/internal/app"
	"github.com/ShellMonster/PudMusic/internal/notice"
	"github.com/ShellMonster/PudMusic/internal/service/bili"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/covertint"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/imgcache"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/leading"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/list"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/motion"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/pud"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/scale"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/shadow"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/skeleton"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/space"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/tok"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/typo"
	"github.com/egoist/mygo/ui"
)

// collectionCoverSide 是声学工作台歌单头图封面的边长（原型 `.hero-cover` 156×156）。
const collectionCoverSide float32 = 156

// tintBackground 是「封面取色按 mix 混进 bg」的那块纯色。
func (s *Shell) tintBackground(c *ui.Context, cover string, mix float32) ui.Color {
	return s.tintBackgroundOr(c, cover, mix, tintNeutral)
}

// tintNeutral 是取不到封面色时的底。
var tintNeutral = ui.Hex("#4a4d55")

// tintBackgroundOr 同上，取不到色时用 fallback 当 tint。
func (s *Shell) tintBackgroundOr(c *ui.Context, cover string, mix float32, fallback ui.Color) ui.Color {
	t := c.Theme()
	bg := tok.Of(t).Bg
	col := fallback
	if cover != "" {
		if hue, sat := s.tint.sync(cover, s.wake.invalidate); sat > 0 {
			if hc, ok := parseHexColor(covertint.Hue{H: hue, S: sat}.Color(t.Dark)); ok {
				col = hc
			}
		}
	}
	return bg.Mix(col, mix)
}

// collCoverDraw 把一个封面地址包成 `pud.Cover`。
func (s *Shell) collCoverDraw(url string) pud.Cover {
	return func(c *ui.Context, w, h, radius float32) {
		imgcache.ViewRadius(c, s.images, url, w, h, radius)
	}
}

// upFaceDraw 把一个头像地址包成 `pud.Cover`；地址为空返回 nil（pud.Avatar 画首字）。
func (s *Shell) upFaceDraw(url string) pud.Cover {
	if url == "" {
		return nil
	}
	return func(c *ui.Context, w, h, radius float32) {
		ui.Box(c).Size(w, h).Label(url).Children(func() {
			imgcache.States(c, s.pageImages(), url, w, h, radius, imgcache.AvatarShape())
		})
	}
}

// viewCollectionHeader 画紧凑的声学工作台歌单 Hero 头图（156×156 圆角封面 + Eyebrow + 标题 + 简介 +
// 等宽元信息 + 主/次动作按钮）。封面微氛围底色仅作柔和底衬，保留封面取色反馈。
func (s *Shell) viewCollectionHeader(c *ui.Context, p *collectionPage) {
	t := c.Theme()
	pl := tok.Of(t)
	info := s.app.Collection(p.ref)
	cover := s.collectionHeaderCover(p.ref, info)
	fallbackTint := tintNeutral
	if info.Default && cover == "" {
		fallbackTint = pl.Heart
	}
	bg := s.tintBackgroundOr(c, cover, tok.TintCollection, fallbackTint)

	stageW := s.stageContentWidth(c)
	coverSide := collectionCoverSide
	padX := studioStagePadX(stageW)
	padY := float32(space.Px20)
	gap := float32(22)
	if stageW > 0 && stageW < 560 {
		coverSide = 128
		padY = space.Px16
		gap = space.Px16
	}

	row := ui.Row(c).Key("collection-header").FillWidth().AlignItems(ui.End).Gap(gap).
		Padding(padY, padX, padY, padX).Wrap().Background(bg).Radius(tok.R14)
	row.Children(func() {
		// ① 156×156 圆角封面（圆角落在最内层，配合柔影）。
		box := ui.Box(c).Size(coverSide, coverSide).Radius(tok.R14).Clip().
			Background(pl.Surface2).Shrink(0)
		box = shadow.LargeCover(box, t)
		box.Children(func() {
			switch {
			case !info.Loaded:
				ui.Box(c).Size(coverSide, coverSide).Radius(tok.R14).Clip().Children(func() {
					imgcache.Loading(c, coverSide, coverSide, imgcache.Shape{})
				})
			case cover == "" && info.Default:
				ui.Box(c).Size(coverSide, coverSide).Radius(tok.R14).Background(pl.Heart).
					AlignItems(ui.Center).Justify(ui.Center).Children(func() {
					ui.Icon(c, pud.Icon("heart-on")).FontSize(58).TextColor(ui.RGB(255, 255, 255))
				})
			default:
				imgcache.ViewRadius(c, s.images, cover, coverSide, coverSide, tok.R14)
			}
		})

		// ② 右侧文字与主次动作：Eyebrow / 标题 / 简介 / 等宽元信息 / 操作按钮。
		ui.Column(c).Grow(1).Shrink(1).MinWidth(220).AlignItems(ui.Start).Children(func() {
			// 文字区块支持选中复制（票 #685）。
			ui.Column(c).FillWidth().AlignItems(ui.Start).Selectable().Children(func() {
				eyebrow := collectionEyebrow(p.ref.Type, info, s.collectionMine(info))
				typo.Mono(ui.Text(c, eyebrow)).FontSize(11).FontWeight(700).
					LetterSpacing(0.9).TextColor(pl.AccentText).SingleLine()

				ts := scale.Font(c, 26)
				if stageW > 0 && stageW < 620 {
					ts = scale.Font(c, 22)
				}
				typo.Display(ui.Text(c, collectionTitleText(p.ref.Type, info)), ts).
					FontWeight(700).LineHeight(leading.Compact).TextColor(pl.Text).MaxLines(2).Ellipsis("…").
					Margin(space.Px4, space.None, space.Px4, space.None)

				if info.Intro != "" {
					ui.Text(c, info.Intro).FontSize(scale.Font(c, scale.Size13)).LineHeight(leading.Copy).
						TextColor(pl.Text2).MaxLines(2).Ellipsis("…").MaxWidth(640).
						Margin(space.Px2, space.None, space.Px6, space.None)
				}

				s.viewCollectionMeta(c, p, info)
			})

			s.viewCollectionHeroActions(c, p, info)
		})
	})
}

// collectionEyebrow 返回歌单页顶部的分类 Eyebrow：
// 私密收藏夹优先显示「收藏夹 · 私密」；默认收藏夹为「我喜欢的音乐」；自建收藏夹为「自建收藏夹」；
// 合集为「视频合集」；系列为「视频系列」。
func collectionEyebrow(typ bili.CollectionType, info app.CollectionInfo, mine bool) string {
	switch {
	case typ == bili.CollectionFavorite && info.Loaded && info.Private:
		return "收藏夹 · 私密"
	case typ == bili.CollectionFavorite && info.Loaded && info.Default:
		return "我喜欢的音乐"
	case typ == bili.CollectionFavorite:
		if mine {
			return "自建收藏夹"
		}
		return "收藏夹"
	case typ == bili.CollectionAlbum:
		return "视频合集"
	case typ == bili.CollectionSeries:
		return "视频系列"
	default:
		return typ.Label()
	}
}

// viewCollectionMeta 是等宽元信息一行（owner · N 首曲目 · 共 M 分钟 · 播放/收藏数 · 仅自己可见）。
func (s *Shell) viewCollectionMeta(c *ui.Context, p *collectionPage, info app.CollectionInfo) {
	pl := tok.Of(c.Theme())
	fs := scale.Font(c, scale.Size12)
	sum := p.summary(info)
	ui.Row(c).Wrap().AlignItems(ui.Center).Gap(space.Px6).
		Margin(space.Px4, space.None, space.None, space.None).Selectable().Children(func() {
		if !info.Loaded {
			ui.Row(c).Key("collection-owner:skel").Label(collectionOwnerLoadingText).Children(func() {
				skeleton.Block(c, "collection-owner:skel:n", 96, 14, 4)
			})
			return
		}
		sep := false
		dot := func() {
			if !sep {
				sep = true
				return
			}
			ui.Text(c, "·").FontSize(fs).TextColor(pl.Text3).SingleLine()
		}
		if info.OwnerName != "" {
			sep = true
			list.OwnerName(c, info.OwnerName, info.OwnerName, list.OwnerTipText(info.OwnerName),
				info.OwnerMid, fs, 1.4, pl.Text2, s.ownerActions())
		}
		dot()
		typo.Mono(ui.Text(c, strconv.Itoa(info.MediaCount)+" 首曲目")).FontSize(fs).
			TextColor(pl.Text3).SingleLine()
		if txt := sum.HiddenText(p.keyword != ""); txt != "" {
			dot()
			ui.Text(c, txt).FontSize(fs).LineHeight(leading.Copy).TextColor(pl.Text3).SingleLine()
		}
		if sum.Complete() && sum.Duration > 0 {
			dot()
			typo.Mono(ui.Text(c, "共 "+collectionDurationText(sum.Duration))).FontSize(fs).
				TextColor(pl.Text3).SingleLine()
		}
		if n := list.PlayCountText(info.PlayCount); n != "" {
			dot()
			typo.Mono(ui.Text(c, n+" 播放")).FontSize(fs).TextColor(pl.Text3).SingleLine()
		}
		if n := list.PlayCountText(info.FavCount); n != "" {
			dot()
			typo.Mono(ui.Text(c, n+" 人收藏")).FontSize(fs).TextColor(pl.Text3).SingleLine()
		}
		if p.ref.Type == bili.CollectionFavorite && info.Private {
			dot()
			ui.Row(c).Gap(space.Px4).AlignItems(ui.Center).Children(func() {
				ui.Icon(c, pud.Icon("lock")).FontSize(12).TextColor(pl.Text3)
				ui.Text(c, "仅自己可见").FontSize(fs).TextColor(pl.Text3).SingleLine()
			})
		}
	})
}

// collectionDurationText 是总时长的口语写法：「41 分钟」「2 小时 5 分钟」。
func collectionDurationText(d time.Duration) string {
	mins := int(d.Round(time.Minute) / time.Minute)
	if mins < 1 {
		mins = 1
	}
	if mins < 60 {
		return strconv.Itoa(mins) + " 分钟"
	}
	h, m := mins/60, mins%60
	if m == 0 {
		return strconv.Itoa(h) + " 小时"
	}
	return strconv.Itoa(h) + " 小时 " + strconv.Itoa(m) + " 分钟"
}

// ── Hero 操作按钮与工具条 ───────────────────────────────────────────────────

// collectionMine 报这个容器是不是自己建的（自己的收藏夹不画「收藏」键）。
func (s *Shell) collectionMine(info app.CollectionInfo) bool {
	self := s.app.SelfMid()
	return info.Loaded && self > 0 && info.OwnerMid == self
}

// viewCollectionHeroActions 画 Hero 头图下方的一排主/次按钮（原型 `.hero-actions`）：
// 播放全部 / 全部加入队列 / 批量下载 / 随机播放 / 编辑信息（或收藏）/ 多选 / ⋯ 菜单。
func (s *Shell) viewCollectionHeroActions(c *ui.Context, p *collectionPage, info app.CollectionInfo) {
	pl := tok.Of(c.Theme())
	noPlayable := p.summary(info).NoPlayable()
	mineFolder := p.ref.Type == bili.CollectionFavorite && s.collectionMine(info) && !info.Default

	ui.Row(c).Key("collection-hero-actions").FillWidth().Wrap().AlignItems(ui.Center).
		Gap(space.Px8).Margin(space.Px12, space.None, space.None, space.None).Children(func() {
		if pud.ButtonDisabled(c, "col:play", pud.Primary, pud.Sm, "播放全部", "play", noPlayable).Clicked() {
			s.playWholeCollection(p)
		}
		if pud.ButtonDisabled(c, "col:enqueue", pud.Ghost, pud.Sm, "全部加入队列", "queue", noPlayable).Clicked() {
			s.addWholeCollectionToQueue(p)
		}
		// 批量下载按钮：挂载音频 / 视频下载菜单，避免误触并保留二次确认。
		// 多选条亮起时改写为「下载全部」，与底部批量条上的「批量下载（仅选中）」语义区分。
		dlText := "批量下载"
		if p.multi || len(p.picked) > 0 {
			dlText = "下载全部"
		}
		dlBtn := pud.ButtonDisabled(c, "col:dl", pud.Ghost, pud.Sm, dlText, "download", noPlayable).Label("下载全部")
		s.withTip(c, dlBtn, "下载全部").Menu(func(m *ui.Menu) {
			for _, it := range collectionMoreBaseItems {
				if m.Item(it.label).Chosen() {
					s.collectionMoreAction(p, it)
					return
				}
			}
		})
		if pud.ButtonDisabled(c, "col:shuffle", pud.Ghost, pud.Sm, "随机播放", "shuffle", noPlayable).Clicked() {
			s.shuffleWholeCollection(p)
		}
		if mineFolder {
			if pud.Button(c, "col:edit", pud.Quiet, pud.Sm, "编辑信息", "").Clicked() {
				s.openFolderEdit(p.ref.ID)
			}
		} else {
			s.viewCollectionStar(c, p, info)
		}

		// 显式多选开关（同时支持在曲目行上按住 Cmd/Ctrl 或 Shift 直接多选）。
		multi := pud.RoundButton(c, "col:multi", pud.Ghost, pud.Sm, "select", "多选")
		if p.multi {
			multi = multi.Background(pl.AccentSoft).Border(1, pl.AccentBorder).TextColor(pl.AccentText)
		}
		if s.withTip(c, multi, "多选").Clicked() {
			s.toggleCollectionMulti(p)
		}

		s.viewCollectionMore(c, p)
	})
}

// viewCollectionOps 画歌单表格上方的工具条（原型 `.sticky-toolbar`）：
// 左边是多选快捷键提示 + 服务端排序下拉，右边是歌单内联搜索筛选框。
func (s *Shell) viewCollectionOps(c *ui.Context, p *collectionPage) {
	pl := tok.Of(c.Theme())
	stageW := s.stageContentWidth(c)

	ui.Row(c).Key("collection-ops").FillWidth().Wrap().AlignItems(ui.Center).
		Justify(ui.SpaceBetween).Gap(space.Px10).
		Padding(space.Px10, space.None, space.Px10, space.None).
		Draw(func(pp *ui.Painter, r ui.Rect) {
			pp.Fill(ui.Rect{X: r.X, Y: r.Y + r.H - 1, W: r.W, H: 1}, pl.LineSoft, 0)
		}).
		Children(func() {
			ui.Row(c).AlignItems(ui.Center).Gap(space.Px8).Wrap().Children(func() {
				if collectionSortSupported(p.ref.Type) {
					s.viewCollectionSort(c, p)
				}
				if stageW == 0 || stageW >= 700 {
					ui.Text(c, "按住 ⌘/Ctrl 或 Shift 可直接多选").FontSize(scale.Font(c, scale.Size12)).
						TextColor(pl.Text3).SingleLine()
				}
			})
			ui.Row(c).AlignItems(ui.Center).Gap(space.Px8).Shrink(0).Children(func() {
				s.viewCollectionSearch(c, p)
			})
		})
	_ = motion.Fast
}

// shuffleWholeCollection 随机播放：把已加载的条目洗牌后换成队列并开播。
func (s *Shell) shuffleWholeCollection(p *collectionPage) {
	items, skipped := s.queueItemsOfMedias(p, s.allMedias(p))
	if len(items) == 0 {
		s.addToast("这里还没有可以播的歌", notice.Warning)
		return
	}
	rand.Shuffle(len(items), func(i, j int) { items[i], items[j] = items[j], items[i] })
	if err := s.app.PlayFrom(items...); err != nil {
		s.addToast("放不了："+err.Error(), notice.Danger)
		return
	}
	s.addToast(collectionBatchToast("已随机播放 "+strconv.Itoa(len(items))+" 首", skipped), notice.Success)
}

// viewCollectionStar 是「收藏 / 已收藏」幽灵键。
func (s *Shell) viewCollectionStar(c *ui.Context, p *collectionPage, info app.CollectionInfo) {
	if p.ref.Type == bili.CollectionSeries || s.collectionMine(info) {
		return
	}
	label, icon := "收藏", "star"
	tip := "收藏这个收藏夹"
	if p.ref.Type != bili.CollectionFavorite {
		tip = "收藏这个" + p.ref.Type.Label()
	}
	if info.Faved {
		label, icon, tip = "已收藏", "check", "取消收藏"
	}
	if s.withTip(c, pud.Button(c, "col:fav", pud.Ghost, pud.Sm, label, icon), tip).Clicked() {
		s.setCollectionFav(p, !info.Faved)
	}
}

// collectionMoreItems 是 ⋯ 菜单：保留全部已有能力（编辑、复制链接、全部入队、下载、清失效、删除、从侧栏移除）。
func (s *Shell) collectionMoreItems(p *collectionPage) []collectionMenuItem {
	info := s.app.Collection(p.ref)
	items := []collectionMenuItem{}
	mineFolder := p.ref.Type == bili.CollectionFavorite && s.collectionMine(info) && !info.Default
	if mineFolder {
		items = append(items, collectionMenuItem{key: "edit-folder", label: "编辑收藏夹"})
	}
	items = append(items,
		collectionMenuItem{key: "copy-link", label: "复制链接"},
		collectionMenuItem{key: "enqueue", label: "全部加入队列"})
	if info.Loaded && p.ref.Type == bili.CollectionFavorite && s.app.CanDeleteCollection(p.ref) {
		items = append(items, collectionMoreOwnerItems...)
	}
	return append(items, collectionMoreForgetItem)
}

// viewCollectionMore 是 ⋯ 圆键和它的菜单。
func (s *Shell) viewCollectionMore(c *ui.Context, p *collectionPage) {
	items := s.collectionMoreItems(p)
	s.withTip(c, pud.RoundButton(c, "col:more", pud.Ghost, pud.Sm, "more", "更多"), "更多").
		Menu(func(m *ui.Menu) {
			for _, it := range items {
				if m.Item(it.label).Chosen() {
					s.collectionMoreAction(p, it)
					return
				}
			}
		})
}

// collectionLink 是这个容器在 B 站网页上的地址。
func collectionLink(ref app.CollectionRef) string {
	id := strconv.FormatInt(ref.ID, 10)
	switch ref.Type {
	case bili.CollectionFavorite:
		return "https://www.bilibili.com/medialist/detail/ml" + id
	default:
		return "https://www.bilibili.com/list/" + id
	}
}

// viewCollectionSort 是服务端排序下拉（与表头列排序保持同步）。
func (s *Shell) viewCollectionSort(c *ui.Context, p *collectionPage) {
	t := c.Theme()
	pl := tok.Of(t)
	sel := ui.SelectBase[bili.CollectionSort](c, &p.sort)

	trigger := sel.Trigger.Height(30).Radius(tok.R6).
		Padding(space.None, space.Px8, space.None, space.Px10).Gap(space.Px6).AlignItems(ui.Center).
		Background(pl.Surface).MinWidth(scale.Font(c, collectionSortMinW)).Shrink(0)
	border := pl.Line
	if trigger.Hovered() {
		border = pl.LineStrong
	}
	trigger = trigger.Border(1, border).Transition(motion.Fade).Label("排序：" + p.sort.Label())
	trigger.Children(func() {
		ui.Text(c, p.sort.Label()).FontSize(scale.Font(c, scale.Size12)).TextColor(pl.Text).SingleLine()
		ui.Icon(c, pud.Icon("down")).FontSize(13).TextColor(pl.Text3)
	})

	sel.Popup(func(panel ui.Element) {
		popupMenuPanel(t, panel.Padding(space.Px8))
		for _, sort := range bili.CollectionSorts {
			item := sel.Item(sort).Padding(space.Px8, space.Px10).Radius(tok.R6).Gap(space.Px16).AlignItems(ui.Center)
			if item.Highlighted() {
				item = item.Background(pl.Hover)
			}
			checked := sort == p.sort
			item.Children(func() {
				lbl := ui.Text(c, sort.Label()).FontSize(scale.Font(c, scale.Size13)).TextColor(pl.Text).SingleLine().Grow(1)
				if checked {
					lbl.TextColor(pl.AccentText).FontWeight(600)
					ui.Icon(c, pud.Icon("check")).FontSize(14).TextColor(pl.AccentText)
				}
			})
		}
	})

	if p.sort != p.listSort {
		s.setCollectionSort(p)
	}
}

// collectionSearchLabelText 是歌单内筛选输入框的占位字（对齐原型「在歌单内筛选…」）。
const collectionSearchLabelText = "在歌单内筛选…"

// viewCollectionSearch 是列表内联筛选框（原型 `.inline-search`）。
//
// 筛是接口筛的，回车立刻搜，防抖 500ms（`collectionSearchChanged`）。
// 合集 / 系列接口没有 keyword：框画出来但禁用，说明走无障碍描述。
func (s *Shell) viewCollectionSearch(c *ui.Context, p *collectionPage) {
	supported := collectionSearchSupported(p.ref.Type)
	if !supported {
		p.draft = p.keyword
		p.pendingSince = time.Time{}
		p.submitted = false
	}
	in := studioInlineSearch(c, "col:filter", &p.draft, collectionSearchLabelText, 210)
	if !supported {
		in.Disabled(true).Description(collectionSearchUnsupportedTip)
		return
	}
	p.submitted = in.Submitted()
	if s.collectionSearchChanged(p) {
		s.reloadCollection(p)
	}
}

// collectionBulkText 把批量条上的「已选 N 首」拼出来。
func collectionBulkText(n int) string { return "已选 " + strconv.Itoa(n) + " 首" }

var _ = strings.TrimSpace
