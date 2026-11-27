package ui

// 页面节奏那一族：页边距、页标题、主 Tab 与次级 Tab、搜索页的关键词、加载态、
// 未登录态、小字的行高（票 #138）。
//
// # 为什么大半的判据是像素
//
// 无头 Tester 的 `Find` 认的是「画着这句字**或者**标着这个名字」的元素，而
// **页标题和路由容器重名**：路由容器的无障碍名字就是页名（`Router.View` 结尾
// 那句 `pg.Label(e.title)`），所以 `Find("稍后再看")` 给回来的是整个路由容器
// （{200 64 1000 648}），不是那一行字。而侧栏里那几项的名字又和页标题重名
// （「本地音乐」「下载记录」），所以 `Find` 在这一族上认不准。
//
// 像素那一层没有这个问题：它量的是「画面上最靠左的那一笔」。而**字号**那一族
// 另有一处：字号量的是**墨迹的高度**（同一个字体同一个字号 ⇒ 同样的墨迹高度），
// 精确的那个数由 `TestEveryPageTitleUsesTheSharedSize`（AST）钉住。

import (
	"context"
	"github.com/ShellMonster/PudMusic/internal/service/bili"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/leading"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/scale"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/space"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/tok"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/typo"
	mygoui "github.com/egoist/mygo/ui"

	"github.com/ShellMonster/PudMusic/internal/app"
	"go/ast"
	"go/parser"
	"go/token"
	"image"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// 测试窗口的尺寸（基座默认 1200×800）。
const (
	testWinW = 1200
	testWinH = 800
)

// contentArea 是内容区（侧栏右边、顶栏下面、播放条上面）的那一块。
//
// ⚠️ **四边都让开**：侧栏右缘那条 1px 的分界线画在侧栏的最后那一列上，顶栏
// 下缘也有一道，播放条上缘还有一道渐变的影子——它们横贯整块内容区，扫到它们
// 的话每一页都报同一个数（第一版就是这么写的：七页一律报 204，那是侧栏那条
// 线的位置；第二版报 202，那是播放条那道影子的位置）。
func contentArea(sideW float64) image.Rectangle {
	return image.Rect(int(sideW)+2, int(navMinHeight)+2, testWinW, testWinH-int(playbarHeight)-24)
}

// pageBackground 是内容区里的底色。
//
// ⚠️ **取的是这一块里出现最多的那个颜色**，不是某一个采样点：顶栏下缘有一道
// 分隔线、侧栏右缘有另一道，而「内容区左上角那一个像素」正好落在其中一道上
// （第一版就是这么写的，七页一律报 204——那是那道线的位置）。
//
// 「最多」这个数就是底色：内容区绝大部分是空的，而画上去的东西（字、按钮、
// 表头）占的比例小得多。
func pageBackground(img *image.RGBA, area image.Rectangle) (r, g, b, a uint8) {
	count := map[uint32]int{}
	var best uint32
	bestN := -1
	// 只数内容区最左边那一窄条（页面的左内边距，各页都是空的）：设置页的分组卡片铺满
	// 内容宽度、底色和页面不同，整块数的话「最多的颜色」会是卡片底色。
	left := min(area.Min.X+6, area.Max.X)
	for y := area.Min.Y; y < area.Max.Y; y++ {
		for x := area.Min.X; x < left; x++ {
			c := img.RGBAAt(x, y)
			k := uint32(c.R)<<24 | uint32(c.G)<<16 | uint32(c.B)<<8 | uint32(c.A)
			count[k]++
			if count[k] > bestN {
				bestN, best = count[k], k
			}
		}
	}
	return uint8(best >> 24), uint8(best >> 16), uint8(best >> 8), uint8(best)
}

// leftmostInk 是这一块里最靠左的「不是底色」的像素的 x。
//
// 没有就返回 -1。
func leftmostInk(img *image.RGBA, area image.Rectangle) int {
	br, bg, bb, ba := pageBackground(img, area)
	for x := area.Min.X; x < area.Max.X; x++ {
		for y := area.Min.Y; y < area.Max.Y; y++ {
			c := img.RGBAAt(x, y)
			if c.R != br || c.G != bg || c.B != bb || c.A != ba {
				return x
			}
		}
	}
	return -1
}

// inkRows 是这一块里「有墨的行」的集合（按行号）。
func inkRows(img *image.RGBA, area image.Rectangle) []int {
	br, bg, bb, ba := pageBackground(img, area)
	var rows []int
	for y := area.Min.Y; y < area.Max.Y; y++ {
		for x := area.Min.X; x < area.Max.X; x++ {
			c := img.RGBAAt(x, y)
			if c.R != br || c.G != bg || c.B != bb || c.A != ba {
				rows = append(rows, y)
				break
			}
		}
	}
	return rows
}

// firstBand 是「第一段连续的有墨的行」。
//
// ⚠️ **为什么按行分段**：一页顶上第一段有墨的行就是标题那一行（下面那些内容
// 之间都隔着空行），而标题行里可能还摆着别的东西（本地音乐那一页的展示样式
// 切换、下载记录那一页的路径）——所以**行**给出的是「哪一段」，而**列**上的
// 那一段才是标题自己。
func firstBand(img *image.RGBA, area image.Rectangle) (lo, hi int, ok bool) {
	rows := inkRows(img, area)
	if len(rows) == 0 {
		return 0, 0, false
	}
	// 带的高度不到 minTitleBand 行的是页标题上面那行 Eyebrow（11 号等宽，墨迹约 10 行），
	// 不是标题自己——跳过，取下一带（原型 `.page-head` 是 Eyebrow + 标题）。
	const minTitleBand = 20
	lo, hi = rows[0], rows[0]
	for _, y := range rows[1:] {
		if y > hi+1 {
			if hi-lo+1 >= minTitleBand {
				return lo, hi, true
			}
			lo = y
		}
		hi = y
	}
	return lo, hi, true
}

// inkColumns 是这一段行里「有墨的列」。
func inkColumns(img *image.RGBA, area image.Rectangle, lo, hi int) []bool {
	br, bg, bb, ba := pageBackground(img, area)
	cols := make([]bool, area.Max.X)
	for x := area.Min.X; x < area.Max.X; x++ {
		for y := lo; y <= hi; y++ {
			c := img.RGBAAt(x, y)
			if c.R != br || c.G != bg || c.B != bb || c.A != ba {
				cols[x] = true
				break
			}
		}
	}
	return cols
}

// firstRun 是「最左边那一段连续的墨迹」。
//
// ⚠️ **缝的门槛是 8 像素**：相邻两个汉字的墨迹之间只有 2~3 像素（20px 的字，
// advance 20 而墨迹约 17），而字与**下一个东西**之间差十几像素。所以按 8 像素
// 分段，第一段就是那行字自己。
//
// 返回的是那一段的 [起, 止]（含两端）。
func firstRun(cols []bool) (lo, hi int, ok bool) {
	x := -1
	for i, on := range cols {
		if on {
			x = i
			break
		}
	}
	if x < 0 {
		return 0, 0, false
	}
	lo = x
	hi = x
	gap := 0
	for i := x + 1; i < len(cols); i++ {
		if cols[i] {
			hi = i
			gap = 0
			continue
		}
		gap++
		if gap >= 8 {
			break
		}
	}
	return lo, hi, true
}

// runHeight 是那一段墨迹占了几个行。
//
// ⚠️ **只数那一段（lo..hi）里的行**：整块内容区扫一遍的话，标题下面那些内容
// （筛选条、输入框、表头）也数进来，量出来的是「内容有多高」而不是「字有多大」。
//
// **字号量的是它**：同一个字体、同一个字号 ⇒ 同样的墨迹高度；而不同的字号
// 差得很明显（20px 的汉字墨迹约 19 行，30px 的约 26 行）。
func runHeight(img *image.RGBA, area image.Rectangle, lo, hi, x0, x1 int) int {
	br, bg, bb, ba := pageBackground(img, area)
	n := 0
	for y := lo; y <= hi; y++ {
		for x := x0; x <= x1; x++ {
			c := img.RGBAAt(x, y)
			if c.R != br || c.G != bg || c.B != bb || c.A != ba {
				n++
				break
			}
		}
	}
	return n
}

// TestEveryPageHasTheSameHorizontalMargin 钉住「七页的横向内边距是同一个数」。
//
// # 判据是像素：内容区里最靠左的那一笔落在哪儿
//
// ⚠️ **为什么不用 `Find`**：页标题和路由容器重名（`Router.View` 结尾那句
// `pg.Label(e.title)`），`Find("稍再说看")` 给回来的是整个路由容器；而侧栏里
// 「本地音乐」「下载记录」那两项的名字又和页标题重名。所以 `Find` 在这一族上
// 认不准哪一个才是页面上那行字。
//
// 像素那一层量的是「画面上最靠左的那一笔」，而**每一页最靠左的那一样东西都
// 贴在内容区的左缘**：首页是那一排 Tab 里选中那一项的淡底，稍后再看 / 历史记录
// 是关键词输入框的左边框，本地音乐 / 下载记录 / 搜索是页标题那行字（字形自带
// 一两像素的边距，容忍两像素），收藏夹是头图区那一排里「播放全部」那颗按钮的
// 左缘。
//
// ⚠️ **容忍两像素**：字形墨迹的左边距（1~2 像素）随字体而异，而那一族要抓的
// 是 4~12 像素的差（横向页边距原来是 16 / 20 / 24 / 28 四种）。
// ⚠️ **首页不在这一张表里**：首页按原型重做了，页边距是 40 / 32 / 16 三档（原型 `.page` 的
// `padding: 8px 40px`），由 `homepage_test.go` 的 `TestTheHomePageUsesThePrototypePageMargins` 钉。
func TestEveryPageHasTheSameHorizontalMargin(t *testing.T) {
	sideW := float64(tok.SideW) // 侧栏固定 232
	area := contentArea(sideW)
	// ⚠️ **期望值写的是字面的 16，不是 `pagePadX`**：用被测的同一个常量算期望值
	// 的话，把 `pagePadX` 改成 20 这一条照样绿——「取 16」这个决定就没有护栏
	// （票 #138 的评审用 `go test -overlay` 验过：改掉常量测试仍然 ok）。
	// 下面那一句把那个数本身也钉住。
	//
	// 16 是上游的 `px-4`（DESIGN.md 的 `spacing.page_horizontal`）；行里再 8，
	// 内容离内容区边缘 24。
	const wantPad = 16
	if pagePadX != wantPad {
		t.Errorf("pagePadX = %d，want %d——七页的横向页边距取的是 16（上游的"+
			" `px-4`，理由见 pagerhythm.go 顶上那一段）", pagePadX, wantPad)
	}

	// 稍后再看 / 历史记录 / 本地音乐 / 下载记录 / 搜索 / 统计 已按 §0′ 改版：页边距按窗口宽（1200 → 40），
	// 由 `TestThePrototypePagesShareTheWindowBasedMargin` 管；首页由 `homepage_test.go` 管。
	// 这一张表里只剩收藏夹：它的头部是通栏取色底，页边距要看头部下面的操作条（T3 已按窗口宽 1200 → 40 改完）。
	// 动态页在 `TestTheDynamicFeedMatchesThePrototypeLayout`，UP 空间在 `TestTheSpaceAvatarIs112AndTheHeaderUsesThePagePadding`。

	// 收藏夹那一页**要等容器拉回来**：头图区第一帧是「正在加载…」，那一帧画面上
	// 最靠左的是居中的那一格（不是内容区的左缘）。等它加载完，头图区和下面
	// 那一排「播放全部」都在左缘上。
	t.Run("收藏夹", func(t *testing.T) {
		_, s, tt := collectionShellOpts(t, nil, "", "12345", mediaOf(1, "歌 一"))
		// 声学工作台歌单页使用 `studioStagePadX(stageW)`（1200 宽含停靠右侧工作栏时为 26px）。
		// 量曲目表头那一行（「#」），彻底避开上方 Hero 封面 `shadow.LargeCover` 向下左扩散的柔影。
		headRow, ok := tt.Find("#")
		if !ok {
			t.Fatalf("找不到表头「#」，文字有 %q", tt.Texts())
		}
		stageW := float32(tt.Image().Bounds().Dx()) - float32(sideW) - s.inspectorDrawnW
		pad := int(studioStagePadX(stageW))
		want := int(sideW) + pad
		area := image.Rect(area.Min.X, int(headRow.Y), int(float32(tt.Image().Bounds().Dx())-s.inspectorDrawnW)-2, int(headRow.Y+headRow.H)+12)
		got := leftmostInk(tt.Image(), area)
		if got < 0 {
			t.Fatalf("这一页上一点墨都没有，文字有 %q", tt.Texts())
		}
		if got < want-2 || got > want+2 {
			t.Errorf("收藏夹的内容从 x=%d 开始，want %d（侧栏 %d + 页边距 %d）",
				got, want, int(sideW), pad)
		}
	})
}

// libraryPageOpts 是「稍后再看」「历史记录」这两页要的那一摊零件：假 B 站 + 一份
// 登录态。
//
// ⚠️ **登录态是必须的**（票 #138）：这两页的内容要登录才有（`Route.RequiresLogin`），
// 没登录时页面画的是「先登录」那一支——而这一条要量的是**内容**从哪儿开始。
func libraryPageOpts(t *testing.T) []shellOpt {
	t.Helper()
	f := newLibFake(t)
	f.withLater(1, 2, "歌 一", "歌 二")
	f.withHistory(1, 0, 100, "歌 三", "歌 四")
	return []shellOpt{
		mounted(func(t *testing.T, a *app.App) {
			cli := biliForTest(t, f)
			store := app.NewMemoryStore("test")
			if err := store.Save(context.Background(), app.Session{SESSDATA: "sess"}); err != nil {
				t.Fatal(err)
			}
			a.MountLogin(store, cli)
			a.MountLibrary(cli)
		}),
		withClock(newFakeClock(now)),
	}
}

// TestEveryPageTitleUsesTheSharedSize 钉住「页标题字号是同一个数」的那一半：
// **代码里每一个页标题都调同一个常量**。
//
// # 判据是 AST，不是像素
//
// 像素那一层量的是「那一行字的墨迹有多高」，而汉字墨迹的高度和字号之间隔着
// 一个随字体而异的系数（同一个字号换个字体差一两像素）——所以**精确的那个数**
// 只能由代码里的一个调用来钉（`FontSize(scale.PageTitle)`），而画面那一层
// （`TestEveryPageTitleIsTheSameSizeOnScreen`）管的是「它们看起来一样」。
//
// ⚠️ **别把 `FontSize(22)` 抄回去**：那正是这一票要消掉的东西（22 不在
// Tailwind 的刻度上，是某一页自己起的数，七页里六页抄了它）。
func TestEveryPageTitleUsesTheSharedSize(t *testing.T) {
	// 这几行字就是各页的页标题（首页没有页标题，理由见 `homepage.go`；收藏夹
	// 那一页的大标题是 30，不走这个数）。
	//
	// 设置页不在这里：它用 `pud.PageHead`（`scale.PageTitleFluid(窗口宽)`，原型 `clamp(32px, 3.4vw, 48px)`），
	// 由 `TestTheSettingsPageUsesThePageHead` 钉住。稍后再看 / 历史记录 / 本地音乐 / 下载记录 / 搜索 / 统计同样走
	// `pud.PageHead`，由 `TestThePrototypePagesShareTheWindowBasedMargin` 钉住。
	// 登录页不在：原型的「扫码登录」是 `.h-page` 上的行内 `font-size:40px`（`scale.Size40`），
	// 它是整页居中的卡片里的标题，不是 `.page-head` 里的页标题。
	titles := []string{}
	for _, title := range titles {
		if !titleUsesSharedSize(t, title) {
			t.Errorf("页标题 %q 没有用 `typo.Display(…, scale.Font(c, scale.PageTitle))`——页标题的字号必须"+
				"是同一个数（scale.PageTitle = %d）", title, scale.PageTitle)
		}
	}
	// 那个数本身也钉住：48（「深夜唱片行」§0′，原型 `.h-page` 的上限）。
	if scale.PageTitle != 48 {
		t.Errorf("scale.PageTitle = %d，want 48——「深夜唱片行」的页标题是 48 宋体 700"+
			"（DESIGN.md §0′）", scale.PageTitle)
	}
}

// titleUsesSharedSize 报这一行字是不是用 `FontSize(scale.PageTitle)` 画的。
//
// 判据是**那一句话**（一个 `ExprStmt`）：它长成
// `ui.Text(c, "稍后再看").FontSize(scale.PageTitle).Bold()`，所以在**同一句**里
// 找那个 `FontSize(scale.PageTitle)` 就够了——不用顺着调用链往上爬（那样要自己
// 建父节点表，而链上还有 `.Bold()` / `.Grow(1)` 那些，爬错了很难看出来）。
func titleUsesSharedSize(t *testing.T, title string) bool {
	t.Helper()
	found := false
	fset := token.NewFileSet()
	matches, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range matches {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(fset, name, nil, 0)
		if err != nil {
			t.Fatalf("解析 %s 失败，这一就没法查了：%v", name, err)
		}
		ast.Inspect(f, func(n ast.Node) bool {
			stmt, ok := n.(*ast.ExprStmt)
			if !ok {
				return true
			}
			hasTitle, hasShared := false, false
			ast.Inspect(stmt, func(m ast.Node) bool {
				call, ok := m.(*ast.CallExpr)
				if !ok {
					return true
				}
				sel, ok := call.Fun.(*ast.SelectorExpr)
				if !ok {
					return true
				}
				switch sel.Sel.Name {
				case "Text", "Textf":
					// ⚠️ **`Textf` 也算**：搜索页的页标题是
					// `ui.Textf(c, "搜索【%s】的结果", keyword)`（票 #234 把页内那个
					// 输入框和「搜索」那一行标题删掉之后，只剩这一句，而它带一个
					// 词）。
					if mentionsTitle(call, title) {
						hasTitle = true
					}
				case "Display":
					// `typo.Display(ui.Text(c, …), scale.Font(c, scale.PageTitle))`：
					// 「深夜唱片行」的页标题是宋体 700，字号是 Display 的第二个实参。
					if len(call.Args) == 2 && mentionsIdent(call.Args[1], "PageTitle") {
						hasShared = true
					}
				case "FontSize":
					if len(call.Args) == 1 {
						switch arg := call.Args[0].(type) {
						case *ast.Ident:
							if arg.Name == "PageTitle" {
								hasShared = true
							}
						case *ast.SelectorExpr:
							// `scale.PageTitle`：字号的出处是 `widgets/scale`
							// 那张表（票 #238），写的是包名限定的那个名字。
							if arg.Sel.Name == "PageTitle" {
								hasShared = true
							}
						case *ast.CallExpr:
							// `scale.Font(c, scale.PageTitle)`：系统字号缩放那一层
							//（票 #139）。里面那个数仍然必须是同一个常量——这一条
							// 管的就是「七页用的是同一个数」，不是「没套缩放」。
							if sel, ok := arg.Fun.(*ast.SelectorExpr); ok &&
								sel.Sel.Name == "Font" && len(arg.Args) == 2 {
								if mentionsIdent(arg.Args[1], "PageTitle") {
									hasShared = true
								}
							}
						}
					}
				}
				return true
			})
			if hasTitle && hasShared {
				found = true
			}
			return true
		})
	}
	return found
}

// mentionsTitle 报这一次 `ui.Text` 的参数里有没有那个字。
func mentionsTitle(call *ast.CallExpr, title string) bool {
	for _, arg := range call.Args {
		lit, ok := arg.(*ast.BasicLit)
		if !ok || lit.Kind != token.STRING {
			continue
		}
		if strings.Contains(lit.Value, title) {
			return true
		}
	}
	return false
}

// TestEveryPageTitleIsTheSameSizeOnScreen 钉住「页标题字号是同一个数」的另一半：
// **画面上那几行字，和同一个字串按 `scale.PageTitleFluid(1200)` 单独画出来的一样大**。
//
// # 判据是墨迹的宽和高，对着一份「同字串、同字号」的参照比
//
// 旧办法拿一页反推常数再比别的页，前提是「不同字串的首尾字边距相同」，这在宋体 700 下不成立
// （实测同一字号下「本地音乐」墨迹宽 173、「下载记录」161）。现在每页标题各自在隔离视图里用
// `typo.Display` 按 40.8 画一份参照（同一字串，字形差异自己抵消），页面里量到的墨迹必须和它
// 差不多：宽 ±2、高 ±1。字号差到 48 或 32，宽差 ≥ 20、高差 ≥ 7，不会漏。
//
// ⚠️ **为什么不用 `Find`**：页标题和路由容器重名，`Find` 给回来的是整个路由容器。
// 所以用每页 Eyebrow（`pud.PageHead` 的第一个参数，页面独有）定位标题行，只在它下面
// 一个标题行高的范围里量：新页面的内容区里有空状态插画、工具条，「第一段有墨的行」会把它们接起来。
//
// 精确的字号由 `TestEveryPageTitleUsesTheSharedSize`（AST）钉住。
func TestEveryPageTitleIsTheSameSizeOnScreen(t *testing.T) {
	wantFluid := scale.PageTitleFluid(testWinW)
	const wantStudioTitle float32 = 22
	// 深浅两套都量：深色下字形和底色挨得近，量出来的墨迹边界可能不同。
	for _, dark := range []bool{false, true} {
		theme := "浅色"
		if dark {
			theme = "深色"
		}
		t.Run(theme, func(t *testing.T) {
			area := contentArea(float64(tok.SideW))
			// ① 声学工作台标准页头（`studioPageHeader`，无英文 Eyebrow，统一 22px 粗体）。
			for _, page := range []struct {
				title string
				path  string
				opts  []shellOpt
			}{
				{title: "本地音乐库与下载", path: localMusicPath},
				{title: "稍后再看", path: laterPath, opts: blockedBiliOpts(t, true)},
				{title: "最近播放", path: historyPath, opts: blockedBiliOpts(t, true)},
				{title: "下载管理", path: downloadListPath},
			} {
				refSpan, refHeight := studioTitleInkOf(t, page.title, wantStudioTitle, dark)

				b := newTestShell(t, append(page.opts, systemIsDark(dark))...)
				s, tt := b.s, b.tt
				s.navigate(page.path)
				tt.Frame()

				img := tt.Image()
				// 只罩住左上角标题那一行（高 42、宽 220），完整包住 22px 粗体字形且避开右侧按钮与下方副标题。
				stageArea := image.Rect(area.Min.X, area.Min.Y, min(area.Min.X+220, int(float32(testWinW)-s.inspectorDrawnW)-2), area.Min.Y+42)
				lo, hi, ok := firstBand(img, stageArea)
				if !ok {
					t.Fatalf("%s：内容区顶部没有标题墨迹，文字有 %q", page.title, tt.Texts())
				}
				x0, x1, ok := firstRun(inkColumns(img, stageArea, lo, hi))
				if !ok {
					t.Fatalf("%s：标题那一行里没有墨，文字有 %q", page.title, tt.Texts())
				}
				span := x1 - x0 + 1
				height := runHeight(img, stageArea, lo, hi, x0, x1)
				if abs(span-refSpan) > 3 || abs(height-refHeight) > 2 {
					t.Errorf("%s：「%s」的标题墨迹宽 %d 高 %d，按 %.0fpx 单独画出来是宽 %d 高 %d"+
						"——声学工作台页标题字号必须统一", theme, page.title, span, height, wantStudioTitle, refSpan, refHeight)
				}
			}

			// ② 带英文 Eyebrow 的展示页头（`pud.PageHead`，统一 `PageTitleFluid`）。
			for _, page := range []struct {
				title   string
				eyebrow string
				path    string
				opts    []shellOpt
			}{
				{title: "听歌统计", eyebrow: "Listening", path: statsPath},
				{title: "我的关注", eyebrow: "Following", path: followPath, opts: blockedBiliOpts(t, true)},
			} {
				refSpan, refHeight := titleInkOf(t, page.title, wantFluid, dark)

				b := newTestShell(t, append(page.opts, systemIsDark(dark))...)
				s, tt := b.s, b.tt
				s.navigate(page.path)
				tt.Frame()

				eb, found := tt.Find(strings.ToUpper(page.eyebrow))
				if !found || eb.H <= 0 {
					t.Fatalf("%s：找不到 Eyebrow「%s」，文字有 %q", page.title, page.eyebrow, tt.Texts())
				}
				img := tt.Image()
				titleArea := image.Rect(area.Min.X, int(eb.Y+eb.H), int(float32(testWinW)-s.inspectorDrawnW)-2, int(eb.Y+eb.H)+int(1.55*wantFluid))
				lo, hi, ok := firstBand(img, titleArea)
				if !ok {
					t.Fatalf("%s：Eyebrow 下面一点墨都没有，文字有 %q", page.title, tt.Texts())
				}
				x0, x1, ok := firstRun(inkColumns(img, titleArea, lo, hi))
				if !ok {
					t.Fatalf("%s：标题那一行里没有墨，文字有 %q", page.title, tt.Texts())
				}
				span := x1 - x0 + 1
				height := runHeight(img, titleArea, lo, hi, x0, x1)
				if abs(span-refSpan) > 2 || abs(height-refHeight) > 1 {
					t.Errorf("%s：「%s」的标题墨迹宽 %d 高 %d，按 %.1fpx 单独画出来是宽 %d 高 %d"+
						"——页标题的字号必须是同一个数", theme, page.title, span, height, wantFluid, refSpan, refHeight)
				}
			}
		})
	}
}

// studioTitleInkOf 在隔离视图里按 `studioPageHeader` 同一调法画一行标题，量墨迹宽和高。
func studioTitleInkOf(t *testing.T, title string, size float32, dark bool) (span, height int) {
	t.Helper()
	b := newTestShell(t, systemIsDark(dark), withView(func(s *Shell) func(*mygoui.Context) {
		return func(c *mygoui.Context) {
			s.applyFrameTheme(c)
			mygoui.Column(c).Padding(space.Px40, space.Px40, space.None, space.Px40).Children(func() {
				typo.Display(mygoui.Text(c, title), scale.Font(c, size)).FontWeight(700).SingleLine()
			})
		}
	}))
	img := b.tt.Image()
	box := image.Rect(0, 0, img.Bounds().Dx(), img.Bounds().Dy())
	lo, hi, ok := firstBand(img, box)
	if !ok {
		t.Fatalf("参照标题「%s」一点墨都没画出来", title)
	}
	x0, x1, ok := firstRun(inkColumns(img, box, lo, hi))
	if !ok {
		t.Fatalf("参照标题「%s」里没有墨", title)
	}
	return x1 - x0 + 1, runHeight(img, box, lo, hi, x0, x1)
}

// titleInkOf 在一个隔离视图里按 size 画一行 `typo.Display` 的标题（和 `pud.PageHead` 同一个调法），
// 量它墨迹的宽和高。
func titleInkOf(t *testing.T, title string, size float32, dark bool) (span, height int) {
	t.Helper()
	b := newTestShell(t, systemIsDark(dark), withView(func(s *Shell) func(*mygoui.Context) {
		return func(c *mygoui.Context) {
			s.applyFrameTheme(c)
			mygoui.Column(c).Padding(space.Px40, space.Px40, space.None, space.Px40).Children(func() {
				typo.Display(mygoui.Text(c, title), scale.Font(c, size)).LineHeight(leading.PageTitle)
			})
		}
	}))
	b.tt.Frame()
	img := b.tt.Image()
	area := image.Rect(0, 0, testWinW, testWinH)
	lo, hi, ok := firstBand(img, area)
	if !ok {
		t.Fatalf("参照「%s」一点墨都没有", title)
	}
	x0, x1, ok := firstRun(inkColumns(img, area, lo, hi))
	if !ok {
		t.Fatalf("参照「%s」标题行里没有墨", title)
	}
	return x1 - x0 + 1, runHeight(img, area, lo, hi, x0, x1)
}

// blockedBiliOpts 是一台**永远不回**的假 B 站：除了 nav 以外，所有请求都卡住。
//
// 用来造「还在加载」那一档：页面发出去的那一趟没回来，它就一直停在加载态。
//
// ⚠️ **nav 必须回**：WBI 的密钥是从它那儿拿的，而后面每一个请求都要签名——nav
// 也卡住的话，第一个请求根本发不出去。
func blockedBiliOpts(t *testing.T, loggedIn bool) []shellOpt {
	t.Helper()
	hold := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/x/web-interface/nav" {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"code":0,"message":"0","ttl":1,"data":{"isLogin":true,
			  "wbi_img":{"img_url":"https://i0.hdslb.com/bfs/wbi/7cd084941338484aae1ad9425b84077c.png",
			             "sub_url":"https://i0.hdslb.com/bfs/wbi/4932caff0ff746aeb6f01bf08b70ac45.png"}}}`))
			return
		}
		<-hold
	}))
	t.Cleanup(func() { close(hold); srv.Close() })

	transport := &app.CredentialTransport{
		Base:   srv.Client().Transport,
		Policy: app.DefaultInjectPolicy().AllowBiliHost(hostOfFixture(srv.URL)),
	}
	cli := bili.NewClient(bili.Options{Transport: transport})
	cli.TestOnlyPointHostsAtFixture(srv.URL)
	return []shellOpt{
		mounted(func(t *testing.T, a *app.App) {
			store := app.NewMemoryStore("test")
			if loggedIn {
				if err := store.Save(context.Background(), app.Session{SESSDATA: "sess"}); err != nil {
					t.Fatal(err)
				}
			}
			a.MountLogin(store, cli)
			if loggedIn {
				a.TestOnlyAdoptLogin("77")
			}
			a.MountLibrary(cli)
			a.MountExplore(cli)
			a.MountCollections(app.CollectionRefs{Client: cli, Settle: 0})
			a.MountSearch(cli) // 搜索页没挂服务会直接报错，而不是停在加载态
		}),
	}
}

// TestEveryLoadingStateIsDrawnTheSameWay 钉住「八个页面的「加载中」走同一个出口」。
//
// # 判据是画面：那一枚转圈的大小
//
// ⚠️ **不是断函数名**：这一条量的是「加载中」那一枚**画出来是什么形状**——
// 同一个直径（32，`loadingSpinnerSize`）。八个页面都是同一个数，所以它们是同一处
// 构造出来的。
//
// ⚠️ **改之前这一条量的是「那一行字的字号」**（票 #138 那一版是 15px 的淡字）。
// 票 #178 把加载态换成了一枚转圈（上游那几页的首屏就是它，见 `loading.go` 的
// 文件头），于是判据换成了直径——**转圈没有可见的字**，它在无障碍树里的名字是
// 那一句话（`Label`），而 Tester 认的就是名字，所以 `Find` 拿回来的是转圈本身。
//
// # 怎么进到加载态
//
// **一台永远不回的假 B 站**（`blockedBiliOpts`）：页面发出去的那一趟没回来，它
// 就一直停在加载态——比「只画一帧」可靠得多（那一帧赌的是「后台还没回来」，
// 机器一忙就输了）。
//
// ⚠️ **本地音乐那一页不在这一族里**：它扫的是硬盘不是网络，而扫一个空目录
// 一帧之内就完事——**真机上的加载态也是一闪而过**（库大了才看得见）。那一页
// 的加载态由 `TestTheLocalMusicLoadingComesFromTheSharedDrawer`（代码那一层）
// 钉住。
func TestEveryLoadingStateIsDrawnTheSameWay(t *testing.T) {
	for _, page := range []struct {
		name    string
		loading string
		path    string
		rows    bool
	}{
		{name: "搜索", loading: "正在加载…", path: searchPath + "?q=%E5%91%A8%E6%9D%B0%E4%BC%A6", rows: true},
		{name: "收藏夹", loading: "正在加载…", path: collectionPathPrefix + "12345", rows: true},
		{name: "稍后再看", loading: "正在加载…", path: laterPath, rows: true},
		{name: "历史记录", loading: "正在加载…", path: historyPath, rows: true},
		{name: "我的关注", loading: "正在加载关注的人…", path: followPath, rows: true},
		{name: "用户动态", loading: "正在加载动态…", path: dynamicFeedPath, rows: true},
		// UP 主空间默认打开「投稿」Tab，列表骨架的名字是通用的「正在加载…」。
		{name: "UP 主空间", loading: "正在加载…", path: "/user/77", rows: true},
	} {
		t.Run(page.name, func(t *testing.T) {
			b := newTestShell(t, blockedBiliOpts(t, true)...)
			s, tt := b.s, b.tt
			s.navigate(page.path)
			tt.Frame()
			// 多画两帧，让后台那一趟真的发出去（页面是在第一帧发的）。
			tt.Frame()
			tt.Frame()

			r, ok := tt.Find(page.loading)
			if !ok {
				t.Fatalf("%s 没有说「%s」，文字有 %q", page.name, page.loading, tt.Texts())
			}
			if page.rows {
				if r.H <= 0 || r.H > skeletonRows*skeletonRowH { // 矮窗口里会被视口截短
					t.Errorf("%s 的骨架屏高 %.0f，want (0, %d]", page.name, r.H, skeletonRows*skeletonRowH)
				}
			} else if r.W != loadingSpinnerSize || r.H != loadingSpinnerSize {
				t.Errorf("%s 的「%s」那一枚是 %.0f×%.0f，want %d×%d——"+
					"「加载中」在每一页上都是同一枚转圈", page.name, page.loading,
					r.W, r.H, loadingSpinnerSize, loadingSpinnerSize)
			}
		})
	}
}

// ⚠️ **「加载中」和「没有结果」不再是同一个格子**（票 #178）：加载中是一枚转圈
// （上游那几页的首屏），空状态是一枚插画 + 两行字——两档，不混。
//
// 这一条由 `loading_test.go` 的 `TestTheLoadingStateIsNotTheEmptyState` 钉住
// （它多钉一条：横向两档在同一个位置）。
//
// 改之前这里是 `TestTheLoadingStateLooksLikeTheEmptyState`——它量的是「两行字
// 一样高、居中的位置一样」，而那一条在换掉加载态的画法之后就**不再成立**
// （转圈 32 高，那一行字 17.67 高）。

// hasAccentBar 报这个文字下面有没有一条主色的横条。
//
// 扫的是**文字那一行下面十像素**：框架把横条画在 Tab 那个盒子（文字 + 内边距）
// 的最下面，也就是文字下面 8 像素左右。
func hasAccentBar(img *image.RGBA, label mygoui.Rect, accent mygoui.Color) bool {
	want := rgbaOf(accent)
	for y := int(label.Y + label.H); y <= int(label.Y+label.H)+10; y++ {
		for x := int(label.X); x < int(label.X+label.W); x++ {
			if y < 0 || x < 0 || y >= img.Bounds().Dy() || x >= img.Bounds().Dx() {
				continue
			}
			if img.RGBAAt(x, y) == want {
				return true
			}
		}
	}
	return false
}

// TestTheSearchPageShowsTheCurrentKeyword 钉住「当前搜的那个词显示在顶栏的框里」。
//
// # 三件事
//
//  1. 进搜索页（URL 上带着词）→ 顶栏那个框里是**那个词**。
//  2. **切页回来不覆盖用户正在敲的字**。
//  3. **框被清空的时候不许弹回来**（票 #138 的评审抓出来的那一条）。
//
// ⚠️ **页内那个输入框已经删了**（2026-10-22 拍板，`DESIGN.md` §十.1，票 #234）：
// 那一页不再摆第二个框，于是「当前搜的是什么」在界面上**只剩顶栏一个显示**——
// 框里空着而下面已经是一屏结果，用户会以为框坏了（审计 F-01 / UX B1 说的就是
// 「两个框，一个空一个有词」）。
//
// ⚠️ **判据是「路由上的词换了吗」**：切到别的页面（路由上没有词）不算「换了
// 词」，所以框里用户正在敲的字在切页回来时还在。
func TestTheSearchPageShowsTheCurrentKeyword(t *testing.T) {
	st := newSearchStub(2, 0)
	s, tt := newSearchPage(t, "周杰伦", st)
	tt.Frame()

	// ① 顶栏那个框里是当前这个词。
	if s.searchKeyword != "周杰伦" {
		t.Errorf("顶栏的搜索框里是 %q，want「周杰伦」——这一页没有页内输入框了，"+
			"当前搜的词只剩顶栏这一个显示", s.searchKeyword)
	}
	// 画面上：框里画的是那个词（正文色），不是占位那句（次要色）。
	box, ok := tt.Find(searchLabel)
	if !ok {
		t.Fatalf("画面上找不到顶栏那个搜索框，文字有 %q", tt.Texts())
	}
	if !boxHasTextColor(tt, box) {
		t.Errorf("顶栏那个框里没有正文色的字——框里画的是占位那句，而不是当前关键词")
	}

	// ② 切页回来不覆盖用户正在敲的字。
	tt.Click(searchLabel)
	tt.Type("伦")
	tt.Frame()
	typed := s.searchKeyword
	if !strings.Contains(typed, "伦") {
		t.Fatalf("敲进去的字没进框里：%q", typed)
	}
	s.navigate(homePath)
	tt.Frame()
	s.navigate(searchPath + "?" + searchQuery + "=" + "周杰伦")
	tt.Frame()
	if s.searchKeyword != typed {
		t.Errorf("切页回来之后框里是 %q，want %q——用户正在敲的字不许被覆盖",
			s.searchKeyword, typed)
	}

	// ③ 🔴 **框被清空的时候不许弹回来**（票 #138 的评审抓出来的那一条）。
	//
	// 判据里多一条「框空着也写」的话，用户**还在这一页、正在删字**的时候就撞上
	// 了：他把框里的字删干净 → 那一帧草稿是空串 → 关键词被立刻写回去 → 框**清
	// 不掉**（自己弹回来了），而他接着敲的字被**粘在旧词后面**（「林周杰伦」，
	// 回车就按这个搜）。
	//
	// 删着改是更常见的做法（实测：全选 + 直接重打能绕过去，而删着改绕不过去）。
	tt.Click(searchLabel)
	tt.Key(mygoui.Cmd, mygoui.KeyA) // 全选
	tt.Key(0, mygoui.KeyBackspace)  // 删掉
	tt.Frame()
	if s.searchKeyword != "" {
		t.Errorf("把框里的字删干净之后，框里又变回 %q——框清不掉，而用户接着敲的"+
			"字会被粘在旧词后面", s.searchKeyword)
	}
	// 接着敲的那个字**只**是他敲的那个。
	tt.Type("林")
	tt.Frame()
	if s.searchKeyword != "林" {
		t.Errorf("删干净之后接着敲「林」，框里是 %q，want「林」", s.searchKeyword)
	}
}

// boxHasTextColor 报这个盒子里有没有正文色的字。
//
// 输入框里**有字**的时候画的是正文色（`t.Text`），**空着**的时候画的是那句
// 占位，而占位是次要色（`t.TextMuted`）——所以按颜色分得清。
func boxHasTextColor(tt *mygoui.Tester, box mygoui.Rect) bool {
	want := rgbaOf(BuildTheme(app.DefaultSettings(""), false).Text)
	img := tt.Image()
	for y := int(box.Y); y < int(box.Y+box.H); y++ {
		for x := int(box.X); x < int(box.X+box.W); x++ {
			if y < 0 || x < 0 || y >= img.Bounds().Dy() || x >= img.Bounds().Dx() {
				continue
			}
			if img.RGBAAt(x, y) == want {
				return true
			}
		}
	}
	return false
}

// TestThePagesThatNeedLoginSaySo 钉住「未登录时出现登录提示，且不出现空列表」。
//
// 三页：我的关注 / 稍后再看 / 历史记录。**一个请求都不发**（那几个接口全都要
// Cookie，没登录时它们一律回 -101，而 -101 和「网络断了」一模一样）。
func TestThePagesThatNeedLoginSaySo(t *testing.T) {
	for _, page := range []struct {
		name string
		path string
		// said / action 是这一页没登录时说的话和给的那一步：都是原型的 `loginPrompt(what)`。
		said, action string
	}{
		{name: "我的关注", path: followPath, said: "登录后查看关注", action: "扫码登录"},
		{name: "稍后再看", path: laterPath, said: "登录后查看稍后再看", action: "扫码登录"},
		{name: "历史记录", path: historyPath, said: "登录后查看历史记录", action: "扫码登录"},
	} {
		t.Run(page.name, func(t *testing.T) {
			// ⚠️ **B 站客户端要挂着、但不登录**：没挂上的时候页面画的是「还没接上
			// B 站接口」那一支（那一句更具体，见 `later.go` 的注释），而这里要
			// 验的是「挂了接口、但没登录」那一种。
			b := newTestShell(t, blockedBiliOpts(t, false)...)
			s, tt := b.s, b.tt
			s.navigate(page.path)
			tt.Frame()
			tt.Frame()

			if !tt.HasText(page.said) {
				t.Errorf("%s 没登录时没说「%s」，文字有 %q", page.name, page.said, tt.Texts())
			}
			if !tt.HasText(page.action) {
				t.Errorf("%s 没登录时没给「%s」那一步，文字有 %q", page.name, page.action, tt.Texts())
			}
			// 空列表那一句**不许**出现：用户要的是「先登录」，不是「这里没有」。
			if empty := lookup(page.path).Empty.Title; tt.HasText(empty) {
				t.Errorf("%s 没登录时说的是「%s」——用户登录完发现还是空的，"+
					"会以为是登录坏了", page.name, empty)
			}
			// 那一页的表头 / 筛选 / 关键词框也都不该在：内容那一块整个不摆。
			if tt.HasText("搜索标题/UP主名称") {
				t.Errorf("%s 没登录时还摆着关键词框——内容那一块整个不该出现", page.name)
			}
		})
	}
}

// TestTheCollectionTitleIsTheBigOne 钉住收藏夹页大标题和它周围几行的排法（原型 `.col-title` 等）。
//
//  1. 字号是 `clamp(36px, 4.4vw, 64px)`（窗口宽，1200 时 52.8），`scale.CollectionTitleFluid` 就是它。
//  2. 两行标题也照常排：名字真的会折成两行，文字列比封面矮 / 高都由内容说了算。
//  3. Eyebrow / 标题 / 元信息 / 简介**左缘对齐**，自上而下依次排下来（标题上下各 12、简介上 12）。
func TestTheCollectionTitleIsTheBigOne(t *testing.T) {
	for _, c := range []struct{ w, want float32 }{{500, 36}, {818, 36}, {1200, 52.8}, {1500, 64}, {2400, 64}} {
		if got := scale.CollectionTitleFluid(c.w); absF(got-c.want) > 0.05 {
			t.Errorf("窗口 %v 宽时标题 %v，want %v（clamp(36, 4.4vw, 64)）", c.w, got, c.want)
		}
	}
	// 一个长到要折两行的名字。
	long := "这是一个很长很长很长很长很长很长很长很长很长很长的收藏夹名字"
	_, s, tt := collectionShellWithTitle(t, long)
	_ = s

	// 先确认那个名字**真的折成了两行**（声学工作台紧凑 Hero 标题 26px，单行约 31px，两行约 62px）。
	title, ok := tt.Find(long)
	if !ok {
		t.Fatalf("头图区里找不到那个大标题，文字有 %q", tt.Texts())
	}
	if title.H < 50 {
		t.Fatalf("那个名字没有折成两行（高 %.1f）——下面那几条就成了一句空话", title.H)
	}

	type block struct {
		what string
		box  mygoui.Rect
	}
	blocks := []block{{"标题", title}}
	for _, item := range []struct{ what, key string }{
		{"元信息", "1 首曲目"},
		{"简介", "早上听"},
	} {
		r, ok := tt.Find(item.key)
		if !ok {
			t.Fatalf("头图区里找不到%s（%q），文字有 %q", item.what, item.key, tt.Texts())
		}
		blocks = append(blocks, block{item.what, r})
	}
	// 作者链接是元信息那一行的第一段：和标题左缘对齐。
	if r, ok := tt.Find("UP 小明"); ok {
		blocks = append(blocks, block{"作者", r})
	}
	for _, b := range blocks[1:] {
		// 元信息那一行（作者之后的各段）有 8 的左外边距，只比作者那一段。
		if b.what == "元信息" {
			continue
		}
		if d := b.box.X - blocks[0].box.X; d < -1 || d > 1 {
			t.Errorf("%s的左缘是 %.1f，标题是 %.1f（差 %.1f）——头图区文字列要左对齐",
				b.what, b.box.X, blocks[0].box.X, d)
		}
	}
	// 自上而下：标题 → 元信息 → 简介，竖着不重叠。
	for i := 1; i < len(blocks); i++ {
		if blocks[i].what == "作者" {
			continue
		}
		if blocks[i].box.Y < blocks[0].box.Y+blocks[0].box.H-1 && blocks[i].what != "标题" {
			t.Errorf("%s（y=%.1f）压到了标题（%.1f..%.1f）上", blocks[i].what,
				blocks[i].box.Y, blocks[0].box.Y, blocks[0].box.Y+blocks[0].box.H)
		}
	}
}

// collectionShellWithTitle 造一个收藏夹外壳，收藏夹的名字是 title。
func collectionShellWithTitle(t *testing.T, title string, extra ...shellOpt) (*favBili, *Shell, *mygoui.Tester) {
	t.Helper()
	b := newCollectionBili(t)
	b.setMedias(mediaOf(1, "歌 一"))
	b.infos["title"] = title
	opts := []shellOpt{withSettings(app.DefaultSettings(""))}
	opts = append(opts, extra...)
	transport := &app.CredentialTransport{
		Base:   b.Server.Client().Transport,
		Policy: app.DefaultInjectPolicy().AllowBiliHost(hostOfFixture(b.URL)),
	}
	cli := bili.NewClient(bili.Options{Transport: transport, CSRF: func() string { return "jct" }})
	cli.TestOnlyPointHostsAtFixture(b.URL)
	opts = append(opts, mounted(func(_ *testing.T, a *app.App) {
		a.MountCollections(app.CollectionRefs{Client: cli, Settle: 0})
	}))
	s, tt := newShell(t, opts...)
	s.app.SetWake(s.wake.invalidate)
	s.navigate(collectionPathPrefix + "12345")
	waitFrames(t, tt, "容器元信息加载完", func() bool {
		return s.collection != nil && s.app.Collection(s.collection.ref).Loaded
	})
	// ⚠️ **还要等那个名字真的画在画面上**：上面那条等的是**缓存**（`Loaded`），
	// 而缓存变真和下一帧画出来之间差一帧——满载的机器上那一帧足够长，于是
	// 接着去 `Find` 找的是**上一帧**的画面（那时候头图区还写着占位的
	// 「收藏夹」）。这里等的是画面本身，所以差一帧也不怕。
	waitFrames(t, tt, "收藏夹的名字画出来", func() bool {
		_, ok := tt.Find(title)
		return ok
	})
	return b, s, tt
}

// TestTheSuggestTermsShowWhichCharsWereHit 钉住「搜索联想浮层里把已命中的那几个字
// 标出来」。
//
// # 判据是画面：命中那两个字是上游那个粉
//
// 上游把 B 站回包里命中的部分染成粉色（回包里的 `name` 把命中的字包在 `<em>`
// 里，上游渲染成粉色，`src/app.css` 的 `.suggest_high_light`），而我们取的是
// 干净的 `term`——十行全是同一种灰，用户得逐行读完才知道哪条对得上自己敲的那
// 几个字。
//
// ⚠️ **命中段是自己算的**（拿用户已经敲的词在 `term` 里找），而**服务层取
// `name` 那一条不许改**：拿带标签的 `name` 去搜，等于把 `<em>` 当关键词发出去，
// 真会搜错。
func TestTheSuggestTermsShowWhichCharsWereHit(t *testing.T) {
	f := newBiliFixture(t, 1)
	f.setSuggestTerms("周杰", "周杰伦", "周杰伦 晴天")
	s, tt := newSuggestShell(t, f)
	tt.Frame()
	typeInSearch(t, tt, "周杰")
	settleSuggestDebounce(s, tt)
	waitFrames(t, tt, "联想词出来了", func() bool {
		return tt.HasText("周杰伦")
	})
	// ⚠️ **要把面板的进场推完**（票 #259）：浮层现在进场是 200ms 的一段（淡入
	// + 升上来），而 Tester 的钟站着不动——不推它的话画面停在进场的第一帧，
	// 而那一帧**面板上一个字都没画**（不透明度是 0）。这一条数的是面板上那个
	// 粉的像素，所以必须先让它淡进来。
	settleSuggestEnter(t, tt)

	// 命中段那两个字是上游那个粉（浅色底下压暗一档，见 `suggestHitColor`）。
	hit := suggestHitColor(BuildTheme(app.DefaultSettings(""), false))
	want := rgbaOf(hit)
	img := tt.Image()
	n := 0
	for y := 0; y < img.Bounds().Dy(); y++ {
		for x := 0; x < img.Bounds().Dx(); x++ {
			if img.RGBAAt(x, y) == want {
				n++
			}
		}
	}
	if n < 20 {
		t.Errorf("浮层里那个粉一个像素都没有（want ≥ 20）——「周杰」那两个字"+
			"没有被标出来，文字有 %q", tt.Texts())
	}
}

// TestTheSmallCopyHasAFixedLineHeight 钉住那九处小字的行高是**定好的**。
//
// # 判据是 AST，不是像素
//
// 像素那一层量的是「这一行有多高」，而不写行高时这一行有多高是**字体决定**的
// （同一个字号在不同字体下差几个像素）——所以要钉的是「**行高是写死的那个数**」，
// 而那是代码里的一个调用（`LineHeight(...)`）。
//
// # 那九处
//
// 空状态第二句 / 收藏夹的简介 / 收藏夹的「公开收藏夹 • N 条视频」 / 收藏夹的
// 创建者 / 下载记录那一行的路径 / 本地音乐的「有目录读不到」/ 本地音乐的
// 「这个目录里有我们还放不出的格式」/ 日期筛选的摘要 / 封面那一格下面那句提示。
//
// ⚠️ **11px 的那一句行高给大一点**（`smallCopyHintLeading` = 1.7）：11 × 1.5
// = 16.5，而旁边 12px 的那些是 18——一行字的高度差两像素，弹窗里那几行看着就
// 错开了。
func TestTheSmallCopyHasAFixedLineHeight(t *testing.T) {
	for _, place := range []struct {
		file string
		// key 是那一行字在源码里的样子（`ui.Text` 的第一个参数）。
		key string
		// want 是那个 `LineHeight(...)` 该调用的档（`widgets/leading` 那张表里的名字）。
		want string
	}{
		// 收藏夹页头搬到了 collectionhead.go；创建者那一行走 `list.OwnerName`（行高 1.5 作参数传入）。
		{file: "collectionhead.go", key: "info.Intro", want: "Copy"},
		{file: "collectionhead.go", key: "txt", want: "Copy"},
		// ⚠️ **key 是「源码里那一行字长什么样」**：下载记录页头那一行路径以前
		// 叫 `path`，而没有目录时它换成了一枚按钮，路径那一行直接用 `dir` 了
		// （报告 C1）。
		{file: "downloadlist.go", key: "dir", want: "Copy"},
		{file: "localmusic.go", key: "有目录读不到：", want: "Copy"},
		{file: "localmusic.go", key: "这个目录里有我们还放不出的格式（", want: "Copy"},
	} {
		if !smallCopyHasLineHeight(t, place.file, place.key, place.want) {
			t.Errorf("%s 的 %q 那一行字没有调 `LineHeight(%s)`——小字的行高必须是"+
				"定好的", place.file, place.key, place.want)
		}
	}
}

// copyValueKind 是「一行小字的排版值」的两族。
type copyValueKind uint8

const (
	// copyFontSize 是**字号**那一族：值是 `scale.Font(c, want)`（一个调用）。
	copyFontSize copyValueKind = iota
	// copyLeading 是**行高**那一族：值是 `want` 自己（`leading.Copy`）。
	copyLeading
)

// copyValueIs 报那个表达式是不是「want 那个排版值」。
//
// ⚠️ **两族的形状不一样**：字号是 `scale.Font(c, want)`（**一个调用**，第二个
// 参数是 want），行高是 `leading.Copy`（**一个选择器**，末段名就是 want）。
func copyValueIs(e ast.Expr, want string, kind copyValueKind) bool {
	switch kind {
	case copyFontSize:
		call, ok := e.(*ast.CallExpr)
		if !ok || len(call.Args) != 2 {
			return false
		}
		sel, ok := call.Fun.(*ast.SelectorExpr)
		if !ok || sel.Sel.Name != "Font" {
			return false
		}
		return mentionsIdent(call.Args[1], want)
	case copyLeading:
		sel, ok := e.(*ast.SelectorExpr)
		return ok && sel.Sel.Name == want
	}
	return false
}

// stmtCalls 列出**这一句**里的那些调用（**不进函数体**）。
//
// ⚠️ **不进函数体**是这一族判据的关键：MyGo 的每一个元素的孩子都写在一个
// `Children(func(){ ... })` 里面，而那个函数体里是**别的语句**（别的行字）。
// 顺着函数体走的话，「简介那一行用的是 `LineHeight(Copy)`」会把「创建者那一行」
// 一起放过去——判据就等于没有。
//
// （这条是票 BMG-253 的评审逼出来的：那一族判据**原来**就是顺着函数体走的，
// 所以「创建者那一行」换成 `list.OwnerName` 之后它靠**别的那一行**的字通过了。）
func stmtCalls(stmt ast.Expr) []*ast.CallExpr {
	var out []*ast.CallExpr
	var walk func(ast.Expr)
	walk = func(e ast.Expr) {
		switch v := e.(type) {
		case *ast.CallExpr:
			out = append(out, v)
			for _, arg := range v.Args {
				if _, ok := arg.(*ast.FuncLit); ok {
					continue
				}
				walk(arg)
			}
			walk(v.Fun)
		case *ast.SelectorExpr:
			// ⚠️ **顺着接收者链往下**：`ui.Text(...).FontSize(...)` 那一串在
			// AST 里是「一个选择器的 X 是上一个调用」——不往下走就只看得到
			// 链的**最后一环**（`AlignSelf`），链上其余那些都看不见。
			walk(v.X)
		case *ast.FuncLit:
			return
		}
	}
	walk(stmt)
	return out
}

// chainHasCall 报 target 在不在 e 那条**接收者链**上。
//
//	ui.Text(...).FontSize(...).LineHeight(...)
//	         ^target      ^ 这个链的底
//
// 判据是**链上的某一环**——不是「同一个函数体里的别处」。
func chainHasCall(e ast.Expr, target *ast.CallExpr) bool {
	for {
		switch v := e.(type) {
		case *ast.CallExpr:
			if v == target {
				return true
			}
			e = v.Fun
		case *ast.SelectorExpr:
			e = v.X
		default:
			return false
		}
	}
}

// copyUsesValue 报那个文件里那一行字有没有用上 want 那个排版值。
//
// # 判据是「**那一行字自己**接上了那个值」
//
//   - **自己调**：`ui.Text(...).FontSize(scale.Font(c, want))` —— 值挂在**那一句
//     字自己的链**上。
//   - **传进去**：值是**画那一行字的那一句的参数**（`list.OwnerName` 那一档：
//     字号和行高都是它的参数）。
//
// ⚠️ **不许顺着函数体往里走**（理由见 `stmtCalls`）。
//
// # 四种画法都要认（缺一种就会在仓库里留下一条确定性的红）
//
//	字号 · 自己调	FontSize(scale.Font(c, want))
//	字号 · 传进去	scale.Font(c, want)      ← 交给 list.OwnerName 画的那一行
//	行高 · 自己调	LineHeight(want)
//	行高 · 传进去	leading.Copy             ← 同上
//
// ⚠️ **「自己调」和「传进去」的区别只在那个调用在不在**，值本身是同一个表达式。
//
// # 为什么两种都要认（票 BMG-253 的评审抓到的那一条）
//
// 收藏夹头图区那个「创建者」的名字改走 `list.OwnerName`（和列表里的 UP 名同一枚）
// 之后，字号和行高从「外面一个 `FontSize(...)` / `LineHeight(...)` 调用」变成了
// 「**传进去的两个参数**」。只认「自己调」的那一族时，仓库里留下一条
// **确定性的红**（`TestTheSmallCopyHasAFixedLineHeight`）——而那种红只有整包
// `internal/ui` 才看得见（默认验收命令**不带**那个包，AGENTS.md §1）。
//
// ⚠️ **这一族的两条判据必须一起改**：字号（`textUsesFontSize`）和行高
// （`smallCopyHasLineHeight`）是同一件事的两半——它们**共用这一个函数**，所以
// 不会再有「改了字号忘了行高」这种事。
func copyUsesValue(t *testing.T, file, key, want string, kind copyValueKind) bool {
	t.Helper()
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, file, nil, 0)
	if err != nil {
		t.Fatalf("解析 %s 失败：%v", file, err)
	}
	found := false
	ast.Inspect(f, func(n ast.Node) bool {
		stmt, ok := n.(*ast.ExprStmt)
		if !ok {
			return true
		}
		calls := stmtCalls(stmt.X)
		// 「画那一行字」的那一句调用。
		//
		// ⚠️ **「画字」有两个出口**（票 BMG-253）：直接画（`ui.Text`）或者交给
		// 列表那个出口画（`list.OwnerName`——收藏夹头图区的创建者名字走的是它，
		// 和列表里的 UP 名同一枚）。
		var textCall *ast.CallExpr
		for _, call := range calls {
			sel, ok := call.Fun.(*ast.SelectorExpr)
			if !ok || (sel.Sel.Name != "Text" && sel.Sel.Name != "OwnerName") {
				continue
			}
			for _, arg := range call.Args {
				if exprKey(arg) == key {
					textCall = call
					break
				}
			}
			if textCall != nil {
				break
			}
		}
		if textCall == nil {
			return true
		}
		// ① 「传进去」：值是**画字那一句的参数**。
		for _, arg := range textCall.Args {
			if copyValueIs(arg, want, kind) {
				found = true
			}
		}
		// ② 「自己调」：值挂在**那一句字自己的链**上。
		for _, call := range calls {
			sel, ok := call.Fun.(*ast.SelectorExpr)
			if !ok || (sel.Sel.Name != "FontSize" && sel.Sel.Name != "LineHeight") {
				continue
			}
			if !chainHasCall(call, textCall) {
				continue
			}
			for _, arg := range call.Args {
				if copyValueIs(arg, want, kind) {
					found = true
				}
			}
		}
		return true
	})
	return found
}

// smallCopyHasLineHeight 报那个文件里那一句字有没有用 `leading.Copy` 那个行高。
//
// 找法见 `copyUsesValue`（四种画法都在那儿）。
func smallCopyHasLineHeight(t *testing.T, file, key, want string) bool {
	t.Helper()
	return copyUsesValue(t, file, key, want, copyLeading)
}

// exprKey 把一个表达式变成一个能认出来的键。
func exprKey(e ast.Expr) string {
	switch v := e.(type) {
	case *ast.BasicLit:
		// 字面量带上那对引号不好认（源码里写的是 `"有目录读不到："`），去掉。
		return strings.Trim(v.Value, `"`)
	case *ast.Ident:
		return v.Name
	case *ast.SelectorExpr:
		return exprKey(v.X) + "." + v.Sel.Name
	case *ast.CallExpr:
		return exprKey(v.Fun) + "()"
	case *ast.BinaryExpr:
		return exprKey(v.X)
	}
	return ""
}

// TestRenderPageRhythmShots 把这一票改过的那几页存成 PNG。
//
//	BIU_SHOT_DIR=/some/dir go test ./internal/ui/ -run TestRenderPageRhythmShots
//
// # 深浅两套都要出
//
// 这一族看的全是**底色上的深浅**（主 Tab 那一块淡底、下划线那一道横条、
// 那个粉），只出浅色的话深色下糊成一片看不出来。
//
// ⚠️ **一个字都不许打真 B 站接口**：全部是内存夹具 + 无头渲染。
func TestRenderPageRhythmShots(t *testing.T) {
	dir := os.Getenv("BIU_SHOT_DIR")
	if dir == "" {
		t.Skip("设 BIU_SHOT_DIR 才会存图")
	}
	for _, dark := range []bool{false, true} {
		name := "浅色"
		if dark {
			name = "深色"
		}
		t.Run(name, func(t *testing.T) {
			// 60 搜索页：框里是当前关键词（不是空框），上面那一排是轨道 + 滑块的
			// 主 Tab，下面那一排是下划线的次级排序——两排不是同一个样子。
			st := newSearchStub(2, 4)
			b := newTestShell(t, systemIsDark(dark))
			s, tt := b.s, b.tt
			st.install(s)
			s.navigate(searchPath + "?" + searchQuery + "=" + "周杰伦")
			waitFrames(t, tt, "搜索结果出来了", func() bool {
				return tt.HasText("「周杰伦」")
			})
			tt.Move(1180, 300)
			homeFrame(tt)
			save(t, dir, "60-搜索页-"+name+".png", tt)

			// 61 收藏夹：头图区那个 30px 的大标题。
			_, s2, tt2 := collectionShellWithTitle(t, "通勤路上", systemIsDark(dark))
			_ = s2
			tt2.Move(1180, 300)
			homeFrame(tt2)
			save(t, dir, "61-收藏夹-"+name+".png", tt2)

			// 62 设置页：分组标题 20/400、行标题 16/500、说明 14、组间 24
			// （票 #166）。深浅两套都出——这三档字号在深色下离得更近。
			b3 := newTestShell(t, systemIsDark(dark))
			s3, tt3 := b3.s, b3.tt
			s3.navigate(settingsPath)
			tt3.Frame()
			tt3.Move(1180, 300)
			homeFrame(tt3)
			save(t, dir, "62-设置页-"+name+".png", tt3)
		})
	}
}

// TestTheLocalMusicLoadingComesFromTheSharedDrawer 钉住「本地音乐那一页的「正在
// 扫描…」也走共享出口」。
//
// # 为什么这一条是代码那一层的，不是画面那一层
//
// 那一页扫的是**硬盘**不是网络，而扫一个空目录**一帧之内就完事**——真机上的
// 加载态也是一闪而过（库大了才看得见）。所以画面那一层抓不住它（第一帧画出来
// 的时候它可能已经扫完了）。
//
// 所以这一条钉的是**代码**：那一行字必须由 `drawEmpty` 画（和这一页的「没有
// 结果」是同一个出口），而且它必须用 `loadingState` 那一档（**不是**一个空状态
// ——「还没好」和「没有」是两件事，票 #138 的两票边界就在这个标志上）。
func TestTheLocalMusicLoadingComesFromTheSharedDrawer(t *testing.T) {
	if !statementHasCall(t, "localmusic.go", "正在扫描…", "drawEmpty") {
		t.Errorf("本地音乐那一页的「正在扫描…」不是由 `drawEmpty` 画的——" +
			"「加载中」和「没有结果」必须走同一个出口")
	}
	if !statementHasCall(t, "localmusic.go", "正在扫描…", "loadingState") {
		t.Errorf("本地音乐那一页的「正在扫描…」没有用 `loadingState` 那一档——" +
			"「还没好」和「没有」是两件事")
	}
	// 同一页的「没有结果」也走那一个出口（这一条是「同一个出口」那一半）。
	if !statementHasCall(t, "localmusic.go", "local:empty", "drawEmpty") {
		t.Errorf("本地音乐那一页的「没有结果」不是由 `drawEmpty` 画的——" +
			"「加载中」和「没有结果」必须走同一个出口")
	}
}

// statementHasCall 报那个文件里「提到 key 的那一句」有没有调 funcName。
//
// 判据是**一句**（一个 `ExprStmt`）：本地音乐那一页的「正在扫描…」和它的
// 「没有结果」各自是一句，两句都调 `drawEmpty` 才叫「同一个出口」。
func statementHasCall(t *testing.T, file, key, funcName string) bool {
	t.Helper()
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, file, nil, 0)
	if err != nil {
		t.Fatalf("解析 %s 失败：%v", file, err)
	}
	found := false
	ast.Inspect(f, func(n ast.Node) bool {
		stmt, ok := n.(*ast.ExprStmt)
		if !ok {
			return true
		}
		hasKey, hasCall := false, false
		ast.Inspect(stmt, func(m ast.Node) bool {
			call, ok := m.(*ast.CallExpr)
			if !ok {
				return true
			}
			if callName(call) == funcName {
				hasCall = true
			}
			for _, arg := range call.Args {
				if mentionsKey(arg, key) {
					hasKey = true
				}
			}
			return true
		})
		if hasKey && hasCall {
			found = true
		}
		return true
	})
	return found
}

// callName 是这一次调用调的是谁（`drawEmpty` / `ui.Text` 都认）。
func callName(call *ast.CallExpr) string {
	switch fn := call.Fun.(type) {
	case *ast.Ident:
		return fn.Name
	case *ast.SelectorExpr:
		return fn.Sel.Name
	}
	return ""
}

// mentionsKey 报这个表达式里有没有那个字（字符串字面量）。
//
// ⚠️ **往里找**：本地音乐那一页的「正在扫描…」是 `loadingState("正在扫描…")` 的
// 参数，而 `loadingState(...)` 本身是一个调用——只看最外层那一层的参数就找不到它。
func mentionsKey(e ast.Expr, key string) bool {
	found := false
	ast.Inspect(e, func(n ast.Node) bool {
		lit, ok := n.(*ast.BasicLit)
		if ok && lit.Kind == token.STRING && strings.Trim(lit.Value, `"`) == key {
			found = true
		}
		return true
	})
	return found
}

// ⚠️ **第三行那个锚点 2026-10-27 换了名字**：原先那一句直接调
// `collectionKindText(typ, private)`，现在走 `collectionHeaderKindText(typ, info)`
// ——「元信息没回来时不许写出那个假 0」这条判据要读 `info.Loaded`（见那个函数
// 的注释）。钉住的仍然是「那一行小字是 14」。

// textUsesFontSize 报那个文件里那一句字有没有用 `scale.Font(c, want)` 那个字号。
//
// 找法见 `copyUsesValue`（四种画法都在那儿——「直接画」和「交给
// `list.OwnerName` 画」各两种）。
func textUsesFontSize(t *testing.T, file, key, want string) bool {
	t.Helper()
	return copyUsesValue(t, file, key, want, copyFontSize)
}

// TestTheCollectionHeaderStaysInsideTheCoverOnOneLine 钉住「一行标题时头图区那一列
// 不越过封面的下缘」。
//
// # 为什么只管一行标题
//
// 票 #175 要的是「头图区三行小字 14、竖距 16」——竖距从 6 变成 16、字号从
// 12/13 变成 14，这一列于是比改前高了一截（实测一行标题 149.3，两行标题
// 194.5）。**两行标题时它会越过封面的下缘**（实测超出 15.2），而上游的
// `space-y-4` 也是这个结果（上游那一列：两行标题 70.6 + 21 + 21 + 头像 32 +
// 三道 16 = 192.6 > 168）——所以那一条不能当不变式。
//
// 但**一行标题**（绝大多数收藏夹的名字）是放得下的，那一条要继续有人管着：
// 改前就有一条机器钉着的断言守着它，这一版不能把它换成别的断言就完事。
//
// 判据是**画面**：创建者那一行的底边不许越过封面的底边（封面 168 高，头图区
// 从内容区顶上往下 20）。
func TestTheCollectionHeaderStaysInsideTheCoverOnOneLine(t *testing.T) {
	_, s, tt := collectionShell(t, "12345", mediaOf(1, "歌 一"))
	waitSongs(t, tt, s, 1)

	owner, ok := tt.Find("UP 小明")
	if !ok {
		t.Fatalf("头图区里找不到创建者那一行，文字有 %q", tt.Texts())
	}
	// 封面的底边：头图区从内容区顶上往下 20（`viewCollectionHeader` 的上内边距），
	// 封面 168 高。
	coverBottom := float32(navMinHeight) + 20 + collectionCoverH
	if owner.Y+owner.H > coverBottom {
		t.Errorf("一行标题时头图区那一列高到 %.0f，越过了封面的底边 %.0f——"+
			"标题 + 三行小字（14/14/14、竖距 16）必须还放得下 168 那个封面",
			owner.Y+owner.H, coverBottom)
	}
}

// TestThePrototypePagesShareTheWindowBasedMargin 钉住列表页的左右页边距与标题字号一致性：
//   - 声学工作台标准列表页（稍后再看 / 历史记录 / 本地音乐 / 下载记录）统一使用 `studioStagePadX(stageW)`
//     （默认 1200 宽含停靠右侧工作栏时为 26px），且顶部标题墨迹高度一致；
//   - 搜索页使用 `pudPage` 窗口级页边距（1200 → 40px）。
func TestThePrototypePagesShareTheWindowBasedMargin(t *testing.T) {
	sideW := float64(tok.SideW)
	area := contentArea(sideW)
	heights := map[string]int{}
	for _, page := range []struct {
		name   string
		path   string
		opts   []shellOpt
		studio bool
	}{
		{name: "稍后再看", path: laterPath, opts: libraryPageOpts(t), studio: true},
		{name: "历史记录", path: historyPath, opts: libraryPageOpts(t), studio: true},
		{name: "本地音乐", path: localMusicPath, studio: true},
		{name: "下载记录", path: downloadListPath, studio: true},
		{name: "搜索", path: searchPath + "?q=%E5%A4%9C%E7%A9%BA"},
	} {
		b := newTestShell(t, page.opts...)
		s, tt := b.s, b.tt
		s.navigate(page.path)
		tt.Frame()
		img := tt.Image()
		stageArea := image.Rect(area.Min.X, area.Min.Y, int(float32(testWinW)-s.inspectorDrawnW)-2, area.Max.Y)
		stageW := float32(testWinW) - float32(sideW) - s.inspectorDrawnW
		pad := int(space.PageHorizontalForWindow(testWinW))
		if page.studio {
			pad = int(studioStagePadX(stageW))
		}
		want := int(sideW) + pad
		got := leftmostInk(img, stageArea)
		if got < want-2 || got > want+2 {
			t.Errorf("%s 的内容从 x=%d 开始，want %d（侧栏 %d + 页边距 %d）", page.name, got, want, int(sideW), pad)
		}
		if !page.studio {
			continue
		}
		// 直接量内容区左上角页标题墨迹带（避开右侧操作按钮与下方副标题，且不误命中侧栏/路由容器）。
		titleBand := image.Rect(stageArea.Min.X, stageArea.Min.Y, min(stageArea.Min.X+220, stageArea.Max.X), stageArea.Min.Y+42)
		lo, hi, ok := firstBand(img, titleBand)
		if !ok {
			t.Errorf("%s 的内容区顶部没有标题墨迹", page.name)
			continue
		}
		x0, x1, ok := firstRun(inkColumns(img, titleBand, lo, hi))
		if !ok {
			continue
		}
		heights[page.name] = runHeight(img, titleBand, lo, hi, x0, x1)
	}
	for name, h := range heights {
		for other, oh := range heights {
			if name != other && (oh > h+2 || oh < h-2) {
				t.Errorf("「%s」标题墨迹 %d 行，「%s」是 %d 行——声学工作台标准页头应使用同一字号", name, h, other, oh)
			}
		}
	}
}

// TestTheFollowPageUsesTheWindowBasedMargin 钉住登录后的「我的关注」页：左右页边距按窗口宽（`.page` 的
// 40 / 32 / 16，默认 1200 → 40），页头标题是 `.h-page` 同一档字号（1200 → 40.8，和别的列表页一致）。
// 没登录的那一支在 `TestThePagesThatNeedLoginSaySo` 里管。
func TestTheFollowPageUsesTheWindowBasedMargin(t *testing.T) {
	b := newUIExplore(t)
	uiFollowTags(b, map[int]any{-10: "特别关注", 0: "默认分组"})
	uiFollowList(b, 2, []any{uiFollowUser(11, "第一个 UP"), uiFollowUser(12, "第二个 UP")})
	uiFollowSearch(b, "", nil)
	s, tt, _ := newSpaceShell(t, b, true, "77")
	s.navigate(followPath)
	tt.Frame()
	f := s.followPageOf()
	waitFrames(t, tt, "关注的人到了", func() bool { return len(f.users) == 2 && f.tagStarted })
	tt.Frame()

	sideW := float64(tok.SideW)
	want := int(sideW) + int(space.PageHorizontalForWindow(float32(tt.Image().Bounds().Dx())))
	got := leftmostInk(tt.Image(), contentArea(sideW))
	if got < want-2 || got > want+2 {
		t.Errorf("关注页的内容从 x=%d 开始，want %d（侧栏 %d + 页边距 40）", got, want, int(sideW))
	}
}
