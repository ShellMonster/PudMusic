// 评论的**内容**：页头 + 那一列评论 + 楼中楼 + 翻页。
//
// ⚠️ **它现在住在抽屉里**（票 #706）：原来是 `/comments` 那一条独立路由页，而
// 现在它是**右侧抽屉**（`comments_drawer.go`）——独立页把整个窗口顶掉，而评论是
// 「当前这一首的附属信息」，它是**叠在底下那一页上面**的东西。
//
// ⇒ 这一份文件是**内容**（页头那句话、正文怎么排、楼中楼怎么展开、翻页的
// 哨兵）；**抽屉那一层**（浮层、蒙版、进出场、宽度）在 `comments_drawer.go`。
//
// # 这一页最要紧的是「这些评论到底是谁的评论」
//
// 三种条目拿到的评论**语义不同**：
//
//	audio（音乐库音频，type=14）  这一**首歌**的评论（实测原文是「太短了」
//	                             「求全部」——在聊这首歌本身）
//	mv   （B 站视频，type=1）      **这个视频**的评论（在聊视频本身、UP 主、
//	                             弹幕梗，**不一定是这首歌**）
//	local（本地文件）             **没有评论** ⇒ 入口不摆，一个请求都不发
//
// ⇒ 页头那一枚角标就是这件事的全部：**「这首歌的评论」**和**「这个视频的
// 评论」**是两句话，摆错一个用户就以为自己在读歌的评论（而他在读视频的）。
//
// # 排序只有两档（不是三档）
//
// B 站那一档叫「评论」（`mode=1`）的**内容与「最新评论」（`mode=2`）逐条相同**
// （2026-10-27 真机回归实测，票 #591），而 `cursor.support_mode` 恒为 `[2, 3]`
// 不含它——**那一档早就名存实亡**。
//
// ⇒ 界面上**只摆两档**（`bili.CommentSorts()`：最热 `mode=3` / 最新 `mode=2`）。
// 摆成三个「档位」而其中两个内容一模一样，用户切过去会以为「切了档但没生效」。
//
// # 铁律三：网络请求一律不在 view 里发
//
// 排序切换 / 刷新 / 翻页 / 展开楼中楼，四件都要发请求——**而这一页的 view 一件
// 都不发**。view 只**记下用户的意图**（`p.wantRefresh` / `p.sortIdx` /
// `p.expanded`），真正发出去的是 `syncComments`（每帧的副作用那一层，
// `internal/ui/underlay.go` 的 `pageSyncs`）。
//
// 🔴 **这不是洁癖**：view 是界面线程，在它里面同步发请求就是界面卡住。
// 应用层那一层（`internal/app/comments.go`）已经把请求递到后台 goroutine 上
// 了，而 view 这一层连「起一趟」都不做——职责分得干净。
//
// # 行高不固定 ⇒ 不能套定高 64 的 `widgets/list`
//
// `internal/ui/widgets/list` 那一族是**音乐行**（定高 64，封面 48 撑着），
// 而评论行的正文会折行、还有楼中楼缩进——**行高是量出来的**。所以这一页用
// 框架原生的 `ui.List`（它的行高是量出来的：`mygo/ui/list.go` 的 `listHeights`
// 量一行记一行，没量过的按平均估），行画法自己写。
//
// ⚠️ **底座不一样，但三重保障的判据是同一份**：这一页用不了
// `widgets/list`（那一档是定高 64 的音乐行，而这一页是**变高正文 + 表情图**
// ——行高是量出来的），但「这一帧该不该拉下一页」判的是同一件事
// ⇒ **判据复用 `widgets/list/paged.go` 里那一份**（`DecideFirstPage` /
// `DecideNextPage` / `PagingState`），不另写一套。
//
// 两份判据迟早分叉，而分叉出来的那种差异极难查（一个列表会补屏，另一个
// 不会，而且两边看着都「对」）——见 `syncComments`。
//
// # 正文是框架的 `ui.RichText`（表情要成图，正文能拖选复制）
//
// 🔴 **这一段的理由改过了**（票 #702）。原来这里写着：
//
//	框架的文本控件画不出 inline object 那一格：mygo/ui/paint.go 的
//	textForeground 跳过 g.Object 的字形——它只给那一格**留位置**，不画东西。
//
// **那条断言写于 2026-10-28（`f0735f1f`），那时依赖是 mygo v0.6.4。** 而
// `DrawObjects` 是 **v0.7.1 才引入的**（v0.6.4 里 0 个文件提到它，v0.7.1 起
// 6 个文件有）——项目之后在 #611 升到 v0.7.1、在 `d25206a2` 升到 v0.7.3，
// **两次都没把代码和注释一起跟上**。⇒ 那条理由**已经不成立**了。
//
// ⇒ 正文改用框架的 `ui.RichText(...).DrawObjects(...)`：框架给 inline object
// **留位置并把那一格交给你画**（`mygo/docs/ui/text.md`：「`DrawObjects` draws
// them, after the glyphs, in the text's clip: it gets each one's rune in the
// paragraph and its box」），而**排版、截断、高亮、选中**全都交给框架。
//
// 而文字**照样交给辅助技术和无头 Tester**：那一格用 `.Label(...)` 把正文交给
// 框架，于是屏幕阅读器读得到它，`Tester.Find` 也找得到它——不然这一页的正文
// 对它们是不存在的。
//
// （这一格的完整说法在 `comments_body.go` 的文件头。）
package ui

import (
	"fmt"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/pud"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/tok"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/typo"
	"strconv"
	"strings"

	"github.com/ShellMonster/PudMusic/internal/app"
	"github.com/ShellMonster/PudMusic/internal/service/bili"
	"github.com/ShellMonster/PudMusic/internal/ui/guard"
	"github.com/ShellMonster/PudMusic/internal/ui/songname"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/flat"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/imgcache"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/ink"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/list"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/scale"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/space"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
)

// commentsEmpty 是「这一首没有评论」那一句话。
//
// ⚠️ **它是一份，不是两处各写一遍**：抽屉那一层和（改之前的）那一页说的是
// 同一件事——而两处各写一份的话，改文案就会漏掉一处（而用户看到的两个界面
// 说的是两句话）。
var commentsEmpty = emptyState{
	Title: "这一首没有评论",
	Hint:  "在播放条上放一首 B 站的歌，再点右上角的「评论」",
	Icon:  iconEmptyMusic,
}

// commentsSortLabels 是排序那两档的字。
//
// ⚠️ **只有两档**（理由见文件头）：B 站那个「评论」（`mode=1`）和「最新」是
// 同一份内容，摆成三档就是骗人。
var commentsSortLabels = []string{"最热", "最新"}
var commentsSortKeys = [...]string{"comments:sort:0", "comments:sort:1"}

// 这一页的几个尺寸。
const (
	// commentAvatar 是主评论那一枚头像的边长。
	commentAvatar = 36
	// commentReplyAvatar 是楼中楼那一枚头像的边长（比主评论小一号）。
	commentReplyAvatar = 24
	// commentEmote 是正文里一枚表情占位符的边长。
	commentEmote = 18
	// commentBodyLines 是主评论正文最多几行（超出的截断加省略号）。
	commentBodyLines = 3
	// commentReplyBodyLines 是楼中楼正文最多几行。
	commentReplyBodyLines = 4
	// commentBodyUnlimited 是「**不限行数**」那一种表达方式（票 #706）。
	//
	// 🔴 **在新架构里它就是 0，而 0 有确切的含义**：框架的 `MaxLines` 是
	// 「最多几行」，而**框架判的是 `p.MaxLines > 0`**（`internal/text/layout.go`
	// 的 `layout`：`if p.MaxLines > 0 { maxLines = ... }`）⇒ **0 就是「不设
	// 上限」**，整个正文一行都不截。
	//
	// ⚠️ **这和旧的做法不一样，而差别是硬的**：旧的实现是**自己排版、自己
	// 截断**（`shapeCommentBody`），上限是 `lines × lineH`，而截断那一支判的
	// 是「高度 > 上限」——⇒ 上限写成 0 的话那一支**恒真**，正文会被截成 0 个字
	// 加一个省略号（那正是这一票要治的那个坑）。所以旧的那一套必须用**一个
	// 单独的负数**（-1）表示「不限」。
	//
	// ⇒ 而新架构**压根不需要那个负数**：截断是框架做的，而框架把 0 认成
	// 「不截」。⇒ 「不限」就是 `MaxLines(0)`。
	//
	// ⚠️ **它不是 6 或 4**：折叠态那两个数（主评论 6 / 楼中楼 4）是**上限**，
	// 而这一档是**另一个档**——它和折叠态在**同一个缓存键**上（`p.bodies` 是
	// 单值 map，键里含 `lines`），所以两个值天然不撞。
	commentBodyUnlimited = 0
	// commentBodyGap 是正文那一列和头像之间的距离（跟第一行同一档）。
	commentBodyGap = space.Px12
)

// commentsMentionScanMax 是「筛选开着而一条都没命中」时**最多翻多少条评论**。
//
// 🔴 **为什么要一个上限**：那句话「这个视频的 N 条评论里没有提到这首歌」只有
// 在**翻完**这一首的评论之后才说得出来（只翻了第一页就说「没有」，那是撒谎）。
// 而 B 站那个视频可能有十万条评论——全翻一遍就是几千趟请求（打的是 B 站的
// 评论接口，那是别人的服务器）。
//
// ⇒ 翻到上限就停手，那一句话改成老实的说法（「已翻到的 N 条评论里还没有提到
// 这首歌」）。
//
// ⚠️ **600 条 = 20 页**（一页 30 条，`internal/app` 那一档）。
const commentsMentionScanMax = 600

// commentsMentionCovered 报「这一首的评论我们已经查完了吗」。
//
// 🔴 **不能用「B 站说到底了」当查完了**（票 #574 的评审）：B 站说到底了只
// 说的是「没有下一页了」，而它自己的总数（`cursor.all_count`）可能还有十万
// 条——实测有一档是「翻了 12 条，B 站说到底了，而它给的总数是 184226」。
// 那一档里说「这个视频的 184226 条评论里没有提到这首歌」是**撒谎**：我们只
// 看过 12 条。
//
// ⇒ **查完的判据是「翻到的条数盖住了它给的总数」**：
//
//	给了总数   翻到的 >= 总数 ⇒ 查完了
//	没给总数   B 站说到底了 ⇒ 查完了（它给 0 就是「还不知道有多少」，
//	           而那时候「没有下一页」就是全部）
func commentsMentionCovered(loaded int, allCount int64, hasMore bool) bool {
	if allCount > 0 {
		return int64(loaded) >= allCount
	}
	return !hasMore
}

// commentsPage 是评论页自己的一摊状态。
//
// ⚠️ **它挂在壳上而不是每帧新建**：列表的滚动位置、行身份、展开的楼中楼
// 都得跨帧活着（理由同 `laterPage` / `home`）。
type commentsPage struct {
	// state 是列表自己的状态（滚动位置、行锚点）。
	state ui.ListState

	// sortIdx 是排序 Tab 选中的下标（0 = 最热，1 = 最新）。
	//
	// ⚠️ **它是 `ui.Tabs` 绑着的那个 int**：框架在**建到的时候**才写它
	// （`mygo/ui/base.go` 的 `tabsParts.Tab` 的 `choose`），所以 view 画完
	// 那一排之后才读得到用户刚点的那一档（理由见 `syncComments`）。
	sortIdx int
	// sortInit 记着「排序档已经从应用层取过一次了」。
	//
	// ⚠️ **不记它的话，第一次进这一页会用零值（最热）把用户上次挑的那一档
	// 盖掉**——而应用层那一档是跨歌记着的。
	sortInit bool

	// expanded 是「哪几条的楼中楼展开了」。
	expanded map[int64]bool
	// expRev 是展开集合的版本号：改一次加一（用来认出「行要重建了」）。
	expRev int

	// bodiesExpanded 是「哪几条的**正文**展开了」（票 #706）。
	//
	// 🔴 **它和 `expanded`（楼中楼）是两件事**：那一处是「展开了楼中楼那一层」，
	// 这一处是「把正文那一段拉直了」。两个集合都是「按 rpid 记着」——而 rpid
	// 在两边各自唯一（主评论和楼中楼各有自己的 rpid）。
	//
	// ⚠️ **换歌就清掉**（理由同 `p.slot` 那一句）：rpid 会撞，而「展开」是
	// **关于某一条评论**的界面状态，跟着另一首歌的同号 rpid 走是错的。
	bodiesExpanded map[int64]bool
	// bodiesExpRev 是正文展开集合的版本号：改一次加一。
	//
	// ⚠️ **它是给「缓存要清」那一步用的**：正文展开之后那一格要**重新排一次**
	// （`lines` 换了 ⇒ 缓存键变了 ⇒ 自然重排），而**收起**之后要再排回原来
	// 那一档——两份都排在**同一个 map 的同一个键**上（`p.bodies` 是单值 map），
	// 所以切回来时那一格必须**重排**，不能拿上一帧那份接着用。
	//
	// 🔴 **在新架构里「重排」是免费的**：框架自己缓存布局
	// （`mygo/ui/layoutcache.go` 的 `sameLayout`），而「不限行数」那一档和
	// 折叠那一档**是两个不同的参数**（`MaxLines(0)` vs `MaxLines(6)`）——
	// ⇒ 框架的缓存按参数比对，**两份各自都命中自己那一份**。
	//
	// 🔴 **它不是「行要重建了」**：正文展开**不改行数**（行的身份和高度由框架
	// 自己量），所以它不碰 `expRev`（那一支是「行集合变了」）。
	bodiesExpRev int

	// wantRefresh 是「用户按了刷新」这个意图。**view 只记它，发请求的是
	// `syncComments`**（理由见文件头「铁律三」）。
	wantRefresh bool

	// mentionOnly 是「只看正文里提到这首歌的评论」那一枚开关（票 #574）。
	//
	// ⚠️ **默认是关的**：这一页默认摆的是这一首的**全部**评论——筛选是用户
	// 自己挑出来的窄视图，不是默认口径（而 `mv` 那一档默认摆的是**这个视频
	// 的评论**，页头那一枚角标已经说清它是谁的评论了）。
	//
	// ⚠️ **它是 `springSwitch` 绑着的那个 bool**：框架在**建到的时候**才写它
	// （理由同 `sortIdx`），所以 `syncComments` 读到的是上一帧的那一次点击。
	mentionOnly bool
	// srcMention 是「上一次建行时那一枚开关是什么值」——变了就重建行。
	srcMention bool

	// names 是「这一首的别名表」（哪些写法算提到了这首歌）。
	//
	// ⚠️ **它是 `internal/ui/songname` 那一处算出来的**（那里是唯一的一处口
	// 径）：界面层不自己再拼一份歌名或别名——两份口径迟早分叉，而分叉出来
	// 的那种差异极难查。
	names songname.Table
	// srcTitle / srcArtist 是「上一次算别名表时那首歌叫什么」——变了就重算。
	//
	// ⚠️ **不每帧重算**：别名表是建行和筛选用的一次性产物，而每帧重算就是
	// 每帧一次分配（理由同 `framebudget_test.go` 盯着的「每帧现算」那族）。
	srcTitle  string
	srcArtist string
	// hits 是「这一轮筛出来几条提到歌名的评论」。
	hits int
	// loaded 是「已经拿到多少条评论了」（这一页一共拿到了多少条）。
	loaded int
	// covered 是「这一首的评论我们已经查完了吗」。
	//
	// 🔴 **它是「那句『没有提到这首歌』能不能说」的判据**（票 #574 的评审）：
	// B 站说「到底了」（`CommentsHasMore` 为假）**不等于**我们查完了——它
	// 自己的总数（`cursor.all_count`）说还有十万条，而我们就翻到了 12 条
	// （接口重复给同一批的时候，应用层那一档「无进展保护」会把它当成到底）。
	//
	// ⇒ 查完了才说那句完整的话，没查完只说「已翻到的 N 条评论里还没有提到
	// 这首歌」（理由见 `commentsMentionCovered`）。
	covered bool

	// rows 是摊平之后的行：主评论 + 展开的楼中楼。
	rows []commentRow
	// srcLen / srcFirst / srcSort 是「上一次建行时评论列表的样子」。
	srcLen   int
	srcFirst int64
	srcSort  bili.CommentSort
	// rowsExpRev 是「上一次建行时展开集合的版本」。
	rowsExpRev int
	// replySig 是「上一次建行时各条楼中楼的条数之和」。
	replySig int

	// bodies 是正文排版的缓存（按 rpid）。
	bodies map[int64]*commentBody
	// listW 是列表容器上一帧的宽（正文排版按它算宽度）。
	listW float32
	// mark 是这一帧的高亮配色（筛选关着时是零值）。
	//
	// ⚠️ **一帧算一次**（`viewComments` 开头），不是每条评论算一次：`ink.Ensure`
	// 是一趟二十步的二分，而这一页一屏十来条评论——每条各算一遍是白花的。
	mark commentMark
	// markTheme / markOn 记着「上面那一份配色是按哪一份主题、哪个开关算的」。
	//
	// ⚠️ **主题不变就不重算**：`ink.Ensure` 那一趟是二十步二分（每步三次
	// WCAG 亮度换算，每次三个 `math.Pow`）——每帧算一遍虽然不分配，但那是
	// 白烧的 CPU（理由同 `themeCache`：主题只在设置变了的时候才变）。
	//
	// ⚠️ **比的是指针**：`themeCache.of` 在键没变时返回**同一份**主题
	// （`internal/ui/theme.go` 那一段），所以一次 `==` 就够。
	markTheme *ui.Theme
	markOn    bool

	// slot 是「上一次是给哪一首建的」——换歌就清缓存（rpid 会撞）。
	slot string

	// 以下几项缓存评论页固定分隔线绘制闭包与作用域标题，避免每帧把整个 `tok.Palette` 逃逸到堆上。
	toolsLineCol     ui.Color
	toolsLineDraw    func(pp *ui.Painter, r ui.Rect)
	composerLineCol  ui.Color
	composerLineDraw func(pp *ui.Painter, r ui.Rect)
	scopeType        string
	scopeTitle       string
	scopeLine        string
}

// commentRow 是列表里的一行。
type commentRow struct {
	// key 是这一行的身份。**必须稳定且唯一**（铁律四）：前面插一行会让后面
	// 所有行的状态整体错配。
	//
	// ⚠️ **它是提前装箱好的 `any`**：框架每帧要问 `ListState.Key(i)`，而
	// `int64 → any` 那一步每次都要在堆上分配一次（票 #339 那族的道理）。
	//
	// ⚠️ **它是 `commentRowKey` 算出来的那个 int64**（不是 rpid 本身）：
	// 主评论和楼中楼要分开算，而框架那边见**同一个父节点下有两个一样的
	// key** 就 panic（`ui: two elements under one parent have the key ...`）——
	// 症状是整页变成错误页。
	key any
	// cm 是这一条评论。
	cm bili.Comment
	// reply 是「这是楼中楼」。
	reply bool
	// root 是楼中楼属于哪一条根评论。
	root int64

	// ⚠️ **下面这四样是「建行的时候算好、每一帧直接用」的**——
	// 它们原来都是**每帧每一行现算**的（`strconv.FormatInt` 拼身份、
	// 拼「LV6」、拼点赞数、拼回复数），而一屏十来行就是**几十次分配**。
	//
	// 理由和票 #313 / #339 同源（见 `internal/ui/framebudget_test.go` 那一档）：
	// 「每帧现算」是这一族测试盯着的坏处。

	// elemKey 是这一行自己的身份（「comment:123」/「comment-reply:123」）。
	elemKey string
	// levelText 是等级徽章上的字（「LV6」）；空串 = 没有等级。
	levelText string
	// likeText 是点赞数那几个字。
	likeText string
	// replyText 是回复数那几个字（「共52条回复」）；空串 = 这一条没有楼中楼。
	replyText string
	// lastReply 是「这是一条评论的最后一条楼中楼」：底下那条线画在它下面（原型整条评论一格，一条线）。
	lastReply bool
}

// commentRowKey 算一行的身份。
//
// 🔴 **主评论和楼中楼必须分开**：rpid 各自唯一，但**行身份要在同一个父节点
// 下唯一**——所以主评论用 `rpid<<1`，楼中楼用 `rpid<<1|1`。
//
// ⚠️ **必须是 int64，不能是结构体**：框架算 key 的哈希时，走结构体那条路要
// `fmt.Sprintf`（`mygo/ui/context.go` 的 `keyHash`）——那是**每帧每一行一次
// 分配**，而这一页的每帧分配预算只剩几个（见 `framebudget_test.go`）。
//
// ⚠️ **左移不会溢出**：rpid 是 B 站的 int64（实测在 10^11 那一档），左移
// 一位离 int64 的上限还远得很。
func commentRowKey(rpid int64, reply bool) int64 {
	if reply {
		return rpid<<1 | 1
	}
	return rpid << 1
}

// commentBody 是一条评论正文的**span 那一份**（排版之前）。
//
// 🔴 **它现在只记 span，不记排版结果**：排版是**框架**的事（`ui.RichText` 有
// 自己的布局缓存，`mygo/ui/layoutcache.go` 的 `sameLayout`），而旧的做法是
// 自己缓存 `*ui.TextLayout`（理由见 `comments_body.go` 的文件头）。
type commentBody struct {
	// spans 是正文切出来的那几段（表情占位符是 inline object）。
	spans []ui.Span
	// urls 是那些表情图的地址，与 spans 里的占位符一一对应（按出现的顺序）。
	urls []string
	// plain 是「给读屏的那一份」（表情占位符写成「［表情］」）。
	//
	// 🔴 **它和 spans 来自同一次切分**（理由见 `comments_body.go` 的
	// `commentSpansOf`《两份必须同源》）——所以读屏读到的那句话**必然**就是
	// 眼睛看到的那句话（表情那格是图，其余是字）。
	//
	// ⚠️ **它是算的时候算出来的，不是每帧现算**：算它要再切一遍正文，而这一页
	// 每一帧都要画十来条评论的正文——现算就是每帧多十来趟切分。
	plain string
	// w 是排版时的宽度（那一列有多宽）。
	//
	// 🔴 **它是缓存键的一部分**（票 #706）：宽度变了，正文在哪几个字那里折行
	// 就变了 ⇒ 折起来的那几行变了 ⇒ 「折没折」也变了。
	w float32
	// lines 是最多几行（主评论和楼中楼不一样）。
	//
	// 🔴 **它也是缓存键的一部分**：折叠态是 6（主评论）/ 4（楼中楼），而
	// 展开态是「不限」（`commentBodyUnlimited`）——两个值天然不撞缓存，
	// 所以**不需要另起一套缓存**。
	lines int
	// folded 是「这一份**被折起来过**吗」（票 #706）。
	//
	// 🔴 **它记在排版结果里，而不是界面层自己判断**：正文是不是太长，只有
	// **量过**才知道（框架的 `MaxLines` 截了没有，框架**不告诉**元素）——
	// 而界面上要决定「摆不摆『展开』那一枚」，判据就是这一位。
	//
	// ⚠️ **它是**量出来**的，而且量一次就够**（`commentBodyFolded`）：量一次
	// 是**一趟排版**（`c.MeasureText`），而这一页每一帧都要画十来条评论的正文
	// ⇒ 每帧每条量一遍就是**每帧十来趟排版**（而那一档的帧预算会红）。
	// ⇒ 所以量出来的那一位**记在这里**，而**缓存键里含宽**（宽度变了，正文在
	// 哪几个字那里折行就变了 ⇒ 折没折也变了）。
	//
	// ⚠️ **展开的那一份是 false**：它一行都没截，正文全在——界面层于是把
	// 那一枚换成「收起」。
	folded bool
	// foldedW 是「上面那一位是**在哪个宽**上量出来的」。
	//
	// 🔴 **它是缓存键的一部分**：而**宽是上一帧的**（`Bounds()` 报的是上一帧
	// 的盒子）⇒ 抽屉刚打开的那一帧宽是 0，下一帧才是真的宽。
	//
	// ⚠️ **它和 `mark` 一样是「键的一部分」**：`commentBodyOf` 判「缓存命中」
	// 时要比它——而**宽不一样就是另一份**（折没折可能变了）。
	foldedW float32
	// measSpans 是「量高度的那一份 span」（**带着字号**）。
	//
	// 🔴 **它是记在这里的，不是每帧现建**：量一次是**一趟排版**
	// （`c.MeasureText`），而这一页每一帧都要画十来条评论的正文 ⇒ 每帧现建
	// 那个切片就是**每帧十来次分配**（而 `framebudget_test.go` 那一档会红）。
	//
	// ⚠️ **它和 `spans` 一一对应**（只多一个字号）⇒ 所以切 span 之后**要重
	// 建**（见 `commentBodyOf`）。
	measSpans []ui.Span
	// mark 是切这一份时用的高亮配色（零值 = 没高亮）。
	//
	// 🔴 **它是缓存键的一部分**：高亮那几段的字色和底色是**烘进 span 里**的
	// （`ui.Span.Color` / `Background`），而其余的字色是画的时候从主题现取的
	// ——所以主题一变（深浅、主色），这一份就得重切。不重切的话，那几段会一直
	// 是上一次主题的颜色。
	//
	// ⚠️ **`commentMark` 可比较**（两个颜色 + 一个 float32），所以判「配色变
	// 了没有」就是一次 `==`，不分配任何东西。
	mark commentMark

	// draw 是「把那一格表情图画上去」的那一支（`DrawObjects` 的回调）。
	//
	// 🔴 **它是记在这里的，不是每帧现建**：闭包每帧新建一次就是一次分配，而
	// 这一格每一帧都要画（一屏十来行就是十来次）——理由同旧 `commentBody.paint`
	// 的注释（那一档记的就是同一件事）。
	//
	// ⚠️ **它在第一次画这一格的时候才建**（`nil` ⇒ 建一次并记下来）。
	draw func(p *ui.Painter, at int, r ui.Rect)
	// copyFn 是「复制出去的那一份」（`CopyData` 的回调）。
	//
	// ⚠️ **它和 `draw` 是同一个道理**：每帧现建就是每帧一次分配。
	copyFn func(parts []ui.SelectedText) transfer.Data
}

// viewComments 是评论的**内容**那一支（页头 + 列表 + 空状态）。
//
// ⚠️ **它不是一条路由的 view 了**（票 #706）：评论住在**右侧抽屉**里，而这一支
// 是**抽屉和底下那一页共用**的内容（见 `viewCommentsContent`）。
//
// ⚠️ **它仍然调 `applyFrameTheme`**：这一支可能被当成一个独立的 view 画（测试
// 里就是那么画的，见 `framebudget_test.go`），而那一档**不**走 `Shell.View`——
// 框架每帧开头会把主题重置成跟随系统那一份（铁律二）。
func (s *Shell) viewComments(c *ui.Context, _ *ui.Route) {
	// 🔴 铁律二：页面 view 的头一件正事就是装主题。
	s.applyFrameTheme(c)
	s.viewCommentsContent(c, c.Theme())
}

// viewCommentsContent 是评论的**内容**：页头 + 那一列评论 + 空状态。
//
// 🔴 **它和抽屉共用同一份**（票 #706）：评论从独立页搬进抽屉之后，**功能一个
// 字不许少**（排序两档、刷新、只看提到歌名的开关、楼中楼、高亮、翻页、分页
// 哨兵）——所以这里**复用**原来那一页的画法，而不是抄一份。抄一份的话两边迟早
// 分叉，而分叉出来的那种差异极难查。
//
// ⚠️ **它不调 `applyFrameTheme`**：它在 `viewMain` 的同一个 build pass 里建，
// 而 `viewMain` 第一行就装好了主题（铁律二）。
func (s *Shell) viewCommentsContent(c *ui.Context, t *ui.Theme) {
	p := &s.comments
	it, has := s.pageInput().Current, s.pageInput().HasCurrent

	// 🔴 **高亮那一份配色一帧算一次**（票 #684）：筛选开着才算，关着时是零值。
	on := p.mentionOnly && !p.names.Empty()
	if on != p.markOn || c.Theme() != p.markTheme {
		p.markOn, p.markTheme = on, c.Theme()
		if on {
			p.mark = commentMarkOf(c.Theme())
		} else {
			p.mark = commentMark{}
		}
	}

	// 头永远摆（原型 `.drawer-head`：「评论」+ 条数 + 刷新 + 关闭）。
	s.viewCommentsHeader(c, it)

	// 🔴 **本地文件不摆入口**（`CommentsWorthAsking`）：它在 B 站上没有对应的对象，而问一个认不出来的
	// oid 的症状是「静默拿到空列表」。原型：本地文件说「这一首没有评论 / 本地文件没有评论区」。
	if !has || !s.app.CommentsWorthAsking() {
		ui.Column(c).Key("comments:empty").Grow(1).FillWidth().Center().Children(func() {
			pud.Empty(c, pud.ArtPlain, "这一首没有评论", "本地文件没有评论区。", nil)
		})
		return
	}

	s.viewCommentsTools(c, p)

	if len(p.rows) == 0 {
		ui.Column(c).Key("comments:content").Grow(1).FillWidth().Children(func() {
			s.viewCommentsBody(c, p)
		})
		s.viewCommentsComposer(c)
		return
	}

	// 🔴 **行身份必须稳定且唯一**（铁律四）：行会随楼中楼展开而变长，而 `Key` 认的是**这一条评论**
	// （rpid），不是行号。
	p.state.Key = func(i int) any {
		if i < 0 || i >= len(p.rows) {
			return nil
		}
		return p.rows[i].key
	}
	// 🔴 **行级一道 Guard**（铁律二）：一页几十行，坏一行不该把整页变成错误页。它是建一次、每一行都用
	// （`guard.Wrap` 建出来是两个闭包，每帧每行现建就是每帧几十次分配）；行号由回调写进 `rowIdx`。
	rowIdx := 0
	guarded := guard.Wrap(func(c *ui.Context) {
		if rowIdx >= len(p.rows) {
			s.viewCommentsSentinel(c, p)
			return
		}
		s.viewCommentRow(c, p, p.rows[rowIdx])
	}, func(rec any) { s.onPanicAt("评论那一行", rec) })
	// 行与行之间没有缝：每一条自己带 16 的上下内边距和底下一条线（原型 `.comment`）。
	// 正文内边距 8 / 12（原型 index.html:614 `.drawer-body { padding: 8px 12px }`）：
	// 每条底下那条线、楼中楼的盒子都收在这一圈里面，不铺到抽屉边。
	lst := ui.List(c, &p.state, len(p.rows)+1).
		PaddingY(space.Px8).PaddingX(space.Px12).
		Grow(1).FillWidth().
		Rows(func(r ui.ListRow) {
			rowIdx = r.Index
			guarded(r.Context)
		})

	// 🔴 **登记焦点**（`focus.go` 的 `registerContentFocus`）：这一页自己画列表，所以登记也得自己写一遍。
	s.registerContentFocus(list.HandleFocus(&p.state.Handle))

	// 量这一帧的容器宽，**下一帧**用（`Bounds` 报的是上一帧的盒子）：正文排版按它算宽度。
	if bw := lst.Bounds().W; bw > 0 {
		p.listW = bw
	}
	s.viewCommentsComposer(c)
}

// viewCommentsBody 是「一条评论都还没有」时画的那一块。
//
// ⚠️ **五档是五句话**：正在拉 / 拉失败了 / 还没有人评论 / 压根没有评论 /
// 筛选开着而一条都没命中。
// 混成一句话的话，用户读到「问不出评论」会以为歌没了，而歌好好地摆在那儿。
func (s *Shell) viewCommentsBody(c *ui.Context, p *commentsPage) {
	switch {
	case s.app.CommentsErr() != nil:
		s.viewLoadError(c, "comments:error", "这一首的评论", "重试",
			s.app.CommentsErr(), func() {
				// ⚠️ **这里只记意图**：发请求的是 `syncComments`（铁律三）。
				p.wantRefresh = true
			})
	case p.mentionOnly && p.hits == 0 && p.loaded > 0:
		// ⚠️ **这一档是「筛选开着，而这一首的评论里一条都没提到歌名」**：
		// 它跟「还没有人评论」是两件事——这一首**有**评论（有几百条），
		// 只是没有一条在聊这首歌。
		s.viewCommentsNoMention(c, p)
	case s.app.CommentsNoComments():
		s.viewEmpty(c, "page:comments:none", emptyState{
			Title: "还没有人评论",
			Hint:  "换一首试试，或者点右上角的「刷新」再问一次",
			Icon:  iconEmptyMusic,
		})
	default:
		// 原型：四块 72 高的骨架（`.sk`，间隔 12，外面内边距 12）。
		winW, _ := c.Size()
		w := min(float32(commentsDrawerWidth), winW) - 24
		ui.Column(c).Key("page:comments:loading").Label("正在拉评论…").Padding(space.Px12).Gap(space.Px12).
			Children(func() {
				for i := range 4 {
					pud.Skeleton(c, "comments:sk:"+strconv.Itoa(i), w, 72, 0)
				}
			})
	}
}

// viewCommentsNoMention 是「筛选开着，而这一首的评论里没有提到这首歌」那一块。
//
// 🔴 **这句话必须说得准**：说「这个视频的 388 条评论里没有提到这首歌」的前提
// 是**这一首的评论已经翻完了**——只翻了第一页就说「没有」，那是撒谎（而用户
// 翻下去就看到一条提到歌名的评论，于是他觉得这个功能在骗人）。
//
// ⇒ 还在翻的时候说老实的那一句（「已翻到的 30 条评论里还没有提到这首歌」），
// 翻完了才说那一句完整的话。
//
// ⚠️ **三种「没查完」各有一句**（票 #574 的评审）：
//
//	还在翻        「还在往下翻这一首的评论，翻到底才知道有没有」
//	翻到上限      「这一页最多翻 600 条评论，剩下的没翻」
//	B 站提前说到底 「B 站说这一页之后就没有了，可它给的总数是 N 条」
//
// ⚠️ **说「还在往下翻」而其实已经停手了，用户会一直等下去**——所以那三种
// 得分开说。
func (s *Shell) viewCommentsNoMention(c *ui.Context, p *commentsPage) {
	// ⚠️ **「这个视频」还是「这一首」**：看的是这一条是什么条目——
	// `mv` 那一档的评论是**这个视频**的，而音乐库音频那一档是**这一首**的
	// （页头那一枚角标是同一句口径，见 `viewCommentsScopeBadge`）。
	scope := "这一首"
	input := s.pageInput()
	if input.HasCurrent && input.Current.Type == "mv" {
		scope = "这个视频"
	}
	// ⚠️ **那一枚键是「怎么才能不空」**：这一格空着是因为用户自己把筛选按上
	// 了，而按一下就能看回全部评论——不用他去页头找那枚开关。
	//
	// ⚠️ **它只改界面上的那一枚开关**（不发请求）：评论已经拿回来了，关掉筛
	// 选只是把它们重新摆出来（铁律三）。
	showAll := &emptyAction{Label: "看全部评论", Do: func() {
		p.mentionOnly = false
	}}
	if !p.covered {
		// 还没查完：这一句只说**翻到的那几条**。
		//
		// ⚠️ **三种没查完各有一句**：说「还在往下翻」而其实已经停手了，用户
		// 会一直等下去——而这一页等下去也不会有下文（上限就是上限）。
		hint := "还在往下翻这一首的评论，翻到底才知道有没有"
		switch {
		case p.loaded >= commentsMentionScanMax:
			hint = fmt.Sprintf("这一页最多翻 %d 条评论，剩下的没翻", commentsMentionScanMax)
		case !s.app.CommentsHasMore():
			// 🔴 **B 站说到底了，而它自己的总数说还有更多**（接口重复给同一
			// 批的时候就是这样）：那句话不能按「查完了」说。
			hint = fmt.Sprintf("B 站说这一页之后就没有了，可它给的总数是 %d 条",
				s.app.CommentsAllCount())
		}
		s.viewEmpty(c, "page:comments:nomention", emptyState{
			Title: fmt.Sprintf("已翻到的 %d 条评论里还没有提到这首歌", p.loaded),
			Hint:  hint,
			Info:  true,
			Icon:  iconEmptyMusic,
			// ⚠️ **还在翻的时候也给这一枚**：用户等不及的时候得有个退路，
			// 而这一枚按下去那趟扫描就停了（筛选关掉 ⇒ 不再自己翻）。
			Action: showAll,
		})
		return
	}
	// 查完了：B 站给的评论总数就是这一首的条数（它给 0 就是还不知道）。
	n := s.app.CommentsAllCount()
	if n <= 0 {
		n = int64(p.loaded)
	}
	s.viewEmpty(c, "page:comments:nomention", emptyState{
		Title:  fmt.Sprintf("%s的 %d 条评论里没有提到这首歌", scope, n),
		Action: showAll,
		Icon:   iconEmptyMusic,
	})
}

// viewCommentsHeader 是抽屉的头和头下面那一行（原型 `.drawer-head` / `.drawer-sub`）：
//
//	评论 12,590        [刷新] [×]        24 号宋体「评论」+ 16 号等宽条数（text-3）
//	这首歌的评论 · 歌名            [最热][最新]
//
// 🔴 **刷新只记意图**（铁律三）：真正发请求的是 `syncComments`。
// 🔴 **「这首歌的评论」/「这个视频的评论」不许合并**（研究票 #537 §4：两种条目的评论语义不同）。
func (s *Shell) viewCommentsHeader(c *ui.Context, it app.Item) {
	t := c.Theme()
	pal := tok.Of(t)
	p := &s.comments

	ui.Row(c).Key("comments:head").FillWidth().Padding(space.Px20, space.Px16, space.Px12, space.Px24).
		Gap(space.Px8).AlignItems(ui.Center).Children(func() {
		ui.Row(c).Grow(1).MinWidth(0).Gap(space.Px8).AlignItems(ui.Baseline).Children(func() {
			typo.Display(ui.Text(c, "评论"), scale.Font(c, scale.SectionTitle)).SingleLine()
			if n := s.commentsTotal(); n > 0 {
				typo.Mono(ui.Text(c, thousands(n))).FontSize(scale.Font(c, scale.Size16)).
					TextColor(pal.Text3).SingleLine()
			}
		})
		if s.withTip(c, pud.IconBtn(c, "comments:refresh", "refresh", "刷新评论", pud.IconOpts{}), "刷新评论").Clicked() {
			p.wantRefresh = true
		}
		if s.withTip(c, pud.IconBtn(c, "comments:close", "x", "关闭评论", pud.IconOpts{}), "关闭评论").Clicked() {
			s.closeCommentsDrawer()
		}
	})

	if p.scopeLine == "" || p.scopeType != it.Type || p.scopeTitle != it.Title {
		p.scopeType, p.scopeTitle = it.Type, it.Title
		p.scopeLine = commentsScopeLine(it)
	}
	scopeLine := p.scopeLine
	pud.DrawerSub(c, func() {
		ui.Text(c, scopeLine).FontSize(scale.Font(c, scale.Size12)).TextColor(pal.Text2).
			SingleLine().Ellipsis("…").Grow(1).MinWidth(0)
		ui.Row(c).Gap(space.Px4).Shrink(0).Children(func() {
			for i, label := range commentsSortLabels {
				chip := pud.Chip(c, commentsSortKeys[i], label, "", p.sortIdx == i).
					Height(26).Radius(tok.Pill)
				if chip.Clicked() {
					p.sortIdx = i
				}
			}
		})
	})
}

// commentsTotal 是头上那个条数：评论页那一趟带回来的总数优先，没有就用稿件详情里的评论数。
// 0 = 拿不到 = 不显示（不是「零条评论」）。
func (s *Shell) commentsTotal() int64 {
	if n := s.app.CommentsAllCount(); n > 0 {
		return n
	}
	return s.app.CommentCount()
}

// thousands 把 12590 写成「12,590」（原型 `fullNum`）。
func thousands(n int64) string {
	neg := n < 0
	if neg {
		n = -n
	}
	digits := strconv.FormatInt(n, 10)
	var b strings.Builder
	if neg {
		b.WriteByte('-')
	}
	for i, r := range digits {
		if i > 0 && (len(digits)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(r)
	}
	return b.String()
}

// commentsScopeLine 是头下面左边那句：「这首歌的评论 · 歌名」/「这个视频的评论 · 标题」。
func commentsScopeLine(it app.Item) string {
	scope := "评论"
	switch it.Type {
	case "audio":
		scope = "这首歌的评论"
	case "mv":
		scope = "这个视频的评论"
	}
	return scope + " · " + it.Title
}

// viewCommentsTools 是「只看提到歌名的评论」那一行（原型 `.c-tools`：开关缩到 0.8、13 号 text-2，
// 内边距 8 / 24 / 12，底下一条线）。
//
// 🔴 **默认是关的**（`commentsPage.mentionOnly` 的零值）。**这一首没有名字就没法筛**：开关禁用，
// 提示说清为什么（空表不筛，见 `songname.Table.Empty`）。
func (s *Shell) viewCommentsTools(c *ui.Context, p *commentsPage) {
	pal := tok.Of(c.Theme())
	if p.toolsLineDraw == nil || p.toolsLineCol != pal.Line {
		line := pal.Line
		p.toolsLineCol = line
		p.toolsLineDraw = func(pp *ui.Painter, r ui.Rect) {
			pp.Fill(ui.Rect{X: r.X, Y: r.Y + r.H - 1, W: r.W, H: 1}, line, 0)
		}
	}
	noName := p.names.Empty()
	ui.Row(c).Key("comments:tools").FillWidth().Padding(space.Px8, space.Px24, space.Px12, space.Px24).
		Gap(space.Px8).AlignItems(ui.Center).
		Draw(p.toolsLineDraw).Children(func() {
		// 原型 `.c-tools .switch { transform: scale(.8); transform-origin: left center }`：占位 44×26，
		// 画出来缩到 80%，贴左边。
		sw := ui.Box(c).Size(tok.SwitchW, tok.SwitchH).Shrink(0).
			AnimatePose(ui.Pose{X: -tok.SwitchW * 0.2 / 2, Scale: 0.8}, ui.Animation{})
		sw.Children(func() {
			pud.Switch(c, "comments:mention", &p.mentionOnly, "开关：只看提到歌名的评论")
		})
		ui.Text(c, "只看提到歌名的评论").FontSize(scale.Font(c, scale.Size13)).TextColor(pal.Text2).SingleLine()
		if noName {
			p.mentionOnly = false
		}
		// ⚠️ **筛选开着的时候右边多一句命中数**：评论列表里只剩筛选后的那几条，不说一声的话用户会以为
		// 别的评论不见了（原型没有这一句——它的筛选是假的；这一句是真功能留下的）。
		if p.mentionOnly && p.hits > 0 {
			ui.Spacer(c)
			ui.Text(c, strconv.Itoa(p.hits)+" 条提到这首歌").FontSize(scale.Font(c, scale.Size12)).
				TextColor(pal.Text3).SingleLine()
		}
	})
}

// viewCommentsComposer 是底下那一条（原型 `.composer`：内边距 12 / 16 / 16、上沿一条线）：
// 登录了是「说点什么…」输入框 + 「发送」，没登录是一句话 + 「去登录」。
//
// ⚠️ **发评论属于 B 站写接口，这个应用没有接**（票 #573 的纪律：这一页不发任何写接口）：输入框和
// 「发送」画出来（和原型同一个样子）但禁用，提示说清楚——一个按下去什么都不发生的发送键比一个
// 说明白的禁用键更坏。
func (s *Shell) viewCommentsComposer(c *ui.Context) {
	pal := tok.Of(c.Theme())
	p := &s.comments
	if p.composerLineDraw == nil || p.composerLineCol != pal.Line {
		line := pal.Line
		p.composerLineCol = line
		p.composerLineDraw = func(pp *ui.Painter, r ui.Rect) {
			pp.Fill(ui.Rect{X: r.X, Y: r.Y, W: r.W, H: 1}, line, 0)
		}
	}
	ui.Row(c).Key("comments:composer").FillWidth().Padding(space.Px12, space.Px16, space.Px16, space.Px16).
		Gap(space.Px8).AlignItems(ui.Center).Shrink(0).
		Draw(p.composerLineDraw).Children(func() {
		if !s.app.LoggedIn() {
			ui.Text(c, "登录后才能发表评论").FontSize(scale.Font(c, scale.Size13)).TextColor(pal.Text2).
				SingleLine().Grow(1)
			if pud.Button(c, "comments:login", pud.Primary, pud.Sm, "去登录", "").Clicked() {
				s.closeCommentsDrawer()
				s.goLogin("")
			}
			return
		}
		ui.Box(c).Key("comments:input").Grow(1).Height(40).Radius(tok.Pill).Background(pal.Surface2).
			Border(1, pal.LineStrong).PaddingX(space.Px16).AlignItems(ui.Center).Opacity(0.5).Children(func() {
			ui.Text(c, "说点什么…").FontSize(scale.Font(c, scale.Size14)).TextColor(pal.Text3).SingleLine()
		})
		send := pud.ButtonDisabled(c, "comments:send", pud.Primary, pud.Sm, "发送", "", true)
		s.withTip(c, send, "发表评论还没接上（B 站的写接口），先到 B 站里发")
	})
}

// commentsAuthorLine 是页头第二行的那句话。
//
// ⚠️ **两种条目两种说法**：`mv` 是「UP：xxx」（那一栏就是 UP 名），
// `audio` 是「作者：xxx」。
func commentsAuthorLine(it app.Item) string {
	if it.Artist == "" {
		return ""
	}
	switch it.Type {
	case "mv":
		return "UP：" + it.Artist
	case "audio":
		return "作者：" + it.Artist
	}
	return it.Artist
}

// viewCommentsScopeBadge 是页头那一枚角标：**「这首歌的评论」** /
// **「这个视频的评论」**。
//
// 🔴 **两句话不许合并**：它们说的是两件不同的事（研究票 #537 报告 §4 实测
// 两种条目的评论语义不同），而合成一句「评论」的话，用户分不出自己在读
// 歌的评论还是视频的评论。
func (s *Shell) viewCommentsScopeBadge(c *ui.Context, it app.Item) {
	t := c.Theme()
	label := ""
	switch it.Type {
	case "audio":
		label = "这首歌的评论"
	case "mv":
		label = "这个视频的评论"
	default:
		return
	}
	ui.Box(c).Key("comments:scope").Radius(t.Radius).Background(t.Surface).
		Padding(space.Px4, space.Px8).Shrink(0).Children(func() {
		// 🔴 **这一句不许被挤掉**（视觉审查量出来的）：标题很长的时候（超长
		// 视频标题那一档），它是**整页最要紧的一句话**——「这是这个视频的评论」
		// 还是「这是这首歌的评论」——而它被截成「这个视频的…」的话，那句话就
		// 没了。`Shrink(0)` 是「不许缩」，于是**该截的是标题**（它自己带
		// 省略号），不是这一句。
		ui.Text(c, label).FontSize(scale.Font(c, scale.Size12)).TextColor(t.Text).
			MaxLines(1).Shrink(0)
	})
}

// viewCommentRow 画一条评论（主评论或者楼中楼）。
//
// 主评论（原型 `.comment`）：`36px 1fr` 两列、缝 12、内边距 16 / 12、底下一条线；头像是圆的，
// 名字 13 号粗，正文 14 号，脚上是「时间  赞  」，再往下是「N 条回复 ⌄」（accent-text）。
// 有楼中楼展开时，线挪到最后一条回复的下面（原型 `.comment` 是整条评论一格，回复在格子里）。
func (s *Shell) viewCommentRow(c *ui.Context, p *commentsPage, row commentRow) {
	t := c.Theme()
	pal := tok.Of(t)
	cm := row.cm

	if row.reply {
		s.viewCommentReplyRow(c, p, row)
		return
	}

	open := p.expanded[cm.Rpid] && row.replyText != ""
	ui.Column(c).Key(row.elemKey).AlignSelf(ui.Stretch).Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Start).Gap(space.Px12).Padding(space.Px16, space.Px12).Children(func() {
			// 头像：B 站的评论头像是圆的，36。
			imgcache.ViewFlat(c, s.pageImages(), commentImageURL(cm.Avatar),
				commentAvatar, commentAvatar, commentAvatar/2)

			ui.Column(c).Grow(1).MinWidth(0).Gap(space.Px4).Children(func() {
				// 第一行：昵称（13 号粗）+ 等级 + 徽章。
				ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(space.Px6).Children(func() {
					// 🔴 **昵称可以拖选复制**（票 #685）；⚠️ 只加在昵称这一格上，不给整个 `Row` 加。
					ui.Text(c, cm.Uname).FontSize(scale.Font(c, scale.Size13)).FontWeight(700).
						TextColor(pal.Text).MaxLines(1).Ellipsis("…").Shrink(1).MinWidth(0).
						Tooltip(cm.Uname).Selectable()
					if row.levelText != "" {
						ui.Text(c, row.levelText).FontSize(scale.Font(c, scale.Size11)).
							TextColor(pal.Text3).MaxLines(1).
							Background(pal.Surface2).Radius(space.Px2).
							Padding(space.Px2, space.Px4)
					}
					// 🔴 **「UP 主」只按 `IsUpper`**（`mid == upper.mid`），不是 `reply_control.up_reply`。
					if cm.IsUpper {
						s.viewCommentBadge(c, "UP 主", pal.Accent, pal.AccentInk)
					}
					if cm.OfficialType >= 0 {
						s.viewCommentOfficial(c, cm)
					}
				})

				// 正文（表情占位符换成了图）。
				s.viewCommentBodyEl(c, p, cm, commentBodyLines)

				// 脚：时间 · 赞（原型 `.c-foot`：12 号 text-3，缝 16）。
				ui.Row(c).Gap(space.Px16).AlignItems(ui.Center).Margin(space.Px4, space.None, space.None, space.None).Children(func() {
					if cm.TimeDesc != "" {
						ui.Text(c, cm.TimeDesc).FontSize(scale.Font(c, scale.Size12)).
							TextColor(pal.Text3).MaxLines(1)
					}
					s.viewCommentLike(c, row.likeText)
				})
				s.viewCommentReplies(c, p, row)
			})
		})
		if !open {
			s.viewCommentRule(c)
		}
	})
}

// viewCommentRule 是一条评论底下那一条线（原型 `.comment { border-bottom: 1px solid var(--line) }`），
// 和整条评论一样宽：左右那 12 是列表的正文内边距（`.drawer-body { padding: 8px 12px }`）给的，
// 线自己不再让——`FillWidth` 叠 `MarginX` 会让整条线往右挪 12、探出抽屉右边。
func (s *Shell) viewCommentRule(c *ui.Context) {
	ui.Box(c).FillWidth().Height(1).Background(tok.Of(c.Theme()).Line)
}

// viewCommentReplyRow 画一条楼中楼（原型 `.replies`：surface-2 底、圆角 8、内边距 8 / 12，名字
// 12 号 text-2，正文 13 号）。
//
// ⚠️ **它是只读的**：这一页**不发任何写接口**（票 #573 的纪律），所以楼中楼摆的是「看」，不是「回」。
// ⚠️ 原型把一条评论的几条回复装在**同一个**盒子里；这里每条回复是列表里独立的一行（行要能各自
// 虚拟化），所以每条回复一个 surface-2 的盒子，左边让开头像那一列（36 + 12）。
func (s *Shell) viewCommentReplyRow(c *ui.Context, p *commentsPage, row commentRow) {
	pal := tok.Of(c.Theme())
	cm := row.cm
	ui.Column(c).Key(row.elemKey).AlignSelf(ui.Stretch).Children(func() {
		// 拉伸（不是 `FillWidth`）：`FillWidth` 是整宽，再叠左右外边距就整块右移、探出抽屉右边；
		// 拉伸才是「父宽减去两边外边距」（原型 `.replies` 落在 `.comment` 第二列里、右边让 12）。
		ui.Column(c).AlignSelf(ui.Stretch).Padding(space.Px8, space.Px12).
			Margin(space.None, space.Px12, space.Px4, space.Px12+commentAvatar+space.Px12).
			Radius(tok.R8).Background(pal.Surface2).Gap(space.Px4).Children(func() {
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(space.Px6).Children(func() {
				// 楼中楼的昵称同样可以拖选复制（理由同 `viewCommentRow` 那一处）。
				ui.Text(c, cm.Uname).FontSize(scale.Font(c, scale.Size12)).FontWeight(700).
					TextColor(pal.Text2).MaxLines(1).Ellipsis("…").Shrink(1).MinWidth(0).
					Tooltip(cm.Uname).Selectable()
				if cm.IsUpper {
					s.viewCommentBadge(c, "UP 主", pal.Accent, pal.AccentInk)
				}
				if cm.OfficialType >= 0 {
					s.viewCommentOfficial(c, cm)
				}
			})
			s.viewCommentBodyEl(c, p, cm, commentReplyBodyLines)
		})
		if row.lastReply {
			s.viewCommentRule(c)
		}
	})
}

// viewCommentBadge 是一枚小徽章（「UP 主」）。
//
// ⚠️ **它也是「一段带底色的字」**：理由同 `viewCommentRow` 里那一段。
//
// 🔴 **主色底上的字取 `t.AccentText`，不是 `inkAccentText`**（视觉审查量出来
// 的）：`ink.AccentOn` 答的是「**主色当字色**压在页面上读不读得出」，它给出
// 的是主色的**深**一档；而这里是「**主色当底色**」——深字压深底，那句话就
// 看不见了（实测浅色下深橙压深橙，深色下主色压主色，整枚是空的）。
// 「底是主色、字是 `t.AccentText`」是仓库里已经拍板的那一档（`flatbutton.go`
// 的 `flatSolid`）。
func (s *Shell) viewCommentBadge(c *ui.Context, label string, bg, fg ui.Color) {
	ui.Text(c, label).FontSize(scale.Font(c, scale.Size11)).TextColor(fg).MaxLines(1).
		Background(bg).Radius(space.Px2).Padding(space.Px2, space.Px4)
}

// viewCommentOfficial 是「官方认证」那一枚徽章。
//
// ⚠️ **判据是 `member.official_verify.type`**：-1 = 没有认证，0 = 个人认证，
// 1 = 机构认证。B 站给的那句说明（「某某官方账号」）放在提示里。
func (s *Shell) viewCommentOfficial(c *ui.Context, cm bili.Comment) {
	t := c.Theme()
	tip := cm.OfficialDesc
	if tip == "" {
		tip = "官方认证"
	}
	s.withTip(c, ui.Text(c, "官方认证").FontSize(scale.Font(c, scale.Size11)).
		TextColor(t.TextMuted).MaxLines(1).
		Background(t.Surface).Radius(space.Px2).Padding(space.Px2, space.Px4), tip)
}

// viewCommentLike 是点赞数（原型 `.c-foot button`：14 的拇指 + 等宽数字，text-3）。
//
// ⚠️ **图标走 `likeIcon`，不直接摆 `iconLike`**：状态图标只有那四个函数是出口
// （`TestTheStateIconsOnlyReachTheScreenThroughTheirFunction` 盯着这条）。而这一页**是只读的**
// （赞一条评论要打写接口），所以恒是**没赞过**那一档（空心）。
func (s *Shell) viewCommentLike(c *ui.Context, likeText string) {
	pal := tok.Of(c.Theme())
	ui.Row(c).Gap(space.Px4).AlignItems(ui.Center).Children(func() {
		ui.Icon(c, icon(likeIcon(false))).FontSize(14).TextColor(pal.Text3)
		typo.Mono(ui.Text(c, likeText)).FontSize(scale.Font(c, scale.Size12)).
			TextColor(pal.Text3).MaxLines(1)
	})
}

// viewCommentReplies 是那一枚「N 条回复 ⌄」——**点它展开楼中楼**（原型 `.c-more`：12 号 accent-text，
// 后面一枚 12 的 chevron）。
//
// ⚠️ **点它只改界面状态**（`p.expanded`）：**不发请求**（铁律三）。真正去问楼中楼的是 `syncComments`。
func (s *Shell) viewCommentReplies(c *ui.Context, p *commentsPage, row commentRow) {
	pal := tok.Of(c.Theme())
	if row.replyText == "" {
		return
	}
	open := p.expanded[row.cm.Rpid]
	b := ui.ButtonBase(c).Key(commentRepliesKey).Label(row.replyText).Gap(space.Px4).AlignItems(ui.Center).
		AlignSelf(ui.Start).Margin(space.Px6, space.None, space.None, space.None)
	b.Children(func() {
		ui.Text(c, row.replyText).FontSize(scale.Font(c, scale.Size12)).TextColor(pal.AccentText).MaxLines(1)
		name := "down"
		if open {
			name = "up"
		}
		ui.Icon(c, pud.Icon(name)).FontSize(12).TextColor(pal.AccentText)
	})
	if b.Clicked() {
		if p.expanded == nil {
			p.expanded = map[int64]bool{}
		}
		p.expanded[row.cm.Rpid] = !open
		p.expRev++
	}
}

// commentRepliesKey 是每条评论里那枚「N 条回复」的身份（常量；外壳已带着稳定的行 key）。
const commentRepliesKey = "comment-replies"

// commentTextButton 是「一句话按钮」：一块可点的小字（回复数、失败重试）。
//
// ⚠️ **不能直接 `flatButton(...).FontSize(...)`**：`flat.Button` 内部画的是
// `ui.Text(c, label).SingleLine()`，**字号和颜色不继承按钮上的**——于是两者
// 都得在**内容里**给（这就是 `flat.ButtonContent` 存在的理由，见
// `widgets/flat` 的注释）。
func commentTextButton(c *ui.Context, label string, size float32, color ui.Color) ui.Element {
	return flat.ButtonContent(c, func(c *ui.Context) {
		ui.Text(c, label).FontSize(size).TextColor(color).MaxLines(1)
	})
}

// viewCommentsSentinel 是列表末尾那一行。
//
// ⚠️ **它就是拉页的触发器**：这一行进画面了，就说明用户滚到底了（或者容器
// 没填满）⇒ 该拉下一页了。那件事由 `syncComments` 做（理由见文件头）。
func (s *Shell) viewCommentsSentinel(c *ui.Context, p *commentsPage) {
	t := c.Theme()
	switch {
	case s.app.CommentsErr() != nil:
		row := ui.Row(c).AlignSelf(ui.Stretch).Center().Gap(space.Px8).Padding(space.Px8)
		row = list.LayoutRow(row, t)
		row.Children(func() {
			if commentTextButton(c, "加载失败，点此重试", scale.Font(c, scale.Size13), t.Text).Clicked() {
				p.wantRefresh = true
			}
		})
	case s.app.CommentsLoading():
		// 🔴 **「正在拉」要有样子**（验收项）：一枚转着的圈 + 一句话。
		row := ui.Row(c).AlignSelf(ui.Stretch).Center().Gap(space.Px8).Padding(space.Px8)
		row = list.LayoutRow(row, t)
		row.Children(func() {
			ui.Spinner(c).Label("正在拉")
			ui.Text(c, "正在拉…").FontSize(scale.Font(c, scale.Size13)).TextColor(t.TextMuted)
		})
	case s.app.CommentsHasMore():
		// 还有下一页：这一行**什么都不画**（它是触发器，不是内容）。
		ui.Box(c).Height(space.Px8)
	default:
		ui.Text(c, "没有更多了").FontSize(scale.Font(c, scale.Size12)).
			TextColor(t.TextMuted).Padding(space.Px8)
	}
}

// commentImageURL 把 B 站给的地址补成能直接拉的。
//
// ⚠️ **B 站给的是 `http://`**（表情图和配图），而我们只拉 https——照抄那个
// 地址的话，图永远拉不下来（而界面上只是那一格空着）。
func commentImageURL(raw string) string {
	if strings.HasPrefix(raw, "http://") {
		return "https://" + strings.TrimPrefix(raw, "http://")
	}
	return imgcache.FormatURLProtocol(raw)
}

// inkAccentText 是主色底上的字色（浅色下不是白的）。
func inkAccentText(c *ui.Context) ui.Color {
	return ink.AccentOn(c.Theme())
}

// syncCommentsData 是评论的每帧副作用（**真正干活的那一支**）。
//
// ⚠️ **外面套了一层 `syncComments`**（`underlay.go`）：那一层判「抽屉开着没有」
// ——而这一层是**不管抽屉**的（它只管评论那一摊的状态）。
//
// 🔴 **三件要发网络请求的事全在这里**（铁律三）：排序切换 / 刷新 / 翻页，
// 外加展开楼中楼之后去问那一层。view 一件都不做（文件头）。
//
// # 翻页那三重保障在这里是**同一份判据**
//
//	① 首次渲染检查：内容一换就查一次容器填没填满
//	② 滚到底：末尾那一行（哨兵）进了画面就拉下一页
//	③ 加载结束后再查一次
//
// ⚠️ **判据复用 `widgets/list/paged.go` 里那一份**（`DecideFirstPage` /
// `DecideNextPage`）：这一页的底座不一样（行高是量出来的），但「这一帧该不该
// 拉下一页」判的是同一件事——**两份判据迟早分叉**，而分叉出来的那种差异极难
// 查（一个列表会补屏，另一个不会，而且两边看着都「对」）。
//
// 三条都是「**末尾那一行进没进画面**」——`ListState.Visible()` 报的是**上一帧**
// 的行（`mygo/ui/list.go` 的 `Visible` 注释），而这个判据每帧问一次，
// 于是①和③是它自己成立的（内容短于容器时哨兵一直看得见；新一页到了以后
// 下一帧再问一次）。
func (s *Shell) syncCommentsData(c *ui.Context) {
	p := &s.comments

	// 换歌了：清掉上一首的缓存（rpid 会撞，正文排版也不能留着）。
	slot := s.app.CommentsSlot()
	if slot != p.slot {
		p.slot = slot
		p.bodies = nil
		p.rows = nil
		p.srcLen = -1
		p.expanded = nil
		p.expRev++
		// 🔴 **正文展开状态也要清**（票 #706）：rpid 是 B 站那边的编号，而
		// **换一首歌之后同一个 rpid 可能指向另一条评论**——留着「展开」的话，
		// 新歌那一条会莫名其妙是展开的（而用户什么都没按）。
		p.bodiesExpanded = nil
		p.bodiesExpRev++
	}

	// 🔴 **刷新**：view 只记了意图，真正发出去的是这里。
	if p.wantRefresh {
		p.wantRefresh = false
		p.bodies = nil
		p.srcLen = -1
		p.rows = nil
		s.app.RefreshComments()
	}

	// 排序：第一次进来时**认应用层那一档**（用户上次挑的那一档是跨歌记着的，
	// 而 `sortIdx` 的零值是最热——不认一次就把用户的选择盖掉了）。
	cur := s.app.CommentsSort()
	if !p.sortInit {
		p.sortInit = true
		p.sortIdx = commentsSortIndex(cur)
	}
	// 用户点了另一档：`ui.Tabs` 在**建到的时候**才写 `p.sortIdx`，所以这里
	// 读到的是上一帧的那一次点击。
	if p.sortIdx != commentsSortIndex(cur) {
		s.app.SetCommentsSort(commentsSortAt(p.sortIdx))
		// 换档之后**第一屏重新从第一条开始**（验收项）。
		p.state.ScrollTo(0, ui.Start)
		p.bodies = nil
		p.srcLen = -1
		p.rows = nil
		p.expanded = nil
		p.expRev++
	}

	// 别名表：这一首叫什么变了就重算（它只在建行和筛选用，所以不是每帧算）。
	//
	// ⚠️ **不每帧重算**：别名表是一次性的产物，而每帧重算就是每帧一次分配
	// （理由同 `framebudget_test.go` 盯着的「每帧现算」那族坏处）。
	input := s.pageInput()
	if input.HasCurrent {
		it := input.Current
		if it.Title != p.srcTitle || it.Artist != p.srcArtist {
			p.srcTitle, p.srcArtist = it.Title, it.Artist
			p.names = songname.New(it.Title, it.Artist)
			p.srcLen = -1
			// 🔴 **正文排版缓存也要清**（票 #684）：它的键里**没有别名表**
			// （`commentBodyOf` 按 rpid / 宽 / 行数 / 配色记）——留着的话，筛选用
			// 的是新歌名，正文里高亮的却还是旧歌名的那几段。
			//
			// ⚠️ **只在别名表真的换了时清**（就是这一支）：每帧清的话排版缓存整个
			// 作废，`framebudget_test.go` 那一档会红。而换歌本来就伴随
			// `p.srcLen = -1`（下一帧重建行），重排一次排版是同一件事的一部分。
			p.bodies = nil
			// 🔴 **换成一首没有名字的歌，筛选就做不了**：空表会把这一首的评论
			// 全筛掉（`songname.Table.Empty`），而界面上一句话都说不清为什么。
			//
			// ⇒ 把开关按回去（它那一枚也是按灰的，用户看得出按不动）。
			if p.names.Empty() && p.mentionOnly {
				p.mentionOnly = false
			}
		}
	}

	// 🔴 **筛选开关变了**：重建一遍行（筛完的行数变了），并回到第一条。
	//
	// ⚠️ **它读到的是上一帧的那一次点击**（框架在**建到的时候**才写那个
	// bool，理由同 `sortIdx`）。
	if p.mentionOnly != p.srcMention {
		p.srcMention = p.mentionOnly
		p.srcLen = -1
		p.state.ScrollTo(0, ui.Start)
	}

	// 评论列表：问一次（`Comments()` 自己会保证在问），顺便把楼中楼也问上。
	cm := s.app.Comments()
	p.loaded = len(cm)
	// 🔴 **查完了没有**：那句「这个视频的 N 条评论里没有提到这首歌」只有查完
	// 了才说得出来（理由见 `commentsMentionCovered`）。
	p.covered = commentsMentionCovered(len(cm), s.app.CommentsAllCount(), s.app.CommentsHasMore())
	sig := 0
	for _, root := range p.expandedRoots() {
		sig += len(s.app.CommentReplies(root))
	}
	if len(cm) != p.srcLen || (len(cm) > 0 && cm[0].Rpid != p.srcFirst) ||
		cur != p.srcSort || p.expRev != p.rowsExpRev || sig != p.replySig {
		p.srcLen = len(cm)
		p.srcFirst = 0
		if len(cm) > 0 {
			p.srcFirst = cm[0].Rpid
		}
		p.srcSort = cur
		p.rowsExpRev = p.expRev
		p.replySig = sig
		p.rebuildRows(cm, s.app.CommentReplies)
	}

	// 🔴 **三重保障**：判据是 `widgets/list/paged.go` 里那一份（不另写一套）。
	//
	// ⚠️ **Blocked 恒为 false**：应用层那一档**没有**「挡住等人点重试」这个
	// 状态——失败之后它自己按 15 秒退避再问（`ensureComments` /
	// `LoadMoreComments`）。映成 true 的话，「翻页失败之后自动重试同一页」这
	// 条就没有了（用户只能点末尾那行的「重试」，而那一键走
	// `RefreshComments` ⇒ 回到第一页 ⇒ 体验倒退）。
	st := list.PagingState{
		// 「已经拿到过至少一页」——**一条评论都没有也算拿到过**（那一档是
		// 「还没有人评论」，不是「还没问过」）。
		Fetched: s.app.CommentsLoaded(),
		// 「有一趟在路上」：它挡的是重复发（应用层本来也拒，挡住只是少调
		// 一次）。
		Loading: s.app.CommentsLoading(),
		Blocked: false,
		HasMore: s.app.CommentsHasMore(),
	}
	// ① 首次渲染检查：还没拿到过第一页就去问（问的动作在应用层，界面只
	// 记下意图——铁律三）。
	if list.DecideFirstPage(st).Action == list.PagingLoadFirst {
		s.app.EnsureComments()
	}
	// ②③ 末尾那一行（哨兵）进了画面就拉下一页。
	//
	// ⚠️ **哨兵是列表多出来的那一行**（`len(p.rows)+1`），它的行号就是
	// `len(p.rows)`——和 `paged.go` 的口径一样（那边哨兵也占一行）。
	//
	// 🔴 **筛选开着而一条都没命中时，不走这一条**：那一档翻页是「筛选自己
	// 在翻」（`commentsMentionScanMax` 那个上限），不是「用户滚到底了」——
	// 两边都翻的话上限就是空的（列表空着，哨兵那一行一直看得见 ⇒ 一直翻）。
	//
	// 🔴 **判据是 `wantScan`（筛选开着而一条都没命中），不是 `scanning`**
	// （那一档**还没查完**）：哨兵那一路（用户自己滚到底了）在筛选开着而一
	// 条都没命中的时候**整个关掉**——查完了也一样（查完了就不用再翻，而它
	// 自己说的那句话是「N 条评论里没有提到这首歌」）。
	//
	// ⚠️ **查完了就不翻了**：查完的判据是「翻到的条数盖住了 B 站给的总数」
	// （`commentsMentionCovered`），不是「B 站说没有下一页了」——那一档说过
	// 头的话，这一句就不诚实。
	wantScan := p.mentionOnly && p.hits == 0 && !p.names.Empty()
	scanning := wantScan && !p.covered
	if !wantScan {
		first, last := p.state.Visible()
		if list.DecideNextPage(st, first, last, len(p.rows)+1).Action == list.PagingLoadNext {
			s.app.LoadMoreComments()
		}
	}
	// 🔴 **筛选开着而一条都没命中：把这一首的评论翻完**。
	//
	// 理由：那句话「这个视频的 N 条评论里没有提到这首歌」只有在**翻完**之后
	// 才说得出来（只翻了第一页就说「没有」，那是撒谎）。
	//
	// ⚠️ **发出去的是应用层那一趟**（铁律三）：这里只判「该不该翻」。
	if scanning && len(cm) < commentsMentionScanMax && s.app.CommentsHasMore() {
		s.app.LoadMoreComments()
	}
}

// rebuildRows 把评论摊平成行：一条主评论一行，它展开了就把楼中楼接在下面。
//
// ⚠️ **楼中楼是从 `replies` 那个函数拿的**，不在这里发请求（铁律三）：
// 应用层那一句 `CommentReplies` 自己会把请求递到后台。
//
// 🔴 **行身份必须唯一**（铁律四）：框架见**同一个父节点下有两个一样的 key**
// 就 panic（`ui: two elements under one parent have the key ...`）——而翻页
// 重叠会让同一条评论进两页（应用层那一层已经去过重了，这里再挡一道：
// **两行共用一份状态**和**整页变成错误页**，症状都比「多一行」严重得多）。
//
// 🔴 **筛选开着就只留「正文里提到这首歌」的那些**（票 #574）：`mv` 那一档
// 拿到的是**这个视频**的评论，里面大部分不是在聊这首歌（研究票 #537 报告
// §4.1 实测）——而这一枚开关是用户自己挑出来的窄视图。
//
// 🔴 **楼中楼按它自己的正文判**（票 #574 的评审）：
//
//	主评论提到了、楼中楼没提到   楼中楼**不摆**（它跟这首歌没关系）
//	主评论没提到、楼中楼提到了   主评论**照摆**（它是那段对话的上下文），
//	                          摆的是那条提到了的楼中楼
//
// ⚠️ **没展开的主评论看不到它的楼中楼**：楼中楼是**展开的时候**才问的
// （`replies` 那一趟请求），而问遍所有主评论的楼中楼就是几百趟请求（打的是
// B 站的服务器）——所以没展开的那些只按主评论自己的正文判。
//
// ⚠️ **空表不筛**：这一首没有名字的时候（`songname.Table.Empty`）按下去只会
// 把评论全筛掉，而界面上一句话都说不清为什么。
func (p *commentsPage) rebuildRows(cm []bili.Comment, replies func(int64) []bili.Comment) {
	rows := make([]commentRow, 0, len(cm))
	seen := make(map[int64]bool, len(cm))
	filter := p.mentionOnly && !p.names.Empty()
	hits := 0
	for _, c := range cm {
		// 楼中楼：**展开了的才有**（没展开的那一条我们没问过它）。
		var rs []bili.Comment
		if p.expanded[c.Rpid] {
			rs = replies(c.Rpid)
		}
		// ⚠️ **筛选开着的时候，楼中楼按它自己的正文留**（票 #574 的评审）。
		kept := rs
		rootHit := true
		if filter {
			rootHit = p.names.Mentions(c.Message)
			kept = nil
			for _, r := range rs {
				if p.names.Mentions(r.Message) {
					kept = append(kept, r)
					hits++
				}
			}
			// 🔴 **只有楼中楼提到了，主评论也照摆**：它是那段对话的上下文，
			// 而整条藏起来的话，用户看不到「有人在这条下面提到了这首歌」。
			if !rootHit && len(kept) == 0 {
				continue
			}
			if rootHit {
				hits++
			}
		}
		key := commentRowKey(c.Rpid, false)
		if seen[key] {
			continue
		}
		seen[key] = true
		rows = append(rows, newCommentRow(c, false, 0))
		for _, r := range kept {
			key := commentRowKey(r.Rpid, true)
			if seen[key] {
				continue
			}
			seen[key] = true
			rows = append(rows, newCommentRow(r, true, c.Rpid))
			rows[len(rows)-1].lastReply = true
			if n := len(rows); n >= 2 && rows[n-2].reply {
				rows[n-2].lastReply = false
			}
		}
	}
	p.rows = rows
	p.hits = hits
}

// newCommentRow 建一行，**顺手把那一行要显示的字都算好**。
//
// ⚠️ **它们原来都是每帧现算的**（身份串、`LV6`、点赞数、回复数），而一屏
// 十来行就是**几十次分配**——理由同票 #313 / #339（见
// `internal/ui/framebudget_test.go` 那一档盯着的「每帧现算」）。
func newCommentRow(c bili.Comment, reply bool, root int64) commentRow {
	row := commentRow{
		key:      commentRowKey(c.Rpid, reply),
		cm:       c,
		reply:    reply,
		root:     root,
		elemKey:  "comment:" + strconv.FormatInt(c.Rpid, 10),
		likeText: strconv.FormatInt(c.Like, 10),
	}
	if reply {
		row.elemKey = "comment-reply:" + strconv.FormatInt(c.Rpid, 10)
	}
	if c.Level > 0 {
		row.levelText = "LV" + strconv.Itoa(c.Level)
	}
	// ⚠️ **回复数那一栏是「条件出现」的**（`reply_control.sub_reply_entry_text`）：
	// 实测 1064 条评论里只有 608 条带它。而**没有它但 `count` 不为零**的那些
	// 条也有楼中楼——所以文案自己拼一份（「共N条回复」）。
	if c.SubReplyEntryText != "" {
		row.replyText = c.SubReplyEntryText
	} else if c.Count > 0 {
		row.replyText = "共" + strconv.FormatInt(c.Count, 10) + "条回复"
	}
	return row
}

// expandedRoots 是「哪几条的楼中楼展开了」。
func (p *commentsPage) expandedRoots() []int64 {
	if len(p.expanded) == 0 {
		return nil
	}
	out := make([]int64, 0, len(p.expanded))
	for root, open := range p.expanded {
		if open {
			out = append(out, root)
		}
	}
	return out
}

// commentsSortIndex 报某一档在排序 Tab 里是第几个。
func commentsSortIndex(sort bili.CommentSort) int {
	for i, s := range bili.CommentSorts() {
		if s == sort {
			return i
		}
	}
	return 0
}

// commentsSortAt 报排序 Tab 里第几个是哪一档。
func commentsSortAt(i int) bili.CommentSort {
	sorts := bili.CommentSorts()
	if i < 0 || i >= len(sorts) {
		return sorts[0]
	}
	return sorts[i]
}
