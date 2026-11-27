// 下载管理的一行（对齐原型 `viewLocal` downloads 分支）：
//
//	封面+标题/类型/音质 | 进度条+状态/百分比 | 大小 | 时间 | 播放/重试/暂停/继续/删除
//
// 响应式列宽：主舞台窄时依次隐藏下载时间列、文件大小列，保证标题永不被挤成 0 宽。
// 🔴 铁律四：行身份始终是 `"dl:" + r.ID`（`Task.ID`）。
package ui

import (
	"github.com/ShellMonster/PudMusic/internal/app"
	"github.com/ShellMonster/PudMusic/internal/notice"
	"github.com/ShellMonster/PudMusic/internal/service/download"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/imgcache"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/pud"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/scale"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/space"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/tok"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/typo"
	"github.com/egoist/mygo/ui"
)

const (
	dlCover   = 38
	dlProgW   = 152
	dlStatusW = dlProgW
	dlSizeW   = 78
	dlTimeW   = 92
	dlOpsW    = 130
	dlHideBar = 340
)

// viewRow 画一条下载任务。w 是容器内可用宽；rv 由 `sync` 预计算，避免每帧重复格式化与拼键。
func (d *downloadsPage) viewRow(c *ui.Context, s *Shell, r download.Snapshot, rv *dlRowCache, w, winW float32) {
	t := c.Theme()
	p := tok.Of(t)

	showProg := w >= dlHideBar
	showSize := w >= 620
	showTime := w >= 740
	_ = winW

	ui.Column(c).Key(rv.rowKey).FillWidth().Children(func() {
		row := ui.Row(c).FillWidth().Padding(space.Px10, space.Px8).Gap(space.Px12).
			AlignItems(ui.Center)
		hot := row.Hovered()
		if hot {
			row = row.Background(p.Hover).Radius(tok.R6)
		}
		row.Children(func() {
			// 1. 封面 + 标题 + 音频/视频类型角标 + 音质/规格副行。
			ui.Row(c).Grow(1).Shrink(1).MinWidth(140).Gap(space.Px10).AlignItems(ui.Center).Children(func() {
				ui.Box(c).Size(dlCover, dlCover).Radius(tok.R6).Background(p.Surface2).Clip().Shrink(0).
					Children(func() {
						imgcache.ViewTitledRadius(c, s.images, r.Cover, r.Title, dlCover, dlCover, tok.R6)
					})
				ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(space.Px2).Children(func() {
					ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(space.Px6).MinWidth(0).Children(func() {
						titleBtn := ui.ButtonBase(c).Key(rv.titleKey).Label(r.Title).
							AlignItems(ui.Center).Shrink(1).MinWidth(0)
						titleBtn.Children(func() {
							ui.Text(c, r.Title).FontSize(scale.Font(c, scale.Size13)).FontWeight(600).
								TextColor(p.Text).SingleLine().Ellipsis("…")
						})
						if titleBtn.Clicked() {
							d.openBiliPage(r, s)
						}
						kindLabel := "音频"
						if r.Video {
							kindLabel = "视频"
						}
						studioBadge(c, kindLabel, studioBadgeMV)
						if hot {
							if d.tipWith(c, pud.IconBtn(c, rv.biliKey, "open", dlOpenBiliLabel, pud.IconOpts{Row: true, Size: 13}), dlOpenBiliLabel).Clicked() {
								d.openBiliPage(r, s)
							}
						}
					})
					if r.Label != "" {
						ui.Text(c, r.Label).FontSize(scale.Font(c, scale.Size12)).TextColor(p.Text3).
							SingleLine().Ellipsis("…")
					}
				})
			})

			// 2. 进度条 + 状态 / 百分比等宽读数。
			if showProg {
				d.viewProgressStatus(c, r, rv)
			}

			// 3. 文件大小（右对齐等宽）。
			if showSize {
				typo.Mono(ui.Text(c, rv.sizeText)).FontSize(scale.Font(c, scale.Size12)).
					TextColor(p.Text2).Width(dlSizeW).TextAlign(ui.End).SingleLine().Shrink(0)
			}

			// 4. 下载日期（右对齐等宽）。
			if showTime {
				typo.Mono(ui.Text(c, rv.timeText)).FontSize(scale.Font(c, scale.Size12)).
					TextColor(p.Text3).Width(dlTimeW).TextAlign(ui.End).SingleLine().Shrink(0)
			}

			// 5. 操作列（播放 / 重试 / 暂停 / 继续 / 访达显示 / 移除记录）。
			ui.Row(c).Width(dlOpsW).Shrink(0).Justify(ui.End).Gap(space.Px4).AlignItems(ui.Center).
				Children(func() { d.viewOpsPud(c, s, r, rv) })
		})
		ui.Box(c).FillWidth().Height(1).Background(p.Line)
	})
}

// viewProgressStatus 画进度条 + 底部状态文字与百分比。
// 注意：文字色使用满足 WCAG 4.5:1 的 `successText(t)` / `dangerText(t)`。
// 出错行把进度条与百分比排在第一行，错误原因独占下方整宽并自然换行不截断（F-19）。
func (d *downloadsPage) viewProgressStatus(c *ui.Context, r download.Snapshot, rv *dlRowCache) {
	t := c.Theme()
	p := tok.Of(t)

	var barCol, txtCol ui.Color
	frac := float32(0)

	switch r.Status {
	case download.StatusDone:
		barCol = p.Ok
		txtCol = successText(t)
		frac = 1
	case download.StatusRunning:
		barCol = p.Accent
		txtCol = p.AccentText
		if r.Percent >= 0 {
			frac = float32(r.Percent) / 100
		}
	case download.StatusQueued:
		barCol = p.Text3
		txtCol = p.Text3
	case download.StatusPaused:
		barCol = p.Text3
		txtCol = p.Text3
		if r.Percent >= 0 {
			frac = float32(r.Percent) / 100
		}
	case download.StatusMuxing:
		barCol = p.Accent
		txtCol = p.AccentText
		frac = 0.85
	default: // StatusError
		barCol = p.Err
		txtCol = dangerText(t)
		if r.Percent >= 0 {
			frac = float32(r.Percent) / 100
		}
	}

	ui.Column(c).Width(dlProgW).Shrink(0).Gap(space.Px4).Children(func() {
		if r.Status == download.StatusError {
			ui.Row(c).Width(dlProgW).AlignItems(ui.Center).Gap(space.Px6).Children(func() {
				barW := float32(dlProgW)
				if rv.pctText != "" {
					barW = dlProgW - 34
				}
				studioProgressBar(c, rv.barKey, rv.barLabel, frac, barCol, barW)
				if rv.pctText != "" {
					typo.Mono(ui.Text(c, rv.pctText)).FontSize(11).TextColor(txtCol).SingleLine().Shrink(0)
				}
			})
			ui.Text(c, rv.statusLabel).FontSize(11).TextColor(txtCol).Width(dlProgW).Wrap()
			return
		}
		studioProgressBar(c, rv.barKey, rv.barLabel, frac, barCol, dlProgW)
		ui.Row(c).Width(dlProgW).AlignItems(ui.Center).Justify(ui.SpaceBetween).Gap(space.Px6).Children(func() {
			ui.Text(c, rv.statusLabel).FontSize(11).TextColor(txtCol).Shrink(1).SingleLine().Ellipsis("…")
			if rv.pctText != "" {
				typo.Mono(ui.Text(c, rv.pctText)).FontSize(11).TextColor(txtCol).SingleLine().Shrink(0)
			}
		})
	})
}

// viewOpsPud 是操作列：
// 完成 = 「播放」+「在访达里显示」；失败且可重试 = 「重试」；暂停 = 「继续」；下载/排队 = 「暂停」；
// 末尾常驻「删除记录」（点击走确认弹窗）。
func (d *downloadsPage) viewOpsPud(c *ui.Context, s *Shell, r download.Snapshot, rv *dlRowCache) {
	switch {
	case r.Status == download.StatusError && r.CanRetry:
		if pud.Button(c, rv.opRetryKey, pud.Primary, pud.Sm, opRetry, "").Clicked() {
			d.resume(r, s)
		}
	case r.Status == download.StatusDone:
		if r.Dest != "" {
			if pud.Button(c, rv.opPlayKey, pud.Ghost, pud.Sm, "播放", "").Clicked() {
				if err := s.app.EnqueueAndPlayNow(app.LocalItem(r.Dest)); err != nil {
					s.addToast("放不了："+err.Error(), notice.Danger)
				}
			}
		}
		if d.tipWith(c, pud.IconBtn(c, rv.opOpenKey, "folder", opOpen, pud.IconOpts{Row: true}), opOpen).Clicked() {
			d.revealFile(r, s)
		}
	case r.Status == download.StatusPaused:
		if d.tipWith(c, pud.IconBtn(c, rv.opResumeKey, "play", opResume, pud.IconOpts{Row: true}), opResume).Clicked() {
			d.resume(r, s)
		}
	case r.Status.CanPause():
		if d.tipWith(c, pud.IconBtn(c, rv.opPauseKey, "pause", opPause, pud.IconOpts{Row: true}), opPause).Clicked() {
			d.pause(r, s)
		}
	}
	if d.tipWith(c, pud.IconBtn(c, rv.opDelKey, "x", opDelete, pud.IconOpts{Row: true}), opDelete).Clicked() {
		d.askDeleteOne(r, s)
	}
}
