// 本地音乐页的筛选、元数据分组（专辑墙 / 艺人 / 文件夹）、格式化与逐窗口唤醒句柄。
package ui

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/ShellMonster/PudMusic/internal/service/localmusic"
	"github.com/egoist/mygo/ui"
)

// ─────────────────────────────────────────────────────────────────────────────
// 筛选、元数据解析与分组
// ─────────────────────────────────────────────────────────────────────────────

// filter 按目录和关键词筛一遍（匹配标题、解析出的艺人、所在目录名与格式）。
func (p *localPage) filter(in []localmusic.Track, roots []string) []localmusic.Track {
	kw := strings.ToLower(strings.TrimSpace(p.search))
	dir := p.currentRoot(roots)
	if dir == "" && kw == "" {
		return in
	}
	out := make([]localmusic.Track, 0, len(in))
	for _, tr := range in {
		if dir != "" && tr.Root != dir {
			continue
		}
		if kw != "" {
			artist, album, _ := parseLocalTrackMeta(tr)
			hay := strings.ToLower(tr.Title + " " + artist + " " + album + " " + tr.Format)
			if !strings.Contains(hay, kw) {
				continue
			}
		}
		out = append(out, tr)
	}
	return out
}

// parseLocalTrackMeta 从本地音频轨道提取艺人、专辑与展示标题。
// 当标签不完整（`localmusic.Track` 只有 Title 与 Root）时做优雅回退：
//   - 若标题形如「艺人 - 歌名」或「艺人 – 歌名」，拆分出艺人名与纯净标题；
//   - 否则艺人回退为「未知艺人」，标题原样展示；
//   - 专辑名回退为所属目录显示名（目录名为空时回退「本地曲库」）。
func parseLocalTrackMeta(tr localmusic.Track) (artist, album, cleanTitle string) {
	cleanTitle = strings.TrimSpace(tr.Title)
	artist = "未知艺人"
	for _, sep := range []string{" - ", " – ", " — "} {
		if a, t, ok := strings.Cut(cleanTitle, sep); ok {
			a = strings.TrimSpace(a)
			t = strings.TrimSpace(t)
			if a != "" && t != "" {
				artist = a
				cleanTitle = t
				break
			}
		}
	}
	album = dirName(tr.Root)
	if album == "" {
		album = "本地曲库"
	}
	return artist, album, cleanTitle
}

// localFormatTag 返回大写的音频格式标签（如 ".flac" -> "FLAC"）。
func localFormatTag(ext string) string {
	s := strings.ToUpper(strings.TrimPrefix(strings.TrimSpace(ext), "."))
	if s == "" {
		return "AUDIO"
	}
	return s
}

// localAlbumGroup 是「专辑墙」里的一张专辑分组。
type localAlbumGroup struct {
	Name     string
	Artist   string
	Format   string
	Tracks   []localmusic.Track
	TotalDur time.Duration
}

// groupLocalAlbums 把本地曲目按专辑（目录/标签）聚合成确定序的卡片组。
func groupLocalAlbums(tracks []localmusic.Track) []localAlbumGroup {
	byName := map[string]*localAlbumGroup{}
	var order []string
	for _, tr := range tracks {
		artist, album, _ := parseLocalTrackMeta(tr)
		g, ok := byName[album]
		if !ok {
			g = &localAlbumGroup{
				Name:   album,
				Artist: artist,
				Format: localFormatTag(tr.Format),
			}
			byName[album] = g
			order = append(order, album)
		} else if g.Artist != artist && g.Artist != "多位艺人" {
			g.Artist = "多位艺人"
		}
		g.Tracks = append(g.Tracks, tr)
		g.TotalDur += tr.Duration
	}
	slices.Sort(order)
	out := make([]localAlbumGroup, 0, len(order))
	for _, k := range order {
		out = append(out, *byName[k])
	}
	return out
}

// localArtistGroup 是「艺人」视图里的一位艺人分组。
type localArtistGroup struct {
	Name   string
	Format string
	Tracks []localmusic.Track
}

// groupLocalArtists 把本地曲目按艺人聚合成确定序的卡片组。
func groupLocalArtists(tracks []localmusic.Track) []localArtistGroup {
	byName := map[string]*localArtistGroup{}
	var order []string
	for _, tr := range tracks {
		artist, _, _ := parseLocalTrackMeta(tr)
		g, ok := byName[artist]
		if !ok {
			g = &localArtistGroup{
				Name:   artist,
				Format: localFormatTag(tr.Format),
			}
			byName[artist] = g
			order = append(order, artist)
		}
		g.Tracks = append(g.Tracks, tr)
	}
	slices.Sort(order)
	out := make([]localArtistGroup, 0, len(order))
	for _, k := range order {
		out = append(out, *byName[k])
	}
	return out
}

// localFolderGroup 是「文件夹」视图里的一个监控目录分组。
type localFolderGroup struct {
	Root   string
	Name   string
	Tracks []localmusic.Track
}

// groupLocalFolders 按监控根目录分组（保留已配置但暂无音频的目录，便于用户看到并移除）。
func groupLocalFolders(roots []string, tracks []localmusic.Track) []localFolderGroup {
	byRoot := map[string]*localFolderGroup{}
	var order []string
	for _, r := range roots {
		if r == "" {
			continue
		}
		if _, ok := byRoot[r]; !ok {
			byRoot[r] = &localFolderGroup{Root: r, Name: dirName(r)}
			order = append(order, r)
		}
	}
	for _, tr := range tracks {
		r := tr.Root
		g, ok := byRoot[r]
		if !ok {
			g = &localFolderGroup{Root: r, Name: dirName(r)}
			byRoot[r] = g
			order = append(order, r)
		}
		g.Tracks = append(g.Tracks, tr)
	}
	out := make([]localFolderGroup, 0, len(order))
	for _, r := range order {
		out = append(out, *byRoot[r])
	}
	return out
}

// currentRoot 把当前选中的那个显示名换回路径。没选具体目录时给空串。
func (p *localPage) currentRoot(roots []string) string {
	if p.dirLabel == allDirs {
		return ""
	}
	labels := dirLabels(roots)
	for i, r := range roots {
		if labels[i+1] == p.dirLabel {
			return r
		}
	}
	return ""
}

// dirLabels 是目录筛选的选项：先「全部目录」，然后每个根的唯一显示名。
func dirLabels(roots []string) []string {
	out := make([]string, 0, len(roots)+1)
	out = append(out, allDirs)
	for _, r := range roots {
		segs := pathSegments(r)
		label := ""
		for n := 1; n <= len(segs); n++ {
			if cand := strings.Join(segs[len(segs)-n:], "/"); !slices.Contains(out, cand) {
				label = cand
				break
			}
		}
		if label == "" {
			for n := 2; ; n++ {
				if cand := fmt.Sprintf("%s (%d)", strings.Join(segs, "/"), n); !slices.Contains(out, cand) {
					label = cand
					break
				}
			}
		}
		out = append(out, label)
	}
	return out
}

func pathSegments(dir string) []string {
	raw := strings.FieldsFunc(dir, func(r rune) bool { return r == '/' || r == '\\' })
	out := raw[:0]
	for _, seg := range raw {
		if seg != "" && seg != "." {
			out = append(out, seg)
		}
	}
	if len(out) == 0 {
		return []string{dir}
	}
	return out
}

func dirName(dir string) string {
	trimmed := strings.TrimRight(dir, `/\`)
	if trimmed == "" {
		return dir
	}
	if i := strings.LastIndexAny(trimmed, `/\`); i >= 0 {
		return trimmed[i+1:]
	}
	return trimmed
}

func durText(d time.Duration) string {
	if d <= 0 {
		return "-"
	}
	total := int(d.Round(time.Second) / time.Second)
	h, m, sec := total/3600, total/60%60, total%60
	if h > 0 {
		return fmt.Sprintf("%d:%02d:%02d", h, m, sec)
	}
	return fmt.Sprintf("%d:%02d", m, sec)
}

func createdText(t time.Time) string {
	if t.IsZero() {
		return "-"
	}
	return t.Format("2006-01-02")
}

func unplayableFormats(tracks []localmusic.Track) []string {
	var out []string
	for _, tr := range tracks {
		if tr.Playable() || slices.Contains(out, tr.Format) {
			continue
		}
		out = append(out, tr.Format)
	}
	slices.Sort(out)
	return out
}

func (p *localPage) isPlaying(tr localmusic.Track) bool {
	cur, ok := p.app.Queue().Current()
	if !ok {
		return false
	}
	return cur.Source == "local" && cur.Path == tr.Path
}

// ─────────────────────────────────────────────────────────────────────────────
// 唤醒
// ─────────────────────────────────────────────────────────────────────────────

func (p *localPage) setWake(svc ui.Services) {
	wake := svc.Invalidate

	p.wakeMu.Lock()
	defer p.wakeMu.Unlock()
	p.frame++
	for i := range p.wakes {
		if p.wakes[i].svc == svc {
			p.wakes[i].wake, p.wakes[i].seen = wake, p.frame
			return
		}
	}
	if len(p.wakes) >= maxLocalWakes {
		oldest := 0
		for i := range p.wakes {
			if p.wakes[i].seen < p.wakes[oldest].seen {
				oldest = i
			}
		}
		p.wakes = append(p.wakes[:oldest], p.wakes[oldest+1:]...)
	}
	p.wakes = append(p.wakes, localWake{svc: svc, wake: wake, seen: p.frame})
}

func (p *localPage) invalidate() {
	p.wakeMu.Lock()
	wakes := slices.Clone(p.wakes)
	p.wakeMu.Unlock()

	for _, w := range wakes {
		if w.wake != nil {
			w.wake()
		}
	}
}
