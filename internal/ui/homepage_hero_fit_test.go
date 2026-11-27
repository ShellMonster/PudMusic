// 探索首页响应式列数与双栏/堆叠切换测试。
package ui

import (
	"testing"
)

// TestHomeResponsiveStageBreakpoints 锁定快捷网格（820px）、16:10 推荐卡与双栏榜单（760px）断点。
func TestHomeResponsiveStageBreakpoints(t *testing.T) {
	if got := quickGridCols(900); got != 3 {
		t.Errorf("舞台 900 时 quickGridCols = %d，want 3", got)
	}
	if got := quickGridCols(819); got != 2 {
		t.Errorf("舞台 819 时 quickGridCols = %d，want 2", got)
	}
	if got := recGridCols(1128); got != 6 {
		t.Errorf("内宽 1128 时 recGridCols = %d，want 6", got)
	}
	if got := recGridCols(400); got != 2 {
		t.Errorf("内宽 400 时 recGridCols = %d，want 2", got)
	}
}

// TestHomeDualColumnSideBySideOnWideStage 锁定宽中心舞台下热榜与新歌速递左右并排展示。
func TestHomeDualColumnSideBySideOnWideStage(t *testing.T) {
	b := newTestShell(t, at(1360, 1200))
	b.s.home.SetSongs(homeSongsOf("推荐", 6), homeSongsOf("榜上", 6), homeSongsOf("新歌", 6), nil)
	homeFrame(b.tt)

	hot, ok := b.tt.Find("本周最热 Top")
	if !ok {
		t.Fatalf("找不到「本周最热 Top」，文字有 %q", b.tt.Texts())
	}
	news, ok := b.tt.Find("新歌速递")
	if !ok {
		t.Fatalf("找不到「新歌速递」，文字有 %q", b.tt.Texts())
	}
	if news.X <= hot.X+100 {
		t.Fatalf("宽舞台下双栏未并排：热榜 x=%.1f，新歌 x=%.1f", hot.X, news.X)
	}
	if diff := abs32(hot.Y - news.Y); diff > 6 {
		t.Fatalf("宽舞台下双栏顶边未对齐：热榜 y=%.1f，新歌 y=%.1f", hot.Y, news.Y)
	}
}
