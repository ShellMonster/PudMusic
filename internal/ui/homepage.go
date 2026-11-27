// 探索首页 Discover（PC 声学工作台原型 `viewDiscover`，`prototype/PudMusic-PC端全新原型/pages.js`）。
//
// # 这一版摆什么（高效率 3 段节奏，不吃首屏）
//
// 一整页往下滚，按扣除侧栏与右侧工作栏之后的真实中心舞台宽度自适应排布：
//
//  1. 快速续播与常听（`homepage_hero.go`）：紧凑 2×3（窄舞台 2 列）横向快捷卡，涵盖续播当前曲目、
//     每日推荐、我喜欢的音乐、本地无损库与前 2 个用户收藏夹（未登录回落推荐曲目），右侧带「漫游连播全部」。
//  2. 精选音乐推荐（本文件）：16:10 宽封音乐卡片流（左下时长角标、悬停右下圆形播放 FAB、歌名、歌手与音质角标）。
//  3. 榜单与新歌速递（`homepage_chart.go`）：宽舞台（>= 760px）左右双栏 Surface 面板
//     （左「本周最热 Top」+「播放全部」、右「新歌速递」+「全部入队」与行尾「下一首播放」），窄舞台纵向堆叠。
//
// # 帧预算控制
//
// 首页全部派生展示文本、格式化时长、预装箱 `any` 键和封面协议 URL 按 `feed.revision` 预计算在
// `homeRenderCache` 中，每帧绘制热路径不做字符串拼接与重复设置读取，守住每帧分配预算。
//
// 🔴 铁律二：这一页的 view 开头先 `applyFrameTheme`，不许把主题放到别处设。
// 页面级的 recover 在 `router.go` 的 `Shell.page` 上，这里不用再包一层。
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
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/pud"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/scale"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/scrim"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/space"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/title"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/tok"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/typo"
	"github.com/egoist/mygo/ui"
)

// homePath 是首页那条路由，和 routes 表里登记的是同一个字符串。
const homePath = "/"

// 兼容保留的旧版 Tab 常量（部分跨包测试仍引用符号名）。
const (
	homeTabRec = iota
	homeTabChart
	homeTabNew
)

// homeTabLabels 兼容保留的旧版 Tab 标签。
var homeTabLabels = [...]string{"推荐", "榜单", "新歌"}

// 各摊展示条数。
const (
	homeDailyCount  = 6
	homeRecentCount = 10
	homeChartCount  = 20
)

// homeStageMaxW 是探索首页内容容器最大宽度（原型 `.page-container { max-width: 1180px }`）。
const homeStageMaxW float32 = 1180

// homeMaxW 兼容保留的旧版页面最大宽常量。
const homeMaxW = 1280

// 首页静态容器 key（预装箱为 any，避免每帧堆分配）。
var (
	keyHomeScroll  any = "home:scroll"
	keyHomePage    any = "home:page"
	keyHomeBody    any = "home:body"
	keyHomeRecSec  any = "home:rec:sec"
	keyHomeRecGrid any = "home:rec:grid"
	homeRecRowKeys     = [3]any{"home:rec:r0", "home:rec:r1", "home:rec:r2"}
)

// homeCardData 是 Section 2「精选音乐推荐」16:10 卡片的预计算展示数据。
type homeCardData struct {
	key      string
	playKey  string
	bvid     string
	title    string
	label    string
	owner    string
	durText  string
	quality  string
	hiRes    bool
	coverURL string
	songIdx  int
}

// homeChartRowData 是 Section 3 左栏「本周最热 Top」的预计算行数据。
type homeChartRowData struct {
	key       any
	bvid      string
	rankText  string
	top3      bool
	title     string
	label     string
	sub       string
	coverURL  string
	quality   string
	hiRes     bool
	trendText string
	trendUp   bool
	songIdx   int
}

// homeNewRowData 是 Section 3 右栏「新歌速递」的预计算行数据。
type homeNewRowData struct {
	key       any
	nextKey   any
	bvid      string
	title     string
	label     string
	nextLabel string
	owner     string
	dateText  string
	coverURL  string
	songIdx   int
}

// homeQuickLeadData 是卡 1 空闲态领衔曲目缓存。
type homeQuickLeadData struct {
	kind       homeKind
	songIdx    int
	quickTitle string
	owner      string
	coverURL   string
}

// homeQuickFallbackData 是卡 5/6 未登录时的推荐曲目补位缓存。
type homeQuickFallbackData struct {
	kind     homeKind
	songIdx  int
	title    string
	sub      string
	coverURL string
}

// homeRenderCache 缓存从 feed 派生的全部展示数据，按 feed.revision + 日期失效。
type homeRenderCache struct {
	revision        uint64
	dayKey          int
	ready           bool
	daily           []homeCardData
	chart           []homeChartRowData
	news            []homeNewRowData
	dailySub        string
	lead            homeQuickLeadData
	leadReady       bool
	quickFallbacks  [2]homeQuickFallbackData
	quickFallbacksN int
}

// homePage 是首页这一屏自己的状态。建一次，每一帧调 view。
type homePage struct {
	artistRevision uint64
	artistReady    bool
	artists        []string
	// acts 是这一屏会做的操作（播放、下一首播放、加入队列）。
	acts list.Actions
	// cache 是封面缓存（整个窗口共用一个）。
	cache *imgcache.Cache

	// feed 是取数状态和信箱，见 homepage_feed.go。
	feed  homeFeed
	loads homeLoads

	// tab 保留兼容字段。
	tab int

	// contentW 是内容区宽（上一帧量到的中心舞台宽，0 = 还没量到）。
	contentW float32
	// scroll 是整页的滚动位置。
	scroll ui.ScrollState

	// week / weekAt / weekSub 是「本周已听」与副题文案的缓存：统计快照是整份值拷贝，
	// 最多每 30 秒取一次，且避免每帧格式化字符串。
	week    time.Duration
	weekAt  time.Time
	weekSub string

	// win 是窗口宽（这一帧的）。
	win float32

	// hero / heroFor / heroOK 是当日领衔选出来的那一份和它的依据（见 `heroSongs`）。
	hero    []list.Music
	heroFor heroKey
	heroOK  bool

	// cleanTitles 是首页这份 feed 的显示标题缓存。
	cleanTitleRevision uint64
	cleanTitles        map[string]string

	// rc 是按 feed revision 预计算的卡片与榜单行缓存。
	rc homeRenderCache

	// 快捷卡 1（当前曲目）的文案缓存，避免每帧拼字符串。
	curQuickReady    bool
	curQuickBvid     string
	curQuickRawTitle string
	curQuickSec      int
	curQuickDur      time.Duration
	curQuickTitle    string
	curQuickSub      string
	curQuickCover    string
	curQuickPct      float32

	// 快捷卡 3/4（红心 / 本地曲库）副题缓存。
	localSubReady bool
	localSubCount int
	localSubText  string
	likedSubReady bool
	likedSubBound bool
	likedSubCount int
	likedSubText  string

	// day 是这一帧的时刻。
	day time.Time

	// cur / hasCur / playing 是这一帧「正在放的那一首」（从 `Shell.pageInput` 采的）。
	cur     app.Item
	hasCur  bool
	playing bool
}

// newHomePage 建首页这一摊状态。cache 是封面缓存，acts 是操作。
func newHomePage(cache *imgcache.Cache, acts list.Actions, _ func()) *homePage {
	return &homePage{acts: acts, cache: cache}
}

// SetSongs 换掉首页的歌（测试和还没接上的环境用）。四摊一起换，并记为「拉过、没有错」。
//
// ⚠️ 只能由界面线程调：它改的正是 view 每帧读的那份状态。
func (h *homePage) SetSongs(daily, chart, news, recent []list.Music) {
	set := func(k homeKind, songs []list.Music) {
		h.feed.sec[k] = homeSection{started: true, songs: songs}
	}
	set(homeDaily, daily)
	set(homeChart, chart)
	set(homeNew, news)
	set(homeRecent, recent)
	h.feed.revision++
}

// viewHome 画首页。页面的那一道 recover 在 `Shell.page` 上（router.go）。
//
// 🔴 铁律二：页面 view 的头一件正事就是装主题，而且必须在最开头——SetTheme 只影响它之后
// 创建的控件。
func (s *Shell) viewHome(c *ui.Context, _ *ui.Route) {
	s.builds.home++
	s.applyFrameTheme(c)
	s.home.view(c, s)
}

// syncHome 是首页每帧的副作用：收后台投回来的结果、起该起的那一拉。
//
// ⚠️ 它们不在 view 里：满屏播放器开着的时候首页不画，而这两样是「每帧都要跑」的副作用，
// 停在画的那一半里就等于停更。
func (s *Shell) syncHome(_ *ui.Context) {
	h := s.home
	h.adopt()
	h.pull()
}

// stageWidth 返回当前帧中心舞台可用宽度（扣除侧栏与右侧内联工作栏）。
// 优先按当前帧窗口宽扣除实时绘制的侧栏与右侧工作栏宽计算，避免 inspector 开关、
// 侧栏伸缩或窗口缩放时沿用上一帧滞后的 contentW；仅在当前宽无法推导时回退到 contentW。
// 不调用 SettingsSnapshot，避免首页每帧多一次设置锁读取。
func (h *homePage) stageWidth(ww float32, s *Shell) float32 {
	if ww > 0 && s != nil {
		sideW := s.sideDrawnW
		if sideW <= 0 {
			if ww <= tok.AutoCollapseBelow {
				sideW = tok.SideCollapsedW
			} else {
				sideW = tok.SideW
			}
		}
		cw := ww - sideW - s.inspectorDrawnW
		if cw < 320 {
			cw = 320
		}
		return cw
	}
	if h.contentW > 0 {
		return h.contentW
	}
	return 320
}

// view 画探索首页的内容。
func (h *homePage) view(c *ui.Context, s *Shell) {
	ww, _ := c.Size()
	h.win = float32(ww)
	stageW := h.stageWidth(float32(ww), s)
	pad := float32(26)
	if stageW < 760 {
		pad = space.Px16
	}
	bodyW := min(stageW, homeStageMaxW)
	inner := bodyW - 2*pad
	if inner < 280 {
		inner = 280
	}

	in := s.pageInput()
	h.day = c.Now()
	h.cur, h.hasCur, h.playing = in.Current, in.HasCurrent, in.Playback.Playing
	h.refreshWeek(s, h.day)
	h.ensureRenderCache()

	ui.Scroll(c).Key(keyHomeScroll).Grow(1).TrackScroll(&h.scroll).Children(func() {
		outer := ui.Column(c).Key(keyHomePage).FillWidth().AlignItems(ui.Center)
		outer.Children(func() {
			ui.Column(c).Key(keyHomeBody).Width(bodyW).
				Padding(space.Px12, pad, space.Px32, pad).Children(func() {
				h.viewBody(c, s, stageW, inner, in)
			})
		})
		if w := outer.Bounds().W; w > 0 {
			h.contentW = w
		}
	})

	list.BackToTop(c, h.scroll.Y, func() { h.scroll.Y = 0 })
}

// homeLayout 兼容保留的旧版布局断点结构（`upspace_tabs.go` 仍读取 `.cols`）。
type homeLayout struct {
	pad       float32
	cols      int
	chartCols int
	album     pud.AlbumMode
}

func homeLayoutFor(win float32) homeLayout {
	l := homeLayout{pad: space.Px40, cols: 6, chartCols: 2, album: pud.AlbumShown}
	switch {
	case win > 1280:
	case win > 1180:
		l.cols = 5
	case win > 1024:
		l.cols, l.chartCols, l.album = 4, 1, pud.AlbumHidden
	case win > 760:
		l.cols, l.chartCols, l.album, l.pad = 4, 1, pud.AlbumHidden, space.Px32
	default:
		l.cols, l.chartCols, l.album, l.pad = 2, 1, pud.AlbumHidden, space.Px16
	}
	return l
}

// viewBody 画探索首页的三段主体：快速续播与常听 → 精选音乐推荐 → 榜单与新歌速递。
func (h *homePage) viewBody(c *ui.Context, s *Shell, stageW, inner float32, in pageInput) {
	// Section 1（快速续播与常听）包含离线可用的本地无损库与收藏夹，始终优先渲染。
	h.viewQuickSection(c, s, stageW, inner, in)

	daily, chart, news := &h.feed.sec[homeDaily], &h.feed.sec[homeChart], &h.feed.sec[homeNew]
	none := len(daily.songs) == 0 && len(chart.songs) == 0 && len(news.songs) == 0
	if none && daily.err != nil && chart.err != nil {
		ui.Column(c).FillWidth().Margin(space.Px24, space.None, space.None, space.None).Children(func() {
			pud.Empty(c, pud.ArtPlain, "推荐暂时加载不出来", daily.err.Error(), func() {
				if pud.Button(c, "home:retry", pud.Primary, pud.Std, "重试", "refresh").Clicked() {
					h.retry(homeDaily)
					h.retry(homeChart)
					h.retry(homeNew)
				}
			})
		})
		return
	}

	// Section 2: 精选音乐推荐（16:10 卡片流）。
	h.viewRecSection(c, s, stageW, inner)

	// Section 3: 榜单与新歌速递（宽舞台双栏并排，窄舞台纵向堆叠）。
	h.viewDualSection(c, s, stageW, inner)
}

// ── 预计算缓存（零每帧字符串分配） ──────────────────────────────────────────

func (h *homePage) ensureRenderCache() {
	y, mo, d := h.day.Date()
	dayKey := y*10000 + int(mo)*100 + d
	if h.rc.ready && h.rc.revision == h.feed.revision && h.rc.dayKey == dayKey {
		return
	}
	h.rc.ready = true
	h.rc.revision = h.feed.revision
	h.rc.dayKey = dayKey

	// 1. 每日推荐卡片（前 6 张）。
	dailySongs := h.feed.sec[homeDaily].songs
	dn := min(len(dailySongs), homeDailyCount)
	h.rc.daily = h.rc.daily[:0]
	for i := 0; i < dn; i++ {
		m := dailySongs[i]
		name := h.cleanTitle(m.Title)
		q, hi := homeTrackQuality(m)
		h.rc.daily = append(h.rc.daily, homeCardData{
			key:      "home:daily:card:" + m.ID,
			playKey:  "home:daily:play:" + m.ID,
			bvid:     m.Item.Bvid,
			title:    name,
			label:    name,
			owner:    m.Owner,
			durText:  clockText(m.Duration),
			quality:  q,
			hiRes:    hi,
			coverURL: imgcache.FormatURLProtocol(m.Cover),
			songIdx:  i,
		})
	}
	if dn > 0 {
		h.rc.dailySub = fmt.Sprintf("今日精选 %d 首 · 每日更新", dn)
	} else {
		h.rc.dailySub = "根据你的收听偏好推荐"
	}

	// 2. 本周最热 Top 6。
	chartSongs := h.feed.sec[homeChart].songs
	cn := min(len(chartSongs), homeDualRowCount)
	h.rc.chart = h.rc.chart[:0]
	for i := 0; i < cn; i++ {
		m := chartSongs[i]
		name := h.cleanTitle(m.Title)
		q, hi := homeTrackQuality(m)
		var trendText string
		var trendUp bool
		if h.loads.trend != nil {
			delta, ok := h.loads.trend(m.ID)
			trendText, trendUp = homeTrendText(delta, ok)
		}
		h.rc.chart = append(h.rc.chart, homeChartRowData{
			key:       any("home:chart:row:" + m.ID),
			bvid:      m.Item.Bvid,
			rankText:  fmt.Sprintf("%02d", i+1),
			top3:      i < 3,
			title:     name,
			label:     "播放 " + name,
			sub:       homeCardSub(m),
			coverURL:  imgcache.FormatURLProtocol(m.Cover),
			quality:   q,
			hiRes:     hi,
			trendText: trendText,
			trendUp:   trendUp,
			songIdx:   i,
		})
	}

	// 3. 新歌速递 Top 6。
	newSongs := h.feed.sec[homeNew].songs
	nn := min(len(newSongs), homeDualRowCount)
	h.rc.news = h.rc.news[:0]
	for i := 0; i < nn; i++ {
		m := newSongs[i]
		name := h.cleanTitle(m.Title)
		h.rc.news = append(h.rc.news, homeNewRowData{
			key:       any("home:new:row:" + m.ID),
			nextKey:   any("home:new:next:" + m.ID),
			bvid:      m.Item.Bvid,
			title:     name,
			label:     "播放 " + name,
			nextLabel: "下一首播放 " + name,
			owner:     m.Owner,
			dateText:  homeDaysAgo(m.PubTime, h.day),
			coverURL:  imgcache.FormatURLProtocol(m.Cover),
			songIdx:   i,
		})
	}

	// 4. 卡 1 空闲领衔回落。
	h.rc.leadReady = false
	if len(dailySongs) > 0 {
		m := dailySongs[0]
		h.rc.lead = homeQuickLeadData{
			kind:       homeDaily,
			songIdx:    0,
			quickTitle: "今日推荐 · " + h.cleanTitle(m.Title),
			owner:      m.Owner,
			coverURL:   imgcache.FormatURLProtocol(m.Cover),
		}
		h.rc.leadReady = true
	} else if len(chartSongs) > 0 {
		m := chartSongs[0]
		h.rc.lead = homeQuickLeadData{
			kind:       homeChart,
			songIdx:    0,
			quickTitle: "热榜精选 · " + h.cleanTitle(m.Title),
			owner:      m.Owner,
			coverURL:   imgcache.FormatURLProtocol(m.Cover),
		}
		h.rc.leadReady = true
	}

	// 5. 卡 5/6 未登录时的补位推荐曲目（优先从每日推荐第 2/3 首或热榜前 2 首取）。
	h.rc.quickFallbacksN = 0
	appendFB := func(kind homeKind, songs []list.Music, start int) {
		for i := start; i < len(songs) && h.rc.quickFallbacksN < 2; i++ {
			m := songs[i]
			h.rc.quickFallbacks[h.rc.quickFallbacksN] = homeQuickFallbackData{
				kind:     kind,
				songIdx:  i,
				title:    h.cleanTitle(m.Title),
				sub:      homeCardSub(m),
				coverURL: imgcache.FormatURLProtocol(m.Cover),
			}
			h.rc.quickFallbacksN++
		}
	}
	appendFB(homeDaily, dailySongs, 1)
	appendFB(homeChart, chartSongs, 0)
}

// homeTrackQuality 返回歌曲的简洁来源/音质标签。
func homeTrackQuality(m list.Music) (label string, accent bool) {
	if m.Item.IsLocal() {
		return "无损", true
	}
	if m.View >= 100_000 {
		return "Hi-Res", true
	}
	return "SQ", false
}

// homeQualityBadge 画紧凑音质小角标（原型 `.badge-hi` / `.badge-mv`）。
func homeQualityBadge(c *ui.Context, label string, accent bool, p tok.Palette) {
	if label == "" {
		return
	}
	bg, border, fg := p.Surface2, p.Line, p.Text2
	if accent {
		bg, border, fg = p.AccentSoft, p.AccentBorder, p.AccentText
	}
	ui.Box(c).Height(18).PaddingX(space.Px5).Radius(tok.R4).
		Background(bg).Border(1, border).AlignItems(ui.Center).Justify(ui.Center).Shrink(0).
		Children(func() {
			typo.Mono(ui.Text(c, label)).FontSize(10).FontWeight(700).TextColor(fg).SingleLine()
		})
}

// ── Section 2：精选音乐推荐（16:10 卡片流） ─────────────────────────────────

// recGridCols 按中心舞台可用宽算 16:10 卡片列数（对齐原型 `repeat(auto-fill, minmax(168px, 1fr))`）。
func recGridCols(inner float32) int {
	const minCardW = 168
	cols := int((inner + space.Px14) / (minCardW + space.Px14))
	if cols < 2 {
		return 2
	}
	if cols > 6 {
		return 6
	}
	return cols
}

func (h *homePage) viewRecSection(c *ui.Context, s *Shell, stageW, inner float32) {
	p := tok.Of(c.Theme())
	daily := &h.feed.sec[homeDaily]
	cards := h.rc.daily
	gap := float32(space.Px14)
	cols := recGridCols(inner)
	cw := cellW(inner, cols, gap)

	ui.Column(c).Key(keyHomeRecSec).FillWidth().Margin(space.Px24, space.None, space.None, space.None).Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Baseline).Justify(ui.SpaceBetween).Gap(space.Px12).
			Margin(space.None, space.None, space.Px12, space.None).Children(func() {
			ui.Text(c, "精选音乐推荐").FontSize(scale.Font(c, scale.Size16)).FontWeight(700).
				TextColor(p.Text).SingleLine()
			if stageW >= 540 {
				ui.Text(c, "悬停或点击卡片即可快速播放").FontSize(scale.Font(c, scale.Size12)).
					TextColor(p.Text3).SingleLine()
			}
		})

		switch {
		case len(cards) > 0:
			ui.Column(c).Key(keyHomeRecGrid).FillWidth().Gap(gap).Children(func() {
				rowIdx := 0
				for start := 0; start < len(cards); start += cols {
					end := min(start+cols, len(cards))
					var rkey any
					if rowIdx < len(homeRecRowKeys) {
						rkey = homeRecRowKeys[rowIdx]
					} else {
						rkey = "home:rec:r" + strconv.Itoa(rowIdx)
					}
					rowIdx++
					ui.Row(c).Key(rkey).FillWidth().Gap(gap).Children(func() {
						for i := start; i < end; i++ {
							h.viewRecCard(c, s, &cards[i], cw)
						}
					})
				}
			})
		case daily.err != nil:
			h.sectionError(c, "home:daily:retry", daily.err, func() { h.retry(homeDaily) })
		case !h.waiting(homeDaily):
			pud.Empty(c, pud.ArtPlain, "今天还没有推荐", "B 站暂时没有给出推荐，过一会儿再来看看。", nil)
		default:
			h.skeletonRecGrid(c, cols, cw, gap)
		}
	})
}

// viewRecCard 画一张 16:10 宽封音乐卡（原型 `.music-card`）。
func (h *homePage) viewRecCard(c *ui.Context, s *Shell, card *homeCardData, w float32) {
	p := tok.Of(c.Theme())
	cur := h.hasCur && card.bvid != "" && card.bvid == h.cur.Bvid
	coverW := w - 2*space.Px10
	if coverW < 40 {
		coverW = 40
	}
	coverH := coverW * 10 / 16

	b := ui.ButtonBase(c).Key(card.key).Label(card.label).Width(w).
		Radius(tok.R10).Background(p.Surface).Padding(space.Px10)
	hot := b.Hovered()
	border := p.Line
	if hot {
		border = p.LineStrong
	}
	b = b.Border(1, border)
	b.Children(func() {
		ui.Column(c).FillWidth().Children(func() {
			// 16:10 封面框 + 左下时长角标 + 悬停右下圆形播放 FAB。
			ui.Box(c).Size(coverW, coverH).Radius(tok.R6).Background(p.Surface2).Clip().
				Margin(space.None, space.None, space.Px9, space.None).Children(func() {
				if card.coverURL != "" {
					imgcache.ViewRadius(c, h.cache, card.coverURL, coverW, coverH, tok.R6)
				}
				if card.durText != "" {
					typo.Mono(ui.Text(c, card.durText)).FontSize(scale.Font(c, scale.Size10)).TextColor(ui.RGB(255, 255, 255)).
						Background(ui.RGBA(0, 0, 0, scrim.VideoChip)).Radius(tok.R4).Padding(space.Px1, space.Px5).
						SingleLine().Absolute().Left(7).Bottom(7)
				}
				if hot || cur {
					ui.Box(c).Key(card.playKey).Size(34, 34).Radius(tok.Pill).
						Background(p.PrimaryBg).AlignItems(ui.Center).Justify(ui.Center).
						Absolute().Right(8).Bottom(8).Children(func() {
						ui.Icon(c, pud.Icon("play")).FontSize(14).TextColor(p.PrimaryFg)
					})
				}
			})

			titleCol := p.Text
			if cur {
				titleCol = p.AccentText
			}
			ui.Text(c, card.title).FontSize(scale.Font(c, scale.Size13)).FontWeight(600).
				LineHeight(leading.Compact).TextColor(titleCol).SingleLine().Ellipsis("…")

			ui.Row(c).FillWidth().AlignItems(ui.Center).Justify(ui.SpaceBetween).Gap(space.Px6).
				Margin(space.Px4, space.None, space.None, space.None).Children(func() {
				owner := card.owner
				if owner == "" {
					owner = "B 站音乐"
				}
				ui.Text(c, owner).FontSize(scale.Font(c, scale.Size12)).LineHeight(leading.Compact).
					TextColor(p.Text3).SingleLine().Ellipsis("…").Grow(1).Shrink(1).MinWidth(0)
				homeQualityBadge(c, card.quality, card.hiRes, p)
			})
		})
	})
	if b.Clicked() {
		h.playFrom(s, h.feed.sec[homeDaily].songs, card.songIdx)
	}
}

// skeletonRecGrid 是 16:10 推荐卡的加载骨架。
func (h *homePage) skeletonRecGrid(c *ui.Context, cols int, cw, gap float32) {
	p := tok.Of(c.Theme())
	coverW := max(cw-2*space.Px10, 40)
	coverH := coverW * 10 / 16
	ui.Row(c).FillWidth().Gap(gap).Children(func() {
		for i := 0; i < cols; i++ {
			idx := strconv.Itoa(i)
			ui.Column(c).Key("home:daily:sk:"+idx).Width(cw).Radius(tok.R10).
				Background(p.Surface).Border(1, p.Line).Padding(space.Px10).Children(func() {
				pud.Skeleton(c, "home:daily:sk:"+idx+":c", coverW, coverH, tok.R6)
				pud.Skeleton(c, "home:daily:sk:"+idx+":t", coverW*0.72, 13, tok.R4).
					Margin(space.Px10, space.None, space.None, space.None)
				pud.Skeleton(c, "home:daily:sk:"+idx+":s", coverW*0.45, 11, tok.R4).
					Margin(space.Px6, space.None, space.None, space.None)
			})
		}
	})
}

// ── 文本与统计辅助 ──────────────────────────────────────────────────────────

// homeGreeting 是按时段的问候。
func homeGreeting(now time.Time) string {
	switch h := now.Hour(); {
	case h < 5:
		return "夜深了"
	case h < 11:
		return "早上好"
	case h < 14:
		return "中午好"
	case h < 18:
		return "下午好"
	}
	return "晚上好"
}

// homeDateText 是日期格式化：「11 月 4 日 · 星期三」。
func homeDateText(now time.Time) string {
	wd := "日一二三四五六"
	r := []rune(wd)[now.Weekday()]
	return fmt.Sprintf("%d 月 %d 日 · 星期%c", int(now.Month()), now.Day(), r)
}

// homeClock 把一段时长写成「h:mm」。
func homeClock(d time.Duration) string {
	m := int(d.Round(time.Minute).Minutes())
	return fmt.Sprintf("%d:%02d", m/60, m%60)
}

// homeWeekSummary 把本周听歌时长写成快捷区副题。
func homeWeekSummary(d time.Duration) string {
	if d <= 0 {
		return "打开 1 秒即可点歌 · 本周已听 0.0 小时"
	}
	return fmt.Sprintf("打开 1 秒即可点歌 · 本周已听 %.1f 小时", d.Hours())
}

// refreshWeek 刷新「本周已听」：从本周一到今天的听歌时长。统计快照是整份值拷贝，最多
// 每 30 秒取一次，并同步缓存副题字符串。
func (h *homePage) refreshWeek(s *Shell, now time.Time) {
	if !h.weekAt.IsZero() && now.Sub(h.weekAt) < 30*time.Second {
		return
	}
	h.weekAt = now
	st, ok := s.app.ListeningStats()
	if !ok {
		h.week = 0
		h.weekSub = homeWeekSummary(0)
		return
	}
	back := (int(now.Weekday()) + 6) % 7 // 周一 = 0
	from := now.AddDate(0, 0, -back).Format("2006-01-02")
	h.week = time.Duration(st.DayRangeMs(from, now.Format("2006-01-02"))) * time.Millisecond
	h.weekSub = homeWeekSummary(h.week)
}

// ── 公共小件与操作 ──────────────────────────────────────────────────────────

// isCur 报这一首是不是正在放的那一首（按 bvid 比；没有 bvid 的条目不算）。
func (h *homePage) isCur(m list.Music) bool {
	return h.hasCur && m.Item.Bvid != "" && m.Item.Bvid == h.cur.Bvid
}

// playFrom 换成从第 i 首往后的一段并开始播。
func (h *homePage) playFrom(s *Shell, songs []list.Music, i int) {
	if i < 0 || i >= len(songs) {
		return
	}
	items, _ := playAllItems(songs[i:])
	if len(items) == 0 {
		s.addToast("这一首放不了（没有可播的稿件）", notice.Warning)
		return
	}
	if h.acts.Play != nil {
		h.acts.Play(items)
	}
}

// playNext 将单曲排到下一首播放。
func (h *homePage) playNext(s *Shell, m list.Music) {
	if !app.CanPlay(m.Item) {
		s.addToast("这一首放不了（没有可播的稿件）", notice.Warning)
		return
	}
	if h.acts.PlayNext != nil {
		h.acts.PlayNext(m.Item)
	}
}

// playRoamAll 合并每日推荐、本周最热与新歌速递去重起播（「漫游连播全部」）。
func (h *homePage) playRoamAll(s *Shell) {
	daily := h.feed.sec[homeDaily].songs
	chart := h.feed.sec[homeChart].songs
	news := h.feed.sec[homeNew].songs
	combined := make([]list.Music, 0, len(daily)+len(chart)+len(news))
	combined = append(combined, daily...)
	combined = append(combined, chart...)
	combined = append(combined, news...)
	if len(combined) == 0 {
		s.addToast("还没有可漫游连播的曲目", notice.Warning)
		return
	}
	h.playFrom(s, combined, 0)
}

// enqueue 把一批歌加到队列末尾（「全部入队」）。
func (h *homePage) enqueue(songs []list.Music) {
	items, _ := playAllItems(songs)
	if len(items) > 0 && h.acts.Add != nil {
		h.acts.Add(items)
	}
}

// cellW 是 n 列、缝为 gap 时一格的宽。
func cellW(w float32, n int, gap float32) float32 { return pud.CellWidth(w, n, gap) }

// homePlays 是播放量的字（"12.3万"）；零值是空串。
func homePlays(n int64) string { return list.PlayCountText(n) }

// homeDaysAgo 是新歌速递那一列的字：「3 天前 上传」。上架日期缺失时说「最近上传」。
func homeDaysAgo(t, now time.Time) string {
	if t.IsZero() {
		return "最近上传"
	}
	ty, tm, td := t.Date()
	ny, nm, nd := now.Date()
	a := time.Date(ty, tm, td, 0, 0, 0, 0, time.UTC)
	b := time.Date(ny, nm, nd, 0, 0, 0, 0, time.UTC)
	d := int(b.Sub(a) / (24 * time.Hour))
	switch {
	case d <= 0:
		return "今天 上传"
	case d == 1:
		return "昨天 上传"
	}
	return fmt.Sprintf("%d 天前 上传", d)
}

// homeCardSub 给副题用：「歌手 · 12.3万 播放」，缺哪样就少说哪样。
func homeCardSub(m list.Music) string {
	plays := homePlays(m.View)
	switch {
	case m.Owner != "" && plays != "":
		return m.Owner + " · " + plays + " 播放"
	case m.Owner != "":
		return m.Owner
	case plays != "":
		return plays + " 播放"
	default:
		return ""
	}
}

// cleanTitle 返回当前首页 feed 的显示歌名。feed revision 变化时整份失效。
func (h *homePage) cleanTitle(raw string) string {
	if h.cleanTitleRevision != h.feed.revision {
		h.cleanTitleRevision = h.feed.revision
		clear(h.cleanTitles)
	}
	if h.cleanTitles == nil {
		h.cleanTitles = make(map[string]string)
	}
	if got, ok := h.cleanTitles[raw]; ok {
		return got
	}
	got := title.Clean(raw).Title
	h.cleanTitles[raw] = got
	return got
}

// sectionError 是一块拉失败的位置上画的「说清为什么 + 重试」。
func (h *homePage) sectionError(c *ui.Context, key string, err error, retry func()) {
	pud.Empty(c, pud.ArtPlain, "这一块没拉出来", err.Error(), func() {
		if pud.Button(c, key, pud.Ghost, pud.Std, "重试", "refresh").Clicked() {
			retry()
		}
	})
}

// homeFolderSub 是收藏夹卡的副题：「收藏夹 · 9 首」/「合集 · N 首」/「系列 · N 首」。
func homeFolderSub(f app.Favorite) string {
	kind := "收藏夹"
	switch f.Type {
	case 21:
		kind = "合集"
	case 31:
		kind = "系列"
	}
	return kind + " · " + favCountText(f)
}

// homeFolder 是收藏夹快捷卡的数据载体。
type homeFolder struct {
	g app.FavoriteGroup
	f app.Favorite
}
