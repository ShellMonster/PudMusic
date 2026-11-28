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

// TestHomeLayoutUpdatesImmediatelyOnInspectorToggle 锁定宽窗切换停靠式右侧工作栏开/关时，
// 探索首页在切换后的第一帧即按当前中心舞台宽度重排（回归：曾优先返回上一帧滞后的 contentW）。
func TestHomeLayoutUpdatesImmediatelyOnInspectorToggle(t *testing.T) {
	// 1280 - 236(侧栏) = 1044 >= 760（默认收起态双栏并排）；展开停靠工作栏（320）后为 724 < 760（纵向堆叠）。
	b := newTestShell(t, at(1280, 1400))
	s, tt := b.s, b.tt
	s.home.SetSongs(homeSongsOf("推荐", 6), homeSongsOf("榜上", 6), homeSongsOf("新歌", 6), nil)
	homeFrame(tt)

	if s.inspectorOpen || s.inspectorDrawnW != 0 {
		t.Fatalf("1280 宽窗默认启动右侧工作栏应收起：open=%v drawnW=%.0f", s.inspectorOpen, s.inspectorDrawnW)
	}
	hot, ok := tt.Find("本周最热 Top")
	if !ok {
		t.Fatalf("默认收起工作栏时找不到「本周最热 Top」：%q", tt.Texts())
	}
	news, ok := tt.Find("新歌速递")
	if !ok {
		t.Fatalf("默认收起工作栏时找不到「新歌速递」：%q", tt.Texts())
	}
	if news.X <= hot.X+100 || abs32(hot.Y-news.Y) > 6 {
		t.Fatalf("默认收起工作栏（全宽舞台）时双栏应左右并排：热榜 (%.1f, %.1f)，新歌 (%.1f, %.1f)", hot.X, hot.Y, news.X, news.Y)
	}

	// 展开停靠工作栏：下一帧必须立即切到纵向堆叠，不能继续沿用上一帧滞后的 1044px contentW。
	s.setInspectorTab(s.inspectorTab)
	tt.Frame()
	if !s.inspectorOpen || s.inspectorDrawnW == 0 {
		t.Fatalf("展开后工作栏未停靠：open=%v drawnW=%.0f", s.inspectorOpen, s.inspectorDrawnW)
	}
	hot, ok = tt.Find("本周最热 Top")
	if !ok {
		t.Fatalf("展开工作栏后找不到「本周最热 Top」：%q", tt.Texts())
	}
	news, ok = tt.Find("新歌速递")
	if !ok {
		t.Fatalf("展开工作栏后找不到「新歌速递」：%q", tt.Texts())
	}
	if news.Y <= hot.Y+100 {
		t.Fatalf("展开工作栏（窄舞台 724px）后首帧未立即切到纵向堆叠：热榜 (%.1f, %.1f)，新歌 (%.1f, %.1f)", hot.X, hot.Y, news.X, news.Y)
	}

	// 收起停靠工作栏：下一帧必须立即切回左右双栏，不能继续沿用上一帧滞后的 724px contentW。
	if err := tt.Click(inspectorCloseLabel); err != nil {
		t.Fatalf("点不到「%s」：%v", inspectorCloseLabel, err)
	}
	tt.Frame()
	if s.inspectorOpen || s.inspectorDrawnW != 0 {
		t.Fatalf("收起后工作栏未关闭：open=%v drawnW=%.0f", s.inspectorOpen, s.inspectorDrawnW)
	}
	hot, ok = tt.Find("本周最热 Top")
	if !ok {
		t.Fatalf("收起工作栏后找不到「本周最热 Top」：%q", tt.Texts())
	}
	news, ok = tt.Find("新歌速递")
	if !ok {
		t.Fatalf("收起工作栏后找不到「新歌速递」：%q", tt.Texts())
	}
	if news.X <= hot.X+100 || abs32(hot.Y-news.Y) > 6 {
		t.Fatalf("收起工作栏后首帧未立即切回双栏并排：热榜 (%.1f, %.1f)，新歌 (%.1f, %.1f)", hot.X, hot.Y, news.X, news.Y)
	}

	// 再次展开停靠工作栏：下一帧必须立即切回纵向堆叠，不能沿用上一帧滞后的 1044px contentW。
	s.setInspectorTab(s.inspectorTab)
	tt.Frame()
	if !s.inspectorOpen || s.inspectorDrawnW == 0 {
		t.Fatalf("重新展开后工作栏未停靠：open=%v drawnW=%.0f", s.inspectorOpen, s.inspectorDrawnW)
	}
	hot, ok = tt.Find("本周最热 Top")
	if !ok {
		t.Fatalf("重新展开工作栏后找不到「本周最热 Top」：%q", tt.Texts())
	}
	news, ok = tt.Find("新歌速递")
	if !ok {
		t.Fatalf("重新展开工作栏后找不到「新歌速递」：%q", tt.Texts())
	}
	if news.Y <= hot.Y+100 {
		t.Fatalf("重新展开工作栏后首帧未立即切回纵向堆叠：热榜 (%.1f, %.1f)，新歌 (%.1f, %.1f)", hot.X, hot.Y, news.X, news.Y)
	}
}
