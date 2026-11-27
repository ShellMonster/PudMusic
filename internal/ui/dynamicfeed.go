// 用户动态那一页：左边「我关注的人」，右边他们发的什么。
//
// # 左边那一栏点一下是**跳进那个 UP 的空间**，不是过滤右边
//
// Biu 上游 `dynamic-feed/author-list.tsx` 点作者是把右边的流换成那个人的
// （`handleSelectAuthor` → `getWebDynamicFeedSpace`）。这一版**跳 `/user/{mid}`**
// ——验收写的就是「左侧的作者栏能翻页、**能点进对应 UP 空间**」，而 UP 空间
// 那一页的「动态」Tab 正是这个人的全部动态，跳过去之后想看照样看得到，
// 还能顺手关注一下。过滤那一层留给以后：它是 Biu 的行为，不是这一版的验收。
//
// 第一行是「全部」，选中它就是**不筛**（这一页的本来的样子）。
//
// # 那一栏翻的是「我关注的人」，所以要的是**自己的** mid
//
// 不是页面上那个 UP 的（那个在路由参数里）。没登录就没有这个列表——
// B 站那个接口要 Cookie，返回 -101，而 -101 在这一层和「网络断了」长得
// 一模一样。所以界面上先判登录态，别发那个注定失败的请求。
//
// # 🔴 铁律四：两栏的行都要有稳定且唯一的 key
//
// 右边是动态的 `id_str`，左边是 `auth:<mid>`（「全部」是 `auth:0`，B 站的
// mid 不会是 0，撞不上）。理由和 UP 空间那边一样，见 upspace.go 的文件头。
package ui

import (
	"context"
	"fmt"
	"github.com/ShellMonster/PudMusic/internal/app"
	"log"
	"runtime/debug"
	"strconv"
	"sync"

	"github.com/ShellMonster/PudMusic/internal/ui/rowkey"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/list"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/motion"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/pud"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/scale"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/space"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/tok"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/typo"
	"github.com/egoist/mygo/ui"
)

// 这一页的路由常量（`dynamicFeedPath`）在 navbar_feed.go：顶栏那个「动态」
// 按钮也是往同一个地址跳，两边共用一份才是「点顶栏和点侧栏到的是同一页」。

// feedLeftPanelW 是动态页左侧关注 UP 列表卡片的宽度（原型 `.follow-list` 236px）。
const (
	feedLeftPanelW    float32 = 236
	feedSplitGap      float32 = space.Px20
	feedMinRightW     float32 = 380
	feedAuthorToggleW float32 = 48
)

// feedSplitStacked 报动态页是否收成单列（窄窗或右侧栏停靠后空间不足时）。
func feedSplitStacked(winW, pad, bodyW float32) bool {
	if winW <= 1024 {
		return true
	}
	return bodyW-2*pad < feedLeftPanelW+feedSplitGap+feedMinRightW
}

// authorAvatarS 是左边那一栏每行头像的边长。上游是 `h-9 w-9`（`user.tsx:46`），
// 9 × 4 = 36。
const authorAvatarS = 36

// loadingAuthorsText 是作者栏第一页在途时那一句。
//
// ⚠️ **它是「还没好」，不是「没有」**：这一栏原先在 `auth.started` 还是 false
// 的时候直接画「全部」那一行，和「我一个都没关注」长得一模一样（2026-10-27）。
//
// ⚠️ **字号 12、次要色**：和 `follow.go` 左栏那一条「正在加载分组…」同一档
// （那一列也是 200 宽的小栏）。
const loadingAuthorsText = "正在加载关注的人…"

// paneDividerA 是两栏之间那条分界线的浓度。上游写的是
// `border-divider/40`（`author-list.tsx:107`、`follow-list/index.tsx:204`），
// 也就是分隔线本身再乘 40%。
const paneDividerA = 0.4

// allAuthorsMid 是左边第一行「全部」那一行的 mid。
//
// **用一个页面里不可能出现的数**，而不是空串或者 -1：那一行的身份要和
// 关注的人的行身份在同一个命名空间里（B 站的 mid 是正数），0 撞不上。
const allAuthorsMid = 0

// dynamicFeed 是「用户动态」那一页的状态。
//
// 只有一份（这一页没有参数），跟着壳走。**只由界面线程读写**，没有锁；
// 后台那一条线只往 box 那个带锁的信箱里投。
type dynamicFeed struct {
	// items 是右边已经拿到的动态。
	items []app.Dynamic
	// filterMid 是顶上那排 chip 选中的 UP 主（0 = 全部）。筛是在已经拉到的动态里筛的。
	filterMid int64
	// authors 是左边已经拿到的关注的人。
	authors []app.FollowAuthor
	// authorsExpanded controls the compact two-row author filter.
	authorsExpanded bool

	// state 是右边那一栏的列表状态，authState 是左边的。**不能共用**：
	// MyGo 会在「同一个 ListState 被两个 List 显示」时 panic。
	state         ui.ListState
	authState     ui.ListState
	authorsScroll ui.ScrollState
	// itemRowKeys / authRowKeys 记着两栏每一行的身份（**预先装箱好的那一份**）。
	//
	// ⚠️ 装箱那一步是要分配的（`runtime.convTstring`），现算的话每帧每行一次
	// （票 #313）。**它自己知道「数据换了」**（见 `rowkey.Memo` 的文件头）：
	// 翻页追加、刷新时新的动态插到前面——身份对不上就重算。
	itemRowKeys rowkey.Memo[string, any]
	authRowKeys rowkey.Memo[int64, any]
	// keys 是右边那一栏的键盘接线（游标 + 「↑ 到顶回侧栏」）。
	//
	// ⚠️ **这一栏是裸的 `ui.List`**（卡片是自己画的，走不了 `widgets/list`
	// 那个包），所以游标和那一档回调得自己接——不然方向键在内容区里只滚动
	// 不选行，而 ↑ 也回不到侧栏（票 #245 的 E4）。
	keys listKeys

	// feed 是右边、auth 是左边的翻页闸门（upPager，见 upspace.go）。
	feed upPager
	auth upPager

	// seen 是**已经收进来的身份**，挡翻页重叠（和 `upSpace.seen` 同一个理由：
	// 两个一模一样的行身份会让那几行共用一份状态）。
	seen map[string]bool
	// drops 是右边丢掉的那几条（**按不同的动态记**，见 drops.go）。不画在
	// 界面上，只用来让「一个格子都没有」能说清是「真的没有」还是「他发的
	// 那些我们画不出来」。
	//
	// ⚠️ **按类别分开记**：界面上那句话要按类别说，「读不懂」不能被说成
	// 「形态不认识」（票 #344）。
	drops dropTally
	// started 是右边已经拉过至少一页了。
	started bool
	// account is the complete snapshot this cache belongs to.
	account app.AccountSnapshot
	// selfMid is the account mid used for this cache.
	selfMid int64

	// 跨 goroutine 的只有这一小摊信箱。
	boxMu sync.Mutex
	box   []feedResult
}

// feedResult 是后台拉完之后投进信箱的东西。
type feedResult struct {
	which int
	// selfMid 是发这一次时的账号。换账号之后回来的那一页**作废**——
	// `stop` 能停请求，但停不掉已经在回来的那一页。
	// account is the immutable account snapshot captured when this request starts.
	account app.AccountSnapshot
	selfMid int64 // feedAuthors / feedItems
	dyns    []app.Dynamic
	authors []app.FollowAuthor
	cursor  string
	// sent 是 B 站这一页发了几条（过滤之前）。见 upPager.adopt。
	sent    int
	hasMore bool
	// drops 是这一页丢掉的那几条（带类别和身份）。
	//
	// ⚠️ **身份是给上层去重用的**：B 站翻页会重叠，同一条画不出来的动态在
	// 两页里各出现一次——按出现次数记，那个数会偏大（票 #344）。
	drops []app.DroppedDynamic
	// dropWhy 是丢掉的理由（人话，一种一句）。**只进日志**，不进界面。
	dropWhy []string
	err     error
	// baseline 是这一页的「更新基线」（= 最新那条动态的 id）。只有**第一页**有
	// （翻页的那些页里最新的一条更旧）。
	//
	// ⚠️ **它是动态 id，不是时间戳**：B 站「有没有新动态」那个接口
	// （/feed/all/update）的 update_baseline 要的就是它（票 #480）。
	baseline string
}

// 这一页的两条闸门各自是哪一条。
const (
	feedItems = iota
	feedAuthors
)

// dynamicFeedOf 是这一页的状态，第一次问的时候现建。
func (s *Shell) dynamicFeedOf() *dynamicFeed {
	if s.feedPage == nil {
		s.feedPage = &dynamicFeed{}
	}
	return s.feedPage
}

// resetIfAccountChanged 在**账号变了**时把这一页整个作废。
//
// 为什么必须整个作废而不是只清作者栏：左边列的是「我关注的人」，右边
// `/feed/all` 也是「我关注的人的动态」——两样都是**按账号**的。换账号后
// 留着上一份的话，用户在新账号下看的是旧账号的内容，而界面上没有任何
// 东西提示这一点。
//
// 顺带把那两条在途请求作废掉（闸门 `stop` 会 cancel + 清掉状态）。
func (s *Shell) resetIfAccountChanged(f *dynamicFeed) {
	cur := s.app.AccountSnapshot()
	if f.account == cur {
		return
	}
	f.account = cur
	f.selfMid = cur.SelfMid
	f.auth.stop()
	f.feed.stop()
	f.auth = upPager{}
	f.feed = upPager{}
	f.authors = nil
	f.authorsExpanded = false
	f.items = nil
	f.drops = dropTally{}
	f.started = false
	f.seen = nil
}

// feedPager 是这一栏的闸门。
func (f *dynamicFeed) feedPager(which int) *upPager {
	if which == feedAuthors {
		return &f.auth
	}
	return &f.feed
}

// viewDynamicFeed 画「用户动态」那一页。
//
// ⚠️ **外面已经包了一层 recover**（`router.go` 的 `Shell.page`）：MyGo 的
// Dispatch 和 drain 都没有 recover，view 里 panic 会穿透 Cocoa 事件循环
// **直接杀死进程**。
func (s *Shell) viewDynamicFeed(c *ui.Context, _ *ui.Route) {
	// 🔴 铁律二：每帧第一件事就是装主题，而且必须在最开头。
	s.applyFrameTheme(c)

	f := s.dynamicFeedOf()

	w := windowW(c)
	if !s.app.LoggedIn() {
		// 没登录不假装有内容：作者列的是「我关注的人」，没有登录态就没有这个列表。
		// 「登录完回这一页」是票 #277 点名的那个例外（别的入口回首页）。
		s.viewStudioLoginPrompt(c, "page:"+dynamicFeedPath, "Feed", "关注与动态",
			"关注的 UP 主最近分享了什么。", "动态", dynamicFeedPath)
		return
	}
	pad := space.PageHorizontalForWindow(w)
	bodyW := s.pageBodyW(c)
	stacked := feedSplitStacked(w, pad, bodyW)

	ui.Column(c).Key("page:" + dynamicFeedPath).Grow(1).FillHeight().AlignItems(ui.Center).Children(func() {
		ui.Column(c).Grow(1).FillHeight().Width(bodyW).
			Padding(space.PageTop, pad, space.None, pad).Children(func() {
			pud.PageHead(c, "Feed", "关注与动态", "关注的 UP 主最近分享了什么。", w, nil)
			var split ui.Element
			if stacked {
				split = ui.Column(c).Key("feed-split").Grow(1).FillHeight().Gap(space.Px16)
			} else {
				split = ui.Row(c).Key("feed-split").Grow(1).FillHeight().Gap(feedSplitGap).AlignItems(ui.Stretch)
			}
			split.Margin(space.Px20, space.None, space.None, space.None).Children(func() {
				s.viewFeedAuthorsPanel(c, f, stacked)
				ui.Column(c).Key("feed-items").Grow(1).Shrink(1).MinWidth(0).FillHeight().Children(func() {
					s.viewFeedItems(c, f)
				})
			})
		})
	})
}

// feedAuthorItemCount 统计当前已加载动态中属于 mid 的条数（只用真实数据，不编数）。
func feedAuthorItemCount(items []app.Dynamic, mid int64) int {
	n := 0
	for _, d := range items {
		if d.Author.Mid == mid {
			n++
		}
	}
	return n
}

// feedSelectedAuthor 找到当前筛选选中的 UP 主信息（先查作者表，再兜底查动态作者）。
func feedSelectedAuthor(f *dynamicFeed) (name, face string) {
	for _, a := range f.authors {
		if a.Mid == f.filterMid {
			if a.Name != "" {
				return a.Name, a.Face
			}
			return "这个 UP 主", a.Face
		}
	}
	for _, d := range f.items {
		if d.Author.Mid == f.filterMid {
			if d.Author.Name != "" {
				return d.Author.Name, d.Author.Face
			}
			return "这个 UP 主", d.Author.Face
		}
	}
	return "这个 UP 主", ""
}

// viewFeedAuthorsPanel 画动态页左侧（窄窗为顶部）的关注 UP 主列表卡片（原型 `.follow-list`：236px Surface 圆角卡）。
func (s *Shell) viewFeedAuthorsPanel(c *ui.Context, f *dynamicFeed, stacked bool) {
	pl := tok.Of(c.Theme())
	authors := f.authors
	if len(authors) > feedChipLimit {
		authors = authors[:feedChipLimit]
	}
	hasMoreAuthors := len(authors) > feedAuthorPreview
	remaining := len(authors) - feedAuthorPreview

	retryFooter := func() {
		switch {
		case f.auth.err != nil:
			ui.Column(c).Key("feed:auth-err").FillWidth().Gap(space.Px6).
				Padding(space.Px8, space.Px8, space.Px4, space.Px8).Children(func() {
				ui.Text(c, "关注列表没拉出来").FontSize(scale.Font(c, scale.Size12)).TextColor(pl.Text3).SingleLine()
				if pud.Button(c, "feed:auth-retry", pud.Quiet, pud.Sm, "重试加载关注的人", "refresh").Clicked() {
					f.auth.err = nil
					if ctx := f.auth.begin(); ctx != nil {
						go s.fetchFeed(ctx, f, feedAuthors, f.auth.cursor, f.auth.page)
					}
				}
			})
		case !f.auth.started && f.auth.loading:
			ui.Text(c, loadingAuthorsText).FontSize(scale.Font(c, scale.Size12)).TextColor(pl.Text3).
				Padding(space.Px8, space.Px10).SingleLine()
		}
	}

	if stacked {
		renderCompactAuthors := func(slot string, slice []app.FollowAuthor, includeAll bool, tail func()) {
			ui.Row(c).Key("feed:authors-compact:" + slot).FillWidth().Wrap().Gap(space.Px6).AlignItems(ui.Center).Children(func() {
				if includeAll {
					s.viewFeedAuthorCompactBtn(c, f, 0, "全部关注动态", "", len(f.items))
				}
				for _, a := range slice {
					name := a.Name
					if name == "" {
						name = "这个 UP 主"
					}
					s.viewFeedAuthorCompactBtn(c, f, a.Mid, name, a.Face, feedAuthorItemCount(f.items, a.Mid))
				}
				if tail != nil {
					tail()
				}
			})
		}
		ui.Column(c).Key("feed-authors").FillWidth().Shrink(0).Gap(space.Px8).
			Padding(space.Px10).Radius(tok.R14).Background(pl.Surface).Border(1, pl.Line).Children(func() {
			if !hasMoreAuthors {
				renderCompactAuthors("all", authors, true, nil)
			} else {
				// 「+N」和「收起」是同一枚开关，紧接在第 12 位作者之后，展开/收起时不挪位。
				renderCompactAuthors("preview", authors[:feedAuthorPreview], true, func() {
					s.viewFeedAuthorToggleBtn(c, f, remaining)
				})
				if f.authorsExpanded {
					renderCompactAuthors("more", authors[feedAuthorPreview:], false, nil)
				}
			}
			retryFooter()
		})
		return
	}

	visibleAuthors := authors
	if hasMoreAuthors && !f.authorsExpanded {
		visibleAuthors = authors[:feedAuthorPreview]
	}

	ui.Column(c).Key("feed-authors").Width(feedLeftPanelW).Shrink(0).FillHeight().
		Padding(space.Px10).Radius(tok.R14).Background(pl.Surface).Border(1, pl.Line).
		Margin(space.None, space.None, space.Px16, space.None).Children(func() {
		s.viewFeedAuthorRowBtn(c, f, 0, "全部关注动态", "", len(f.items), true, false)
		ui.Box(c).Key("feed:auth-div").FillWidth().Height(1).Background(pl.LineSoft).
			Margin(space.Px6, space.Px4, space.Px6, space.Px4)
		ui.Scroll(c).Key("feed:authors-scroll").Grow(1).FillWidth().TrackScroll(&f.authorsScroll).Children(func() {
			ui.Column(c).FillWidth().Gap(space.Px2).Children(func() {
				for i, a := range visibleAuthors {
					name := a.Name
					if name == "" {
						name = "这个 UP 主"
					}
					if hasMoreAuthors && i == feedAuthorPreview-1 {
						// 「+N」和「收起」固定在第 12 位作者同行右侧，展开后原地切换为「收起」。
						ui.Row(c).Key("feed:author-toggle-slot").FillWidth().Gap(space.Px4).AlignItems(ui.Center).Children(func() {
							s.viewFeedAuthorRowBtn(c, f, a.Mid, name, a.Face, feedAuthorItemCount(f.items, a.Mid), false, true)
							s.viewFeedAuthorToggleBtn(c, f, remaining)
						})
						continue
					}
					s.viewFeedAuthorRowBtn(c, f, a.Mid, name, a.Face, feedAuthorItemCount(f.items, a.Mid), false, false)
				}
				retryFooter()
			})
		})
	})
}

func (s *Shell) viewFeedAuthorToggleBtn(c *ui.Context, f *dynamicFeed, remaining int) {
	pl := tok.Of(c.Theme())
	key, label := "feed:authors-expand", "+"+strconv.Itoa(remaining)
	if f.authorsExpanded {
		key, label = "feed:authors-collapse", "收起"
	}
	b := ui.ButtonBase(c).Key(key).Label(label).Width(feedAuthorToggleW).Height(tok.ChipH).
		Radius(tok.Pill).AlignItems(ui.Center).Justify(ui.Center).Shrink(0)
	bg, fg := pl.Surface2, pl.Text2
	if b.Hovered() {
		bg, fg = pl.Hover, pl.Text
	}
	b = b.Background(bg).Transition(motion.Fade)
	b.Children(func() {
		ui.Text(c, label).FontSize(scale.Font(c, scale.Size12)).TextColor(fg).SingleLine()
	})
	if b.Clicked() {
		f.authorsExpanded = !f.authorsExpanded
	}
}

func (s *Shell) viewFeedAuthorRowBtn(c *ui.Context, f *dynamicFeed, mid int64, name, face string, count int, isAll, grow bool) {
	pl := tok.Of(c.Theme())
	on := f.filterMid == mid
	key := "feed:author:" + strconv.FormatInt(mid, 10)
	b := ui.ButtonBase(c).Key(key).Label(name)
	if grow {
		b = b.Grow(1).Shrink(1).MinWidth(0)
	} else {
		b = b.FillWidth()
	}
	b = b.Padding(space.Px6, space.Px10).Radius(tok.R10).Gap(space.Px10).AlignItems(ui.Center)
	fg := pl.Text
	switch {
	case on:
		b, fg = b.Background(pl.AccentSoft), pl.AccentText
	case b.Hovered():
		b, fg = b.Background(pl.Hover), pl.Text
	}
	b = b.Transition(motion.Fade)
	b.Children(func() {
		if isAll {
			ui.Box(c).Size(28, 28).Radius(tok.R14).Background(pl.PrimaryBg).AlignItems(ui.Center).Justify(ui.Center).Shrink(0).Children(func() {
				ui.Text(c, "全").FontSize(scale.Font(c, scale.Size12)).FontWeight(600).TextColor(pl.PrimaryFg).SingleLine()
			})
		} else {
			pud.Avatar(c, name, 28, faceTint(mid), s.upFaceDraw(face))
		}
		t := ui.Text(c, name).FontSize(scale.Font(c, scale.Size13)).TextColor(fg).SingleLine().Ellipsis("…").Grow(1).MinWidth(0)
		if on {
			t.FontWeight(600)
		}
		if count > 0 {
			pillBg, pillFg := pl.Surface2, pl.Text3
			if on {
				pillBg, pillFg = pl.Surface, pl.AccentText
			}
			ui.Box(c).Padding(space.Px2, space.Px6).Radius(tok.Pill).Background(pillBg).Shrink(0).Children(func() {
				typo.Mono(ui.Text(c, strconv.Itoa(count))).FontSize(scale.Font(c, scale.Size11)).TextColor(pillFg).SingleLine()
			})
		}
	})
	if b.Clicked() {
		f.filterMid = mid
	}
}

func (s *Shell) viewFeedAuthorCompactBtn(c *ui.Context, f *dynamicFeed, mid int64, name, face string, count int) {
	pl := tok.Of(c.Theme())
	on := f.filterMid == mid
	key := "feed:author:" + strconv.FormatInt(mid, 10)
	b := ui.ButtonBase(c).Key(key).Label(name).Height(tok.ChipH).
		Padding(space.None, space.Px10, space.None, space.Px6).Radius(tok.Pill).Gap(space.Px6).
		AlignItems(ui.Center).Shrink(0).MaxWidth(feedAuthorChipMaxW)
	bg, fg := pl.Surface2, pl.Text2
	switch {
	case on:
		bg, fg = pl.AccentSoft, pl.AccentText
	case b.Hovered():
		bg, fg = pl.Hover, pl.Text
	}
	b = b.Background(bg).Transition(motion.Fade)
	b.Children(func() {
		if mid == 0 {
			ui.Box(c).Size(20, 20).Radius(tok.R10).Background(pl.PrimaryBg).AlignItems(ui.Center).Justify(ui.Center).Shrink(0).Children(func() {
				ui.Text(c, "全").FontSize(scale.Font(c, scale.Size11)).FontWeight(600).TextColor(pl.PrimaryFg).SingleLine()
			})
		} else {
			pud.Avatar(c, name, 20, faceTint(mid), s.upFaceDraw(face))
		}
		t := ui.Text(c, name).FontSize(scale.Font(c, scale.Size12)).TextColor(fg).SingleLine().Ellipsis("…")
		if on {
			t.FontWeight(600)
		}
		if count > 0 {
			typo.Mono(ui.Text(c, strconv.Itoa(count))).FontSize(scale.Font(c, scale.Size11)).TextColor(pl.Text3).SingleLine()
		}
	})
	if b.Clicked() {
		f.filterMid = mid
	}
}

// viewSelectedAuthorBanner 在选中某位 UP 主时画在动态列表顶部的预览条，带「进入空间 →」直达链接。
func (s *Shell) viewSelectedAuthorBanner(c *ui.Context, f *dynamicFeed, count int) {
	if f.filterMid == 0 {
		return
	}
	pl := tok.Of(c.Theme())
	name, face := feedSelectedAuthor(f)
	ui.Row(c).Key("feed:selected-up:"+strconv.FormatInt(f.filterMid, 10)).FillWidth().
		Padding(space.Px12, space.Px16).Gap(space.Px12).AlignItems(ui.Center).
		Radius(tok.R14).Background(pl.Surface).Border(1, pl.Line).
		Margin(space.None, space.None, space.Px12, space.None).Children(func() {
		pud.Avatar(c, name, 40, faceTint(f.filterMid), s.upFaceDraw(face))
		ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(space.Px2).Children(func() {
			ui.Text(c, name).FontSize(scale.Font(c, scale.Size15)).FontWeight(600).TextColor(pl.Text).SingleLine().Ellipsis("…")
			sub := "已筛选该 UP 主的近期动态"
			if count > 0 {
				sub = fmt.Sprintf("近期动态 · %d 条", count)
			}
			ui.Text(c, sub).FontSize(scale.Font(c, scale.Size12)).TextColor(pl.Text3).SingleLine()
		})
		ui.Row(c).Gap(space.Px8).Shrink(0).AlignItems(ui.Center).Children(func() {
			if pud.Button(c, "feed:goto-space", pud.Primary, pud.Sm, "进入空间 →", "").Clicked() {
				s.navigate(upPathOf(f.filterMid))
			}
			if pud.Button(c, "feed:clear-filter", pud.Quiet, pud.Sm, "全部动态", "").Clicked() {
				f.filterMid = 0
			}
		})
	})
}

// syncDynamicFeed 是「用户动态」这一页每帧的副作用：收后台投回来的结果、换账号
// 就把这一页整个换掉、起该起的那两拉（作者栏 + 动态列表）。
//
// ⚠️ **它们原来散在这一页的 view 和作者栏那一栏里**，而这一页在满屏开着的时候
// 不画（票 #161）——不挪的话，用户在满屏里看频谱的那几分钟里，动态列表的后台
// 结果一直躺在信箱里没人取。
func (s *Shell) syncDynamicFeed(c *ui.Context) {
	f := s.dynamicFeedOf()
	s.adoptFeed(f)

	// 🔴 **换账号了就把这一页整个换掉**：作者栏列的是「**我**关注的人」，
	// 而整个 `dynamicFeed` 是挂在壳上的一份缓存 —— 不换的话退出 A 登录 B，
	// 左边仍然是 A 关注的人（实测：SelfMid 已经是 88，界面上还是「账号77
	// 专属作者」，接口一次都没再请求）。
	s.resetIfAccountChanged(f)

	// 首屏那两拉，**必须在画之前发出去**。画完再发的话这一帧画出来的是
	// 「正在加载」，要等这一页回来才换掉——而那一段没有任何东西会叫醒界面。
	//
	// ⚠️ **只在「一页都还没拉过」时发**（理由同 `viewSpaceList` 里那一段）：
	// 这一段每帧都跑，不设这道门就是第一页一落地、下一帧又拉一页，用户
	// 什么都没滚就把后面的页全拉完了。
	//
	// ⚠️ **cursor 和 page 在这里读**（界面线程），不在后台那条线上读：
	// 闸门是界面线程的状态（铁律一），后台碰它就是数据竞争。
	if !f.started && !f.feed.loading {
		if ctx := f.feed.begin(); ctx != nil {
			go s.fetchFeed(ctx, f, feedItems, f.feed.cursor, f.feed.page)
		}
	}

	// ⚠️ **作者栏那一拉要的是「我关注的人」，没登录时那个接口一定回 -101**，
	// 而 -101 在这一层和「网络断了」长得一模一样。发出去的话那一栏会一直亮着
	// 转圈，而界面上看不出原因是「你没登录」。
	if s.app.LoggedIn() && !f.auth.started && f.auth.err == nil {
		if ctx := f.auth.begin(); ctx != nil {
			go s.fetchFeed(ctx, f, feedAuthors, f.auth.cursor, f.auth.page)
		}
	}
	s.feedMoreAuthors(f)
}

// viewFeedItems 是右边那一片动态。
func (s *Shell) viewFeedItems(c *ui.Context, f *dynamicFeed) {
	feed := &f.feed
	items := f.visible()

	s.viewSelectedAuthorBanner(c, f, len(items))

	// ⚠️ **「拉失败了」必须排在「空」前面**：反过来的话第一页拉失败时
	// 界面上是「暂无动态」——一句话都不提失败，而 `started` 仍是 false、
	// `err` 非 nil，切走再切回来也不会重拉，用户看到的是「关注的人
	// 真的什么都没发」。
	if !f.started && feed.err != nil {
		s.viewLoadError(c, "feed-err:items", "动态列表", "重试加载动态", feed.err, func() {
			feed.err = nil
			if ctx := feed.begin(); ctx != nil {
				go s.fetchFeed(ctx, f, feedItems, feed.cursor, feed.page)
			}
		})
		return
	}
	if !f.started && feed.loading {
		// 一条都都没有：第一页在途。
		s.applyFrameTheme(c)
		drawPostSkeletons(c, "feed:loading", "正在加载动态…")
		return
	}
	// 🔴 **「一行都没有」也分两种**：没有下一页了 → 画空状态；**还有下一页**
	// → 继续画哨兵那一行。实测踩过的坑：一页全是画不出来的（全被丢弃）时
	// 留下 0 行，早一版在这里画空状态并 return，哨兵根本没被画出来，
	// 「滚到底」和「容器没填满」两条保障一个都问不到 —— 后面的有效动态
	// 永远不再加载。
	keepLooking := f.started && feed.hasMore
	if len(items) == 0 && !keepLooking {
		if f.filterMid != 0 {
			// 原型：筛了某位 UP 主却一条都没有。
			s.viewEmpty(c, "feed:filtered", emptyState{
				Title:  "这里没有能显示的动态",
				Hint:   "这位 UP 主最近没有发布动态，可以直接进入空间查看全部投稿。",
				Info:   true,
				Icon:   iconEmptyFeed,
				Action: &emptyAction{Label: "查看全部动态", Do: func() { f.filterMid = 0 }},
			})
			return
		}
		s.viewEmpty(c, "feed:"+feedEmptyKey(f), feedEmpty(f))
		return
	}

	// 哨兵行：末尾多出来的那一行，滚到它就拉下一页。
	// **它占了行高**，所以「还在不在画面里」这件事才问得出来（Biu 的
	// `count = hasMore ? items.length + 1 : items.length`）。
	sentinel := f.started && (feed.hasMore || feed.err != nil)
	rows := len(items)
	if sentinel {
		rows++
	}
	// 拉到头了：多一行「没有更多动态了」（原型的第三种尾部状态）。
	endRow := f.started && !sentinel && len(items) > 0
	if endRow {
		rows++
	}

	st := &f.state
	// 🔴 铁律四：行身份是 B 站的 `id_str`，不是序号。动态是往尾部追加的，
	// 而刷新时新动态会插到**前面**——拿序号当身份的话，用户盯着的那一条
	// 会整个换成旁边那一条，而界面上看不出任何异样。
	st.Key = func(i int) any {
		if i >= len(items) {
			return upSentinelKey{}
		}
		// ⚠️ **身份是预先装箱好的那一份**（`f.itemRowKeys`）：理由见那个字段的注释。
		return f.itemRowKeys.At(i, items[i].ID, rowkey.Identity)
	}
	st.Label = func(i int) string {
		if i >= len(items) {
			return "加载更多动态"
		}
		return feedRowLabel(items[i])
	}

	// ⚠️ Key 挂在外面的 Column 上，理由见上面那一处。
	ui.Column(c).Key("feed-dynamic-list").Grow(1).FillHeight().Children(func() {
		// 「有 N 条我们画不出来」那一行（理由同 upspace_tabs.go 那一处）。
		//
		// ⚠️ **只在「一条都没画出来」时出现**：有内容的时候插一行字只是
		// 噪音；而一条都没有的时候，用户看到的是**一片空白加一个转着的
		// 圈**——像是坏了，而真相是「他们发的那些我们画不出来」。
		if len(items) == 0 && f.drops.total() > 0 {
			s.viewDroppedNote(c, f.drops.counts)
		}
		// 登记「内容区里当前那一个能被方向键走位的」（票 #245 的 E4）。
		//
		// ⚠️ **登记的是 `&f.keys` 而不是裸的句柄**：这一份的 `TakeFocus` 还要
		// 把游标摆到第一行（走进来就在第一条上）。
		s.registerContentFocus(&f.keys)
		// 键盘接线：游标 + 「↑ 到顶回侧栏」（票 #245 的 E4）。
		f.keys.wire(c, st, s.focusSide)
		ui.List(c, st, rows).
			Grow(1).FillHeight().FillWidth().GapY(space.Px12).
			// ⚠️ **听一听输入**：为了知道「键盘往回走到顶上了」。
			// 这里只处理列表自身的目标事件；行内控件的 keyup 不能被当成列表导航。
			HandleInput(func(ev ui.InputEvent) bool { f.keys.keys.Input(ev); return false }).
			// 焦点环只留在「还没选中任何一行」的时候（和 `widgets/list` 同一档）。
			FocusRing(f.keys.sel < 0).
			Rows(func(r ui.ListRow) {
				defer func() {
					if rec := recover(); rec != nil {
						log.Printf("pudmusic: 动态那一行画崩了：%v\n%s", rec, debug.Stack())
					}
				}()
				itemIndex := r.Index
				if itemIndex >= len(items) {
					if endRow {
						feedEndNote(r.Context)
						return
					}
					s.viewFeedSentinel(r.Context, feed, "继续往下滚，加载更多动态", "重试加载动态", func() {
						feed.err = nil
						if ctx := feed.begin(); ctx != nil {
							go s.fetchFeed(ctx, f, feedItems, feed.cursor, feed.page)
						}
					})
					return
				}
				s.viewDynamicCard(r.Context, items[itemIndex],
					f.keys.selected(itemIndex), f.keys.ring(r.Context))
			})
	})

	// 滚到底就拉下一页；容器没填满也拉（首屏那一拉在 view 开头已经发过了）。
	if feed.want() {
		if _, last := st.Visible(); last >= rows-1 {
			if ctx := feed.begin(); ctx != nil {
				go s.fetchFeed(ctx, f, feedItems, feed.cursor, feed.page)
			}
		}
	}
}

// feedEmptyKey 是空状态的 key。带上「有没有丢弃」那一档，所以两句话不共用
// 一个 key——同一个 key 上换文案，读屏软件读到的是同一句话。
func feedEmptyKey(f *dynamicFeed) string {
	if f.drops.total() > 0 {
		return "dropped"
	}
	return "none"
}

// feedEmpty 是右边一个格子都没有时说的话。
//
// 「真的没有」那一支**读路由表**（`router.go` 里那一条，出处和上游的对应
// 都记在那儿），不在这儿抄一遍——抄一遍就是两句话各改各的。
//
// ⚠️ **「有丢弃」和「真的没有」必须说两句话**：B 站的动态有二十多种形态，
// 这一版只画三种。说成「暂无动态」的话，用户会以为关注的人都没发过。
//
// ⚠️ **按类别说**（票 #344）：「形态不认识」和「我们读不懂」是**两回事**。
func feedEmpty(f *dynamicFeed) emptyState {
	if f.drops.total() > 0 {
		return emptyState{
			Title: "这里没有能显示的动态",
			Icon:  iconEmptyFeed,
			Hint:  dropSentence(f.drops.counts),
			Info:  true,
		}
	}
	return lookup(dynamicFeedPath).Empty
}

// feedRowLabel 是一条动态给无障碍和「打字选中」用的名字。
//
// 和 UP 空间那边那一份（`upRowLabel`）是同一个东西，但**不共用**：那边的
// 签名吃的是 `*upSpace`，而这一页的状态挂在壳上不是挂在某个 UP 上。
// 两边各写三行，比为了复用去改另一个文件的签名便宜。
func feedRowLabel(d app.Dynamic) string {
	if d.Kind == app.DynamicVideo && d.Video != nil && d.Video.Title != "" {
		return d.Video.Title
	}
	if d.Text != "" {
		return d.Text
	}
	return d.Author.Name
}

// viewFeedSentinel 是末尾那一行：还有就拉，拉失败让人点重试。
//
// retry 是「点了再拉一次」那个动作。它**只能由人触发**：有 err 在闸门就一直
// 挡着（见 `upPager.want`），不然就是自己打自己——解了闸门 → 下一帧看见
// 容器还没填满 → 又拉 → 又失败。
func (s *Shell) viewFeedSentinel(c *ui.Context, p *upPager, hint, retryLabel string, retry func()) {
	pl := tok.Of(c.Theme())
	// 原型三种尾部：加载中是两条骨架；失败是「加载失败，点此重试」加一枚幽灵小键；
	// 还有下一页是淡字「继续往下滚，加载更多动态」。
	//
	// ⚠️ 三支都盖回页面底色（理由同 `list.LayoutRow`）：这一行是翻页哨兵，
	// 不是一条列表项——框架的行悬停底铺上来时，骨架条和「加载失败」会骑在
	// 一块灰底上。
	switch {
	case p.err != nil:
		row := ui.Column(c).Key("feed-sentinel").FillWidth().AlignItems(ui.Center).Gap(space.Px8).
			Padding(space.Px24, space.None)
		row = list.LayoutRow(row, c.Theme())
		row.Children(func() {
			ui.Text(c, "加载失败，点此重试").FontSize(scale.Font(c, scale.Size14)).TextColor(pl.Text2).SingleLine()
			if retry != nil && pud.Button(c, "feed:retry", pud.Ghost, pud.Sm, retryLabel, "refresh").Clicked() {
				retry()
			}
		})
	case p.loading:
		row := ui.Column(c).Key("feed-sentinel").FillWidth().Padding(space.Px16, space.None).Label("正在加载")
		row = list.LayoutRow(row, c.Theme())
		row.Children(func() {
			pud.SkeletonRow(c, "feed:sk1", 0)
			pud.SkeletonRow(c, "feed:sk2", 0)
		})
	default:
		// 原型：居中的静音小键「继续往下滚，加载更多动态」，点一下也能拉下一页。
		row := ui.Row(c).Key("feed-sentinel").FillWidth().Justify(ui.Center).Padding(space.Px24, space.None)
		row = list.LayoutRow(row, c.Theme())
		row.Children(func() {
			if pud.Button(c, "feed:more", pud.Quiet, pud.Sm, hint, "").Clicked() && retry != nil {
				retry()
			}
		})
	}
}

// ─────────────────────────────────────────────────────────────────────────────
// 取数
// ─────────────────────────────────────────────────────────────────────────────

// fetchFeed 拉右边（动态）或左边（关注的人）的一页。
//
// ⚠️ **在后台 goroutine 里跑，而且自己 recover**：界面那一层的 recover
// （行级的、页级的）一个都接不到它——Go 里没人在跑那个 goroutine，而这一段
// 正是「解析接口返回」的地方。B 站改一个字段就是在这一行炸。
// cursor 和 page 是**调用方（界面线程）**在开这一拉那一刻读出来的闸门状态，
// 不是这里自己读的——闸门是界面线程的状态，后台碰它就是数据竞争。
func (s *Shell) fetchFeed(ctx context.Context, f *dynamicFeed, which int, cursor string, page int) {
	account := s.app.AccountSnapshot()
	var r feedResult
	defer func() {
		if rec := recover(); rec != nil {
			log.Printf("pudmusic: 拉动态流崩了：%v\n%s", rec, debug.Stack())
			r.err = fmt.Errorf("拉动态的代码崩了：%v", rec)
		}
		// 🔴 铁律三：投递完**必须**唤醒。只投递不唤醒 = 界面停在旧帧。
		f.boxMu.Lock()
		f.box = append(f.box, r)
		f.boxMu.Unlock()
		s.wake.invalidate()
	}()

	r = feedResult{which: which, account: account, selfMid: account.SelfMid}

	switch which {
	case feedAuthors:
		pg, err := s.app.FollowedAuthorsForAccount(ctx, account, page+1)
		r.err, r.authors, r.hasMore, r.sent = err, pg.Authors, pg.HasMore, len(pg.Authors)
	default:
		pg, err := s.app.DynamicFeedForAccount(ctx, account, cursor)
		r.err, r.dyns, r.hasMore, r.drops = err, pg.Items, pg.HasMore, pg.Drops
		r.cursor, r.sent = pg.Offset, pg.Raw
		r.dropWhy = pg.DropWhy
		// ⚠️ **第一页 = 用户看到的是最新的那几条**：那一页的 `update_baseline` 就是
		// 「此刻最新那条动态的 id」（B 站给的是动态 id，不是时间戳），顶栏那个红点
		// 下一次问的时候要知道「用户看到哪儿了」（票 #480）。
		//
		// ⚠️ **只有第一页有**：翻页的那些页里最新的一条更旧，记上去会让基准往回
		// 退（而基准只往前挪，见 app.MarkDynamicSeen）。
		//
		// ⚠️ **落盘不在这里**：那是界面状态（铁律一），落盘在 adoptFeed 那一层
		// （那一层跑在界面线程上）。
		if cursor == "" {
			r.baseline = pg.Baseline
		}
	}

	// 🔴 **每一趟都留一句计数**（理由同 upspace_fetch.go 那一处）：界面上那个
	// 转着的圈**分不出**是「同一页被反复要了」还是「真的在翻页」（票 #300）。
	//
	// ⚠️ **丢掉的那几条要按类别分开写**（票 #344）：「形态不认识」和「读不懂」
	// 是两回事，合在一起就看不出是 B 站换了形态还是我们读不懂。
	if r.err == nil {
		log.Printf("pudmusic: 拉动态流：B 站发了 %d 条，留下 %d 条，丢掉 %d 条（%s），还有下一页=%v",
			r.sent, len(r.dyns)+len(r.authors), len(r.drops),
			dropCountText(dropCountsOf(r.drops)), r.hasMore)
		for _, why := range r.dropWhy {
			log.Printf("pudmusic: 拉动态流丢掉一条：%s", why)
		}
	}
}

// adoptFeed 收走后台投回来的结果。**只能由界面线程调**。
func (s *Shell) adoptFeed(f *dynamicFeed) {
	f.boxMu.Lock()
	box := f.box
	f.box = nil
	f.boxMu.Unlock()
	if len(box) == 0 {
		return
	}

	for _, r := range box {
		if r.account != s.app.AccountSnapshot() {
			f.feedPager(r.which).settle()
			continue
		}
		if r.selfMid != f.selfMid {
			// 换账号之前发出去的那一页。它说的是**上一个账号**的关注的人。
			f.feedPager(r.which).settle()
			continue
		}
		p := f.feedPager(r.which)
		// ⚠️ **`settle` 必须先调**：失败、超时、返回不对、拉取的代码崩了，
		// 全走这一条。漏了它那一格会永远停在「正在加载」。
		p.settle()
		if r.err != nil {
			p.err = r.err
			log.Printf("pudmusic: 动态流拉失败了：%v", r.err)
			continue
		}
		// 🔴 铁律四：追加是**尾部**，不动已有行的位置，所以「正在看的那
		// 一条」翻完页还是它。
		if f.seen == nil {
			f.seen = map[string]bool{}
		}
		for _, d := range r.dyns {
			if f.seen["dyn:"+d.ID] {
				continue
			}
			f.seen["dyn:"+d.ID] = true
			f.items = append(f.items, d)
		}
		for _, a := range r.authors {
			k := "auth:" + strconv.FormatInt(a.Mid, 10)
			if f.seen[k] {
				continue
			}
			f.seen[k] = true
			f.authors = append(f.authors, a)
		}
		if r.which == feedItems {
			// ⚠️ **「用户看到这儿了」**：第一页里最新那条动态的 id 就是「看过基准」
			// （B 站的 update_baseline 要的就是它，见 app/dynamicseen.go）。
			//
			// 而**那个点要一并清掉**：用户此刻正在看的就是最新的那几条——所以
			// 「比它更新的」一条也没有，那个点不该亮着。
			//
			// ⚠️ **这一段跑在界面线程上**（adoptFeed 是 view 调的），而落盘那件事
			// 要在界面状态里做（铁律一）。
			if r.baseline != "" {
				s.app.MarkDynamicSeen(r.baseline)
				s.feed.clear()
			}
			// ⚠️ **丢掉的是累计的，不是这一页的**：翻了好几页各丢几条就是几十条，
			// 界面上那句话说的是「一共有多少条没显示」。
			//
			// ⚠️ **而且是按「不同的动态」累计的**（票 #344）：B 站翻页会重叠，
			// 同一批画不出来的动态在两页里各出现一次——按出现次数记的话，那个
			// 数会**偏大**。
			f.drops.add(r.drops)
			f.started = true
		}
		// ⚠️ 传的是**这一页**返回了几行，不是累计的：累计的数在「第一页就空」
		// 和「翻到一半这一页空」上分不出来，而后者恰恰是「到头了」。
		p.adopt(r.cursor, r.sent, r.hasMore)
	}
}
