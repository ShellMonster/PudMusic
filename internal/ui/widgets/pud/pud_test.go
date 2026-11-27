package pud

import (
	"testing"

	"github.com/ShellMonster/PudMusic/internal/ui/widgets/tok"
	"github.com/egoist/mygo/ui"
)

// TestGridColsStepDownWithTheWindowWidth：6 / 5 / 4 / 2 列（原型 `.card-grid` 的 `max-width` 媒体查询，
// 按窗口宽）；视频网格 4 / 3 / 1 列。
func TestGridColsStepDownWithTheWindowWidth(t *testing.T) {
	for _, c := range []struct {
		w    float32
		want int
	}{{1600, 6}, {1281, 6}, {1280, 5}, {1200, 5}, {1181, 5}, {1180, 4}, {761, 4}, {760, 2}, {0, 2}} {
		if got := GridCols(c.w); got != c.want {
			t.Errorf("窗口 %.0f：%d 列，want %d", c.w, got, c.want)
		}
	}
	for _, c := range []struct {
		w    float32
		want int
	}{{1600, 4}, {1181, 4}, {1180, 3}, {761, 3}, {760, 1}, {0, 1}} {
		if got := VideoGridCols(c.w); got != c.want {
			t.Errorf("窗口 %.0f：视频 %d 列，want %d", c.w, got, c.want)
		}
	}
	if got := CellWidth(1020, 6, 24); got != 150 {
		t.Errorf("CellWidth(1020, 6, 24) = %v，want 150", got)
	}
}

// TestTrackColumnsFillTheRow：三列弹性列加固定列（40 / 88 / 56 / 96）和 16 的缝刚好铺满
// 列表宽；窄内容区去掉「专辑」那一列。
func TestTrackColumnsFillTheRow(t *testing.T) {
	for _, w := range []float32{1020, 1100, 980, 700} {
		main, album, owner := trackCols(w)
		n := 7
		if album == 0 {
			n = 6
		}
		sum := 2*rowPadX + colIdx + main + album + owner + colPlays + colDur + colAct + float32(n-1)*colGap
		if w >= 700 && (sum < w-1 || sum > w+1) {
			t.Errorf("列表宽 %.0f：各列加起来 %.1f", w, sum)
		}
	}
	if _, album, _ := trackCols(800); album != 0 {
		t.Errorf("列表宽 800 + 页边距（< %d）还画着专辑列", HideAlbumBelow)
	}
	if _, album, _ := trackCols(1020); album == 0 {
		t.Error("列表宽 1020 却没有专辑列")
	}
}

// TestPrimaryButtonUsesPrimaryBgAcrossAccents 锁住主控按钮在 neutral 下使用高对比墨黑/纯白，
// 在 cobalt / rose 下使用对应主控色。
func TestPrimaryButtonUsesPrimaryBgAcrossAccents(t *testing.T) {
	for _, tc := range []struct {
		name   string
		accent string
		dark   bool
	}{
		{"light-neutral", "neutral", false},
		{"dark-neutral", "neutral", true},
		{"light-cobalt", "cobalt", false},
		{"dark-rose", "rose", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := tok.Base(tc.dark, tc.accent)
			tt := ui.NewTester(func(c *ui.Context) {
				th := ui.LightTheme()
				if tc.dark {
					th = ui.DarkTheme()
				}
				th.Background = p.Bg
				th.Text = p.Text
				th.TextMuted = p.Text2
				th.Accent = p.Accent
				th.AccentText = p.AccentInk
				c.SetTheme(th)
				ui.Box(c).Size(300, 120).Background(p.Bg).Padding(24).Children(func() {
					Button(c, "primary", Primary, Std, "播放全部", "")
				})
			}, 300, 120)
			tt.Frame()
			r, ok := tt.Find("播放全部")
			if !ok {
				t.Fatalf("没找到主按钮")
			}
			got := fillPixel(tt.Image(), r)
			if !near(got.R, p.PrimaryBg.R, 3) || !near(got.G, p.PrimaryBg.G, 3) || !near(got.B, p.PrimaryBg.B, 3) {
				t.Errorf("%s: 主按钮底色 = %v, want PrimaryBg %v", tc.name, got, p.PrimaryBg)
			}
		})
	}
}
