// 本地音乐页的「按下去会发生什么」：两道确认框、播放/入队、导入文件、添加和移除目录。
//
// 🔴 铁律二照旧：这一段一次都不调 `SetTheme`。
package ui

import (
	"errors"
	"fmt"

	"github.com/ShellMonster/PudMusic/internal/app"
	"github.com/ShellMonster/PudMusic/internal/notice"
	"github.com/ShellMonster/PudMusic/internal/service/localmusic"
	"github.com/egoist/mygo/ui"
)

// ─────────────────────────────────────────────────────────────────────────────
// 两道确认
// ─────────────────────────────────────────────────────────────────────────────

// viewDeleteDialog 是删文件那道确认。
func (p *localPage) viewDeleteDialog(c *ui.Context) {
	tr := p.askTrack
	if tr.Path == "" {
		return
	}
	if confirmModal(c, &p.askOpen, confirmSpec{
		tone:    toneDanger,
		title:   deleteDialogTitle,
		body:    deleteDialogBody,
		detail:  tr.Path,
		confirm: deleteConfirmLabel,
		cancel:  deleteCancelLabel,
	}) == confirmAccepted {
		p.deleteTrack(tr)
	}
	if !p.askOpen {
		p.askTrack = localmusic.Track{}
	}
}

// viewRemoveDirDialog 是移除目录那道确认。
func (p *localPage) viewRemoveDirDialog(c *ui.Context) {
	dir := p.rmPath
	if dir == "" {
		return
	}
	if confirmModal(c, &p.rmOpen, confirmSpec{
		tone:    toneWarning,
		title:   removeDirTitle,
		body:    removeDirBody,
		detail:  dir,
		confirm: "移除",
		cancel:  deleteCancelLabel,
	}) == confirmAccepted {
		p.removeRoot(dir)
		p.dirLabel = allDirs
	}
	if !p.rmOpen {
		p.rmPath = ""
	}
}

// deleteTrack 真的移进系统废纸篓。
func (p *localPage) deleteTrack(tr localmusic.Track) {
	err := p.app.DeleteLocalTrack(tr.ID)
	if err != nil {
		if errors.Is(err, localmusic.ErrMissing) {
			p.say("「"+tr.Title+"」已经不在了", notice.Warning)
			return
		}
		p.say("文件未删除："+err.Error(), notice.Danger)
		return
	}
	p.say("已移到系统废纸篓「"+tr.Title+"」", notice.Success)
}

// ─────────────────────────────────────────────────────────────────────────────
// 操作
// ─────────────────────────────────────────────────────────────────────────────

// playAll 从当前筛选出来的第一首开始播，把队列换成整批。
func (p *localPage) playAll() {
	if len(p.rows) == 0 {
		return
	}
	p.playRow(0)
}

// playRow 把队列换成第 i 首往后的那一段并从第 i 首开始播。
func (p *localPage) playRow(i int) {
	if i < 0 || i >= len(p.rows) {
		return
	}
	p.acts.Play(p.itemsOf(p.rows[i:]))
}

// playTracks 播放指定一组本地曲目（专辑墙 / 艺人 / 文件夹卡片）。
func (p *localPage) playTracks(tracks []localmusic.Track) {
	if len(tracks) == 0 {
		return
	}
	p.acts.Play(p.itemsOf(tracks))
}

// queueAll 把当前筛选出来的整批追加到队列末尾。
func (p *localPage) queueAll() {
	if len(p.rows) == 0 {
		return
	}
	p.acts.Add(p.itemsOf(p.rows))
	p.say(fmt.Sprintf("已把 %d 首加进播放队列", len(p.rows)), notice.Success)
}

// itemsOf 把若干项变成播放队列要的条目。
func (p *localPage) itemsOf(rows []localmusic.Track) []app.Item {
	out := make([]app.Item, len(rows))
	for i, tr := range rows {
		out[i] = app.LocalItem(tr.Path)
	}
	return out
}

// importFiles 弹系统框选择音频文件导入本地曲库（后台 goroutine 调对话框，防阻塞主线程）。
func (p *localPage) importFiles() {
	if p.pickFiles == nil || p.onDrop == nil {
		p.addDirectory()
		return
	}
	go func() {
		paths, err := p.pickFiles()
		if err != nil {
			p.say("选不了文件："+err.Error(), notice.Danger)
			return
		}
		if len(paths) == 0 {
			return
		}
		p.onDrop(paths)
	}()
}

// addDirectory 弹系统框选一个文件夹，加进设置。
func (p *localPage) addDirectory() {
	go func() {
		dir, err := p.pickDir()
		if err != nil {
			p.say("选不了目录："+err.Error(), notice.Danger)
			return
		}
		if dir == "" {
			return
		}
		p.addRoot(dir)
	}()
}

// addRoot 把一个目录加进设置里；已经在了就说一句，不重复加。
func (p *localPage) addRoot(dir string) {
	cur := p.app.SettingsSnapshot().LocalMusicDirs
	for _, have := range cur {
		if have == dir {
			p.say("这个目录已经在里面了", notice.Plain)
			return
		}
	}
	if p.app.SettingsReadOnly() {
		p.say("设置只读，加不了目录", notice.Danger)
		return
	}
	next := append(append([]string(nil), cur...), dir)
	if _, err := p.app.UpdateSettings(func(s *app.Settings) {
		s.LocalMusicDirs = next
	}); err != nil {
		p.say("存不住这个目录："+err.Error(), notice.Danger)
		return
	}
	p.say("已添加「"+dirName(dir)+"」，正在扫描", notice.Success)
}

// askRemoveDir 记下当前筛选目录并打开确认。
func (p *localPage) askRemoveDir() {
	p.askRemoveRoot(p.currentRoot(p.app.LocalMusicState().Roots))
}

// askRemoveRoot 记下指定要移的目录并打开确认（不会删除本地文件）。
func (p *localPage) askRemoveRoot(dir string) {
	if dir == "" {
		return
	}
	p.rmPath, p.rmOpen = dir, true
}

// removeRoot 把一个目录从设置里拿掉。一个文件都不删。
func (p *localPage) removeRoot(dir string) {
	cur := p.app.SettingsSnapshot().LocalMusicDirs
	next := make([]string, 0, len(cur))
	for _, have := range cur {
		if have != dir {
			next = append(next, have)
		}
	}
	if p.app.SettingsReadOnly() {
		p.say("设置只读，移不了目录", notice.Danger)
		return
	}
	if _, err := p.app.UpdateSettings(func(s *app.Settings) {
		s.LocalMusicDirs = next
	}); err != nil {
		p.say("存不住这次修改："+err.Error(), notice.Danger)
		return
	}
	p.say("已从列表里移除「"+dirName(dir)+"」，文件一个没动", notice.Success)
}

func (p *localPage) say(text string, tone notice.Tone) {
	if p.notify != nil {
		p.notify(text, tone)
	}
}
