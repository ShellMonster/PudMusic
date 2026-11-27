// 下载管理的一行（对齐原型 `viewLocal` downloads 分支）：
//
//	封面+标题/类型/音质 | 进度条+状态/百分比 | 大小 | 时间 | 播放/重试/暂停/继续/删除
//
// 响应式列宽：主舞台窄时依次隐藏下载时间列、文件大小列，保证标题永不被挤成 0 宽。
// 🔴 铁律四：行身份始终是 `"dl:" + r.ID`（`Task.ID`）。
package ui

import (
	"strconv"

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

// viewRow 画一条下载任务。w 是容器内可用宽。
func (d *downloadsPage) viewRow(c *ui.Context, s *Shell, r download.Snapshot, w, winW float32) {
	t := c.Theme()
	p := tok.Of(t)

	showProg := w >= dlHideBar
	showSize := w >= 620
	showTime := w >= 740
	_ = winW

	row := ui.Row(c).Key("dl:"+r.ID).FillWidth().Padding(space.Px10, space.Px8).Gap(space.Px12).
		AlignItems(ui.Center).
		Draw(func(pp *ui.Painter, rc ui.Rect) {
			pp.Fill(ui.Rect{X: rc.X, Y: rc.Y + rc.H - 1, W: rc.W, H: 1}, p.Line, 0)
		})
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
					titleBtn := ui.ButtonBase(c).Key("dl:title:" + r.ID).Label(r.Title).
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
						if d.tipWith(c, pud.IconBtn(c, "dl:bili:"+r.ID, "open", dlOpenBiliLabel, pud.IconOpts{Row: true, Size: 13}), dlOpenBiliLabel).Clicked() {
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
			d.viewProgressStatus(c, r)
		}

		// 3. 文件大小（右对齐等宽）。
		if showSize {
			typo.Mono(ui.Text(c, fileSize(r.Total))).FontSize(scale.Font(c, scale.Size12)).
				TextColor(p.Text2).Width(dlSizeW).TextAlign(ui.End).SingleLine().Shrink(0)
		}

		// 4. 下载日期（右对齐等宽）。
		if showTime {
			typo.Mono(ui.Text(c, addedOn(r.AddedAt))).FontSize(scale.Font(c, scale.Size12)).
				TextColor(p.Text3).Width(dlTimeW).TextAlign(ui.End).SingleLine().Shrink(0)
		}

		// 5. 操作列（播放 / 重试 / 暂停 / 继续 / 访达显示 / 移除记录）。
		ui.Row(c).Width(dlOpsW).Shrink(0).Justify(ui.End).Gap(space.Px4).AlignItems(ui.Center).
			Children(func() { d.viewOpsPud(c, s, r) })
	})
}

// viewProgressStatus 画进度条 + 底部状态文字与百分比。
// 注意：文字色使用满足 WCAG 4.5:1 的 `successText(t)` / `dangerText(t)`。
func (d *downloadsPage) viewProgressStatus(c *ui.Context, r download.Snapshot) {
	t := c.Theme()
	p := tok.Of(t)

	var barCol, txtCol ui.Color
	var statusLabel string
	pctText := ""
	frac := float32(0)

	switch r.Status {
	case download.StatusDone:
		barCol = p.Ok
		txtCol = successText(t)
		statusLabel = "下载完成"
		pctText = "100%"
		frac = 1
	case download.StatusRunning:
		barCol = p.Accent
		txtCol = p.AccentText
		statusLabel = "下载中"
		if r.Percent >= 0 {
			frac = float32(r.Percent) / 100
			pctText = strconv.Itoa(r.Percent) + "%"
		} else {
			statusLabel = "准备中"
		}
	case download.StatusQueued:
		barCol = p.Text3
		txtCol = p.Text3
		statusLabel = "排队中"
	case download.StatusPaused:
		barCol = p.Text3
		txtCol = p.Text3
		statusLabel = "下载暂停"
		if r.Percent >= 0 {
			frac = float32(r.Percent) / 100
			pctText = strconv.Itoa(r.Percent) + "%"
		}
	case download.StatusMuxing:
		barCol = p.Accent
		txtCol = p.AccentText
		statusLabel = "交织中"
		frac = 0.85
	default: // StatusError
		barCol = p.Err
		txtCol = dangerText(t)
		statusLabel = "失败"
		if r.Err != "" {
			statusLabel = r.Err
		}
		if r.Percent >= 0 {
			frac = float32(r.Percent) / 100
			pctText = strconv.Itoa(r.Percent) + "%"
		}
	}

	ui.Column(c).Width(dlProgW).Shrink(0).Gap(space.Px4).Children(func() {
		studioProgressBar(c, "dl:bar:"+r.ID, r.Title+" 下载进度", frac, barCol, dlProgW)
		ui.Row(c).Width(dlProgW).AlignItems(ui.Center).Justify(ui.SpaceBetween).Gap(space.Px6).Children(func() {
			lbl := ui.Text(c, statusLabel).FontSize(11).TextColor(txtCol).Shrink(1)
			if r.Status == download.StatusError && r.Err != "" {
				lbl.MaxLines(2)
			} else {
				lbl.SingleLine().Ellipsis("…")
			}
			if pctText != "" {
				typo.Mono(ui.Text(c, pctText)).FontSize(11).TextColor(txtCol).SingleLine().Shrink(0)
			}
		})
	})
}

// viewOpsPud 是操作列：
// 完成 = 「播放」+「在访达里显示」；失败且可重试 = 「重试」；暂停 = 「继续」；下载/排队 = 「暂停」；
// 末尾常驻「删除记录」（点击走确认弹窗）。
func (d *downloadsPage) viewOpsPud(c *ui.Context, s *Shell, r download.Snapshot) {
	key := "dl:" + r.ID + ":"
	switch {
	case r.Status == download.StatusError && r.CanRetry:
		if pud.Button(c, key+"retry", pud.Primary, pud.Sm, opRetry, "").Clicked() {
			d.resume(r, s)
		}
	case r.Status == download.StatusDone:
		if r.Dest != "" {
			if pud.Button(c, key+"play", pud.Ghost, pud.Sm, "播放", "").Clicked() {
				if err := s.app.EnqueueAndPlayNow(app.LocalItem(r.Dest)); err != nil {
					s.addToast("放不了："+err.Error(), notice.Danger)
				}
			}
		}
		if d.tipWith(c, pud.IconBtn(c, key+"open", "folder", opOpen, pud.IconOpts{Row: true}), opOpen).Clicked() {
			d.revealFile(r, s)
		}
	case r.Status == download.StatusPaused:
		if d.tipWith(c, pud.IconBtn(c, key+"resume", "play", opResume, pud.IconOpts{Row: true}), opResume).Clicked() {
			d.resume(r, s)
		}
	case r.Status.CanPause():
		if d.tipWith(c, pud.IconBtn(c, key+"pause", "pause", opPause, pud.IconOpts{Row: true}), opPause).Clicked() {
			d.pause(r, s)
		}
	}
	if d.tipWith(c, pud.IconBtn(c, key+"del", "x", opDelete, pud.IconOpts{Row: true}), opDelete).Clicked() {
		d.askDeleteOne(r, s)
	}
}
