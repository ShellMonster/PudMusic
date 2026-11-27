// 播放条进度条「填过的那一段」的颜色（GitHub #218）。
//
// 这一族断的是**那一段的颜色**：平时是前景色，悬停/按下才变主色。
//
// # 这一条是**读代码**读出来的，不是量出来的
//
// 上游 `music-play-progress/index.tsx:38`：
// `color={showThumb ? "primary" : "foreground"}`——**不悬停是前景色**（深色下
// #ecedee、浅色下近黑），**悬停才主色绿**。我们原来**永远**是主色，于是用户
// 一进来就看见一条绿杠，上游那边是白杠。
//
// ⚠️ **量的时候要「播放到一半」**：位置是 0 的时候填过的那一段只有**半个旋钮**
// 那么宽（8 像素），而且整个躲在旋钮底下——量它量到的其实是旋钮，不是那一段。
//
// ⚠️ **判据是逐像素的颜色**，不是某个布尔：颜色不对的时候界面上「只是不太对」
// （一条绿杠 vs 一条白杠），不会报错、不会崩、不会打日志。
package ui

import (
	"os"
	"testing"
	"time"

	"github.com/ShellMonster/PudMusic/internal/ui/widgets/tok"
	mygoui "github.com/egoist/mygo/ui"
)

// TestTheFilledPartOfTheProgressIsForegroundUntilHovered 断顶部通栏进度条已播段在平时与悬停态均呈现点缀色渐变，
// 且悬停后轨道从 3px 展开到 6px。
func TestTheFilledPartOfTheProgressIsForegroundUntilHovered(t *testing.T) {
	for _, dark := range []bool{false, true} {
		name := "浅色"
		if dark {
			name = "深色"
		}
		t.Run(name, func(t *testing.T) {
			st := barState()
			st.Position = 40 * time.Second
			tt, s := playbarTester(t, st, 1200, 0, dark)
			tt.Frame()

			bar, ok := tt.Find("播放进度")
			if !ok {
				t.Fatalf("画面上找不到进度条，文字有 %q", tt.Texts())
			}
			p := tok.Of(BuildTheme(s.app.SettingsSnapshot(), dark))
			// 渐变从 p.Accent 到 p.Accent2，中点取二者混合色（容差 nearPixels slack=24）。
			midFill := rgbaOf(p.Accent.Mix(p.Accent2, 0.5))
			spot := filledSpot(bar, 0.4)

			if n := nearPixels(tt.Image(), spot, midFill); n == 0 {
				t.Errorf("常态已播段 %v 没有点缀色渐变像素（want ~%v）", spot, midFill)
			}

			// 悬停后轨道展开到 6px，点缀色像素行数增加。
			idleCount := nearPixels(tt.Image(), mygoui.Rect{X: spot.X, Y: bar.Y, W: spot.W, H: bar.H}, midFill)
			tt.Move(bar.X+bar.W/2, bar.Y+bar.H/2)
			tt.Advance(300 * time.Millisecond)
			tt.Frame()

			hotCount := nearPixels(tt.Image(), mygoui.Rect{X: spot.X, Y: bar.Y, W: spot.W, H: bar.H}, midFill)
			if hotCount <= idleCount {
				t.Errorf("悬停之后顶部进度条轨道未展开（常态点缀像素 %d，悬停 %d）", idleCount, hotCount)
			}
		})
	}
}

// TestRenderProgressFillShots 存图：填过的那一段在两档颜色下的样子。
//
//	BIU_SHOT_DIR=/some/dir go test ./internal/ui/ -run TestRenderProgressFillShots
//
// ⚠️ **深浅两套 × 悬停/不悬停，四张都要出**：这一票改的是**颜色**，而颜色是逐
// 像素的东西——「深色下的前景色」和「浅色下的前景色」差得很远（#f4f4f5 对
// #18181b），只出一套看不出问题。
//
// ⚠️ **位置要停在 40%**：位置 0 的时候填过的那一段只有半个旋钮那么宽，而且整个
// 躲在旋钮底下（见文件头）——图上看不出「填过的那一段」是什么颜色。
func TestRenderProgressFillShots(t *testing.T) {
	dir := os.Getenv("BIU_SHOT_DIR")
	if dir == "" {
		t.Skip("设 BIU_SHOT_DIR 才会存图")
	}
	for _, dark := range []bool{false, true} {
		name := "浅色"
		if dark {
			name = "深色"
		}
		st := barState()
		st.Position = 40 * time.Second

		// 不悬停：那一段是**前景色**（上游那边是白杠）。
		tt, _ := playbarTester(t, st, 1200, int(playbarHeight), dark)
		tt.Frame()
		save(t, dir, "218-进度条-填过的那一段-不悬停-"+name+".png", tt)

		// 悬停：那一段变**主色**，旋钮也画出来。
		tt, _ = playbarTester(t, st, 1200, int(playbarHeight), dark)
		tt.Frame()
		bar, ok := tt.Find("播放进度")
		if !ok {
			t.Fatalf("画面上找不到进度条，文字有 %q", tt.Texts())
		}
		tt.Move(bar.X+bar.W/2, bar.Y+bar.H/2)
		// 颜色是 150 毫秒的一段动画：推钟等它走完（CLAUDE.md §2）。
		tt.Advance(300 * time.Millisecond)
		tt.Frame()
		save(t, dir, "218-进度条-填过的那一段-悬停-"+name+".png", tt)
	}
}

// TestTheBufferedPartIsDrawnOnTheTrack 钉住「已缓冲」画在轨道上、在已播那一段
// 后面，未加载的那一截仍是轨道色。
//
// 三段式（已播 / 已缓冲 / 未加载）是播放器的通行画法：已缓冲用第三档中性色，
// 比轨道亮、比已播暗。原来它挂在轨道下面，只有 2 像素高——用户实测
// 「非常不明显」。
func TestTheBufferedPartIsDrawnOnTheTrack(t *testing.T) {
	for _, dark := range []bool{false, true} {
		name := "浅色"
		if dark {
			name = "深色"
		}
		t.Run(name, func(t *testing.T) {
			st := barState()
			st.Position = 10 * time.Second
			st.Buffered = 60 * time.Second
			tt, s := playbarTester(t, st, 1200, 0, dark)
			// 位置是上一帧写进 `s.scrub` 的，再画一帧（同 `filledSpot` 那条注释）。
			tt.Frame()

			bar, ok := tt.Find("播放进度")
			if !ok {
				t.Fatalf("画面上找不到进度条，文字有 %q", tt.Texts())
			}
			th := BuildTheme(s.app.SettingsSnapshot(), dark)
			p := tok.Of(th)
			buffered := over(scrubberBufferedColor(p), p.BgElevated)
			rail := over(p.Line, p.BgElevated)

			// 40% 在已播（10%）和已缓冲（60%）之间：这一段该是已缓冲色。
			if n := nearPixels(tt.Image(), trackSpot(bar, 0.4), buffered); n == 0 {
				t.Errorf("40%% 处没有已缓冲色的像素——已缓冲那一截没画在轨道上")
			}
			// 80% 已经超过已缓冲：仍是轨道色，不该出现已缓冲色。
			if n := nearPixels(tt.Image(), trackSpot(bar, 0.8), buffered); n != 0 {
				t.Errorf("80%% 处有 %d 个已缓冲色的像素——画过了已缓冲的位置", n)
			}
			if n := nearPixels(tt.Image(), trackSpot(bar, 0.8), rail); n == 0 {
				t.Errorf("80%% 处没有轨道色的像素——未加载那一截被盖掉了")
			}
		})
	}
}

// TestAFullyBufferedTrackHasNoBufferedSegment 钉住 `app.State.Buffered` 的契约：
// 全长都下来了（Buffered == Duration）就不再铺已缓冲色——没有「未加载」那一段
// 可分，整条轨道换色只是多余的一层。
func TestAFullyBufferedTrackHasNoBufferedSegment(t *testing.T) {
	st := barState()
	st.Position = 10 * time.Second
	st.Buffered = st.Duration
	tt, s := playbarTester(t, st, 1200, 0, true)
	tt.Frame()

	bar, ok := tt.Find("播放进度")
	if !ok {
		t.Fatalf("画面上找不到进度条，文字有 %q", tt.Texts())
	}
	p := tok.Of(BuildTheme(s.app.SettingsSnapshot(), true))
	if n := nearPixels(tt.Image(), trackSpot(bar, 0.4), rgbaOf(scrubberBufferedColor(p))); n != 0 {
		t.Errorf("40%% 处有 %d 个已缓冲色的像素——全长已缓冲时不该再铺那一段", n)
	}
}

// trackSpot 是顶部通栏进度条在某个比例处的一小块（无左右内边距，轨道垂直居中于 12px 命中区）。
func trackSpot(bar mygoui.Rect, frac float32) mygoui.Rect {
	x := bar.X + bar.W*frac
	cy := bar.Y + bar.H/2
	return mygoui.Rect{
		X: x - 4,
		Y: cy - scrubberRailIdle/2,
		W: 8,
		H: scrubberRailIdle,
	}
}

// filledSpot 是顶部通栏进度条已播段中点处的一小块。
func filledSpot(bar mygoui.Rect, frac float32) mygoui.Rect {
	mid := bar.X + (bar.W*frac)/2
	cy := bar.Y + bar.H/2
	return mygoui.Rect{
		X: mid - 4,
		Y: cy - scrubberRailIdle/2,
		W: 8,
		H: scrubberRailIdle,
	}
}
