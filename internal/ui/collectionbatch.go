// 歌单内容页的多选那一半：桌面 Cmd/Ctrl + Shift 快捷多选、浮动胶囊批量操作条、确认弹窗与批量动作。
//
// # 两条在这里才成立的规矩
//
//   - 🔴 **全选判定是严格长度相等**（`allSelected`），不是集合比较。
//   - **批量下载没挂上时不假装成功**，删除/下载/清空类操作一律走二次确认，绝不弱化。
package ui

import (
	"context"
	"log"
	"strconv"
	"sync"

	"github.com/ShellMonster/PudMusic/internal/app"
	"github.com/ShellMonster/PudMusic/internal/notice"
	"github.com/ShellMonster/PudMusic/internal/service/bili"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/list"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/motion"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/scale"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/shadow"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/space"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/tok"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/typo"
	"github.com/egoist/mygo/ui"
)

// ── 浮动胶囊批量操作条 ───────────────────────────────────────────────────────

// viewCollectionBatchBar 是底部高对比浮动胶囊批量条（对齐原型 `.batch-bar`）：
// 已选 N 首 · 全选 · 立即播放 · 下一首播放 · 收藏到歌单 · 批量下载 · 移除 · 取消。
//
// 当显式开启多选（`p.multi`）或通过 Cmd/Ctrl / Shift 直接选中曲目（`len(p.picked) > 0`）时出现。
//
// ⚠️ **「全选」的判定是严格长度相等**（`allSelected`），不是集合比较。
func (s *Shell) viewCollectionBatchBar(c *ui.Context, p *collectionPage, padX float32) {
	t := c.Theme()
	pl := tok.Of(t)
	chosen := len(p.picked)
	all := p.allSelected()
	info := s.app.Collection(p.ref)
	none := chosen == 0
	canRemove := p.ref.Type == bili.CollectionFavorite && s.collectionMine(info) && !info.Default

	// 页面级底部绝对定位浮动层：居中悬停在底部播放条上方，不参与曲目列表滚动流。
	// 外层容器 PassThrough，让胶囊两侧空白仍可透传点击与滚轮事件到底下列表。
	ui.Row(c).Key("collection-batch-wrap").Absolute().Left(0).Right(0).Bottom(space.Px16).
		PaddingX(padX).Justify(ui.Center).PassThrough().Children(func() {
		bar := ui.Row(c).Key("collection-batch-bar").Wrap().AlignItems(ui.Center).Gap(space.Px8).
			Padding(space.Px8, space.Px16).Radius(tok.Pill).
			Background(pl.PrimaryBg).TextColor(pl.PrimaryFg)
		bar = shadow.Pop(bar, t)
		bar.Children(func() {
			// 已选 N 首
			ui.Row(c).Gap(space.Px4).AlignItems(ui.Baseline).Children(func() {
				ui.Text(c, "已选").FontSize(scale.Font(c, scale.Size12)).FontWeight(600).TextColor(pl.PrimaryFg).SingleLine()
				typo.Mono(ui.Text(c, strconv.Itoa(chosen))).FontSize(scale.Font(c, scale.Size13)).FontWeight(700).TextColor(pl.PrimaryFg).SingleLine()
				ui.Text(c, "首").FontSize(scale.Font(c, scale.Size12)).FontWeight(600).TextColor(pl.PrimaryFg).SingleLine()
			})

			batchSep(c, pl)

			// 全选复选框（严格长度相等）
			ui.Row(c).Gap(space.Px4).AlignItems(ui.Center).Children(func() {
				if ui.Checkbox(c, &all, "").Label("全选").Changed() {
					s.toggleSelectAll(p, !p.allSelected())
				}
				ui.Text(c, "全选").FontSize(scale.Font(c, scale.Size12)).FontWeight(600).TextColor(pl.PrimaryFg).SingleLine()
			})

			batchSep(c, pl)

			pillBtn := func(key, label string, disabled, danger bool) ui.Element {
				b := ui.ButtonBase(c).Key(key).Label(label).Height(26).PaddingX(space.Px10).Radius(tok.Pill).
					AlignItems(ui.Center).Justify(ui.Center).Shrink(0).Disabled(disabled)
				fg := pl.PrimaryFg
				if danger {
					fg = ui.Hex("#FCA5A5")
					if !pl.Dark {
						fg = ui.Hex("#FCA5A5")
					} else {
						fg = pl.Err
					}
				}
				if b.Hovered() && !disabled {
					b = b.Background(ui.RGBA(128, 128, 128, 0.24))
				}
				if disabled {
					b = b.Opacity(0.45 / 0.5)
				}
				b = b.Transition(motion.Fade)
				b.Children(func() {
					ui.Text(c, label).FontSize(scale.Font(c, scale.Size12)).FontWeight(600).
						TextColor(fg).SingleLine()
				})
				return b
			}

			if pillBtn("batch:play-now", "立即播放", none, false).Clicked() {
				s.playCollectionPicked(p)
			}
			if pillBtn("batch:play-next", "下一首播放", none, false).Clicked() {
				s.playNextCollectionPicked(p)
			}
			if pillBtn("batch:fav", "收藏到歌单", none, false).Clicked() {
				s.favCollectionPicked(p)
			}
			dl := pillBtn("batch:dl", "批量下载", none || !s.app.DownloaderMounted(), false)
			if !s.app.DownloaderMounted() {
				dl = s.withTip(c, dl, "这个应用没把下载服务挂上")
			}
			if dl.Clicked() {
				s.askConfirm(p, confirmDownload, chosen, true)
			}
			if canRemove {
				if pillBtn("batch:del", "移除", none, true).Label("批量删除").Clicked() {
					s.askConfirm(p, confirmDelete, chosen, true)
				}
			}
			if pillBtn("batch:off", "取消", false, false).Clicked() {
				s.exitCollectionSelection(p)
			}
		})
	})
}

func batchSep(c *ui.Context, pl tok.Palette) {
	ui.Box(c).Size(1, 14).Background(pl.PrimaryFg.Alpha(0.24)).Shrink(0)
}

// playCollectionPicked 立即播放选中的曲目。
func (s *Shell) playCollectionPicked(p *collectionPage) {
	items, skipped := s.queueItemsOfMedias(p, s.pickedMedias(p))
	if len(items) == 0 {
		s.addToast("这几首都放不了或已失效", notice.Warning)
		return
	}
	if err := s.app.PlayFrom(items...); err != nil {
		s.addToast("放不了："+err.Error(), notice.Danger)
		return
	}
	s.addToast(collectionBatchToast("已开始播放选中的 "+strconv.Itoa(len(items))+" 首", skipped), notice.Success)
}

// playNextCollectionPicked 将选中的曲目按顺序插入到「下一首播放」位置。
func (s *Shell) playNextCollectionPicked(p *collectionPage) {
	items, skipped := s.queueItemsOfMedias(p, s.pickedMedias(p))
	if len(items) == 0 {
		s.addToast("这几首都放不了或已失效", notice.Warning)
		return
	}
	// 倒序插入到当前曲目之后，保持选中的播放顺序。
	for i := len(items) - 1; i >= 0; i-- {
		if err := s.app.EnqueueNext(items[i]); err != nil {
			s.addToast("加不进下一首："+err.Error(), notice.Danger)
			return
		}
	}
	s.addToast(collectionBatchToast("已将 "+strconv.Itoa(len(items))+" 首设为下一首播放", skipped), notice.Success)
}

// favCollectionPicked 打开收藏夹选择弹窗，将选中曲目收藏到歌单。
func (s *Shell) favCollectionPicked(p *collectionPage) {
	items, _ := s.queueItemsOfMedias(p, s.pickedMedias(p))
	if len(items) == 0 {
		s.addToast("这几首都收藏不了或已失效", notice.Warning)
		return
	}
	if len(items) > 1 {
		s.addToast("已打开首曲收藏弹窗（当前一次支持收藏单首）", notice.Plain)
	}
	s.openFolderSelect(items[0])
}

// enqueueCollectionPicked 把勾上的歌追加到队列末尾。
func (s *Shell) enqueueCollectionPicked(p *collectionPage) {
	items, skipped := s.queueItemsOfMedias(p, s.pickedMedias(p))
	if len(items) == 0 {
		s.addToast("这几首都放不了或已失效", notice.Warning)
		return
	}
	if err := s.app.Enqueue(items...); err != nil {
		s.addToast("加不进队列："+err.Error(), notice.Danger)
		return
	}
	s.addToast(collectionBatchToast("已加入 "+strconv.Itoa(len(items))+" 首", skipped), notice.Success)
}

// askConfirm 记下「这件事要用户点一下确定」。
func (s *Shell) askConfirm(p *collectionPage, kind confirmKind, count int, only bool) {
	s.askConfirmAbout(p, kind, count, only, "")
}

// askConfirmAbout 是上面那一个，额外带一句「动的是哪一个收藏夹」。
func (s *Shell) askConfirmAbout(p *collectionPage, kind confirmKind, count int, only bool, name string) {
	p.confirm = confirmRequest{kind: kind, count: count, only: only, open: true, name: name}
}

// confirmText 是一个确认框的三样字：标题、正文、确认按钮上写的那两个字。
func confirmText(req confirmRequest, mediaCount int) (title, what, button string) {
	switch req.kind {
	case confirmDownload:
		return "确认下载选中的 " + strconv.Itoa(req.count) + " 首吗？",
			"下载会占用磁盘和带宽。", "下载"
	case confirmDelete:
		return "确认删除选中的 " + strconv.Itoa(req.count) + " 首吗？",
			"这一下撤不回来。", "删除"
	case confirmClearInvalid:
		return "清掉「" + req.name + "」里的失效内容吗？",
			"已经失效的条目会从这个收藏夹里删掉，撤不回来。", "清除"
	case confirmDeleteFolder:
		return "删掉「" + req.name + "」吗？",
			"B 站上的这个收藏夹和里面的 " + strconv.Itoa(mediaCount) + " 首都会没，撤不回来。",
			"删除"
	case confirmForgetFolder:
		return "从侧栏移除「" + req.name + "」吗？",
			"B 站上的这个收藏夹不会动，只是在这儿不再显示它了。", "移除"
	}
	return "确认吗？", "", "确定"
}

// viewCollectionConfirm 是批量删除 / 批量下载、以及 ⋯ 菜单里那三件的二次确认。
func (s *Shell) viewCollectionConfirm(c *ui.Context, p *collectionPage) {
	if p.confirm.kind == confirmNone {
		return
	}
	req := p.confirm
	title, what, button := confirmText(req, s.app.Collection(p.ref).MediaCount)

	switch confirmModal(c, &p.confirm.open, confirmSpec{
		tone:    confirmToneOf(req.kind),
		title:   title,
		body:    what,
		confirm: button,
		cancel:  "取消",
	}) {
	case confirmAccepted:
		p.confirm.kind = confirmNone
		s.runConfirmed(p, req)
	case confirmCancelled:
		p.confirm.kind = confirmNone
	}
}

// confirmToneOf 是「这一件事该配哪一种确认框」。
func confirmToneOf(kind confirmKind) confirmTone {
	switch kind {
	case confirmDelete, confirmDeleteFolder:
		return toneDanger
	case confirmClearInvalid:
		return toneWarning
	}
	return tonePrimary
}

// runConfirmed 是用户在确认框上点了那一下之后做的事。
func (s *Shell) runConfirmed(p *collectionPage, req confirmRequest) {
	switch req.kind {
	case confirmDelete:
		s.startCollectionDelete(p)
	case confirmDownload:
		s.startCollectionDownload(p, req.only)
	case confirmClearInvalid:
		s.startCollectionClearInvalid(p)
	case confirmDeleteFolder:
		s.startCollectionDeleteFolder(p)
	case confirmForgetFolder:
		s.startCollectionForgetFolder(p)
	}
}

// ── 多选 ───────────────────────────────────────────────────────────────────

// toggleCollectionMulti 开 / 关显式多选态。
func (s *Shell) toggleCollectionMulti(p *collectionPage) {
	if p.multi {
		s.exitCollectionSelection(p)
		return
	}
	p.multi = true
	s.attachSelection(p)
}

// exitCollectionSelection 清空所有勾选并退出多选态。
func (s *Shell) exitCollectionSelection(p *collectionPage) {
	p.multi = false
	p.lastPickIdx = -1
	clear(p.picked)
	p.list.SetSelection(list.Selection{})
}

// attachSelection 把多选那一摊接线装到当前列表上。
func (s *Shell) attachSelection(p *collectionPage) {
	p.list.SetSelection(list.Selection{
		On:     func(i int) bool { return p.pickedAt(i) },
		Toggle: func(i int) { s.pickRow(p, i) },
	})
}

// pickedAt 报第 i 行勾上没有。
func (p *collectionPage) pickedAt(i int) bool {
	m, ok := p.list.List().At(i)
	if !ok {
		return false
	}
	return p.picked[m.ID]
}

// pickRow 点第 i 行的勾（按底层列表下标）。
func (s *Shell) pickRow(p *collectionPage, i int) {
	m, ok := p.list.List().At(i)
	if !ok {
		return
	}
	if p.picked[m.ID] {
		delete(p.picked, m.ID)
	} else {
		p.picked[m.ID] = true
		p.lastPickIdx = i
	}
}

// pickRowVisibleWithMods 处理曲目行上的 Cmd/Ctrl 单项多选与 Shift 区间多选。
// visible 是当前按界面排序显示的行切片，rowIdx 是用户点击的可见行号。
func (s *Shell) pickRowVisibleWithMods(p *collectionPage, visible []list.Music, rowIdx int, mods ui.Modifiers) bool {
	if rowIdx < 0 || rowIdx >= len(visible) {
		return false
	}
	switch {
	case mods&ui.Shift != 0:
		anchor := p.lastPickIdx
		if anchor < 0 || anchor >= len(visible) {
			anchor = 0
		}
		lo, hi := anchor, rowIdx
		if lo > hi {
			lo, hi = hi, lo
		}
		for i := lo; i <= hi; i++ {
			p.picked[visible[i].ID] = true
		}
		p.lastPickIdx = rowIdx
		return true
	case mods&(ui.Super|ui.Ctrl) != 0:
		id := visible[rowIdx].ID
		if p.picked[id] {
			delete(p.picked, id)
		} else {
			p.picked[id] = true
			p.lastPickIdx = rowIdx
		}
		return true
	}
	return false
}

// toggleSelectAll 全选 / 全不选。
func (s *Shell) toggleSelectAll(p *collectionPage, on bool) {
	l := p.list.List()
	if !on {
		clear(p.picked)
		p.lastPickIdx = -1
		return
	}
	for i := range l.Len() {
		if m, ok := l.At(i); ok {
			p.picked[m.ID] = true
		}
	}
}

// allSelected 报是不是**当前列表里的每一行都勾上了**（严格长度相等 + 逐行核对）。
func (p *collectionPage) allSelected() bool {
	l := p.list.List()
	n := l.Len()
	if n == 0 || len(p.picked) != n {
		return false
	}
	for i := range n {
		m, ok := l.At(i)
		if !ok || !p.picked[m.ID] {
			return false
		}
	}
	return true
}

// ── 动作 ───────────────────────────────────────────────────────────────────

// setCollectionFav 收藏 / 取消收藏。
func (s *Shell) setCollectionFav(p *collectionPage, fav bool) {
	what := "正在收藏…"
	if !fav {
		what = "正在取消收藏…"
	}
	s.addToast(what, notice.Plain)
	s.app.SetFavorite(p.ref, fav)
}

// startCollectionDelete 批量删除勾上的那些。
func (s *Shell) startCollectionDelete(p *collectionPage) {
	medias := s.pickedMedias(p)

	missing := len(p.picked) - len(medias)
	if missing > 0 {
		log.Printf("pudmusic: 勾了 %d 首却只找齐 %d 条完整信息，%d 首会被跳过",
			len(p.picked), len(medias), missing)
		s.addToast("有 "+strconv.Itoa(missing)+" 首查不到完整信息，这次先删其余的", notice.Warning)
	}
	if len(medias) == 0 {
		if missing == 0 {
			s.addToast("先勾几首再删", notice.Warning)
		}
		return
	}

	s.reloadCollection(p)

	ref := p.ref
	go func() {
		if err := s.app.RemoveMedias(context.Background(), ref, medias); err != nil {
			log.Printf("pudmusic: 从收藏夹里删内容失败：%v", err)
			s.addToast("删不掉："+bili.Friendly(err), notice.Danger)
			s.wake.invalidate()
		}
	}()
}

// startCollectionClearInvalid 让 B 站把这个收藏夹里失效的条目清掉。
func (s *Shell) startCollectionClearInvalid(p *collectionPage) {
	s.addToast("正在清除…", notice.Plain)
	s.app.ClearInvalidMedias(p.ref)
}

// startCollectionDeleteFolder 把 B 站上这个收藏夹删掉（连同里面的歌）。
func (s *Shell) startCollectionDeleteFolder(p *collectionPage) {
	ref, title := p.ref, collectionTitleText(p.ref.Type, s.app.Collection(p.ref))
	s.app.DeleteCollectionFolder(ref, title, func(msg string, ok bool, tone notice.Tone) {
		if !ok {
			s.sayFolderDone(msg, tone)
			return
		}
		s.leave.put(ref, msg, tone)
		s.wake.invalidate()
	})
}

// startCollectionForgetFolder 只把这一行从本地记录里拿掉。
func (s *Shell) startCollectionForgetFolder(p *collectionPage) {
	s.app.ForgetCollectionFolder(p.ref, collectionTitleText(p.ref.Type, s.app.Collection(p.ref)), s.sayFolderDone)
}

// pendingLeave 是「刚被删掉的那个容器，等下一帧走开」那个交接槽。
type pendingLeave struct {
	mu   sync.Mutex
	ref  app.CollectionRef
	msg  string
	tone notice.Tone
	have bool
}

func (l *pendingLeave) put(ref app.CollectionRef, msg string, tone notice.Tone) {
	l.mu.Lock()
	l.ref, l.msg, l.tone, l.have = ref, msg, tone, true
	l.mu.Unlock()
}

func (l *pendingLeave) take() (app.CollectionRef, string, notice.Tone, bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	ref, msg, tone, have := l.ref, l.msg, l.tone, l.have
	l.have = false
	return ref, msg, tone, have
}

func (s *Shell) takeLeave() {
	gone, msg, tone, ok := s.leave.take()
	if !ok {
		return
	}
	if s.collection != nil && s.collection.ref == gone {
		s.collection = nil
	}
	if s.router.Path() == collectionPath(gone.ID) {
		s.navigate("/empty")
	}
	if msg != "" {
		s.addToast(msg, tone)
	}
}

// startCollectionDownload 批量下载。
func (s *Shell) startCollectionDownload(p *collectionPage, only bool) {
	if !s.app.DownloaderMounted() {
		s.addToast("下载暂时用不了", notice.Danger)
		return
	}
	medias := s.pickedMedias(p)
	if !only {
		medias = s.allMedias(p)
	}
	if len(medias) == 0 {
		what := "勾上的"
		if !only {
			what = "这里"
		}
		s.addToast(what+"还没有可以下载的内容", notice.Warning)
		return
	}
	ref := p.ref
	go func() {
		err := s.app.DownloadMedias(context.Background(), ref, medias)
		tone := notice.Success
		if err != nil {
			tone = notice.Danger
		}
		s.addToast(downloadDoneText(err), tone)
		s.wake.invalidate()
	}()
}

// downloadDoneText 是批量下载跑完之后说的那句话。
func downloadDoneText(err error) string {
	switch {
	case err == nil:
		return "下载任务已添加"
	case app.DownloaderMissing(err):
		return "下载暂时用不了"
	}
	return err.Error()
}

// pickedMedias 是当前勾上的那些条目的完整信息，按列表里的顺序。
func (s *Shell) pickedMedias(p *collectionPage) []bili.Media {
	l := p.list.List()
	out := make([]bili.Media, 0, len(p.picked))
	for i := range l.Len() {
		m, ok := l.At(i)
		if !ok || !p.picked[m.ID] {
			continue
		}
		if raw, found := p.media.get(m.ID); found {
			out = append(out, raw)
		}
	}
	return out
}

// allMedias 是当前已经加载出来的全部条目。
func (s *Shell) allMedias(p *collectionPage) []bili.Media {
	l := p.list.List()
	out := make([]bili.Media, 0, l.Len())
	for i := range l.Len() {
		if m, ok := l.At(i); ok {
			if raw, found := p.media.get(m.ID); found {
				out = append(out, raw)
			}
		}
	}
	return out
}

// playWholeCollection 播放全部。
func (s *Shell) playWholeCollection(p *collectionPage) {
	items, skipped := s.queueItemsOfMedias(p, s.allMedias(p))
	if len(items) == 0 {
		if skipped > 0 {
			s.addToast("这里还没有可以播的歌（这一页的都放不了或已失效）", notice.Warning)
		} else {
			s.addToast("这里还没有可以播的歌", notice.Warning)
		}
		return
	}
	if err := s.app.PlayFrom(items...); err != nil {
		s.addToast("放不了："+err.Error(), notice.Danger)
		return
	}
	s.addToast(collectionBatchToast("已切换到 "+strconv.Itoa(len(items))+" 首，开始播放", skipped),
		notice.Success)
}

// addWholeCollectionToQueue 把已经加载出来的都追加到队列末尾。
func (s *Shell) addWholeCollectionToQueue(p *collectionPage) {
	items, skipped := s.queueItemsOfMedias(p, s.allMedias(p))
	if len(items) == 0 {
		if skipped > 0 {
			s.addToast("这里还没有可以加的歌（这一页的都放不了或已失效）", notice.Warning)
		} else {
			s.addToast("这里还没有可以加的歌", notice.Warning)
		}
		return
	}
	if err := s.app.Enqueue(items...); err != nil {
		s.addToast("加不进队列："+err.Error(), notice.Danger)
		return
	}
	if n := s.app.PlayMode().EnqueueNotice(); n != "" {
		s.addToast(n, notice.Success)
		return
	}
	s.addToast(collectionBatchToast("已加入 "+strconv.Itoa(len(items))+" 首", skipped),
		notice.Success)
}

func collectionBatchToast(ok string, skipped int) string {
	if skipped <= 0 {
		return ok
	}
	return ok + "（有 " + strconv.Itoa(skipped) + " 首放不了或已失效，没放进来）"
}

func (s *Shell) queueItemsOfMedias(p *collectionPage, medias []bili.Media) ([]app.Item, int) {
	items, skipped := app.QueueItemsOfMediasCounting(medias)
	s.stampGroupItems(p, items)
	return items, skipped
}

func (s *Shell) stampGroupItems(p *collectionPage, items []app.Item) {
	if p.ref.Type != bili.CollectionAlbum && p.ref.Type != bili.CollectionSeries {
		return
	}
	key := queueGroupKey(p.ref)
	if key == "" {
		return
	}
	title := s.app.Collection(p.ref).Title
	l := p.list.List()
	for i := range items {
		id := items[i].Identity()
		if id == "" {
			continue
		}
		for row := 0; row < l.Len(); row++ {
			m, ok := l.At(row)
			if !ok || m.Item.Identity() != id {
				continue
			}
			items[i].GroupKey = key
			items[i].GroupIndex = row + 1
			items[i].GroupCount = l.Len()
			items[i].GroupTitle = title
			break
		}
	}
}

func queueGroupKey(ref app.CollectionRef) string {
	switch ref.Type {
	case bili.CollectionAlbum:
		return "season:" + strconv.FormatInt(ref.ID, 10)
	case bili.CollectionSeries:
		return "series:" + strconv.FormatInt(ref.ID, 10)
	}
	return ""
}

func queueGroupTitle(items []app.Item) string {
	if len(items) == 0 {
		return ""
	}
	return items[0].GroupTitle
}

// reloadCollection 重新拉这一页：清掉勾选、清掉旧内容、从第一页重来。
func (s *Shell) reloadCollection(p *collectionPage) {
	clear(p.picked)
	p.lastPickIdx = -1
	p.tableSort = studioSortState{}
	p.media.reset()
	p.list = s.newCollectionList(p)
	p.listSort = p.sort
	p.list.Reload()
	p.leadSet = false
	if p.multi {
		s.attachSelection(p)
	}
}
