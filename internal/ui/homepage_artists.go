package ui

import "strings"

// hotArtists 从本周热榜提取前 6 位不重复的歌手/UP 主名，按 feed revision 缓存。
func (h *homePage) hotArtists() []string {
	if h.artistReady && h.artistRevision == h.feed.revision {
		return h.artists
	}
	h.artistReady, h.artistRevision = true, h.feed.revision
	h.artists = nil
	seen := make(map[string]bool)
	for _, song := range h.feed.sec[homeChart].songs {
		name := strings.TrimSpace(song.Owner)
		if name == "" || seen[name] {
			continue
		}
		seen[name] = true
		h.artists = append(h.artists, name)
		if len(h.artists) == 6 {
			break
		}
	}
	return h.artists
}
