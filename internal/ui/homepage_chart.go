// 探索首页 Section 3：「榜单与新歌速递」（PC 声学工作台原型 `viewDiscover` 的 `.dual-col`）。
//
// 宽舞台（中心舞台 >= 760px）左右并排两张 Surface 面板：
//   - 左栏：本周最热 Top（前 6 名，带序号、封面、歌名、歌手与播放量、升降/徽章、顶部「播放全部」）；
//   - 右栏：新歌速递（前 6 首，带封面、歌名、歌手、上架日期与行尾「+」下一首播放键、顶部「全部入队」）。
//
// 窄舞台（< 760px）自动纵向堆叠，各自保留独立加载骨架与出错重试状态。
package ui

import (
	"fmt"
	"strconv"

	"github.com/ShellMonster/PudMusic/internal/ui/widgets/imgcache"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/leading"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/pud"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/scale"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/space"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/tok"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/typo"
	"github.com/egoist/mygo/ui"
)

// 首页 Section 3 静态 key（预装箱为 any，减少每帧堆分配）。
var (
	keyDualSec        any = "home:dual:sec"
	keyDualWrap       any = "home:dual:wrap"
	keyDualChartPanel any = "home:dual:chart"
	keyDualNewPanel   any = "home:dual:new"
)

// homeDualRowCount 是双栏面板各自展示的条目数（原型 chartTracks / newTracks 均为 6 首）。
const homeDualRowCount = 6

// homeDualStackedBelow 是双栏纵向堆叠的中心舞台宽度阈值。
const homeDualStackedBelow float32 = 760

// homeTrendText 把升降写成字：上升「↑ n」、下降「↓ n」，持平或没有记录「—」。
func homeTrendText(delta int, ok bool) (text string, up bool) {
	switch {
	case !ok || delta == 0:
		return "—", false
	case delta > 0:
		return fmt.Sprintf("↑ %d", delta), true
	}
	return fmt.Sprintf("↓ %d", -delta), false
}

// viewDualSection 画探索首页第 3 块：榜单与新歌速递（宽屏双栏、窄屏堆叠）。
func (h *homePage) viewDualSection(c *ui.Context, s *Shell, stageW, inner float32) {
	p := tok.Of(c.Theme())
	stacked := stageW < homeDualStackedBelow
	panelW := inner
	if !stacked {
		panelW = (inner - space.Px16) / 2
	}

	ui.Column(c).Key(keyDualSec).FillWidth().Margin(space.Px24, space.None, space.None, space.None).Children(func() {
		// Section Head
		ui.Row(c).FillWidth().AlignItems(ui.Baseline).Justify(ui.SpaceBetween).Gap(space.Px12).
			Margin(space.None, space.None, space.Px12, space.None).Children(func() {
			ui.Text(c, "榜单与新歌速递").FontSize(scale.Font(c, scale.Size16)).FontWeight(700).
				TextColor(p.Text).SingleLine()
			if stageW >= 540 {
				ui.Text(c, "双栏并排浏览，无需反复切 Tab").FontSize(scale.Font(c, scale.Size12)).
					TextColor(p.Text3).SingleLine()
			}
		})

		if stacked {
			ui.Column(c).Key(keyDualWrap).FillWidth().Gap(space.Px16).Children(func() {
				h.viewHotChartPanel(c, s, panelW)
				h.viewNewMusicPanel(c, s, panelW)
			})
		} else {
			ui.Row(c).Key(keyDualWrap).FillWidth().Gap(space.Px16).AlignItems(ui.Start).Children(func() {
				h.viewHotChartPanel(c, s, panelW)
				h.viewNewMusicPanel(c, s, panelW)
			})
		}
	})
}

// viewHotChartPanel 画左侧「本周最热 Top」Surface 面板。
func (h *homePage) viewHotChartPanel(c *ui.Context, s *Shell, w float32) {
	p := tok.Of(c.Theme())
	sec := &h.feed.sec[homeChart]
	rows := h.rc.chart

	ui.Column(c).Key(keyDualChartPanel).Width(w).Radius(tok.R14).Background(p.Surface).
		Border(1, p.Line).Padding(space.Px14, space.Px16).Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Justify(ui.SpaceBetween).
			Margin(space.None, space.None, space.Px10, space.None).Children(func() {
			ui.Text(c, "本周最热 Top").FontSize(scale.Font(c, scale.Size14)).FontWeight(700).
				TextColor(p.Text).SingleLine()
			if pud.ButtonDisabled(c, "home:chart:all", pud.Quiet, pud.Sm, "播放全部", "", len(sec.songs) == 0).Clicked() {
				h.playFrom(s, sec.songs, 0)
			}
		})

		switch {
		case len(rows) > 0:
			for i := range rows {
				h.viewCompactChartRow(c, s, &rows[i])
			}
		case sec.err != nil:
			h.sectionError(c, "home:chart:retry", sec.err, func() { h.retry(homeChart) })
		case !h.waiting(homeChart):
			pud.Empty(c, pud.ArtPlain, "榜单暂时是空的", "B 站这一期还没有给出榜单，过一会儿再来看看。", nil)
		default:
			h.viewPanelSkeletonRows(c, "chart", w-2*space.Px16)
		}
	})
}

// viewCompactChartRow 画热榜面板里的一行紧凑曲目（排名 + 36 封面 + 标题/歌手播放量 + 升降或徽章）。
func (h *homePage) viewCompactChartRow(c *ui.Context, s *Shell, row *homeChartRowData) {
	p := tok.Of(c.Theme())
	cur := h.hasCur && row.bvid != "" && row.bvid == h.cur.Bvid
	b := ui.ButtonBase(c).Key(row.key).Label(row.label).FillWidth().
		Padding(space.Px7, space.Px8).Gap(space.Px8).Radius(tok.R6).AlignItems(ui.Center)
	switch {
	case cur:
		b = b.Background(p.ActiveBg)
	case b.Hovered():
		b = b.Background(p.Hover)
	}
	b.Children(func() {
		rankCol := p.Text3
		if row.top3 {
			rankCol = p.AccentText
		}
		typo.Mono(ui.Text(c, row.rankText)).FontSize(scale.Font(c, scale.Size12)).FontWeight(700).
			TextColor(rankCol).Width(20).SingleLine().Shrink(0)
		ui.Box(c).Size(36, 36).Radius(tok.R4).Background(p.Surface2).Clip().Shrink(0).Children(func() {
			if row.coverURL != "" {
				imgcache.ViewRadius(c, h.cache, row.coverURL, 36, 36, tok.R4)
			}
		})
		ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Children(func() {
			titleCol := p.Text
			weight := 500
			if cur {
				titleCol = p.AccentText
				weight = 600
			}
			ui.Text(c, row.title).FontSize(scale.Font(c, scale.Size13)).FontWeight(weight).
				LineHeight(leading.Compact).TextColor(titleCol).SingleLine().Ellipsis("…")
			if row.sub != "" {
				ui.Text(c, row.sub).FontSize(scale.Font(c, scale.Size11)).
					LineHeight(leading.Compact).TextColor(p.Text3).SingleLine().Ellipsis("…").
					Margin(space.Px2, space.None, space.None, space.None)
			}
		})
		if row.trendText != "" {
			col := p.Text3
			if row.trendUp {
				col = p.Ok
			}
			typo.Mono(ui.Text(c, row.trendText)).FontSize(scale.Font(c, scale.Size11)).
				TextColor(col).SingleLine().Shrink(0)
		} else {
			homeQualityBadge(c, row.quality, row.hiRes, p)
		}
	})
	if b.Clicked() {
		h.playFrom(s, h.feed.sec[homeChart].songs, row.songIdx)
	}
}

// viewNewMusicPanel 画右侧「新歌速递」Surface 面板。
func (h *homePage) viewNewMusicPanel(c *ui.Context, s *Shell, w float32) {
	p := tok.Of(c.Theme())
	sec := &h.feed.sec[homeNew]
	rows := h.rc.news

	ui.Column(c).Key(keyDualNewPanel).Width(w).Radius(tok.R14).Background(p.Surface).
		Border(1, p.Line).Padding(space.Px14, space.Px16).Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Justify(ui.SpaceBetween).
			Margin(space.None, space.None, space.Px10, space.None).Children(func() {
			ui.Text(c, "新歌速递").FontSize(scale.Font(c, scale.Size14)).FontWeight(700).
				TextColor(p.Text).SingleLine()
			if pud.ButtonDisabled(c, "home:new:enqueue", pud.Quiet, pud.Sm, "全部入队", "", len(sec.songs) == 0).Clicked() {
				h.enqueue(sec.songs)
			}
		})

		switch {
		case len(rows) > 0:
			for i := range rows {
				h.viewCompactNewRow(c, s, &rows[i])
			}
		case sec.err != nil:
			h.sectionError(c, "home:new:retry", sec.err, func() { h.retry(homeNew) })
		case !h.waiting(homeNew):
			pud.Empty(c, pud.ArtPlain, "还没有新歌", "B 站最近没有新上架的歌，过一会儿再来看看。", nil)
		default:
			h.viewPanelSkeletonRows(c, "new", w-2*space.Px16)
		}
	})
}

// viewCompactNewRow 画新歌速递面板里的一行紧凑曲目（36 封面 + 标题/歌手 + 日期 + 下一首播放「+」按钮）。
func (h *homePage) viewCompactNewRow(c *ui.Context, s *Shell, row *homeNewRowData) {
	p := tok.Of(c.Theme())
	cur := h.hasCur && row.bvid != "" && row.bvid == h.cur.Bvid
	var nextClicked bool

	b := ui.ButtonBase(c).Key(row.key).Label(row.label).FillWidth().
		Padding(space.Px7, space.Px8).Gap(space.Px8).Radius(tok.R6).AlignItems(ui.Center)
	switch {
	case cur:
		b = b.Background(p.ActiveBg)
	case b.Hovered():
		b = b.Background(p.Hover)
	}
	b.Children(func() {
		ui.Box(c).Size(36, 36).Radius(tok.R4).Background(p.Surface2).Clip().Shrink(0).Children(func() {
			if row.coverURL != "" {
				imgcache.ViewRadius(c, h.cache, row.coverURL, 36, 36, tok.R4)
			}
		})
		ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Children(func() {
			titleCol := p.Text
			weight := 500
			if cur {
				titleCol = p.AccentText
				weight = 600
			}
			ui.Text(c, row.title).FontSize(scale.Font(c, scale.Size13)).FontWeight(weight).
				LineHeight(leading.Compact).TextColor(titleCol).SingleLine().Ellipsis("…")
			if row.owner != "" {
				ui.Text(c, row.owner).FontSize(scale.Font(c, scale.Size11)).
					LineHeight(leading.Compact).TextColor(p.Text3).SingleLine().Ellipsis("…").
					Margin(space.Px2, space.None, space.None, space.None)
			}
		})
		if row.dateText != "" {
			typo.Mono(ui.Text(c, row.dateText)).FontSize(scale.Font(c, scale.Size11)).
				TextColor(p.Text3).SingleLine().Shrink(0)
		}
		nb := ui.ButtonBase(c).Key(row.nextKey).Label(row.nextLabel).
			Size(26, 26).Radius(tok.R6).AlignItems(ui.Center).Justify(ui.Center).Shrink(0)
		fg := p.Text2
		if nb.Hovered() {
			nb = nb.Background(p.Hover)
			fg = p.Text
		}
		nb.Children(func() {
			ui.Icon(c, pud.Icon("plus")).FontSize(14).TextColor(fg)
		})
		nextClicked = nb.Clicked()
	})
	if nextClicked {
		songs := h.feed.sec[homeNew].songs
		if row.songIdx >= 0 && row.songIdx < len(songs) {
			h.playNext(s, songs[row.songIdx])
		}
		return
	}
	if b.Clicked() {
		h.playFrom(s, h.feed.sec[homeNew].songs, row.songIdx)
	}
}

// viewPanelSkeletonRows 画双栏面板内部的加载骨架（6 行，贴近真实行高避免内容落地时抖动）。
func (h *homePage) viewPanelSkeletonRows(c *ui.Context, kind string, innerW float32) {
	if innerW < 120 {
		innerW = 120
	}
	for i := 0; i < homeDualRowCount; i++ {
		idx := strconv.Itoa(i)
		ui.Row(c).Key("home:"+kind+":sk:"+idx).FillWidth().Padding(space.Px7, space.Px8).Gap(space.Px8).
			AlignItems(ui.Center).Children(func() {
			pud.Skeleton(c, "home:"+kind+":sk:"+idx+":c", 36, 36, tok.R4)
			ui.Column(c).Grow(1).MinWidth(0).Gap(space.Px6).Children(func() {
				pud.Skeleton(c, "home:"+kind+":sk:"+idx+":t", min(innerW*0.55, 180), 12, tok.R4)
				pud.Skeleton(c, "home:"+kind+":sk:"+idx+":s", min(innerW*0.35, 110), 10, tok.R4)
			})
		})
	}
}
