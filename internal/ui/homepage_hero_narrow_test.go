package ui

import "testing"

// TestNarrowHomeStacksDualPanelsAndShowsQuickGrid 锁定窄窗口下快捷区切为 2 列、双栏榜单纵向堆叠且正常渲染。
func TestNarrowHomeStacksDualPanelsAndShowsQuickGrid(t *testing.T) {
	b := newTestShell(t, at(760, 1400))
	b.s.home.SetSongs(homeSongsOf("推荐", 6), homeSongsOf("榜上", 6), homeSongsOf("新歌", 6), nil)
	homeFrame(b.tt)

	if !b.tt.HasText("快速续播与常听") || !b.tt.HasText("精选音乐推荐") {
		t.Fatalf("窄窗口缺少探索首页分区标题：%q", b.tt.Texts())
	}
	hot, ok := b.tt.Find("本周最热 Top")
	if !ok {
		t.Fatalf("窄窗口找不到「本周最热 Top」：%q", b.tt.Texts())
	}
	news, ok := b.tt.Find("新歌速递")
	if !ok {
		t.Fatalf("窄窗口找不到「新歌速递」：%q", b.tt.Texts())
	}
	if news.Y <= hot.Y+100 {
		t.Fatalf("窄窗口下双栏没有纵向堆叠：热榜 y=%.1f，新歌 y=%.1f", hot.Y, news.Y)
	}
}
