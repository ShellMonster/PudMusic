// 统一搜索结果页（PC 声学工作台原型 `viewSearch`，`prototype/PudMusic-PC端全新原型/pages.js`）。
//
// 五档药丸 Tab：**综合（默认）/ 歌曲 / 视频 / UP 主 / 本地与收藏**：
//   - 综合：上方双栏摘要（左「最佳匹配」卡 + 立即播放/下一首播放，右「相关单曲 Top 4」紧凑可播行，
//     窄屏自动堆叠）→ 「相关 UP 主」横向卡片条 → 「本地曲库命中」（零网络延迟，离线即出）→
//     「全部曲目结果」（复用歌曲分页列表，与上方摘要同在一个滚动容器内顺畅联动）。
//   - 歌曲 / 视频 / UP 主：各带独立排序与分页列表；UP 主第 1 页默认排序直接复用预览请求。
//   - 本地与收藏：完全离线可搜，未登录 / 断网时仍可检索本地无损曲库与已收藏歌单。
//
// 这一页依然不放第二个输入框：改词统一走顶栏搜索框，URL `?q=` 同步保持不变。
//
// 🔴 本文件里的 view 不许调 `c.SetTheme`：主题在 `viewSearch` 开头统一调 `applyFrameTheme`。
package ui

import (
	"errors"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/ShellMonster/PudMusic/internal/app"
	"github.com/ShellMonster/PudMusic/internal/notice"
	"github.com/ShellMonster/PudMusic/internal/service/localmusic"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/imgcache"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/leading"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/list"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/pud"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/scale"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/space"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/title"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/tok"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/typo"
	"github.com/egoist/mygo/ui"
)

// searchPath 是搜索页那条路由，和 routes 表里登记的是同一个字符串。
const searchPath = "/search"

// userPathPrefix 是 UP 主空间那条路径的前缀，完整的路径是它加上 mid。
const userPathPrefix = "/user/"

// searchQuery 是搜索词在路径里的键。
const searchQuery = "q"

// searchIdle 是「还没输入搜索词」这一支。
var searchIdle = emptyState{
	Title: "暂无内容",
	Hint:  "在顶栏的搜索框里输入歌名或 UP 主",
	Icon:  iconEmptySearch,
}

// searchHeaderGap 是页头几块之间的距离。
const searchHeaderGap = space.Px12

// searchTabLabels 是各 Tab 的展示字（按常量下标索引；展示顺序由 `searchTabOrder` 定）。
var searchTabLabels = [searchTabCount]string{"歌曲", "视频", "UP 主", "综合", "本地与收藏"}

// viewSearch 是统一搜索结果页入口。
//
// 🔴 关键词问 `r`，不要问 `c.Router()`（离场页重建时 `c.Router()` 可能为空）。
func (s *Shell) viewSearch(c *ui.Context, r *ui.Route) {
	// 🔴 铁律二：页面 view 的头一件正事就是装主题（见 theme.go）。
	s.applyFrameTheme(c)

	keyword := strings.TrimSpace(r.Query(searchQuery))

	s.pudPage(c, "page:/search", func(winW, listW float32) {
		if keyword == "" {
			s.viewEmpty(c, "search:idle", searchIdle)
			return
		}
		s.viewSearchResults(c, keyword, winW, listW)
	})
}

// syncSearch 是搜索页每帧的副作用：换词重置到「综合」（「本地与收藏」离线标签保持原位）、
// 仅在「综合」标签同步相关 UP 主预览，并在网络标签上推进分页列表。
func (s *Shell) syncSearch(c *ui.Context) {
	st := &s.search
	keyword := strings.TrimSpace(s.router.Query(searchQuery))

	if st.tabKeyword != keyword {
		if st.tabKeyword != "" || !st.tabInit {
			// 换了新搜索词回到默认「综合」标签；
			// 但若当前就在「本地与收藏」离线标签，或测试在首次导航前显式改过 st.tab 时予以保留。
			if st.tab != searchTabLocal && (st.tabKeyword != "" || st.tab == searchTabSong) {
				st.tab = searchTabAll
			}
		}
		st.tabInit = true
		st.tabKeyword = keyword
	}

	if st.tab == searchTabAll {
		s.syncCreatorPreview(keyword)
	} else {
		s.stopCreatorPreview(keyword)
	}

	netTab, ok := searchNetworkTab(st.tab)
	if !ok {
		// 「本地与收藏」完全离线，不触发 B 站网络请求。
		return
	}

	st.lists[netTab].current(searchQuerySpec{keyword: keyword, sort: st.sorts[netTab]}, &st.scroll)
	st.lists[netTab].list.SetView(s.pageDisplayView())
	st.lists[netTab].list.SetHighlight(keyword)
	st.lists[netTab].list.Sync(c)

	s.announceSearchResults(netTab)
}

// announceSearchResults 在这一场搜索出结果时向读屏软件播报一次命中总数。
func (s *Shell) announceSearchResults(tab int) {
	t := &s.search.lists[tab]
	pg := t.list.Paged()
	if pg.Loading || pg.Loaded == 0 {
		return
	}
	if t.announced {
		return
	}
	t.announced = true
	n := t.searchTotal()
	if n == 0 {
		n = pg.Loaded
	}
	s.announce("找到 " + strconv.Itoa(n) + " 个结果")
}

// searchTabCountText 是 Tab 上那个计数（本地与收藏显示离线命中数；网络 Tab 在已拉取或有预览总数时显示）。
func (s *Shell) searchTabCountText(tab int, localTotal int) string {
	switch tab {
	case searchTabAll:
		return ""
	case searchTabLocal:
		if localTotal > 0 {
			return strconv.Itoa(localTotal)
		}
		return ""
	}
	t := &s.search.lists[tab]
	pg := t.list.Paged()
	if tab == searchTabUser && s.search.creators.total > 0 {
		return strconv.Itoa(s.search.creators.total)
	}
	if pg.Loaded == 0 && !pg.Loading && pg.Err == nil && t.kw == "" {
		return ""
	}
	if pg.Loading && pg.Loaded == 0 {
		return ""
	}
	n := t.searchTotal()
	if n == 0 {
		n = pg.Loaded
		if tab == searchTabUser {
			n = 0
			for _, m := range t.list.Items() {
				n++
				if m.Pair != nil {
					n++
				}
			}
		}
	}
	if n == 0 {
		return ""
	}
	return strconv.Itoa(n)
}

// viewSearchResults 画搜索结果页主体：顶部标题 + 5 档药丸 Tab + 当前 Tab 内容。
func (s *Shell) viewSearchResults(c *ui.Context, keyword string, winW, listW float32) {
	st := &s.search
	localHits := s.matchSearchLocal(keyword)
	favHits := s.matchSearchFavorites(keyword)
	localTotal := len(localHits) + len(favHits)

	ui.Column(c).Key("search:results").Grow(1).AlignItems(ui.Stretch).Children(func() {
		// 顶部紧凑页头 + 药丸 Tab（对齐原型 viewSearch）。
		s.viewSearchHeader(c, keyword, listW, localTotal)

		cur := st.tab
		if cur == searchTabLocal {
			s.viewSearchLocalTab(c, keyword, listW, localHits, favHits)
			return
		}

		netTab, _ := searchNetworkTab(cur)
		st.lists[netTab].current(searchQuerySpec{keyword: keyword, sort: st.sorts[netTab]}, &st.scroll)

		if cur == searchTabAll {
			s.viewSearchAllTab(c, keyword, winW, listW, localHits, favHits)
			return
		}

		// 单类网络标签（歌曲 / 视频 / UP 主）：不挂综合 Lead，直接工具栏 + 列表。
		st.lists[netTab].list.SetLead(nil)
		s.viewSearchToolbar(c, netTab)
		s.viewSearchNetworkBody(c, netTab, keyword, false)
	})
}

// viewSearchHeader 画搜索页顶部一行：左「「keyword」的搜索结果」与副题，右 5 档药丸 Tab。
func (s *Shell) viewSearchHeader(c *ui.Context, keyword string, listW float32, localTotal int) {
	p := tok.Of(c.Theme())
	stacked := listW < 760

	titleBlock := func() {
		ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Children(func() {
			ui.Text(c, "「"+keyword+"」的搜索结果").FontSize(scale.Font(c, scale.Size20)).FontWeight(700).
				LineHeight(leading.Compact).TextColor(p.Text).SingleLine().Ellipsis("…")
			ui.Text(c, "同时检索本地无损库、已收藏歌单与 B 站在线内容").FontSize(scale.Font(c, scale.Size12)).
				TextColor(p.Text3).SingleLine().Ellipsis("…").
				Margin(space.Px2, space.None, space.None, space.None)
		})
	}
	tabsBlock := func() {
		s.viewSearchPillTabs(c, keyword, localTotal)
	}

	if stacked {
		ui.Column(c).Key("search:head").FillWidth().Gap(space.Px8).
			Padding(space.Px4, space.None, space.Px10, space.None).Children(func() {
			titleBlock()
			tabsBlock()
		})
		return
	}
	ui.Row(c).Key("search:head").FillWidth().AlignItems(ui.Center).Justify(ui.SpaceBetween).
		Gap(space.Px12).Padding(space.Px4, space.None, space.Px12, space.None).Children(func() {
		titleBlock()
		tabsBlock()
	})
}

// viewSearchPillTabs 画原型 `.pill-tabs` 风格的五档搜索标签栏（综合 / 歌曲 / 视频 / UP 主 / 本地与收藏）。
func (s *Shell) viewSearchPillTabs(c *ui.Context, keyword string, localTotal int) {
	p := tok.Of(c.Theme())
	st := &s.search
	ui.Row(c).Key("search:tabs:" + keyword).Background(p.Surface2).Radius(pillTabsTrackRadius).Padding(space.Px3).
		Gap(space.Px4).AlignItems(ui.Center).Shrink(0).FocusGroup(ui.Horizontal).Children(func() {
		for idx, tab := range searchTabOrder {
			on := st.tab == tab
			label := searchTabLabels[tab]
			cnt := s.searchTabCountText(tab, localTotal)

			b := ui.ButtonBase(c).Key("search:tab:"+strconv.Itoa(tab)).Label(label).
				Height(28).PaddingX(space.Px12).Radius(pillTabsItemRadius).Gap(space.Px5).
				AlignItems(ui.Center).Justify(ui.Center).Shrink(0).
				Role(ui.RoleTab).AccessSelected(on).PositionInSet(idx+1, searchTabCount)

			fg := p.Text2
			weight := 500
			if on {
				b = b.Background(p.ActiveBg)
				fg = p.Text
				weight = 600
			} else if b.Hovered() {
				fg = p.Text
			}
			b.Children(func() {
				ui.Text(c, label).FontSize(scale.Font(c, scale.Size13)).FontWeight(weight).
					TextColor(fg).SingleLine()
				if cnt != "" {
					typo.Mono(ui.Text(c, cnt)).FontSize(scale.Font(c, scale.Size11)).
						TextColor(p.Text3).SingleLine()
				}
			})
			if (b.Clicked() || b.Focused()) && !on {
				st.tab = tab
				if tab != searchTabAll {
					s.stopCreatorPreview(keyword)
				}
			}
		}
	})
}

// viewSearchAllTab 画默认「综合」标签页：
//   - 在线出错且无离线命中 → 直接展示标准加载错误 + 重试搜索；
//   - 在线出错但有离线命中 → 离线最佳匹配 + 本地与收藏命中 + 内联在线重试条；
//   - 在线空结果且无任何命中 → 工具栏（禁用播放全部）+ 空状态；
//   - 在线已加载或加载中 → 通过 `PagedList.SetLead` 把「最佳匹配 + 相关单曲 Top 4 +
//     相关 UP 主 + 本地曲库命中 + 全部曲目结果工具栏/表头」挂进同一个滚动列表。
func (s *Shell) viewSearchAllTab(c *ui.Context, keyword string, winW, listW float32, localHits []localmusic.Track, favHits []homeFolder) {
	t := &s.search.lists[searchTabSong]
	pg := t.list.Paged()
	hasOffline := len(localHits) > 0 || len(favHits) > 0

	// 1. 在线首屏失败
	if pg.Err != nil && pg.Loaded == 0 {
		t.list.SetLead(nil)
		if !hasOffline {
			s.viewSearchNetworkBody(c, searchTabSong, keyword, false)
			return
		}
		// 离线/本地已有命中：不因 B 站失败吞掉本地搜索结果。
		ui.Scroll(c).Key("search:all:offline-scroll").Grow(1).TrackScroll(&s.search.localScroll).Children(func() {
			ui.Column(c).FillWidth().Padding(space.None, space.None, space.Px32, space.None).Children(func() {
				s.viewSearchSummaryDual(c, listW, nil, localHits, false, s.pageDisplayView() == list.ViewCompact)
				s.viewSearchLocalPreview(c, localHits, favHits)
				s.viewSearchInlineOnlineError(c, keyword, pg.Err, func() { t.list.Reload() })
			})
		})
		return
	}

	// 2. 在线搜完且 0 条在线结果
	if pg.Loaded == 0 && !pg.Loading {
		t.list.SetLead(nil)
		if !hasOffline && len(s.search.creators.items) == 0 {
			s.viewSearchToolbar(c, searchTabSong)
			s.viewSearchNetworkBody(c, searchTabSong, keyword, false)
			return
		}
		ui.Scroll(c).Key("search:all:mixed-empty-scroll").Grow(1).TrackScroll(&s.search.localScroll).Children(func() {
			ui.Column(c).FillWidth().Padding(space.None, space.None, space.Px32, space.None).Children(func() {
				s.viewSearchSummaryDual(c, listW, nil, localHits, false, s.pageDisplayView() == list.ViewCompact)
				s.viewSearchCreatorSection(c, keyword)
				s.viewSearchLocalPreview(c, localHits, favHits)
				p := tok.Of(c.Theme())
				ui.Box(c).FillWidth().Margin(space.Px16, space.None, space.None, space.None).
					Padding(space.Px12, space.Px16).Radius(tok.R10).Background(p.Surface).Border(1, p.Line).
					Children(func() {
						ui.Text(c, "B 站在线暂未找到相关歌曲，上方已为你展示本地与 UP 主匹配结果。").
							FontSize(scale.Font(c, scale.Size13)).TextColor(p.Text2)
					})
			})
		})
		return
	}

	// 3. 在线有结果或正在加载：把「综合」上方的摘要区块装入 Lead，与下方全量分页列表同轴滚动。
	// 切到网格卡片视图（ViewCard）时跳过纵向 Top 4 摘要双栏，直接由主分页网格展示卡片。
	view := s.pageDisplayView()
	items := t.list.Items()
	lead := &list.Lead{
		Label: "综合搜索摘要",
		Height: func() float32 {
			var h float32
			if view != list.ViewCard {
				h = 188
				if listW < 520 {
					h = 370
				}
			}
			if p := &s.search.creators; p.keyword == keyword && (len(p.items) > 0 || p.result != nil || creatorRetryAvailable(p.err)) {
				h += 110
			}
			if len(localHits) > 0 || len(favHits) > 0 {
				h += 50 + float32(min(len(localHits), 4))*46
			}
			h += 76
			return h
		},
		Draw: func(c *ui.Context) {
			s.viewSearchAllLead(c, keyword, winW, listW, items, localHits, favHits, pg.Loading && pg.Loaded == 0, view)
		},
	}
	t.list.SetLead(lead)
	s.viewSearchNetworkBody(c, searchTabSong, keyword, true)
}

// viewSearchAllLead 画「综合」标签页顶部的可随列表滚动的摘要区块。
func (s *Shell) viewSearchAllLead(c *ui.Context, keyword string, winW, listW float32, online []list.Music, localHits []localmusic.Track, favHits []homeFolder, loadingOnline bool, view list.View) {
	p := tok.Of(c.Theme())
	t := &s.search.lists[searchTabSong]

	// 1. 顶部双栏：左「最佳匹配」卡 + 右「相关单曲 Top 4」（网格卡片视图下直接由下方网格展示）。
	if view != list.ViewCard {
		s.viewSearchSummaryDual(c, listW, online, localHits, loadingOnline, view == list.ViewCompact)
	}

	// 2. 相关 UP 主横向条。
	s.viewSearchCreatorSection(c, keyword)

	// 3. 本地曲库与收藏命中（离线零延迟）。
	if len(localHits) > 0 || len(favHits) > 0 {
		s.viewSearchLocalPreview(c, localHits, favHits)
	}

	// 4. 全部曲目结果小标题 + 工具栏（排序 + 播放全部）合并在一行紧凑展示，再接列表表头。
	total := t.searchTotal()
	if total == 0 {
		total = t.list.Paged().Loaded
	}
	secTitle := "全部曲目结果"
	if total > 0 {
		secTitle = "全部曲目结果 (" + strconv.Itoa(total) + ")"
	}
	st := &s.search
	ui.Row(c).Key("search:toolbar:"+strconv.Itoa(searchTabSong)).FillWidth().Gap(space.Px10).
		AlignItems(ui.Center).Margin(space.Px14, space.None, space.None, space.None).Children(func() {
		ui.Text(c, secTitle).FontSize(scale.Font(c, scale.Size14)).FontWeight(700).TextColor(p.Text).SingleLine()
		pudSortIcon(c)
		pudSelectBox(c, "search:sort:"+strconv.Itoa(searchTabSong), &st.sortOpen, searchSortLabels(searchTabSong), &st.sorts[searchTabSong])
		ui.Spacer(c)
		pg := t.list.Paged()
		b := pud.ButtonDisabled(c, "search:play-all", pud.Primary, pud.Sm, "播放全部", "play",
			pg.Loading || pg.Loaded == 0)
		if b.Clicked() {
			s.searchPlayAll(t)
		}
	})
	if t.list.Layout() != list.ViewCard && t.list.Paged().Loaded > 0 {
		ui.Box(c).Height(space.Px6)
		t.list.Header(c, "search:header:"+strconv.Itoa(searchTabSong))
	}
}

// viewSearchSummaryDual 画综合页顶部双栏：左「最佳匹配」、右「相关单曲 Top 4」。
func (s *Shell) viewSearchSummaryDual(c *ui.Context, listW float32, online []list.Music, localHits []localmusic.Track, loading, compact bool) {
	stacked := listW < 520
	panelW := listW
	if !stacked {
		panelW = (listW - space.Px12) / 2
	}

	// 选出最佳匹配：优先在线第一首，离线/加载中且有本地命中时优先展示本地第一首。
	var best list.Music
	hasBest := false
	if len(online) > 0 {
		best, hasBest = online[0], true
	} else if len(localHits) > 0 {
		best, hasBest = searchLocalMusic(localHits[0]), true
	}

	topTracks := online
	if len(topTracks) == 0 && len(localHits) > 0 {
		n := min(len(localHits), 4)
		topTracks = make([]list.Music, n)
		for i := 0; i < n; i++ {
			topTracks[i] = searchLocalMusic(localHits[i])
		}
	}
	if len(topTracks) > 4 {
		topTracks = topTracks[:4]
	}

	if stacked {
		ui.Column(c).Key("search:dual").FillWidth().Gap(space.Px12).Children(func() {
			s.viewSearchBestMatchCard(c, panelW, best, online, hasBest, loading)
			s.viewSearchTopFourPanel(c, panelW, topTracks, loading, compact)
		})
		return
	}
	ui.Row(c).Key("search:dual").FillWidth().Gap(space.Px12).AlignItems(ui.Stretch).Children(func() {
		s.viewSearchBestMatchCard(c, panelW, best, online, hasBest, loading)
		s.viewSearchTopFourPanel(c, panelW, topTracks, loading, compact)
	})
}

// bindSearchTrackMenu 为「最佳匹配」卡与「相关单曲 Top 4」行挂上与主列表一致的系统右键菜单。
func (s *Shell) bindSearchTrackMenu(el ui.Element, m list.Music, all []list.Music, idx int) {
	acts := s.listActions()
	playable := app.CanPlay(m.Item)
	el.ContextMenu(func(menu *ui.Menu) {
		if menu.Item("立即播放").Disabled(!playable).Chosen() {
			if acts.PlayNow != nil {
				acts.PlayNow(m.Item)
			} else if acts.Play != nil {
				acts.Play([]app.Item{m.Item})
			}
		}
		if menu.Item("下一首播放").Disabled(!playable).Chosen() {
			if acts.PlayNext != nil {
				acts.PlayNext(m.Item)
			}
		}
		if menu.Item("添加到队列").Disabled(!playable).Chosen() {
			if acts.Add != nil {
				acts.Add([]app.Item{m.Item})
			}
		}
		menu.Separator()
		if menu.Item("收藏").Disabled(!playable || m.Item.IsLocal()).Chosen() {
			if acts.FavSelect != nil {
				acts.FavSelect(m.Item)
			}
		}
		if menu.Item("下载").Disabled(!playable || m.Item.IsLocal()).Chosen() {
			if acts.Download != nil {
				acts.Download(m.Item)
			}
		}
		if acts.Open != nil {
			label := "在 B 站打开"
			if m.Item.IsLocal() {
				label = "在访达中显示"
			}
			if menu.Item(label).Chosen() {
				acts.Open(m.Item)
			}
		}
		_ = all
		_ = idx
	})
}

// viewSearchBestMatchCard 画左侧「最佳匹配」Surface 卡片（封面 + 标题 + 艺人 + 徽章 + 立即播放/下一首播放）。
func (s *Shell) viewSearchBestMatchCard(c *ui.Context, w float32, best list.Music, online []list.Music, hasBest, loading bool) {
	p := tok.Of(c.Theme())
	coverSz := float32(72)
	if w >= 320 {
		coverSz = 80
	}
	card := ui.Column(c).Key("search:best").Width(w).Radius(tok.R14).Background(p.Surface).
		Border(1, p.Line).Padding(space.Px12, space.Px14).Justify(ui.SpaceBetween)
	card.Children(func() {
		ui.Column(c).FillWidth().Children(func() {
			ui.Text(c, "最佳匹配").FontSize(scale.Font(c, scale.Size12)).FontWeight(700).
				TextColor(p.Text3).SingleLine().Margin(space.None, space.None, space.Px8, space.None)
			if !hasBest {
				if loading {
					ui.Row(c).FillWidth().Gap(space.Px12).AlignItems(ui.Center).Children(func() {
						pud.Skeleton(c, "search:best:sk:c", coverSz, coverSz, tok.R10)
						ui.Column(c).Grow(1).MinWidth(0).Gap(space.Px6).Children(func() {
							pud.Skeleton(c, "search:best:sk:t", 140, 15, tok.R4)
							pud.Skeleton(c, "search:best:sk:s", 90, 12, tok.R4)
							pud.Skeleton(c, "search:best:sk:b", 56, 18, tok.R4)
						})
					})
				} else {
					ui.Text(c, "暂无最佳匹配").FontSize(scale.Font(c, scale.Size13)).TextColor(p.Text3)
				}
				return
			}

			name := title.Clean(best.Title).Title
			if name == "" {
				name = best.Title
			}
			ui.Row(c).FillWidth().Gap(space.Px12).AlignItems(ui.Center).Children(func() {
				ui.Box(c).Size(coverSz, coverSz).Radius(tok.R10).Background(p.Surface2).Clip().Shrink(0).Children(func() {
					if best.Cover != "" {
						imgcache.ViewRadius(c, s.pageImages(), imgcache.FormatURLProtocol(best.Cover), coverSz, coverSz, tok.R10)
					} else {
						ui.Box(c).Fill().AlignItems(ui.Center).Justify(ui.Center).Children(func() {
							ui.Icon(c, pud.Icon("disc")).FontSize(26).TextColor(p.Text3)
						})
					}
				})
				ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Children(func() {
					ui.Text(c, name).FontSize(scale.Font(c, scale.Size16)).FontWeight(700).
						LineHeight(leading.Compact).TextColor(p.Text).SingleLine().Ellipsis("…")
					if best.Owner != "" {
						if best.Item.ArtistMid > 0 {
							ob := ui.ButtonBase(c).Key("search:best:owner").
								Justify(ui.Start).
								Margin(space.Px4, space.None, space.None, space.None)
							fg := p.Text2
							if ob.Hovered() {
								fg = p.Text
							}
							if ob.Children(func() {
								ui.Text(c, best.Owner).FontSize(scale.Font(c, scale.Size13)).TextColor(fg).SingleLine().Ellipsis("…")
							}).Clicked() {
								s.navigate(userPathPrefix + strconv.FormatInt(best.Item.ArtistMid, 10))
							}
						} else {
							ui.Text(c, best.Owner).FontSize(scale.Font(c, scale.Size13)).TextColor(p.Text2).
								SingleLine().Ellipsis("…").Margin(space.Px4, space.None, space.None, space.None)
						}
					}
					ui.Row(c).Gap(space.Px6).AlignItems(ui.Center).
						Margin(space.Px6, space.None, space.None, space.None).Children(func() {
						q, hi := homeTrackQuality(best)
						homeQualityBadge(c, q, hi, p)
						if best.Item.IsLocal() {
							ext := strings.ToUpper(strings.TrimPrefix(filepath.Ext(best.Item.Path), "."))
							if ext != "" {
								homeQualityBadge(c, ext, true, p)
							}
						}
						if dur := clockText(best.Duration); dur != "" {
							typo.Mono(ui.Text(c, dur)).FontSize(scale.Font(c, scale.Size11)).
								TextColor(p.Text3).SingleLine()
						}
					})
				})
			})
		})

		if hasBest {
			ui.Row(c).FillWidth().Gap(space.Px8).Margin(space.Px12, space.None, space.None, space.None).Children(func() {
				acts := s.listActions()
				if pud.Button(c, "search:best:play", pud.Primary, pud.Sm, "立即播放", "play").Clicked() {
					if acts.PlayNow != nil {
						acts.PlayNow(best.Item)
					} else if acts.Play != nil {
						acts.Play([]app.Item{best.Item})
					}
				}
				if pud.Button(c, "search:best:next", pud.Ghost, pud.Sm, "下一首播放", "plus").Clicked() {
					if acts.PlayNext != nil {
						acts.PlayNext(best.Item)
					}
				}
			})
		}
	})
	if hasBest {
		s.bindSearchTrackMenu(card, best, online, 0)
	}
}

// viewSearchTopFourPanel 画右侧「相关单曲 Top 4」Surface 面板。
func (s *Shell) viewSearchTopFourPanel(c *ui.Context, w float32, tracks []list.Music, loading, compact bool) {
	p := tok.Of(c.Theme())
	ui.Column(c).Key("search:top4").Width(w).Radius(tok.R14).Background(p.Surface).
		Border(1, p.Line).Padding(space.Px12, space.Px14).Children(func() {
		ui.Text(c, "相关单曲 Top 4").FontSize(scale.Font(c, scale.Size12)).FontWeight(700).
			TextColor(p.Text3).SingleLine().Margin(space.None, space.None, space.Px6, space.None)
		if len(tracks) == 0 {
			if loading {
				for i := 0; i < 4; i++ {
					idx := strconv.Itoa(i)
					ui.Row(c).Key("search:top4:sk:"+idx).FillWidth().Padding(space.Px4, space.Px6).
						Gap(space.Px8).AlignItems(ui.Center).Children(func() {
						pud.Skeleton(c, "search:top4:sk:"+idx+":c", 32, 32, tok.R4)
						ui.Column(c).Grow(1).MinWidth(0).Gap(space.Px4).Children(func() {
							pud.Skeleton(c, "search:top4:sk:"+idx+":t", 120, 12, tok.R4)
							pud.Skeleton(c, "search:top4:sk:"+idx+":s", 80, 10, tok.R4)
						})
					})
				}
			} else {
				ui.Box(c).FillWidth().Padding(space.Px16, space.None).Center().Children(func() {
					ui.Text(c, "无匹配单曲").FontSize(scale.Font(c, scale.Size13)).TextColor(p.Text3)
				})
			}
			return
		}

		acts := s.listActions()
		rowPadY := float32(space.Px6)
		coverSz := float32(36)
		if compact {
			rowPadY = space.Px2
			coverSz = 22
		}
		for i, m := range tracks {
			name := title.Clean(m.Title).Title
			if name == "" {
				name = m.Title
			}
			row := ui.ButtonBase(c).Key("search:top4:row:"+m.ID).Label("播放 "+name).FillWidth().
				Padding(rowPadY, space.Px6).Gap(space.Px8).Radius(tok.R6).AlignItems(ui.Center)
			if row.Hovered() {
				row = row.Background(p.Hover)
			}
			row.Children(func() {
				ui.Box(c).Size(coverSz, coverSz).Radius(tok.R4).Background(p.Surface2).Clip().Shrink(0).Children(func() {
					if m.Cover != "" {
						imgcache.ViewRadius(c, s.pageImages(), imgcache.FormatURLProtocol(m.Cover), coverSz, coverSz, tok.R4)
					} else {
						ui.Box(c).Fill().AlignItems(ui.Center).Justify(ui.Center).Children(func() {
							ui.Icon(c, pud.Icon("disc")).FontSize(14).TextColor(p.Text3)
						})
					}
				})
				ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Children(func() {
					ui.Text(c, name).FontSize(scale.Font(c, scale.Size13)).FontWeight(500).
						LineHeight(leading.Compact).TextColor(p.Text).SingleLine().Ellipsis("…")
					if !compact && m.Owner != "" {
						ui.Text(c, m.Owner).FontSize(scale.Font(c, scale.Size11)).
							LineHeight(leading.Compact).TextColor(p.Text3).SingleLine().Ellipsis("…").
							Margin(space.Px2, space.None, space.None, space.None)
					}
				})
				q, hi := homeTrackQuality(m)
				homeQualityBadge(c, q, hi, p)
			})
			s.bindSearchTrackMenu(row, m, tracks, i)
			if row.Clicked() {
				items, _ := playAllItems(tracks[i:])
				if len(items) > 0 && acts.Play != nil {
					acts.Play(items)
				}
			}
		}
	})
}

// viewSearchLocalPreview 画综合页里的「本地曲库命中」预览区块（最多 4 条，点「查看全部」切到本地与收藏）。
func (s *Shell) viewSearchLocalPreview(c *ui.Context, localHits []localmusic.Track, favHits []homeFolder) {
	if len(localHits) == 0 && len(favHits) == 0 {
		return
	}
	p := tok.Of(c.Theme())
	ui.Column(c).Key("search:local:preview").FillWidth().
		Margin(space.Px20, space.None, space.None, space.None).Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Justify(ui.SpaceBetween).
			Margin(space.None, space.None, space.Px10, space.None).Children(func() {
			titleText := "本地曲库命中 (" + strconv.Itoa(len(localHits)) + ")"
			if len(localHits) == 0 {
				titleText = "已收藏歌单命中 (" + strconv.Itoa(len(favHits)) + ")"
			}
			ui.Text(c, titleText).FontSize(scale.Font(c, scale.Size16)).FontWeight(700).TextColor(p.Text).SingleLine()
			btn := ui.ButtonBase(c).Key("search:local:more").Label("查看全部本地与收藏").
				Padding(space.Px4, space.Px8).Radius(tok.R6)
			fg := p.Text2
			if btn.Hovered() {
				btn = btn.Background(p.Hover)
				fg = p.Text
			}
			if btn.Children(func() {
				ui.Text(c, "查看全部 ›").FontSize(scale.Font(c, scale.Size12)).TextColor(fg).SingleLine()
			}).Clicked() {
				s.search.tab = searchTabLocal
				s.stopCreatorPreview(s.search.tabKeyword)
			}
		})

		if len(localHits) > 0 {
			shown := localHits
			if len(shown) > 4 {
				shown = shown[:4]
			}
			ui.Column(c).FillWidth().Radius(tok.R12).Background(p.Surface).Border(1, p.Line).
				Padding(space.Px6, space.Px8).Children(func() {
				for i, tr := range shown {
					s.viewSearchLocalTrackRow(c, "search:all:local", localHits, i, tr)
				}
			})
		} else if len(favHits) > 0 {
			s.viewSearchFavCards(c, favHits[:min(len(favHits), 3)], 3)
		}
	})
}

// viewSearchInlineOnlineError 画综合页在本地命中存在但在线搜索失败时的内联错误提示条。
func (s *Shell) viewSearchInlineOnlineError(c *ui.Context, keyword string, err error, retry func()) {
	p := tok.Of(c.Theme())
	errText := searchErrorText(err)
	canRetry := true
	if searchErr, ok := searchErrorOf(err); ok && !searchErr.Retryable {
		canRetry = false
	}
	ui.Row(c).Key("search:all:online-err").FillWidth().AlignItems(ui.Center).Justify(ui.SpaceBetween).
		Gap(space.Px12).Margin(space.Px20, space.None, space.None, space.None).
		Padding(space.Px12, space.Px16).Radius(tok.R10).Background(p.Surface).Border(1, p.Line).
		Children(func() {
			ui.Column(c).Grow(1).MinWidth(0).Children(func() {
				ui.Text(c, "B 站在线搜索「"+keyword+"」暂时不可用").FontSize(scale.Font(c, scale.Size13)).
					FontWeight(600).TextColor(p.Text).SingleLine().Ellipsis("…")
				ui.Text(c, errText).FontSize(scale.Font(c, scale.Size12)).TextColor(p.Text3).SingleLine().Ellipsis("…")
			})
			if canRetry && retry != nil {
				if pud.Button(c, "search:all:retry", pud.Ghost, pud.Sm, "重试搜索", "refresh").Clicked() {
					retry()
				}
			}
		})
}

// viewSearchLocalTab 画「本地与收藏」独立标签页（完全离线可用，不依赖网络与登录态）。
func (s *Shell) viewSearchLocalTab(c *ui.Context, keyword string, listW float32, localHits []localmusic.Track, favHits []homeFolder) {
	p := tok.Of(c.Theme())
	if len(localHits) == 0 && len(favHits) == 0 {
		pudEmpty(c, "search:local:empty", pud.ArtSearch, "本地与收藏中没有找到匹配项",
			"试试更换关键词，或在「本地音乐」中添加音频目录。", func() {
				if pud.Button(c, "search:local:go", pud.Ghost, pud.Std, "前往本地音乐", "folder").Clicked() {
					s.navigate(localMusicPath)
				}
			})
		return
	}

	ui.Scroll(c).Key("search:local:scroll").Grow(1).TrackScroll(&s.search.localScroll).Children(func() {
		ui.Column(c).FillWidth().Padding(space.None, space.None, space.Px32, space.None).Children(func() {
			if len(localHits) > 0 {
				ui.Row(c).FillWidth().AlignItems(ui.Center).Justify(ui.SpaceBetween).
					Margin(space.Px6, space.None, space.Px10, space.None).Children(func() {
					ui.Text(c, "本地无损库命中 ("+strconv.Itoa(len(localHits))+")").
						FontSize(scale.Font(c, scale.Size16)).FontWeight(700).TextColor(p.Text).SingleLine()
					if pud.Button(c, "search:local:play-all", pud.Primary, pud.Sm, "播放全部", "play").Clicked() {
						songs := make([]list.Music, len(localHits))
						for i, tr := range localHits {
							songs[i] = searchLocalMusic(tr)
						}
						s.playAllSongs(songs)
					}
				})
				ui.Column(c).FillWidth().Radius(tok.R14).Background(p.Surface).Border(1, p.Line).
					Padding(space.Px6, space.Px8).Children(func() {
					for i, tr := range localHits {
						s.viewSearchLocalTrackRow(c, "search:local:row", localHits, i, tr)
					}
				})
			}

			if len(favHits) > 0 {
				topMargin := float32(space.Px6)
				if len(localHits) > 0 {
					topMargin = space.Px20
				}
				ui.Row(c).FillWidth().AlignItems(ui.Center).Justify(ui.SpaceBetween).
					Margin(topMargin, space.None, space.Px10, space.None).Children(func() {
					ui.Text(c, "已收藏歌单与合集 ("+strconv.Itoa(len(favHits))+")").
						FontSize(scale.Font(c, scale.Size16)).FontWeight(700).TextColor(p.Text).SingleLine()
				})
				cols := 3
				if listW < 760 {
					cols = 2
				}
				s.viewSearchFavCards(c, favHits, cols)
			}
		})
	})
}

// viewSearchLocalTrackRow 画一条本地命中曲目行（点击即播，右侧「+」下一首播放）。
func (s *Shell) viewSearchLocalTrackRow(c *ui.Context, keyPrefix string, all []localmusic.Track, idx int, tr localmusic.Track) {
	p := tok.Of(c.Theme())
	name := searchLocalTitle(tr)
	ext := searchLocalExt(tr)
	folder := "本地音乐"
	if tr.Root != "" {
		folder = filepath.Base(tr.Root)
	}
	var nextClicked bool

	row := ui.ButtonBase(c).Key(keyPrefix+":"+tr.ID).Label("播放 "+name).FillWidth().
		Padding(space.Px8, space.Px10).Gap(space.Px10).Radius(tok.R6).AlignItems(ui.Center)
	if row.Hovered() {
		row = row.Background(p.Hover)
	}
	row.Children(func() {
		ui.Box(c).Size(34, 34).Radius(tok.R6).Background(p.AccentSoft).Border(1, p.AccentBorder).
			AlignItems(ui.Center).Justify(ui.Center).Shrink(0).Children(func() {
			ui.Icon(c, pud.Icon("folder")).FontSize(15).TextColor(p.AccentText)
		})
		ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Children(func() {
			ui.Text(c, name).FontSize(scale.Font(c, scale.Size13)).FontWeight(600).
				LineHeight(leading.Compact).TextColor(p.Text).SingleLine().Ellipsis("…")
			ui.Text(c, folder).FontSize(scale.Font(c, scale.Size11)).LineHeight(leading.Compact).
				TextColor(p.Text3).SingleLine().Ellipsis("…").
				Margin(space.Px2, space.None, space.None, space.None)
		})
		if ext != "" {
			homeQualityBadge(c, ext, true, p)
		}
		if dur := clockText(tr.Duration); dur != "" {
			typo.Mono(ui.Text(c, dur)).FontSize(scale.Font(c, scale.Size12)).
				TextColor(p.Text3).SingleLine().Shrink(0)
		}
		nb := ui.ButtonBase(c).Key(keyPrefix+":next:"+tr.ID).Label("下一首播放 "+name).
			Size(26, 26).Radius(tok.R6).AlignItems(ui.Center).Justify(ui.Center).Shrink(0)
		fg := p.Text2
		if nb.Hovered() {
			nb = nb.Background(p.Hover)
			fg = p.Text
		}
		nb.Children(func() {
			ui.Icon(c, pud.Icon("plus")).FontSize(14).TextColor(fg)
		})
		nextClicked = nb.Clicked()
	})

	acts := s.listActions()
	if nextClicked {
		if acts.PlayNext != nil {
			acts.PlayNext(searchLocalItem(tr))
		}
		return
	}
	if row.Clicked() {
		items := make([]app.Item, 0, len(all)-idx)
		for _, t := range all[idx:] {
			items = append(items, searchLocalItem(t))
		}
		if len(items) > 0 && acts.Play != nil {
			acts.Play(items)
		}
	}
}

// viewSearchFavCards 画匹配的收藏夹 / 合集紧凑卡片网格。
func (s *Shell) viewSearchFavCards(c *ui.Context, favs []homeFolder, cols int) {
	p := tok.Of(c.Theme())
	if cols < 1 {
		cols = 1
	}
	ui.Column(c).FillWidth().Gap(space.Px10).Children(func() {
		for start := 0; start < len(favs); start += cols {
			end := min(start+cols, len(favs))
			ui.Row(c).Key("search:fav:row:" + strconv.Itoa(start)).FillWidth().Gap(space.Px10).Children(func() {
				for _, hf := range favs[start:end] {
					hf := hf
					card := ui.ButtonBase(c).Key("search:fav:"+favRowKey(hf.g, hf.f.ID)).
						Label("打开 "+hf.f.Title).Grow(1).MinWidth(0).Height(62).
						Radius(tok.R10).Background(p.Surface).Padding(space.Px8, space.Px12).
						Gap(space.Px10).AlignItems(ui.Center)
					border := p.Line
					if card.Hovered() {
						border = p.LineStrong
					}
					card = card.Border(1, border)
					if card.Children(func() {
						ui.Box(c).Size(44, 44).Radius(tok.R6).Background(p.Surface2).Clip().Shrink(0).
							AlignItems(ui.Center).Justify(ui.Center).Children(func() {
							if hf.f.Cover != "" {
								url := imgcache.FormatURLProtocol(imgcache.CoverURL(hf.f.Cover, imgcache.ParamsCover))
								imgcache.ViewRadius(c, s.pageImages(), url, 44, 44, tok.R6)
							} else {
								ui.Icon(c, pud.Icon("folder")).FontSize(20).TextColor(p.Text2)
							}
						})
						ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Children(func() {
							ui.Text(c, hf.f.Title).FontSize(scale.Font(c, scale.Size13)).FontWeight(600).
								LineHeight(leading.Compact).TextColor(p.Text).SingleLine().Ellipsis("…")
							ui.Text(c, homeFolderSub(hf.f)).FontSize(scale.Font(c, scale.Size11)).
								LineHeight(leading.Compact).TextColor(p.Text3).SingleLine().Ellipsis("…").
								Margin(space.Px2, space.None, space.None, space.None)
						})
					}).Clicked() {
						s.navigate(collectionPathOf(hf.f))
					}
				}
			})
		}
	})
}

// viewSearchToolbar 是 Tab 下面那一行：排序图标 + 排序下拉，右边「播放全部」。
func (s *Shell) viewSearchToolbar(c *ui.Context, tab int) {
	st := &s.search

	pudToolbar(c, "search:toolbar:"+strconv.Itoa(tab), func() {
		pudSortIcon(c)
		pudSelectBox(c, "search:sort:"+strconv.Itoa(tab), &st.sortOpen, searchSortLabels(tab), &st.sorts[tab])
		if tab == searchTabUser {
			return
		}
		ui.Spacer(c)
		pg := st.lists[tab].list.Paged()
		b := pud.ButtonDisabled(c, "search:play-all", pud.Primary, pud.Sm, "播放全部", "play",
			pg.Loading || pg.Loaded == 0)
		if b.Clicked() {
			s.searchPlayAll(&st.lists[tab])
		}
	})
}

// viewSearchNetworkBody 是网络结果列表那一整块（加载 / 失败 / 空 / 列表）。
func (s *Shell) viewSearchNetworkBody(c *ui.Context, tab int, keyword string, lead bool) {
	t := &s.search.lists[tab]
	pg := t.list.Paged()

	if t.restoreScroll && pg.Loaded > 0 {
		s.search.scroll.Y = t.pendingScroll
		t.restoreScroll = false
	}
	if t.restoreScroll && !pg.Loading && pg.Loaded == 0 {
		t.restoreScroll = false
	}

	if pg.Err != nil && pg.Loaded == 0 {
		retry := func() { t.list.Reload() }
		retryLabel := "重试搜索"
		if searchErr, ok := searchErrorOf(pg.Err); ok && !searchErr.Retryable {
			retry = nil
			retryLabel = ""
		}
		errText := searchErrorText(pg.Err)
		s.viewLoadError(c, "search:fail:"+strconv.Itoa(tab),
			"搜索「"+keyword+"」", retryLabel, errors.New(errText), retry)
		return
	}

	if pg.Loaded == 0 && !pg.Loading {
		emptyTitle, body := "没有找到相关歌曲", "换个关键词试试，比如歌手名、专辑名或 UP 主名。"
		switch tab {
		case searchTabVideo:
			emptyTitle = "没有找到相关视频"
		case searchTabUser:
			emptyTitle, body = "没有找到相关 UP 主", "试试搜索 UP 主的完整昵称。"
		}
		pudEmpty(c, "search:no-results:"+strconv.Itoa(tab), pud.ArtSearch, emptyTitle, body, func() {
			if pud.Button(c, "search:clear", pud.Ghost, pud.Std, "清空搜索", "").Clicked() {
				s.navigate(searchPath)
			}
		})
		return
	}

	if tab == searchTabUser {
		t.list.SetView(list.ViewList)
	} else {
		t.list.SetView(s.pageDisplayView())
	}

	winW, _ := c.Size()
	t.list.SetAlbumMode(pud.AlbumModeFor(winW))
	if !lead && t.list.Layout() != list.ViewCard && tab != searchTabUser {
		ui.Box(c).Height(space.Px8)
		t.list.Header(c, "search:header:"+strconv.Itoa(tab))
	}
	if tab == searchTabUser && !lead {
		ui.Box(c).Height(space.Px24)
	}
	t.list.View(c)
}

func searchErrorOf(err error) (*app.SearchError, bool) {
	var searchErr *app.SearchError
	return searchErr, errors.As(err, &searchErr)
}

func searchErrorText(err error) string {
	if searchErr, ok := searchErrorOf(err); ok {
		return notice.SearchErrorText(searchErr.Category)
	}
	return err.Error()
}

// searchHeaderSpec 是这一档 Tab 的表头（保留给 `rowheader_test.go` 与列表表头使用）。
func searchHeaderSpec(tab int, v list.View, cols list.Columns, check bool, key string) list.HeaderSpec {
	spec := list.CardHeaderSpec(v, cols, check, key)
	if tab == searchTabUser {
		spec.Cols = spec.Cols[:len(spec.Cols)-1]
	}
	return spec
}

// searchColumns 是这一档要多画哪两列（歌曲 / 视频显示播放量 + 投稿时间，UP 主不显示）。
func searchColumns(tab int, s *Shell) list.Columns {
	if tab == searchTabUser {
		return list.Columns{}
	}
	return list.Columns{PlayCount: true, PubTime: true, Now: s.now}
}

// searchSortLabels 是 tab 那一档的排序标签。
func searchSortLabels(tab int) []string {
	if tab == searchTabUser {
		out := make([]string, len(searchUserSorts))
		for i, o := range searchUserSorts {
			out[i] = o.Label
		}
		return out
	}
	out := make([]string, len(searchVideoSorts))
	for i, o := range searchVideoSorts {
		out[i] = o.Label
	}
	return out
}
