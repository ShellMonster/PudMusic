// 下载管理页（`/download-list`，同时可原地嵌入 `/local-music` 的「下载管理」页签）。
//
// 🔴 铁律二：`viewDownloadList` 的头一件正事是装主题。
// 🔴 铁律四：行身份始终是 `Task.ID`。
package ui

import (
	"strconv"

	"github.com/ShellMonster/PudMusic/internal/service/download"
	"github.com/ShellMonster/PudMusic/internal/ui/rowkey"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/leading"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/list"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/scale"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/space"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/tok"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/typo"
	"github.com/egoist/mygo/ui"
)

const downloadListPath = "/download-list"

// dlRowCache 缓存在 `sync` 时算好的单行键与格式化文本，避免下载管理页每帧每行重复拼串。
type dlRowCache struct {
	rowKey      string
	titleKey    string
	biliKey     string
	barKey      string
	barLabel    string
	opRetryKey  string
	opPlayKey   string
	opOpenKey   string
	opResumeKey string
	opPauseKey  string
	opDelKey    string
	sizeText    string
	timeText    string
	pctText     string
	statusLabel string
}

type downloadsPage struct {
	scroll    ui.ScrollState
	listState ui.ListState
	rowKeys   rowkey.Memo[string, any]
	filter    downloadFilter

	all          []download.Snapshot
	rows         []download.Snapshot
	cache        []dlRowCache
	filterCounts [dlFilterCount]string

	rowLineCol  ui.Color
	rowLineDraw func(pp *ui.Painter, rc ui.Rect)

	rowsFn              func() []download.Snapshot
	snapshotListFn      func() download.SnapshotList
	snapshotRevision    uint64
	lastSyncedFilter    downloadFilter
	hasSnapshotRevision bool

	ask *confirmAsk

	openDir  func(path string) error
	reveal   func(path string)
	openLink func(url string) error

	tip tipFunc
}

func newDownloadsPage(rows func() []download.Snapshot, openDir func(string) error,
	reveal func(string), openLink func(string) error) *downloadsPage {
	return &downloadsPage{rowsFn: rows, openDir: openDir, reveal: reveal, openLink: openLink}
}

func (d *downloadsPage) sync(all []download.Snapshot) {
	d.all = all
	var counts [dlFilterCount]int
	for _, r := range all {
		counts[dlFilterAll]++
		if dlFilterRunning.matches(r) {
			counts[dlFilterRunning]++
		}
		if dlFilterDone.matches(r) {
			counts[dlFilterDone]++
		}
		if dlFilterFailed.matches(r) {
			counts[dlFilterFailed]++
		}
	}
	for i := range counts {
		d.filterCounts[i] = strconv.Itoa(counts[i])
	}
	d.applyFilter()
}

func (d *downloadsPage) applyFilter() {
	d.rows = filterDownloads(d.all, d.filter)
	if cap(d.cache) < len(d.rows) {
		d.cache = make([]dlRowCache, len(d.rows))
	} else {
		d.cache = d.cache[:len(d.rows)]
	}
	for i, r := range d.rows {
		d.cache[i] = buildDLRowCache(r)
	}
}

func buildDLRowCache(r download.Snapshot) dlRowCache {
	opPrefix := "dl:" + r.ID + ":"
	pct := ""
	statusLabel := ""
	switch r.Status {
	case download.StatusDone:
		statusLabel = "下载完成"
		pct = "100%"
	case download.StatusRunning:
		if r.Percent >= 0 {
			statusLabel = "下载中"
			pct = strconv.Itoa(r.Percent) + "%"
		} else {
			statusLabel = "准备中"
		}
	case download.StatusQueued:
		statusLabel = "排队中"
	case download.StatusPaused:
		statusLabel = "下载暂停"
		if r.Percent >= 0 {
			pct = strconv.Itoa(r.Percent) + "%"
		}
	case download.StatusMuxing:
		statusLabel = "交织中"
	default:
		if r.Err != "" {
			statusLabel = "失败 · " + r.Err
		} else {
			statusLabel = "失败"
		}
		if r.Percent >= 0 {
			pct = strconv.Itoa(r.Percent) + "%"
		}
	}
	return dlRowCache{
		rowKey:      "dl:" + r.ID,
		titleKey:    "dl:title:" + r.ID,
		biliKey:     "dl:bili:" + r.ID,
		barKey:      "dl:bar:" + r.ID,
		barLabel:    r.Title + " 下载进度",
		opRetryKey:  opPrefix + "retry",
		opPlayKey:   opPrefix + "play",
		opOpenKey:   opPrefix + "open",
		opResumeKey: opPrefix + "resume",
		opPauseKey:  opPrefix + "pause",
		opDelKey:    opPrefix + "del",
		sizeText:    fileSize(r.Total),
		timeText:    addedOn(r.AddedAt),
		pctText:     pct,
		statusLabel: statusLabel,
	}
}

func boxDLRowKey(id string) any { return id }

// rowDividerDraw 复用同一份行底分隔线画法，只在主题线色变化时重建闭包，避免虚拟列表每行每帧分配。
func (d *downloadsPage) rowDividerDraw(line ui.Color) func(pp *ui.Painter, rc ui.Rect) {
	if d.rowLineDraw == nil || d.rowLineCol != line {
		d.rowLineCol = line
		d.rowLineDraw = func(pp *ui.Painter, rc ui.Rect) {
			pp.Fill(ui.Rect{X: rc.X, Y: rc.Y + rc.H - 1, W: rc.W, H: 1}, line, 0)
		}
	}
	return d.rowLineDraw
}

func filterDownloads(all []download.Snapshot, f downloadFilter) []download.Snapshot {
	if f == dlFilterAll || f < 0 || int(f) >= dlFilterCount {
		return all
	}
	out := make([]download.Snapshot, 0, len(all))
	for _, r := range all {
		if f.matches(r) {
			out = append(out, r)
		}
	}
	return out
}

// viewDownloadList 画独立的 `/download-list` 路由页。
func (s *Shell) viewDownloadList(c *ui.Context, _ *ui.Route) {
	s.applyFrameTheme(c)
	d := s.downloads
	pl := tok.Of(c.Theme())
	dir := s.app.DownloadDir()

	s.studioPage(c, "page:"+downloadListPath, func(winW, _, listW float32) {
		studioPageHeader(c, "downloads:head", "下载管理", "", nil)
		// 可点击的下载目录路径行（未设目录时点击「还没有下载目录」直达常规设置并滚动定位）。
		ui.Row(c).Key("downloads:dir-line").FillWidth().AlignItems(ui.Center).Gap(space.Px6).
			Margin(space.None, space.None, space.Px10, space.None).Children(func() {
			if dir == "" {
				if flatLink(c, "还没有下载目录").Clicked() {
					s.goToDownloadDirSetting()
				}
				ui.Text(c, "· 点此前往常规设置配置保存位置").FontSize(scale.Font(c, scale.Size12)).TextColor(pl.Text3)
			} else {
				ui.Text(c, "保存到").FontSize(scale.Font(c, scale.Size12)).TextColor(pl.Text3).SingleLine()
				dirBtn := ui.ButtonBase(c).Key("downloads:dir-btn").Label(dir).
					Padding(space.Px2, space.Px6).Radius(tok.R4).AlignItems(ui.Center)
				if dirBtn.Hovered() {
					dirBtn = dirBtn.Background(pl.Hover)
				}
				dirBtn.Children(func() {
					typo.Mono(ui.Text(c, dir).LineHeight(leading.Copy)).FontSize(scale.Font(c, scale.Size12)).
						TextColor(pl.Text2).SingleLine().Ellipsis("…")
				})
				if dirBtn.Clicked() {
					s.goToDownloadDirSetting()
				}
			}
		})
		d.viewDownloadsBody(c, s, winW, listW, false)
	})

	d.viewConfirm(c, s)
	list.BackToTop(c, d.scroll.Y, d.scrollTop)
}

// viewDownloadsBody 是 `/download-list` 与 `/local-music`「下载管理」页签共用的内容体。
func (d *downloadsPage) viewDownloadsBody(c *ui.Context, s *Shell, winW, listW float32, embedded bool) {
	p := tok.Of(c.Theme())
	d.viewFilter(c, s)

	scrollKey := "downloads:scroll"
	if embedded {
		scrollKey = "local:downloads:scroll"
	}
	if len(d.rows) == 0 {
		ui.Scroll(c).Key(scrollKey).Grow(1).FillWidth().TrackScroll(&d.scroll).Children(func() {
			ui.Column(c).FillWidth().Padding(space.None, space.None, space.PageBottom, space.None).Children(func() {
				pudEmptyState(c, s.downloadsEmptyState(d))
			})
		})
		return
	}
	// 原型 `.panel-box` 容器内采用虚拟列表，确保多行下载任务只建可见行且分配封顶。
	rowW := max(listW-2*space.Px10, 260)
	d.listState.Key = func(i int) any {
		return d.rowKeys.At(i, d.rows[i].ID, boxDLRowKey)
	}
	ui.Column(c).Key("downloads:panel").Grow(1).FillWidth().Padding(space.Px6, space.Px10).
		Margin(space.None, space.None, space.Px16, space.None).
		Radius(tok.R14).Background(p.Surface).Border(1, p.Line).Children(func() {
		c.Key(scrollKey)
		ui.List(c, &d.listState, len(d.rows)).Grow(1).FillWidth().
			TrackScroll(&d.scroll).
			Rows(func(row ui.ListRow) {
				i := row.Index
				d.viewRow(row.Context, s, d.rows[i], &d.cache[i], rowW, winW)
			})
	})
}

func pudEmptyState(c *ui.Context, e emptyState) { emptyContent(c, e) }

func (s *Shell) syncDownloads(c *ui.Context) {
	d := s.downloads
	if d.rowsFn != nil {
		d.sync(d.rowsFn())
		return
	}
	if d.snapshotListFn == nil {
		d.sync(nil)
		return
	}
	list := d.snapshotListFn()
	if !d.hasSnapshotRevision || d.snapshotRevision != list.Revision || d.lastSyncedFilter != d.filter {
		d.sync(list.Rows)
		d.snapshotRevision = list.Revision
		d.lastSyncedFilter = d.filter
		d.hasSnapshotRevision = true
	}
}

func (d *downloadsPage) scrollTop() {
	d.scroll.Y = 0
	d.listState.ScrollTo(0, ui.Start)
}

func (s *Shell) downloadsEmptyState(d *downloadsPage) emptyState {
	if d.filter != dlFilterAll && len(d.all) > 0 {
		return dlEmptyAfterFilter(d.filter)
	}
	if s.app.DownloadDir() == "" {
		e := noDownloadDir
		e.Action = &emptyAction{Label: "去设置", Do: func() { s.goToDownloadDirSetting() }}
		return e
	}
	return lookup(downloadListPath).Empty
}
