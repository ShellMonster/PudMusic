package ui

import (
	"testing"
	"time"

	"github.com/ShellMonster/PudMusic/internal/app"
	"github.com/egoist/mygo/ui"
)

// TestQuickContinueCardShowsLongTitleClippedWithinCard 锁定快捷续播卡 1 显示当前歌曲进度且长歌名不会撑破卡片宽。
func TestQuickContinueCardShowsLongTitleClippedWithinCard(t *testing.T) {
	const name = "一首标题特别特别特别特别特别特别特别特别特别特别特别特别长的歌曲"
	wantLabel := "继续 · " + name

	b := newTestShell(t, at(1200, 320), withView(func(s *Shell) func(*ui.Context) {
		return func(c *ui.Context) {
			s.applyFrameTheme(c)
			in := pageInput{
				HasCurrent: true,
				Current:    app.Item{Bvid: "BV1resume", Title: name, Artist: "测试歌手"},
			}
			in.Playback.Title = name
			in.Playback.Artist = "测试歌手"
			in.Playback.Position = 37 * time.Second
			in.Playback.Duration = 200 * time.Second
			s.home.day = c.Now()
			s.home.weekSub = homeWeekSummary(14*time.Hour + 36*time.Minute)
			s.home.viewQuickSection(c, s, 960, 908, in)
		}
	}))
	for range 3 {
		b.tt.Frame()
	}

	r, ok := b.tt.Find(wantLabel)
	if !ok {
		t.Fatalf("快捷续播卡没有画出来，文字有 %q", b.tt.Texts())
	}
	// 3 列布局下每张卡宽约 (908-20)/3 ≈ 296，绝不能被长歌名撑宽。
	if r.W > 305 {
		t.Fatalf("长标题撑破了快捷续播卡宽度：w=%.1f", r.W)
	}
	if !b.tt.HasText("测试歌手 · 0:37") {
		t.Fatalf("快捷续播卡缺少歌手与当前进度副题，文字有 %q", b.tt.Texts())
	}
}
