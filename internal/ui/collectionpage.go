// 歌单内容页：`/collection/{id}`（收藏夹 / 合集 / 系列同一页）。
//
// 声学工作台改版（Wave 3B）：
//   - 顶部紧凑 Hero 头图（156×156 圆角封面、Eyebrow、粗体无衬线标题、等宽元信息、主次动作键）
//   - 工具条（服务端排序下拉 + 歌单内联筛选）
//   - 响应式专业曲目表格（点击列头排序、自动按主舞台剩余宽收起次要列绝不把标题压成 0 宽、
//     第 1 行标题、第 2 行音质/多P/MV角标 + UP 主、Cmd/Ctrl + Shift 直接多选、浮动胶囊批量条）
//
// 🔴 铁律四：行身份始终是 `mediaKey(m)`（`bili:<id>:<type>`），绝不用序号。
package ui

import (
	"cmp"
	"context"
	"log"
	"runtime/debug"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/ShellMonster/PudMusic/internal/app"
	"github.com/ShellMonster/PudMusic/internal/notice"
	"github.com/ShellMonster/PudMusic/internal/service/bili"
	"github.com/ShellMonster/PudMusic/internal/ui/guard"
	"github.com/ShellMonster/PudMusic/internal/ui/rowkey"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/flat"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/imgcache"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/leading"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/list"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/pud"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/scale"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/skeleton"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/space"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/tok"
	"github.com/egoist/mygo/ui"
)

const collectionMatch = "/collection/{id}"
const collectionPathPrefix = "/collection/"
const collectionTypeQuery = "type"

type confirmKind uint8

const (
	confirmNone confirmKind = iota
	confirmDelete
	confirmDownload
	confirmClearInvalid
	confirmDeleteFolder
	confirmForgetFolder
)

type confirmRequest struct {
	kind  confirmKind
	open  bool
	count int
	only  bool
	name  string
}

type collectionMenuItem = favMenuAction

// mediaKey 是这个页面上一行歌的稳定唯一身份（铁律四）。
func mediaKey(m bili.Media) string {
	return "bili:" + strconv.FormatInt(m.ID, 10) + ":" + strconv.Itoa(m.Type)
}

type mediaIndex struct {
	mu sync.RWMutex
	m  map[string]bili.Media
}

func (x *mediaIndex) put(key string, m bili.Media) {
	x.mu.Lock()
	if x.m == nil {
		x.m = map[string]bili.Media{}
	}
	x.m[key] = m
	x.mu.Unlock()
}

func (x *mediaIndex) get(key string) (bili.Media, bool) {
	x.mu.RLock()
	defer x.mu.RUnlock()
	m, ok := x.m[key]
	return m, ok
}

func (x *mediaIndex) reset() {
	x.mu.Lock()
	x.m = nil
	x.mu.Unlock()
}

// ── 歌单分页与声学工作台表格列表 ─────────────────────────────────────────────

type (
	collectionLeadKey   struct{}
	collectionFooterKey struct{}
)

// collectionList 封装歌单分页引擎、底层 `list.SwitchView`（兼容网格模式与既有只读测试）
// 以及列表/紧凑模式下的声学工作台响应式虚拟表格。
type collectionList struct {
	s      *Shell
	page   *collectionPage
	acts   list.Actions
	surf   *list.SwitchView
	pager  *list.Pager[list.Music, struct{}]
	keep   func(list.Music) bool
	empty  func(c *ui.Context)
	drawFn func(c *ui.Context)

	// 界面线程状态
	items    []list.Music
	hidden   int
	duration time.Duration
	rev      int
	shownRev int
	lead     *list.Lead
	layout   list.View
	insetX   float32

	// 声学工作台列表态虚拟滚动状态
	state   ui.ListState
	scroll  ui.ScrollState
	sel     int
	keys    list.KeyboardMode
	rowKeys rowkey.Memo[string, any]
	durText rowkey.Memo[time.Duration, string]
	cntText rowkey.Memo[int64, string]
	ownTip  rowkey.Memo[string, string]
	width   float32
}

func newCollectionListEngine(s *Shell, p *collectionPage, acts list.Actions,
	fetch list.Fetcher, keep func(list.Music) bool) *collectionList {
	cl := &collectionList{
		s:      s,
		page:   p,
		acts:   acts,
		surf:   list.NewSwitchView(s.images, acts),
		keep:   keep,
		sel:    -1,
		layout: list.ViewList,
	}
	cl.keys.SetUpAtTop(acts.FocusOut)
	cl.pager = list.NewPager[list.Music, struct{}](
		func(ctx context.Context, pageNo, _ int, _ struct{}) (list.PagerPage[list.Music], error) {
			pg, err := fetch(ctx, pageNo)
			return list.PagerPage[list.Music]{Items: pg.Songs, HasMore: pg.HasMore}, err
		},
		func(m list.Music) string { return m.ID },
		func() struct{} { return struct{}{} },
	)
	cl.pager.SetApply(func(pg list.PagerPage[list.Music]) int {
		for _, m := range pg.Items {
			cl.duration += m.Duration
			if cl.keep != nil && !cl.keep(m) {
				cl.hidden++
				continue
			}
			cl.items = append(cl.items, m)
		}
		cl.rev++
		cl.syncSurf()
		return len(pg.Items)
	})
	cl.pager.SetFailureHandler(func(page int, _ list.PagerTrigger, err error) {
		if cl.acts.Notify != nil {
			cl.acts.Notify("第 "+strconv.Itoa(page)+" 页加载失败："+bili.Friendly(err), notice.Danger)
		}
	})
	cl.drawFn = guard.Wrap(cl.view, cl.onPanic)
	return cl
}

func (cl *collectionList) onPanic(rec any) {
	log.Printf("pudmusic: 歌单列表画崩了：%v\n%s", rec, debug.Stack())
	cl.pager.Invalidate()
}

func (cl *collectionList) syncSurf() {
	if cl.rev != cl.shownRev {
		cl.surf.SetSongs(cl.items)
		cl.shownRev = cl.rev
	}
}

func (cl *collectionList) List() *list.List                { return cl.surf.List() }
func (cl *collectionList) SetSelection(sel list.Selection) { cl.surf.SetSelection(sel) }
func (cl *collectionList) SetEmptyView(fn func(*ui.Context)) {
	cl.empty = fn
	cl.surf.SetEmptyView(fn)
}
func (cl *collectionList) SetColumns(cols list.Columns) { cl.surf.SetColumns(cols) }
func (cl *collectionList) SetView(v list.View) {
	cl.layout = v
	cl.surf.SetView(v)
}
func (cl *collectionList) Layout() list.View              { return cl.layout }
func (cl *collectionList) SetAlbumMode(m pud.AlbumMode)   { cl.surf.List().SetAlbumMode(m) }
func (cl *collectionList) SetInsetX(x float32)            { cl.insetX = x; cl.surf.SetInsetX(x) }
func (cl *collectionList) SetLead(l *list.Lead)           { cl.lead = l; cl.surf.SetLead(l) }
func (cl *collectionList) Header(c *ui.Context, k string) { cl.surf.Header(c, k) }

func (cl *collectionList) Paged() list.Paged {
	st := cl.pager.Status()
	return list.Paged{
		Page:     st.Page,
		Loaded:   len(cl.items),
		Hidden:   cl.hidden,
		Duration: cl.duration,
		HasMore:  st.HasMore,
		Loading:  st.Loading,
		Err:      st.Err,
	}
}

func (cl *collectionList) First() (list.Music, bool) {
	if len(cl.items) == 0 {
		return list.Music{}, false
	}
	return cl.items[0], true
}

func (cl *collectionList) Selected() (list.Music, bool) {
	if cl.layout == list.ViewCard {
		return cl.surf.Selected()
	}
	shown := cl.visibleItems()
	if cl.sel < 0 || cl.sel >= len(shown) {
		return list.Music{}, false
	}
	return shown[cl.sel], true
}

func (cl *collectionList) SelectFirst() {
	if cl.layout == list.ViewCard {
		cl.surf.SelectFirst()
		return
	}
	if len(cl.items) > 0 {
		cl.sel = 0
	}
}

func (cl *collectionList) ScrollOffset() float32 {
	if cl.layout == list.ViewCard {
		return cl.surf.ScrollOffset()
	}
	return cl.scroll.Y
}

func (cl *collectionList) ScrollTop() {
	cl.scroll.Y = 0
	cl.state.ScrollTo(0, ui.Start)
	cl.surf.SetScroll(&cl.scroll)
}

func (cl *collectionList) Reload() {
	cl.pager.Reset()
	cl.items = nil
	cl.hidden = 0
	cl.duration = 0
	cl.sel = -1
	cl.rev++
	cl.syncSurf()
	cl.ScrollTop()
	cl.pager.Reload()
}

func (cl *collectionList) Sync(c *ui.Context) {
	cl.pager.Sync(c.Services())
	cl.syncSurf()
}

func (cl *collectionList) TakeFocus() {
	if cl.layout == list.ViewCard {
		cl.surf.TakeFocus()
		return
	}
	if len(cl.items) > 0 {
		cl.sel = 0
	}
	cl.state.Handle.Focus()
}

func (cl *collectionList) View(c *ui.Context) {
	if cl.acts.Focus != nil {
		cl.acts.Focus(cl)
	}
	cl.drawFn(c)
}

// visibleItems 返回经当前列头本地排序后的可见曲目（无本地排序时零分配原样返回）。
func (cl *collectionList) visibleItems() []list.Music {
	st := cl.page.tableSort
	if st.key == studioSortNone || len(cl.items) <= 1 {
		return cl.items
	}
	out := make([]list.Music, len(cl.items))
	copy(out, cl.items)
	slices.SortStableFunc(out, func(a, b list.Music) int {
		var d int
		switch st.key {
		case studioSortTitle:
			d = strings.Compare(strings.ToLower(a.Title), strings.ToLower(b.Title))
		case studioSortCol4:
			d = cmp.Compare(a.PubTime.UnixNano(), b.PubTime.UnixNano())
		case studioSortDuration:
			d = cmp.Compare(a.Duration, b.Duration)
		}
		if !st.asc {
			return -d
		}
		return d
	})
	return out
}

func (cl *collectionList) view(c *ui.Context) {
	cl.Sync(c)

	// 网格卡片模式沿用既有 SwitchView 网格。
	if cl.layout == list.ViewCard {
		cl.surf.SetScroll(&cl.scroll)
		cl.surf.View(c)
		cl.afterFrame(true)
		return
	}

	pg := cl.Paged()
	shown := cl.visibleItems()
	hasLead := cl.lead != nil
	leadOff := 0
	if hasLead {
		leadOff = 1
	}
	hasFooter := (len(shown) > 0 && (pg.HasMore || pg.Err != nil)) || (len(shown) == 0 && (pg.Loading || pg.Err != nil))
	totalRows := leadOff + len(shown)
	if hasFooter {
		totalRows++
	}

	// 🔴 铁律四：行身份是 `mediaKey`（m.ID），不是序号。
	cl.state.Key = func(row int) any {
		if hasLead && row == 0 {
			return collectionLeadKey{}
		}
		idx := row - leadOff
		if idx >= 0 && idx < len(shown) {
			return cl.rowKeys.At(idx, shown[idx].ID, func(id string) any { return id })
		}
		return collectionFooterKey{}
	}

	// ui.List 的选中行索引包含 Lead 偏移，双向换算到曲目下标。
	listSel := -1
	if cl.sel >= 0 && cl.sel < len(shown) {
		listSel = cl.sel + leadOff
	}
	cl.state.Selected = &listSel

	w := cl.width
	if w <= 0 {
		w = max(cl.s.stageContentWidth(c)-2*cl.insetX, 320)
	}
	cols := calcStudioTableCols(w, 128, 100, 96)

	el := ui.List(c, &cl.state, totalRows).
		Grow(1).FillWidth().
		FocusRing(cl.sel < 0).
		HandleInput(func(ev ui.InputEvent) bool {
			cl.keys.Input(ev)
			if ev.Kind == ui.InputKeyDown && ev.Key == ui.KeyC && ev.Mods == ui.Cmd && cl.acts.Copy != nil {
				if m, ok := cl.Selected(); ok {
					cl.acts.Copy(m.Title)
					return true
				}
			}
			return false
		}).
		Rows(func(r ui.ListRow) {
			if hasLead && r.Index == 0 {
				ui.Column(c).Key("collection:lead-wrap").FillWidth().AlignItems(ui.Stretch).
					Background(c.Theme().Background).Children(func() {
					leadBox := ui.Column(c).Key("collection:lead").Label(cl.lead.Label).FillWidth().AlignItems(ui.Stretch).
						HandleInput(func(ev ui.InputEvent) bool {
							if ev.Kind == ui.InputPointerDown && ev.Button == 0 {
								if ev.Clicks >= 2 && cl.lead.OnDoubleClick != nil {
									cl.lead.OnDoubleClick()
									return true
								}
								if cl.lead.OnClick != nil {
									cl.lead.OnClick()
								}
							}
							return false
						})
					leadBox.Children(func() {
						cl.lead.Draw(c)
					})
					// 列头放在 leadBox 之外：连点两次列头切换升降序时不会误触发页头双击播歌。
					ui.Column(c).FillWidth().PaddingX(cl.insetX).Margin(space.Px6, space.None, space.Px2, space.None).Children(func() {
						studioTableHeader(c, "collection:header", cols, studioHeadOpts{
							col3Label: "播放 / 来源",
							col4Label: collectionTimeTitle(cl.page.ref.Type),
							sortable:  true,
							sort:      &cl.page.tableSort,
						})
					})
				})
				return
			}

			idx := r.Index - leadOff
			if idx >= 0 && idx < len(shown) {
				cl.viewTrackRow(c, r, shown, idx, cols)
				return
			}

			// 末尾哨兵行（加载中 / 加载失败点此重试）。
			ui.Column(c).Key("collection:footer").FillWidth().PaddingX(cl.insetX).Children(func() {
				cl.viewFooter(c, pg)
			})
		}).
		TrackScroll(&cl.scroll)

	if b := el.Bounds(); b.W > 0 {
		cl.width = max(b.W-2*cl.insetX, 260)
	}

	// 将列表游标写回曲目下标（点 Lead 落到第一首）。
	if listSel >= leadOff && listSel < leadOff+len(shown) {
		cl.sel = listSel - leadOff
	} else if hasLead && listSel == 0 && len(shown) > 0 {
		cl.sel = 0
	}
	cl.keys.Moved(cl.sel)

	cl.afterFrame(false)
	list.BackToTop(c, cl.scroll.Y, cl.ScrollTop)
}

func (cl *collectionList) viewTrackRow(c *ui.Context, r ui.ListRow, shown []list.Music, idx int, cols studioTableCols) ui.Element {
	m := shown[idx]
	t := c.Theme()
	p := cl.page
	raw, hasRaw := p.media.get(m.ID)
	playing := cl.acts.IsPlaying != nil && cl.acts.IsPlaying(m.Item)
	paused := playing && !cl.s.app.IsPlaying(m.Item)

	liked := false
	if cl.acts.FavoriteInBound != nil && !m.Item.Invalid {
		liked, _ = cl.acts.FavoriteInBound(m.Item)
	}

	idxStr := strconv.Itoa(idx + 1)
	if idx+1 < 10 {
		idxStr = "0" + idxStr
	}

	parts := 0
	hasMV := false
	quality := ""
	if hasRaw && !m.Item.Invalid {
		parts = raw.Page
		if raw.Type == 2 {
			hasMV = true
		} else if raw.Type == 12 {
			quality = "无损"
		}
	}

	col3 := cl.cntText.At(idx, m.View, list.PlayCountText)
	if col3 != "" {
		col3 += " 播放"
	} else if hasRaw && raw.Type == 12 {
		col3 = "音频投稿"
	} else {
		col3 = "B 站投稿"
	}

	col4 := list.PubTimeText(m.PubTime, cl.s.now())
	ownerTip := ""
	if cl.acts.OpenOwner != nil && m.Item.ArtistMid > 0 {
		ownerTip = cl.ownTip.At(idx, m.Owner, list.OwnerTipText)
	}

	picked := p.picked[m.ID]
	rd := studioRowData{
		Index:     idxStr,
		Title:     m.Title,
		Artist:    m.Owner,
		OwnerTip:  ownerTip,
		OwnerMid:  m.Item.ArtistMid,
		OwnerActs: cl.acts,
		Duration:  cl.durText.At(idx, m.Duration, clockText),
		Quality:   quality,
		Parts:     parts,
		HasMV:     hasMV,
		Invalid:   m.Item.Invalid,
		Col3Text:  col3,
		Col4Text:  col4,
		Playing:   playing,
		Paused:    paused,
		Selected:  picked,
		Chosen:    r.Selected(),
		Multi:     p.multi,
		Checked:   picked,
		Compact:   cl.layout == list.ViewCompact,
		Dim:       m.Item.Invalid,
		ShowLike:  !m.Item.Invalid && cl.acts.SetFavorite != nil,
		Liked:     liked,
		ShowNext:  !m.Item.Invalid,
		Menu:      func(mn *ui.Menu) { cl.buildRowMenu(mn, shown, idx) },
		Cover: func(c *ui.Context, cw, ch, radius float32) {
			imgcache.ViewTitledRadius(c, cl.s.images, m.Cover, m.Title, cw, ch, radius)
		},
	}

	rd.RowWire = func(row ui.Element) ui.Element {
		row = row.ContextMenu(func(mn *ui.Menu) { cl.buildRowMenu(mn, shown, idx) }).
			HandleInput(func(ev ui.InputEvent) bool {
				if ev.Kind != ui.InputPointerDown || ev.Button != 0 {
					return false
				}
				// 桌面 Cmd/Ctrl 单选与 Shift 区间多选直接生效。
				if ev.Mods&(ui.Super|ui.Ctrl|ui.Shift) != 0 {
					return cl.s.pickRowVisibleWithMods(p, shown, idx, ev.Mods)
				}
				cl.sel = idx
				if ev.Clicks >= 2 && !m.Item.Invalid && cl.acts.PlayNow != nil {
					cl.acts.PlayNow(m.Item)
					return true
				}
				return false
			})
		return list.SelectedRow(row, t, r.Selected(), row.Hovered(), cl.keys.On() && list.Focused(c, &cl.state))
	}

	var ev studioRowEvents
	wrap := ui.Row(c).Key("col-wrap:" + m.ID).FillWidth().PaddingX(cl.insetX).Children(func() {
		ev = studioTrackRow(c, "col-row:"+m.ID, rd, cols)
	})
	if ev.Hovered && cl.acts.PrefetchFavorite != nil {
		cl.acts.PrefetchFavorite(m.Item)
	}
	switch {
	case ev.Check:
		if p.picked[m.ID] {
			delete(p.picked, m.ID)
		} else {
			p.picked[m.ID] = true
			p.lastPickIdx = idx
		}
	case ev.Play && !m.Item.Invalid:
		cl.playFromVisible(shown, idx)
	case ev.Like && !m.Item.Invalid && cl.acts.SetFavorite != nil:
		cl.acts.SetFavorite(m.Item, !liked)
	case ev.Next && !m.Item.Invalid && cl.acts.PlayNext != nil:
		cl.acts.PlayNext(m.Item)
	case ev.Owner && cl.acts.OpenOwner != nil && m.Item.ArtistMid > 0:
		cl.acts.OpenOwner(m.Item.ArtistMid, m.Owner)
	}
	return wrap
}

func (cl *collectionList) playFromVisible(shown []list.Music, idx int) {
	if idx < 0 || idx >= len(shown) || cl.acts.Play == nil {
		return
	}
	items := make([]app.Item, 0, len(shown)-idx)
	for _, m := range shown[idx:] {
		if !m.Item.Invalid {
			items = append(items, m.Item)
		}
	}
	if len(items) > 0 {
		cl.acts.Play(items)
	}
}

func (cl *collectionList) buildRowMenu(mn *ui.Menu, shown []list.Music, idx int) {
	if idx < 0 || idx >= len(shown) {
		return
	}
	m := shown[idx]
	unplayableNote := app.UnplayableMenuNote(m.Item)
	canPlay := unplayableNote == "" && !m.Item.Invalid
	if m.Item.Type == "collection" && m.Item.CollectionID > 0 && cl.acts.OpenCollection != nil {
		if mn.Item("打开这个合集").Chosen() {
			cl.acts.OpenCollection(m.Item)
			return
		}
	}
	if mn.Item("立即播放").Disabled(!canPlay).Chosen() {
		if cl.acts.PlayNow != nil {
			cl.acts.PlayNow(m.Item)
		}
	}
	if mn.Item("从这一首往后听").Disabled(!canPlay).Chosen() {
		cl.playFromVisible(shown, idx)
	}
	if mn.Item("下一首播放").Disabled(!canPlay).Chosen() {
		if cl.acts.PlayNext != nil {
			cl.acts.PlayNext(m.Item)
		}
	}
	if mn.Item("添加到队列").Disabled(!canPlay).Chosen() {
		if cl.acts.Add != nil {
			cl.acts.Add([]app.Item{m.Item})
		}
	}
	if mn.Item(list.OpenLabel(m.Item)).Chosen() {
		if cl.acts.Open != nil {
			cl.acts.Open(m.Item)
		}
	}
	if mn.Item("收藏").Disabled(m.Item.Invalid).Chosen() {
		if cl.acts.FavSelect != nil {
			cl.acts.FavSelect(m.Item)
		}
	}
	// 「喜欢」紧挨着「收藏」，走绑定歌单路径（而非收藏夹多选框）；方向在打开菜单时定死。
	if cl.acts.SetFavorite != nil && app.CanFavorite(m.Item) {
		fav, known := false, false
		if cl.acts.FavoriteInBound != nil {
			fav, known = cl.acts.FavoriteInBound(m.Item)
		}
		likeLabel, likeOn := "喜欢", true
		if known && fav {
			likeLabel, likeOn = "取消喜欢", false
		}
		if mn.Item(likeLabel).Disabled(m.Item.Invalid).Chosen() {
			cl.acts.SetFavorite(m.Item, likeOn)
		}
	}
	if mn.Item("下载音频").Disabled(!canPlay).Chosen() {
		if cl.acts.Download != nil {
			cl.acts.Download(m.Item)
		}
	}
	if mn.Item("复制歌曲信息").Chosen() {
		if cl.acts.Copy != nil {
			cl.acts.Copy(m.Title)
		}
	}
	if unplayableNote != "" {
		mn.Item(unplayableNote).Disabled(true).Chosen()
	}
}

func (cl *collectionList) viewFooter(c *ui.Context, pg list.Paged) {
	if pg.Err != nil {
		ui.Row(c).FillWidth().Justify(ui.Center).PaddingY(space.Px16).Children(func() {
			if flat.Button(c, "加载失败，点此重试").Clicked() {
				cl.pager.Retry()
			}
		})
		return
	}
	if len(cl.items) == 0 && pg.Loading && cl.empty != nil {
		cl.empty(c)
		return
	}
	if pg.Loading || pg.HasMore {
		ui.Row(c).FillWidth().Justify(ui.Center).PaddingY(space.Px14).Children(func() {
			ui.Text(c, "正在加载…").FontSize(scale.Font(c, scale.Size12)).TextColor(tok.Of(c.Theme()).Text3)
		})
	}
}

// afterFrame 是三重翻页保障（①首屏 ②滚到底 ③容器没填满自动续拉）。
func (cl *collectionList) afterFrame(grid bool) {
	st := cl.pager.PagingState()
	if !list.MayLoadNext(st) {
		return
	}
	if len(cl.items) == 0 && cl.hidden > 0 {
		cl.pager.Load(list.PagerRefill)
		return
	}
	if grid {
		// 网格模式由 SwitchView 渲染，当行数少时自动补屏。
		if len(cl.items) < 20 {
			cl.pager.Load(list.PagerRefill)
		}
		return
	}
	first, last := cl.state.Visible()
	leadOff := 0
	if cl.lead != nil {
		leadOff = 1
	}
	rows := leadOff + len(cl.items) + 1
	d := list.DecideNextPage(st, first, last, rows)
	if d.Action != list.PagingLoadNext {
		return
	}
	if d.Scrolled {
		cl.pager.Load(list.PagerScrollEnd)
		return
	}
	cl.pager.Load(list.PagerRefill)
}

// ── 页面状态 ─────────────────────────────────────────────────────────────────

type collectionPage struct {
	ref app.CollectionRef

	list *collectionList

	sort        bili.CollectionSort
	listSort    bili.CollectionSort
	tableSort   studioSortState
	hideInvalid bool

	search       searchButtonState
	draft        string
	keyword      string
	seenDraft    string
	pendingSince time.Time
	submitted    bool

	media mediaIndex

	multi       bool
	leadSet     bool
	picked      map[string]bool
	lastPickIdx int

	confirm confirmRequest
}

func (s *Shell) newCollectionPage(ref app.CollectionRef) *collectionPage {
	p := &collectionPage{
		ref:         ref,
		picked:      map[string]bool{},
		lastPickIdx: -1,
		hideInvalid: s.app.SettingsSnapshot().HideInvalidMedias,
	}
	p.list = s.newCollectionList(p)
	p.listSort = p.sort
	s.app.LoadCollection(ref)
	return p
}

func (s *Shell) newCollectionList(p *collectionPage) *collectionList {
	acts := s.collectionActions(p)
	ref, sort, keyword, media, hide := p.ref, p.sort, p.keyword, &p.media, p.hideInvalid
	l := newCollectionListEngine(s, p, acts, func(ctx context.Context, pageNo int) (list.Page, error) {
		return s.fetchCollectionPage(ctx, ref, sort, keyword, pageNo, media)
	}, collectionRowFilter(hide))
	l.SetEmptyView(func(c *ui.Context) {
		if l.Layout() == list.ViewCard {
			collectionGridSkeleton(c)
			return
		}
		loadingCell("正在加载…")(c)
	})
	l.SetColumns(list.Columns{
		PlayCount:    true,
		PubTime:      true,
		PubTimeTitle: collectionTimeTitle(p.ref.Type),
		Now:          s.now,
	})
	return l
}

func collectionRowFilter(hideInvalid bool) func(list.Music) bool {
	if !hideInvalid {
		return nil
	}
	return func(m list.Music) bool { return !m.Item.Invalid }
}

type collectionSummary struct {
	Known                     bool
	Total                     int
	Visible, Hidden, Received int
	Duration                  time.Duration
	Settled                   bool
}

func (p *collectionPage) summary(info app.CollectionInfo) collectionSummary {
	pg := p.list.Paged()
	return collectionSummary{
		Known: info.Loaded, Total: info.MediaCount,
		Visible: pg.Loaded, Hidden: pg.Hidden, Received: pg.Received(),
		Duration: pg.Duration, Settled: pg.Settled(),
	}
}

func (c collectionSummary) Complete() bool {
	return c.Known && c.Total > 0 && c.Received >= c.Total
}

func (c collectionSummary) HiddenText(searching bool) string {
	if c.Hidden <= 0 {
		return ""
	}
	if searching {
		return "本次搜索隐藏 " + strconv.Itoa(c.Hidden) + " 首失效内容"
	}
	return "已隐藏 " + strconv.Itoa(c.Hidden) + " 首失效内容"
}

func (c collectionSummary) NoPlayable() bool {
	if c.Known && c.Total == 0 {
		return true
	}
	return c.Settled && c.Visible == 0
}

func collectionGridSkeleton(c *ui.Context) {
	cols := list.GridColumnsFor(float32(windowW(c)))
	gap := space.GridGapForWindow(float32(windowW(c)))
	ui.Column(c).FillWidth().Label("正在加载…").Children(func() {
		for row := 0; row < 4; row++ {
			ui.Row(c).FillWidth().Gap(gap).Children(func() {
				for col := 0; col < cols; col++ {
					ui.Column(c).Grow(1).MinWidth(0).Gap(space.Px8).Children(func() {
						skeleton.Block(c, "collection:sk:"+strconv.Itoa(row)+":"+strconv.Itoa(col)+":cover", 0, 140, tok.R8).FillWidth()
						skeleton.Block(c, "collection:sk:"+strconv.Itoa(row)+":"+strconv.Itoa(col)+":title", 120, 14, tok.R4)
						skeleton.Block(c, "collection:sk:"+strconv.Itoa(row)+":"+strconv.Itoa(col)+":meta", 84, 12, tok.R4)
					})
				}
			})
		}
	})
}

func (s *Shell) collectionActions(p *collectionPage) list.Actions {
	acts := s.listActions()
	acts.Download = func(it app.Item) { s.downloadLater(it, false, "下载音频") }
	stamp := func(items []app.Item) []app.Item {
		out := append([]app.Item(nil), items...)
		s.stampGroupItems(p, out)
		return out
	}
	if play := acts.Play; play != nil {
		acts.Play = func(items []app.Item) { play(stamp(items)) }
	}
	if add := acts.Add; add != nil {
		acts.Add = func(items []app.Item) { add(stamp(items)) }
	}
	if playNow := acts.PlayNow; playNow != nil {
		acts.PlayNow = func(it app.Item) { playNow(stamp([]app.Item{it})[0]) }
	}
	if playNext := acts.PlayNext; playNext != nil {
		acts.PlayNext = func(it app.Item) { playNext(stamp([]app.Item{it})[0]) }
	}
	return acts
}

func (s *Shell) fetchCollectionPage(ctx context.Context, ref app.CollectionRef, sort bili.CollectionSort, keyword string, pageNo int, media *mediaIndex) (list.Page, error) {
	medias, hasMore, err := s.app.LoadCollectionPage(ctx, ref, sort, keyword, pageNo)
	if err != nil {
		return list.Page{}, err
	}

	songs := make([]list.Music, 0, len(medias))
	for _, m := range medias {
		key := mediaKey(m)
		media.put(key, m)
		songs = append(songs, list.Music{
			ID:       key,
			Title:    m.Title,
			Cover:    m.Cover,
			Owner:    m.Owner,
			Duration: m.Duration,
			Item:     onlineItemOf(m),
			View:     m.View,
			PubTime:  collectionTimeOf(ref.Type, m),
		})
	}
	return list.Page{Songs: songs, HasMore: hasMore}, nil
}

func collectionTimeOf(typ bili.CollectionType, m bili.Media) time.Time {
	if typ == bili.CollectionFavorite {
		return m.FavTime
	}
	return m.PubTime
}

func collectionTimeTitle(typ bili.CollectionType) string {
	if typ == bili.CollectionFavorite {
		return "收藏时间"
	}
	return "投稿时间"
}

func onlineItemOf(m bili.Media) app.Item { return app.ItemOfMedia(m) }

func (s *Shell) collectionFor(ref app.CollectionRef) *collectionPage {
	if s.collection != nil && s.collection.ref == ref {
		return s.collection
	}
	s.collection = s.newCollectionPage(ref)
	return s.collection
}

// ── 视图 ───────────────────────────────────────────────────────────────────

func (s *Shell) viewCollection(c *ui.Context, r *ui.Route) {
	s.applyFrameTheme(c)
	s.takeLeave()

	ref := collectionRefOf(r)
	if !s.app.CollectionsMounted() {
		s.viewEmpty(c, "collection:not-mounted", emptyState{
			Title: "暂时打不开收藏夹",
			Hint:  "这一页现在打不开，稍后再试试",
			Icon:  iconFailed,
		})
		return
	}

	p := s.collectionFor(ref)
	info := s.app.Collection(ref)
	stageW := s.stageContentWidth(c)
	padX := studioStagePadX(stageW)

	ui.Column(c).Key("page:collection:" + ref.Key()).Grow(1).FillWidth().MaxWidth(studioPageMaxW).
		AlignSelf(ui.Center).Children(func() {
		empty := collectionEmpty(p, info)
		if empty == collectionEmptyNone || empty == collectionEmptyFailed {
			s.collectionLead(c, p)
		} else {
			s.clearCollectionLead(p)
			ui.Scroll(c).Key("collection:empty-scroll").Grow(1).FillWidth().Children(func() {
				ui.Column(c).FillWidth().Padding(space.Px12, padX, space.None, padX).Children(func() {
					s.viewCollectionHeader(c, p)
					s.viewCollectionOps(c, p)
					s.viewCollectionEmpty(c, p, info, empty)
				})
			})
		}

		switch empty {
		case collectionEmptyNoFavorites, collectionEmptyNoResults, collectionEmptyAllHidden:
		default:
			p.list.SetView(s.displayView())
			winW, _ := c.Size()
			p.list.SetAlbumMode(pud.AlbumModeFor(winW))
			p.list.SetInsetX(padX)
			p.list.View(c)
		}
		if (p.multi || len(p.picked) > 0) &&
			empty != collectionEmptyNoFavorites && empty != collectionEmptyNoResults && empty != collectionEmptyAllHidden {
			s.viewCollectionBatchBar(c, p, padX)
		}
	})
	s.viewCollectionConfirm(c, p)
}

type collectionEmptyKind uint8

const (
	collectionEmptyNone collectionEmptyKind = iota
	collectionEmptyNoFavorites
	collectionEmptyNoResults
	collectionEmptyFailed
	collectionEmptyAllHidden
)

func collectionEmpty(p *collectionPage, info app.CollectionInfo) collectionEmptyKind {
	sum := p.summary(info)
	if sum.Known && sum.Total == 0 {
		return collectionEmptyNoFavorites
	}
	pg := p.list.Paged()
	if pg.Err != nil {
		return collectionEmptyFailed
	}
	if p.keyword != "" && pg.Received() == 0 && !pg.Loading {
		return collectionEmptyNoResults
	}
	if p.hideInvalid && sum.Settled && sum.Visible == 0 && sum.Hidden > 0 {
		return collectionEmptyAllHidden
	}
	return collectionEmptyNone
}

func (s *Shell) collectionLead(c *ui.Context, p *collectionPage) {
	if p.leadSet {
		return
	}
	p.leadSet = true
	p.list.SetLead(&list.Lead{
		Label:  "收藏夹的头图",
		Height: func() float32 { return collectionLeadHeight },
		OnDoubleClick: func() {
			first, ok := p.list.First()
			if !ok {
				return
			}
			items := []app.Item{first.Item}
			s.stampGroupItems(p, items)
			if err := s.app.EnqueueAndPlayNow(items[0]); err != nil {
				s.addToast("放不了这一首："+err.Error(), notice.Danger)
			}
		},
		OnClick: func() { p.list.SelectFirst() },
		Draw: func(c *ui.Context) {
			padX := studioStagePadX(s.stageContentWidth(c))
			ui.Column(c).FillWidth().Padding(space.Px12, padX, space.None, padX).Children(func() {
				s.viewCollectionHeader(c, p)
				s.viewCollectionOps(c, p)
			})
		},
	})
}

func (s *Shell) clearCollectionLead(p *collectionPage) {
	if !p.leadSet {
		return
	}
	p.leadSet = false
	p.list.SetLead(nil)
}

func (s *Shell) syncCollection(c *ui.Context) {
	s.takeLeave()

	ref := collectionRefOfPath(s.router.Path(), s.router.Query(collectionTypeQuery))
	if !s.app.CollectionsMounted() {
		return
	}
	p := s.collectionFor(ref)

	if s.underlayHidden() {
		p.pendingSince = time.Time{}
	}

	s.flushCollectionNotice(p)

	if hide := s.app.SettingsSnapshot().HideInvalidMedias; hide != p.hideInvalid {
		p.hideInvalid = hide
		s.reloadCollection(p)
	}

	p.list.SetView(s.displayView())
	p.list.Sync(c)
}

func (s *Shell) flushCollectionNotice(p *collectionPage) {
	n, ok := s.app.TakeCollectionNotice(p.ref)
	if !ok {
		return
	}
	s.addToast(n.Text, n.Tone)
	if n.Kind == app.NoticeCollectionChanged {
		s.reloadCollection(p)
	}
}

func collectionRefOf(r *ui.Route) app.CollectionRef {
	return collectionRefOfPath(r.Path(), r.Query(collectionTypeQuery))
}

func collectionRefOfPath(path, query string) app.CollectionRef {
	id := int64(0)
	if rest, ok := strings.CutPrefix(path, collectionPathPrefix); ok {
		head, _, _ := strings.Cut(rest, "/")
		id, _ = strconv.ParseInt(head, 10, 64)
	}
	return app.CollectionRef{ID: id, Type: bili.ParseCollectionType(query)}
}

// ── 头图区常量与兜底封面 ────────────────────────────────────────────────────

const (
	collectionCoverW           = 156
	collectionCoverH           = 156
	collectionHeadGap          = space.Px16
	collectionOwnerAvatarSize  = 24
	collectionOwnerAvatarLabel = "创建者头像"
	collectionOpsButtonH       = 32
	collectionLeadHeight       = collectionCoverH + 40 +
		3*scale.Size14*leading.Copy + 2*collectionHeadGap +
		collectionOpsButtonH + 24 + 34
)

func (s *Shell) collectionHeaderCover(ref app.CollectionRef, info app.CollectionInfo) string {
	if !info.Loaded {
		return ""
	}
	if info.Cover != "" &&
		s.images.GetSized(info.Cover, collectionCoverW, collectionCoverH).Err == nil {
		return info.Cover
	}
	return s.app.FolderFallbackCover(ref)
}

const collectionOwnerLoadingText = "正在加载收藏夹信息"

func collectionTitleText(typ bili.CollectionType, info app.CollectionInfo) string {
	switch {
	case !info.Loaded:
		return typ.Label()
	case info.Title == "":
		return "（没名字的收藏夹）"
	}
	return info.Title
}

// ── 操作条常量与动作 ────────────────────────────────────────────────────────

var collectionMoreBaseItems = []collectionMenuItem{
	{key: "download-audio", label: "下载全部音频"},
	{key: "download-video", label: "下载全部视频"},
}

var collectionMoreOwnerItems = []collectionMenuItem{
	{key: "clear-invalid", label: "清除失效内容"},
	{key: "delete-folder", label: "删除收藏夹"},
}

var collectionMoreForgetItem = collectionMenuItem{key: "forget-folder", label: "从侧栏移除"}

func (s *Shell) collectionMoreAction(p *collectionPage, item collectionMenuItem) {
	switch item.key {
	case "download-audio", "download-video":
		s.askConfirm(p, confirmDownload, p.list.List().Len(), false)
	case "edit-folder":
		s.openFolderEdit(p.ref.ID)
	case "copy-link":
		if err := s.copyText(collectionLink(p.ref)); err != nil {
			s.addToast("复制不了链接："+err.Error(), notice.Danger)
		} else {
			s.addToast("已复制链接", notice.Success)
		}
	case "enqueue":
		s.addWholeCollectionToQueue(p)
	case "clear-invalid":
		s.askConfirmAbout(p, confirmClearInvalid, 0, false, collectionTitleText(p.ref.Type, s.app.Collection(p.ref)))
	case "delete-folder":
		s.askConfirmAbout(p, confirmDeleteFolder, 0, false, collectionTitleText(p.ref.Type, s.app.Collection(p.ref)))
	case "forget-folder":
		s.askConfirmAbout(p, confirmForgetFolder, 0, false, collectionTitleText(p.ref.Type, s.app.Collection(p.ref)))
	default:
		s.addToast("「"+item.label+"」现在还不能用", notice.Warning)
	}
}

func (s *Shell) setCollectionSort(p *collectionPage) {
	p.listSort = p.sort
	s.reloadCollection(p)
}

// ── 按歌名找 ────────────────────────────────────────────────────────────────

const (
	collectionSearchWidth          = 210
	collectionSearchMinWidth       = 40
	collectionSortMinW             = 83.2
	collectionSearchLabel          = collectionSearchLabelText
	collectionSearchUnsupportedTip = "这一类还没有按歌名找，翻一翻吧"
)

func collectionSearchSupported(typ bili.CollectionType) bool {
	return typ == bili.CollectionFavorite
}

func collectionSortSupported(typ bili.CollectionType) bool {
	return typ == bili.CollectionFavorite
}

func (s *Shell) collectionSearchChanged(p *collectionPage) bool {
	now := s.clock.Now()
	draft := strings.TrimSpace(p.draft)
	switch {
	case p.submitted:
		p.seenDraft = draft
		return s.applyCollectionKeyword(p, draft)
	case draft != p.seenDraft:
		p.seenDraft, p.pendingSince = draft, now
		return false
	case p.pendingSince.IsZero():
		return false
	case now.Sub(p.pendingSince) >= searchDebounce:
		return s.applyCollectionKeyword(p, draft)
	}
	return false
}

func (s *Shell) applyCollectionKeyword(p *collectionPage, kw string) bool {
	p.pendingSince = time.Time{}
	if kw == p.keyword {
		return false
	}
	p.keyword = kw
	return true
}

func (s *Shell) viewCollectionEmpty(c *ui.Context, p *collectionPage, info app.CollectionInfo, empty collectionEmptyKind) {
	switch empty {
	case collectionEmptyNoFavorites:
		e := noFavorites
		if info.Default {
			e = noLikedYet
		}
		e.Action = &emptyAction{Label: "去发现音乐", Do: func() { s.navigate(homePath) }}
		s.viewEmpty(c, "collection:empty", e)
	case collectionEmptyNoResults:
		e := noSearchResults
		e.Hint = "没有和「" + p.keyword + "」匹配的歌曲。"
		e.Action = &emptyAction{Label: "清空搜索", Do: func() { s.clearCollectionSearch(p) }}
		s.viewEmpty(c, "collection:no-results", e)
	case collectionEmptyAllHidden:
		e := onlyInvalid
		if p.keyword != "" {
			e = onlyInvalidInSearch
		}
		e.Action = &emptyAction{Label: "显示失效内容", Do: func() {
			s.applySetting("隐藏失效内容", func(cur *app.Settings) { cur.HideInvalidMedias = false })
		}}
		s.viewEmpty(c, "collection:all-hidden", e)
	}
}

func (s *Shell) clearCollectionSearch(p *collectionPage) {
	p.draft, p.seenDraft = "", ""
	if s.applyCollectionKeyword(p, "") {
		s.reloadCollection(p)
	}
}

func (s *Shell) collectionSearching() bool {
	p := s.collection
	if p == nil {
		return false
	}
	if !strings.HasPrefix(s.router.Path(), collectionPathPrefix) {
		return false
	}
	return !p.pendingSince.IsZero()
}
