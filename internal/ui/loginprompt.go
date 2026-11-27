// 「这一页要登录才有内容」那一支：三页共用（我的关注 / 稍后再看 / 历史记录）。
//
// # 为什么它是单独一支，而不是空状态
//
// 空状态说的是「**这里没有**」——一个结论。而这一支说的是「**你要先登录**」：
// 用户从地址栏或者前进后退进到「稍后再看」「历史记录」，界面上标题、日期
// 筛选、关键词框、表头**全都在**，然后列表空着，或者末尾一行「加载失败，点
// 此重试」——**一句都没提「你要先登录」**。用户会以为应用坏了或者网络有问题。
//
// 而那一页确实**不该有内容**：那几个接口全都要 Cookie，没登录时它们一律回
// -101，而 -101 和「网络断了」在这一层**长得一模一样**（`app.ErrNotLoggedIn`）。
// 所以这一支：**一个请求都不发**，界面上给一枚头像位的插画、一句「还没登录」
// 和一个「去登录」。
//
// # 旗标在路由表里
//
// 「这一页要不要拦」是 `Route.RequiresLogin`（router.go），而「要不要摆进
// 侧栏」是 `Route.HideInMenuWhenLoggedOut`——**两件事，两个标志**。这一票之前
// 它们是同一个 `NeedsLogin`，于是「拦」那一层没有地方放。
//
// ⚠️ **两页的检查顺序：先「B 站客户端没挂上」，再「没登录」**（见 later.go /
// history.go）。理由是那一句「这一页暂时加载不出来」说的是**这一次**怎么了，而
// 「没登录」说的是**这个账号**怎么了——前者更具体。
package ui

import (
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/leading"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/pud"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/scale"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/shadow"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/space"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/tok"
	"github.com/egoist/mygo/ui"
)

// laterNotLoggedIn 是「稍后再看」那一页没登录时说的话。
//
// ⚠️ **它和「还没关注任何人」必须是两句**（理由同 `followNotLoggedIn`）：说成
// 「你还没收藏任何东西」的话，用户登录完发现还是空的，会以为是登录坏了。
//
// ⚠️ **三页共用同一枚插画**（`iconEmptyLogin`）：这一支说的是**同一个状态**
// （这个账号还没登进来），不是三个不同的状态。别的空状态是「一页一枚」
// （`DESIGN.md` §七），因为那些说的是「这一页自己的东西没有」；这里三页摆同一枚
// 是对的——用户看到的是「没登录」。
var laterNotLoggedIn = emptyState{
	Title: "还没登录",
	Hint:  "稍后再看是跟着账号走的——先扫码登录，登录之后你在别处加的会出现在这里",
	Icon:  iconEmptyLogin,
}

// historyNotLoggedIn 是「历史记录」那一页没登录时说的话。
var historyNotLoggedIn = emptyState{
	Title: "还没登录",
	Hint:  "历史记录是跟着账号走的——先扫码登录，登录之后听过的歌会出现在这里",
	Icon:  iconEmptyLogin,
}

// recentNotLoggedIn 是首页「最近播放」那一档没登录时说的话。
var recentNotLoggedIn = emptyState{
	Title: "还没登录",
	Hint:  "最近播放是跟着账号走的——先扫码登录，登录之后听过的歌会出现在这里",
	Icon:  iconEmptyLogin,
}

// recentEmpty 是首页「最近播放」那一档登录了、但账号里一条观看记录都没有时说的话。
// 它和没登录是两件事：这里的下一步是回到推荐去听点什么。
var recentEmpty = emptyState{
	Title: "还没有最近播放",
	Hint:  "听过的歌会按时间出现在这里",
	Icon:  iconEmptyHistory,
}

// loginPromptWhat 是各处「登录后查看…」那句里的「…」（原型 `loginPrompt(what)`）。键是各页给
// `viewNeedsLogin` 的稳定 key。
var loginPromptWhat = map[string]string{
	"page:" + laterPath:   "稍后再看",
	"page:" + historyPath: "历史记录",
	"home:recent:login":   "最近播放",
}

// pageHead 是一页的标准页头三样：Eyebrow、标题、导语（导语可空）。
type pageHead struct{ eyebrow, title, lede string }

// loginPageHead 是整页「不画正文」那几支（未登录的登录提示、B 站客户端没挂上的空状态）**上面**那个
// 页头（原型 app.js:699 / 709：`later()` / `history()` 未登录时是 `head() + loginPrompt(...)`，页头在前）。
// 三样和那一页平常的 `pud.PageHead` 一字不差。键是各页给 `viewNeedsLogin` /
// `viewPageEmptyWithReason` 的稳定 key；首页「最近播放」那一块不是整页，没有页头。
var loginPageHead = map[string]pageHead{
	"page:" + laterPath:   {"Watch later", "稍后再看", "先存下来，等有空的时候再听。"},
	"page:" + historyPath: {"History", "历史记录", ""},
	"page:" + followPath:  {"Following", "我的关注", ""},
}

// studioLoginPromptCard 画居中抬升的 Acoustic Studio 登录提示卡（原型 `viewNeedsLogin`）：
// Surface 圆角卡片 + 56×56 AccentSoft 锁形徽章 + 「登录后查看{what}」+ 主色「前往扫码登录」+ 次要「先去探索首页」。
func (s *Shell) studioLoginPromptCard(c *ui.Context, key, what string) (loginClicked, homeClicked bool) {
	p := tok.Of(c.Theme())
	ui.Column(c).Key(key).FillWidth().AlignItems(ui.Center).
		Padding(space.Px32, space.None, space.Px32, space.None).Children(func() {
		card := ui.Column(c).Key(key+":card").FillWidth().MaxWidth(440).
			Background(p.Surface).Border(1, p.Line).Radius(tok.R18).
			Padding(space.Px32, space.Px24).AlignItems(ui.Center)
		shadow.Pop(card, c.Theme()).Children(func() {
			ui.Box(c).Key(key+":icon").Size(56, 56).Radius(tok.R14).
				Background(p.AccentSoft).AlignItems(ui.Center).Justify(ui.Center).Children(func() {
				ui.Icon(c, pud.Icon("lock")).FontSize(24).TextColor(p.AccentText)
			})
			ui.Text(c, "登录后查看"+what).
				FontSize(scale.Font(c, scale.Subhead)).FontWeight(600).LineHeight(leading.Body).
				TextColor(p.Text).TextAlign(ui.Center).
				Margin(space.Px16, space.None, space.None, space.None)
			ui.Text(c, "登录后即可同步你的 B 站收藏夹、关注动态与播放历史，并解锁 Hi-Res 无损音质。").
				FontSize(scale.Font(c, scale.Size13)).LineHeight(leading.Body).
				TextColor(p.Text2).TextAlign(ui.Center).Wrap().MaxWidth(340).
				Margin(space.Px8, space.None, space.Px24, space.None)
			ui.Row(c).Key(key + ":actions").Gap(space.Px10).AlignItems(ui.Center).Justify(ui.Center).Wrap().Children(func() {
				if pud.Button(c, key+":go", pud.Primary, pud.Std, "前往扫码登录", "user").Clicked() {
					loginClicked = true
				}
				if pud.Button(c, key+":home", pud.Ghost, pud.Std, "先去探索首页", "").Clicked() {
					homeClicked = true
				}
			})
		})
	})
	return loginClicked, homeClicked
}

// viewStudioLoginPrompt 画整页「页头 + 居中抬升登录提示卡」，back 是登录完成后返回的路由。
func (s *Shell) viewStudioLoginPrompt(c *ui.Context, key, eyebrow, title, lede, what, back string) {
	w := windowW(c)
	ui.Scroll(c).Key(key).Grow(1).FillHeight().Children(func() {
		ui.Column(c).FillWidth().AlignItems(ui.Center).Children(func() {
			ui.Column(c).Width(s.pageBodyW(c)).
				Padding(space.PageTop, space.PageHorizontalForWindow(w), space.PageBottomForWindow(w), space.PageHorizontalForWindow(w)).Children(func() {
				pud.PageHead(c, eyebrow, title, lede, w, nil)
				goLogin, goHome := s.studioLoginPromptCard(c, key+":login", what)
				switch {
				case goLogin:
					s.goLogin(back)
				case goHome:
					s.navigate(homePath)
				}
			})
		})
	})
}

// viewNeedsLogin 画「登录后查看」：居中抬升的 Acoustic Studio 登录提示卡；整页那几处先画页头（`loginPageHead`）。
// 点登录键去登录页，登录完回首页。
//
// e 是各页原来给的空状态文案（保留签名，免得别的页同时改）；这里只用 key 查出 what。
func (s *Shell) viewNeedsLogin(c *ui.Context, key string, _ emptyState) {
	s.applyFrameTheme(c)
	what := loginPromptWhat[key]
	if what == "" {
		what = "这些内容"
	}
	head, isPage := loginPageHead[key]
	var hp *pageHead
	if isPage {
		hp = &head
	}
	s.viewHeadedPage(c, key, hp, func() {
		goLogin, goHome := s.studioLoginPromptCard(c, key+":prompt", what)
		switch {
		case goLogin:
			s.goLogin(homePath)
		case goHome:
			s.navigate(homePath)
		}
	})
}

// viewHeadedPage 是整页「标准页头 + 下面一块」的架子：原型 `.page { padding: 8px 40px 64px;
// max-width: 1280px; margin: 0 auto }`——边距按窗口宽，内容最宽 1280（含边距）并居中；head 非空时
// 先画 `pud.PageHead`（上边距 `space.PageTop`），再画 body。head 为空（首页里的一块）时不画页头、
// 也不留上边距。未登录的登录提示和「B 站客户端没挂上」的空状态都走这里，两种状态的页头位置一样。
func (s *Shell) viewHeadedPage(c *ui.Context, key string, head *pageHead, body func()) {
	winW, _ := c.Size()
	padX := space.PageHorizontalForWindow(winW)
	inner := min(winW-s.sideDrawnWidth(s.app.SettingsSnapshot()), space.PageMaxW)
	top := float32(space.None)
	if head != nil {
		top = space.PageTop
	}
	ui.Column(c).Key(key).Grow(1).FillWidth().AlignItems(ui.Center).Children(func() {
		ui.Column(c).Width(inner).Padding(top, padX, space.None, padX).Children(func() {
			if head != nil {
				pud.PageHead(c, head.eyebrow, head.title, head.lede, winW, nil)
			}
			body()
		})
	})
}
