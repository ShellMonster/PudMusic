// 本地音乐库与下载页（`/local-music`，对齐原型 `viewLocal`）。
//
// 五大分段视图：
//   - 全部歌曲：虚线拖放横幅（监控目录状态 + 管理目录 / 导入文件）+ 声学工作台响应式曲目表
//   - 专辑墙：按本地曲目元数据（含目录回退）聚合的专辑卡片网格
//   - 艺人：按艺人聚合的卡片网格
//   - 文件夹：按监控目录路径分组，带逐目录「播放此目录」与「移除此目录」
//   - 下载管理：原地嵌入升级后的下载管理视图，与 `/download-list` 共享同一套组件与状态
//
// 🔴 铁律二：本文件里的 view 不许调 `SetTheme`。
// 🔴 铁律三：后台扫描的结果到了要叫醒所有画过这一页的窗口。
// 🔴 铁律四：列表的 `ListState.Key` 每一帧按 `Track.ID` 装。
package ui

import (
	"log"
	"runtime/debug"
	"strconv"
	"strings"
	"sync"

	"github.com/ShellMonster/PudMusic/internal/app"
	"github.com/ShellMonster/PudMusic/internal/notice"
	"github.com/ShellMonster/PudMusic/internal/platform"
	"github.com/ShellMonster/PudMusic/internal/service/localmusic"
	"github.com/ShellMonster/PudMusic/internal/ui/guard"
	"github.com/ShellMonster/PudMusic/internal/ui/rowkey"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/imgcache"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/leading"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/list"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/motion"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/pud"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/scale"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/space"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/tok"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/typo"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

const localMusicPath = "/local-music"
const allDirs = "全部目录"

// 五个分段视图下标。
const (
	localTabSongs = iota
	localTabAlbums
	localTabArtists
	localTabFolders
	localTabDownloads
)

var localTabLabels = []string{"全部歌曲", "专辑墙", "艺人", "文件夹", "下载管理"}

// 保留兼容性常量（供现有测试引用）。
const localStyleCount = 2

var localStyles = [localStyleCount]string{"表格", "歌曲"}

const (
	localStyleTable = iota
	localStyleSong
)

const searchLocalLabel = "筛选本地曲库…"

const (
	deleteDialogTitle  = "删除文件"
	deleteDialogBody   = "该操作会把本地文件移到系统废纸篓，可以从废纸篓里恢复，请谨慎操作"
	deleteConfirmLabel = "删除"
	deleteRowLabel     = "删除文件"
	deleteCancelLabel  = "取消"
	removeDirTitle     = "移除目录"
	removeDirBody      = "仅移除列表中的目录，不会删除本地文件"
)

const dialogGap = space.Px12

type localPage struct {
	draw  func(*ui.Context)
	paint func(*ui.Context)

	app       *app.App
	cache     *imgcache.Cache
	acts      list.Actions
	notify    func(string, notice.Tone)
	onDrop    func([]string)
	pickDir   func() (string, error)
	pickFiles func() ([]string, error)

	// 由 syncLocalMusic 接上，便于原地嵌入「下载管理」页签，无需修改 shell.go。
	shell     *Shell
	downloads *downloadsPage

	// ── 界面线程状态（铁律一）──────────────────────────────────────────────
	tab        int
	table      ui.ListState
	scroll     ui.ScrollState
	gridScroll ui.ScrollState
	rowKeys    rowkey.Memo[string, any]
	sel        int
	selID      string
	lastSel    int
	keys       list.KeyboardMode
	tableSel   ui.Selection[string]
	focusSink  func(focusTarget)
	focusSide  func()

	cards       *list.SwitchView
	displayView func() list.View
	justShownFn func() bool
	tip         tipFunc
	contentW    func(c *ui.Context) float32

	dirOpen     bool
	manageOpen  bool
	texts       map[string]string
	style       int
	dirLabel    string
	rescanAsked bool
	search      string
	searchBox   searchButtonState

	askOpen  bool
	askTrack localmusic.Track
	rmOpen   bool
	rmPath   string

	rows    []localmusic.Track
	songs   []list.Music
	started bool

	wakeMu sync.Mutex
	wakes  []localWake
	frame  uint64
}

type localWake struct {
	svc  ui.Services
	wake func()
	seen uint64
}

const maxLocalWakes = 4

func newLocalPage(a *app.App, cache *imgcache.Cache, acts list.Actions,
	notify func(string, notice.Tone), pickDir func() (string, error), displayView func() list.View) *localPage {
	p := &localPage{
		app: a, cache: cache, notify: notify, pickDir: pickDir,
		displayView: displayView,
		sel:         -1, dirLabel: allDirs,
	}
	acts.MenuExtra = p.rowMenuExtra
	p.acts = acts
	p.cards = list.NewSwitchView(cache, acts)
	p.cards.SetEmpty("")
	p.cards.SetColumns(list.Columns{Text: func(m list.Music) string { return p.texts[m.ID] }})
	p.paint = p.view
	p.draw = guard.Wrap(func(c *ui.Context) { p.paint(c) }, p.onPanic)
	return p
}

func (p *localPage) View(c *ui.Context) { p.draw(c) }

func (p *localPage) justShown() bool {
	if p.justShownFn == nil {
		return false
	}
	return p.justShownFn()
}

func (p *localPage) tipWith(c *ui.Context, e ui.Element, text string) ui.Element {
	return tipFrom(p.tip, c, e, text, tipDefault)
}

func (p *localPage) onPanic(rec any) {
	log.Printf("pudmusic: 本地音乐页画崩了：%v\n%s", rec, debug.Stack())
	p.invalidate()
}

func (p *localPage) begin(c *ui.Context) {
	p.setWake(c.Services())
	p.app.SetLocalRoots(p.app.SettingsSnapshot().LocalMusicDirs)
	if !p.started {
		p.started = true
		p.app.RescanLocalMusic()
	}
}

// syncLocalMusic 是本地音乐这一页每帧的副作用，同时挂载 Shell 与下载页引用。
func (s *Shell) syncLocalMusic(c *ui.Context) {
	s.local.shell = s
	s.local.downloads = s.downloads
	if s.local.pickFiles == nil {
		s.local.pickFiles = func() ([]string, error) { return platform.PickAudioFile(s.win) }
	}
	s.local.begin(c)
	if s.local.tab == localTabDownloads {
		s.syncDownloads(c)
	}
}

func (p *localPage) stageWidth(c *ui.Context) float32 {
	if p.shell != nil {
		if w := p.shell.stageContentWidth(c); w > 0 {
			return w
		}
	}
	winW, _ := c.Size()
	if p.contentW != nil {
		if w := p.contentW(c); w > 0 {
			return w
		}
	}
	return max(winW-tok.SideW, 360)
}

func (p *localPage) view(c *ui.Context) {
	t := c.Theme()
	p.begin(c)

	st := p.app.LocalMusicState()
	p.settleRescan(st)

	p.keys.Moved(p.sel)
	if p.sel != p.lastSel {
		p.lastSel = p.sel
		if id := p.trackIDAt(p.sel); id != "" {
			p.selID = id
		}
	}
	p.rows = p.filter(st.Tracks, st.Roots)
	p.sel = indexOfTrackID(p.rows, p.selID)
	p.lastSel = p.sel

	winW, _ := c.Size()
	stageW := p.stageWidth(c)
	pad := studioStagePadX(stageW)
	inner := min(stageW, studioPageMaxW)
	listW := max(inner-2*pad, 260)

	ui.Column(c).Key("page:" + localMusicPath).Grow(1).FillWidth().AlignItems(ui.Center).Children(func() {
		ui.Column(c).Grow(1).Width(inner).Padding(space.Px12, pad, space.None, pad).
			AlignItems(ui.Stretch).Children(func() {
			p.viewHead(c, st)

			switch p.tab {
			case localTabDownloads:
				if p.downloads != nil && p.shell != nil {
					p.shell.syncDownloads(c)
					p.downloads.viewDownloadsBody(c, p.shell, winW, listW, true)
				} else {
					drawEmpty(c, "local:dl-empty", noDownloads, emptyPagePad)
				}
			case localTabAlbums:
				p.viewLocalAlbums(c, st, listW)
			case localTabArtists:
				p.viewLocalArtists(c, st, listW)
			case localTabFolders:
				p.viewLocalFolders(c, st, listW)
			default: // localTabSongs
				p.viewSongsTab(c, t, st, winW, listW)
			}
		})
	})

	p.viewDeleteDialog(c)
	p.viewRemoveDirDialog(c)
	if p.tab == localTabDownloads && p.downloads != nil && p.shell != nil {
		p.downloads.viewConfirm(c, p.shell)
	}

	if p.tab == localTabSongs {
		list.BackToTop(c, p.scroll.Y, p.cardsTop)
	} else if p.tab == localTabDownloads && p.downloads != nil {
		list.BackToTop(c, p.downloads.scroll.Y, p.downloads.scrollTop)
	} else {
		list.BackToTop(c, p.gridScroll.Y, func() { p.gridScroll.Y = 0 })
	}
}

func (p *localPage) cardsTop() {
	p.scroll.Y = 0
	p.table.ScrollTo(0, ui.Start)
	p.cards.ScrollTo(0, ui.Start)
}

// viewHead 画页头（标题「本地音乐库与下载」+ 副标题 + 五大分段胶囊页签 + 行内筛选框）。
func (p *localPage) viewHead(c *ui.Context, _ app.LocalMusicState) {
	studioPageHeader(c, "local:head", "本地音乐库与下载", "原生无损解码 · 下载成品自动汇入本地生态", func() {
		studioPillTabs(c, "local:tabs", &p.tab, localTabLabels)
		if p.tab != localTabDownloads {
			studioInlineSearch(c, "local:filter", &p.search, searchLocalLabel, 176)
		}
	})
}

func localFormatsText() string {
	return "FLAC / WAV / AIFF / MP3 / AAC / M4A / OGG"
}

// viewDropZone 画原型 `.drop-banner` 虚线横幅（支持文件拖放导入 + 管理目录 + 导入文件 + 播放全部）。
func (p *localPage) viewDropZone(c *ui.Context, st app.LocalMusicState) {
	pl := tok.Of(c.Theme())
	drop := ui.Row(c).Key("local:drop").FillWidth().Wrap().AlignItems(ui.Center).
		Justify(ui.SpaceBetween).Gap(space.Px10).Padding(space.Px12, space.Px16).
		Margin(space.None, space.None, space.Px12, space.None).Radius(tok.R10)

	paths := drop.DroppedFiles()
	if len(paths) > 0 && p.onDrop != nil {
		p.onDrop(paths)
	}
	over := drop.FileDragOver()
	border := pl.LineStrong
	borderW := float32(1.5)
	bg := pl.Surface
	if over || drop.Hovered() {
		border = pl.Accent
		bg = pl.AccentSoft
	}
	if over {
		borderW = 2
	}

	drop.Background(bg).Draw(func(pp *ui.Painter, r ui.Rect) {
		pp.StrokeDashed(r, border, tok.R10, borderW)
	}).Children(func() {
		ui.Row(c).Grow(1).Shrink(1).MinWidth(200).Wrap().AlignItems(ui.Center).Gap(space.Px8).Children(func() {
			if len(st.Roots) > 0 {
				studioBadge(c, "监控目录已启用", studioBadgeLocal)
			} else {
				studioBadge(c, "未添加监控目录", studioBadgeMV)
			}
			if over {
				ui.Text(c, "松开鼠标以导入音频").FontSize(scale.Font(c, scale.Size12)).FontWeight(600).TextColor(pl.AccentText)
			} else {
				ui.Text(c, "把音频文件拖到这里").FontSize(scale.Font(c, scale.Size12)).FontWeight(600).TextColor(pl.Text)
				ui.Text(c, "· 支持 "+localFormatsText()).FontSize(scale.Font(c, scale.Size12)).TextColor(pl.Text3).Shrink(1)
			}
		})

		ui.Row(c).Wrap().AlignItems(ui.Center).Gap(space.Px8).Shrink(0).Children(func() {
			if len(p.rows) > 0 {
				if pud.Button(c, "local:play-all", pud.Primary, pud.Sm, "播放全部", "play").Clicked() {
					p.playAll()
				}
			}
			if pud.Button(c, "local:import", pud.Ghost, pud.Sm, "导入文件", "import").Clicked() {
				p.importFiles()
			}
			dirLabel := "管理目录"
			if len(st.Roots) > 0 {
				dirLabel += " (" + strconv.Itoa(len(st.Roots)) + ")"
			}
			dirBtn := pud.Button(c, "local:manage-dirs", pud.Ghost, pud.Sm, dirLabel, "folder")
			if dirBtn.Clicked() {
				p.manageOpen = !p.manageOpen
			}
			ui.Popover(c, dirBtn, &p.manageOpen, func() {
				p.viewManageDirsPopover(c, st)
			})
			addKind := pud.Ghost
			if len(st.Roots) == 0 {
				addKind = pud.Primary
			}
			if pud.Button(c, "local:add-dir", addKind, pud.Sm, "添加目录", "open").Clicked() {
				p.addDirectory()
			}
		})
	})
}

func (p *localPage) viewManageDirsPopover(c *ui.Context, st app.LocalMusicState) {
	pl := tok.Of(c.Theme())
	pud.PopPanel(c, "local:dirs:pop").MinWidth(280).Children(func() {
		pud.PopHeading(c, "已监控的音乐目录")
		if len(st.Roots) == 0 {
			pud.PopText(c, "还没有添加音乐目录。")
		} else {
			for i, root := range st.Roots {
				r := root
				ui.Row(c).Key("local:dir-item:"+strconv.Itoa(i)).FillWidth().AlignItems(ui.Center).
					Gap(space.Px8).Padding(space.Px6, space.Px10).Children(func() {
					ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Children(func() {
						ui.Text(c, dirName(r)).FontSize(scale.Font(c, scale.Size13)).FontWeight(600).
							TextColor(pl.Text).SingleLine().Ellipsis("…")
						typo.Mono(ui.Text(c, r)).FontSize(11).TextColor(pl.Text3).SingleLine().Ellipsis("…")
					})
					if pud.IconBtn(c, "local:dir-rm:"+strconv.Itoa(i), "x", "移除目录 "+dirName(r), pud.IconOpts{Row: true}).Clicked() {
						p.manageOpen = false
						p.askRemoveRoot(r)
					}
				})
			}
		}
		pud.PopSep(c)
		if pud.PopItem(c, "local:pop:add", "添加目录", false).Clicked() {
			p.manageOpen = false
			p.addDirectory()
		}
		if len(st.Roots) > 0 {
			if pud.PopItem(c, "local:pop:rescan", "重新扫描", false).Clicked() {
				p.manageOpen = false
				p.askRescan()
			}
		}
	})
}

// viewToolbar 在有监控目录时提供目录快速筛选下拉、移除目录与重新扫描按钮。
func (p *localPage) viewToolbar(c *ui.Context, st app.LocalMusicState) {
	if len(st.Roots) == 0 {
		return
	}
	ui.Row(c).Key("local:toolbar").FillWidth().AlignItems(ui.Center).Gap(space.Px8).
		Margin(space.None, space.None, space.Px8, space.None).Children(func() {
		labels := dirLabels(st.Roots)
		cur := 0
		for i, l := range labels {
			if l == p.dirLabel {
				cur = i
			}
		}
		if pudSelectBox(c, "local:dir", &p.dirOpen, labels, &cur) {
			p.dirLabel = labels[cur]
		}
		if p.currentRoot(st.Roots) != "" {
			if p.tipWith(c, pud.IconBtn(c, "local:rm-dir", "x", "移除此目录", pud.IconOpts{Row: true}), "移除此目录").Clicked() {
				p.askRemoveDir()
			}
		}
		if p.tipWith(c, pud.IconBtn(c, "local:rescan", "refresh", "重新扫描", pud.IconOpts{Row: true}), "重新扫描").Clicked() {
			p.askRescan()
		}
		ui.Spacer(c)
		typo.Mono(ui.Text(c, strconv.Itoa(len(p.rows))+" 首曲目")).
			FontSize(scale.Font(c, scale.Size12)).TextColor(tok.Of(c.Theme()).Text3)
	})
}

func (p *localPage) askRescan() {
	p.rescanAsked = true
	p.say("正在重新扫描…", notice.Plain)
	p.app.RescanLocalMusic()
}

func (p *localPage) settleRescan(st app.LocalMusicState) {
	if !p.rescanAsked || st.Scanning {
		return
	}
	p.rescanAsked = false
	if len(st.Tracks) == 0 {
		p.say("扫描完成，没有找到音频文件", notice.Success)
		return
	}
	p.say("扫描完成，共 "+strconv.Itoa(len(st.Tracks))+" 首", notice.Success)
}

func (p *localPage) viewWarnings(c *ui.Context, t *ui.Theme, st app.LocalMusicState) {
	if st.Err != "" {
		ui.Text(c, "有目录读不到："+st.Err).
			FontSize(scale.Font(c, scale.Size12)).LineHeight(leading.Copy).
			TextColor(dangerText(t)).AlignSelf(ui.Stretch).
			Margin(space.None, space.None, space.Px6, space.None)
	}
	if names := unplayableFormats(st.Tracks); len(names) > 0 {
		ui.Text(c, "这个目录里有我们还放不出的格式（"+strings.Join(names, " ")+
			"），它们会列出来但放不了。").
			FontSize(scale.Font(c, scale.Size12)).LineHeight(leading.Copy).
			TextColor(warningText(t)).AlignSelf(ui.Stretch).
			Margin(space.None, space.None, space.Px6, space.None)
	}
}

// viewSongsTab 画「全部歌曲」页签：虚线拖放横幅 + 目录工具条 + 声学工作台曲目表格。
func (p *localPage) viewSongsTab(c *ui.Context, t *ui.Theme, st app.LocalMusicState, winW, listW float32) {
	p.viewDropZone(c, st)
	p.viewToolbar(c, st)
	p.viewWarnings(c, t, st)

	switch {
	case len(p.rows) == 0 && st.Scanning:
		drawEmpty(c, "local:loading", loadingState("正在扫描…"), emptyPagePad)
	case len(p.rows) == 0:
		p.viewEmpty(c, st)
	case p.viewStyle() == list.ViewCard:
		p.cards.SetAlbumMode(pud.AlbumModeFor(winW))
		p.cards.SetView(list.ViewCard)
		p.cards.SetSongs(p.cardsOf())
		p.cards.SetLead(nil)
		p.cards.View(c)
	default:
		p.viewLocalSongsTable(c, listW)
	}
}

// viewLocalSongsTable 画声学工作台本地歌曲表格（稳定 key = Track.ID，含格式/大小/目录/时长与显示/删除按钮）。
func (p *localPage) viewLocalSongsTable(c *ui.Context, listW float32) {
	cols := calcStudioTableCols(listW, 152, 108, 120)
	studioTableHeader(c, "localmusic:header", cols, studioHeadOpts{
		col3Label: "专辑 · 规格",
		col4Label: "目录",
	})

	// 保持 p.cards 滚动偏移同步（navbar_scrolled 读取）。
	p.cards.SetScroll(&p.scroll)

	// 铁律四：行身份按 Track.ID 预先装箱。
	p.table.Key = func(i int) any {
		if i < 0 || i >= len(p.rows) {
			return i
		}
		return p.rowKeys.At(i, p.rows[i].ID, func(id string) any { return id })
	}
	p.table.Selected = &p.sel
	p.tableSel.Clear()
	p.table.Selection = &p.tableSel

	if p.focusSink != nil {
		p.focusSink(localTableFocus{h: &p.table.Handle, sel: &p.sel})
	}

	ui.List(c, &p.table, len(p.rows)).
		Grow(1).FillWidth().
		FocusRing(p.sel < 0).
		HandleInput(func(ev ui.InputEvent) bool { p.keys.Input(ev); return false }).
		Rows(func(r ui.ListRow) {
			i := r.Index
			tr := p.rows[i]
			artist, album, title := parseLocalTrackMeta(tr)
			playable := tr.Playable()
			playing := p.isPlaying(tr)
			paused := playing && !p.app.IsPlaying(app.LocalItem(tr.Path))

			idxStr := strconv.Itoa(i + 1)
			if i+1 < 10 {
				idxStr = "0" + idxStr
			}
			sub := artist
			if !playable {
				sub = "这个格式我们放不了"
			}
			fmtTag := localFormatTag(tr.Format)
			col3 := album + " · " + fileSize(tr.Size)

			rd := studioRowData{
				Index:      idxStr,
				Title:      title,
				Artist:     sub,
				Duration:   durText(tr.Duration),
				LocalFmt:   fmtTag,
				Col3Text:   col3,
				Col4Text:   dirName(tr.Root),
				Playing:    playing,
				Paused:     paused,
				Chosen:     r.Selected(),
				Compact:    p.viewStyle() == list.ViewCompact,
				Dim:        !playable,
				ShowNext:   playable,
				ShowReveal: true,
				ShowDelete: !playing,
				Menu:       func(mn *ui.Menu) { p.buildLocalRowMenu(mn, i) },
			}
			rd.RowWire = func(row ui.Element) ui.Element {
				row = row.ContextMenu(func(mn *ui.Menu) { p.buildLocalRowMenu(mn, i) }).
					HandleInput(func(ev ui.InputEvent) bool {
						if ev.Kind == ui.InputPointerDown && ev.Button == 0 && ev.Clicks >= 2 && playable {
							p.playRow(i)
							return true
						}
						return false
					})
				return list.SelectedRow(row, c.Theme(), r.Selected(), row.Hovered(), p.keys.On() && list.Focused(c, &p.table))
			}

			var ev studioRowEvents
			ui.Row(c).Key("local-wrap:" + tr.ID).FillWidth().Children(func() {
				ev = studioTrackRow(c, "local-row:"+tr.ID, rd, cols)
			})
			switch {
			case ev.Play && playable:
				p.playRow(i)
			case ev.Next && playable && p.acts.PlayNext != nil:
				p.acts.PlayNext(app.LocalItem(tr.Path))
			case ev.Reveal:
				mygo.Shell.ShowItemInFolder(tr.Path)
			case ev.Delete && !playing:
				p.askTrack, p.askOpen = tr, true
			}
		}).
		TrackScroll(&p.scroll)
}

func (p *localPage) buildLocalRowMenu(m *ui.Menu, i int) {
	if i < 0 || i >= len(p.rows) {
		return
	}
	tr := p.rows[i]
	item := app.LocalItem(tr.Path)
	playable := tr.Playable()
	switch {
	case m.Item("立即播放").Disabled(!playable).Chosen():
		if p.acts.PlayNow != nil {
			p.acts.PlayNow(item)
		}
	case m.Item("从这一首往后听").Disabled(!playable).Chosen():
		p.playRow(i)
	case m.Item("下一首播放").Disabled(!playable).Chosen():
		if p.acts.PlayNext != nil {
			p.acts.PlayNext(item)
		}
	case m.Item("添加到队列").Disabled(!playable).Chosen():
		if p.acts.Add != nil {
			p.acts.Add([]app.Item{item})
		}
	case m.Item("在访达里显示").Chosen():
		mygo.Shell.ShowItemInFolder(tr.Path)
	}
	if !p.isPlaying(tr) {
		m.Separator()
		if m.Item(deleteRowLabel).Chosen() {
			p.askTrack, p.askOpen = tr, true
		}
	}
}

// ── 专辑墙 / 艺人 / 文件夹 分段视图 ─────────────────────────────────────────

func (p *localPage) viewLocalAlbums(c *ui.Context, st app.LocalMusicState, listW float32) {
	if len(p.rows) == 0 {
		p.viewEmpty(c, st)
		return
	}
	pl := tok.Of(c.Theme())
	albums := groupLocalAlbums(p.rows)
	cols := max(1, int((listW+space.Px14)/186))
	cardW := (listW - float32(cols-1)*space.Px14) / float32(cols)

	ui.Scroll(c).Key("local:albums:scroll").Grow(1).FillWidth().TrackScroll(&p.gridScroll).Children(func() {
		ui.Column(c).FillWidth().Gap(space.Px14).Padding(space.None, space.None, space.PageBottom, space.None).Children(func() {
			for rowStart := 0; rowStart < len(albums); rowStart += cols {
				end := min(rowStart+cols, len(albums))
				ui.Row(c).FillWidth().Gap(space.Px14).Children(func() {
					for _, alb := range albums[rowStart:end] {
						g := alb
						card := ui.ButtonBase(c).Key("local:alb:"+g.Name).Label("播放专辑 "+g.Name).
							Width(cardW).Padding(space.Px10).Radius(tok.R10).
							Background(pl.Surface).Border(1, pl.Line).Transition(motion.Fade)
						hot := card.Hovered()
						if hot {
							card = card.Border(1, pl.LineStrong)
						}
						card.Children(func() {
							ui.Column(c).FillWidth().Gap(space.Px8).Children(func() {
								covSide := cardW - 2*space.Px10
								ui.Box(c).Size(covSide, covSide).Radius(tok.R8).Background(pl.Surface2).
									AlignItems(ui.Center).Justify(ui.Center).Children(func() {
									ui.Icon(c, pud.Icon("disc")).FontSize(40).TextColor(pl.Text3)
									if hot {
										ui.Box(c).Absolute().Right(8).Bottom(8).Size(32, 32).Radius(tok.Pill).
											Background(pl.PrimaryBg).AlignItems(ui.Center).Justify(ui.Center).Children(func() {
											ui.Icon(c, pud.Icon("play")).FontSize(14).TextColor(pl.PrimaryFg)
										})
									}
								})
								ui.Text(c, g.Name).FontSize(scale.Font(c, scale.Size13)).FontWeight(600).
									TextColor(pl.Text).SingleLine().Ellipsis("…")
								ui.Row(c).FillWidth().AlignItems(ui.Center).Justify(ui.SpaceBetween).Gap(space.Px4).Children(func() {
									ui.Text(c, g.Artist+" · "+strconv.Itoa(len(g.Tracks))+" 首").
										FontSize(11.5).TextColor(pl.Text3).SingleLine().Ellipsis("…").Shrink(1)
									studioBadge(c, g.Format, studioBadgeLocal)
								})
							})
						})
						if card.Clicked() {
							p.playTracks(g.Tracks)
						}
					}
				})
			}
		})
	})
}

func (p *localPage) viewLocalArtists(c *ui.Context, st app.LocalMusicState, listW float32) {
	if len(p.rows) == 0 {
		p.viewEmpty(c, st)
		return
	}
	pl := tok.Of(c.Theme())
	artists := groupLocalArtists(p.rows)
	cols := max(1, int((listW+space.Px14)/210))
	cardW := (listW - float32(cols-1)*space.Px14) / float32(cols)

	ui.Scroll(c).Key("local:artists:scroll").Grow(1).FillWidth().TrackScroll(&p.gridScroll).Children(func() {
		ui.Column(c).FillWidth().Gap(space.Px14).Padding(space.None, space.None, space.PageBottom, space.None).Children(func() {
			for rowStart := 0; rowStart < len(artists); rowStart += cols {
				end := min(rowStart+cols, len(artists))
				ui.Row(c).FillWidth().Gap(space.Px14).Children(func() {
					for _, art := range artists[rowStart:end] {
						g := art
						card := ui.ButtonBase(c).Key("local:art:"+g.Name).Label("播放艺人 "+g.Name).
							Width(cardW).Padding(space.Px12).Radius(tok.R10).
							Background(pl.Surface).Border(1, pl.Line).Transition(motion.Fade)
						if card.Hovered() {
							card = card.Border(1, pl.LineStrong)
						}
						card.Children(func() {
							ui.Column(c).FillWidth().Gap(space.Px8).Children(func() {
								ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(space.Px10).Children(func() {
									pud.Avatar(c, g.Name, 44, pl.Accent, nil)
									ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(space.Px2).Children(func() {
										ui.Text(c, g.Name).FontSize(scale.Font(c, scale.Size13)).FontWeight(600).
											TextColor(pl.Text).SingleLine().Ellipsis("…")
										ui.Text(c, strconv.Itoa(len(g.Tracks))+" 首本地音频 · "+g.Format).
											FontSize(11.5).TextColor(pl.Text3).SingleLine().Ellipsis("…")
									})
								})
								if len(g.Tracks) > 0 {
									ui.Text(c, g.Tracks[0].Title).FontSize(11.5).TextColor(pl.Text2).
										SingleLine().Ellipsis("…")
								}
							})
						})
						if card.Clicked() {
							p.playTracks(g.Tracks)
						}
					}
				})
			}
		})
	})
}

func (p *localPage) viewLocalFolders(c *ui.Context, st app.LocalMusicState, _ float32) {
	groups := groupLocalFolders(st.Roots, p.rows)
	if len(groups) == 0 {
		p.viewEmpty(c, st)
		return
	}
	pl := tok.Of(c.Theme())
	ui.Scroll(c).Key("local:folders:scroll").Grow(1).FillWidth().TrackScroll(&p.gridScroll).Children(func() {
		ui.Column(c).FillWidth().Gap(space.Px12).Padding(space.None, space.None, space.PageBottom, space.None).Children(func() {
			for gi, grp := range groups {
				g := grp
				ui.Column(c).Key("local:folder:"+g.Root).FillWidth().Padding(space.Px14, space.Px16).
					Radius(tok.R14).Background(pl.Surface).Border(1, pl.Line).Gap(space.Px8).Children(func() {
					// 目录卡片头：等宽目录路径 + 文件数 + 播放此目录 + 移除此目录。
					ui.Row(c).FillWidth().Wrap().AlignItems(ui.Center).Justify(ui.SpaceBetween).Gap(space.Px8).Children(func() {
						ui.Row(c).Grow(1).Shrink(1).MinWidth(180).AlignItems(ui.Baseline).Gap(space.Px8).Children(func() {
							typo.Mono(ui.Text(c, g.Root)).FontSize(scale.Font(c, scale.Size13)).FontWeight(700).
								TextColor(pl.Text).SingleLine().Ellipsis("…").Shrink(1)
							typo.Mono(ui.Text(c, strconv.Itoa(len(g.Tracks))+" 首文件")).
								FontSize(scale.Font(c, scale.Size12)).TextColor(pl.Text3).SingleLine().Shrink(0)
						})
						ui.Row(c).AlignItems(ui.Center).Gap(space.Px6).Shrink(0).Children(func() {
							if pud.ButtonDisabled(c, "local:folder:play:"+strconv.Itoa(gi), pud.Ghost, pud.Sm, "播放此目录", "play", len(g.Tracks) == 0).Clicked() {
								p.playTracks(g.Tracks)
							}
							if p.tipWith(c, pud.IconBtn(c, "local:folder:rm:"+strconv.Itoa(gi), "x", "移除目录 "+g.Name, pud.IconOpts{Row: true}), "移除此目录").Clicked() {
								p.askRemoveRoot(g.Root)
							}
						})
					})

					if len(g.Tracks) == 0 {
						ui.Text(c, "该目录第一层暂未发现音频文件").FontSize(scale.Font(c, scale.Size12)).TextColor(pl.Text3)
						return
					}
					for _, tr := range g.Tracks {
						track := tr
						playing := p.isPlaying(track)
						row := ui.ButtonBase(c).Key("local:frow:"+track.ID).Label("播放 "+track.Title).
							FillWidth().Padding(space.Px6, space.Px8).Radius(tok.R6).Gap(space.Px10).AlignItems(ui.Center)
						if playing {
							row = row.Background(pl.ActiveBg)
						} else if row.Hovered() {
							row = row.Background(pl.Hover)
						}
						row.Children(func() {
							ui.Box(c).Size(32, 32).Radius(tok.R4).Background(pl.Surface2).Shrink(0).
								AlignItems(ui.Center).Justify(ui.Center).Children(func() {
								ui.Icon(c, pud.Icon("disc")).FontSize(15).TextColor(pl.Text3)
							})
							ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(space.Px2).Children(func() {
								tc := pl.Text
								if playing {
									tc = pl.AccentText
								}
								ui.Text(c, track.Title).FontSize(scale.Font(c, scale.Size13)).FontWeight(600).
									TextColor(tc).SingleLine().Ellipsis("…")
								typo.Mono(ui.Text(c, track.Path)).FontSize(11).TextColor(pl.Text3).
									SingleLine().Ellipsis("…")
							})
							studioBadge(c, localFormatTag(track.Format)+" · "+fileSize(track.Size), studioBadgeLocal)
						})
						if row.Clicked() && track.Playable() {
							p.playTracks([]localmusic.Track{track})
						}
					}
				})
			}
		})
	})
}

func (p *localPage) viewStyle() list.View {
	if p.displayView == nil {
		return list.ViewList
	}
	return p.displayView()
}

func (p *localPage) viewEmpty(c *ui.Context, st app.LocalMusicState) {
	e := localEmptyState(st)
	if len(st.Roots) == 0 {
		e.Action = &emptyAction{Label: "添加目录", Do: p.addDirectory}
	}
	drawEmpty(c, "local:empty", e, emptyPagePad)
}

func localEmptyState(st app.LocalMusicState) emptyState {
	if len(st.Roots) == 0 {
		return emptyState{
			Title: "还没有添加音乐目录",
			Hint:  "点下面的按钮选一个文件夹，它的第一层里的歌会出现在这里。",
			Icon:  iconEmptyDisk,
		}
	}
	return emptyState{
		Title: "这里没有音频文件",
		Hint: "这一页只列所选目录第一层里的音频文件（" +
			strings.Join(localmusic.Extensions, " ") + "），不会往子目录里翻。",
		Icon: iconEmptyDisk,
	}
}

func (p *localPage) trackIDAt(i int) string {
	if i < 0 || i >= len(p.rows) {
		return ""
	}
	return p.rows[i].ID
}

func indexOfTrackID(rows []localmusic.Track, id string) int {
	if id == "" {
		return -1
	}
	for i := range rows {
		if rows[i].ID == id {
			return i
		}
	}
	return -1
}

const localPlayIconLabel = "播放这首"

func (p *localPage) cardsOf() []list.Music {
	p.songs = p.songs[:0]
	p.texts = make(map[string]string, len(p.rows))
	for _, tr := range p.rows {
		p.texts[tr.ID] = localFormatTag(tr.Format) + " · " + fileSize(tr.Size)
		m := list.Music{
			ID:       tr.ID,
			Title:    tr.Title,
			Duration: tr.Duration,
			Item:     app.LocalItem(tr.Path),
		}
		if !tr.Playable() {
			m.Owner = "这个格式我们放不了"
		}
		p.songs = append(p.songs, m)
	}
	return p.songs
}

func (p *localPage) rowMenuExtra(m *ui.Menu, song list.Music) {
	idx := indexOfTrackID(p.rows, song.ID)
	if idx < 0 {
		return
	}
	tr := p.rows[idx]
	m.Separator()
	if m.Item("在访达里显示").Chosen() {
		mygo.Shell.ShowItemInFolder(tr.Path)
		return
	}
	if !p.isPlaying(tr) && m.Item(deleteRowLabel).Chosen() {
		p.askTrack, p.askOpen = tr, true
	}
}
