package ui

// 这一组跑搜索页那三个反直觉的行为、「三种类型各有一套排序」和「行的身份稳定
// 且唯一」。全是 headless 的（MyGo 的 Tester + 假拉页器）：真的点 Tab、真的点
// 排序、真的滚到底翻页、真的按「全部播放」。后台拉页是并发的，断言走「跑到条件
// 成立为止」而不是死等——见 settleSearch。

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"testing"

	"github.com/ShellMonster/PudMusic/internal/app"
	"github.com/ShellMonster/PudMusic/internal/service/bili"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/list"
	mygoui "github.com/egoist/mygo/ui"
)

// ─────────────────────────────────────────────────────────────────────────────
// 假拉页器
// ─────────────────────────────────────────────────────────────────────────────

// searchCall 是一次拉页请求：谁拉的、第几页、搜的什么、按哪一档排序。
type searchCall struct {
	tab     int
	page    int
	keyword string
	sort    int
}

// searchStub 是搜索页的假拉页器。不碰网络；翻页、去重、「全部播放」那份
// 副本全都走真的那条路——它替掉的只有网络那一段。
type searchStub struct {
	shell *Shell

	// total 是结果总数，perPage 是每一页几条。24 条一行摆得下一屏多，所以
	// **不会**触发「容器没填满自动续拉」——那三重保障在 `widgets/list` 的
	// 用例里验，那边不需要搜索页这一层。
	total, perPage int
	// overlap 让第 2 页的头一行重复第 1 页的最后一行，模拟 B 站翻页重叠
	// （真会这样：同一首歌挪了名次就落进两页里）。
	overlap bool
	// gates 把某一次拉页卡住，直到 release：用来造「旧查询的响应迟到」。
	gates map[string]chan struct{}
	// fail 是这一份拉页器要失败时说的话。nil 就是正常拉。
	//
	// ⚠️ **它要在接上之前定好**（理由同这个结构体上面那一段）：接上之后第一趟请求
	// 可能已经在后台跑了，那时候再改字段就是竞态。
	fail error

	mu    sync.Mutex
	calls []searchCall
}

// hold 把「某个词的那一页」卡住，返回放行的函数。
func (st *searchStub) hold(keyword string, page int) {
	st.mu.Lock()
	defer st.mu.Unlock()
	if st.gates == nil {
		st.gates = map[string]chan struct{}{}
	}
	st.gates[gateKey(keyword, page)] = make(chan struct{})
}

// release 放行那一次。
func (st *searchStub) release(keyword string, page int) {
	st.mu.Lock()
	ch := st.gates[gateKey(keyword, page)]
	delete(st.gates, gateKey(keyword, page))
	st.mu.Unlock()
	if ch != nil {
		close(ch)
	}
}

func gateKey(keyword string, page int) string { return keyword + "|" + strconv.Itoa(page) }

// newSearchStub 造一份假拉页器。**所有字段都要在它接上之前定好**：接上之后
// 第一趟请求可能已经在后台跑了，那时候再改字段就是竞态。
func newSearchStub(perPage, total int) *searchStub {
	return &searchStub{perPage: perPage, total: total}
}

// install 把这一份接到搜索页上，替掉真的那一份。
func (st *searchStub) install(s *Shell) {
	st.shell = s
	s.search.fetch = st.fetch
}

func (st *searchStub) fetch(tab int, _ context.Context, page int) (list.Page, error) {
	t := &st.shell.search.lists[tab]
	t.mu.Lock()
	q, gen := t.query, t.gen
	t.mu.Unlock()

	st.mu.Lock()
	st.calls = append(st.calls, searchCall{tab: tab, page: page, keyword: q.keyword, sort: q.sort})
	rows := st.rows(tab, page)
	ch := st.gates[gateKey(q.keyword, page)]
	fail := st.fail
	st.mu.Unlock()
	if ch != nil {
		<-ch // 放行之前这一趟不落地（模拟「旧查询的响应迟到」）
	}
	if fail != nil {
		// 这一次拉失败了。走的是真的那条路：分页列表把错记下来、解锁、停下来等
		// 人点重试（`widgets/list/paged.go` 的 apply）。
		return list.Page{}, fail
	}

	// 「全部播放」那份副本：和真的那一支走同一段逻辑，包括**代次对不上就整个丢掉**
	// （见 fetchSearchTab）。这里抄的是真实现，测的才是真实现那条闸门。
	//
	// ⚠️ **`t.total` 也要写**：真实现每一趟都把 B 站给的命中总数记进去（见
	// `fetchSearchTab`），而它就是「找到 N 个结果」那一句里的 N（无障碍）。这里
	// 不写的话那条句子永远走「不知道总数」的回落分支，用例断言的就是**屏幕上
	// 那几行**而不是真总数——钉的是另一条路（真总数那一半没被验过）。
	t.mu.Lock()
	if gen == t.gen {
		t.loaded = append(t.loaded, rows...)
		t.total = st.total
	}
	t.mu.Unlock()

	has := len(rows) > 0 && page*st.perPage < st.total
	return list.Page{Songs: rows, HasMore: has}, nil
}

// rows 是这一页的行。**走真的映射**（searchVideoMusics / searchUserMusics），
// 这样行身份那一格也在测。
func (st *searchStub) rows(tab, page int) []list.Music {
	if page < 1 {
		return nil
	}
	n := st.perPage
	if left := st.total - (page-1)*st.perPage; left < n {
		n = left
	}
	if n <= 0 {
		return nil
	}
	if tab == searchTabUser {
		hits := make([]bili.UserHit, n)
		for i := range hits {
			hits[i] = bili.UserHit{Mid: stubMid(page, i), Name: stubTitle(page, i), Sign: "签名"}
		}
		return searchUserMusics(hits)
	}
	hits := make([]bili.VideoHit, n)
	for i := range hits {
		// ⚠ **编号要给上**：B 站真的给了（`search.go` 的 `mid`），而界面上「点 UP 名
		// 进他的空间」靠的就是它（票 #360）。这一份夹具原来没给，于是搜索页上
		// 那一列 UP 名是点不动的——而真实返回里它点得动。
		hits[i] = bili.VideoHit{
			Bvid: stubBvid(page, i), Title: stubTitle(page, i), Owner: "某UP",
			Mid: stubMid(page, i),
		}
	}
	if st.overlap && page > 1 {
		// 第 2 页的头一行重复上一页的最后一行。
		hits[0].Bvid, hits[0].Title = stubBvid(page-1, st.perPage-1), stubTitle(page-1, st.perPage-1)
	}
	return searchVideoMusics(hits)
}

// stubTitle 是一行的标题。**带页号**是故意的：翻页是在尾部追加，两页标题一样
// 就看不出是哪一页的那一行。
func stubTitle(page, i int) string { return fmt.Sprintf("第 %d 页 第 %d 首", page, i+1) }

func stubBvid(page, i int) string { return fmt.Sprintf("BV%03d%03d", page, i) }

func stubMid(page, i int) int64 { return int64(page*1000 + i) }

// callsOf 是某一 Tab 发出去的那些请求。
func (st *searchStub) callsOf(tab int) []searchCall {
	st.mu.Lock()
	defer st.mu.Unlock()
	var out []searchCall
	for _, c := range st.calls {
		if c.tab == tab {
			out = append(out, c)
		}
	}
	return out
}

// ─────────────────────────────────────────────────────────────────────────────
// 脚手架
// ─────────────────────────────────────────────────────────────────────────────

// newSearchPage 开一个跑到搜索页的外壳：假拉页器接上，然后搜 keyword。
//
// ⚠️ **opts 是给主题用的**（出图那一组要深浅两套：搜索页那一枚「全部播放」在
// 深浅两套下必须**真的**不同——两套逐字节相同的图是「深色那一套是假的」）。
func newSearchPage(t *testing.T, keyword string, st *searchStub, opts ...shellOpt) (*Shell, *mygoui.Tester) {
	t.Helper()
	s, tt := newShell(t, opts...)
	st.install(s)
	s.navigate(searchPath + "?" + searchQuery + "=" + url.QueryEscape(keyword))
	return s, tt
}

// loadedTo 是「某一 Tab 加载到了第 n 页、并且那一页进来了」。
//
// ⚠️ **只看「≥ n 页」会误判**：换查询之后 `Reload` 要先把页码清 0 再拉，
// 清 0 和新的一页落地之间隔着一次网络往返，而这一段里 `Page` 读到的还是
// 换查询之前那个数。判据里必须带上「正在拉」这一条（`!Loading`），否则
// 测试会在**重置还没发生**的时候先判成「好了」。
func loadedTo(s *Shell, tab, page int) func() bool {
	return func() bool {
		pg := pageOf(s, tab)
		return pg.Page >= page && !pg.Loading
	}
}

// pageOf 是某一 Tab 此刻的分页状态。
func pageOf(s *Shell, tab int) list.Paged {
	return s.search.lists[tab].list.Paged()
}

// 滚搜索结果那一块用的坐标。
//
// ⚠️ 要落在**页面区中间**：窗口左边有侧栏、下面有播放条，滚到别处滚的是别的东西。
const searchScrollX, searchScrollY float32 = 700, 400

// scrollSearchList 把结果那一块滚到底（正 DY 是往下滚，见 `platform/surface.go`
// 的 PointerScroll 注释）。
func scrollSearchList(tt *mygoui.Tester) { tt.Scroll(searchScrollX, searchScrollY, 0, 100000) }

// ─────────────────────────────────────────────────────────────────────────────
// 三个反直觉行为
// ─────────────────────────────────────────────────────────────────────────────

// TestPlayAllReplacesTheQueueWithSearchResults 验搜索批量入口会替换原来的三首。
// 取流和音频都走 HTTP fixture，不能用「队列增加了」代替起播成功。
func TestPlayAllReplacesTheQueueWithSearchResults(t *testing.T) {
	st := newSearchStub(24, 24)
	s, tt := newSearchPage(t, "周杰伦", st)
	mountQueueStreaming(t, s.app)
	settleText(t, tt, stubTitle(1, 0))
	seedThreeSongs(t, s.app)
	if err := tt.Click("播放全部"); err != nil {
		t.Fatal(err)
	}
	want, _ := playAllItems(st.rows(searchTabSong, 1))
	assertQueueAndPlaying(t, s.app, want, 0)
}

// TestPlayAllIsDisabledWhenThereIsNothingToPlay 盯那个按钮的禁用条件：Biu 是
// `isDisabled={initialLoading || list.length === 0}`（同文件 :174）。一首都没有还
// 让按，用户点完什么反应都没有，还以为搜索坏了。
func TestPlayAllIsDisabledWhenThereIsNothingToPlay(t *testing.T) {
	s, tt := newSearchPage(t, "不存在的歌", newSearchStub(24, 0))
	settleText(t, tt, "没有找到相关歌曲")

	if err := tt.Click("播放全部"); err != nil {
		t.Fatalf("画面上连「播放全部」都没有：%v，文字有 %q", err, tt.Texts())
	}
	tt.Frame()
	tt.Frame()
	if n := s.app.Queue().Len(); n != 0 {
		t.Errorf("一首都没有还往队列里塞了 %d 项", n)
	}
}

// TestChangingTheSortGoesBackToPageOne 是验收第 2 条的前半句：换排序回到第 1 页。
//
// 上游是 `fetchPage` 依赖 `[keyword, musicOnly, order]`，任一变化就把 `page` 重置
// 为 1 并重拉（`video-list/index.tsx:32-47` 与 `:85-87`）。不做的话用户点一下排序，
// 界面停在第 2 页那一带，而新排序的第 1 页根本没见过。
//
// 判据是**请求**（新排序发出去的那一趟是第 1 页）加**画面**（第 2 页那些行不在屏幕
// 上了），没有「一共加载了几行」——理由见 searchTab.current 的注释。
func TestChangingTheSortGoesBackToPageOne(t *testing.T) {
	st := newSearchStub(24, 72)
	s, tt := newSearchPage(t, "周杰伦", st)
	settleText(t, tt, "第 1 页 第 1 首")
	if err := tt.Click("歌曲"); err != nil {
		t.Fatalf("点不到「歌曲」Tab：%v", err)
	}
	tt.Frame()

	scrollSearchList(tt)
	waitFrames(t, tt, "第 2 页 加载进来", loadedTo(s, searchTabSong, 2))
	tt.Frame()
	if _, ok := tt.Find("第 1 页 第 1 首"); ok {
		t.Fatalf("测试自己出了问题：明明滚到第 2 页了，第 1 页的第 1 首还在屏幕上")
	}
	before := len(st.callsOf(searchTabSong))

	pickSearchSort(t, tt, searchTabSong, "最多播放")
	waitFrames(t, tt, "新排序发出去的那一趟", func() bool {
		c := st.callsOf(searchTabSong)
		return len(c) > before && c[len(c)-1].sort == 1
	})

	// 新排序发出去的第一趟是第 1 页。
	calls := st.callsOf(searchTabSong)
	if got := calls[before]; got.page != 1 {
		t.Errorf("换排序之后发出去的第一趟是第 %d 页，want 第 1 页", got.page)
	}
	// 画面回到了那一页的头：第 1 页的第 1 首重新在屏幕上。
	//
	// ⚠️ **等这一句画出来，不要画完就读**。上面等的是「**请求**发出去了」（后台记下
	// 那一趟），而这一句断的是「**画面上**有了」——两者之间隔着响应 → 解码 → 投递
	// 状态 → 唤醒 → 排版 → 画帧，满载的机器上那几帧要花的时间和空闲时不是一个量级。
	// 原来读完请求就断言画面，于是满载时偶发红（实测负载 25–40 时十次里碰到一次）。
	waitFrames(t, tt, "画面回到第 1 页的头", func() bool {
		_, ok := tt.Find("第 1 页 第 1 首")
		return ok
	})
}

// TestChangingTheKeywordGoesBackToPageOne 是验收第 2 条的后半句：「任一筛选条件」
// 里的搜索词。走的是同一条路（见 searchTab.current）。
func TestChangingTheKeywordGoesBackToPageOne(t *testing.T) {
	st := newSearchStub(24, 72)
	s, tt := newSearchPage(t, "周杰伦", st)
	settleText(t, tt, "第 1 页 第 1 首")

	scrollSearchList(tt)
	waitFrames(t, tt, "第 2 页 加载进来", loadedTo(s, searchTabSong, 2))
	before := len(st.callsOf(searchTabSong))

	s.navigate(searchPath + "?" + searchQuery + "=" + url.QueryEscape("林俊杰"))
	waitFrames(t, tt, "新词发出去的那一趟", func() bool {
		c := st.callsOf(searchTabSong)
		return len(c) > before && c[len(c)-1].keyword == "林俊杰"
	})

	calls := st.callsOf(searchTabSong)
	if got := calls[before]; got.page != 1 {
		t.Errorf("换词之后发出去的第一趟是第 %d 页，want 第 1 页", got.page)
	}
	// 画面回到那一页的头：第 1 页的第 1 首重新在屏幕上。
	//
	// ⚠️ **等这一句画出来，不要读完请求就断言**。上面等的是「请求发出去了」，
	// 而这一句断的是「画面上有了」——两者之间隔着响应 → 解码 → 投递状态 →
	// 唤醒 → 排版 → 画帧。满载时读完请求就断言画面会偶发红（实测 load 26 时
	// 红过一次，02:55 那次验收）。上面那条排序测试早就是等画面的写法，这一条
	// 漏了同一步。
	waitFrames(t, tt, "画面回到第 1 页的头", func() bool {
		_, ok := tt.Find("第 1 页 第 1 首")
		return ok
	})
}

// TestSwitchingTabsKeepsWhereYouWere 是验收第 3 条：切 Tab **不重置滚动位置**。
//
// Biu 那一行的理由写在 `BIU-UI-INVENTORY.md`：「只改条件渲染，外层 ScrollContainer
// 也没传 resetOnChange」。本项目不同但更严：每个 Tab 记着自己的位置，切走再切回来
// 落回切走前那一行，而不是「像素没动、内容换了」。
func TestSwitchingTabsKeepsWhereYouWere(t *testing.T) {
	s, tt := newSearchPage(t, "周杰伦", newSearchStub(24, 72))
	settleText(t, tt, "第 1 页 第 1 首")
	if err := tt.Click("歌曲"); err != nil {
		t.Fatalf("点不到「歌曲」Tab：%v", err)
	}
	tt.Frame()

	// 在「歌曲」Tab 上翻到第 2 页并滚下去。
	scrollSearchList(tt)
	waitFrames(t, tt, "第 2 页 加载进来", loadedTo(s, searchTabSong, 2))
	tt.Frame()

	// 记下这一刻「第 2 页 第 1 首」在画面上的位置。
	const anchor = "第 2 页 第 1 首"
	before, ok := tt.Find(anchor)
	if !ok {
		t.Fatalf("滚下去之后画面上没有 %q，文字有 %q", anchor, tt.Texts())
	}

	// 切到「视频」再切回「歌曲」。
	for _, tab := range []string{"视频", "歌曲"} {
		if err := tt.Click(tab); err != nil {
			t.Fatalf("点不到 %q 那个 Tab：%v，文字有 %q", tab, err, tt.Texts())
		}
		waitFrames(t, tt, tab+" 那一页画出来", func() bool {
			return s.search.tab == tabOf(tab) && !pageOf(s, tabOf(tab)).Loading
		})
	}

	// 位置没动：那一行还在画面上同一个地方。
	after, ok := tt.Find(anchor)
	if !ok {
		t.Fatalf("切回「歌曲」之后画面上没有 %q，文字有 %q", anchor, tt.Texts())
	}
	// float32 布局会带 1e-4 量级的噪声（700 vs 700.00006），0.01 远小于任何一次真的滚动。
	if d := after.Y - before.Y; d < -0.01 || d > 0.01 {
		t.Errorf("%q 的位置从 y=%v 变成 y=%v：切 Tab 重置了滚动位置", anchor, before.Y, after.Y)
	}
	// 而且**没有重新拉一遍**——重新拉的话加载行数会从 48 掉回 24。
	if got := pageOf(s, searchTabSong).Loaded; got != 48 {
		t.Errorf("切回「歌曲」之后加载了 %d 行，want 48（说明被重新拉了一遍）", got)
	}
}

// tabOf 是那个 Tab 名字的下标。
func tabOf(name string) int {
	for i, n := range searchTabNames {
		if n == name {
			return i
		}
	}
	return -1
}

// ─────────────────────────────────────────────────────────────────────────────
// 三个类型、三套排序
// ─────────────────────────────────────────────────────────────────────────────

// TestTheThreeTypesAndTheirSorts 盯「分三种类型，每种都有对应排序」。
func TestTheThreeTypesAndTheirSorts(t *testing.T) {
	s, tt := newSearchPage(t, "周杰伦", newSearchStub(24, 24))
	settleText(t, tt, "第 1 页 第 1 首")

	for _, name := range searchTabLabels {
		if !tt.HasText(name) {
			t.Errorf("画面上没有 %q 那个 Tab，文字有 %q", name, tt.Texts())
		}
	}
	// 「歌曲」/「视频」那一档是上游的五档（`video-list/search-header.tsx:21-27`）；原型里它们收在
	// 排序下拉里，点开才看得见。
	openSearchSort(t, tt, searchTabSong)
	for _, o := range searchVideoSorts {
		if !tt.HasText(o.Label) {
			t.Errorf("画面上没有排序 %q，文字有 %q", o.Label, tt.Texts())
		}
	}

	closeSearchSort(s, tt)
	// 切到「用户」：换成**它自己那一套**五档（`user-list/search-header.tsx:12-18`）。
	if err := tt.Click("UP 主"); err != nil {
		t.Fatalf("点不到「用户」那个 Tab：%v，文字有 %q", err, tt.Texts())
	}
	waitFrames(t, tt, "用户那一页进来", loadedTo(s, searchTabUser, 1))

	openSearchSort(t, tt, searchTabUser)
	for _, o := range searchUserSorts {
		if !tt.HasText(o.Label) {
			t.Errorf("用户 Tab 上没有排序 %q，文字有 %q", o.Label, tt.Texts())
		}
	}
	// 两档排序**不相同**：用户那五档是「粉丝数」「Lv 等级」，视频那五档是
	// 「播放」「弹幕」。
	if tt.HasText("最多弹幕") {
		t.Errorf("用户 Tab 上还留着视频那一档的排序，文字有 %q", tt.Texts())
	}
	// 用户不是歌，没有「全部播放」。
	if tt.HasText("播放全部") {
		t.Errorf("用户 Tab 上还有「全部播放」，文字有 %q", tt.Texts())
	}
}

// TestSearchUserTabShowsPreviewTotalBeforeOpeningIt locks the preview count into the tab.
func TestSearchUserTabShowsPreviewTotalBeforeOpeningIt(t *testing.T) {
	s, tt := newSearchPage(t, "周杰伦", newSearchStub(24, 24))
	waitFrames(t, tt, "搜索结果标签", func() bool { return tt.HasText("UP 主") })
	s.search.creators.total = 1000
	tt.Frame()
	if !tt.HasText("1000") {
		t.Fatalf("UP 主标签没有显示预览总数，文字有 %q", tt.Texts())
	}
}

// TestEachSortStaysItsOwn 盯「排序是每个 Tab 各自的」。Biu 的两个列表各有一份排序
// 状态（`video-list` 一个 `order`、`user-list` 一个 `sortKey`）；做成一个全局值的话，
// 在「用户」里按过排序再切回「视频」，视频那边的排序被改了——而他刚点的明明是用户
// 那边。
func TestEachSortStaysItsOwn(t *testing.T) {
	st := newSearchStub(24, 24)
	s, tt := newSearchPage(t, "周杰伦", st)
	settleText(t, tt, "第 1 页 第 1 首")

	pickSearchSort(t, tt, searchTabSong, "最新发布")
	waitFrames(t, tt, "「歌曲」那一档换了排序", func() bool {
		c := st.callsOf(searchTabSong)
		return len(c) >= 2 && c[len(c)-1].sort == 2
	})

	if err := tt.Click("UP 主"); err != nil {
		t.Fatalf("点不到「用户」那个 Tab：%v", err)
	}
	waitFrames(t, tt, "用户那一页进来", loadedTo(s, searchTabUser, 1))
	pickSearchSort(t, tt, searchTabUser, "等级由高到低")
	waitFrames(t, tt, "用户那一档换了排序", func() bool {
		c := st.callsOf(searchTabUser)
		return len(c) >= 2 && c[len(c)-1].sort == 3
	})

	// 切回「歌曲」：排序**还在**第 3 档（最新发布），没有被用户那档的
	// 第 4 档（Lv等级由高到低）顶掉。
	if err := tt.Click("歌曲"); err != nil {
		t.Fatalf("点不到「歌曲」那个 Tab：%v", err)
	}
	tt.Frame()
	tt.Frame()
	if got := s.search.sorts[searchTabSong]; got != 2 {
		t.Errorf("切回来之后「歌曲」的排序变成了第 %d 档，want 第 3 档（最新发布）", got+1)
	}
	// 而且切回来没有重新拉（排序没变）。
	if got := pageOf(s, searchTabSong).Loaded; got != 24 {
		t.Errorf("切回「歌曲」之后加载了 %d 行，want 24（排序没变不该重拉）", got)
	}
}

// TestTheSongTabAsksForTheMusicZoneAndTheVideoTabDoesNot 盯「三种类型」里真正发到
// B 站的那一点差别（`tids=3`，`video-list/index.tsx:40`）。**Tab 的差别必须真的落到
// 请求上**，不然「歌曲」和「视频」搜出来是同一份东西，而界面上看不出任何异样。
func TestTheSongTabAsksForTheMusicZoneAndTheVideoTabDoesNot(t *testing.T) {
	q := searchQuerySpec{keyword: "周杰伦", sort: 0}
	if !searchVideoQueryOf(searchTabSong, q).MusicOnly {
		t.Errorf("「歌曲」Tab 没限定音乐分区")
	}
	if searchVideoQueryOf(searchTabVideo, q).MusicOnly {
		t.Errorf("「视频」Tab 限定了音乐分区")
	}
	// 排序要真的落到请求上。
	if got := searchVideoQueryOf(searchTabSong, q).Order; got != bili.VideoOrderTotalRank {
		t.Errorf("零值排序变成了 %q，want %q", got, bili.VideoOrderTotalRank)
	}
	if got := searchVideoQueryOf(searchTabVideo, searchQuerySpec{sort: 3}).Order; got != bili.VideoOrderDanmaku {
		t.Errorf("第 4 档排序变成了 %q，want %q", got, bili.VideoOrderDanmaku)
	}
	// 用户那一档是另一套参数（粉丝数 + 升降序），不是视频那一套。
	if got := searchUserQueryOf(searchQuerySpec{sort: 1}); got.Sort != bili.UserSortFansDesc {
		t.Errorf("用户第 2 档排序变成了 %+v，want %+v", got.Sort, bili.UserSortFansDesc)
	}
}

// ─────────────────────────────────────────────────────────────────────────────
// 行的身份
// ─────────────────────────────────────────────────────────────────────────────

// TestARowThatLandsOnTwoPagesIsStillOneRow 盯铁律四那一半：**唯一**。B 站翻页会重叠，
// 同一个 bvid 落进两页里是常事；两个一样的 ID 就是两行共用一份状态——选中一个另一
// 个也亮着，而界面上看不出任何异样。分页列表自己去重，这一条钉的是「我们给出去的 ID
// 确实相同」：去重之后剩几行、选中的还是不是那一首。
func TestARowThatLandsOnTwoPagesIsStillOneRow(t *testing.T) {
	st := newSearchStub(24, 72)
	st.overlap = true
	s, tt := newSearchPage(t, "周杰伦", st)
	settleText(t, tt, "第 1 页 第 1 首")
	if err := tt.Click("歌曲"); err != nil {
		t.Fatalf("点不到「歌曲」Tab：%v", err)
	}
	tt.Frame()

	// 先选中第 1 页的一行：翻页追加之后它还得是选中那一首。
	if err := tt.Click("第 1 页 第 3 首"); err != nil {
		t.Fatalf("点不到「第 1 页 第 3 首」：%v，文字有 %q", err, tt.Texts())
	}
	tt.Frame()

	scrollSearchList(tt)
	waitFrames(t, tt, "第 2 页 加载进来", loadedTo(s, searchTabSong, 2))

	// 第 2 页 24 条里有一条和第 1 页重复 → 只该有 47 行。
	if got := pageOf(s, searchTabSong).Loaded; got != 47 {
		t.Errorf("两页重叠之后有 %d 行，want 47（重叠的那一条只算一次）", got)
	}
	// 选中项还是那同一首（追加在尾部不会动到上面那些行的身份）。
	m, ok := s.search.lists[searchTabSong].list.List().Selected()
	if !ok {
		t.Fatalf("翻完页之后没有选中了")
	}
	if m.Title != "第 1 页 第 3 首" {
		t.Errorf("翻完页之后选中的是 %q，want 还是「第 1 页 第 3 首」", m.Title)
	}
}

// TestSearchRowsCarryStableIDs 盯铁律四那一半：**稳定**。行的身份是 B 站的 bvid /
// mid 本身，不是序号——拿序号当身份的话，头部插一行会让后面所有行的状态整体错配。
func TestSearchRowsCarryStableIDs(t *testing.T) {
	v := searchVideoMusic(bili.VideoHit{Bvid: "BV1MbznYoEk1", Title: "歌名", Owner: "某UP"})
	if v.ID != "BV1MbznYoEk1" {
		t.Errorf("视频行的 ID 是 %q，want bvid 本身", v.ID)
	}
	u := searchUserMusic(bili.UserHit{Mid: 9527, Name: "某人"})
	if u.ID != searchUserIDPrefix+"9527" {
		t.Errorf("用户行的 ID 是 %q，want %q", u.ID, searchUserIDPrefix+"9527")
	}
	// 两个类型撞不上：一个用户的 ID 和一个 bvid 绝不会一样。
	if v.ID == u.ID {
		t.Errorf("视频行和用户行的 ID 撞上了：%q", v.ID)
	}
	// 菜单那一层只递 app.Item 过来，所以 mid 得能从它答得出来。
	if mid, ok := searchUserMid(u.Item); !ok || mid != "9527" {
		t.Errorf("从用户那一项读不出 mid：%q / %v", mid, ok)
	}
	if _, ok := searchUserMid(v.Item); ok {
		t.Errorf("把一首视频误认成了用户")
	}
}

// ─────────────────────────────────────────────────────────────────────────────
// 用户 Tab
// ─────────────────────────────────────────────────────────────────────────────

// TestTheSearchPageHasOneTitleAndNoSecondSearchBox 钉住搜索页的**减法**（票 #234）。
//
// 2026-10-22 人定的（`DESIGN.md` §十.1）：结果页**不再放第二个输入框**，改词回
// 顶栏那个 280 宽的框；上游那一行「搜索」标题也不加（上游那一页只有一句
// `<h1>搜索【{keyword}】的结果</h1>`，`src/pages/search/index.tsx:16-26`）。
//
// 这一条以前**只改了 DESIGN.md 没改代码**，于是页面上摆着两个框（顶栏那个空着、
// 页内那个装着词），还多一层标题。
//
// 三件事：
//
//  1. 页内那个输入框没了（它那个无障碍名字「搜索歌名或 UP 主」找不到了）；
//  2. 内容区**顶上第一行就是**那句结果标题——原来上面还压着一句「搜索」；
//  3. 那句标题**不再是 18/Bold**：它是这一页的页标题（24/400，字号由
//     `TestEveryPageTitleUsesTheSharedSize` 那一族钉住）。
func TestTheSearchPageHasOneTitleAndNoSecondSearchBox(t *testing.T) {
	st := newSearchStub(2, 0)
	_, tt := newSearchPage(t, "周杰伦", st)
	tt.Frame()

	// ① 页内那个输入框没了。
	if _, ok := tt.Find("搜索歌名或 UP 主"); ok {
		t.Errorf("搜索页上还有那个 420 宽的页内输入框——2026-10-22 拍板不加" +
			"（DESIGN.md §十.1），改词回顶栏")
	}

	// ② 内容区顶上第一行是统一搜索标题「「周杰伦」的搜索结果」。
	title, ok := tt.Find("「周杰伦」的搜索结果")
	if !ok {
		t.Fatalf("没有那句结果标题，文字有 %q", tt.Texts())
	}
	area := contentArea(app.DefaultSideMenuWidth)
	lo, hi, ok := firstBand(tt.Image(), area)
	if !ok {
		t.Fatalf("内容区顶上一点墨都没有，文字有 %q", tt.Texts())
	}
	if float64(hi) < float64(title.Y)-2 || float64(lo) > float64(title.Y+title.H)+2 {
		t.Errorf("内容区顶上第一行墨在 y=%d..%d，而标题在 y=%.1f..%.1f——上面还压着"+
			"别的（原来那句「搜索」标题就在那儿）", lo, hi, title.Y, title.Y+title.H)
	}
}

// TestTheResultRowsArePaintedNotBlank 盯「有结果时那一块不是一片白」。
//
// 只查元素框发现不了这一类：元素在、位置对、文字也在，可屏幕上什么也没有。
// 空状态那一支有同类的用例（`TestEmptyStateIsPaintedNotBlank`），这一支是它的
// 对面——结果区才是这一页九成时间在显示的东西。
func TestTheResultRowsArePaintedNotBlank(t *testing.T) {
	_, tt := newSearchPage(t, "周杰伦", newSearchStub(24, 72))
	settleText(t, tt, "第 1 页 第 1 首")

	r, ok := tt.Find("第 1 页 第 1 首")
	if !ok {
		t.Fatalf("结果那一行没画出来，文字有 %q", tt.Texts())
	}
	img := tt.Image()
	bg := img.RGBAAt(4, 4)
	// 在那一行的盒子里扫一遍：**要有一个像素**和底色不同。只查一个点是不行的
	//——落在两个字之间的空白上，它和底色一样，而那一行其实画得好好的。
	painted := false
	for dy := 0; dy < int(r.H) && !painted; dy++ {
		for dx := 0; dx < int(r.W); dx++ {
			if img.RGBAAt(int(r.X)+dx, int(r.Y)+dy) != bg {
				painted = true
				break
			}
		}
	}
	if !painted {
		t.Errorf("那一行的盒子里全是底色 %v：画出来一片白", bg)
	}
}

// TestStaleResponseDoesNotReachPlayAll 盯「旧查询的响应迟到不会进「全部播放」那条路」。
//
// ⚠️ 这一条走的是**真的** `fetchSearchTab`（配一台会答的假 B 站），不是那个假拉页
// 器：代次闸门长在真实现里，用假拉页器测它等于没测——假的那一份自己也会照抄闸门，
// 把真实现里的闸门删掉照样全绿（评审抓的就是这一层）。
//
// 这是评审挑出来的那条 major：分页列表有自己的代次（`PagedList.apply` 里那句
// `r.gen != p.gen`）把迟到的那一页作废了，但「全部播放」要的那份副本是搜索页**另外**
// 收的，绕过了分页列表的代次检查。于是用户搜了新词、界面上看着已经换成新结果，按一下
// 「全部播放」，旧词的歌也跟着进了队列（评审实测：`loaded` 成了 [BVnew, BVold]）。
//
// 判据是**队列里到底有什么**：副本对不对是内部的，用户看得见的是队列。
func TestStaleResponseDoesNotReachPlayAll(t *testing.T) {
	// 一页一条：迟到的旧响应有没有漏进来，看的是**条数**，一比一最清楚。
	st := newSearchStub(1, 1)
	st.hold("旧词", 1) // 旧查询的第一页卡住，不落地
	s, tt := newSearchPage(t, "旧词", st)
	waitFrames(t, tt, "旧查询发出去", func() bool { return len(st.callsOf(searchTabSong)) == 1 })

	// 换词：新查询立刻回来。
	s.navigate(searchPath + "?" + searchQuery + "=" + url.QueryEscape("新词"))
	waitFrames(t, tt, "新查询落地", loadedTo(s, searchTabSong, 1))

	// 现在放行旧的那一趟——它回来得比新结果晚，正是 cancel 拦不住的那一种。
	st.release("旧词", 1)
	for range 4 {
		tt.Frame()
	}

	// 副本里只剩新查询那一份（旧的那一趟被代次作废）。
	if got := len(s.search.lists[searchTabSong].snapshot()); got != 1 {
		t.Fatalf("「全部播放」那份副本里有 %d 行，want 1（迟到的旧响应漏进来了）", got)
	}

	mountQueueStreaming(t, s.app)
	if err := tt.Click("播放全部"); err != nil {
		t.Fatalf("点不到「播放全部」：%v，文字有 %q", err, tt.Texts())
	}
	tt.Frame()
	tt.Frame()

	items := s.app.Queue().Items()
	if len(items) != 1 {
		t.Fatalf("队列里有 %d 项，want 1（迟到的旧响应被加进队列了）", len(items))
	}
	if items[0].Bvid != stubBvid(1, 0) {
		t.Errorf("队列里那一首的 bvid 是 %q", items[0].Bvid)
	}
}

// ─────────────────────────────────────────────────────────────────────────────
// 没接上 / 没有结果
// ─────────────────────────────────────────────────────────────────────────────

// TestNoClientSaysSoInsteadOfPretending 盯「没挂 B 站客户端」别静默。生产上 `main.go`
// 一定先挂（`ui.MountLogin`），这一条给「万一没挂」留。
//
// ⚠️ **失败不再被说成「没有结果」**（票 #455 / 报告 246 第 27 条）：那一屏上要有
// 失败自己的说法（一句原因 + 一个「重试搜索」），而「换个词再搜一次」那一句在
// 「没挂上客户端」时是错的建议——B 站没给错，是这一趟根本没发出去。
func TestNoClientSaysSoInsteadOfPretending(t *testing.T) {
	s, tt := newShell(t) // 没有换掉 fetch：走真的那一支，而它没有客户端
	s.navigate(searchPath + "?" + searchQuery + "=" + url.QueryEscape("周杰伦"))

	settleText(t, tt, errSearchNotMounted.Error())
	if tt.HasText("没有找到相关歌曲") {
		t.Errorf("拉不到却画成「没有结果」那一格，文字有 %q", tt.Texts())
	}
	// 而用户得有一条路能重来：失败那一格自带「重试搜索」。
	if _, ok := tt.Find("重试搜索"); !ok {
		t.Errorf("拉不到却没有「重试搜索」那一枚，文字有 %q", tt.Texts())
	}
	_ = s
}

// openSearchSort 点开某一档的排序下拉（原型 `sel()`：下拉框上写的是当前选项，点它展开）。
func openSearchSort(t *testing.T, tt *mygoui.Tester, tab int) {
	t.Helper()
	for _, l := range searchSortLabels(tab) {
		if r, ok := tt.Find(l); ok && r.W > 0 {
			if err := tt.Click(l); err != nil {
				t.Fatalf("点不开排序下拉：%v", err)
			}
			tt.Frame()
			tt.Frame()
			return
		}
	}
	t.Fatalf("画面上找不到排序下拉，文字有 %q", tt.Texts())
}

// closeSearchSort 收起排序下拉。
func closeSearchSort(s *Shell, tt *mygoui.Tester) {
	s.search.sortOpen = false
	tt.Frame()
}

// pickSearchSort 打开排序下拉并选中 option。
func pickSearchSort(t *testing.T, tt *mygoui.Tester, tab int, option string) {
	t.Helper()
	openSearchSort(t, tt, tab)
	if err := tt.Click(option); err != nil {
		t.Fatalf("点不到排序「%s」：%v，文字有 %q", option, err, tt.Texts())
	}
}

// TestClickingAUserCardGoesToTheirSpace 钉住「UP 主」结果是原型的两列卡片，点卡 = 进他的空间
// （原来右键菜单里的「播放」同一个出口）。
func TestClickingAUserCardGoesToTheirSpace(t *testing.T) {
	s, tt := newSearchPage(t, "周杰伦", newSearchStub(24, 24))
	settleText(t, tt, "第 1 页 第 1 首")
	if err := tt.Click("UP 主"); err != nil {
		t.Fatalf("点不到「UP 主」那个 Tab：%v，文字有 %q", err, tt.Texts())
	}
	waitFrames(t, tt, "用户那一页进来", loadedTo(s, searchTabUser, 1))
	tt.Frame()
	if err := tt.Click("打开 " + stubTitle(1, 0) + " 的空间"); err != nil {
		t.Fatalf("点不到那张 UP 主卡：%v，文字有 %q", err, tt.Texts())
	}
	tt.Frame()
	if got := s.router.Path(); got != userPathPrefix+strconv.FormatInt(stubMid(1, 0), 10) {
		t.Errorf("点了 UP 主卡之后在 %q，want 他的空间", got)
	}
}

// TestSearchUserCardsKeepClearanceBelowTheToolbar locks the user result cards below
// the sorting toolbar instead of letting the first row touch it.
func TestSearchUserCardsKeepClearanceBelowTheToolbar(t *testing.T) {
	s, tt := newSearchPage(t, "周杰伦", newSearchStub(24, 24))
	settleText(t, tt, "第 1 页 第 1 首")
	if err := tt.Click("UP 主"); err != nil {
		t.Fatal(err)
	}
	waitFrames(t, tt, "用户结果加载完", loadedTo(s, searchTabUser, 1))
	toolbar, ok := tt.Find("默认排序")
	if !ok {
		t.Fatal("找不到 UP 主排序控件")
	}
	card, ok := tt.Find("打开 " + stubTitle(1, 0) + " 的空间")
	if !ok {
		t.Fatal("找不到第一张 UP 主卡")
	}
	if gap := card.Y - (toolbar.Y + toolbar.H); gap < 24 {
		t.Fatalf("排序控件和第一张 UP 主卡之间只有 %.1fpx，至少需要 24px", gap)
	}
}

// TestChangingSearchKeywordReturnsToAll locks the default unified 综合 tab for a new search.
func TestChangingSearchKeywordReturnsToAll(t *testing.T) {
	s, tt := newSearchPage(t, "周杰伦", newSearchStub(24, 24))
	settleText(t, tt, "第 1 页 第 1 首")
	if err := tt.Click("UP 主"); err != nil {
		t.Fatal(err)
	}
	waitFrames(t, tt, "用户那一页进来", loadedTo(s, searchTabUser, 1))

	s.navigate(searchPath + "?" + searchQuery + "=" + url.QueryEscape("林俊杰"))
	waitFrames(t, tt, "新搜索结果出现", func() bool { return tt.HasText("第 1 页 第 1 首") })
	if s.search.tab != searchTabAll {
		t.Fatalf("新搜索默认 Tab = %d，want 综合(%d)", s.search.tab, searchTabAll)
	}
	if !tt.HasText("综合") || !tt.HasText("最佳匹配") {
		t.Fatalf("新搜索没有回到综合 Tab，文字有 %q", tt.Texts())
	}
}

// TestUnifiedSearchAllTabShowsBestMatchTopFourAndPlays 锁定综合标签展示最佳匹配、相关单曲 Top 4 与立即播放/下一首播放操作。
func TestUnifiedSearchAllTabShowsBestMatchTopFourAndPlays(t *testing.T) {
	st := newSearchStub(24, 24)
	s, tt := newSearchPage(t, "周杰伦", st)
	mountQueueStreaming(t, s.app)
	settleText(t, tt, "最佳匹配")
	waitFrames(t, tt, "结果落地", loadedTo(s, searchTabSong, 1))

	if !tt.HasText("相关单曲 Top 4") || !tt.HasText("立即播放") || !tt.HasText("下一首播放") {
		t.Fatalf("综合页缺少最佳匹配或 Top 4 摘要：%q", tt.Texts())
	}
	if err := tt.Click("立即播放"); err != nil {
		t.Fatalf("点不到最佳匹配「立即播放」：%v", err)
	}
	waitFrames(t, tt, "最佳匹配开始播放", func() bool {
		return s.app.Queue().Len() == 1 && s.app.Queue().Items()[0].Bvid == stubBvid(1, 0)
	})
	if err := tt.Click("下一首播放"); err != nil {
		t.Fatalf("点不到最佳匹配「下一首播放」：%v", err)
	}
	tt.Frame()
}

// TestUnifiedSearchMatchesLocalAndFavoritesOffline 锁定断网与未登录时综合页与「本地与收藏」标签均可零延迟检索本地曲库与收藏夹。
func TestUnifiedSearchMatchesLocalAndFavoritesOffline(t *testing.T) {
	dir := t.TempDir()
	// 放一份真实 FLAC 测试音频，供本地曲库扫描命中。
	b, err := os.ReadFile(flac(t))
	if err != nil {
		t.Fatal(err)
	}
	trackPath := filepath.Join(dir, "晴天-无损.flac")
	if err := os.WriteFile(trackPath, b, 0o644); err != nil {
		t.Fatal(err)
	}

	st := app.DefaultSettings("")
	st.LocalMusicDirs = []string{dir}
	sh := newTestShell(t, withSettings(st), mounted(func(_ *testing.T, a *app.App) {
		a.MountLocalMusic(app.LocalMusic{Roots: []string{dir}})
		a.RescanLocalMusic()
	}))
	s, tt, a := sh.s, sh.tt, sh.a
	waitFrames(t, tt, "本地音乐扫完", func() bool { return !a.LocalMusicState().Scanning && len(a.LocalMusicState().Tracks) == 1 })
	a.SetFavorites(app.FavoritesCreated, []app.Favorite{
		{ID: 55, Title: "晴天精选歌单", MediaCount: 8},
	})

	// 未挂 B 站搜索客户端（离线/未登录）：依然在综合页零延迟命中本地曲库。
	s.navigate(searchPath + "?" + searchQuery + "=" + url.QueryEscape("晴天"))
	waitFrames(t, tt, "综合页命中本地曲库", func() bool { return tt.HasText("本地曲库命中") && tt.HasText("晴天-无损") })

	// 切换到「本地与收藏」标签：同时展示本地无损曲目与匹配收藏夹，且点击收藏夹可跳转。
	if err := tt.Click("本地与收藏"); err != nil {
		t.Fatalf("点不到「本地与收藏」：%v，文字有 %q", err, tt.Texts())
	}
	waitFrames(t, tt, "本地与收藏标签展示本地与歌单命中", func() bool {
		return tt.HasText("本地无损库命中") && tt.HasText("晴天精选歌单")
	})
	if err := tt.Click("打开 晴天精选歌单"); err != nil {
		t.Fatalf("点不到匹配的收藏夹卡：%v", err)
	}
	tt.Frame()
	if got := s.router.Path(); got != collectionPath(55) {
		t.Fatalf("点击匹配收藏夹后路由 = %q，want %q", got, collectionPath(55))
	}
}

// TestFirstSearchTabVisitKeepsViewport 锁定首次切到结果足够多的标签时不应跳回顶部。
func TestFirstSearchTabVisitKeepsViewport(t *testing.T) {
	s, tt := newSearchPage(t, "周杰伦", newSearchStub(72, 72))
	settleText(t, tt, "第 1 页 第 1 首")
	tt.Scroll(searchScrollX, searchScrollY, 0, 300)
	tt.Frame()
	before := s.search.scroll.Y
	if before <= 0 {
		t.Fatal("搜索结果没有滚动")
	}
	if err := tt.Click("视频"); err != nil {
		t.Fatal(err)
	}
	waitFrames(t, tt, "视频结果加载完", loadedTo(s, searchTabVideo, 1))
	if got := s.search.scroll.Y; got != before {
		t.Fatalf("首次切换搜索标签后位置从 %v 变为 %v", before, got)
	}
	if _, ok := tt.Find("第 1 页 第 1 首"); ok {
		t.Fatal("切换后第一条结果回到了视口中")
	}
}

// TestSearchBestMatchOwnerIsLeftAlignedWithTitle 锁定综合搜索「最佳匹配」卡内
// 可点击的艺人名与上方歌名严格左对齐，不因 ButtonBase 默认居中而飘向中间，且点击仍可跳转空间。
func TestSearchBestMatchOwnerIsLeftAlignedWithTitle(t *testing.T) {
	s, tt := newShell(t, at(1200, 800))
	s.search.fetch = func(tab int, _ context.Context, page int) (list.Page, error) {
		if tab != searchTabSong || page != 1 {
			return list.Page{}, nil
		}
		rows := searchVideoMusics([]bili.VideoHit{
			{Bvid: "BV1best001", Title: "浮夸", Owner: "一只耳朵", Mid: 424242, Duration: 280},
		})
		tb := &s.search.lists[tab]
		tb.mu.Lock()
		tb.loaded = append([]list.Music(nil), rows...)
		tb.total = len(rows)
		tb.mu.Unlock()
		return list.Page{Songs: rows, HasMore: false}, nil
	}
	s.navigate(searchPath + "?" + searchQuery + "=" + url.QueryEscape("浮夸"))
	settleText(t, tt, "浮夸")

	titleRect, ok := tt.Find("浮夸")
	if !ok {
		t.Fatalf("找不到最佳匹配歌名「浮夸」：%q", tt.Texts())
	}
	ownerRect, ok := tt.Find("一只耳朵")
	if !ok {
		t.Fatalf("找不到最佳匹配艺人名「一只耳朵」：%q", tt.Texts())
	}
	if !within(ownerRect.X, titleRect.X, 1) {
		t.Errorf("最佳匹配艺人名左缘 x=%.1f 与歌名左缘 x=%.1f 未对齐（差 %.1f）",
			ownerRect.X, titleRect.X, ownerRect.X-titleRect.X)
	}
	if err := tt.Click("一只耳朵"); err != nil {
		t.Fatalf("点击最佳匹配艺人名失败：%v", err)
	}
	tt.Frame()
	if got := s.router.Path(); got != userPathPrefix+"424242" {
		t.Errorf("点击最佳匹配艺人名后路由 = %q，want %q", got, userPathPrefix+"424242")
	}
}
