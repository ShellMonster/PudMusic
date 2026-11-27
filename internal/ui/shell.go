// Package ui 是界面层：整个项目里只有它 import MyGo 的 ui 包。
//
// 本包里的 `ui.Xxx` 一律指 MyGo 的 ui 包，不是本包——包内引用自己不需要写包名。
//
// 这个文件是外壳的**本体**：`Shell` 结构体（它全部的状态字段）、装配它的那几段
// （`New` / `newShellWithImages` / `appName`），外加两个一行的小工具
// （`now` / `visibleFlag`）。
//
// ⚠️ **字段必须待在这一个文件里**：Go 的一个 struct 的字段只能写在同一处，所以
// 这一票只搬**方法**、不搬字段。真要把字段拆成子结构（`s.side` / `s.drawer`…），
// 队列抽屉那一块散在 6 个文件、80 多处的引用就全得跟着改——而那一摊正在被连续
// 改（#380 / #387 / #196 / #220 / #366），现在动它是最糟的时机。
//
// 按职责分开的另外四个文件（**纯搬文件**：方法挪过去，字段和引用一处都没改）：
//
//   - `shell_window.go` —— 窗口与生命周期（`Attach` / `Close` / `Run` / …）
//   - `shell_view.go`   —— 视图管线（`View` / `viewMain` / …）
//   - `shell_crash.go`  —— 崩溃兜底与错误页（`Guard` / `viewCrash` / …）
//   - `shell_mount.go`  —— 挂载与杂项（`mountSearchHistory` / `coverCacheDir` / …）
package ui

import (
	"context"
	"image"
	"net/http"
	"sync"
	"sync/atomic"
	"time"

	"github.com/ShellMonster/PudMusic/internal/app"
	"github.com/ShellMonster/PudMusic/internal/media"
	"github.com/ShellMonster/PudMusic/internal/service/bili"
	"github.com/ShellMonster/PudMusic/internal/ui/rowkey"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/hover"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/imgcache"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
)

// partPanelBox 是分集浮层里**随搜索变的那一块**（列表加空结果说明）在每一次
// 打开时量一次的大小。头那一行不随搜索变，留在外面，见 `viewPartDrawer`。
//
// ⚠️ **它必须在整个打开期间不动**：浮层贴着内容收缩，而搜索会把行滤少——不冻住
// 的话，敲一个字宽高就跟着变一次，面板在用户眼皮底下跳。
type partPanelBox struct {
	w, h    float32
	measure bool // 下一帧量的是满列表那一次布局
}

// Shell 是一个窗口的全部东西：状态、画法、唤醒句柄。
type Shell struct {
	app *app.App
	win *mygo.Window

	// framePage is the shared page input/action snapshot for this frame. Page
	// modules keep their own state; this only carries genuinely shared values.
	framePage pageSeam

	// draw 是外面包了一层 recover 的 viewMain。
	draw func(*ui.Context)

	// wake 是这个窗口的唤醒句柄，由 view 每帧重新登记。
	wake wakeHandle

	// repaint 是「**立刻**要一帧新画面」的那一下。
	//
	// 生产上它就是 `wake.invalidateNow`（要一帧，而且**绕过**「看不看得见」
	// 那道闸门——理由见那个函数的注释）。
	//
	// 而**无头 Tester 只在有人明确叫它的时候才画**（`mygo/ui/headless.go`
	// 的 `invalidate` 只置一个标记，`Tester.Frame()` 才真的画），所以测试基座
	// 把它换成 Tester 的 `Frame()`——于是「那句话在画面上」这件事在测试里
	// 当场成立，而不是「等下一帧」。
	//
	// ⚠️ **它只用在「用户马上要看见」的那几处**（系统交给我们的文件被拒了、
	// 放起来了）。别把它接到 `addToast` 那一层：那一层每条提示都要一帧，
	// 而无头环境里那一帧要画二十遍（提示的入场动画一直要下一帧，而钟站着
	// 不动）——几百条测试各多二十帧，这一包就慢得没法用了。
	repaint func()

	// notice 是「系统交给我们的一个文件，收下了没有」那一句的状态。
	//
	// ⚠️ **它和 `toasts` 是两件事**：toast 画在**主窗口**的右下角
	//（`viewToasts` 只在主窗口那一支调），而**迷你播放器那一扇根本不画
	// toast**——而迷你常常就是用户眼前那一扇。所以这一句另有一份**迷你也画**
	// 的状态，而**迷你那一份和主窗口那一份是同一个对象**（迷你建外壳时接
	// 主窗口那一份，见 `adoptShared`）。
	notice *fileNotice

	// presence 是「用户现在看得到这一扇窗吗」（见 presence.go）。
	//
	// 窗口自己的生命周期回调改它；`wake.invalidate` 拿它决定这一帧要不要画；
	// `View` 拿它决定这一帧的逐帧动画要不要继续要下一帧。
	presence windowPresence

	// notify 是这一扇窗在「活跃态」那本账上的登记号（见 notification.go）。
	//
	// ⚠️ **它是逐窗口一份**（主窗一个、迷你窗一个），而那本账是**整个进程
	// 一份**——因为「用户在不在这几扇窗里」问的是全部窗。
	notify notifyWindow

	// visible 是「这一扇窗看不看得见」那一个**活的**开关，给「每帧都要一帧」
	// 的动画用（波形那一格，见 `hover.SetVisibleFlag`）。
	//
	// ⚠️ **它逐窗口一份**：主窗口失焦不等于迷你播放器看不见（见 presence.go）。
	// ⚠️ **它是活的**：波形在**画的时候**读它（那一帧只重画、不重建，票 #392），
	// 所以窗口失焦的那一刻就得改它——`noteWindow` 那条路改的就是它。
	//
	// ⚠️ **零值是 nil，而零值 Shell 也得能用**：仓库里有几处手搓 `&Shell{}`
	// （测试里）。所以**别直接解引用它**——用 `visibleFlag()`（见下）。
	visible *atomic.Bool

	// snapScroll 是「这一帧是从看不见恢复过来的那一帧」，snapAt 是它的时刻。
	//
	// ⚠️ **不能只取一次**：MyGo 一帧会跑两遍 view（第一遍摆、第二遍留），而
	// 真正留在画面上的是**第二遍**。一次性取走的话第一遍把它用掉，第二遍就
	// 按普通路径滚了——症状正好是「恢复之后从旧位置慢慢追」。
	//
	// 所以按**时刻**认帧：`View` 在 `c.Now()` 变了的时候把它清掉，同一时刻的
	// 两遍都算这一帧。真窗口每帧一个时刻（`runtime.go` 的 `runFrame` 取一次
	// 墙钟）；Tester 的钟站着不动，于是它会多保持几帧——那没有副作用（目标
	// 就是当前位置，1ns 的那一下原地不动）。
	//
	// 歌词用它一次跳到位（见 lyricsView.centre 的 snap 参数）。
	snapScroll bool
	snapAt     time.Time

	// router 是 Biu 那 14 条路由的调度，带前进/后退历史。
	router *ui.Router

	// clock 是界面层等东西用的时钟（clock.go）。测试会换成假的，于是「404 页
	// 3 秒后回首页」不用真睡 3 秒。
	clock clockSource

	// cursorPoint 报屏幕指针的位置（刘海轮询用）。
	//
	// ⚠️ **默认是空的**，空的时候走 `mygo.Screen.CursorScreenPoint`（生产那一档）。
	// 无头 Tester 里那一档会去等事件循环（`mygo.Screen` 的实现），**直接调用
	// 会挂住**——而刘海那条轮询 ticker 现在到点就在主线程里跑 `notchPoll`，
	// 于是测试必须能把它换成固定点。cloudmusic 同一处用的是一份包级变量。
	cursorPoint func() mygo.Point

	// tint 是封面取色的状态（见 covertint.go）。
	tint coverTint
	// glowWake 是满屏光晕取色用的叫醒函数，建一次存着（每帧现写方法值会建闭包）。
	glowWake func()
	// fullCoverKey 是满屏封面格子的键，fullCoverKeyURL 是它对应的封面地址。
	fullCoverKey    any
	fullCoverKeyURL string
	// fullCoverTr 是满屏封面的共享元素转场，fullCoverTrID 是它对应的身份。
	fullCoverTr   ui.ElementTransition
	fullCoverTrID string

	// shownPath 是上一帧画的是哪一页，syncRoute 拿它认出「换页了」。
	shownPath string

	// lastPath 是**上一帧**停在哪条路由上。
	//
	// 「刚进这一页的第一帧」就是拿它和这一帧的路由比出来的（`pageJustShown`）：
	// 框架切页时会把焦点还给「离开那一页时有焦点的那个元素」，而那枚会展开的
	// 搜索正是它——不挡一下，用户回来时键盘焦点就在一个他没打开过的框里。
	lastPath string

	// theme 是主题的缓存（见 theme.go 的 `themeCache`）。
	//
	// ⚠️ **逐窗口一份**：主题本身是全局的那一套（设置 + 系统深浅 + 桌面偏好），
	// 但每一扇窗各自缓存一份更简单——迷你播放器换主窗口时外壳是新建的（见
	// `toggleMiniPlayer`），而重建外壳本来就是「一切从零开始」的时候。
	//
	// **只由 view 在主线程上读写**，和别的界面状态同一条规矩。
	theme themeCache

	// laterPage / historyPage 是「稍后再看」和「历史记录」这两页各自的状态
	// （见 librarypage.go）。挂在壳上而不是页面的局部变量，理由同上。
	laterPage   libraryPage
	historyPage libraryPage
	// laterClearOpen 是「清除已看完」那道确认开着没有（页头右上角那一枚按钮，
	// 见 `later.go` 的 `viewLaterHeader`）。
	//
	// ⚠️ **它得跨帧活着**：即时模式每一帧都重画一遍，局部变量下一帧就没了。
	laterClearOpen bool
	// searchWatchStop 是那个 500ms 关键词防抖的钟。醒着的时候只有一个，
	// 两页共用——用户一次只能在一页上敲字。
	searchWatchStop func()

	// search 是搜索页的状态：三个 Tab 各一份分页列表、各一套排序、各记着各自
	// 滚到哪儿（见 searchresults.go）。
	//
	// 同样是因为即时模式：这些都得跨帧活着，而局部变量下一帧就没了。
	search searchState

	// comments 是评论页（`/comments`）的状态：列表的滚动位置、排好序的那一档、
	// 展开了哪几条的楼中楼、正文排版的缓存（见 comments.go）。
	//
	// 同样是因为即时模式：滚动位置和展开的集合都得跨帧活着。
	comments commentsPage

	// hotword 是搜索框那个轮换热词占位的跨帧状态（轮到第几个、这一轮从几时
	// 算起、那个每 5 秒一跳的定时器），见 navbar_hotword.go。和上面两个一样，
	// 定时器回调只调 wakeHandle.invalidate，其余只由主线程读写。
	hotword hotwordState
	// pageBody 是画页面内容的那一支。单独拎出来是为了能替掉它测崩溃
	// （铁律四的验收点：页面里 panic，进程不能崩）。
	pageBody func(*ui.Context, *ui.Route, Route)

	// sideBody 是画侧栏的那一支，同样是为了能替掉它测崩溃。
	//
	// 侧栏比页面更需要这一层：它里面有拖拽、宽度动画和收藏夹列表，出事时
	// 坏掉的是**整个窗口**（侧栏在外层布局里，一空就空一大块），而且出错
	// 的地方往往不在页面上。
	sideBody func(*ui.Context, app.State)

	// navBody 是画顶栏的那一支，同样是为了能替掉它测崩溃。
	//
	// 顶栏也需要这一层：它里面有搜索框、建议浮层、原生菜单和轮询，出事时坏的
	// 是**整条顶栏**——用户连窗口都拖不动了，而且报错的地方不在页面上。
	navBody func(*ui.Context)

	// openExternal 是「打开一个外部网址」的那一下（把一个 B 站页面交给浏览器）。
	//
	// ⚠️ **默认是 `systemOpenLink`，而无头 Tester 里那一句会 panic**（`mygo.Shell`
	// 的 `needsApp` 见到 `App.Run` 没跑过就直接 panic，见 `mygo/app.go:128`）——
	// 所以**测试会把它换成记下地址的桩**。这一栏就是那个桩的插口。
	//
	// ⚠️ **别改成包级变量**：包级的可变全局会让两个窗口（主窗口 + 迷你）共享
	// 一个桩，而这一栏是**每扇窗一份**的。
	openExternal func(url string) error

	// writeClipboardText 是「把一段文字放进剪贴板」的那一下。
	//
	// ⚠️ **默认是 `systemWriteClipboardText`，而无头 Tester 里那一句会 panic**
	// （`mygo.Clipboard.WriteText` 里的 `needsApp` 见到 `App.Run` 没跑过就直接
	// panic，见 `mygo/app.go:128`）——所以**测试会把它换成记下内容的桩**。
	// 这一栏就是那个桩的插口。
	//
	// ⚠️ **别改成包级变量**：同一个理由——两个窗口各有一份。
	writeClipboardText func(text string) error

	// writeClipboardImage 是「把一张 PNG 放进剪贴板」的那一下。
	//
	// ⚠️ **同一份顾虑**（无头 Tester 里 `mygo.Clipboard.WriteImage` 会 panic），
	// 而且它**会验一遍是不是 PNG**（`mygo/modules.go:184`）——不是 PNG 就返回错。
	writeClipboardImage func(png []byte) error

	// runOnMain 把一段代码放到**主线程**上执行。
	//
	// ⚠️ **默认是生产那一档**（`mygo.RunOnMain`）：它在主线程上**直接执行**
	// （`mygo/loop.go:94` 的 `onMain` 里有 `isMainThread()` 短路，不排队也不
	// 阻塞），从后台调则**排队并等它跑完**。
	//
	// ⚠️ **为什么「复制」这一族要它**：判号和写剪贴板必须**在同一个主线程
	// 段里**（理由见 `clipboard.go` 的 `copyClipboard`）——主线程是**单线程
	// 事件循环**，所以同一时刻只有一段在跑，两次写天然串行。
	//
	// ⚠️ **runOnMainBackground 是「从后台调」的那一档**：它**排队**并**等它跑
	// 完**——而 **runOnMain 是「在主线程上调」的那一档**：它**直接执行**。这个
	// 差别**就是那个竞态的机制**：后台那一趟（封面）把段投进队列（**还在排
	// 队**），而用户按文本走的是主线程档，**绕过队列直接执行**——于是文本
	// **先**落地，队列里那个旧封面的段**随后**才执行（理由见 `clipboard.go`）。
	//
	// ⚠️ **无头 Tester 里不能用生产那一档**：那一档会 `needsApp`（没跑过
	// `App.Run` 就 panic，见 `mygo/app.go:128`），而从后台调它还会**等一个
	// 永远不来的人**（无头环境里没有事件循环在排空那个队列）。所以测试把
	// 它换成**一个假主线程**（见 `shelltest_test.go` 的 `mainThreadStub`）。
	runOnMain func(fn func())
	// runOnMainBackground 是「从后台调主线程」的那一档（排队 + 等）。
	runOnMainBackground func(fn func())

	// coverImage 是「拿这一张封面那张**能编码的图**」的那一下。
	//
	// ⚠️ **默认是空的**，空的时候走 `s.images.SourceImage`（也就是生产那一档）。
	//
	// ⚠️ **它只给测试用**：编码失败那一档（`png.Encode` 报错）在生产上**几乎
	// 不会发生**——而正因如此，它**必须有测试**，否则那一档的代码被删了也没有
	// 任何东西会红。测试要造出「一张编码不了的图」，而造它的最直接的办法就是
	// 把「取图」这一下换成一张尺寸为 0 的图（`png.Encode` 对它报
	// "invalid image size"）。
	coverImage func(url string) (image.Image, error)

	// copyDone 是「某一趟后台复制**结束了**」的那个信号。
	//
	// ⚠️ **它只给测试用**：生产那一档是 nil（没有这一层）。测试要靠它知道
	// 「先发起的那一趟跑完了」——而那一趟**可能什么都没写**（被后来的动作
	// 作废了），所以**光看剪贴板里的内容是等不到它结束的**。
	//
	// ⚠️ **它带一个参数**：那个号（`copyGeneration` 发的）——这样测试能
	// 分辨「结束的是哪一趟」。
	copyDone func(gen uint64)

	// images 是网络封面缓存。整个窗口共用一份；迷你窗口借的是主窗口那一份
	// （`adoptShared`），因为落盘的磁盘缓存目录只能有一个 writer/一本账，
	// 两个实例同时写同一个目录会各算各的字节数，上限就守不住了。
	images *imgcache.Cache

	// imagesWakeRemove 是摘掉「封面好了，叫醒这一扇窗」那条登记的动作。
	//
	// 和 `wakeRemove` 同一个理由：借来的那一份缓存活得比这一扇窗久，
	// 退迷你之后不摘，那个回调列表每进一次迷你就多一条。
	imagesWakeRemove func()

	// imagesReleased 记着这一扇窗有没有放开过封面缓存那一份使用权。
	//
	// ⚠️ 必须记：`closePerWindow` 可以重复调（关窗、退迷你、测试收尾各一次），
	// 而封面缓存是**引用计数**的——多放开一次会把还活着的那一份一起带走。
	imagesReleased bool

	// avatar 是顶栏右上角那一格的状态（见 navbar_avatar.go）。
	//
	// 建在 Shell 上而不是每帧新建：那一格跨帧要记「已经问过了没有」，每帧
	// 新建等于每帧都当成没问过——那是一帧一个请求。
	avatar avatarState

	// avatarMenuOpen 是头像下面那一层下拉开着没有（见 navbar_avatar.go）。
	//
	// ⚠️ **它是跨帧的**：即时模式每一帧都重画一遍，局部变量下一帧就没了。
	avatarMenuOpen bool
	// dynMenuFor 是「哪一条动态的「⋯」菜单开着」（空串 = 都没开）。
	//
	// ⚠️ **它记的是那一条动态的编号，不是「第几行」**：动态是往尾部追加的
	// （翻页追加），而刷新时新动态会插到**前面**——记行号的话，用户盯着
	// 那一格菜单会突然跑到别的条目上去。
	//
	// ⚠️ **建在 Shell 上而不是每帧新建**：即时模式每一帧都重画一遍，局部
	// 变量下一帧就没了（和 `avatarMenuOpen` 同一个理由）。
	dynMenuFor string
	// dynMenuOpen 是「那一格「⋯」菜单开着没有」。
	//
	// ⚠️ **它和 `dynMenuFor` 分开记**：框架的 `PopoverBase` 要的是一个
	// `*bool`（点外面关、按 Esc 关都写回那一个），而「开着的是哪一条」是
	// 另一件事——合成一个字段的话，框架写回 false 的时候会把「哪一条」也
	// 抹掉（那样倒也行，但两件事挤在一个字段里，改一处就容易改错另一处）。
	dynMenuOpen bool
	// avatarMenuIndex 是「当前是第几项」（键盘走到的 / 鼠标悬停的那一项）。
	//
	// ⚠️ **鼠标和键盘共用这一个下标**：两个下标的话，画面上会有两项同时亮着
	// （鼠标移到第三项上的那一帧，键盘那一项还亮着）。
	//
	// ⚠️ **-1 = 什么也没选中**：上游 HeroUI 打开下拉时不高亮任何一项，而
	// 「一打开就亮着第一项」会让回车直接进扫码登录页（那一下用户根本不是
	// 想登录）。
	avatarMenuIndex int
	// avatarMenuHover 是**上一帧**指针停在第几项（-1 = 不在菜单项上）。
	//
	// ⚠️ **它是为了让「指针不动的时候键盘说了算」**：每一帧都让悬停改一遍
	// 「当前是第几项」的话，键盘刚走的那一格会被指针改回去——「键盘能上下
	// 走」于是只在指针不在菜单项上的时候才成立。框架自己那个下拉也是这么
	// 做的（`mygo/ui/base.go` 的 `selectParts.Item`）。
	avatarMenuHover int
	// avatarLogoutAsk 是「退出登录」那道确认开着没有。
	//
	// ⚠️ **跨帧**：确认框要活过一帧（用户得看着它按「确认」或「取消」）。
	avatarLogoutAsk bool

	// local 是本地音乐那一页自己的一摊状态：表格 / 列表 / 网格三档的控件、
	// 筛选条件、两道确认弹窗、以及**逐窗口**的唤醒句柄表。见 localmusic.go。
	//
	// ⚠️ 建在 Shell 上而不是每帧新建：`ui.ListState` 记着滚动位置和选中行，
	// `widgets/list` 的两个控件各记各的，新建等于每帧回到顶上。
	local *localPage

	// home 是首页自己那一摊状态：三个 Tab 各自的列表、新歌速递那一块、切在哪个
	// Tab。见 homepage.go。
	//
	// ⚠️ 建在 Shell 上而不是每帧新建：三个 `list.List` 各自记着自己的滚动位置，
	// 新建一个等于每帧回到顶上，「切 Tab 回到原位」这条就永远不成立。
	home *homePage

	// follow 是「我的关注」那一页的状态：左边那一列分组、右边那个网格、切在
	// 哪个分组、搜索框里正在敲的字。见 follow.go。
	//
	// 同样是建一次存着：网格和分组列各记各的滚动位置，每帧新建等于每帧回到顶上。
	follow *followPage

	// downloads 是下载记录页自己那一摊状态：那张表格、删除确认弹窗。见
	// downloadlist.go。
	//
	// 同样是建一次存着：表格记着滚动位置和行身份，每帧新建等于每帧跳回顶上。
	downloads *downloadsPage

	// toasts 是右下角那些提示，addToast / clearToasts 是唯一改它的地方。
	toastMu  sync.Mutex
	toasts   []toast
	toastSeq uint64

	// announcements 是攒着待播报的那些句子（无障碍），见 announce.go。
	//
	// ⚠️ **它和 toasts 是两件事**：toast 是**画出来**的那张卡片（看得见的），
	// 而这一栏是**念出来**的那些话（读屏软件听得见的）。两者碰巧常常是同一句
	// ——提示弹出来的时候也念一遍——但「下载完成」那类**根本没有卡片**的事
	// 只有这一栏说得出去。
	announcements announceQueue

	// announceRemove 是摘掉这一扇窗在应用层那条播报登记的动作。
	//
	// 摘掉的那一半在 `closePerWindow` 里调：不摘的话「进迷你 / 退出迷你」来回
	// 十次之后应用层那个列表就有十条，每发生一件事就多走十趟空转。
	announceRemove func()

	// fullScreen 是主窗口此刻是不是全屏。
	//
	// ⚠️ **它由窗口的回调推过来，不在 view 里问**：`win.IsFullScreen()`
	// 每帧问一次是跨一次 ObjC 调用（`mygo@v0.6.3/window.go:766` 的 `get`），
	// 而答案在**进全屏那一刻**就定了——事件推过来既省事又准。
	//
	// 它只给侧栏那个品牌块用（macOS 非全屏时要多留一格，见 `sidebar.go` 的
	// `sideBrandTopPad`）。只由界面线程读写（窗口回调都在主线程上）。
	fullScreen bool

	// scrub 是进度条的值（0..1），held 是指针有没有按在它上面。
	// 两个都只由 view 读写——view 永远跑在主线程上。
	//
	// scrubPressX / scrubPressPos 是**按下去那一帧**的指针位置和播放位置：
	// 松手的时候拿它们分「这一下是点还是拖」（章节点吸附只认点，票 #585）。
	scrub         float64
	held          bool
	scrubPressX   float32
	scrubPressPos time.Duration

	// fullScrub / fullHeld 是**全屏播放器上那条**进度条自己的一份。
	//
	// ⚠️ 不能和上面那一份共用：两处会各自按住、各自 `ScrubStart`/`ScrubEnd`，
	// 而 `ScrubEnd` 是一次真的 seek。共用的话在全屏里拖一下进度条，底下那条
	// 也会跟着跳（而它这会儿压根没被按着）。
	fullScrub    float64
	fullHeld     bool
	fullPressX   float32
	fullPressPos time.Duration

	// full 是全屏播放器自己那一摊，见 fullplayer.go。
	// **只由 view 在主线程上读写**，不跨 goroutine（铁律一）。
	full fullPlayer
	// vv 是满屏里视频画面那一边（见 fullvideo.go）。
	vv videoView
	// videoMadeFull 是系统全屏是视频的「屏幕全屏」键让进的。
	videoMadeFull bool

	// pageBuilds 是「路由页被建了几次」。**给测试看的探针**（理由同
	// `full.bgDraws`）：满屏开着的时候底下那一页不该再被建，而「有没有被建」
	// 在界面上看不出来——它被一层不透明的浮层整个盖着。
	//
	// ⚠️ 数的是 `Shell.page` 那一次分派（`router.go`）。**换页那一次只建一页**：
	// 我们不做换页动画（`router.go` 的 `newRouter`），离场页不会被重建，
	// 所以这个数换页前后都只跳一下。
	pageBuilds int

	// halo 是「正在取流」时绕着播放键转的那一圈光，见 loadhalo.go。
	//
	// ⚠️ **只有起点这一个字段**：角度是画的时候按钟算的，而起点得记着——
	// 播放条每 50ms 重建一次，每帧都拿「此刻」当起点的话光圈每 50ms 就
	// 跳回 12 点（那是在抖，不是在转）。
	//
	// ⚠️ **只由 view 在主线程上读写**，和别的界面状态同一条规矩。
	halo loadHalo

	// rateOpen 是倍率那个浮层开着没有。**只由 view 在主线程上读写**，
	// 见 playbar_rate.go。
	rateOpen bool

	// sleepOpen 是睡眠定时那个浮层开着没有。只由 view 在主线程上读写，
	// 见 playbar_sleep.go。
	sleepOpen bool
	// qualityOpen / dlOpen 是播放条右列「音质」「下载」两个弹层开没开（原型 `popHtml` 的
	// `quality` / `dl`）。
	qualityOpen, dlOpen bool

	// spaceAt 是上一次空格触发播放/暂停的帧时刻，用来同一帧去重。
	spaceAt time.Time

	//
	// ⚠️ **这里没有「静音之前的音量」了**：静音是应用层自己的一格
	// （`app.App.ToggleMute`），而音量是要落盘的（票 #311）。以前这一份记在
	// 壳上，跟着窗口走，进程一退就没了——落盘的音量不能是它。

	// 侧栏这一摊。**只由 view 在主线程上读写**，不跨 goroutine。
	//
	// sideDrawnW 是**这一帧侧栏真正画出来的宽**（`viewSide` 记下）：内容区
	// 就架在它右边，「内容区有多宽」= 窗口宽 − 它。0 = 这一帧侧栏压根没画（侧栏那一支
	// 被替掉了，见 `sideBody`），那时退回设置里的目标宽（`sideDrawnWidth`）。
	sideDrawnW float32
	// 侧栏右缘拖拽调宽状态。只由 view 在主线程上读写。
	sideDragging      bool
	sideDragFromX     float32
	sideDragFromWidth float64
	sideWidth         float64

	// 右侧上下文工作栏（Context Rail：队列 / 歌词 / 评论 / 分集）。只由 view 在主线程上读写。
	inspectorOpen       bool
	inspectorTab        string
	inspectorInited     bool
	inspectorTouched    bool
	inspectorPhase      drawerPhase
	inspectorDrawnW     float32
	inspectorLyric      lyricsView
	inspectorLyTransOff bool
	inspectorPartScroll ui.ScrollState
	lastDrawerOpen      bool
	lastCommentsOpen    bool
	wasFullOpen         bool

	// sideLists 是两组收藏夹各自的列表状态。拖拽排序靠它，
	// 两组一份是因为两组各排各的（见 sidebar_favorites.go）。
	sideLists [favGroups]ui.ListState
	// sideRowKeys 记着侧栏收藏夹每一行的身份（**预先装箱好的那一份**）。
	//
	// ⚠️ 装箱那一步是要分配的（`runtime.convTstring`），现算的话每帧每行一次
	// （票 #313）。**它自己知道「数据换了」**（见 `rowkey.Memo` 的文件头），
	// 所以拖完排序、换收藏夹都不用记得重建。
	sideRowKeys [favGroups]rowkey.Memo[int64, any]

	// 播放列表抽屉这一摊。**同样只由 view 在主线程上读写**。
	//
	// drawerOpen 是开没开。它不进设置：抽屉是「我现在要看队列」这一下的事，
	// 关掉窗口就该是关着的（Biu 那边的 modal store 也不持久化它）。
	drawerOpen bool

	// drawerPhase 是抽屉现在处在进场的哪一段。**和 drawerOpen 不是一回事**：
	// 退场的那 200ms 里面板还在树上（滑出去了才拆），所以「关掉」不是「不建」。
	// 理由和那一组状态机见 queue_drawer.go 的 drawerPhase。
	drawerPhase drawerPhase

	// commentsOpen 是评论抽屉开没开的用户意图（票 #706）。
	//
	// ⚠️ **它和 `drawerOpen`（队列抽屉）各有一份阶段状态，但打开入口互斥**：
	// 打开评论会关闭队列，打开队列会关闭评论；阶段机仍各自处理退场。
	//
	// ⚠️ **它不进设置**：抽屉是「我现在要看评论」这一下的事，关掉窗口就该是关着
	// 的（理由同 `drawerOpen`）。
	commentsOpen bool

	// commentsPhase 是评论抽屉现在处在进场的哪一段。**和 commentsOpen 不是
	// 一回事**（理由同 `drawerPhase`）。
	commentsPhase drawerPhase

	// queueList 是抽屉里那一列的列表状态：滚动位置、行身份、行高。
	queueList ui.ListState
	// queueRowKeys 记着抽屉里每一行的身份（**预先装箱好的那一份**）。
	//
	// ⚠️ 理由同 `sideRowKeys`（票 #313）。
	queueRowKeys rowkey.Memo[string, any]
	// queueRowIDs 记着抽屉里每一行的**那两串身份**：判重标识（`Item.Identity()`）
	// 和行身份（`queueRowKey` 拼出来的那一份）。
	//
	// ⚠️ **它们每帧每一行都要，而现拼每帧每行两次**（票 #339）：判重标识是
	// 「local:」+ 路径，行身份是「queue-row:」+ 标识——二十首的队列就是四十来次
	// 分配。而 `queueRowKeys` 记着的那一份只是**装进 `any` 的那一步**（装箱），
	// 拼字符串那一步它没省。
	//
	// ⚠️ **它自己看得出「数据换了」**（见 `rowkey.Memo` 的文件头）：队列一改
	// （加歌、删歌、重排）它自己就重算，调用方一处都不用记得重建。
	queueRowIDs rowkey.Memo[queueRowRaw, queueRowIdentity]
	// queueRowOps 记着抽屉里每一行行尾那枚「⋯」的**无障碍名**。
	//
	// ⚠️ **它每帧每一行都要，而现拼每帧每行一次**（票 #249）：那个名字是
	// 「「」+ 歌名 + 「」的操作」，拼一次就是一个新字符串——抽屉一屏十来行就是
	// 十来次分配，而**队列抽屉那一档的每帧分配上限只比基线多 4 次**
	//（`framebudget_test.go`：44 次 / 基线 40 次）。现拼的话那一档直接顶穿。
	//
	// ⚠️ **理由和 `queueRowIDs` 一模一样**（票 #313 / #339）：它自己看得出「歌名
	// 换了」——原料就是歌名，歌名变了就重算，调用方一处都不用记得重建。
	// 列表那一档早就是这么记的（`widgets/list` 的 `opText`）。
	queueRowOps rowkey.Memo[string, string]
	// queueRowRm 记着每一行「从播放列表移除 {歌名}」那枚键的无障碍名（现拼是每帧每行一次分配）。
	queueRowRm rowkey.Memo[string, string]
	// queueCurrent / queuePlaying / queueDur 是这一帧「当前行是第几行、在不在响、多长」，
	// 由列表那一支写、每一行读（行是闭包里画的，多捕获一个变量每帧就多十几个字节）。
	queueCurrent int
	queuePlaying bool
	queueDur     time.Duration
	// queueDrags 记着每一行那个**拖动值**（拖拽重排用的）。
	//
	// ⚠️ **它记的是指针**：框架把拖动值装进 `any`，装指针不分配——而每一行
	// 每帧都要传一次拖动值（见 queue_drag.go 的说明）。
	queueDrags rowkey.Memo[int, *queueDragValue]

	// queueDropAt 是**落点那一行**在**队列**里的下标（-1 = 没有落点）。
	// 收起的合集不画行，行号和队列下标对不上——所以记的是 `row.at`（队列
	// 下标），不是这一帧画出来的行号。
	//
	// ⚠️ **它由每一行自己记**（见 queue_drawer.go 的 viewQueueRow）：每一行都
	// 知道指针是不是在它身上、在它的哪一半——指针在谁身上，谁就是落点。
	queueDropAt int
	// queueDropUpper 是落点在那一行的**上半**（true）还是下半（false）。
	queueDropUpper bool
	// queueDragging 是「有东西正被拖着经过这一列」。
	//
	// ⚠️ **它比指针慢一帧**：它是**上一帧**的结论——插入线是在建行的时候画的
	// （见 viewQueueRow），而这一帧的结论要等这一列的行都建完才知道。差一帧
	// 看不出来——插入线晚一帧出现，而拖动本来就不是一帧的事。
	queueDragging bool
	// queueDraggingNow 是「**这一帧**有没有行是拖动源」。
	//
	// ⚠️ **每一行自己报**（见 viewQueueRow）：那一行本来就在问自己是不是拖动
	// 源（`rowEl.Dragging()`，拖着的那一行要画成半透明），拿它报「有东西正被
	// 拖着」不花钱——而框架的 `DragOver` 每问一次都要新建一个闭包（每帧一次
	// 分配，见 queue_drawer.go 里那一句）。
	queueDraggingNow bool

	// queueScroll 是那一列滚到哪儿了。**和 queueList 分开存**是因为「定位当前
	// 播放」要的是一段动画：ListState.ScrollTo 是一跳到位（`mygo/ui/list.go`
	// 的 ScrollTo），ScrollState.ScrollTo 才带 Animation。
	queueScroll ui.ScrollState
	// queueCountN / queueCountStr 是抽屉头下面那一行「N 首」记好的那一份（现拼是每帧一次分配）。
	queueCountN   int
	queueCountStr string

	// queueRows 是这一帧去重之后要画的那几行（连同它们在队列里的下标）。
	// queueList.Key 每帧都要读它，所以它和 rows 数得对上（见 queue_drawer.go）。
	queueRows []queueRow
	// queueRowsRevision 是 queueRows 对应的队列快照版本。revision 不变时复用
	// 同一份派生行，当前/停止状态仍在绘制前按当前 State 更新。
	queueRowsRevision uint64
	// queueRowsShown 是 queueRows 按合集开合过滤之后、这一帧真正画的那几行。
	// 缓存起来是因为 queueGroupRows 每帧复制一份 20 行的切片是 12 KB 的分配；
	// revision 或开合状态不变时复用同一份。
	queueRowsShown    []queueRow
	queueRowsShownOK  bool
	queueRowsShownRev uint64
	queueRowsShownGen int
	// queueMenus 缓存每一行的右键菜单构造器。构造器只捕获下标，打开时再读
	// 当下那一行；不缓存的话每帧每行一个新闭包，还会把整行结构复制进去。
	queueMenus []func(*ui.Menu)
	// queueGroupGen 在合集开合状态或队列形状变化时加一，给上面的缓存做失效。
	queueGroupGen int

	// queueGroupOpen 是「这个合集此刻收着还是开着」——**默认收**（map 里
	// 没有就是收着）。只由 view 在主线程上读写。
	//
	// ⚠️ **它记的是「开着的那些」**（`map[key]bool` 的语义是「开着」）：
	// 默认收 = 不用记，点开才记一笔——合集少，记开的比记收的省。
	//
	// ⚠️ 队列形状变化时清空：组头的分段 key 可能变化，旧状态不能泄漏到
	// 新队列里碰巧同名的合集。
	queueGroupOpen map[string]bool

	// queueClearOpen 是「清空播放列表」那道二次确认开着没有（抽屉头右上角那枚
	// 垃圾桶，见 queue_drawer.go 的 viewQueueClearConfirm）。
	//
	// ⚠️ **它得跨帧活着**：即时模式每一帧都重画一遍，局部变量下一帧就没了——
	// 那一帧弹窗还没画出来，状态就已经没了。
	queueClearOpen bool

	// 播放条上那个分集抽屉的一摊。**同样只由 view 在主线程上读写**。
	//
	// partOpen 不进设置，理由和 drawerOpen 一样：抽屉是「我现在要看分集」这一下
	// 的事（而 Biu 那边是 Popover 的 `isOpen`，也不持久化）。
	partOpen bool
	// partQuery 是浮层右上角那个搜索框里的词，partQuerySeen 是 view 上一帧
	// 真的拿它过滤过的那一份——两者对不上说明刚敲 / 刚清过，滚动回第一条。
	// partQueryBvid 记着这个词是**哪一首**的：浮层开着时歌换过去了，旧词不能
	// 滤新一首的分集。
	partQuery     string
	partQuerySeen string
	partQueryBvid string
	// partScroll 是浮层里那一列滚到哪儿了，partRows 是这一帧要画的那几行。
	// 两个字段和 `s.full` 那一组（fullplayer.go）同义不同份——两处是两个浮层，
	// 各自记着自己滚到哪儿；行的**内容**是同一份（partRowsFor）。
	partScroll ui.ScrollState
	partRows   []partRow
	// partScrollToActive 是一次性的「滚到正在放的那一集」请求：点开浮层时挂上，
	// 那一行建出来那一帧消费掉（分集还没问到时它留着，问到那帧再滚）。
	partScrollToActive bool
	// partBox 是浮层列表那一段这一次打开时的大小，见 `partPanelBox`。
	partBox partPanelBox
	// partRowKeys 记着分集抽屉里每一行的身份（**预先装箱好的那一份**）。
	//
	// ⚠️ 理由同 `sideRowKeys`（票 #313）。
	partRowKeys rowkey.Memo[string, any]

	// errDetailOpen 是「错误详情」那块面板开着没有（票 #320，见 playbar_err.go）。
	// **同样只由 view 在主线程上读写**。
	//
	// ⚠️ **它跟着错误一起收**：错没了（下一首放起来了）而它还开着的话，下一句
	// 错一上来，面板是开着的——用户会看到一块不属于这句错的浮层。
	errDetailOpen bool

	// coverMenuOpen 是播放条封面的右键弹层开着没有（原型 `popHtml('cover')`，`pud.PopPanel`）。
	// 只由 view 在主线程上读写；换歌 / 没歌时跟着收。
	coverMenuOpen bool

	// 命令面板（⌘K）这一摊。**同样只由 view 在主线程上读写**。
	//
	// paletteOpen 是开没开。它不进设置，理由和 drawerOpen 一样：面板是
	// 「我现在要发一条命令」这一下的事，关掉窗口就该是关着的。
	paletteOpen bool
	// paletteShown 是「这一场已经播过进场了」，和 suggestShown 同一个
	// 用途：开着的时候内容变了不重播，只在关掉的时候复位（见
	// command_palette.go）。
	paletteShown bool
	// paletteQuery 是输入框里那个词，paletteSel 是键盘选中的下标
	//（-1 = 还没选中，回车跑第一条）。
	paletteQuery string
	paletteSel   int
	// paletteScroll 是命令列表滚到哪儿了。
	paletteScroll ui.ScrollState

	// 顶栏这一摊。**同样只由 view 在主线程上读写**。
	//
	// searchFocused 是搜索框有没有焦点，顶栏用它把输入区的底色抬到 30%
	// （上游 `group-data-[focus=true]:bg-…/30`）。浮层**不**靠它开
	// （见 navbar_search.go 里那一段：焦点被 MyGo 还回来是个假信号）。
	//
	// ⚠️ 叫 searchKeyword 不叫 searchQuery：包级已经有一个 `searchQuery` 了
	//（searchpage.go 的「URL 里搜索词那个键」，值是 "q"），两样东西没有关系，
	// 同名却不同义最容易读错。
	//
	// ⚠️ **它挂在壳上而不是每帧的局部变量**：即时模式每一帧都重画一遍，局部变量
	// 下一帧就没了（只有 view 里显式声明并被元素认下的状态才留得住）。壳上
	// 好几处状态都是同一个理由（设置页那一摊、日期范围那个弹层……）。
	searchKeyword string
	// searchKeywordFor 是「`searchKeyword` 是从哪个关键词填上去的」。
	//
	// ⚠️ **它是「不覆盖用户正在敲的字」那一条的判据**：框里那个字挂在壳上，
	// 所以它跨页活着——而路由上的关键词换了的时候，框里那个就是上一个词留下的
	// 旧东西（用户搜了另一个词，框里却还是上一个词）。判据是「框里那个字是从
	// 哪个词填上去的」：路由上的词没变 → 框里的是用户自己的（哪怕已经被他改
	// 得面目全非、或者删干净了），不动；变了 → 换掉。
	//
	// 页内那个输入框 2026-10-22 拍板删了之后，这一对是**顶栏那个框**和路由上
	// 的关键词之间的关系（见 navbar_search.go 的 `syncSearchKeyword`）。
	searchKeywordFor string
	// searchKeywordFilled 是「框里那个词是**填上去的**，不是用户自己敲的」。
	//
	// 填上去的那一种（深链接进来的 /search?q=…、翻到另一条历史）有个陷阱：用户
	// 点进框里敲一个字，期望的是「就搜这个字」，而实际得到的是「旧词 + 新字」。
	// 所以用户刚拿到焦点的时候把整个词选上（见 navbar_search.go 的
	// `viewSearchBox`）——接着敲的字就把它盖掉了。
	//
	// ⚠️ **用户自己敲的词不许全选**：他在框里敲到一半要改，替他全选上等于把他
	// 敲的字吃掉。
	searchKeywordFilled bool
	searchSuggest       bool
	searchFocused       bool
	// suggestShown 是「**这一场**进场已经播过了」。
	//
	// ⚠️ **它是「这一场」，不是「面板此刻在不在画面上」**：新的一趟请求会把上一批
	// 词清空（`internal/app/searchsuggest.go`），于是**「没有搜索历史」的用户每敲
	// 一个字面板都会空掉一帧**（框架不摆那个 panel）——按「此刻在不在」判的话，
	// **每一次按键都会重播一遍 200ms 的进场**（票面 AC 第 4 条要挡的正是这个）。
	//
	// ⚠️ **它只在浮层关掉的时候复位**（见 `navbar_search.go` 的 `viewSuggest`）：
	// 那是「用户重新开了一次浮层」，那一下**就该**重新播。
	//
	// ⚠️ **「用户敲了字、开关翻成 true 的那一帧面板可能还空着」**：那时候**没有
	// 面板可播**；等词回来、面板第一次出现在画面上，那一下才是用户看得见的那一下。
	suggestShown bool
	// tipCandidates 是这一遍 build 里登记下来的那些提示（tooltip.go）。
	//
	// 🔴 **同一时刻只出一枚提示**（票 #420）：登记的是「有可能要画的」，整遍
	// build 走完之后才挑出那一枚（见 `pickTip`）。
	//
	// ⚠️ **它按元素 ID 记的那一份状态在 `tips` 里**（下一条），而这里记的是
	// 「这一遍谁登记过」。
	tipCandidates []tipCandidate
	// tipPanel 是这一遍 build 出来的那一块提示面板（还没填内容）。
	//
	// ⚠️ **建在「第一个要出提示的那一处」**，不是最后——理由见 `tooltip.go` 的
	// `newTipPanel`：浮层按键的优先级是「最后建的先拿到」。
	tipPanel ui.Element
	// contentFocus 是「内容区里当前那一个能被方向键走位的」。
	//
	// **每帧开头清空**，每一帧由各个列表的登记重新填（见 focus.go 的
	// `registerContentFocus`）。只由界面线程读写（铁律一）。
	contentFocus focusTarget
	// focusIntoContent 是「用户要求把焦点交给内容区」。
	//
	// 侧栏在 build 的时候收到请求，而内容区**在侧栏之后才画**——所以这里记
	// 下来，等这一遍画完了再兑现（见 focus.go 的 `applyContentFocus`）。
	focusIntoContent bool
	// sideHandle 是侧栏那一栏的焦点句柄（方向键的入口，见 sidebar.go）。
	sideHandle ui.Handle
	// sideAnchor 是侧栏第一项的焦点句柄（焦点回侧栏时用它）。
	//
	// 逐窗口一份：壳是逐窗口的（主窗口、迷你播放器各一个），而框架的
	// `Handle.Focus` 不传窗口时用的是「唯一绑定着的那个窗口」。
	sideAnchor ui.Handle
	// tips 是带延迟的悬停提示的状态（tooltip.go），按元素 ID 记。
	// **只由界面线程读写**，和上面那几位同一条规矩。
	tips map[uint64]*tipState
	// terms 是浮层里「联想词」那一档的防抖状态，见 navbar_suggest.go。
	//
	// 挂在壳上而不是局部变量：即时模式每一帧都重画，「敲到哪儿了、从哪天起等的
	// 那 500ms」下一帧就得还在。
	terms suggestTerms
	// nav 是联想面板的键盘导航状态（↑↓ + 回车选中，2026-11 重设计）。
	//
	// 挂在壳上：选中的是「词」，而词这一摊每一帧都在变（联想回来、历史增删、
	// 又敲了一个字）——`sel` 跟着 `items` 走，`items` 每帧重建。
	nav suggestNav
	// feed 是「动态更新红点」的 5 分钟节奏。假时钟在 navbar_feed.go。
	feed *feedPoller
	// hist 是搜索历史。没挂上盘时是内存里的一份（见 searchhistory.go）。
	hist *searchHistory

	// collection 是歌单内容页（`/collection/{id}`）此刻的那一份状态。
	// 换容器就整个换掉，见 `collectionFor`。
	collection *collectionPage

	// lyric 是歌词区自己那一摊：滚动位置、上一帧量到的两个框、正在滚向哪一句、
	// 以及右下角那两个浮层开着没有。见 lyrics.go。
	//
	// ⚠️ **逐窗口一份**（同 rateOpen / drawerOpen 的理由）：两个窗口画的是同一
	// 首歌，但歌词滚到了哪儿是各人各眼的事——迷你播放器窗口停在用户上次看到的那
	// 一句，主窗口跟着歌往前走，这才是对的。
	lyric lyricsView

	// fullLyric 是**满屏播放器那一屏**的歌词区自己那一摊。
	//
	// ⚠️ **不是 `lyric` 那一份**：同一首歌，迷你播放器那一页和满屏这一屏都画
	// 它的歌词，而「滚到了哪儿」是各人各眼的事——共用一份的话，在满屏里翻一下
	// 歌词，迷你播放器那一页也跟着被拽回去（反过来也一样）。
	fullLyric lyricsView

	// miniCurtain 是**迷你播放器那个卷帘**自己那一摊：开着没有、动画走到哪儿、
	// 目标高度、以及这一帧窗该有多高。见 minicurtain.go。
	//
	// ⚠️ **它是迷你那个外壳的**（不是主窗口那个）：卷帘只画在迷你窗里，而
	// 迷你窗是**另一个 `Shell` 实例**。
	miniCurtain miniCurtainState

	// miniCurtainWork 是**卷帘高度按哪块工作区算**。
	//
	// ⚠️ **零值 = 「问真的」**：生产路径走的是 `mygo.Screen.DisplayMatching(win)
	// .WorkArea`（那一块是那扇窗所在的显示器的工作区）。
	//
	// ⚠️ **它是给无头测试用的**：`mygo.Screen` 头上有 `needsApp`
	// （`mygo/app.go:128`），应用没 ready 的时候调它**直接 panic**，而无头
	// Tester 里压根没有应用。所以那一档把工作区摆进来——而「卷帘不该长出
	// 工作区」这件事本身是纯逻辑（`miniCurtainHeight`），单测断的是那一个
	// 函数。
	miniCurtainWork mygo.Rectangle

	// miniWin 是**迷你播放器这一扇窗**的那层接口（生产实现是 `*mygo.Window`）。
	//
	// ⚠️ **它为什么存在**：卷帘要改的是**窗的原生尺寸**，而无头 Tester 里**没有
	// 真窗口**（`mygo.NewWindow` 在应用没 ready 时直接 panic，
	// `mygo/window.go:382`）。于是「关窗之前把窗高改回 84 ⇒ `StateKey` 落盘
	// 的是 320×84」这条**在无头那一档量不到**。
	//
	// ⇒ 抽这一层接口，测试实现是一个**假窗**（记住最后一次 `SetSize`，能手动
	// 触发 `OnClose`）。这样「关窗钩子有没有把高度改回 84」就变成**可测的**
	// ——而**删掉那个钩子，这条用例必须红**。
	//
	// ⚠️ **别把 `s.win` 的类型整个换掉**：`s.win` 在十几处被当 `*mygo.Window`
	// 用（`platform.RestoreFromBackground(s.win)` 那一类），换类型会波及一大片
	// 与这一票无关的代码。所以这里只抽**迷你那一扇**要的那几样。
	//
	// ⚠️ **零值 = 「还没有窗」**：迷你窗建出来之前（`ensureMiniWindow` 排进
	// `WhenReady` 之前）它就是 nil，而那一档要的是「窗高这一层逻辑对不对」。
	miniWin miniWindow

	// miniDisplaysOff 是「显示器变了」那个订阅的**退订句柄**（票 #555）。
	//
	// ⚠️ **它为什么必须留着**：那个订阅是**全局**的（`mygo.Screen` 上的一
	// 个回调列表），而迷你窗会开开关关——不摘的话，每开一次就多留一个回
	// 调，而那个回调还**拿着这一扇窗**（窗关了它照样跑，每来一次显示器
	// 变化就对着一个已经关了的窗调 `SetPosition`）。
	//
	// ⚠️ **零值 = 「没订阅」**：假窗那一档压根不订阅（无头环境里没有系统
	// 通知），而真窗那一档是在 `attachMiniWindowTo` 里装的、在 `OnClosed`
	// 里摘的。
	miniDisplaysOff func()

	// miniAppActiveOff / miniAppResignOff 是「应用成/退前台」那两个订阅的
	// **退订句柄**（理由同 `miniDisplaysOff`）：`mygo.App` 上的回调列表是
	// 全局的，而闭包各自**拿着这一个外壳**——不摘的话每开一次迷你就多挂
	// 两条，而它们跑的时候窗可能已经没了。
	//
	// ⚠️ **零值 = 「没订阅」**：假窗那一档不订阅（无头环境里没有应用），
	// 真窗那一档在 `attachMiniWindowTo` 里装、在 `OnClosed` 里摘。
	miniAppActiveOff func()
	miniAppResignOff func()

	// miniDisplays 是「这一刻有哪些显示器」那一问（**nil = 问真的**）。
	//
	// ⚠️ **它是给无头测试换掉的**（票 #555）：生产那一档问 `mygo.Screen`，
	// 而 `mygo.Screen` 头上有 `needsApp`（`mygo/app.go:128`）——应用没
	// ready 的时候调它**直接 panic**，而无头 Tester 里压根没有应用。
	//
	// ⇒ 于是「显示器变了之后窗被夹回可见区域」这一整条**生产路径**在无头
	// 那一档也走得通：测试把一块假的显示器列表摆进来，而**生产那些函数
	// 一个都不改**。
	miniDisplays func() []mygo.Display

	// miniCursor 是「指针现在在哪儿」那一问（**nil = 问真的**）。
	//
	// ⚠️ **理由同 `miniDisplays`**：无头那一档问不到系统。
	miniCursor func() (mygo.Point, bool)

	// miniCurtainWantsKey 是「卷帘展开着，而这一扇窗还没拿到键盘」那一档。
	//
	// ⚠️ **它为什么存在**：展开的那一下要把键盘抢到这一扇窗上（见
	// `miniCurtainActivate`），而那一抢**两步**里每一步都可能落空：
	// `activateIgnoringOtherApps:` 是**异步**的（系统给别的应用一个
	// 「别抢回去」的机会），而 `makeKeyAndOrderFront:` 只在**应用已经是
	// 前台**的时候才把这一扇变成 key 窗口。
	//
	// ⇒ 实测（2026-10-27 真机，评审场景）：**四轮里有一轮**点封面之后应用
	// **压根没被激活**（`active=false`），于是那一轮 Esc 到不了这一扇窗。
	// 而它**不是每次都失败**——所以「多试几次」不是办法。
	//
	// ⇒ 这一格是那个**兜底**：`mygo.App.OnDidBecomeActive` 那一档会看到
	// 「应用真的成了前台，而这一扇还不是 key 窗口」⇒ **再抢一次 key 窗口**。
	// 那时候应用已经是前台了，`makeKeyAndOrderFront:` 这一句**一定**成。
	miniCurtainWantsKey bool

	// miniCurtainAppActive 是「应用此刻是前台吗」（票 #307 修 F1）。
	//
	// ⚠️ **它管的是「还要不要重试激活」**：`activateIgnoringOtherApps:` 不是
	// 每次都成（评审实测：点封面之后应用压根没被激活），所以要**失败了就
	// 再试**——而「再试」只在**应用还没成前台**的时候才有意义。
	//
	// ⚠️ **它由两个应用级回调维护**：`OnDidBecomeActive` 置真、
	// `OnDidResignActive` 置假（见 `attachMiniWindowTo`）。
	//
	// ⚠️ **零值是「不是前台」**：应用刚起来、还没拿到过前台时它就是假——而
	// 那正是**该重试**的那种情况。
	miniCurtainAppActive bool

	// miniCurtainFocus 是「把键盘抢到迷你窗这一扇」那一档的状态（票 #307 修
	// F1）。
	//
	// ⚠️ **它为什么是一份而不是三个散字段**：`need` / `done` 这两位是**一对**
	// ——「点封面那一刻应用**不是**前台」才需要重试，而「**已经激活过**了」
	// 就收手。分开写的话很容易写成「用户自己切走 ⇒ `active` 变假 ⇒ 又开始
	// 重试 ⇒ **把用户从他自己那件事上拽走**」。
	miniCurtainFocus miniCurtainFocusState

	// miniLyric 是**卷帘里那个歌词区**自己那一摊（滚动位置、上一帧量到的两个
	// 框、正在滚向哪一句）。
	//
	// ⚠️ **不是 `lyric` 那一份，也不是 `fullLyric` 那一份**：三处画的是同一首歌
	// 的同一份歌词，而「滚到了哪儿是各人各眼的事」——共用一份的话，在满屏里翻
	// 一下歌词，迷你窗的卷帘也跟着被拽回去（反过来也一样）。理由同
	// `fullplayer_lyrics.go` 的文件头那一段。
	miniLyric lyricsView

	// lyricSearch 是「搜索歌词」和「歌词预览」那两个弹窗自己那一摊：搜索框里
	// 正在敲的字、待发的那一次搜索、切在哪个源、候选表。见 lyricssearch.go。
	//
	// ⚠️ **逐窗口一份**（同 rateOpen / drawerOpen 的理由）：两个窗口画的是同一首
	// 歌，可「正在敲的是哪个词、切在哪个源」是各人各眼的事。
	lyricSearch lyricSearchUI

	// folderEdit 是「新建 / 修改收藏夹」那个弹窗（folderedit.go）。
	// nil 表示从没开过。
	//
	// ⚠️ 挂在窗口上而不是每帧新建：表单里每一个字段都是用户敲的，
	// 下一帧没了就等于用户敲一个字丢一个（铁律一）。
	folderEdit *folderEdit

	// folderSelect 是「把这一首放进哪些收藏夹」那个弹窗（folderselect.go）。
	folderSelect *folderSelect

	// likeBind 是「给喜欢找一个专属歌单」那个弹窗（likedbind.go）。
	// likePending 是「正在替哪一首办绑定」——绑定三档走完都要把它放进
	// 新绑的格子；从设置进来换绑定时它是 nil（只换绑定不收歌）。
	likeBind    *likeBind
	likePending *likePending
	// likeIntent 是**最近一次**用户点喜欢的目标（按内容身份比）。缺 Sid 的
	// 那一趟要问 avid，问回来可能比下一次点击还晚；拿它挡住旧目标，不许旧
	// 解析结果把新 pending 顶掉。
	likeIntent app.Item

	// resolveCallbacks 是「问 avid 那一趟」的回调表：key 是发出那一趟
	// 领的号（`app.ResolveFavoriteID` 的返回），值是这一趟的 done。
	// 结果从邮箱（`app.TakeFavoriteResolution`）回来时对号去跑——
	// **只由界面线程读写**（`viewFolderDialogs` 的 flush 在那里取走它）。
	resolveCallbacks map[uint64]func(app.Item, error)

	// folderDelete 是侧栏收藏夹「删除」那个二次确认要跨帧活着的状态
	// （sidebar_favorites.go）。
	//
	// 零值是「没在问」。和 folderEdit 一样只能由界面线程读写（铁律一）。
	folderDelete favoriteDeleteAsk

	// leave 是「刚被删掉的那个容器，等下一帧在界面线程上走开」那一个交接槽。
	//
	// ⚠️ **它带锁，是因为写它的是后台 goroutine**：删收藏夹那一趟跑在那边
	// （`app.DeleteCollectionFolder` 立刻返回），而 `navigate` 和
	// `s.collection = nil` 都只能由界面线程动（铁律一）。直接在回调里调，
	// `-race` 会报，而真机上的症状是「点删除有时候跳、有时候不跳」。
	leave pendingLeave

	// dynLikes 是动态卡片上「赞」的那一份状态（dynamiccard.go）。挂在壳上
	// 而不是页面状态里：动态流和 UP 空间是两个页面，但同一条动态在两边是同一
	// 个赞——放两份的话，用户在动态流赞完、切到那个 UP 的空间里看到的是没赞。
	dynLikes dynLikes

	// coverPick 是「后台把那个封面文件读出来、解好了」的那个交接槽。
	// 带锁，写它的是后台 goroutine、读它的是界面线程（见 folderpick.go）。
	coverPick coverPick

	// pickImage 是「弹文件框选一张封面图」那个**接缝**（folderpick.go）。
	//
	// ⚠️ 真实现要去系统里弹面板，而那一条在无头 Tester 里会 panic（`mygo`
	// 的 needsApp：`mygo.App.Run` 没跑过）。测试建完外壳换成桩，于是
	// 「选中的图有没有被解码、有没有被裁成 16:9」能自动验。
	//
	// ⚠️ **和上面那个 `picker`（pathPicker）是两回事，别合成一个**：那一个挑
	// 的是「一条路径」（下载目录、FFmpeg），要的是标题加一句问话；这一个挑
	// 的是「图片」，要的是**格式白名单**。合并的话有一边要带一个它不用的参数，
	// 而那个参数以后会有人传错。
	pickImage func(*mygo.Window) ([]string, error)

	// pickAudio 是「弹文件框选音频」那个接缝（playbar.go 的 pickAndEnqueue）。
	// 理由和 pickImage 一样：真实现要系统事件循环，无头测试里调不了。
	pickAudio func(*mygo.Window) ([]string, error)

	// keys 是快捷键。和 hist 一样是单独一份文件（见 shortcuts.go）。没挂上盘时
	// 是内存里的一份：设置页照常能录，只是关掉之后不记得。
	keys *shortcutKeys
	// onShortcut 是「这条命令要做的事」，默认是 runShortcut（见 shortcut_dispatch.go）。
	//
	// 做成字段是为了能替掉它：真的那一份要音频设备（`App.Toggle` 在没有播放器时
	// 什么都不做），而「按了键之后走到哪一条命令」这件事在无头 Tester 里完全量得到
	// ——测试换成一个记 id 的函数就行。
	//
	// ⚠️ 应用内分发（viewShortcuts，帧里）和全局分发（syncGlobalShortcuts 登记的
	// 回调，主线程上）**走的是同一个它**，所以两条路测到的是同一段代码。
	onShortcut func(id string)
	// hotkeys 是「向系统登记一个全局快捷键」的那一半，见 shortcut_global.go。
	// 做成字段是为了能替掉它（理由和 autostart / pickImage 一样）。
	hotkeys globalShortcutService
	// recording 是设置页上**正在录**的那一格，零值表示没有在录。
	//
	// 🔴 它同时是「焦点在哪一格」：`FocusBind` 把两者绑成同一件事，所以这一格
	// 必须可比较（见 shortcutSlot）。别在这里加指针或者切片——加了会让
	// FocusBind 直接 panic，而那条 panic 说的是「需要可比较的值」，和真因隔得
	// 十万八千里。
	recording shortcutSlot
	// rejected 是「刚才按的那个键不能录成快捷键」的那一格，描红用。按下一个合法
	// 的键或者按 Esc 就清掉——红色停在屏幕上不动的话，用户会以为那里出了什么
	// 错，而它其实只是「刚才那一下没录上」。
	rejected shortcutSlot
	// recorderShown 是「上一帧画没画快捷键录制格」，由 viewShortcuts 每帧读一次再
	// 清掉、由 settingsShortcuts 画到时置回来。
	//
	// 它是为了兜住一件必须兜住的事：**`recording` 不能永远成立**。它一成立，
	// 窗口这一帧一个组合键都不登记（见 viewShortcuts 的注释），而用户是**看不到**
	// 「为什么现在按什么都不响」的。所以那一页不画了就把它收掉。
	recorderShown bool
	// registeredFor 是「上一次把全局快捷键登记到系统上时的录制状态」。它变了就得
	// 重新登记：录制期间全局那几个组合键必须从系统上撤下来（Carbon 热键到不了
	// 焦点上的元素，见 shortcut_global.go），退出录制之后又要回来。
	//
	// 由 syncGlobalShortcuts 自己写，viewShortcuts 只读。
	registeredFor shortcutSlot

	// settings 是设置页自己那一摊：切在哪个 Tab。建在 Shell 上而不是每帧新建，
	// 理由和 home 一模一样：切走再切回来要停在原来那一格上。
	settings settingsPageState

	//
	// ⚠️ **独立一格，不借 `s.settings.scroll`**：`settingRect` 那一族测试和
	// 「滚到哪儿记哪儿」写的都是 settings 那一份——借过来的话皮肤页一滚，
	// 设置页的滚动位置跟着跑（两页是**同一处记忆**是不对的）。

	// stats 是听歌统计页自己那一摊：看哪一档、那份快照、Top 那两张表的状态。
	// 见 stats_page.go。
	//
	// ⚠️ 建在 Shell 上而不是每帧新建：那两张表是 `ui.ListState`，它记着滚动
	// 位置和选中行，新建等于每帧回到顶上。
	statsPage statsPageState

	// update 是更新弹窗自己那一摊，见 update_dialog.go。
	//
	// ⚠️ 它挂在 Shell 上而不是 `App` 上，所以**每个窗口各有一份**。今天这个
	// 应用只有一个窗口（`openWindow` 的注释写着「绝不开第二个」），于是「这一份」
	// 和全局的那一份是同一件事。写成这样是为了**将来**：真开了第二个窗口，弹窗
	// 在哪个窗口开着就是个该由那个窗口自己回答的问题，而更新器那一摊状态仍然
	// 只有一份（它在 `App` 上）。
	update struct {
		// wanted 是「用户按了检查更新 / 有更新可看，弹窗该开」。
		wanted bool
		// checkPending 是用户主动检查后，等待结果决定是否自动打开弹窗。
		checkPending bool
		// checkObserved 记录检查已经进入后台执行，避免点击当帧的 Idle
		// 结果把 pending 提前清掉。
		checkObserved bool
		// checkBaseline 是点击前的上次成功检查时间，用来识别检查在两帧
		// 之间快速完成的情况。
		checkBaseline time.Time
		// notes 是渲染更新日志的那份 markdown 选项。**建一次存着**：
		// `markdown.Options` 里有一张图片缓存表（`images sync.Map`），每帧新建
		// 等于每帧丢掉缓存，而更新日志是在下载中反复重画的那一块。
		notes *markdown.Options
		// scroll 是更新日志那一段的滚动位置。换一版更新日志要回到顶上。
		scroll ui.ScrollState
		// shownNotes 是上一帧画的是哪一版日志，用它认出「换版了」。
		shownNotes string
	}

	// about 是「关于」面板自己那一摊，见 about.go。
	//
	// ⚠️ 它挂在 Shell 上而不是 `App` 上，理由和下面那个 `update` 一样：
	// 面板是**画在某一扇窗里**的东西，而状态归那一扇窗。
	about struct {
		// wanted 是「用户按了应用菜单里「关于布丁音乐」，面板该开」。
		//
		// ⚠️ **它不是「菜单开着」**：菜单是系统画的，MacOS 上点菜单项的那一下
		// 是系统的事件，我们只知道自己被点了——所以这里记的是「该开面板了」，
		// 画不画、什么时候画，由界面这一层每一帧自己决定。
		wanted bool
	}

	// picker 弹系统文件框挑路径（下载目录、FFmpeg）。做成字段是为了能替掉它：
	// 真的那一份要过事件循环，无头 Tester 里没有事件循环，不替掉就只能等上真
	// 系统才验得到「选回来写进设置」这条链。和 autostart 同一个道理。
	picker pathPicker

	// crash 是上一帧 panic 到的东西，非 nil 时这一帧画错误页。
	//
	// ⚠️ 它记的**不只是 panic 的值**：还有崩在界面的哪一块（`where`）和当时
	// 在看哪一页。用户要拿这句话去跟开发者说，而「界面出错了」这句话谁也复现
	// 不出来——「崩在侧栏」和「崩在这一页的列表」是两件完全不同的事。见 crashInfo。
	crash *crashInfo

	// lastFeedbackURL 是上一次点「反馈」要去的地方。见 openFeedback 的注释。
	lastFeedbackURL string

	// upSpaces 存着每个 UP 的空间页状态，键是 mid（见 upspace.go）。
	//
	// **只由 view 在主线程上读写**：它是一个普通的 map，没有锁——
	// 界面状态是主线程单点写入的（铁律一），后台那一条线只往 upSpace.box
	// 那个**带锁的信箱**里投，不碰这张表。
	upSpaces map[int64]*upSpace
	// upSpacesLRU 是 upSpaces 的访问序（最旧的在前），给 upSpaceCacheCap
	// 封顶用。和 upSpaces 同一线程规则：只由 view 读写。
	upSpacesLRU []int64

	// feedPage 是「用户动态」那一页的状态（见 dynamicfeed.go）。只有一个，
	// 因为这一页没有参数。
	feedPage *dynamicFeed

	// qrBitmap 是当前那张二维码的位图，qrFor 是它对应的那张二维码。
	//
	// **只由 view 读写**（view 永远跑在主线程上），所以没有锁。
	// 键是指针：换了一张码就换一个，自动重建那张 GPU 纹理。
	// 见 login.go 的 qrImage。
	qrBitmap    *ui.Bitmap
	qrDimBitmap *ui.Bitmap
	qrFor       *bili.Code

	// loginAfter 是「登录成功了该去哪」——进登录页时写进去，登录成功时兑现。
	//
	// ⚠️ **空串 = 首页**（`homePath`）：用户 2026-10-25 原话是「登录成功后应该
	// 提示并且回到首页」。从「用户动态」那一路进去的写 `dynamicFeedPath`。
	//
	// ⚠️ **它记的是「进登录页那一次」的承诺**：进登录页时写，登录成功时读出来
	// 用掉，然后清空（见 `goLogin` / `finishLogin`）。
	//
	// **只由界面线程读写**（进登录页和登录成功都在主线程上）。
	loginAfter string

	// lastLoginPhase 是**上一帧**的登录相位。
	//
	// 它是「**刚刚**登录成功那一次」的判据（见 `syncLoginSuccess`）：登录成功
	// 是异步的状态变化，而界面是每帧重画的——只看「现在是已登录」的话，那
	// 一下会**每帧做一次**。
	//
	// **只由界面线程读写**（就在那一层里）。
	lastLoginPhase app.LoginPhase

	// loginAutoStarted 记住当前这次进入登录页是否已经自动申请过二维码。
	// 登录页的某些测试外壳会每帧重新 Push 同一路由，不能只靠 pageJustShown
	// 判断，否则会每帧取消并重启登录轮询。
	loginAutoStarted bool
	// loginAutoDisabled 仅供无头测试控制显式登录时序。
	loginAutoDisabled bool

	// quitting 是「已经进了退出流程」，只由 OnBeforeQuit 置位（主线程）。
	//
	// 存在的理由是退出流程本身要靠关窗口走完：框架的 prepareQuit 遍历窗口
	// 挨个 close。所以「关掉窗口时怎么办」这个设置在退出途中必须让路，否则
	// ⌘Q 会变成「退出不了」。见 planWindowClose。
	quitting bool

	// autostart 是「开机自启在系统上的那一份」，见 lifecycle.go 里的说明。
	autostart autoStartService

	// closeOption 是最近一次从设置里读到的「关闭窗口时怎么办」。
	//
	// ⚠️ 缓存是因为关窗口时的先后顺序：OnClosed 里会调 CloseSettings，那会把
	// 设置的挂载摘掉；之后 `SettingsSnapshot()` 返回的是 DefaultSettings("")
	// 而不是用户的设置（默认 hide）。而「窗口全关」那个回调恰好跑在 OnClosed
	// 之后，于是现去问设置只会读到默认值，选了「直接退出」的用户点了关闭进程
	// 却不退出。缓存绕开这个顺序，见 installLifecycle 里的注释。
	closeOption app.CloseWindowOption

	// tray 是通知区域的图标。**三个平台都有**（macOS 上是菜单栏图标，
	// 见 platform.TraySupported）。nil 表示建失败了。
	//
	// 句柄留着是为了不让它被回收：托盘图标的生命周期挂在它上面，GC 收走之后
	// 通知区域里那一个格子就没了，而界面这边看不出任何异样（见 tray.go）。
	tray *mygo.Tray

	// menu 是应用菜单（**只有 macOS 上有**，见 installMenu）。nil 表示这个平台
	// 不装菜单，或者还没装。
	//
	// ⚠️ **留着它是为了运行期刷新**：菜单里的勾选态和可用态（播放模式、显示
	// 模式、侧栏折叠、迷你窗开着没有、当前有没有歌）要跟着状态变，而菜单是
	// 系统画的、不在窗口的画面里——那些状态变了之后得我们伸手去改
	//（`MenuItem.SetChecked` / `SetEnabled`），见 refreshMenuChecked。
	menu *mygo.Menu

	// menuState 是「菜单上那些勾选态」在**上一次刷新时**的样子。
	//
	// ⚠️ **它是用来「比一遍再改」的**（见 refreshMenuChecked）：框架的
	// `SetChecked` 每次都要往主线程投一个任务，而刷新是每帧调一次的——
	// 不比一遍就是每帧一次无谓的跨线程往返。
	menuState menuState

	// trayMenuRef 是状态栏图标那一份菜单。**只建一次**（`installTray`），
	// 留着是为了**运行期刷**它里面「正在播放」那一行——见 refreshTrayMenu。
	//
	// ⚠️ 可以是 nil：托盘建失败了（或者这个平台没有托盘）。
	trayMenuRef *mygo.Menu

	// trayState 是状态栏菜单上那些会变的东西在**上一次刷新时**的样子。
	//
	// ⚠️ **它是用来「比一遍再改」的**（见 refreshTrayMenu）。
	trayState trayState

	// dockMenuRef 是 macOS Dock icon 右键那一份菜单（**只有 macOS 有**）。
	// **只建一次**（`installDockMenu`），留着是为了运行期刷可用态——见
	// `refreshDockMenu`。
	//
	// ⚠️ Windows 那半边不在这儿：JumpList 是「设一次就不管」的清单
	//（`installJumpList`），不用留引用。
	dockMenuRef *mygo.Menu

	// dockState 是 Dock 菜单上那些会变的状态在**上一次刷新时**的样子。
	// ⚠️ **它用来比一遍再改**，理由见 refreshDockMenu。
	dockState dockMenuState

	// media 是系统媒体会话，由 main 那边 MountMedia 递过来（见 media_mount.go）。
	//
	// ⚠️ 可以是 nil：那一次 `media.New` 没装上（`Available()` 是 false）。
	// bindMedia 判的就是这个——挂不上系统会话不该拦住开窗口，而 bindMedia
	// 在 `ensureWindow` 里，那个位置**不能**因为一个加分项开天窗。
	media *media.Session

	// mini 是迷你播放器那个窗口的外壳，nil = 没开。见 miniplayer.go。
	//
	// ⚠️ **只有主窗口的外壳有它**：两个窗口是互斥的（Biu 就是主窗口 hide() +
	// 开 mini），所以迷你窗口自己不会再开第二个。而迷你窗口那一侧靠 `main`
	// 指回来，关掉自己之后把主窗口的 `mini` 清成 nil。
	mini *Shell

	// notch 是刘海窗那个外壳，nil = 没开。见 notch.go。
	//
	// ⚠️ **只有主窗口的外壳有它**：刘海窗自己不再开第二个（同 `mini`），
	// 而它那一侧靠 `main` 指回来，关掉自己之后把主窗口的 `notch` 清成 nil。
	notch *Shell

	// desktopLyrics 是桌面悬浮歌词窗口外壳，nil = 没开。见 desktop_lyrics.go。
	// 仅挂在主窗口外壳上；子外壳通过 `main` 指回主外壳。
	desktopLyrics *Shell
	// dlWin 是桌面悬浮歌词窗口的窄接口（无头测试可用假窗验证点击穿透与关窗）。
	dlWin desktopLyricsWindow
	// dlWinPassing / dlWinPassingKnown 缓存已下发的点击穿透态，避免每帧重复跨桥调用。
	dlWinPassing      bool
	dlWinPassingKnown bool
	// dlCachedOpen / dlCachedLocked 缓存桌面歌词开关与锁定态，供菜单每帧零分配刷新。
	dlCachedOpen   bool
	dlCachedLocked bool
	// dlFallbackActive / dlFallbackLines 在未挂载 SettingsStore 的单测中兜底保存切换态。
	dlFallbackActive bool
	dlFallbackLines  int

	// miniCompact 记着迷你播放器当前处于「极简条」（true）还是「卡片态」（false）。
	miniCompact bool

	// notchSt 是刘海窗自己的开合状态（开/收、进出时间、tap 报上来的指针）。
	// 它长在**每一个外壳上**——主窗和刘海窗各有一份，但只有刘海那个外壳
	// 的那份真被用（`notchTick` 读写的就是它）。
	notchSt notchShell

	// notchPollStop 是刘海窗那个「指针在不在刘海区」轮询的停掉动作
	//（`every` 给的）。刘海窗关掉时调它（`attachNotchWindow` 的 OnClosed）。
	notchPollStop func()
	notchPollMu   sync.Mutex

	// main 是「我是被主窗口开出来的那个」这条边，只在迷你窗口那一侧有值。
	// 见 `attachMiniWindow`。
	main *Shell

	// shared 记着「封面缓存、快捷键和搜索历史是**主窗口那一份**」，不是自己开的。
	//
	// ⚠️ 它管的是**收尾**：那几样各自有一份后台资源（封面缓存有 writer 和解码
	// worker，快捷键 / 搜索历史有写盘循环），而它们此刻**属于另一个外壳**——
	// 迷你窗口关掉时把主窗口那份 `Close()` 了，主窗口后面在设置页改快捷键就再也
	// 落不了盘（症状是「设置页改了，重启之后没记住」，而界面上看不出异样），
	// 封面缓存关掉之后主窗口的新封面永远停在占位。
	// 详见 `adoptShared`。
	shared bool

	// localWakeRemove 是摘掉那一条「本地库变了」唤醒的动作（`App.AddLocalWake` 给的）。
	//
	// 🔴 **必须摘**：`New` 每建一个外壳就登记一条，而迷你窗口是「进/退迷你来回新建
	// 外壳」——不摘的话那个列表单调增长，每扫一遍本地库就多走一趟空转。
	// 只由 `App.Close()`（进程退出）才清空，那时已经太晚了。
	localWakeRemove func()

	// wakeRemove 是摘掉这一条唤醒句柄的动作（`App.AddWake` 给的）。
	//
	// 🔴 窗口真关掉时必须调：`App` 那边挨个叫醒，而摘掉的那一条调了是 no-op
	// （`wakeHandle` 内部是窗口的弱引用），不摘不致命，但「进迷你 / 退出迷你」
	// 来回十次之后那个列表就有十条，每改一次状态就多走十趟空转。
	wakeRemove func()

	// toggleMini 是迷你窗口上那个「退出」键要调的东西（= 主窗口的
	// `toggleMiniPlayer`）。做成字段是为了能替掉它：无头 Tester 里没有事件循环，
	// 真窗口在测试里也建不出来，所以「点那个键之后两个窗口会不会换」只能靠它
	// 量（和 autostart / pickImage 同一个道理）。
	toggleMini func()

	// miniScrub / miniHeld 是迷你窗口上那条进度条自己的一份。
	//
	// ⚠️ 它和上面那 `scrub` / `held` **不是同一扇窗的**：`scrub` 挂在主窗口那个
	// 外壳上，迷你窗口是**另一个外壳**（另一个 `Shell` 实例），天然各有一份，
	// 两个窗口的拖动不可能串到对方。所以这一对不是「防串」，而是和
	// `fullScrub` / `fullHeld` 同一个理由：一条进度条的值和「按住没有」是**它自己
	// 的**状态，写在别的名字底下，下一个人读 `scrub` 会以为那是唯一的那个。
	//
	// 真正会串的是应用层那一个：`ScrubStart`/`ScrubEnd` 是 `App` 上的全局方法，
	// 谁按都调它那一个（见 `viewMiniProgress` 那句「按住的时候值归用户，松手才
	// seek」——那一半就靠这对标记守住）。
	miniScrub float64
	miniHeld  bool
	// miniPressX / miniPressPos 是迷你进度条按下去那一帧的记账
	// （和播放条那一对同一个用途，见上面 scrubPressX）。
	miniPressX   float32
	miniPressPos time.Duration
	// notchScrub / notchHeld 是**刘海窗那条**进度条自己的一份。它和
	// `miniScrub` 同一个理由（见上面那段）：刘海是另一个外壳，两个窗
	// 的拖动天然各记各的；会串的 `ScrubStart`/`ScrubEnd` 那一半靠这对
	// 标记守住。
	notchScrub float64
	notchHeld  bool
	// notchPressX / notchPressPos 是刘海进度条按下去那一帧的记账。
	notchPressX   float32
	notchPressPos time.Duration
	// builds 记着「各个界面一共建了几遍」。**给测试看的**（见 builds.go 与
	// framebudget_test.go）：「一帧建两遍」是静默的坏处——画面上看着没差，
	// 而帧成本翻倍。
	builds buildTally

	// closed 记着这个外壳收过尾了。它是**「关掉之后不许再装定时器」那道闸门**，
	// 不是「收尾只走一遍」——`Close` 可以重复调，而底下每一项各自幂等。
	//
	// 为什么要有这道闸门：三个装定时器的地方（`feed.arm`、`armNotFound`、
	// `syncSearchWatch`）都是**每帧**都会到的，而 `Close` 收掉的是**某一个**已经
	// 装上的定时器。关掉之后只要还有一帧画到（无头 Tester 里 `Close` 之后再
	// `Frame()` 就会），它们就会再装一个，而那一个没人收。真窗口里 OnClosed 之后
	// 不再有帧，可这条不该靠「恰好不会」来对。
	//
	// 只由 `Close` 写。不用锁：它只在主线程上被读（view 跑在主线程），而
	// `Close` 也在主线程（窗口的 OnClosed、测试的 t.Cleanup）。
	closed bool
}

// New 建一个窗口外壳，绑在状态 a 上。
//
// ⚠️ 封面缓存的唤醒在这里装，不在 Attach 里：注册的是这个外壳自己的唤醒句柄，
// 跟窗口没有关系（wakeHandle 内部只存 Context 给的服务句柄，窗口关了自动失效）。
// 放在 Attach 的后果是：那条注册只有真能建窗口时才发生，无头 Tester 永远碰不到，
// 「建了外壳却忘了注册唤醒 → 图下完之后界面停在占位」这个 bug 就没有任何测试
// 钉得住（实测：只投递不唤醒 = 0 帧刷新）。**每个窗口一个外壳，也就注册一次。**
//
// TestPlayBarCoverWakeRedrawsTheWindow 走的就是这一行。
func New(a *app.App) *Shell { return newShellWithImages(a, coverCacheDir()) }

// newShellWithImages 是 New 的本体。imagesDir 空 = 封面缓存只在内存里。
//
// ⚠️ 迷你窗口那一份用**空目录**：它建好之后马上就把封面缓存换成主窗口那一份
// （`adoptShared`）。要是先按真目录建一份，每进一次迷你就会白扫一遍缓存目录
// （建目录即启动清扫），还可能按自己刚扫出来的账删掉几个主窗口正在用的文件
// ——两个实例各有一本账，谁都算不准对方。
func newShellWithImages(a *app.App, imagesDir string) *Shell {
	s := &Shell{
		app:    a,
		router: newRouter("/"),
		clock:  realClock{},
		images: imgcache.New(imgcache.Options{
			Dir: imagesDir,
			// 封面字节也走全应用唯一的网络层：代理设置对它生效，超时保留
			// 缓存自己那一档（图等不起，和取色同一个道理）。
			Client: func() *http.Client {
				c := newCredentialTransport().Client(nil)
				c.Timeout = 15 * time.Second
				return c
			}(),
		}),
		autostart: systemAutoStart{},
		pickImage: pickImageFile,
		pickAudio: pickAudioFile,
		hotkeys:   nilGlobalShortcuts{},
		// 「看得见」的默认值（见 newWindowPresence）：无头 Tester 没有窗口，
		// 还没建出窗口的那段启动路径也一样——它们都得照常画动画。
		presence: newWindowPresence(),
		// 「这一扇窗看不看得见」那一个**活的**开关（见上面那个字段的注释）。
		// 零值必须是「看得见」——理由同 `presence` 那两句。
		visible: hover.NewVisibleFlag(),
		// 「系统交给我们的那个文件」那一句的状态（见 filenotice.go）。
		notice: newFileNotice(),
	}
	// 唤醒句柄问的是**这个外壳**的可见性（wake.go 的规则三）。
	s.wake.seen = s.presence.seen
	// 「立刻要一帧」那一半：生产上就是绕过可见性闸门地要一帧（理由见
	// `wakeHandle.invalidateNow`）。
	//
	// ⚠️ **绕过闸门是故意的**：这一句是「系统交给我们的文件被拒了」那一类
	// ——用户双击了访达里的一个文件，而**用户眼前那一扇窗可能正好是收着的**
	// （迷你开着的时候主窗口收着）。那时候这一帧要是不画，那句话就还不在
	// 画面上——而用户切回来的时候才看见（或者看不见）。
	//
	// ⚠️ **无头环境里换成 Tester 的 `Frame()`**：框架的 `invalidate` 只置一个
	// 标记，Tester 要有人叫它才画（`mygo/ui/headless.go`）。所以测试基座
	// 把这一格换成 `tt.Frame()`（见 `shelltest_test.go`），于是「那句话在画面
	// 上」在测试里当场成立。
	s.repaint = s.wake.invalidateNow
	// 热词轮换那一摊的唤醒函数同理绑一次（方法值每帧现取就是每帧一次堆分配，
	// 理由见 navbar_hotword.go 文件头）。
	s.hotword.wake = s.wake.invalidate
	// 快捷键那两条路的动作都落到它。方法值在这儿绑一次就够：runShortcut 只碰
	// s.app 和 s.router，两个都是建好之后就一直在的。
	s.onShortcut = s.runShortcut
	s.imagesWakeRemove = s.images.AddWake(s.wake.invalidate)
	// 首页自己那一摊要在建好之后才有（它要用封面缓存），所以接在 images 后面。
	// 操作接在应用状态上、提示接自己的 Toast，接法见 widgets/list 的 AppActions。
	s.home = newHomePage(s.images, s.listActions(), s.wake.invalidate)
	// 首页那一摊的取数接线（每日推荐 / 本周最热 / 新歌速递 / 最近播放 + 昵称）：规则见
	// homepage_feed.go。这里只递「要拉什么」，不管什么时候拉。
	s.home.initLoads(homeLoads{
		mounted: func() bool { return s.app.RecommendOf().Mounted() },
		feed: func(ctx context.Context, tab, page int) ([]app.RecommendItem, int, error) {
			return s.app.RecommendOf().Feed(ctx, tab, page)
		},
		newMusic: func(ctx context.Context) ([]app.RecommendItem, int, error) { return s.app.RecommendOf().NewMusic(ctx) },
		trend:    s.app.RecommendOf().ChartTrend,
		nickname: func(ctx context.Context) string {
			nav, err := s.app.AccountNav(ctx)
			if err != nil {
				return ""
			}
			return nav.Name
		},
		selfMid: s.app.SelfMid,
		wake:    s.wake.invalidate,
	})
	// 下载记录页同理（downloadlist.go）：两个「打开」接系统那一份，它们在无头
	// Tester 里会 panic，测试建完外壳就换成记动作的桩；记录那一条接应用层。
	s.downloads = newDownloadsPage(a.DownloadSnapshots, systemOpenDir,
		mygo.Shell.ShowItemInFolder, systemOpenLink)
	s.downloads.snapshotListFn = a.DownloadSnapshotList
	s.downloads.rowsFn = nil
	s.downloads.tip = s.tip
	// 本地音乐页同理。⚠️ 传进去的唤醒是 `s.local.invalidate` 而不是
	// `s.wake.invalidate`：后台扫完了要把**所有画过这一页的窗口**都叫醒，
	// 只叫醒这一个外壳的窗口的话，另一个停在旧帧（铁律三）。
	// ⚠️ 用 `s.listActions()` 而不是 `list.AppActions(...)`：同一份列表操作给
	// 每一处用（见 folderpick.go 里那个函数）。本地文件收藏不了（`favTarget`
	// 只认在线的），所以「收藏」那一项在本地音乐这一页会走「说清楚为什么」
	// 那一支——那也是对的答案。
	s.local = newLocalPage(a, s.images, s.listActions(), s.addToast, s.pickDir, s.displayView)
	s.local.onDrop = s.handleFileDrop
	s.local.contentW = s.spaceContentWidth
	// 听歌统计那一页的状态。
	//
	// ⚠️ **两个选中行要显式给 -1**（理由见 `newStatsPageState`）：零值 0 会被
	// 当成「选中了第一行」，而那一行铺的主色底会让它自己画的字看不见。
	s.statsPage = *newStatsPageState()
	// 键盘交接（票 #245 的 E4）：这一页自己画列表（`ui.Table`），所以「登记这一页
	// 的方向键目标」和「焦点交回侧栏」得自己装进去——理由见 `localPage` 那两个
	// 字段的注释。
	s.local.focusSink = s.registerContentFocus
	s.local.focusSide = s.focusSide
	s.local.tip = s.tip
	// 「刚进这一页的第一帧」那一问（框架切页时会把焦点还给离开时有焦点的那个
	// 元素——这一页的「会展开的搜索」正是它，见 `Shell.pageJustShown`）。
	s.local.justShownFn = s.pageJustShown
	s.hist = newSearchHistory("")
	s.keys = newShortcutKeys("")
	s.picker = systemPathPicker{}
	// ⚠️ **唤醒那一路在这里就装好**（不是每帧装）：见 navbar_feed.go 里
	// `feedPoller.wake` 那一格——每帧装一次既是竞态，又会让第一帧发出的那一趟
	// 读到一个 nil 的唤醒（那个点于是要再等一个 5 分钟才亮）。
	s.feed = newFeedPoller(dynamicFeedInterval, s.askNewDynamics, s.askCatchUp, s.wake.invalidate)
	s.buildLibraryPages()
	// 搜索页那三个 Tab 各建一份分页列表。建在这里而不是第一次画到搜索页时：
	// 翻页列表要在**第一帧之前**就建好（它的滚动位置、翻页状态全在里头），
	// 等到画到那一页再建就是每进一次搜索页从头滚一次。
	s.search.init(s)
	// pageBody 是画页面内容的那一支：404 兜底 + 已经有内容的页（设置页）+ 每条
	// 路由自己的空状态，三样拼在 pageContent 里（router.go）。
	// sideBody 是侧栏那一支，搬去 sidebar.go 之后从那儿接进来。
	// navBody 是顶栏那一支，搬去 navbar.go 之后从那儿接进来。
	s.pageBody = s.pageContent
	s.sideBody = s.viewSide
	s.navBody = s.viewNav
	s.draw = s.guardAt("整帧", s.viewMain)
	// 本地音乐这一摊建好之后才能装唤醒回调（`AddLocalWake` 要一个能叫醒
	// **所有**画过这一页的窗口的函数，而那正是 `s.local.invalidate`）。
	//
	// ⚠️ **每个窗口建外壳都要登记一次**（`AddLocalWake` 是追加不是替换），
	// 而这一句在 `New` 里——所以迷你窗口建外壳时也会登记它那一条（它不画这一页，
	// 那一条是空转）。写成替换的话第二个外壳会把主窗口那条顶掉，症状是
	// 「后台扫完本地库之后主窗口再也不刷新」，而界面上看不出任何异样。
	//
	// 摘掉它的那一支存在 `localWakeRemove` 上，由 `closePerWindow` 调——迷你窗口
	// 「进/退」每回来回新建一个外壳，不摘的话那个列表单调增长。
	s.localWakeRemove = a.AddLocalWake(s.local.invalidate)
	// 播报也是**逐窗口**的一条登记：应用层那几件「后台发生了一件事」（播放失败、
	// 下载完成、歌放起来了）要把话送到每一扇窗，让它念给读屏软件听。
	//
	// ⚠️ **每个窗口建外壳都要登记一次**（和上面那条唤醒一样），而摘掉的那一支
	// 由 `closePerWindow` 调。
	s.announceRemove = a.AddAnnounce(s.announce)
	return s
}

// now 是界面层的「现在」。给那些要判「几天前」的地方用（投稿时间那一列）。
//
// ⚠️ **传 `s.now` 这个方法值，别传 `s.clock.Now`**：后者在取的那一刻就把
// 当时那个时钟接口定住了，而测试是在外壳建好之后才把 `s.clock` 换成假时钟
// 的——传值的话「今天 / 昨天」那一档永远跟着墙钟走。
func (s *Shell) now() time.Time { return s.clock.Now() }

// visibleFlag 是「这一扇窗看不看得见」那一个活的开关，**建好了就返回它**。
//
// ⚠️ **零值 Shell 也要能用**：仓库里有几处手搓 `&Shell{}`（测试里），而那一处
// 以前是能用的——所以这里**不假设它已经建好**：缺了就现建一个「看得见」的
// （零值必须是「看得见」，理由见 `hover` 那一包的 `frameVisible`）。
//
// ⚠️ **只在这一条路上建**（主线程）：`View` 和 `noteWindow` 都在主线程上
// （铁律一），而那两处是仅有的两个调用者。
func (s *Shell) visibleFlag() *atomic.Bool {
	if s.visible == nil {
		s.visible = hover.NewVisibleFlag()
	}
	return s.visible
}

// appName 是应用的名字。
//
// ⚠️ **只有这一处写着它**：窗口标题（`WindowOptions`）和侧栏左上角那个品牌字
// （`sidebar.go` 的 `viewSideBrand`）写的是同一个名字——2026-10 从 `Biu MyGo`
// 改名成「布丁音乐」（`PudMusic`）时分头改了两处，漏了一处，于是同一栏里两个产品名
// （`sidebar_test.go` 的 `TestTheSidebarShowsTheAppNameExactlyOnce` 钉住它）。
//
// ⚠️ **这和 bundle id、钥匙串服务名、用户数据目录名是四件互不相干的事**
// （见 AGENTS.md §5）：改显示名不许顺手动那三样。
const appName = "布丁音乐"

// appNameShort 是折叠态那一片摆的那一个字（侧栏折叠后只剩 72 像素，
// 「布丁音乐」四个字放不下——见 `viewSideBrand`）。
const appNameShort = "布"
