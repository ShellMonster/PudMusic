// 搜索页状态与纯逻辑：五档标签（综合 / 歌曲 / 视频 / UP 主 / 本地与收藏）、
// 分页拉取、离线本地与收藏匹配、排序与操作接线。画法在 searchpage.go 与 search_creators.go。
//
// # 五档标签与三套网络列表的映射
//
// 底层 B 站搜索只有三类网络分页列表（对应 `app.SearchTab` 0/1/2）：
//   - `searchTabSong` (0)  音乐分区（`tids=3`）
//   - `searchTabVideo` (1) 全部分区视频
//   - `searchTabUser` (2)  UP 主
//
// 新增两档界面标签：
//   - `searchTabAll` (3)   「综合」（默认首屏）：复用 `lists[searchTabSong]` 作为全部曲目底座，
//     上方拼装「最佳匹配 + 相关单曲 Top 4」双栏摘要、「相关 UP 主」横栏与「本地曲库命中」；
//   - `searchTabLocal` (4) 「本地与收藏」：完全离线搜索本地曲库与已收藏歌单，断网与未登录时照常可用。
package ui

import (
	"context"
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
	"sync"

	"github.com/ShellMonster/PudMusic/internal/app"
	"github.com/ShellMonster/PudMusic/internal/notice"
	"github.com/ShellMonster/PudMusic/internal/service/localmusic"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/list"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/skeleton"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/space"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/tok"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// 搜索页五档 Tab。前三个值与 `app.SearchTab` 严格 1:1 对齐，供网络分页列表索引。
const (
	// searchTabSong 是「歌曲」：只搜音乐分区（`tids=3`）。
	searchTabSong = 0
	// searchTabVideo 是「视频」：全部分区。
	searchTabVideo = 1
	// searchTabUser 是「UP 主」。
	searchTabUser = 2
	// searchNetworkTabCount 是需要走网络分页列表的 Tab 数。
	searchNetworkTabCount = 3

	// searchTabAll 是默认首屏「综合」标签。
	searchTabAll = 3
	// searchTabLocal 是「本地与收藏」离线搜索标签。
	searchTabLocal = 4
	// searchTabCount 是界面 Tab 总数。
	searchTabCount = 5
)

// searchTabOrder 是界面顶栏药丸 Tab 从左到右的展示顺序。
var searchTabOrder = [searchTabCount]int{
	searchTabAll,
	searchTabSong,
	searchTabVideo,
	searchTabUser,
	searchTabLocal,
}

// searchTabNames 是各 Tab 内部名称（按常量下标索引）。
var searchTabNames = [searchTabCount]string{"歌曲", "视频", "用户", "综合", "本地与收藏"}

// searchNetworkTab 返回该界面 Tab 对应的网络分页列表下标。
// 综合复用歌曲列表；本地与收藏完全离线，返回 false。
func searchNetworkTab(tab int) (int, bool) {
	switch tab {
	case searchTabAll, searchTabSong:
		return searchTabSong, true
	case searchTabVideo:
		return searchTabVideo, true
	case searchTabUser:
		return searchTabUser, true
	default:
		return -1, false
	}
}

type videoSortOption struct {
	Label string
	Sort  app.SearchSort
}

var searchVideoSorts = []videoSortOption{
	{"综合排序", app.SearchSortDefault},
	{"最多播放", app.SearchSortSecond},
	{"最新发布", app.SearchSortThird},
	{"最多弹幕", app.SearchSortFourth},
	{"最多收藏", app.SearchSortFifth},
}

type userSortOption struct {
	Label string
	Sort  app.SearchSort
}

var searchUserSorts = []userSortOption{
	{"默认排序", app.SearchSortDefault},
	{"粉丝数由高到低", app.SearchSortSecond},
	{"粉丝数由低到高", app.SearchSortThird},
	{"等级由高到低", app.SearchSortFourth},
	{"等级由低到高", app.SearchSortFifth},
}

// searchUserIDPrefix 是用户行的身份前缀。mid 本身唯一且稳定，加前缀避免与 bvid 撞车。
const searchUserIDPrefix = "u:"

// searchUserItemType 是用户行那一项在 `app.Item.Type` 上的值。
const searchUserItemType = app.ItemTypeUser

// searchState 是搜索页记得的全部东西，一个窗口一份。
type searchState struct {
	creators creatorPreview
	// tab 是当前选中的 Tab（searchTabAll / searchTabSong / searchTabVideo / searchTabUser / searchTabLocal）。
	tab int
	// tabInit 标记是否已完成首次默认 Tab 初始化（未显式预选时首次落到「综合」）。
	tabInit bool
	// tabKeyword 是当前 Tab 选择对应的搜索词。换词时回到「综合」。
	tabKeyword string

	// sortOpen 是排序下拉此刻是不是展开的（一次只会展开一个）。
	sortOpen bool

	// sorts 是三个网络列表各自的排序下标。
	sorts [searchNetworkTabCount]int

	// lists 是三个网络列表（歌曲 / 视频 / UP 主）。
	lists [searchNetworkTabCount]searchTab

	// scroll 由网络结果列表共享；行状态各自独立，切 Tab 时保留视口锚点。
	scroll ui.ScrollState
	// localScroll 是「本地与收藏」独立滚动位置。
	localScroll ui.ScrollState

	// fetch 拉一页。测试可以替换这一层，生产实现调用应用搜索边界。
	fetch func(tab int, ctx context.Context, page int) (list.Page, error)
}

// searchTab 是一个网络 Tab 的分页列表与已加载副本。
type searchTab struct {
	list *list.PagedList

	kw            string
	pendingScroll float32
	restoreScroll bool

	mu        sync.Mutex
	gen       uint64
	query     searchQuerySpec
	loaded    []list.Music
	total     int
	announced bool
}

// searchQuerySpec 是一次查询的两样东西：词和排序。
type searchQuerySpec struct {
	keyword string
	sort    int
}

// init 把三个网络分页列表建起来。Shell.New 调它。
func (st *searchState) init(s *Shell) {
	st.tab = searchTabAll
	st.fetch = s.fetchSearchTab
	for i := range st.lists {
		st.lists[i].list = list.NewPaged(s.images, s.searchActions(i), s.searchFetcher(i))
		st.lists[i].list.SetScroll(&st.scroll)
		if i == searchTabUser {
			st.lists[i].list.SetEmptyView(searchUserSkeleton)
		} else {
			st.lists[i].list.SetEmptyView(loadingCell("正在加载…"))
		}
		st.lists[i].list.SetColumns(searchColumns(i, s))
	}
}

func searchUserSkeleton(c *ui.Context) {
	ui.Column(c).FillWidth().Label("正在加载用户…").Children(func() {
		for row := 0; row < 4; row++ {
			ui.Row(c).FillWidth().Gap(space.Px16).Padding(space.None, space.None, space.Px16, space.None).
				Children(func() {
					for col := 0; col < 2; col++ {
						ui.Row(c).Grow(1).MinWidth(0).Padding(space.Px16).Gap(space.Px16).
							AlignItems(ui.Center).Radius(tok.R12).Border(1, tok.Of(c.Theme()).Line).Children(func() {
							skeleton.Block(c, fmt.Sprintf("search:user:sk:%d:%d:avatar", row, col), 56, 56, 28).
								Label(fmt.Sprintf("搜索用户占位:%d:%d:头像", row, col))
							ui.Column(c).Grow(1).MinWidth(0).Gap(space.Px6).Children(func() {
								skeleton.Block(c, fmt.Sprintf("search:user:sk:%d:%d:name", row, col), 120, 14, 4)
								skeleton.Block(c, fmt.Sprintf("search:user:sk:%d:%d:sign", row, col), 170, 12, 4)
								skeleton.Block(c, fmt.Sprintf("search:user:sk:%d:%d:meta", row, col), 100, 12, 4)
							})
						})
					}
				})
		}
	})
}

// searchFetcher 交给分页列表：转手问 `searchState.fetch`，便于测试替换。
func (s *Shell) searchFetcher(tab int) list.Fetcher {
	return func(ctx context.Context, page int) (list.Page, error) {
		return s.search.fetch(tab, ctx, page)
	}
}

// fetchSearchTab 是搜索页唯一的应用层入口。UI 不知道 B 站请求、响应或错误编码。
func (s *Shell) fetchSearchTab(tab int, ctx context.Context, page int) (list.Page, error) {
	t := &s.search.lists[tab]
	t.mu.Lock()
	q, gen := t.query, t.gen
	t.mu.Unlock()

	if tab == searchTabUser && page == 1 && q.sort == int(app.SearchSortDefault) {
		if preview, ok := s.search.creators.takePage(q.keyword); ok {
			return t.applyPage(gen, packUserPairs(searchItemsOf(preview.Items)), preview.Total, preview.HasMore), nil
		}
	}

	pg, err := s.app.SearchOf().Page(ctx, app.SearchQuery{
		Tab:     app.SearchTab(tab),
		Keyword: q.keyword,
		Sort:    app.SearchSort(q.sort),
		Page:    page,
	})
	if err != nil {
		return list.Page{}, err
	}
	songs := searchItemsOf(pg.Items)
	if tab == searchTabUser {
		songs = packUserPairs(songs)
	}
	return t.applyPage(gen, songs, pg.Total, pg.HasMore), nil
}

// applyPage 把一页行记进「已经拿到手的全部行」，代次对不上就只回给列表、不记账。
func (t *searchTab) applyPage(gen uint64, songs []list.Music, total int, hasMore bool) list.Page {
	t.mu.Lock()
	if gen == t.gen {
		t.loaded = append(t.loaded, songs...)
		t.total = total
	}
	t.mu.Unlock()
	return list.Page{Songs: songs, HasMore: hasMore}
}

func (t *searchTab) current(q searchQuerySpec, scroll *ui.ScrollState) {
	key := searchSpecKey(q)
	if t.kw == key {
		return
	}
	firstVisit := t.kw == ""
	offset := scroll.Y
	t.pendingScroll, t.restoreScroll = offset, firstVisit && offset > 0
	t.kw = key
	t.mu.Lock()
	t.gen++
	t.query, t.loaded = q, nil
	t.total = 0
	t.announced = false
	t.mu.Unlock()
	if firstVisit {
		t.list.ReloadKeepingScroll()
	} else {
		t.list.Reload()
	}
}

func (t *searchTab) searchTotal() int {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.total
}

func (t *searchTab) snapshot() []list.Music {
	t.mu.Lock()
	defer t.mu.Unlock()
	return append([]list.Music(nil), t.loaded...)
}

func searchSpecKey(q searchQuerySpec) string {
	return q.keyword + "\x00" + strconv.Itoa(q.sort)
}

func searchItemsOf(items []app.SearchItem) []list.Music {
	out := make([]list.Music, 0, len(items))
	for _, item := range items {
		out = append(out, list.Music{
			ID: item.ID, Title: item.Title, Cover: item.Cover, Owner: item.Owner,
			Duration: item.Duration, View: item.View, PubTime: item.PubTime, Item: item.Item,
			Fans: item.Fans, Level: item.Level,
		})
	}
	return out
}

// packUserPairs 把「用户」那一档的结果两个一组打包成行（两列卡片）。
func packUserPairs(users []list.Music) []list.Music {
	out := make([]list.Music, 0, (len(users)+1)/2)
	for i := 0; i < len(users); i += 2 {
		row := users[i]
		if i+1 < len(users) {
			second := users[i+1]
			row.Pair = &second
		}
		out = append(out, row)
	}
	return out
}

// searchUserMid 认出「这一项是用户，mid 是多少」。
func searchUserMid(item app.Item) (string, bool) {
	if item.Type != searchUserItemType || item.Bvid == "" {
		return "", false
	}
	return item.Bvid, true
}

// searchUserSpaceURL 是这个 UP 主在 B 站上的空间地址。
func searchUserSpaceURL(mid string) string {
	return "https://space.bilibili.com/" + mid
}

// searchActions 是这一 Tab 的列表会做的操作。
func (s *Shell) searchActions(tab int) list.Actions {
	if tab == searchTabUser {
		return s.searchUserActions()
	}
	return s.listActions()
}

// searchUserActions 是用户 Tab 的那一份操作。
func (s *Shell) searchUserActions() list.Actions {
	acts := list.Actions{
		Play: s.openSearchUser,
		PlayNow: func(app.Item) {
			s.addToast("UP 主不是歌，没有东西能立即播放；进他的空间听他的歌", notice.Warning)
		},
		Add: func([]app.Item) {
			s.addToast("UP 主不是歌，加不进队列；进他的空间听他的歌", notice.Warning)
		},
		PlayNext: func(app.Item) {
			s.addToast("UP 主不是歌，没有东西可排；进他的空间听他的歌", notice.Warning)
		},
		Open: func(item app.Item) {
			mid, ok := searchUserMid(item)
			if !ok {
				s.addToast("这一项不是一个 UP 主", notice.Warning)
				return
			}
			if err := mygo.Shell.OpenExternal(searchUserSpaceURL(mid)); err != nil {
				s.addToast("打不开："+err.Error(), notice.Danger)
			}
		},
		FavSelect: func(app.Item) {
			s.addToast("UP 主不是歌，没有东西可收藏；进他的空间收藏他的歌", notice.Warning)
		},
		Download: func(app.Item) {
			s.addToast("UP 主不是视频，没有东西可下载", notice.Warning)
		},
		Notify: s.addToast,
	}
	acts.Focus = s.registerContentFocus
	acts.FocusOut = s.focusSide
	return acts
}

// openSearchUser 跳到某个 UP 主的空间。
func (s *Shell) openSearchUser(items []app.Item) {
	if len(items) == 0 {
		return
	}
	mid, ok := searchUserMid(items[0])
	if !ok {
		return
	}
	s.navigate(userPathPrefix + mid)
}

// searchPlayAll 是「播放全部」：替换播放队列并从第一首起播。
func (s *Shell) searchPlayAll(t *searchTab) {
	s.playAllSongs(t.snapshot())
}

// ── 离线本地曲库与收藏夹匹配（零网络延迟） ────────────────────────────────────

// matchSearchLocal 在已挂载的本地曲库中按标题、文件名与目录名进行不区分大小写的离线检索。
func (s *Shell) matchSearchLocal(keyword string) []localmusic.Track {
	if !s.app.LocalMusicMounted() {
		return nil
	}
	tracks := s.app.LocalMusicState().Tracks
	if len(tracks) == 0 {
		return nil
	}
	ql := strings.ToLower(strings.TrimSpace(keyword))
	if ql == "" {
		return tracks
	}
	out := make([]localmusic.Track, 0, min(len(tracks), 16))
	for _, tr := range tracks {
		if strings.Contains(strings.ToLower(tr.Title), ql) ||
			strings.Contains(strings.ToLower(filepath.Base(tr.Path)), ql) ||
			(tr.Root != "" && strings.Contains(strings.ToLower(filepath.Base(tr.Root)), ql)) {
			out = append(out, tr)
		}
	}
	return out
}

// matchSearchFavorites 在用户侧栏收藏夹与合集中进行离线关键词检索（遵守隐藏菜单设置）。
func (s *Shell) matchSearchFavorites(keyword string) []homeFolder {
	created := s.app.SideFavorites(app.FavoritesCreated)
	collected := s.app.SideFavorites(app.FavoritesCollected)
	if len(created) == 0 && len(collected) == 0 {
		return nil
	}
	hidden := hiddenMenuKeys(s.app.HiddenMenuKeySet())
	ql := strings.ToLower(strings.TrimSpace(keyword))
	var out []homeFolder
	seen := make(map[int64]bool)
	scan := func(g app.FavoriteGroup, list []app.Favorite) {
		for _, f := range visibleFavorites(list, hidden) {
			if seen[f.ID] {
				continue
			}
			if ql == "" || strings.Contains(strings.ToLower(f.Title), ql) {
				seen[f.ID] = true
				out = append(out, homeFolder{g: g, f: f})
			}
		}
	}
	scan(app.FavoritesCreated, created)
	scan(app.FavoritesCollected, collected)
	return out
}

// searchLocalTitle 返回本地曲目可读标题（缺标题时取去掉后缀的文件名）。
func searchLocalTitle(tr localmusic.Track) string {
	if tr.Title != "" {
		return tr.Title
	}
	base := filepath.Base(tr.Path)
	return strings.TrimSuffix(base, filepath.Ext(base))
}

// searchLocalExt 返回大写格式标签（如 "FLAC" / "WAV" / "MP3"）。
func searchLocalExt(tr localmusic.Track) string {
	if tr.Format != "" {
		return strings.ToUpper(strings.TrimPrefix(tr.Format, "."))
	}
	return strings.ToUpper(strings.TrimPrefix(filepath.Ext(tr.Path), "."))
}

// searchLocalItem 将本地曲目转换成可播放的 app.Item。
func searchLocalItem(tr localmusic.Track) app.Item {
	item := app.LocalItem(tr.Path)
	item.Title = searchLocalTitle(tr)
	if tr.Root != "" {
		item.Artist = filepath.Base(tr.Root)
	}
	return item
}

// searchLocalMusic 将本地曲目转换成 list.Music（供播放全部与最佳匹配复用）。
func searchLocalMusic(tr localmusic.Track) list.Music {
	folder := "本地音乐"
	if tr.Root != "" {
		folder = filepath.Base(tr.Root)
	}
	return list.Music{
		ID:       "local:" + tr.ID,
		Title:    searchLocalTitle(tr),
		Owner:    folder,
		Duration: tr.Duration,
		Item:     searchLocalItem(tr),
	}
}
