// 我的关注：左边分组栏、右边搜索 + 两列 UP 主卡片（「深夜唱片行」，原型 `PAGES.follow` /
// CSS `.split` `.group-col` `.ucard`，DESIGN.md §0′.T3）。取数、翻页、分组、搜索、取关的
// 机器都在 `follow.go`，这里只管长什么样。
package ui

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/ShellMonster/PudMusic/internal/app"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/leading"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/list"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/motion"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/pud"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/scale"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/skeleton"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/space"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/tok"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/typo"
	"github.com/egoist/mygo/ui"
)

// 原型 `.split { grid-template-columns: 200px 1fr; gap: 40px; margin-top: 24px }`。
const (
	followGroupW   float32 = 200
	followCardGap  float32 = 16
	followMinCardW float32 = 300
)

// followColumnsFor 是卡片排几列：原型 `--od-cols:2` 是行内样式，任何窗口宽都是两列。
func followColumnsFor(w float32) int { return 2 }

// followSplitStacked 报关注页是否将左侧分组栏收为顶部的横向标签排：
// 窗口宽 ≤ 1024，或右侧 Context Rail 停靠后中心舞台不足以并排容纳
// 200px 分组栏、40px 间距与两列不低于 300px 的 UP 主卡片。
//
// `bodyW` 由 `viewFollow` 每帧按 `pageBodyW` 算一次后传下来，避免在单帧内
// 多次重复读取 `SettingsSnapshot`。
func followSplitStacked(winW, pad, bodyW float32) bool {
	if winW <= 1024 {
		return true
	}
	sideBySideLane := bodyW - 2*pad - (followGroupW + space.Px40)
	return sideBySideLane < 2*followMinCardW+followCardGap
}

// viewFollowSplit 是页头下面那一整块：左分组栏，右工具条 + 网格。
func (s *Shell) viewFollowSplit(c *ui.Context, f *followPage, winW, pad, bodyW float32) {
	stacked := followSplitStacked(winW, pad, bodyW)
	layout := followGridLayoutOf(pad, bodyW, stacked)
	right := func() {
		ui.Column(c).Grow(1).Shrink(1).MinWidth(0).FillHeight().Children(func() {
			s.viewFollowToolbar(c, f)
			s.viewFollowGrid(c, f, layout)
		})
	}
	// 窗口 ≤ 1024 或右侧工作栏停靠后剩余内容区不够宽：`.split` 变单列（缝 24），
	// 分组栏变成一排横着的按钮、没有「分组」小标题和分隔线，避免两列卡片被压扁。
	if stacked {
		ui.Column(c).Key("follow:split").Grow(1).Gap(space.Px24).
			Margin(space.Px24, space.None, space.None, space.None).Children(func() {
			s.viewFollowGroups(c, f, stacked)
			right()
		})
		return
	}
	ui.Row(c).Key("follow:split").Grow(1).Gap(space.Px40).AlignItems(ui.Start).
		Margin(space.Px24, space.None, space.None, space.None).Children(func() {
		s.viewFollowGroups(c, f, stacked)
		right()
	})
}

// viewFollowGroups 是左边那一栏（原型 `.group-col`：宽 200，项距 2；「分组」小标题 12 号
// text-3，项 8/12 内边距、圆角 8、14 号次要色，计数等宽 12 号 text-3；当前项 surface-2 底
// 正文色 600；「全部关注」和分组之间一道 1 像素分隔线）。
//
// 分组还在拉 / 拉失败 / 还没有分组，三句话一句都不能少：B 站返回空数组和「我们没拉到」
// 是两件事。
func (s *Shell) viewFollowGroups(c *ui.Context, f *followPage, narrow bool) {
	pl := tok.Of(c.Theme())
	var box ui.Element
	if narrow {
		box = ui.Row(c).Key("follow:groups").Label("关注分组栏").FillWidth().Wrap().Gap(space.Px8).AlignItems(ui.Center).
			Padding(space.Px10).Radius(tok.R14).Background(pl.Surface).Border(1, pl.Line)
	} else {
		box = ui.Column(c).Key("follow:groups").Label("关注分组栏").Width(followGroupW).Shrink(0).Gap(space.Px2).
			Padding(space.Px10).Radius(tok.R14).Background(pl.Surface).Border(1, pl.Line)
	}
	box.Children(func() {
		if !narrow {
			ui.Text(c, "关注分组").FontSize(scale.Font(c, scale.Size11)).FontWeight(600).TextColor(pl.Text3).
				Padding(space.Px4, space.Px10, space.Px6, space.Px10)
		}
		item := func(tab, label string, n int) {
			on := f.tab == tab
			b := ui.ButtonBase(c).Key("follow:group:"+tab).Label(label).
				Padding(space.Px8, space.Px10).Radius(tok.R10).AlignItems(ui.Center).Gap(space.Px8)
			if !narrow {
				b = b.FillWidth()
			}
			fg := pl.Text2
			switch {
			case on:
				b, fg = b.Background(pl.AccentSoft), pl.AccentText
			case b.Hovered():
				b, fg = b.Background(pl.Hover), pl.Text
			}
			b = b.Transition(motion.Fade)
			b.Children(func() {
				t := ui.Text(c, label).FontSize(scale.Font(c, scale.Size13)).TextColor(fg).SingleLine().Ellipsis("…").Grow(1)
				if on {
					t.FontWeight(600)
				}
				if n > 0 {
					pillBg, pillFg := pl.Surface2, pl.Text3
					if on {
						pillBg, pillFg = pl.Surface, pl.AccentText
					}
					ui.Box(c).Padding(space.Px2, space.Px6).Radius(tok.Pill).Background(pillBg).Children(func() {
						typo.Mono(ui.Text(c, fmt.Sprint(n))).FontSize(scale.Font(c, scale.Size11)).TextColor(pillFg).SingleLine()
					})
				}
			})
			if b.Clicked() && !on {
				f.tab = tab
				s.applyFollowTab(f)
			}
		}
		note := func(txt string) {
			ui.Text(c, txt).FontSize(scale.Font(c, scale.Size12)).TextColor(pl.Text3).
				Padding(space.Px4, space.Px10).MaxLines(2).Ellipsis("…")
		}
		item(followTabAll, "全部关注", f.total)
		switch {
		case !f.tagStarted && f.tagErr != nil:
			note("分组没拉出来：" + f.tagErr.Error())
			if pud.Button(c, "follow:tag-retry", pud.Quiet, pud.Sm, "重试拉分组", "refresh").Clicked() {
				f.tagErr, f.tagLoading = nil, true
				go s.fetchFollowTags(context.Background(), f)
			}
			return
		case !f.tagStarted:
			note("正在加载分组…")
			return
		}
		if !narrow {
			ui.Box(c).FillWidth().Height(1).Background(pl.LineSoft).Margin(space.Px6, space.Px4, space.Px6, space.Px4)
		}
		for _, tg := range f.tags {
			name := tg.Name
			if name == "" {
				name = "这一组"
			}
			item(followTagTab(tg.ID), name, tg.Count)
		}
		if len(f.tags) == 0 {
			// 一个分组都没有也要说一句，不然用户以为整栏没拉出来。
			note("还没有分组")
		}
	})
}

// viewFollowToolbar 是右边顶上的搜索（原型 `liveInput('follow-q')`：32 高胶囊、180 宽输入）。
//
// 只在「全部关注」画：B 站的搜索接口搜的是关注的全集，搜不出某一组里的谁。回车才搜、
// 不防抖（上游就是这样）。排序下拉没有做：关注接口里没有粉丝数 / 获赞数可排。
func (s *Shell) viewFollowToolbar(c *ui.Context, f *followPage) {
	if f.tab != followTabAll {
		return
	}
	pl := tok.Of(c.Theme())
	ui.Row(c).Key("follow-search").FillWidth().Gap(space.Px12).AlignItems(ui.Center).
		Margin(space.None, space.None, space.Px16, space.None).Children(func() {
		in := pud.MiniSearch(c, "follow:q", &f.draft, followSearchLabel, 180)
		if in.Submitted() {
			s.searchFollow(f, strings.TrimSpace(f.draft))
		}
		if f.applied != "" {
			ui.Text(c, "正在搜「"+f.applied+"」").FontSize(scale.Font(c, scale.Size12)).TextColor(pl.Text3).
				MaxLines(1).Ellipsis("…")
			if pud.Button(c, "follow:q-clear", pud.Quiet, pud.Sm, "清空搜索", "").Clicked() {
				f.draft = ""
				s.searchFollow(f, "")
			}
		}
	})
}

// viewFollowCard 画一张 UP 主卡（原型 `.ucard`，`pud.UCard`）。整张卡点一下进他的空间；
// 右边的「已关注」是幽灵键，点了取消关注（后台跑，下一帧开头收结果，见 `unfollowFromFollowCard`）。
//
// 原型卡上有 LV 角标和「粉丝 · 获赞」一行，关注接口不给这两样：LV 不画，那一行写认证说明
// （`official_verify.desc`，有就写）。头像底色用 mid 派生的一个稳定色。
func (s *Shell) viewFollowCard(c *ui.Context, u app.FollowUser, w float32) {
	ev := pud.UCard(c, followKeyOf(u.Mid), pud.UpCard{
		Name: u.Name, Sign: u.Sign, Stats: u.Official,
		Tint: faceTint(u.Mid), Face: s.upFaceDraw(u.Face), Following: true,
	}, w)
	switch {
	case ev.Follow:
		s.unfollowFromFollowCard(u)
	case ev.Open && u.Mid > 0:
		s.navigate(upPathOf(u.Mid))
	}
}

// faceTint 是没有头像图时的头像底色：按 mid 在几个压低了的色相里挑一个（稳定，同一个人
// 永远同一个色）。
func faceTint(mid int64) ui.Color {
	palette := [...]ui.Color{
		ui.RGB(61, 74, 110), ui.RGB(110, 70, 61), ui.RGB(61, 105, 84),
		ui.RGB(98, 70, 110), ui.RGB(110, 96, 61), ui.RGB(61, 98, 110),
	}
	if mid < 0 {
		mid = -mid
	}
	return palette[mid%int64(len(palette))]
}

// followCardLaneWidth 是右边那一格（工具条 + 卡网格）实际有多宽：页面体
// （`bodyW`）减掉左右页边距，再减掉左分组栏和两栏之间那道缝。收成单列
// （`stacked`）时，右格就是「页面体 − 左右页边距」。
//
// ⚠️ **它是算出来的，不是量的**：骨架画出来的时候网格容器还没被 `Bounds()`
// 量到（要下一帧），等它量到骨架已经不在了——所以和 `pageBodyW` 一样按
// 「内容区 − 固定的那几项」算，首帧就对。真网格也用这一份，不再拿 `List`
// 的内容宽反推，避免首帧的反馈把卡片压窄。
func followCardLaneWidth(pad, bodyW float32, stacked bool) float32 {
	lane := bodyW - 2*pad
	if !stacked {
		lane -= followGroupW + space.Px40
	}
	return lane
}

// followGridLayout 是这一帧关注卡网格的全部几何输入：列数和格子宽。
//
// ⚠️ **骨架和真网格必须从这里取**：两份各自算的话，首帧还没有测量值的那
// 一侧会掉进另一份兜底，数据一到整格就换宽。这里只认一个来源：
// `followCardLaneWidth`（内容区减去侧栏、页边距和分组栏）。
type followGridLayout struct {
	cols int
	cell float32
}

func followGridLayoutOf(pad, bodyW float32, stacked bool) followGridLayout {
	lane := max(followCardLaneWidth(pad, bodyW, stacked), 0)
	cols := followColumnsFor(lane)
	return followGridLayout{cols: cols, cell: pud.CellWidth(lane, cols, followCardGap)}
}

// ─────────────────────────────────────────────────────────────────────────────
// 骨架屏：首屏还在拉的时候，先把「两列关注卡」摆成灰块
// ─────────────────────────────────────────────────────────────────────────────

// followSkeletonLabel 是骨架占位件在无障碍树 / Tester 里的名字。
//
// ⚠️ **Label 而不是 Key**：Tester 的 `Find` 认的是「画着的字或挂着的名字」，
// 不认 key；挂 Label 让「这一格里有什么」可以在测试里按名字量位置（头像在左、
// 按钮在右、两列缝 16——见 `follow_skeleton_test.go`）。名字带序号，于是**同
// 一格的两个状态（骨架/真卡）不会撞上**：数据回来时 Label 整个换掉。
//
// part 为空是整张卡，非空是卡上的某个件（「头像」/「按钮」）。
func followSkeletonLabel(idx, part string) string {
	if part == "" {
		return "关注占位:" + idx
	}
	return "关注占位:" + idx + ":" + part
}

// followSkeletonCard 画一张关注卡的骨架（`.ucard` 的影）：56 圆头像 + 名字条
// + 两行小字条 + 右侧一枚按钮大小的药丸占位。布局尺寸全部照 `pud.UCard`：
// 16 内边距、16 缝、56 头像、`tok.BtnSmH` 高的按钮、1px `p.Line` 的边框
// （真卡 `ButtonBase` 上那 1px 会让头像左缘比骨架外框的内边距再进 1——没有它
// 数据回来那一帧所有件都横着挪 1 像素）。
func followSkeletonCard(c *ui.Context, idx string, w float32) {
	p := tok.Of(c.Theme())
	key := "follow:skel:" + idx
	ui.Row(c).Key(key).Label(followSkeletonLabel(idx, "")).Width(w).Shrink(1).MinWidth(0).
		Padding(space.Px16).Gap(space.Px16).AlignItems(ui.Center).Radius(tok.R12).
		Border(1, p.Line).
		Children(func() {
			skeleton.Block(c, key+":av", 56, 56, 28).Label(followSkeletonLabel(idx, "头像"))
			ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Children(func() {
				// ⚠️ **字条宽按真卡的份数给，不按卡宽比例**：真卡上「名字 16 /
				// 签名 13 / 认证 12」是三行不同长的字，骨架用三根不同长的条
				// 模拟；拿卡宽乘比例的话窄卡里字条会比真字短一截、宽卡里长一截。
				// `.Shrink(1)` 允许窄卡把它们压短——真卡的字也是 `Shrink(1)`
				// 让位给按钮。
				//
				// ⚠️ **高度按真卡的行高给**：14/12/12 那种估法让占位卡比真卡
				// 矮十像素，数据回来整行还会往上跳一下。这里用同一套字号 ×
				// `leading.Body`，下面两行再补真卡那 2 像素的上边距。
				line := func(size float32) float32 { return scale.Font(c, size) * leading.Body }
				skeleton.Block(c, key+":n", 140, line(scale.Size16), tok.R4).Shrink(1)
				skeleton.Block(c, key+":s", 200, line(scale.Size13), tok.R4).
					Margin(space.Px2, space.None, space.None, space.None).Shrink(1)
				skeleton.Block(c, key+":o", 120, line(scale.Size12), tok.R4).
					Margin(space.Px2, space.None, space.None, space.None).Shrink(1)
			})
			// 按钮占位取「已关注」那一枚的 Sm 档（32 高），宽按那一枚的实测
			// （三个 13px 字 + 左右 14 内边距 ≈ 66）。Shrink(0) 不许它被压：
			// 窄卡里中间那一列已经 `Shrink(1)` 会让路，按钮永远贴在右缘
			//（真卡上它也是 `Shrink(0)`，同一档）。
			skeleton.Block(c, key+":btn", 66, tok.BtnSmH, tok.Pill).Shrink(0).Label(followSkeletonLabel(idx, "按钮"))
		})
}

// viewFollowSkeleton 是「右边那一格还在拉第一页」时画的：和真网格同一个形状
// 的两列骨架（用户 2026-11-03 拍板「一行 5~6 个、差不多 4 行」——但列数断点
// 归 `followColumnsFor` 管，骨架照它的列数摆，行数摆满一首屏）。
//
// ⚠️ **不用 `viewLoading`（八行歌曲占位）**：那一格的形状和真卡差太远——
// 回来那一帧行高、列宽一起跳，加上关注卡自己的入场过渡就是「关注图标叠加 /
// 加载卡顿」那一票的样子。骨架和真卡对齐之后，数据回来只是「灰块换真人」，
// 版面一步不挪。
//
// ⚠️ **Label 挂在外层那一格上**（「正在加载关注的人…」）：读屏软件和 Tester
// 靠它认出「这一格在拉」，和 `drawSkeletonRows` 那一档同一句话。
func (s *Shell) viewFollowSkeleton(c *ui.Context, layout followGridLayout) {
	ui.Column(c).Key("follow:skeleton").Label("正在加载关注的人…").FillWidth().
		Gap(followRowGap).Children(func() {
		for i := range 4 {
			row := ui.Row(c).Key("follow:skel:row:" + strconv.Itoa(i)).FillWidth().Gap(space.Px16)
			row = list.LayoutRow(row, c.Theme())
			row.Children(func() {
				for k := range layout.cols {
					followSkeletonCard(c, strconv.Itoa(i*layout.cols+k), layout.cell)
				}
			})
		}
	})
}
