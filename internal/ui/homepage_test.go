package ui

// 探索首页 Discover（快速续播与常听 + 精选音乐推荐 + 榜单与新歌速递）的行为测试。

import (
	"fmt"
	"net/http"
	"strconv"
	"testing"
	"time"

	"github.com/ShellMonster/PudMusic/internal/app"
	"github.com/ShellMonster/PudMusic/internal/service/bili"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/list"
	mygoui "github.com/egoist/mygo/ui"
)

// 首页那几个接口的路径。
const (
	uiHomeRegionFeed   = "/x/web-interface/region/feed/rcmd"
	uiHomeToplistList  = "/x/copyright-music-publicity/toplist/all_period"
	uiHomeToplistMusic = "/x/copyright-music-publicity/toplist/music_list"
	uiHomeNewMusic     = "/x/centralization/interface/new/music"
	uiHomeNewBanner    = "/x/centralization/interface/new/music/banner"
)

// newHomeShell 装一个指着假 B 站的首页。
func newHomeShell(t *testing.T, b *uiExplore, opts ...shellOpt) (*Shell, *mygoui.Tester, *app.App) {
	t.Helper()
	sh := newTestShell(t, append([]shellOpt{at(homeW, homeH), mounted(func(_ *testing.T, a *app.App) {
		transport := &app.CredentialTransport{Base: b.Server.Client().Transport, Policy: app.DefaultInjectPolicy()}
		cli := bili.NewClient(bili.Options{Transport: transport})
		cli.TestOnlyPointHostsAtFixture(b.URL)
		a.MountLogin(app.NewMemoryStore("home-test"), cli)
		a.MountRecommend(cli)
		a.MountStreaming(app.Streaming{Client: cli, Media: b.Server.Client()})
	})}, opts...)...)
	return sh.s, sh.tt, sh.a
}

const homePageSize = 15

func homeArchiveData() map[string]any {
	archives := make([]map[string]any, 0, homePageSize)
	for i := range homePageSize {
		archives = append(archives, map[string]any{
			"aid": 11 + i, "bvid": fmt.Sprintf("BV1home%d", i+1), "cid": 101 + i,
			"duration": 185,
			"title":    fmt.Sprintf("每日推荐 %d", i+1),
			"cover":    fmt.Sprintf("https://f/home%d.jpg", i+1),
			"author":   map[string]any{"mid": 7, "name": "推荐 UP"},
			"stat":     map[string]any{"view": 1000},
		})
	}
	return map[string]any{"archives": archives}
}

func homeChartData(n int) map[string]any {
	list := make([]map[string]any, 0, n)
	for i := range n {
		list = append(list, map[string]any{
			"music_id": fmt.Sprintf("m%d", i+1), "music_title": fmt.Sprintf("榜上第 %d 名", i+1),
			"singer":        fmt.Sprintf("歌手%d", i+1),
			"creation_bvid": fmt.Sprintf("BV1chart%d", i+1), "creation_aid": 500 + i,
			"creation_first_cid": 900 + i, "creation_cover": fmt.Sprintf("https://f/chart%d.jpg", i+1),
			"creation_duration": 200, "creation_play": 100000 - i*1000,
		})
	}
	return map[string]any{"list": list}
}

func homeArchives(b *uiExplore) {
	b.on(uiHomeRegionFeed, func(w http.ResponseWriter, _ *http.Request) {
		uiExploreJSON(w, 0, homeArchiveData())
	})
	b.on(uiHomeToplistList, func(w http.ResponseWriter, _ *http.Request) {
		uiExploreJSON(w, 0, map[string]any{"list": map[string]any{"2026": []map[string]any{
			{"ID": 77, "priod": 12, "publish_time": time.Now().Add(-48 * time.Hour).Unix()},
		}}})
	})
	b.on(uiHomeToplistMusic, func(w http.ResponseWriter, _ *http.Request) {
		uiExploreJSON(w, 0, homeChartData(24))
	})
	b.on(uiHomeNewMusic, func(w http.ResponseWriter, _ *http.Request) {
		uiExploreJSON(w, 0, map[string]any{"list": []map[string]any{{
			"id": 5, "music_title": "新歌速递里那首", "bvid": "BV1new", "aid": 5, "cid": 5,
			"cover": "https://f/new.jpg", "author": "新歌手", "publish_time": "1-1", "total_vv": 12345,
		}}})
	})
	b.on(uiHomeNewBanner, func(w http.ResponseWriter, _ *http.Request) {
		uiExploreJSON(w, 0, map[string]any{"list": []map[string]any{}})
	})
}

// clickHomeTab 保留给跨文件测试编译兼容：新版首页已将推荐、热榜与新歌合并为三段同屏展示。
func clickHomeTab(t *testing.T, tt *mygoui.Tester, _ int) {
	t.Helper()
	homeFrame(tt)
	settleHome(tt)
}

// TestTheHomePagePullsWhatItNeedsOnOpen 锁定进探索首页即并发拉取每日推荐、本周最热与新歌速递三摊数据。
func TestTheHomePagePullsWhatItNeedsOnOpen(t *testing.T) {
	b := newUIExplore(t)
	homeArchives(b)
	s, tt, _ := newHomeShell(t, b, at(homeW, 1400))

	waitFrames(t, tt, "每日推荐拉回来了", func() bool { return showsText(tt, "每日推荐 1") })
	waitFrames(t, tt, "热榜拉回来了", func() bool { return showsText(tt, "榜上第 1 名") })
	waitFrames(t, tt, "新歌速递拉回来了", func() bool { return showsText(tt, "新歌速递里那首") })

	if n := b.countHit(uiHomeRegionFeed); n != 1 {
		t.Errorf("分区推荐发了 %d 次，want 1", n)
	}
	if got := b.lastQueryOf(uiHomeRegionFeed).Get("from_region"); got != "1003" {
		t.Errorf("每日推荐的 from_region = %q，want 1003（音乐分区）", got)
	}
	if !b.hit(uiHomeToplistMusic) || !b.hit(uiHomeNewMusic) {
		t.Errorf("热榜或新歌速递未在首屏拉取")
	}
	// 每日推荐只摆 6 张。
	if showsText(tt, "每日推荐 7") {
		t.Error("每日推荐摆了第 7 张，原型只有 6 张")
	}
	// 热榜双栏面板展示前 6 名。
	if showsText(tt, "榜上第 7 名") {
		t.Error("热榜面板摆了第 7 名，双栏摘要只展示前 6 名")
	}
	songs := s.home.feed.sec[homeDaily].songs
	if len(songs) == 0 || songs[0].ID != "BV1home1" {
		t.Errorf("行身份 = %+v，want 第一首是 BV1home1", songs)
	}
}

// TestTheNewTabPullsNewMusicOnceAndShowsTheUploadAge 锁定新歌速递只拉取一次并显示上架时间（「上传」）。
func TestTheNewTabPullsNewMusicOnceAndShowsTheUploadAge(t *testing.T) {
	b := newUIExplore(t)
	homeArchives(b)
	_, tt, _ := newHomeShell(t, b, at(homeW, 1400))

	waitFrames(t, tt, "新歌速递拉回来了", func() bool { return showsText(tt, "新歌速递里那首") })
	if !b.hit(uiHomeNewMusic) || !b.hit(uiHomeNewBanner) {
		t.Error("未拉取新歌速递的列表 / 头图位")
	}
	if !tt.HasText("上传") {
		t.Errorf("新歌速递行未显示「x 天前 上传」，文字有 %q", tt.Texts())
	}
	before := b.countHit(uiHomeNewMusic)
	for range 10 {
		tt.Frame()
	}
	if after := b.countHit(uiHomeNewMusic); after != before {
		t.Errorf("重绘后重复拉取了新歌速递（%d → %d）", before, after)
	}
}

// TestTheDualColumnPanelsSupportPlayAllEnqueueAndPlayNext 锁定漫游连播全部、热榜播放全部、新歌全部入队与行尾下一首播放。
func TestTheDualColumnPanelsSupportPlayAllEnqueueAndPlayNext(t *testing.T) {
	b := newUIExplore(t)
	homeArchives(b)
	s, tt, _ := newHomeShell(t, b, at(1320, 1400))

	waitFrames(t, tt, "三摊数据落地", func() bool {
		return showsText(tt, "每日推荐 1") && showsText(tt, "榜上第 1 名") && showsText(tt, "新歌速递里那首")
	})

	var played, added [][]app.Item
	var nexted []app.Item
	s.home.acts.Play = func(items []app.Item) { played = append(played, items) }
	s.home.acts.Add = func(items []app.Item) { added = append(added, items) }
	s.home.acts.PlayNext = func(item app.Item) { nexted = append(nexted, item) }

	if err := tt.Click("漫游连播全部"); err != nil {
		t.Fatalf("点不到「漫游连播全部」：%v", err)
	}
	if len(played) != 1 || len(played[0]) < 15 {
		t.Fatalf("「漫游连播全部」起播结果异常：%d 次 / %d 首", len(played), len(played[0]))
	}

	if err := tt.Click("播放全部"); err != nil {
		t.Fatalf("点不到热榜「播放全部」：%v", err)
	}
	if len(played) != 2 || played[1][0].Bvid != "BV1chart1" {
		t.Fatalf("热榜「播放全部」首曲 = %+v，want BV1chart1", played)
	}

	if err := tt.Click("全部入队"); err != nil {
		t.Fatalf("点不到新歌「全部入队」：%v", err)
	}
	if len(added) != 1 || added[0][0].Bvid != "BV1new" {
		t.Fatalf("新歌「全部入队」= %+v，want BV1new", added)
	}

	// 行尾「+」只排下一首，不触发整行起播。
	beforePlays := len(played)
	if err := tt.Click("下一首播放 新歌速递里那首"); err != nil {
		t.Fatalf("点不到新歌行尾下一首播放按钮：%v，文字有 %q", err, tt.Texts())
	}
	if len(nexted) != 1 || nexted[0].Bvid != "BV1new" {
		t.Fatalf("下一首播放 = %+v，want BV1new", nexted)
	}
	if len(played) != beforePlays {
		t.Fatalf("点击行尾「+」误触发了整行起播")
	}
}

// TestTheQuickGridCardsRouteAndPlay 锁定快速续播与常听区各快捷卡的导航与起播行为。
func TestTheQuickGridCardsRouteAndPlay(t *testing.T) {
	b := newTestShell(t, at(1280, 900), withSettings(app.DefaultSettings("")))
	s, tt, a := b.s, b.tt, b.a
	a.TestOnlyAdoptLogin("7")
	a.BindLikedFolder(app.LikedFolder{ID: 88, Title: "红心歌单"})
	a.SetFavorites(app.FavoritesCreated, []app.Favorite{
		{ID: 88, Title: "红心歌单", MediaCount: 12},
		{ID: 99, Title: "深夜循环", MediaCount: 6},
	})
	daily := homeSongsOf("推荐", 6)
	for i := range daily {
		daily[i].Item.Bvid = fmt.Sprintf("BV1rec%d", i+1)
	}
	s.home.SetSongs(daily, homeSongsOf("榜上", 6), homeSongsOf("新歌", 6), nil)
	homeFrame(tt)

	if !tt.HasText("快速续播与常听") || !tt.HasText("我喜欢的音乐") || !tt.HasText("本地无损库") || !tt.HasText("深夜循环") {
		t.Fatalf("快捷续播卡片不完整：%q", tt.Texts())
	}

	// 点本地无损库 → 跳到 /local-music。
	if err := tt.Click("本地无损库"); err != nil {
		t.Fatalf("点不到「本地无损库」：%v", err)
	}
	homeFrame(tt)
	if got := s.router.Path(); got != localMusicPath {
		t.Fatalf("点本地无损库后路由 = %q，want %q", got, localMusicPath)
	}

	// 回首页，点我喜欢的音乐 → 跳到绑定的收藏夹。
	s.navigate(homePath)
	homeFrame(tt)
	if err := tt.Click("我喜欢的音乐"); err != nil {
		t.Fatalf("点不到「我喜欢的音乐」：%v", err)
	}
	homeFrame(tt)
	if got := s.router.Path(); got != collectionPath(88) {
		t.Fatalf("点我喜欢的音乐后路由 = %q，want %q", got, collectionPath(88))
	}
}

// TestAFailedSectionSaysSoAndOnlyRetriesWhenAsked 锁定单块拉取失败时独立显示错误与重试，不阻塞其余板块且不每帧重发。
func TestAFailedSectionSaysSoAndOnlyRetriesWhenAsked(t *testing.T) {
	b := newUIExplore(t)
	homeArchives(b)
	b.on(uiHomeRegionFeed, func(w http.ResponseWriter, _ *http.Request) { uiExploreJSON(w, -403, nil) })
	_, tt, _ := newHomeShell(t, b, at(homeW, 1400))

	waitFrames(t, tt, "每日推荐拉失败且热榜正常显示", func() bool {
		return showsText(tt, "这一块没拉出来") && showsText(tt, "榜上第 1 名")
	})
	hits := b.countHit(uiHomeRegionFeed)
	for range 20 {
		tt.Frame()
	}
	if after := b.countHit(uiHomeRegionFeed); after != hits {
		t.Fatalf("失败之后每帧在重发：%d → %d 次", hits, after)
	}

	b.on(uiHomeRegionFeed, func(w http.ResponseWriter, _ *http.Request) { uiExploreJSON(w, 0, homeArchiveData()) })
	if err := tt.Click("重试"); err != nil {
		t.Fatalf("点不到「重试」：%v，文字有 %q", err, tt.Texts())
	}
	waitFrames(t, tt, "重试之后拉回来了", func() bool { return showsText(tt, "每日推荐 1") })
	if after := b.countHit(uiHomeRegionFeed); after != hits+1 {
		t.Errorf("点一次「重试」应该多发一趟：%d → %d", hits, after)
	}
}

// TestHeroPickIsStableWithinADay 锁定当日领衔在同一天内稳定、次日轮换且跳过不可播条目。
func TestHeroPickIsStableWithinADay(t *testing.T) {
	songs := make([]list.Music, 0, 12)
	for i := range 12 {
		m := list.Music{ID: "id" + strconv.Itoa(i), Title: "歌" + strconv.Itoa(i), Cover: "https://f/c.jpg",
			Item: app.Item{Bvid: "BV" + strconv.Itoa(i)}}
		if i%3 == 0 {
			m.Cover = ""
		}
		songs = append(songs, m)
	}
	day := time.Date(2026, 11, 4, 21, 0, 0, 0, time.Local)
	a := heroPick(songs, day)
	b := heroPick(songs, day.Add(2*time.Hour))
	if len(a) != heroTrackCount || a[0].ID != b[0].ID || a[1].ID != b[1].ID {
		t.Fatalf("同一天选出的不一样：%v vs %v", a, b)
	}
	for _, m := range a {
		if m.Cover == "" || m.Item.Bvid == "" {
			t.Errorf("选到了没封面 / 放不了的条目 %+v", m)
		}
	}
	next := heroPick(songs, day.AddDate(0, 0, 1))
	if next[0].ID == a[0].ID {
		t.Errorf("第二天还是同一首 %q", a[0].ID)
	}
	if got := heroPick(nil, day); got != nil {
		t.Errorf("没有歌时选出了 %v", got)
	}
}

// TestTheHeroRefreshesWhenFeedContentChanges 锁定 feed 变更时派生缓存同步失效。
func TestTheHeroRefreshesWhenFeedContentChanges(t *testing.T) {
	h := &homePage{day: time.Date(2026, 11, 4, 21, 0, 0, 0, time.Local)}
	h.SetSongs(nil, []list.Music{{
		ID: "same", Title: "旧标题", Cover: "https://f/c.jpg",
		Item: app.Item{Bvid: "BVsame"},
	}}, nil, nil)
	first := h.heroSongs()
	if len(first) != 1 || first[0].Title != "旧标题" {
		t.Fatalf("第一次领衔 = %+v", first)
	}

	h.SetSongs(nil, []list.Music{{
		ID: "same", Title: "新标题", Cover: "https://f/c.jpg",
		Item: app.Item{Bvid: "BVsame"},
	}}, nil, nil)
	second := h.heroSongs()
	if len(second) != 1 || second[0].Title != "新标题" {
		t.Fatalf("feed 内容变化后领衔仍是旧值：%+v", second)
	}
}

// TestTheSmallTextHelpers 锁定问候语、日期、周听歌汇总、上传时间与升降纯函数口径。
func TestTheSmallTextHelpers(t *testing.T) {
	at := func(h int) time.Time { return time.Date(2026, 11, 4, h, 30, 0, 0, time.Local) }
	for h, want := range map[int]string{0: "夜深了", 4: "夜深了", 5: "早上好", 10: "早上好", 11: "中午好",
		13: "中午好", 14: "下午好", 17: "下午好", 18: "晚上好", 23: "晚上好"} {
		if got := homeGreeting(at(h)); got != want {
			t.Errorf("%d 点问候 = %q，want %q", h, got, want)
		}
	}
	if got := homeDateText(at(9)); got != "11 月 4 日 · 星期三" {
		t.Errorf("日期 = %q", got)
	}
	if got := homeClock(12*time.Hour + 40*time.Minute); got != "12:40" {
		t.Errorf("本周已听 = %q", got)
	}
	if got := homeWeekSummary(14*time.Hour + 36*time.Minute); got != "打开 1 秒即可点歌 · 本周已听 14.6 小时" {
		t.Errorf("周汇总 = %q", got)
	}
	now := at(12)
	for _, c := range []struct {
		d    time.Time
		want string
	}{
		{time.Time{}, "最近上传"},
		{now, "今天 上传"},
		{now.AddDate(0, 0, -1), "昨天 上传"},
		{now.AddDate(0, 0, -3), "3 天前 上传"},
	} {
		if got := homeDaysAgo(c.d, now); got != c.want {
			t.Errorf("homeDaysAgo(%v) = %q，want %q", c.d, got, c.want)
		}
	}
	for _, c := range []struct {
		delta int
		ok    bool
		want  string
		up    bool
	}{{3, true, "↑ 3", true}, {-2, true, "↓ 2", false}, {0, true, "—", false}, {5, false, "—", false}} {
		if got, up := homeTrendText(c.delta, c.ok); got != c.want || up != c.up {
			t.Errorf("homeTrendText(%d,%v) = %q,%v want %q,%v", c.delta, c.ok, got, up, c.want, c.up)
		}
	}
}

// TestACardThatCannotBePlayedSaysSoInsteadOfDoingNothing 锁定放不了的推荐卡不会把不可播条目塞进队列。
func TestACardThatCannotBePlayedSaysSoInsteadOfDoingNothing(t *testing.T) {
	b := newTestShell(t, at(homeW, 1400))
	s, tt := b.s, b.tt
	daily := homeSongsOf("推荐", 3)
	daily[0].Item = app.Item{Source: app.SourceOnline, Type: "mv", Title: daily[0].Title}
	daily[1].Item = app.LocalItem(flacPath(t))
	s.home.SetSongs(daily, homeSongsOf("榜上", 3), nil, nil)
	var played [][]app.Item
	s.home.acts.Play = func(items []app.Item) { played = append(played, items) }
	homeFrame(tt)

	if err := tt.Click("推荐 1"); err != nil {
		t.Fatalf("点不到第一张推荐卡：%v，文字有 %q", err, tt.Texts())
	}
	homeFrame(tt)
	if len(played) != 1 || len(played[0]) != 1 || !played[0][0].IsLocal() {
		t.Fatalf("点第一张（放不了）之后换进队列的是 %+v，want 只有往后第一首放得了的那一首", played)
	}
}

// TestHiddenFavoritesStayOffTheHomeFolders 锁定设置里藏起来的收藏夹不会出现在首页快捷卡中。
func TestHiddenFavoritesStayOffTheHomeFolders(t *testing.T) {
	b := newUIExplore(t)
	homeArchives(b)
	st := app.DefaultSettings("")
	st.HiddenMenuKeys = []string{"42"}
	_, tt, a := newHomeShell(t, b, withSettings(st))
	a.TestOnlyAdoptLogin("7")
	a.SetFavorites(app.FavoritesCreated, []app.Favorite{
		{ID: 42, Title: "藏起来的"},
		{ID: 7, Title: "看得见的"},
	})

	waitFrames(t, tt, "看得见的收藏夹摆出来了", func() bool { return showsText(tt, "看得见的") })

	if got := countText(tt, "藏起来的"); got != 0 {
		t.Errorf("藏起来的收藏夹还在画面上出现了 %d 次，文字有 %q", got, tt.Texts())
	}
}
