// 听歌统计页的画法（原型 `PAGES.stats`，DESIGN.md §0′.T7）。
//
// 页面从上到下：页头（Listening / 听歌统计 / 最近 7 天）、`stat-strip` 四个大数字、两栏
// （每天收听的柱状图 | 最常听的歌手）、「本周单曲循环」曲目行。原型只有最近 7 天，所以日 / 周 /
// 月 / 全部那排 Tab 和 Top 表格随旧设计删了（底层 `ListeningStats` 数据和 `statsPeriod*`
// 聚合仍在）。
//
// ⚠️ **原型里的「一天里的收听时段」热力图这一版没做**：应用只按天落盘（`StatsDayStat`），没有
// 按小时的数据，凭空画一张是编数；第四个大数字「最常收听的时段」换成「连续听歌 N 天」。
//
// 🔴 铁律二：本文件里的 view **不许**调 `SetTheme`。
package ui

import (
	"fmt"
	"strconv"
	"time"

	"github.com/ShellMonster/PudMusic/internal/app"
	"github.com/ShellMonster/PudMusic/internal/notice"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/imgcache"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/leading"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/list"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/motion"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/pud"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/scale"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/space"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/tok"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/typo"
	"github.com/egoist/mygo/ui"
)

// statsDays 是页面看的那一段：最近 7 天（含今天）。
const statsDays = 7

// statsTopLimit 是最常听的歌手 / 单曲循环各取多少行（原型是 5）。
const statsTopLimit = 5

// 图表的几样尺寸（原型 `.chart-svg`：viewBox 640×220、柱宽 48、圆角 4、高 240）。
const (
	statsChartW   = 640
	statsChartH   = 220
	statsBarW     = 48
	statsBarR     = 4
	statsChartBox = 196
	statsAxisW    = 40
)

// statsLast7 是「最近 7 天」那一段（含今天）。
func statsLast7(now time.Time, data app.ListeningStats) statsRange {
	start := now.AddDate(0, 0, -(statsDays - 1))
	return statsRange{
		From: start.Format("2006-01-02"), To: now.Format("2006-01-02"),
		Label: "最近 7 天", Days: statsDayPoints(start, now, data),
	}
}

// viewStats 是这一页的入口（Acoustic Studio：四档周期药丸 + 四张指标卡 + 双栏图表 + 单曲循环 Top 5）。
func (s *Shell) viewStats(c *ui.Context, _ *ui.Route) {
	// 🔴 铁律二：页面 view 的头一件正事就是装主题。
	s.applyFrameTheme(c)

	st := &s.statsPage
	// ⚠️ **快照在进页面时拿一次**：不是每帧拿（O(n) 的拷贝乘帧数）。
	if !st.loaded {
		st.refresh(s.app)
		st.loaded = true
	}
	now := s.now()
	rng := statsRangeOf(st.tab, now, st.data)

	s.pudPage(c, "page:"+statsPath, func(winW, listW float32) {
		// ⚠️ **整页滚起来，滚动位置记在页面状态里**（`statsPageState.scroll`）。
		scroll := ui.Scroll(c).Key("stats-scroll").Grow(1).TrackScroll(&st.scroll)
		scroll.Children(func() {
			ui.Column(c).FillWidth().AlignItems(ui.Stretch).Padding(space.None, space.None, space.PageBottom, space.None).
				Children(func() {
					pud.PageHead(c, "Listening", "听歌统计", rng.Label+" · 所有收听数据仅保存于本机", winW, func() {
						s.viewStatsPeriodTabs(c, st)
					})
					if !st.have {
						pud.Empty(c, pud.ArtPlain, "还没有听歌记录",
							"听几首歌，这里就会有你的听歌时长、最常听的歌手和单曲循环。", nil)
						return
					}
					s.viewStatStrip(c, st, rng, now, winW, listW)
					s.viewStatsTwoCol(c, st, rng, winW, listW)
					s.viewStatsLoop(c, st, rng, winW, listW)
				})
		})
	})
}

// viewStatsPeriodTabs 画四档周期药丸切换器（近 7 天 | 近 30 天 | 今年 | 全部）。
func (s *Shell) viewStatsPeriodTabs(c *ui.Context, st *statsPageState) {
	p := tok.Of(c.Theme())
	ui.Row(c).Key("stats-period-tabs").Radius(tok.R10).Background(p.Surface2).
		Padding(space.Px3).Gap(space.Px2).AlignItems(ui.Center).FocusGroup(ui.Horizontal).Children(func() {
		for i, name := range statsTabNames {
			tab := statsTab(i)
			on := st.tab == tab
			b := ui.ButtonBase(c).Key("stats-tab:"+name).Label(name).
				Role(ui.RoleTab).AccessSelected(on).PositionInSet(i+1, len(statsTabNames)).
				Padding(space.Px6, space.Px12).Radius(tok.R8).AlignItems(ui.Center)
			fg := p.Text2
			switch {
			case on:
				b, fg = b.Background(p.ActiveBg).Border(1, p.Line), p.Text
			case b.Hovered():
				b, fg = b.Background(p.Hover), p.Text
			}
			b = b.Transition(motion.Fade)
			b.Children(func() {
				t := ui.Text(c, name).FontSize(scale.Font(c, scale.Size12)).TextColor(fg).SingleLine()
				if on {
					t.FontWeight(600)
				}
			})
			if b.Clicked() && !on {
				st.setTab(tab)
			}
		}
	})
}

// syncStats 是这一页的每帧副作用：现在没有要同步的东西（日 / 周 / 月 / 全部那排 Tab 删了），
// 快照在进页面时拿一次、切走再切回来时由 `navigate` 重拿。留着这个入口是因为满屏播放器开着时
// 路由按它分派每页的副作用（见 underlay.go）。
func (s *Shell) syncStats(c *ui.Context) {}

// statStripCell 是指标卡的一格：标题、大数字（数字与单位交替）与真实数据副说明。
type statStripCell struct {
	label string
	parts []string
	sub   string
}

// statUniqueSongs 是这一段里听过多少首不同的歌。
func statUniqueSongs(data app.ListeningStats, from, to string) int {
	seen := map[string]bool{}
	for day, d := range data.Days {
		if day < from || day > to {
			continue
		}
		for key := range d.Tracks {
			seen[key] = true
		}
	}
	return len(seen)
}

// statNewArtists 是这一段里第一次听到的 UP 主有几位（歌的 `FirstHeard` 落在这一段里）。
func statNewArtists(data app.ListeningStats, from, to string) int {
	seen := map[int64]bool{}
	for _, t := range data.Tracks {
		if t.ArtistMid == 0 || t.FirstHeard < from || t.FirstHeard > to {
			continue
		}
		seen[t.ArtistMid] = true
	}
	return len(seen)
}

// statHM 把毫秒拆成「N 小时 M 分」的大数字（不足一小时只有分）。
func statHM(ms int64) []string {
	total := time.Duration(ms) * time.Millisecond
	h := int(total / time.Hour)
	m := int((total % time.Hour) / time.Minute)
	if h == 0 {
		return []string{strconv.Itoa(m), "分"}
	}
	return []string{strconv.Itoa(h), "小时", strconv.Itoa(m), "分"}
}

// statWeekDelta 是「比上周多 / 少 X」那半句（上周没有记录就没有这半句）。
func statWeekDelta(cur, prev int64) string {
	if prev <= 0 {
		return ""
	}
	d := cur - prev
	switch {
	case d > 0:
		return " · 比上周多 " + statsDurationText(d)
	case d < 0:
		return " · 比上周少 " + statsDurationText(-d)
	}
	return " · 和上周一样"
}

// viewStatStrip 是四张 Acoustic Studio 指标卡（`.stat-grid`）：全部取自本机真实统计数据。
func (s *Shell) viewStatStrip(c *ui.Context, st *statsPageState, rng statsRange, now time.Time, winW, listW float32) {
	p := tok.Of(c.Theme())
	cur := st.data.DayRangeMs(rng.From, rng.To)
	plays := st.data.DayRangePlays(rng.From, rng.To)
	completed := st.data.DayRangeCompleted(rng.From, rng.To)
	uniqueSongs := statUniqueSongs(st.data, rng.From, rng.To)
	activeDays := statActiveDays(st.data, rng.From, rng.To)

	durSub := rng.Label + "累计收听"
	switch st.tab {
	case statsTab7d:
		prevStart := now.AddDate(0, 0, -(2*statsDays - 1))
		prevEnd := now.AddDate(0, 0, -statsDays)
		prev := st.data.DayRangeMs(prevStart.Format("2006-01-02"), prevEnd.Format("2006-01-02"))
		if delta := statWeekDelta(cur, prev); delta != "" {
			durSub = rng.Label + delta
		}
	case statsTab30d:
		prevStart := now.AddDate(0, 0, -59)
		prevEnd := now.AddDate(0, 0, -30)
		prev := st.data.DayRangeMs(prevStart.Format("2006-01-02"), prevEnd.Format("2006-01-02"))
		if prev > 0 {
			if d := cur - prev; d > 0 {
				durSub = "较上周期多 " + statsDurationText(d)
			} else if d < 0 {
				durSub = "较上周期少 " + statsDurationText(-d)
			}
		}
	}

	cells := []statStripCell{
		{label: "累计收听时长", parts: statHM(cur), sub: durSub},
		{label: "听过曲目数", parts: []string{strconv.Itoa(uniqueSongs), "首"}, sub: fmt.Sprintf("累计播放 %d 次", plays)},
		{label: "连续听歌", parts: []string{strconv.Itoa(st.data.Streak(now)), "天"}, sub: "截至今日的连续收听"},
		{label: "活跃天数", parts: []string{strconv.Itoa(activeDays), "天"}, sub: fmt.Sprintf("完整播完 %d 次", completed)},
	}

	perRow := 4
	switch {
	case winW <= 680 || listW < 420:
		perRow = 1
	case winW <= 1024 || listW < 560:
		perRow = 2
	}
	numSize := scale.Font(c, scale.Size24)
	unitSize := scale.Font(c, scale.Size13)
	unitLeft, unitRight := float32(space.Px4), float32(space.Px6)
	switch {
	case perRow == 4 && listW >= 820:
		numSize = scale.Font(c, scale.Size28)
	case perRow == 4 && listW < 720:
		// 1200px 带停靠右侧工作栏时四列卡片净宽约 100px，收紧字号与单位间距保证「5 小时 57 分」单行完整显示不折行。
		numSize = scale.Font(c, scale.Size20)
		unitSize = scale.Font(c, scale.Size12)
		unitLeft, unitRight = space.Px2, space.Px4
	}

	ui.Column(c).Key("stats-strip").FillWidth().Gap(space.Px12).
		Margin(space.Px16, space.None, space.None, space.None).
		Children(func() {
			for start := 0; start < len(cells); start += perRow {
				end := min(start+perRow, len(cells))
				ui.Row(c).Key("stats-strip-row:" + strconv.Itoa(start)).FillWidth().Gap(space.Px12).AlignItems(ui.Stretch).
					Children(func() {
						for i := start; i < end; i++ {
							cell := cells[i]
							ui.Column(c).Key("stats-cell:"+strconv.Itoa(i)).Grow(1).Basis(0).Gap(space.Px6).
								Padding(space.Px16).Radius(tok.R14).Background(p.Surface).Border(1, p.Line).
								Children(func() {
									ui.Text(c, cell.label).FontSize(scale.Font(c, scale.Size12)).FontWeight(500).
										TextColor(p.Text3).SingleLine()
									ui.Row(c).AlignItems(ui.Baseline).Children(func() {
										for k, part := range cell.parts {
											if k%2 == 0 {
												typo.Mono(ui.Text(c, part)).FontSize(numSize).FontWeight(700).
													TextColor(p.Text).SingleLine().Shrink(0)
												continue
											}
											rightGap := unitRight
											if k == len(cell.parts)-1 {
												rightGap = space.None
											}
											ui.Text(c, part).FontSize(unitSize).FontWeight(500).
												TextColor(p.Text2).Margin(space.None, rightGap, space.None, unitLeft).SingleLine().Shrink(0)
										}
									})
									ui.Text(c, cell.sub).FontSize(scale.Font(c, scale.Size12)).TextColor(p.Text3).
										LineHeight(leading.Body).SingleLine().Ellipsis("…")
								})
						}
					})
			}
		})
}

// viewStatsTwoCol 是双栏卡片（左：收听时长柱状图，右：最常听的歌手 / UP 主）；窄内容区叠成一栏。
func (s *Shell) viewStatsTwoCol(c *ui.Context, st *statsPageState, rng statsRange, winW, listW float32) {
	p := tok.Of(c.Theme())
	stack := winW <= 1024 || listW < 520
	artists := st.statsPeriodArtists(rng)
	if len(artists) > statsTopLimit {
		artists = artists[:statsTopLimit]
	}
	const colGap = float32(space.Px16)
	const cardPad = float32(space.Px16)
	leftW, rightW := listW, listW
	if !stack {
		leftW = (listW - colGap) / 2
		rightW = listW - colGap - leftW
	}
	body := func() {
		ui.Column(c).Key("stats-chart").Width(leftW).Shrink(0).
			Padding(cardPad).Radius(tok.R14).Background(p.Surface).Border(1, p.Line).Children(func() {
			ui.Row(c).FillWidth().AlignItems(ui.Center).Margin(space.None, space.None, space.Px10, space.None).Children(func() {
				ui.Text(c, "收听时长分布").FontSize(scale.Font(c, scale.Size15)).FontWeight(600).TextColor(p.Text).Grow(1)
				ui.Text(c, "单位：分钟").FontSize(scale.Font(c, scale.Size12)).TextColor(p.Text3).SingleLine()
			})
			s.viewStatsBars(c, rng, max(leftW-2*cardPad-2, 180))
		})
		ui.Column(c).Key("stats-artists").Width(rightW).Shrink(0).
			Padding(cardPad).Radius(tok.R14).Background(p.Surface).Border(1, p.Line).Children(func() {
			ui.Row(c).FillWidth().AlignItems(ui.Center).Margin(space.None, space.None, space.Px10, space.None).Children(func() {
				ui.Text(c, "最常听的歌手").FontSize(scale.Font(c, scale.Size15)).FontWeight(600).TextColor(p.Text).Grow(1)
				ui.Text(c, rng.Label).FontSize(scale.Font(c, scale.Size12)).TextColor(p.Text3).SingleLine()
			})
			s.viewStatsArtistBars(c, artists)
		})
	}
	if stack {
		ui.Column(c).FillWidth().Gap(colGap).Margin(space.Px16, space.None, space.None, space.None).Children(body)
		return
	}
	ui.Row(c).FillWidth().Gap(colGap).AlignItems(ui.Stretch).
		Margin(space.Px16, space.None, space.None, space.None).Children(body)
}

// statsWeekdayLabel 是柱子下面的字（原型：周四…周一、最后一根「今天」）。
func statsWeekdayLabel(d time.Time, today bool) string {
	if today {
		return "今天"
	}
	return [...]string{"周日", "周一", "周二", "周三", "周四", "周五", "周六"}[d.Weekday()]
}

// viewStatsBars 是收听时长柱状图：支持任意周期桶数（近 7 天 / 近 30 天 / 今年 / 全部），
// 保持等比缩放、顶部真实分钟数值与底部日期/月份标签。
func (s *Shell) viewStatsBars(c *ui.Context, rng statsRange, w float32) {
	p := tok.Of(c.Theme())
	n := len(rng.Days)
	if n == 0 {
		ui.Text(c, "这一段时间还没有收听记录").FontSize(scale.Font(c, scale.Size13)).TextColor(p.Text3)
		return
	}
	mins := make([]float64, n)
	maxMin := 0.0
	for i, d := range rng.Days {
		mins[i] = float64(d.Ms) / float64(time.Minute/time.Millisecond)
		if mins[i] > maxMin {
			maxMin = mins[i]
		}
	}
	step := 60.0
	top := float64(int(maxMin/60+0.999)) * 60
	if top < 180 {
		top = 180
	}
	for top/step > 5 {
		step *= 2
		top = float64(int(maxMin/step+0.999)) * step
	}

	scaleX := w / statsChartW
	if sy := float32(statsChartBox) / statsChartH; sy < scaleX {
		scaleX = sy
	}
	offX := (w - statsChartW*scaleX) / 2
	offY := (statsChartBox - statsChartH*scaleX) / 2
	plotW := float32(statsChartW) - statsAxisW
	barW := min(float32(statsBarW), plotW/(float32(n)*1.45))
	var gap float32
	if n > 1 {
		gap = (plotW - barW*float32(n)) / float32(n-1)
	}
	fs := scale.Font(c, max(10, 11*scaleX))
	// 顶/底留白按实际屏幕像素预留：数值文字行高约 1.35*fs（字号下限 10），
	// 若用虚拟坐标的 8px × scaleX，在 1200px 停靠工作栏（scaleX ≈ 0.40）下会被压成 ~5px，
	// 导致柱顶数值直接压进柱体。这里把柱顶位置与数值标签全部换算到屏幕像素，并给满高柱留出顶部净空。
	const barValueGap = float32(3)
	topHeadroom := max(16*scaleX, fs*1.5+barValueGap+4)
	botHeadroom := max(24*scaleX, fs*1.5+6)
	plotTop := max(offY+16*scaleX, topHeadroom)
	plotBottom := min(offY+(statsChartH-24)*scaleX, statsChartBox-botHeadroom)
	plotH := max(plotBottom-plotTop, 1)
	barTopOf := func(m float64) (barTop, barH float32) {
		barH = float32(m/top) * plotH
		if m > 0 {
			minH := max(4*scaleX, 2)
			if barH < minH {
				barH = minH
			}
		}
		return plotBottom - barH, barH
	}
	box := ui.Box(c).Key("stats-bars").Width(w).Height(statsChartBox).Label(rng.Label + "收听分钟数")
	box = box.Draw(func(pp *ui.Painter, r ui.Rect) {
		for v := 0.0; v <= top+0.01; v += step {
			y := r.Y + plotBottom - float32(v/top)*plotH
			pp.Fill(ui.Rect{X: r.X + offX + statsAxisW*scaleX, Y: y, W: plotW * scaleX, H: 1}, p.LineSoft, 0)
		}
		for i := range mins {
			barTop, barH := barTopOf(mins[i])
			x := statsAxisW + float32(i)*(barW+gap)
			col := p.LineStrong
			if i == n-1 {
				col = p.Accent
			}
			pp.Fill(ui.Rect{X: r.X + offX + x*scaleX, Y: r.Y + barTop, W: barW * scaleX, H: barH}, col, min(statsBarR*scaleX, barW*scaleX/2))
		}
	})
	box.Children(func() {
		for v := 0.0; v <= top+0.01; v += step {
			y := plotBottom - float32(v/top)*plotH
			typo.Mono(ui.Text(c, strconv.Itoa(int(v)))).FontSize(fs).TextColor(p.Text3).SingleLine().Absolute().
				Right(w - (offX + (statsAxisW-8)*scaleX)).Top(max(0, y-fs*0.65))
		}
		for i, d := range rng.Days {
			x := statsAxisW + float32(i)*(barW+gap) + barW/2
			lbl := d.Label
			if lbl == "" {
				t, _ := time.ParseInLocation("2006-01-02", d.Key, time.Local)
				lbl = statsWeekdayLabel(t, i == n-1)
			}
			typo.Mono(ui.Text(c, lbl)).FontSize(fs).TextColor(p.Text3).SingleLine().Absolute().
				Left(offX + x*scaleX - 24).Width(48).TextAlign(ui.Center).Top(plotBottom + 6)
			if mins[i] > 0 {
				barTop, _ := barTopOf(mins[i])
				typo.Mono(ui.Text(c, strconv.Itoa(int(mins[i]+0.5)))).FontSize(fs).TextColor(p.Text2).SingleLine().Absolute().
					Left(offX + x*scaleX - 24).Width(48).TextAlign(ui.Center).Bottom(statsChartBox - barTop + barValueGap)
			}
		}
	})
}

// viewStatsArtistBars 是「最常听的歌手」水平进度条列表。
func (s *Shell) viewStatsArtistBars(c *ui.Context, rows []statsArtistRow) {
	p := tok.Of(c.Theme())
	if len(rows) == 0 {
		ui.Text(c, "这一段时间还没有听过歌").FontSize(scale.Font(c, scale.Size14)).TextColor(p.Text2)
		return
	}
	maxMs := rows[0].Ms
	for i, r := range rows {
		frac := float32(0)
		if maxMs > 0 {
			frac = float32(r.Ms) / float32(maxMs)
		}
		fill := p.Text2
		if i == 0 {
			fill = p.Accent
		}
		ui.Row(c).Key("stats-artist:"+strconv.FormatInt(r.Mid, 10)).FillWidth().Gap(space.Px6).
			Padding(space.Px6, space.None).AlignItems(ui.Center).Children(func() {
			typo.Mono(ui.Text(c, fmt.Sprintf("%02d", i+1))).FontSize(scale.Font(c, scale.Size12)).TextColor(p.Text3).
				Width(18).Shrink(0)
			ui.Text(c, r.Name).FontSize(scale.Font(c, scale.Size13)).FontWeight(500).TextColor(p.Text).Width(68).Shrink(0).
				SingleLine().Ellipsis("…")
			ui.Box(c).Grow(1).Basis(0).MinWidth(48).Height(6).Label("歌手时长条：" + r.Name).Draw(func(pp *ui.Painter, rc ui.Rect) {
				pp.Fill(rc, p.Surface2, 3)
				pp.Fill(ui.Rect{X: rc.X, Y: rc.Y, W: rc.W * frac, H: rc.H}, fill, 3)
			})
			typo.Mono(ui.Text(c, statsMinutesText(float64(r.Ms))+" 分钟")).FontSize(scale.Font(c, scale.Size12)).
				TextColor(p.Text3).Width(54).Shrink(0).TextAlign(ui.End).SingleLine()
		})
	}
}

// statsMinutesText 是分钟数的字（毫秒 → 整分钟）。
func statsMinutesText(ms float64) string {
	return strconv.FormatInt(int64(ms/float64(time.Minute/time.Millisecond)+0.5), 10)
}

// statsTrackRow 是单曲循环那一行要画的东西。
type statsTrackRow struct {
	// Key 是这一首的聚合键（行身份用它）。
	Key string
	// Title 是歌名。
	Title string
	// Subtitle 是歌名底下那一行（UP 名 / 「本地文件」）。
	Subtitle string
	// Ms 是听了多久。
	Ms int64
	// Plays 是起播了几次。
	Plays int64
}

// statsArtistRow 是「最常听的歌手」那一行要画的东西。
type statsArtistRow struct {
	// Mid 是 UP 主的编号（行身份用它）。
	Mid int64
	// Name 是 UP 名。
	Name string
	// Ms 是听了多久。
	Ms int64
	// Plays 是起播了几次。
	Plays int64
}

// viewStatsLoop 是「单曲循环 Top 5」：带「整组播放」主色按钮与曲目行（显示本机播放次数与累计听歌时长）。
func (s *Shell) viewStatsLoop(c *ui.Context, st *statsPageState, rng statsRange, winW, listW float32) {
	p := tok.Of(c.Theme())
	rows := st.statsPeriodRows(rng)
	if len(rows) > statsTopLimit {
		rows = rows[:statsTopLimit]
	}
	const cardPad = float32(space.Px16)
	innerW := max(listW-2*cardPad-2, 240)
	albumMode := pud.AlbumShown
	if innerW < 420 {
		albumMode = pud.AlbumHidden
	}
	ui.Column(c).Key("stats-loop").FillWidth().Margin(space.Px16, space.None, space.None, space.None).
		Padding(cardPad).Radius(tok.R14).Background(p.Surface).Border(1, p.Line).Children(func() {
		ui.Row(c).Key("stats:loop-head").FillWidth().AlignItems(ui.Center).Gap(space.Px12).
			Margin(space.None, space.None, space.Px12, space.None).Children(func() {
			ui.Column(c).Grow(1).MinWidth(0).Gap(space.Px2).Children(func() {
				ui.Text(c, "单曲循环 Top 5").FontSize(scale.Font(c, scale.Size15)).FontWeight(600).TextColor(p.Text)
				ui.Text(c, rng.Label+"内听得最久的曲目").FontSize(scale.Font(c, scale.Size12)).TextColor(p.Text3)
			})
			if len(rows) > 0 {
				if pud.Button(c, "stats:play-all", pud.Primary, pud.Sm, "整组播放", "play").Clicked() {
					var items []app.Item
					for _, r := range rows {
						if it, err := app.ItemOfStatsKey(r.Key, st.data.Tracks[r.Key]); err == nil && app.CanPlay(it) {
							items = append(items, it)
						}
					}
					if len(items) == 0 {
						s.addToast("这一组里没有可播放的曲目", notice.Warning)
					} else if err := s.app.PlayFrom(items...); err != nil {
						s.addToast("整组起播失败："+err.Error(), notice.Danger)
					} else {
						s.addToast("已切换到 "+strconv.Itoa(len(items))+" 首，开始播放", notice.Success)
					}
				}
			}
		})
		if len(rows) == 0 {
			ui.Text(c, "这一段时间还没有听过歌").FontSize(scale.Font(c, scale.Size14)).TextColor(p.Text2)
			return
		}
		pud.TrackHeadMode(c, innerW, albumMode)
		for i, r := range rows {
			r := r
			acts := s.listActions()
			ev := pud.TrackRow(c, "stats-track:"+r.Key, pud.Track{
				Index: strconv.Itoa(i + 1), Title: r.Title, Owner: r.Subtitle, AlbumCol: albumMode,
				Album:    fmt.Sprintf("本机播放 %d 次", r.Plays),
				Duration: clockText(time.Duration(r.Ms) * time.Millisecond),
				Playing:  statsRowPlaying(acts, r.Key, st.data.Tracks[r.Key]),
				Cover: func(c *ui.Context, w, h, radius float32) {
					imgcache.ViewTitledRadius(c, s.images, "", r.Title, w, h, radius)
				},
			}, innerW)
			if ev.Play {
				item, err := app.ItemOfStatsKey(r.Key, st.data.Tracks[r.Key])
				switch {
				case err != nil:
					acts.Notify("放不了这一首："+err.Error(), notice.Danger)
				case acts.PlayNow != nil:
					acts.PlayNow(item)
				}
			}
		}
	})
}

// statsRowPlaying 报「本周单曲循环」这一行是不是**正在放的那首**。
//
// 行底下没有 `app.Item`（它画的是统计快照），所以按 `ItemOfStatsKey` 把聚合
// 键拆回一项再交给 `acts.IsPlaying` 判——和按下播放键时拆键是同一条路，
// 判据自然是同一份口径（`Item.Identity`）。
//
// ⚠️ **拆不出来的行当「没在放」**：那种行连身份都认不出，亮起它等于说
// 「正在放的是它」——那是另一种撒谎。
func statsRowPlaying(acts list.Actions, key string, snap *app.StatsTrackStat) bool {
	if acts.IsPlaying == nil {
		return false
	}
	it, err := app.ItemOfStatsKey(key, snap)
	if err != nil {
		return false
	}
	return acts.IsPlaying(it)
}
