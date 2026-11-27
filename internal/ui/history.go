// 历史记录：Biu 的 `/history`（`biu/src/pages/history/`）。
//
// 和「稍后再看」是同一副骨架（关键词框 + 日期范围 + 会自己翻页的列表），共享的部
// 分在 `librarypage.go` 和 `library_rows.go`。这一页多出来的是**那一列播放进度**——
// PLAN.md 的 P-04 点名要的就是它。
//
// # 那一列抄上游 `pages/history/item.tsx`
//
//	formatProgress(看过多少, 总时长) = formatDuration(看过多少) + " / " + formatDuration(总时长)
//
// **非有这一列不可**：没有它用户看到的是一列标题，得自己回想看过多少。「听了一半」
// 这个状态在界面上完全看不出来，于是每一首都得从头听或者拖进度条试一遍。
//
// 另外两处：页头右上角是「开关 + 「记录播放历史」文案 + 清空键」三样（上游
// `src/pages/history/index.tsx:258-275`），我们摆的是**前两样**：文案照抄上游
// 原文（票 #296），**清空键不摆**——那是 2026-10-24 拍板的取舍（上游有是上游的
// 选择，不是我们漏了），而要摆它得先接一整条链：B 站那个清空历史的
// `/x/v2/history/clear` 在 `internal/service/bili/history.go` 里**只有一句路径
// 常量，没有方法调它**（接好的只有 `HistoryDelete`），app 层也没有对应的方法。
//
// ⚠️ **别把理由记成「我们没有共用的确认弹窗」**：那份弹窗**已经有了**
// （`internal/ui/confirmmodal.go`，643cb3f / #176 / #204，2026-10-22），收藏夹
// 批量删、本地音乐删文件/删目录、下载记录删/清空、清除已看完用的都是它。
// 缺的是**接口**，不是弹窗。
//
// 那个开关改的是设置里已有的 `reportPlayHistory`（`app.Settings`），摆在页面上
// 用户就不用去设置页里找。
//
// 🔴 本文件里的 view **不许**调 `c.SetTheme`（铁律二，见 theme.go）。
package ui

import (
	"context"
	"strings"
	"time"

	"github.com/ShellMonster/PudMusic/internal/app"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/hover"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/ink"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/leading"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/list"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/pud"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/scale"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/space"
	"github.com/egoist/mygo/ui"
)

// historyPath 是历史记录那条路由，和 routes 表里登记的是同一个字符串。
const historyPath = "/history"

// reportHistoryLabel 是页头右侧那一句说明的字。
//
// ⚠️ **上游原文照抄**（票 #296），一个字都不改——上游那一行就是这句
// （`src/pages/history/index.tsx:258-275`）。
//
// 它有**两个**用处，所以只有一个常量：开关的无障碍名字（`Label`，给读屏和测试器
// 找它用的，**屏幕上不画**）和那一句**看得见**的字。
const reportHistoryLabel = "记录播放历史"

// 历史记录那一行的列宽。播放进度要放得下「12:34 / 45:00」，观看时间要放得下
// 「2026-10-16 21:04」——都是定死的，不然上下两行的这两列会左右跳。
const (
	colProgress = 132
	colViewedAt = 140
)

// progressText 是「看过多少 / 总共多长」。
//
// ⚠️ **「看过多少」没有时长也要写出来，零秒写「0:00」**：上游的 formatProgress 是
// `formatDuration(prog > 0 ? prog : 0) + " / " + …`，也就是零秒写「0:00」而不是留
// 空。只写总时长的话，一行「刚点开就退出的」和一行「看完了」在屏幕上长得一模一样——
// 而这一列存在的全部理由就是让人一眼看出这两者的区别（计划书的 P-04）。
//
// 没有总时长（直播、专栏那几类 B 站不给 duration）时只写看过多少：「12:34 / 0:00」
// 在屏幕上读起来像坏了，「12:34」是对的。
func progressText(progress, total time.Duration) string {
	played := playedText(progress)
	if d := clockText(total); d != "" {
		return played + " / " + d
	}
	return played
}

// playedText 是「看过多少」那一半，**零秒写「0:00」**。
//
// 为什么不用 `clockText`：那个是给「总时长」用的，零值返回空串表示**不知道多长**
// （B 站不给 duration）；而「看过多少」永远知道——没有就是 0 秒，写空串会让那一行
// 少一半信息。
func playedText(d time.Duration) string {
	if d < 0 {
		d = 0
	}
	if d == 0 {
		return "0:00"
	}
	return clockText(d)
}

// viewedAtText 是观看时间那一列的字（上游的 "YYYY-MM-DD HH:mm"）。**精确到分**：
// 一屏几十行，秒在那儿没有任何用处，只会让字变宽。
func viewedAtText(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.Format("2006-01-02 15:04")
}

// fetchHistory 是历史记录那一页的拉页器。跑在后台 goroutine 里（见
// pagedRows.fetchOne），所以它**只认传进来的 `q`**，不回去读界面状态——理由和
// `fetchLater` 里那段一模一样。
func (s *Shell) fetchHistory(ctx context.Context, page, _ int, q libraryQuery) ([]libraryRow, bool, error) {
	items, more, err := s.app.LibraryOf().History(ctx, page, app.LibraryQuery{
		Keyword: q.keyword, From: q.from, To: q.to,
	})
	if err != nil {
		return nil, false, err
	}
	rows := make([]libraryRow, 0, len(items))
	for _, it := range items {
		rows = append(rows, historyRowOf(it))
	}
	return rows, more, nil
}

// historyRowOf 把一行业务状态变成这一页的一行。
func historyRowOf(it app.LibraryItem) libraryRow {
	return libraryRow{
		Music: list.Music{
			ID:       it.ID,
			Title:    it.Title,
			Cover:    it.Cover,
			Owner:    it.Owner,
			Duration: it.Duration,
			// ⚠️ **没有 View**：历史记录那个接口不给播放量（`app.LibraryItem.View`
			// 的注释写着「只有稍后再看有」）。所以网格卡片封面底部那一条渐变上
			// **左半边不画**——而这不是「忘了填」，是这个接口没有。
			Item: it.Item,
		},
		Progress:   it.Progress,
		ViewedAt:   it.ViewedAt,
		CanPlay:    it.CanPlay,
		CannotPlay: it.CannotPlay,
	}
}

// viewHistory 是历史记录这一页。
func (s *Shell) viewHistory(c *ui.Context, _ *ui.Route) {
	// 🔴 铁律二：页面 view 的头一件正事就是装主题。
	s.applyFrameTheme(c)

	// 没挂上客户端就说清，而不是发一个注定失败的请求（见 viewLibraryMissing）。
	if !s.app.LibraryOf().Mounted() {
		s.viewLibraryMissing(c, "page:"+historyPath, "历史记录")
		return
	}

	// 🔴 **没登录就说清，而且一个请求都不发**（票 #138）。理由同 later.go 那一处。
	if lookup(historyPath).RequiresLogin && !s.app.LoggedIn() {
		s.viewNeedsLogin(c, "page:"+historyPath, historyNotLoggedIn)
		return
	}

	p := &s.historyPage
	now := s.clock.Now()
	st := s.app.SettingsSnapshot()

	s.studioPage(c, "page:"+historyPath, func(_, _, listW float32) {
		rows := p.rows.Rows()
		studioPageHeader(c, "history:head", "最近播放", "同步 B 站播放进度，一眼分辨“已听完”与“听了一半”", func() {
			s.viewReportHistory(c, st.ReportPlayHistory, s.app.SettingsReadOnly())
			if pud.ButtonDisabled(c, "history:play-all", pud.Primary, pud.Sm, "全部续播", "play", len(rows) == 0).Clicked() {
				p.rows.playFrom(0)
			}
		})

		// 工具条：歌名/UP 搜索 + 日期范围。换查询要在画列表之前。
		changed := false
		ui.Row(c).Key("history:toolbar").FillWidth().Wrap().AlignItems(ui.Center).
			Justify(ui.SpaceBetween).Gap(space.Px10).Margin(space.None, space.None, space.Px10, space.None).Children(func() {
			ui.Row(c).AlignItems(ui.Center).Gap(space.Px8).Wrap().Children(func() {
				changed = s.viewPudRange(c, "history:range", &p.rng, p.dates, now)
			})
			in := studioInlineSearch(c, "history:q", &p.draft, keywordBoxLabel, 220)
			p.submitted = in.Submitted()
		})
		if changed || p.keywordChanged(now, p.submitted) {
			p.apply()
		}

		if !p.rows.isGrid() {
			w := p.rows.width
			if w <= 0 {
				w = listW
			}
			studioTableHeader(c, historyHeaderKey, libraryStudioCols(w, libraryRowHistory), studioHeadOpts{
				col3Label: "上次进度",
				col4Label: "收听时间",
			})
		}
		p.rows.View(c)
	})
}

// syncHistory 是「历史记录」这一页每帧的副作用。
//
// ⚠️ **换查询（关键词 / 日期范围）不在这里**，理由见 `syncLater` 那一段。
func (s *Shell) syncHistory(c *ui.Context) {
	s.syncLibraryPage(historyPath, &s.historyPage, c)
}

// viewReportHistory 是页头右侧那一个「开关 + 文案」，改的是**盘上已经有的键**
// （`app.Settings.ReportPlayHistory`）。至于「改了之后真的少记一条历史吗」——那是
// 播放器上报那一票的活儿；那一票没做之前它只是一个开关，摆在页面上比藏在设置里
// 好找。
//
// # 那句文案是给人看的（票 #296）
//
// 上游那一行是三样：开关 + 「记录播放历史」+ 一枚清空键。我们摆**前两样**：
// 文案照抄上游原文，**清空键不摆**（那是 2026-10-24 拍板的取舍：要摆它得先把
// `/x/v2/history/clear` 那条接口链接上——见文件头那一段）。
//
// ⚠️ **顺序和上游一样：开关在左，文案在右**（上游 `src/pages/history/index.tsx:258-275`
// 是 `Switch` 后面跟着那句话）。这一条不只是好看：它还决定无头 Tester 的
// `Find("记录播放历史")` 先找到哪一个——先找到开关，于是点它就是拨开关。
func (s *Shell) viewReportHistory(c *ui.Context, on, ro bool) {
	t := c.Theme()
	ui.Row(c).Gap(space.Px10).AlignItems(ui.Center).Children(func() {
		// ⚠️ 这里**不能** .Key()：Switch 的旋钮有动画，动画状态记在控件节点上，
		// 每帧换一个新节点等于动画每帧从头开始（见 settings_page.go 的 pickAutoStart）。
		sw := ui.Switch(c, &on).Label(reportHistoryLabel).Disabled(ro)
		// 14 字（上游 `text-sm`），颜色是正文色——上游那句话就是默认的前景色。
		ui.Text(c, reportHistoryLabel).FontSize(scale.Font(c, scale.Size14)).TextColor(t.Text)
		// 🔴 **按下去要真的写设置**。`on` 是这一帧的局部变量：框架只把用户拨的那一下
		// 写进它，下一帧 view 又从设置里读一遍填回来。只绑定不写，用户按了开关弹回去，
		// 而界面上看不出任何异样——这是「按了没反应」里最难查的一种。
		//
		// 写不出去（没挂设置、只读）走 `applySetting` 那一句提示，和设置页同一套。
		if !sw.Changed() {
			return
		}
		s.applySetting("记录播放历史", func(cur *app.Settings) { cur.ReportPlayHistory = on })
	})
}

// drawHistoryRow 画第 r 行。行首和稍后再看共用（`libraryRowHead`），右边那两列
// 不同：播放进度 / 观看时间。
func (s *Shell) drawHistoryRow(c *ui.Context, r ui.ListRow) ui.Element {
	return s.drawLibraryPudRow(c, r, s.historyPage.rows, libraryRowSpec{
		key:   "history-row:",
		mode:  libraryRowHistory,
		byDay: true,
		remove: func(i int) {
			s.historyPage.rows.Remove(i, s.app.LibraryOf().RemoveHistory)
		},
	})
}

// drawHistoryCell 画网格那一档的**一格**（设置里的「数据显示样式」选了「网格」时）。
//
// 结构和 `drawLaterCell` 同一个形状，差的是下面那两行：历史记录没有播放量，
// 有的是「看过多少 / 多久」和观看时间（理由见 `drawLaterCell` 的注释：右边那几列
// 挪到歌名下面，不是丢掉）。
func (s *Shell) drawHistoryCell(c *ui.Context, i int, cell float32, selected bool) ui.Element {
	t := c.Theme()
	rows := s.historyPage.rows
	m, ok := rows.Row(i)
	if !ok {
		return ui.Box(c).Grow(1)
	}
	playing := rows.isPlaying(m)
	// ⚠️ **选中不再改这一格的颜色**（票 #197）：原来选中的那一格铺一整块实心主色底
	// （和列表选中行是同一套，`ui/table.go` 的 node.Selected），而拍板的是「点一行
	// 不再整行刷绿」——上游压根没有这一层。所以选中的那一格和没选中的格子长得
	// **一个像素都不差**。
	//
	// 剩下的唯一一档主色是「正在放」那一格：它跟着声音走，不跟着光标走。
	titleColor, metaColor := t.Text, t.TextMuted
	if playing {
		// 主色当**字**：浅色下换成与底色 ≥4.5:1 的变体（理由见 `widgets/ink`）。
		titleColor = ink.AccentOn(t)
	}

	box := ui.Column(c).Key("history-cell:" + m.ID).Radius(t.Radius).
		AlignSelf(ui.Stretch).Grow(1)
	// ⚠️ **hover 要在 Children 之前问**（同 `widgets/list/grid.go` 里那一处）。
	onCell := box.Hovered()

	return box.Children(func() {
		// 格子右上角那枚「⋯」。点开的是**这一格的菜单**，和右键同一份
		//（理由见 `drawLaterCell` 里那一处）。
		// ⚠️ **无障碍名字是记好的那一份**（`rows.opText`）：理由同上面那一处。
		list.OperationCorner(c, rows.opText.At(i, m.Title, list.OperationLabel), rows.cellMenu(i))

		// 封面 + 它上面那圈 hover 反馈：右下角一个 40 的主色圆播放钮，封面底部一条
		// black/90 的渐变。**左边那一半空着**：历史记录的接口不给播放量（见
		// `libraryRow.View` 的注释），画一列空白比不画更难看。
		hover.CardCover(c, s.images, m.Cover, cell, laterCellCoverH, onCell,
			"",
			rows.durText.At(i, m.Duration, clockText),
			m.Title, func() { rows.playFrom(i) })

		ui.Column(c).Grow(1).AlignItems(ui.Start).Gap(space.Px4).PaddingY(cardGapForCell).Children(func() {
			// 歌名 16 / UP 名 14：和 `widgets/list` 的网格卡同一档
			// （DESIGN.md「网格：歌名 16、UP 14」）。
			ui.Text(c, m.Title).FontSize(scale.Font(c, scale.Size16)).LineHeight(leading.Title).
				TextColor(titleColor).MaxLines(titleLines).Ellipsis("…")
			ui.Row(c).Gap(space.Px6).AlignItems(ui.Center).Children(func() {
				if m.Owner != "" {
					// ⚠ **点它进他的空间**（票 #360）：和列表里那一枚是同一件事
					// （`list.OwnerName`）——有编号时可点，没有时照旧是普通字。
					list.OwnerName(c, m.Owner, m.Owner,
						rows.ownerTip.At(i, m.Owner, list.OwnerTipText),
						m.Item.ArtistMid, scale.Font(c, scale.Size14), leading.Owner,
						metaColor, rows.acts).Grow(1)
				}
				if playing {
					viewPlayingMark(c, t, m.Title)
					return
				}
				// ⚠️ **时长是记好的那一份**（`rows.durText`）：现算的话每帧每格一次
				// 字符串格式化（票 #339）。
				//
				// ⚠️ **和封面浮层上那一份共用同一个 memo**：理由同 `later.go` 的
				// `drawLaterCell` 里那一处——同一个 memo 只盖住了一半。
				ui.Text(c, rows.durText.At(i, m.Duration, clockText)).FontSize(scale.Font(c, scale.Size12)).
					TextColor(metaColor).MaxLines(1)
			})
			ui.Row(c).Gap(space.Px6).FontSize(scale.Font(c, scale.Size11)).Children(func() {
				ui.Text(c, progressText(m.Progress, m.Duration)).Grow(1).
					TextColor(metaColor).MaxLines(1)
				ui.Text(c, viewedAtText(m.ViewedAt)).TextColor(metaColor).MaxLines(1)
			})
		})
	})
}

// historyMenu 是这一行的右键菜单，抄上游 `history/menu.tsx` 的顺序：能放的那几项在
// 前，在 B 站打开，然后是**这一页自己的**删除。
//
// ⚠️ 「收藏 / 下载音频」排在**删除之前**，而不是像上游那样排在最后——删掉一条
// 播放记录之后想把它收藏回来是办得到的（收藏夹里那份还在），而把收藏夹里的东西
// 删了就没了。顺序摆在这里是因为它们属于「这一行是什么」，不属于「这一页怎么改」。
//
// ⚠️ **菜单本体在 `Shell.libraryMenuItems`**（两页共用一份，见那里的注释）：这里
// 只说这一页是「历史记录」——最后那一项因此是「删除」。
func (s *Shell) historyMenu(m *ui.Menu, i int) {
	s.libraryMenuItems(m, s.historyPage.rows, i, libraryHistory)
}

// rowNumber 是那一行前面的序号。Biu 是 1 起的（`#` 列）。
func rowNumber(i int) string { return strings.TrimSpace(itoa(i + 1)) }

// itoa 是不引 strconv 的那一小段。序号每一帧每一行都要算一次，一个字符串
// 拼接比一次类型转换便宜——这一列在几千行的列表上每帧都跑。
func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b [20]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	return string(b[i:])
}
