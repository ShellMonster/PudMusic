// 声学工作台（Acoustic Studio）共享列表、分段标签、徽章与历史/稍后再看行零件。
//
// 原型对齐 `prototype/PudMusic-PC端全新原型/pages.js` 与 `styles.css`：
//   - 居中内容舞台（最宽 1180、减去左侧栏与停靠中的右侧上下文工作栏宽，保证列宽绝不把标题压成 0）
//   - 响应式曲目表格（主舞台窄时依次收起第 4 列与第 3 列，确保标题始终有 ≥160px 可读空间）
//   - 行两行结构（第 1 行歌名，第 2 行音质/分P/MV/本地格式徽章 + 艺人/UP 主）
//   - 分段胶囊页签（`.pill-tabs`）、筛选胶囊（`.sd-tag`）、行内搜索框（`.inline-search`）与细进度条（`.dl-progress`）
package ui

import (
	"strconv"
	"strings"
	"time"

	"github.com/ShellMonster/PudMusic/internal/ui/widgets/hover"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/imgcache"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/list"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/motion"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/pud"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/scale"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/space"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/tok"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/typo"
	"github.com/egoist/mygo/ui"
)

// ── 声学工作台舞台尺寸与页面外壳 ─────────────────────────────────────────────

const (
	// studioPageMaxW 是原型 `.page-container { max-width: 1180px }`。
	studioPageMaxW float32 = 1180
	// studioPadWide / studioPadNarrow 是主舞台左右内边距（原型 `.main-stage { padding: 12px 26px 36px }`）。
	studioPadWide   float32 = 26
	studioPadNarrow float32 = 16
	// studioRowH / studioRowCompactH 是曲目行高（标准 60 与全仓列表行高契约一致，紧凑 42）。
	studioRowH        float32 = 60
	studioRowCompactH float32 = 42
	// studioCoverRow 是曲目行封面尺寸（原型 `.tr-cover` 38×38）。
	studioCoverRow float32 = 38
)

// stageContentWidth 返回当前帧主舞台真正可用的宽度：窗口宽减去侧栏宽及停靠态右侧工作栏宽。
// 注意：`s.sideDrawnWidth(st)` 已包含 `s.inspectorDrawnW`；仅在首帧 `inspectorDrawnW == 0`
// 且宽窗停靠工作栏已开启时提前扣 `tok.InspectorW`，避免重复扣减或首帧闪宽。
func (s *Shell) stageContentWidth(c *ui.Context) float32 {
	winW, _ := c.Size()
	st := s.app.SettingsSnapshot()
	w := winW - s.sideDrawnWidth(st)
	if s.inspectorDrawnW == 0 && !s.full.open && inspectorDocksInline(winW) && s.inspectorOpen {
		w -= tok.InspectorW
	}
	if w <= 0 {
		return 0
	}
	return w
}

// studioStagePadX 按主舞台可用宽返回左右页边距。
// 阈值取 600（而非 640）：默认 1200 宽窗口含侧栏（236+8 拖把）与停靠右侧工作栏（320）后
// 主舞台可用宽为 636，避免首帧（644）到稳态（636）之间页边距从 26 跳到 16。
func studioStagePadX(stageW float32) float32 {
	if stageW > 0 && stageW < 600 {
		return studioPadNarrow
	}
	return studioPadWide
}

// studioPage 摆一页声学工作台舞台：自动适配左右两栏（侧栏 + 右侧停靠工作栏），
// 居中且封顶 1180px，把 `(winW, stageW, listW)` 交给页面内容。
func (s *Shell) studioPage(c *ui.Context, key string, body func(winW, stageW, listW float32)) {
	winW, _ := c.Size()
	stageW := s.stageContentWidth(c)
	if stageW <= 0 {
		stageW = max(winW-tok.SideW, 360)
	}
	pad := studioStagePadX(stageW)
	inner := min(stageW, studioPageMaxW)
	listW := max(inner-2*pad, 260)
	ui.Column(c).Key(key).Grow(1).FillWidth().AlignItems(ui.Center).Children(func() {
		ui.Column(c).Grow(1).Width(inner).Padding(space.Px12, pad, space.None, pad).
			AlignItems(ui.Stretch).Children(func() {
			body(winW, stageW, listW)
		})
	})
}

// studioPageHeader 画声学工作台标准页头（原型 `viewLocal` / `viewHistory` / `viewLater`）：
// 左边 22px 粗体无衬线主标题 + 12.5px 副说明，右边操作区，放不下时自动换行。
func studioPageHeader(c *ui.Context, key, title, subtitle string, actions func()) {
	p := tok.Of(c.Theme())
	ui.Row(c).Key(key).FillWidth().Wrap().AlignItems(ui.Center).Justify(ui.SpaceBetween).
		Gap(space.Px12).Margin(space.Px4, space.None, space.Px14, space.None).Children(func() {
		ui.Column(c).Grow(1).Shrink(1).MinWidth(180).Gap(space.Px2).Children(func() {
			typo.Display(ui.Text(c, title), scale.Font(c, 22)).FontWeight(700).
				TextColor(p.Text).SingleLine().Ellipsis("…")
			if subtitle != "" {
				ui.Text(c, subtitle).FontSize(scale.Font(c, scale.Size12)).
					TextColor(p.Text3).SingleLine().Ellipsis("…")
			}
		})
		if actions != nil {
			ui.Row(c).Wrap().AlignItems(ui.Center).Gap(space.Px8).Shrink(0).Children(actions)
		}
	})
}

// ── 徽章、分段胶囊页签、筛选胶囊、行内搜索与细进度条 ────────────────────────

type studioBadgeKind uint8

const (
	studioBadgeHi    studioBadgeKind = iota // Hi-Res / 无损
	studioBadgeP                            // 多 P（如 3P）
	studioBadgeMV                           // MV / 音频 / 视频 / 已听完
	studioBadgeLocal                        // FLAC / WAV / 监控目录已启用
	studioBadgeMuted                        // 已失效等弱化提示
)

// studioBadge 画原型 `.badge`（10px 等宽粗体、圆角 4、轻描边）。
func studioBadge(c *ui.Context, label string, kind studioBadgeKind) ui.Element {
	p := tok.Of(c.Theme())
	var bg, fg, bd ui.Color
	switch kind {
	case studioBadgeHi:
		bg, fg, bd = p.AccentSoft, p.AccentText, p.AccentBorder
	case studioBadgeP:
		bg = ui.RGBA(139, 92, 246, 0.14)
		fg = ui.Hex("#8B5CF6")
		bd = ui.RGBA(139, 92, 246, 0.28)
		if p.Dark {
			fg = ui.Hex("#A78BFA")
		}
	case studioBadgeLocal:
		bg = ui.RGBA(5, 150, 105, 0.12)
		fg = successText(c.Theme())
		bd = ui.RGBA(5, 150, 105, 0.28)
	case studioBadgeMuted:
		bg, fg, bd = p.Surface2, p.Text3, p.Line
	default: // studioBadgeMV
		bg, fg, bd = p.Surface2, p.Text2, p.Line
	}
	return ui.Row(c).Height(18).PaddingX(space.Px6).Radius(tok.R4).Background(bg).Border(1, bd).
		AlignItems(ui.Center).Shrink(0).Children(func() {
		typo.Mono(ui.Text(c, label)).FontSize(10).FontWeight(700).TextColor(fg).SingleLine()
	})
}

// 原型 `.pill-tabs` 分段胶囊与 `.inline-search` 的固定形状圆角，不随全局主题圆角漂移：
// 外槽 9px 包住内标签 7px（保持 2px 视觉余量），行内搜索框 7px 对齐原型 30px 紧凑控件。
const (
	pillTabsTrackRadius float32 = 9
	pillTabsItemRadius  float32 = 7
	inlineSearchRadius  float32 = 7
)

// studioPillTabs 画原型 `.pill-tabs` 分段胶囊页签。点击切换 `*selected` 并返回是否变化。
func studioPillTabs(c *ui.Context, key string, selected *int, labels []string) (changed bool) {
	p := tok.Of(c.Theme())
	ui.Row(c).Key(key).Background(p.Surface2).Padding(space.Px4).Radius(pillTabsTrackRadius).Gap(space.Px4).
		AlignItems(ui.Center).Shrink(0).FocusGroup(ui.Horizontal).Children(func() {
		for i, label := range labels {
			active := i == *selected
			b := ui.ButtonBase(c).Key(key+":tab:"+strconv.Itoa(i)).Label(label).
				Height(28).PaddingX(space.Px12).Radius(pillTabsItemRadius).
				AlignItems(ui.Center).Justify(ui.Center).Shrink(0).
				Role(ui.RoleTab).AccessSelected(active).PositionInSet(i+1, len(labels))
			fg := p.Text2
			var bg, bd ui.Color
			if active {
				bg, fg, bd = p.ActiveBg, p.Text, p.LineSoft
			} else if b.Hovered() {
				fg = p.Text
			}
			b = b.Background(bg).Border(1, bd).Transition(motion.Fade)
			b.Children(func() {
				t := ui.Text(c, label).FontSize(scale.Font(c, scale.Size12)).TextColor(fg).SingleLine()
				if active {
					t.FontWeight(600)
				} else {
					t.FontWeight(500)
				}
			})
			if b.Clicked() && !active {
				*selected = i
				changed = true
			}
		}
	})
	return changed
}

// studioFilterPill 画原型 `.sd-tag` 筛选胶囊（下载管理状态筛选等），支持可选等宽计数。
func studioFilterPill(c *ui.Context, key, label, count string, active bool) ui.Element {
	p := tok.Of(c.Theme())
	b := ui.ButtonBase(c).Key(key).Label(label).Height(28).PaddingX(space.Px12).Radius(tok.Pill).
		Gap(space.Px4).AlignItems(ui.Center).Justify(ui.Center).Shrink(0).
		Role(ui.RoleTab).AccessSelected(active)
	bg, fg, bd := p.Surface2, p.Text2, ui.Color{}
	if active {
		bg, fg, bd = p.AccentSoft, p.AccentText, p.AccentBorder
	} else if b.Hovered() {
		bg, fg = p.AccentSoft, p.AccentText
	}
	b = b.Background(bg).Border(1, bd).Transition(motion.Fade)
	b.Children(func() {
		t := ui.Text(c, label).FontSize(scale.Font(c, scale.Size12)).TextColor(fg).SingleLine()
		if active {
			t.FontWeight(600)
		}
		if count != "" {
			typo.Mono(ui.Text(c, count)).FontSize(11).TextColor(fg).SingleLine()
		}
	})
	return b
}

// studioInlineSearch 画原型 `.inline-search`（高 30、圆角 7、surface 底、1px line 描边 + 清空叉）。
func studioInlineSearch(c *ui.Context, key string, value *string, placeholder string, width float32) ui.Element {
	if width <= 0 {
		width = 200
	}
	p := tok.Of(c.Theme())
	var in ui.Element
	ui.Row(c).Key(key).Height(30).Width(width).PaddingX(space.Px8).Gap(space.Px6).
		AlignItems(ui.Center).Radius(inlineSearchRadius).Background(p.Surface).Border(1, p.Line).Shrink(0).Children(func() {
		ui.Icon(c, pud.Icon("search")).FontSize(13).TextColor(p.Text3)
		c.Key(key + ":input")
		in = ui.TextInputBase(c, value).Label(placeholder).Placeholder(placeholder).
			Grow(1).MinWidth(0).FontSize(scale.Font(c, scale.Size12)).TextColor(p.Text)
		if *value == "" {
			// 透明占位：保持输入框宽度与命中中心在空/非空间稳定，避免首字跳动。
			ui.Box(c).Size(18, 18).Shrink(0)
			return
		}
		c.Key(key + ":clear")
		clr := ui.ButtonBase(c).Label("清空筛选").Size(18, 18).Shrink(0).
			AlignItems(ui.Center).Justify(ui.Center)
		col := p.Text3
		if clr.Hovered() {
			col = p.Text
		}
		clr.Children(func() {
			ui.Icon(c, pud.Icon("x")).FontSize(11).TextColor(col)
		})
		if clr.Clicked() {
			*value = ""
			in.Focus()
		}
	})
	return in
}

// studioProgressBar 画原型 `.dl-progress`（高 5px、圆角胶囊、surface-2 轨道 + 填充色）。
func studioProgressBar(c *ui.Context, key, label string, frac float32, fill ui.Color, w float32) ui.Element {
	p := tok.Of(c.Theme())
	frac = min(max(frac, 0), 1)
	if fill.A == 0 {
		fill = p.Accent
	}
	b := ui.Box(c).Key(key).Height(5).Label(label).Shrink(0)
	if w > 0 {
		b = b.Width(w)
	} else {
		b = b.FillWidth()
	}
	return b.Draw(func(pp *ui.Painter, rc ui.Rect) {
		pp.Fill(rc, p.Surface2, rc.H/2)
		if frac > 0 {
			fw := rc.W * frac
			if fw < rc.H {
				fw = min(rc.W, rc.H)
			}
			pp.Fill(ui.Rect{X: rc.X, Y: rc.Y, W: fw, H: rc.H}, fill, rc.H/2)
		}
	})
}

// ── 响应式声学工作台曲目表格（Collection / Local / History / Later 共用）────

type studioSortKey uint8

const (
	studioSortNone studioSortKey = iota
	studioSortTitle
	studioSortCol4
	studioSortDuration
)

type studioSortState struct {
	key studioSortKey
	asc bool
}

func (st *studioSortState) toggle(k studioSortKey) {
	if st.key == k {
		if st.asc {
			st.asc = false
		} else {
			// 第三次点击回到默认顺序。
			st.key = studioSortNone
			st.asc = false
		}
		return
	}
	st.key = k
	st.asc = true
}

func (st studioSortState) arrow(k studioSortKey) string {
	if st.key != k {
		return ""
	}
	if st.asc {
		return " ↑"
	}
	return " ↓"
}

// studioTableCols 是给定舞台列表宽度下各列的精确宽度。
// 遵循原型 `@container stage` 断点，且无论舞台多窄都保证 `main >= 140`，标题永不被压成 0 宽。
type studioTableCols struct {
	total    float32
	padX     float32
	gap      float32
	idx      float32
	main     float32
	col3     float32
	col4     float32
	dur      float32
	ops      float32
	showCol3 bool
	showCol4 bool
}

// calcStudioTableCols 按列表可用宽度算各列宽。
// col3W / col4W 传 0 表示该页不需要那一列。
func calcStudioTableCols(w, col3W, col4W, opsW float32) studioTableCols {
	if w <= 0 {
		w = 880
	}
	if opsW <= 0 {
		opsW = 86
	}
	c := studioTableCols{
		total: w,
		padX:  10,
		gap:   8,
		idx:   32,
		col3:  col3W,
		col4:  col4W,
		dur:   50,
		ops:   opsW,
	}
	if w <= 560 {
		c.idx = 28
		c.dur = 46
	}

	const minMain float32 = 150
	calcMain := func(has3, has4 bool) float32 {
		cols := 4 // idx, main, dur, ops
		fixed := 2*c.padX + c.idx + c.dur + c.ops
		if has3 {
			cols++
			fixed += c.col3
		}
		if has4 {
			cols++
			fixed += c.col4
		}
		return w - fixed - float32(cols-1)*c.gap
	}

	want3 := col3W > 0
	want4 := col4W > 0

	// 优先在剩余宽度足够保留标题可读性（>=150px）时完整展示两列辅助信息；
	// 主舞台变窄时先收起第 4 列，再收起第 3 列，确保标题永不被挤成 0 宽。
	switch {
	case want3 && want4 && calcMain(true, true) >= minMain:
		c.showCol3, c.showCol4 = true, true
	case want3 && calcMain(true, false) >= minMain:
		c.showCol3, c.showCol4 = true, false
	case !want3 && want4 && calcMain(false, true) >= minMain:
		c.showCol3, c.showCol4 = false, true
	default:
		c.showCol3, c.showCol4 = false, false
	}

	c.main = calcMain(c.showCol3, c.showCol4)
	if c.main < 120 {
		c.main = 120
	}
	return c
}

type studioHeadOpts struct {
	col3Label string
	col4Label string
	sortable  bool
	sort      *studioSortState
	onSort    func(studioSortKey)
}

// studioTableHeader 画原型 `.track-table-head` 表头（支持标题 / 第4列 / 时长点击排序）。
func studioTableHeader(c *ui.Context, key string, cols studioTableCols, opts studioHeadOpts) {
	p := tok.Of(c.Theme())
	ui.Row(c).Key(key).Width(cols.total).Height(34).PaddingX(cols.padX).Gap(cols.gap).
		AlignItems(ui.Center).
		Draw(func(pp *ui.Painter, r ui.Rect) {
			pp.Fill(ui.Rect{X: r.X, Y: r.Y + r.H - 1, W: r.W, H: 1}, p.Line, 0)
		}).
		Children(func() {
			ui.Text(c, "#").FontSize(11.5).FontWeight(600).TextColor(p.Text3).
				Width(cols.idx).TextAlign(ui.Center).SingleLine()

			headerCell := func(cellKey, label string, w float32, end bool, sortK studioSortKey) {
				if opts.sortable && opts.sort != nil && sortK != studioSortNone {
					active := opts.sort.key == sortK
					txt := label + opts.sort.arrow(sortK)
					justify := ui.Start
					if end {
						justify = ui.End
					}
					b := ui.ButtonBase(c).Key(key + ":" + cellKey).Label("按" + label + "排序").
						Width(w).Height(24).Justify(justify).AlignItems(ui.Center).Shrink(0)
					fg := p.Text3
					if active || b.Hovered() {
						fg = p.Text
					}
					b.Children(func() {
						t := ui.Text(c, txt).FontSize(11.5).FontWeight(600).TextColor(fg).
							Width(w).SingleLine().Ellipsis("…")
						if end {
							t.TextAlign(ui.End)
						}
					})
					if b.Clicked() {
						opts.sort.toggle(sortK)
						if opts.onSort != nil {
							opts.onSort(sortK)
						}
					}
					return
				}
				t := ui.Text(c, label).FontSize(11.5).FontWeight(600).TextColor(p.Text3).
					Width(w).SingleLine().Ellipsis("…")
				if end {
					t.TextAlign(ui.End)
				}
			}

			headerCell("title", "标题", cols.main, false, studioSortTitle)
			if cols.showCol3 {
				headerCell("col3", opts.col3Label, cols.col3, false, studioSortNone)
			}
			if cols.showCol4 {
				headerCell("col4", opts.col4Label, cols.col4, false, studioSortCol4)
			}
			headerCell("dur", "时长", cols.dur, true, studioSortDuration)
			ui.Text(c, "操作").FontSize(11.5).FontWeight(600).TextColor(p.Text3).
				Width(cols.ops).TextAlign(ui.End).SingleLine()
		})
}

// studioRowData 是 `studioTrackRow` 的一行输入。
type studioRowData struct {
	Index     string
	Title     string
	Artist    string
	OwnerTip  string
	OwnerMid  int64
	OwnerActs list.Actions
	Duration  string

	// 第 2 行角标：音质、分 P（>1）、MV、本地格式、失效。
	Quality  string
	Parts    int
	HasMV    bool
	LocalFmt string
	Invalid  bool

	// 第 3 / 4 列：Col3Draw 非 nil 时优先自定义绘制（如历史记录进度条），否则画 Col3Text。
	Col3Text string
	Col3Draw func(c *ui.Context, w float32)
	Col4Text string

	Cover    pud.Cover
	Playing  bool
	Paused   bool
	Selected bool // 批量多选态选中
	Chosen   bool // 列表游标选中
	Multi    bool // 显示显式复选框
	Checked  bool
	Compact  bool
	Dim      bool

	// 操作区开关。
	Liked      bool
	ShowLike   bool
	ShowNext   bool
	ShowReveal bool
	ShowDelete bool // 本地删除文件（垃圾桶）
	Removable  bool // 稍后再看 / 历史记录移除
	Menu       func(m *ui.Menu)
	RowWire    func(row ui.Element) ui.Element
}

type studioRowEvents struct {
	Play    bool
	Check   bool
	Owner   bool
	Like    bool
	Next    bool
	Reveal  bool
	Delete  bool
	Remove  bool
	Hovered bool
}

// studioTrackRow 画一行声学工作台曲目（对齐原型 `.track-row`）。
func studioTrackRow(c *ui.Context, key string, d studioRowData, cols studioTableCols) (ev studioRowEvents) {
	p := tok.Of(c.Theme())
	h := studioRowH
	if d.Compact {
		h = studioRowCompactH
	}
	row := ui.Row(c).Key(key).Width(cols.total).Height(h).Radius(tok.R6).
		PaddingX(cols.padX).Gap(cols.gap).AlignItems(ui.Center)
	if d.RowWire != nil {
		row = d.RowWire(row)
	}
	hot := row.Hovered()
	ev.Hovered = hot

	switch {
	case d.Selected:
		row = row.Background(p.AccentSoft).Border(1, p.AccentBorder)
	case d.Playing:
		row = row.Background(p.ActiveBg).Border(1, p.Line)
	case d.Chosen && hot:
		row = row.Background(p.Hover.Over(c.Theme().Background))
	case d.Chosen:
		row = row.Background(c.Theme().Background)
	case hot:
		row = row.Background(p.Hover)
	}
	if !d.Chosen && !d.Playing && !d.Selected && hover.VisibleFlag().Load() {
		row = row.Transition(motion.Fade)
	}

	row.Children(func() {
		// 1. 序号 / 复选框 / 悬停播放键 / 跳动波形。
		ui.Box(c).Size(cols.idx, 30).AlignItems(ui.Center).Justify(ui.Center).Shrink(0).Children(func() {
			switch {
			case d.Multi:
				on := d.Checked
				if ui.Checkbox(c, &on, "").Label("选择 " + d.Title).Changed() {
					ev.Check = true
				}
			case hot && !d.Dim:
				b := ui.ButtonBase(c).Key(key+":play").Label("播放 "+d.Title).Size(28, 28).
					Radius(tok.Pill).AlignItems(ui.Center).Justify(ui.Center)
				b.Children(func() { ui.Icon(c, pud.Icon("play")).FontSize(14).TextColor(p.Text) })
				ev.Play = b.Clicked()
			case d.Playing:
				pud.EqBars(c, key+":eq", !d.Paused).Label(hover.PlayingLabel(d.Title))
			default:
				typo.Mono(ui.Text(c, d.Index)).FontSize(scale.Font(c, scale.Size12)).
					TextColor(p.Text3).SingleLine()
			}
		})

		// 2. 主列：封面 + 第 1 行标题 + 第 2 行角标与艺人/UP 主。
		ui.Row(c).Width(cols.main).Gap(space.Px10).AlignItems(ui.Center).Shrink(0).Children(func() {
			if !d.Compact {
				ui.Box(c).Size(studioCoverRow, studioCoverRow).Radius(tok.R6).Background(p.Surface2).
					Clip().Shrink(0).Children(func() {
					if d.Cover != nil {
						d.Cover(c, studioCoverRow, studioCoverRow, tok.R6)
					} else {
						ui.Icon(c, pud.Icon("disc")).FontSize(16).TextColor(p.Text3)
					}
				})
			}
			ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(space.Px2).Children(func() {
				titleCol := p.Text
				if d.Playing {
					titleCol = p.AccentText
				} else if d.Dim || d.Invalid {
					titleCol = p.Text2
				}
				ui.Text(c, d.Title).FontSize(scale.Font(c, scale.Size13)).FontWeight(600).
					TextColor(titleCol).SingleLine().Ellipsis("…")

				ui.Row(c).Gap(space.Px5).AlignItems(ui.Center).MinWidth(0).Children(func() {
					if d.Invalid {
						studioBadge(c, "已失效", studioBadgeMuted)
					}
					if d.Quality != "" {
						kind := studioBadgeMV
						if d.Quality == "Hi-Res" || d.Quality == "HI-RES" || d.Quality == "无损" {
							kind = studioBadgeHi
						}
						studioBadge(c, d.Quality, kind)
					}
					if d.Parts > 1 {
						studioBadge(c, strconv.Itoa(d.Parts)+"P", studioBadgeP)
					}
					if d.HasMV {
						studioBadge(c, "MV", studioBadgeMV)
					}
					if d.LocalFmt != "" {
						studioBadge(c, d.LocalFmt, studioBadgeLocal)
					}
					if d.Artist != "" {
						if d.OwnerTip != "" && d.OwnerMid > 0 && d.OwnerActs.OpenOwner != nil {
							list.OwnerName(c, d.Artist, d.Artist, d.OwnerTip, d.OwnerMid,
								scale.Font(c, scale.Size12), 1.35, p.Text3, d.OwnerActs)
						} else {
							ui.Text(c, d.Artist).FontSize(scale.Font(c, scale.Size12)).
								TextColor(p.Text3).SingleLine().Ellipsis("…").Shrink(1).MinWidth(0)
						}
					}
				})
			})
		})

		// 3. 第 3 列（可选）。
		if cols.showCol3 {
			if d.Col3Draw != nil {
				ui.Row(c).Width(cols.col3).AlignItems(ui.Center).Shrink(0).Children(func() {
					d.Col3Draw(c, cols.col3)
				})
			} else {
				txt := d.Col3Text
				if txt == "" {
					txt = "—"
				}
				ui.Text(c, txt).FontSize(scale.Font(c, scale.Size12)).TextColor(p.Text2).
					Width(cols.col3).SingleLine().Ellipsis("…").Shrink(0)
			}
		}

		// 4. 第 4 列（可选，等宽小字）。
		if cols.showCol4 {
			txt := d.Col4Text
			if txt == "" {
				txt = "—"
			}
			typo.Mono(ui.Text(c, txt)).FontSize(scale.Font(c, scale.Size12)).TextColor(p.Text3).
				Width(cols.col4).SingleLine().Ellipsis("…").Shrink(0)
		}

		// 5. 时长列（右对齐等宽）。
		dur := d.Duration
		if dur == "" {
			dur = "—"
		}
		typo.Mono(ui.Text(c, dur)).FontSize(scale.Font(c, scale.Size12)).TextColor(p.Text3).
			Width(cols.dur).TextAlign(ui.End).SingleLine().Shrink(0)

		// 6. 操作列（悬停、正在播放或已选中时高亮显示，平时保留透明占位防止行跳动）。
		showOps := hot || d.Playing || d.Selected || d.Liked
		ui.Row(c).Width(cols.ops).Justify(ui.End).AlignItems(ui.Center).Gap(space.Px2).Shrink(0).Children(func() {
			opBtn := func(subKey, ic, label string, col ui.Color, always bool) ui.Element {
				if !showOps && !always {
					ui.Box(c).Size(28, 28)
					return ui.Element{}
				}
				b := ui.ButtonBase(c).Key(key+":"+subKey).Label(label).Size(28, 28).
					Radius(tok.R6).AlignItems(ui.Center).Justify(ui.Center).Shrink(0)
				fg := p.Text2
				if col.A != 0 {
					fg = col
				}
				if b.Hovered() {
					b = b.Background(p.Hover)
					if col.A == 0 {
						fg = p.Text
					}
				}
				b.Children(func() { ui.Icon(c, pud.Icon(ic)).FontSize(14).TextColor(fg) })
				return b
			}

			if d.ShowLike {
				ic, col, lbl := "heart", ui.Color{}, "喜欢"
				if d.Liked {
					ic, col, lbl = "heart-on", p.Heart, "取消喜欢"
				}
				if b := opBtn("like", ic, lbl, col, d.Liked); b != (ui.Element{}) && b.Clicked() {
					ev.Like = true
				}
			}
			if d.ShowNext && !d.Dim {
				if b := opBtn("next", "queue", "下一首播放", ui.Color{}, false); b != (ui.Element{}) && b.Clicked() {
					ev.Next = true
				}
			}
			if d.ShowReveal {
				if b := opBtn("reveal", "folder", "在访达里显示", ui.Color{}, hot); b != (ui.Element{}) && b.Clicked() {
					ev.Reveal = true
				}
			}
			if d.ShowDelete {
				if b := opBtn("del", "trash", deleteRowLabel, ui.Color{}, hot); b != (ui.Element{}) && b.Clicked() {
					ev.Delete = true
				}
			}
			if d.Removable {
				if b := opBtn("rm", "x", "移除", ui.Color{}, false); b != (ui.Element{}) && b.Clicked() {
					ev.Remove = true
				}
			}
			if d.Menu != nil {
				if b := opBtn("more", "more", list.OperationLabel(d.Title), ui.Color{}, true); b != (ui.Element{}) {
					b.Menu(d.Menu)
				}
			}
		})
	})
	return ev
}

// ── 稍后再看 / 历史记录行画法与日期范围弹层 ──────────────────────────────────

// libraryRowSpec 是一页曲目行要定的几样。
type libraryRowSpec struct {
	key    string
	mode   libraryRowMode
	remove func(i int)
	byDay  bool
}

type libraryRowMode uint8

const (
	libraryRowLater libraryRowMode = iota
	libraryRowHistory
)

// libraryDone 报这一条稍后再看是不是已经看完（B 站给 -1 或看到了片尾）。
func libraryDone(m libraryRow) bool {
	return m.Progress < 0 || (m.Duration > 0 && m.Progress >= m.Duration)
}

// laterColText 是稍后再看的观看进度文字：已看完 / 看到 m:ss / 还没看。
func laterColText(_ *Shell, m libraryRow) string {
	switch {
	case libraryDone(m):
		return "已看完"
	case m.Progress > 0:
		return "看到 " + clockText(m.Progress)
	}
	return "还没看"
}

// historyColText 是历史记录的收听时刻：「HH:MM 播放」。
func historyColText(_ *Shell, m libraryRow) string {
	if m.ViewedAt.IsZero() {
		return ""
	}
	return m.ViewedAt.Format("15:04") + " 播放"
}

// dayLabel 是组头上的字：今天 / 昨天 / M 月 D 日。
func dayLabel(t, now time.Time) string {
	today := startOfDay(now)
	diff := int(today.Sub(startOfDay(t)).Hours()/24 + 0.5)
	switch {
	case diff <= 0:
		return "今天"
	case diff == 1:
		return "昨天"
	}
	return strconv.Itoa(int(t.Month())) + " 月 " + strconv.Itoa(t.Day()) + " 日"
}

// libraryStudioCols 返回历史记录或稍后再看当前列表宽下的列布局。
func libraryStudioCols(w float32, mode libraryRowMode) studioTableCols {
	if mode == libraryRowHistory {
		// 第 3 列：内联进度条（40）+ 进度读数（played / total），132px；第 4 列：收听时间 76px；操作列 68px。
		return calcStudioTableCols(w, 132, 76, 68)
	}
	// 稍后再看：第 3 列投稿日期（+ 已听完角标）124px；第 4 列加入时间 82px；操作列 68px。
	return calcStudioTableCols(w, 124, 82, 68)
}

// drawLibraryPudRow 画第 r 行（返回的元素由 `pagedRows.viewRow` 挂右键菜单）。
func (s *Shell) drawLibraryPudRow(c *ui.Context, r ui.ListRow, rows *pagedRows, sp libraryRowSpec) ui.Element {
	t := c.Theme()
	p := tok.Of(t)
	all := rows.Rows()
	i := r.Index
	m := all[i]
	w := rows.width
	if w <= 0 {
		w = 880
	}
	cols := libraryStudioCols(w, sp.mode)

	col := ui.Column(c).Key(sp.key + m.ID).AlignSelf(ui.Stretch)
	return col.Children(func() {
		index := i + 1
		if sp.byDay {
			first := i == 0 || !sameDay(all[i-1].ViewedAt, m.ViewedAt)
			if first {
				n := 0
				for j := i; j < len(all) && sameDay(all[j].ViewedAt, m.ViewedAt); j++ {
					n++
				}
				s.viewDayHead(c, dayLabel(m.ViewedAt, s.clock.Now()), n, i == 0)
			}
			index = 1
			for j := i - 1; j >= 0 && sameDay(all[j].ViewedAt, m.ViewedAt); j-- {
				index++
			}
		}

		idxStr := strconv.Itoa(index)
		if index < 10 {
			idxStr = "0" + idxStr
		}
		rd := studioRowData{
			Index:     idxStr,
			Title:     m.Title,
			Artist:    m.Owner,
			OwnerTip:  ownerTipForRow(rows, i, m),
			OwnerMid:  m.Item.ArtistMid,
			OwnerActs: rows.acts,
			Duration:  rows.durText.At(i, m.Duration, clockText),
			Playing:   rows.isPlaying(m),
			Compact:   rows.Layout() == list.ViewCompact,
			Chosen:    r.Selected(),
			Dim:       !m.CanPlay,
			ShowNext:  m.CanPlay,
			Removable: sp.remove != nil,
			Menu:      func(mn *ui.Menu) { rows.menu(mn, i) },
			Cover: func(c *ui.Context, cw, ch, radius float32) {
				imgcache.ViewTitledRadius(c, s.images, m.Cover, m.Title, cw, ch, radius)
			},
		}

		if sp.mode == libraryRowHistory {
			// 历史记录第 3 列：内联视觉进度条 + played / total 等宽读数。
			prog := m.Progress
			dur := m.Duration
			rd.Col3Draw = func(c *ui.Context, _ float32) {
				frac := float32(0)
				if prog < 0 {
					frac = 1
				} else if dur > 0 && prog > 0 {
					frac = min(float32(prog)/float32(dur), 1)
				}
				ui.Row(c).Gap(space.Px6).AlignItems(ui.Center).Children(func() {
					studioProgressBar(c, sp.key+"pb:"+m.ID, m.Title+" 播放进度", frac, p.Accent, 40)
					typo.Mono(ui.Text(c, progressText(prog, dur))).FontSize(11).
						TextColor(p.Text3).SingleLine()
				})
			}
			// 第 4 列：收听时间（当日内写「HH:MM 播放」，清晰且与既有口径对齐）。
			rd.Col4Text = historyColText(s, m)
		} else {
			// 稍后再看：双日期列（投稿日期 + 已听完角标 | 加入时间）。
			pub := dayText(m.PubTime)
			if pub == "" {
				pub = "—"
			}
			done := libraryDone(m)
			rd.Col3Draw = func(c *ui.Context, _ float32) {
				ui.Row(c).Gap(space.Px6).AlignItems(ui.Center).Children(func() {
					typo.Mono(ui.Text(c, pub)).FontSize(11.5).TextColor(p.Text2).SingleLine()
					if done {
						studioBadge(c, "已听完", studioBadgeMV)
					}
				})
			}
			rd.Col4Text = rows.dayText.At(i, m.ViewedAt, dayText)
		}

		track := ui.Column(c).AlignSelf(ui.Stretch)
		track = list.SelectedRow(track, t, r.Selected(), track.Hovered(), rows.keys.On() && list.Focused(c, &rows.state))
		var ev studioRowEvents
		track.Children(func() {
			ev = studioTrackRow(c, sp.key+"t:"+m.ID, rd, cols)
		})
		if ev.Hovered && rows.acts.PrefetchFavorite != nil {
			rows.acts.PrefetchFavorite(m.Item)
		}
		switch {
		case ev.Play:
			rows.playFrom(i)
		case ev.Next:
			rows.actions().PlayNext(i)
		case ev.Remove && sp.remove != nil:
			sp.remove(i)
		case ev.Owner && rows.acts.OpenOwner != nil && m.Item.ArtistMid > 0:
			rows.acts.OpenOwner(m.Item.ArtistMid, m.Owner)
		}
	})
}

// ownerTipForRow 是 UP 名那一枚的提示：**真接上了 `OpenOwner` 才有**。
func ownerTipForRow(rows *pagedRows, i int, m libraryRow) string {
	if rows.acts.OpenOwner == nil || m.Item.ArtistMid <= 0 {
		return ""
	}
	return rows.ownerTip.At(i, m.Owner, list.OwnerTipText)
}

// viewDayHead 是历史记录的按日组头（保留背景与字色隔离，防止第一首选中色漏到组头）。
func (s *Shell) viewDayHead(c *ui.Context, label string, n int, first bool) {
	t := c.Theme()
	p := tok.Of(t)
	topPad := float32(space.Px20)
	if first {
		topPad = space.Px12
	}
	ui.Row(c).FillWidth().AlignItems(ui.Baseline).Gap(space.Px10).
		Background(t.Background).TextColor(p.Text).
		Padding(topPad, space.Px10, space.Px6, space.Px10).Children(func() {
		typo.Display(ui.Text(c, label), scale.Font(c, scale.Size16)).FontWeight(700).TextColor(p.Text).SingleLine()
		typo.Mono(ui.Text(c, strconv.Itoa(n)+" 首")).FontSize(scale.Font(c, scale.Size12)).
			TextColor(p.Text3).SingleLine()
	})
}

// ─────────────────────────────────────────────────────────────────────────────
// 日期范围（原型 `range-pop`）
// ─────────────────────────────────────────────────────────────────────────────

// pudRanges 是预设，下标 4 是「不按日期筛」。
var pudRanges = []struct {
	label string
	days  int
}{{"今天", 0}, {"最近 7 天", 7}, {"最近 14 天", 14}, {"最近 30 天", 30}, {"不按日期筛", -1}}

// pudRangeState 是日期筛选弹层的状态（每页一份）。
type pudRangeState struct {
	open     bool
	sel      int // pudRanges 的下标；-1 = 自定义区间
	from, to string
	err      string
	label    string // 自定义区间的显示字
}

func newPudRangeState() pudRangeState { return pudRangeState{sel: len(pudRanges) - 1} }

// rangeLabel 是按钮上写的字。
func (st *pudRangeState) rangeLabel() string {
	if st.sel >= 0 && st.sel < len(pudRanges) {
		if st.sel == len(pudRanges)-1 {
			return "全部时间"
		}
		return pudRanges[st.sel].label
	}
	return st.label
}

// viewPudRange 画「日历 + 当前范围 + 下箭头」那枚小幽灵键和它的弹层；返回这一帧筛选条件变了没。
func (s *Shell) viewPudRange(c *ui.Context, key string, st *pudRangeState, f *dateFilter, now time.Time) (changed bool) {
	b := pud.DropButton(c, key, st.rangeLabel(), "calendar")
	if b.Clicked() {
		st.open = !st.open
	}
	ui.Popover(c, b, &st.open, func() {
		pud.PopPanel(c, key+":pop").MinWidth(300).Children(func() {
			pud.PopHeading(c, "按日期筛")
			for i, rg := range pudRanges {
				if pud.PopOpt(c, key+":o"+strconv.Itoa(i), rg.label, "", st.sel == i).Clicked() {
					st.sel, st.err, st.open = i, "", false
					if rg.days < 0 {
						f.setPreset(presetAll, now)
					} else {
						f.setRange(startOfDay(now.AddDate(0, 0, -rg.days)), endOfDay(now), true)
					}
					changed = true
				}
			}
			pud.PopSep(c)
			ui.Row(c).Gap(space.Px8).Padding(space.Px4, space.Px10, space.Px8, space.Px10).Children(func() {
				for _, fld := range []struct {
					name string
					v    *string
				}{{"开始", &st.from}, {"结束", &st.to}} {
					ui.Column(c).Grow(1).Gap(space.Px4).Children(func() {
						ui.Text(c, fld.name).FontSize(scale.Font(c, scale.Size12)).TextColor(tok.Of(c.Theme()).Text3)
						ui.TextInput(c, fld.v).Label(fld.name + "日期").Placeholder("YYYY-MM-DD")
					})
				}
			})
			if st.err != "" {
				ui.Text(c, st.err).FontSize(scale.Font(c, scale.Size12)).TextColor(tok.Of(c.Theme()).Err).
					Padding(space.None, space.Px10).Margin(space.None, space.None, space.Px8, space.None)
			}
			ui.Row(c).FillWidth().Justify(ui.End).Padding(space.None, space.Px10, space.Px8, space.Px10).Children(func() {
				if pud.Button(c, key+":apply", pud.Primary, pud.Sm, "应用", "").Clicked() {
					from, e1 := time.ParseInLocation("2006-01-02", strings.TrimSpace(st.from), now.Location())
					to, e2 := time.ParseInLocation("2006-01-02", strings.TrimSpace(st.to), now.Location())
					switch {
					case e1 != nil || e2 != nil:
						st.err = "请选好开始和结束日期"
					case from.After(to):
						st.err = "开始日期不能晚于结束日期"
					default:
						st.err, st.open, st.sel = "", false, -1
						st.label = from.Format("01/02") + " – " + to.Format("01/02")
						f.setRange(startOfDay(from), endOfDay(to), true)
						changed = true
					}
				}
			})
		})
	})
	return changed
}
