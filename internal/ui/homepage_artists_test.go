package ui

import (
	"testing"

	"github.com/ShellMonster/PudMusic/internal/app"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/list"
)

// TestHotArtistsDeduplicatesAndCapsAtSix 锁定热榜歌手去重与上限 6 位。
func TestHotArtistsDeduplicatesAndCapsAtSix(t *testing.T) {
	h := &homePage{}
	h.SetSongs(nil, []list.Music{
		{ID: "1", Owner: "陈奕迅", Item: app.Item{Bvid: "BV1"}},
		{ID: "2", Owner: "陈奕迅", Item: app.Item{Bvid: "BV2"}},
		{ID: "3", Owner: "王菲", Item: app.Item{Bvid: "BV3"}},
		{ID: "4", Owner: "周杰伦", Item: app.Item{Bvid: "BV4"}},
		{ID: "5", Owner: "林俊杰", Item: app.Item{Bvid: "BV5"}},
		{ID: "6", Owner: "米津玄师", Item: app.Item{Bvid: "BV6"}},
		{ID: "7", Owner: "YOASOBI", Item: app.Item{Bvid: "BV7"}},
		{ID: "8", Owner: "宇多田光", Item: app.Item{Bvid: "BV8"}},
	}, nil, nil)
	got := h.hotArtists()
	if len(got) != 6 || got[0] != "陈奕迅" || got[1] != "王菲" {
		t.Fatalf("hotArtists = %v，want 前 6 位去重歌手", got)
	}
}

// TestHomePartialSectionLoadingKeepsReadySectionsVisible 锁定局部板块加载中时，其余已落地板块照常展示且不崩溃。
func TestHomePartialSectionLoadingKeepsReadySectionsVisible(t *testing.T) {
	b := newTestShell(t, at(1280, 1200))
	h := b.s.home
	h.loads.mounted = func() bool { return true }
	h.SetSongs(homeSongsOf("推荐", 6), nil, nil, nil)
	h.feed.sec[homeChart] = homeSection{started: true, loading: true}
	h.feed.sec[homeNew] = homeSection{started: true, loading: true}
	homeFrame(b.tt)

	if !b.tt.HasText("推荐 1") {
		t.Fatalf("每日推荐已落地但未展示：%q", b.tt.Texts())
	}
	if !b.tt.HasText("本周最热 Top") || !b.tt.HasText("新歌速递") {
		t.Fatalf("加载中的双栏面板标题缺失：%q", b.tt.Texts())
	}
}
