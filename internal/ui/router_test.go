package ui

import (
	"bytes"
	"image/png"
	"log"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ShellMonster/PudMusic/internal/notice"
	mygoui "github.com/egoist/mygo/ui"
)

// 路由这一组测试跑的是 MyGo 的 Tester：和真窗口一模一样的 layout 与绘制，
// 只是画到内存里。点得到、找得到文字，所以「切得动」这件事能自动验。

// newShell 造一个**没挂任何东西**的外壳：没有设置、没有登录、没有 B 站客户端。
// 收尾（定时器、封面缓存、应用、设置/历史/快捷键的落盘）由基座无条件挂上。
func newShell(t *testing.T, opts ...shellOpt) (*Shell, *mygoui.Tester) {
	t.Helper()
	b := newTestShell(t, opts...)
	return b.s, b.tt
}

// settleText 跑到画面上出现 want 为止。
//
// # 为什么搜索页的那几条要它
//
// 搜索页的结果是**异步**回来的：第一页在后台 goroutine 里拉，回来之后还要
// `Invalidate` 唤醒才进下一帧（铁律三）。而「画不画『没有结果』那一支」这个
// 判断读的是**上一帧**的状态（`PagedList.Paged` 是在 `List.View` 收结果之前
// 读的，见 searchpage.go 的 viewSearchResultsBody）。于是：切过去那一帧画的是
// 转圈，结果落地那一帧画的是列表，**再下一帧**才是空状态。
//
// 这里不去数「等几帧就够」——后台那一趟快慢跟机器负载有关，数帧的写法在满载
// 的 CI 上会偶发红，而它红的时候和被测的逻辑一点关系都没有。
func settleText(t *testing.T, tt *mygoui.Tester, want string) {
	t.Helper()
	waitFrames(t, tt, "画面上出现 "+want, func() bool { return tt.HasText(want) })
}

// TestFourteenRoutes 盯住「表里那 14 条」这个数：少一条是漏了，多一条是编的。
//
// **扫码登录不在这 13 条里**——它是本项目自己加的一条（对应 Biu 挂在导航栏
// 头像下拉里的那个登录入口），所以单独断言，不混进 want。
//
// ⚠️ **第 15 条 `/comments` 没有了**（票 #706）：评论从**独立路由页**改成了
// **右侧抽屉**——而抽屉**不是一条路由**（它没有地址，也不进路由表），所以它
// 不在这张表里。
//
// 兜底的 404 也不是一条能 Match 的模式，而是 viewRoutes 的 default 分支，
// 所以它不在 routes 里。
func TestFourteenRoutes(t *testing.T) {
	// ⚠️ **听歌统计（`/stats`）进了侧栏**（T1）。皮肤页（`/appearance`）已经并进设置页的
	// 「外观」Tab、`/mini-player` 页按原型删掉，两条路由都没有了（DESIGN.md §0′.T1 / T6）。
	if got := len(routes) + 1; got != 15 {
		t.Fatalf("路由一共 %d 条（表里 %d 条 + 兜底 1 条），want 15（我们的 14 条 + 兜底 1 条）", got, len(routes))
	}
	want := []string{
		"/", "/follow", "/later", "/history", "/local-music", "/download-list",
		"/settings", "/search", "/dynamic-feed", "/user/{id}", "/collection/{id}",
		"/empty", "/login", "/stats",
	}
	for _, w := range want {
		if got := lookup(w).Match; got != w {
			t.Errorf("lookup(%q) 认出的是 %q", w, got)
		}
	}
	if got := lookup("/没这条").Match; got != "*" {
		t.Errorf("不认识的路径落到了 %q，want *（404）", got)
	}
	// ⚠️ **评论不再是一条路由**（票 #706）：它是右侧抽屉。而这一条**要断**——
	// 一个「删了路由表那一行、但别处还留着 `/comments`」的实现，用户在地址栏
	// 里敲 `/comments` 会落到 404（而那个 404 说的是「这条路径不存在」——用户
	// 明明是从应用里点进来的）。
	if got := lookup("/appearance").Match; got != "*" {
		t.Errorf("lookup(\"/appearance\") 认出的是 %q——皮肤页已经并进设置页的「外观」Tab，不再是一条路由", got)
	}
	if got := lookup("/comments").Match; got != "*" {
		t.Errorf("lookup(\"/comments\") 认出的是 %q——评论是抽屉，不是一条路由", got)
	}
}

// TestParamRoutesMatch 验带参数的路由：/collection/123 要能认出收藏夹那一条。
func TestParamRoutesMatch(t *testing.T) {
	for _, p := range []string{"/user/123", "/collection/456", "/collection/a-b_c"} {
		if got := lookup(p).Title; got != "UP 主空间" && got != "收藏夹 / 合集 / 系列" {
			t.Errorf("lookup(%q) 认出的是 %q", p, got)
		}
	}
	if got := lookup("/collection/456").Title; got != "收藏夹 / 合集 / 系列" {
		t.Errorf("lookup(/collection/456) = %q", got)
	}
	// 参数路由不进侧栏菜单：它们是从别的页面点进来的。
	for _, r := range routes {
		if strings.Contains(r.Match, "{") && r.InMenu {
			t.Errorf("%s 带参数却进了侧栏菜单", r.Match)
		}
	}
}

// TestMenuItemsAllSwitch 验侧栏上每一项都切得动，而且切过去有这一页自己的
// 页面——不是空白，也不是一句「还没做」。
//
// 「切得动」和「画的是什么」分开验：已经有内容的页（设置页）画的是它自己，
// 别的页画的是这一页的空状态（routes 表里每一条都带的那句）。
//
// ⚠️ 外壳是**登录过的**：它要点侧栏上的每一项，而「我的关注」「稍后再看」
// 「历史记录」未登录时不摆（`Route.HideInMenuWhenLoggedOut`）。这一条问的是「菜单项本身
// 通不通」，所以挂着那份登录态，而不是把 login 时的菜单当成七项来数。
func TestMenuItemsAllSwitch(t *testing.T) {
	s, tt := newLoggedInShell(t, "7")

	// 以 routes (InMenu) 为唯一真值来源：仅对新版声学工作台侧栏改名或合流的项目做路径映射，
	// 其余项直接沿用 rt.Title 与 rt.Match（其中 /follow 在新版侧栏并入「关注动态」落到 /dynamic-feed）。
	type sideOverride struct {
		label string
		path  string
	}
	overrides := map[string]sideOverride{
		homePath:         {label: "探索首页", path: homePath},
		followPath:       {label: "关注动态", path: dynamicFeedPath},
		historyPath:      {label: "最近播放", path: historyPath},
		downloadListPath: {label: "下载管理", path: downloadListPath},
	}

	// 先切到一个非菜单路由，避免第一项（/）因初始已在首页而跳过真实切换。
	s.navigate("/empty")
	tt.Frame()

	menu := 0
	matchedOverrides := 0
	for _, rt := range routes {
		if !rt.InMenu {
			continue
		}
		menu++
		label, wantPath := rt.Title, rt.Match
		if ov, ok := overrides[rt.Match]; ok {
			label, wantPath = ov.label, ov.path
			matchedOverrides++
		}
		if err := tt.Click(label); err != nil {
			t.Fatalf("侧栏上点不到 %q（路由 %s）：%v，文字有 %q", label, rt.Match, err, tt.Texts())
		}
		tt.Frame()

		if got := s.router.Path(); got != wantPath {
			t.Errorf("点了 %q（路由 %s），当前路径是 %q，want %q，文字有 %q", label, rt.Match, got, wantPath, tt.Texts())
		}
		target := lookup(wantPath)
		if s.builtPage(target) != nil {
			continue // 这一页有自己的内容，不画空状态
		}
		if !tt.HasText(target.Empty.Title) {
			t.Errorf("点了 %q，画面上没有这一页的空状态 %q，文字有 %q", label, target.Empty.Title, tt.Texts())
		}
	}
	if matchedOverrides != len(overrides) {
		t.Errorf("映射表命中 %d 项，want %d（存在未对应 InMenu 路由的映射）", matchedOverrides, len(overrides))
	}
	if menu != 8 {
		t.Errorf("routes 里 InMenu 一共 %d 项，want 8", menu)
	}
}

// TestEveryRouteHasAView 钉住这一张的验收头一条：**14 条路由都能走通，
// 没有一页是空白**。
//
// 怎么算「这一页有东西」：切过去之后画面上得有这一页自己的文案。已经有内容
// 的页（设置页）画的是它自己，其余每一条的文案写死在 routes 表里（出处标在
// 那儿），所以这里逐条断言它真的画出来了；兜底那条是 404 页，断言它说清楚
// 是哪条路径不存在。
func TestEveryRouteHasItsOwnPage(t *testing.T) {
	// 逐条走的路径：参数路由要带一个真的参数，其余照 Match 走。
	paths := map[string]string{
		"/user/{id}":       "/user/12345",
		"/collection/{id}": "/collection/678",
	}
	for _, rt := range routes {
		t.Run(rt.Match, func(t *testing.T) {
			s, tt := newShell(t)
			target, ok := paths[rt.Match]
			if !ok {
				target = rt.Match
			}
			s.navigate(target)
			tt.Frame()

			if s.router.Path() != target {
				t.Fatalf("没切到 %q（在 %q）", target, s.router.Path())
			}
			if !tt.HasText(rt.Title) {
				t.Errorf("页面标题 %q 没画出来，文字有 %q", rt.Title, tt.Texts())
			}
			// 每一页要么有自己的内容（builtPage），要么有一句说得清的空状态。
			// 两者都没有 = 画出来一片白，这正是这一张要消掉的东西。
			if s.builtPage(rt) != nil {
				return // 这一页有自己的内容（设置页），不画空状态
			}
			if rt.Empty.Title == "" {
				t.Fatalf("%s 既没接上 builtPage 又没填空状态文案——画出来就是一片白", rt.Match)
			}
			if !tt.HasText(rt.Empty.Title) {
				t.Errorf("没有画出 %s 的空状态 %q，文字有 %q", rt.Match, rt.Empty.Title, tt.Texts())
			}
			if rt.Empty.Hint == "" {
				t.Fatalf("%s 没说「怎么才能不空」", rt.Match)
			}
			if !tt.HasText(rt.Empty.Title) {
				t.Errorf("没有画出 %s 的「怎么才能不空」%q，文字有 %q", rt.Match, rt.Empty.Hint, tt.Texts())
			}
		})
	}

	t.Run("404", func(t *testing.T) {
		s, tt := newShell(t)
		s.navigate("/根本没有这一页")
		tt.Frame()

		if s.router.Path() != "/根本没有这一页" {
			t.Fatalf("没停在不存在的路径上（在 %q）", s.router.Path())
		}
		// 原型的 404：「这一页走丢了」+ 一枚「回到推荐音乐」（没有路径、没有倒计时）。
		if !tt.HasText("这一页走丢了") {
			t.Errorf("404 没有画出「这一页走丢了」，文字有 %q", tt.Texts())
		}
		if !tt.HasText("回到推荐音乐") {
			t.Errorf("404 没有「回到推荐音乐」，文字有 %q", tt.Texts())
		}
	})
}

// TestEmptyStateCopyIsNotBlank 钉住「每一条空着的路由都要有一句说得清的
// 交代」：表里任何一条漏了标题，那一页画出来就是一片白，而且没有测试会红。
//
// 已经有内容的路由（设置页）跳过——它画的是自己的页面，用不到空状态，
// 这一条里给它塞一句空状态反而是留了一句没人会看到的话。
func TestEmptyStateCopyIsNotBlank(t *testing.T) {
	s, _ := newShell(t)
	for _, rt := range routes {
		if s.builtPage(rt) != nil {
			continue
		}
		if strings.TrimSpace(rt.Empty.Title) == "" {
			t.Errorf("%s 没有空状态标题", rt.Match)
		}
		if strings.TrimSpace(rt.Empty.Hint) == "" {
			t.Errorf("%s 没有说「怎么才能不空」", rt.Match)
		}
	}
	// 兜底那条自己的页（notfound.go）不是空状态，单独确认它有自己的文案。
	if notFound.Empty.Title != "" || notFound.Empty.Hint != "" {
		t.Errorf("404 不该走通用空状态，它有自己的页（notfound.go）：%+v", notFound.Empty)
	}
}

// TestToastDoesNotSurviveNavigation 是 1.2 的验收项：切路由时上一张的
// Toast 不会残留。
func TestToastDoesNotSurviveNavigation(t *testing.T) {
	s, tt := newShell(t)

	s.addToast("上一页的提示", notice.Plain)
	tt.Frame()
	if !tt.HasText("上一页的提示") {
		t.Fatalf("提示没画出来，文字有 %q", tt.Texts())
	}

	// 落点挑一个不挑登录态的侧栏入口：这一条钉的是「切页时清提示」，钉的是
	// 「随便切一页」，不该顺带把登录态也钉进去（见 navbar 的
	// TestSuggestCollapsesOnBlur 里那一段）。
	if err := tt.Click("本地音乐"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()

	if got := s.visibleToasts(); len(got) != 0 {
		t.Fatalf("换页之后还留着 %d 条提示：%q", len(got), toastTexts(got))
	}
	if tt.HasText("上一页的提示") {
		t.Errorf("换页之后提示还挂在画面上，文字有 %q", tt.Texts())
	}
}

// TestNavigationDoesNotToast「还没做」验没了：14 条路由都有页面视图了，再弹
// 一句「这一页还没做」等于用占位话盖住真页面（Biu 那边也是切过去就有页面）。
func TestNavigationDoesNotToast(t *testing.T) {
	s, tt := newShell(t)

	for _, rt := range routes {
		if err := tt.Click(rt.Title); err != nil {
			continue // 不在侧栏上的（搜索、动态、参数路由）本来就点不到
		}
		tt.Frame()
	}

	s.navigate("/search")
	tt.Frame()

	for _, text := range s.visibleToasts() {
		if strings.Contains(text.text, "还没做") {
			t.Errorf("换页还弹「还没做」：%q", text.text)
		}
	}
	if tt.HasText("这一页还没做") {
		t.Errorf("画面上还有「这一页还没做」，文字有 %q", tt.Texts())
	}
}

// TestUnknownRouteShowsThe404Page 验兜底。
func TestUnknownRouteShowsThe404Page(t *testing.T) {
	s, tt := newShell(t)
	s.navigate("/根本没有这一页")
	tt.Frame()

	if !tt.HasText("页面不存在") {
		t.Errorf("没有落到 404 页，文字有 %q", tt.Texts())
	}
	if !tt.HasText("这一页走丢了") {
		t.Errorf("404 没有说清楚，文字有 %q", tt.Texts())
	}
}

// logOutput 把标准日志接到 buf 上，返回一个还原函数。
func logOutput(buf *bytes.Buffer) func() {
	old := log.Writer()
	flags := log.Flags()
	log.SetOutput(buf)
	log.SetFlags(0)
	return func() { log.SetOutput(old); log.SetFlags(flags) }
}

// TestNavigateResetsTheCrash 验切路由会把崩溃状态复位——不然一页崩了之后
// 整个窗口都出不来。
func TestNavigateResetsTheCrash(t *testing.T) {
	s, tt := newShell(t)
	s.crash = s.newCrashInfo("测试", "之前崩过")

	s.navigate("/download-list")
	tt.Frame()

	if s.crash != nil {
		t.Errorf("换页之后崩溃状态没复位：%v", s.crash)
	}
	if tt.HasText("界面出错了") {
		t.Errorf("换页之后还在错误页，文字有 %q", tt.Texts())
	}
	// ⚠️ **这一页现在有两种空**：没有下载目录（这一支画的是它）和真的没下载
	// 过。这一组的外壳没挂下载（`DownloadDir()` 是空串），所以找的是前者
	// （报告 F3）。
	if _, ok := tt.Find(noDownloadDir.Title); !ok {
		t.Errorf("没有切到下载记录，文字有 %q", tt.Texts())
	}
}

// TestBackReturnsToThePreviousPage 验历史能退回去，退回去时提示也不残留。
//
// ⚠️ 外壳是**登录过的**：它要点侧栏的「稍后再看」，而那三个入口未登录时不摆
// （`Route.HideInMenuWhenLoggedOut`，见 sidebar.go）。这一条要的就是「切到某个具体页面之后
// 退得回去」，所以挂着那份登录态，而不是改点一个别的页面。
func TestBackReturnsToThePreviousPage(t *testing.T) {
	s, tt := newLoggedInShell(t, "7")

	if err := tt.Click("稍后再看"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	// 认的是**页面自己的标题**。这一页后来接上了自己的 view（later.go），空状态
	// 由那一页自己说，`Route.Empty` 里那一句已经拿掉了——认空状态那句的话，
	// 这一页再画得再好也会被判成「没切过去」。
	if _, ok := tt.Find(lookup("/later").Title); !ok {
		t.Fatalf("没切到稍后再看，文字有 %q", tt.Texts())
	}

	back, ok := tt.Find(navBackLabel)
	if !ok {
		t.Fatalf("导航栏上没有后退，文字有 %q", tt.Texts())
	}
	tt.ClickAt(back.X+back.W/2, back.Y+back.H/2)
	tt.Frame()

	if got := s.router.Path(); got != "/" {
		t.Errorf("后退之后在 %q，want /", got)
	}
	if got := s.visibleToasts(); len(got) != 0 {
		t.Errorf("后退之后还留着 %d 条提示：%q", len(got), toastTexts(got))
	}
}

func toastTexts(list []toast) []string {
	out := make([]string, len(list))
	for i, t := range list {
		out[i] = t.text
	}
	return out
}

// TestRenderShots 把画面存成 PNG，留给人眼对照。它跑的是 MyGo 的 Tester，
// 走的是和真窗口一模一样的 layout + paint，只是画到内存里而不是屏幕上。
//
//	go test ./internal/ui/ -run TestRenderShots
//	BIU_SHOT_DIR=/some/dir go test ./internal/ui/ -run TestRenderShots
func TestRenderShots(t *testing.T) {
	dir := os.Getenv("BIU_SHOT_DIR")
	if dir == "" {
		t.Skip("设 BIU_SHOT_DIR 才会存图")
	}
	// ⚠️ **登录过的**：存图那一族要点侧栏的「我的关注」，而那三个入口未登录时
	// 不摆（`Route.HideInMenuWhenLoggedOut`）。存出来的图于是是「用户在正常使用」的那一份，
	// 而不是「刚装上、还没扫码」的那一份——后者另有前面几张空状态图。
	s, tt := newLoggedInShell(t, "7")

	// 切页那一下是硬切：生产那一档就是「不做」（`router.go` 的 `newRouter`），
	// 而 Tester 一帧画完——万一哪天真把切页动画开回来，250ms 的滑动会停在半路，
	// 存出来的图上上一页的文字还压在左边（看着像渲染错了，其实是动画没走完）。
	s.router.Transition = mygoui.TransitionNone

	save(t, dir, "10-首页.png", tt)
	if err := tt.Click("我的关注"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	save(t, dir, "11-切路由带提示.png", tt)

	// 提示自己到点收走之后的样子。
	s.clearToasts()
	tt.Frame()
	save(t, dir, "12-切路由清掉上一页提示.png", tt)

	// 一页崩了之后的样子：程序活着，出事的那块换一张说明页。
	s.crash = s.newCrashInfo("测试", "这一页画崩了")
	tt.Frame()
	save(t, dir, "13-错误页.png", tt)

	// 空状态与 404：这一张的正面。倒计时用的是假时钟，存图时才推一下，
	// 否则图上永远是「3 秒后回到主页...」。
	s.crash = nil
	s.clock = newFakeClock(time.Unix(2026, 0))
	s.navigate("/local-music")
	tt.Frame()
	save(t, dir, "14-本地音乐空状态.png", tt)
	// 搜索页的两个分支：还没输入 / 搜了没有结果。
	s.navigate("/search")
	tt.Frame()
	save(t, dir, "14a-搜索-还没输入.png", tt)
	s.navigate("/search?q=" + url.QueryEscape("周杰伦"))
	tt.Frame()
	save(t, dir, "14a2-搜索-没有结果.png", tt)

	// 空状态落地页：上游的默认空状态。
	s.navigate("/empty")
	tt.Frame()
	save(t, dir, "14b-空状态落地页.png", tt)
	// 已经有内容的那一页：设置页不画空状态，画的是它自己。
	s.navigate("/settings")
	tt.Frame()
	save(t, dir, "14c-设置页.png", tt)

	s.navigate("/根本没有这一页")
	tt.Frame()
	save(t, dir, "15-404-倒计时3秒.png", tt)
	s.clock.(*fakeClock).Advance(2 * time.Second)
	tt.Frame()
	save(t, dir, "16-404-倒计时1秒.png", tt)
	s.clock.(*fakeClock).Advance(time.Second)
	tt.Frame()
	save(t, dir, "17-404后自动回首页.png", tt)

	// 深色下同一批页面——顺带看一眼页面 view 装没装主题。
	tt.SetDark(true)
	s.navigate("/download-list")
	tt.Frame()
	save(t, dir, "18-深色下的空状态.png", tt)
}

func save(t *testing.T, dir, name string, tt *mygoui.Tester) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	f, err := os.Create(filepath.Join(dir, name))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, tt.Image()); err != nil {
		t.Fatal(err)
	}
	t.Logf("存了 %s", filepath.Join(dir, name))
}

// TestSwipingBackAndForwardChangesThePage 验 macOS 的滑动手势（框架交成 KeyBack / KeyForward）能前进后退。
func TestSwipingBackAndForwardChangesThePage(t *testing.T) {
	s, tt := newLoggedInShell(t, "7")
	if err := tt.Click("稍后再看"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()

	tt.Key(0, mygoui.KeyBack)
	tt.Frame()
	if got := s.router.Path(); got != "/" {
		t.Fatalf("滑动后退之后在 %q，want /", got)
	}
	tt.Key(0, mygoui.KeyForward)
	tt.Frame()
	if got := s.router.Path(); got != "/later" {
		t.Errorf("滑动前进之后在 %q，want /later", got)
	}
}

// TestPagePanicIsCaught 是铁律四的验收点：页面里 panic，进程不崩，
// 显示错误页，日志里有记录。
func TestPagePanicIsCaught(t *testing.T) {
	s, tt := newShell(t)

	// 把日志接到内存里，免得这一条 panic 糊在测试输出上，同时能验「记了日志」。
	var logBuf bytes.Buffer
	restore := logOutput(&logBuf)
	t.Cleanup(restore)

	// 换掉画页面内容的那一支，走的正是 viewRoutes 里 14 条路由用的那条 Guard。
	s.pageBody = func(*mygoui.Context, *mygoui.Route, Route) { panic("这一页画崩了") }

	// 起始页是首页（探索首页），判据是首页独有的区块标题「精选音乐推荐」。
	if _, ok := tt.Find("精选音乐推荐"); !ok {
		t.Fatalf("起始页没画出来，文字有 %q", tt.Texts())
	}
	tt.Frame()
	if s.crash == nil {
		t.Fatal("页面 panic 了，外壳没有记住")
	}
	if !strings.Contains(errString(s.crash), "画崩了") {
		t.Errorf("记住的 panic 是 %v", s.crash)
	}
	if !tt.HasText("界面出错了") {
		t.Errorf("没有切到错误页，文字有 %q", tt.Texts())
	}
	if !tt.HasText("这一页画崩了") {
		t.Errorf("错误页上没有崩掉的原因，文字有 %q", tt.Texts())
	}

	logged := logBuf.String()
	if !strings.Contains(logged, "这一页画崩了") {
		t.Errorf("日志里没有崩掉的原因：%q", logged)
	}
	if !strings.Contains(logged, "goroutine") {
		t.Errorf("日志里没有栈：%q", logged)
	}
}

// TestPanicDoesNotBlockNavigation 验崩溃是**页面级**的：换一页就恢复正常。
func TestPanicDoesNotBlockNavigation(t *testing.T) {
	s, tt := newShell(t)
	s.pageBody = func(*mygoui.Context, *mygoui.Route, Route) { panic("炸了") }
	tt.Frame()
	if s.crash == nil {
		t.Fatal("没有记住崩溃")
	}

	// 错误页上要有一条走得出去的路：崩的是某一页，不一定非得是它自己。
	if !tt.HasText("回到首页") {
		t.Errorf("错误页上没有「回到首页」，文字有 %q", tt.Texts())
	}
	s.pageBody = s.pageContent // 假装这一页修好了

	if err := tt.Click("回到首页"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()

	if s.crash != nil {
		t.Errorf("换页之后崩溃状态没复位：%v", s.crash)
	}
	if tt.HasText("界面出错了") {
		t.Errorf("换页之后还在错误页，文字有 %q", tt.Texts())
	}
	// 同上：判首页画出来了没有，看首页独有的区块标题。
	if _, ok := tt.Find("精选音乐推荐"); !ok {
		t.Errorf("没有回到首页，文字有 %q", tt.Texts())
	}
}
