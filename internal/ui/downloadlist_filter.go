// 下载管理的状态筛选胶囊与顶部操作（对齐原型 `viewLocal` downloads 分支）。
package ui

import (
	"github.com/ShellMonster/PudMusic/internal/service/download"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/pud"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/space"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/tok"
	"github.com/egoist/mygo/ui"
)

type downloadFilter int

const (
	dlFilterAll downloadFilter = iota
	dlFilterRunning
	dlFilterDone
	dlFilterFailed
)

const dlFilterCount = 4

// dlFilterLabels 是四档状态筛选胶囊：全部 / 进行中 / 已完成 / 失败。
var dlFilterLabels = [dlFilterCount]string{"全部", "进行中", "已完成", "失败"}

// dlFilterChipKeys 是四档筛选胶囊的稳定静态键，避免每帧拼串。
var dlFilterChipKeys = [dlFilterCount]string{
	"downloads:chip:0",
	"downloads:chip:1",
	"downloads:chip:2",
	"downloads:chip:3",
}

func (f downloadFilter) label() string {
	if f < 0 || int(f) >= len(dlFilterLabels) {
		return dlFilterLabels[dlFilterAll]
	}
	return dlFilterLabels[f]
}

func (f downloadFilter) matches(r download.Snapshot) bool {
	switch f {
	case dlFilterRunning:
		return r.Status != download.StatusDone && r.Status != download.StatusError
	case dlFilterDone:
		return r.Status == download.StatusDone
	case dlFilterFailed:
		return r.Status == download.StatusError
	}
	return true
}

func dlEmptyAfterFilter(f downloadFilter) emptyState {
	title := "没有失败的下载"
	switch f {
	case dlFilterRunning:
		title = "没有进行中的下载"
	case dlFilterDone:
		title = "没有已完成的下载"
	}
	return emptyState{Title: title, Hint: "当前筛选下没有下载任务。", Icon: iconEmptyDownload}
}

// viewFilter 画状态筛选胶囊（全部 / 进行中 / 已完成 / 失败）+ 右侧「下载目录设置 / 打开文件夹 / 清空记录」。
func (d *downloadsPage) viewFilter(c *ui.Context, s *Shell) {
	p := tok.Of(c.Theme())
	dir := s.app.DownloadDir()
	ui.Row(c).Key("downloads:filter").FillWidth().Wrap().AlignItems(ui.Center).
		Justify(ui.SpaceBetween).Gap(space.Px10).
		Margin(space.Px4, space.None, space.Px12, space.None).Children(func() {
		ui.Row(c).Wrap().Gap(space.Px6).AlignItems(ui.Center).Children(func() {
			for i, label := range dlFilterLabels {
				f := downloadFilter(i)
				cnt := d.filterCounts[i]
				if cnt == "" {
					cnt = "0"
				}
				if studioFilterPill(c, dlFilterChipKeys[i], label, cnt, d.filter == f).Clicked() {
					d.filter = f
					d.applyFilter()
				}
			}
		})

		ui.Row(c).Wrap().Gap(space.Px8).AlignItems(ui.Center).Shrink(0).Children(func() {
			if pud.Button(c, "downloads:dir-settings", pud.Ghost, pud.Sm, "下载目录设置", "settings").Clicked() {
				s.goToDownloadDirSetting()
			}
			if len(d.all) > 0 && dir != "" {
				if pud.Button(c, "downloads:open-dir", pud.Ghost, pud.Sm, "打开文件夹", "folder").Clicked() {
					d.openDownloadDir(dir, s)
				}
			}
			if len(d.all) > 0 {
				clr := pud.Button(c, "downloads:clear", pud.Quiet, pud.Sm, "清空记录", "trash").
					TextColor(p.Err)
				if clr.Clicked() {
					d.askClear(s)
				}
			}
		})
	})
}
