// 下载管理页（`/download-list`，同时可原地嵌入 `/local-music` 的「下载管理」页签）。
//
// 🔴 铁律二：`viewDownloadList` 的头一件正事是装主题。
// 🔴 铁律四：行身份始终是 `Task.ID`。
package ui

import (
	"github.com/ShellMonster/PudMusic/internal/service/download"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/list"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/scale"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/space"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/tok"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/typo"
	"github.com/egoist/mygo/ui"
)

const downloadListPath = "/download-list"

type downloadsPage struct {
	scroll ui.ScrollState
	filter downloadFilter

	all  []download.Snapshot
	rows []download.Snapshot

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
	d.rows = filterDownloads(all, d.filter)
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
					typo.Mono(ui.Text(c, dir)).FontSize(scale.Font(c, scale.Size12)).TextColor(pl.Text2).
						SingleLine().Ellipsis("…")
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
	ui.Scroll(c).Key(scrollKey).Grow(1).FillWidth().TrackScroll(&d.scroll).Children(func() {
		ui.Column(c).FillWidth().Padding(space.None, space.None, space.PageBottom, space.None).Children(func() {
			if len(d.rows) == 0 {
				pudEmptyState(c, s.downloadsEmptyState(d))
				return
			}
			// 原型 `.panel-box` 容器承载全部下载任务行。
			ui.Column(c).Key("downloads:panel").FillWidth().Padding(space.Px6, space.Px10).
				Radius(tok.R14).Background(p.Surface).Border(1, p.Line).Children(func() {
				for _, r := range d.rows {
					d.viewRow(c, s, r, max(listW-2*space.Px10, 260), winW)
				}
			})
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

func (d *downloadsPage) scrollTop() { d.scroll.Y = 0 }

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
