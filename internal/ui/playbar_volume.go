// 播放条上的音量：一枚 32×32 静音图标 + 一根 76×18 的横向滑块（原型 `.vol-wrap` / `.vol-slider`）。
//
//   - 图标是能按的：按一下静音、再按一下取消静音。
//   - 滑块始终可用（仅在窗口极窄 < 820 时隐藏滑块、保留静音键）：3.5px 圆角轨 + 正文色已填段，
//     悬停或按住时变点缀色并出现 10px 圆形旋钮。
//
// ## 「静音」是它自己的一档，不是「音量 0」
//
// 播放器那边只有增益（`audio.Player.SetVolume`），应用层多了一格静音
// （`App.ToggleMute`）：静音的时候音量那一格一动不动——取消静音放回去的
// 就是它，落盘的也是它（票 #311）。
//
// 画面上：图标跟着静音那一格走（静音时画「取消静音」那张）；而滑块在静音时
// 显示 0，取消静音后回到用户设的那一档。
package ui

import (
	"time"

	"github.com/ShellMonster/PudMusic/internal/app"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/space"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/tok"
	"github.com/egoist/mygo/ui"
)

const (
	// dockVolW / dockVolH 是音量滑块的宽和高（原型 `.vol-slider { width: 76px; height: 18px }`）。
	dockVolW = 76
	dockVolH = 18
)

// viewVolumeButton 画静音键和 76px 音量滑块。showSlider 为假时仅保留静音图标（极窄窗口 < 820）。
func (s *Shell) viewVolumeButton(c *ui.Context, st app.State, showSlider bool) {
	muted := st.Muted || st.Volume <= 0
	name, label := "vol", "静音"
	switch {
	case muted:
		name, label = "mute", "取消静音"
	case st.Volume <= 0.5:
		name = "vol-low"
	}
	ui.Row(c).Gap(space.Px4).AlignItems(ui.Center).Shrink(0).Children(func() {
		if s.withTip(c, pbDockIconBtn(c, "pb-mute", name, label, pbDockBtnOpts{}), label).Clicked() {
			s.toggleMute()
		}
		if !showSlider {
			return
		}
		vol := st.Volume
		if st.Muted {
			vol = 0
		}
		sl := dockVolumeSlider(c, &vol).Label("音量").Width(dockVolW).Height(dockVolH).Shrink(0)
		if sl.Changed() {
			s.setVolume(vol)
		}
	})
}

// dockVolumeSlider 是原型 `.vol-slider` 样式的横向音量滑块：
// 3.5px 轨道（`LineStrong`），已填段平时 `Text`、悬停/按下变 `Accent` 并浮出 10px 圆形旋钮。
func dockVolumeSlider(c *ui.Context, value *float64) ui.Element {
	p := tok.Of(c.Theme())
	sl := ui.SliderBase(c.Key("pb-vol-slider"), value, 0, 1).FocusRing(false)

	frac := float32(*value)
	frac = min(max(frac, 0), 1)
	hotTarget := float32(0)
	if sl.Hovered() || sl.Pressed() || sl.FocusVisible() {
		hotTarget = 1
	}
	heat := sl.Animate("vol-heat", hotTarget, 140*time.Millisecond)
	focus := sl.FocusVisible()
	trackCol := p.LineStrong
	fillCol := p.Text.Mix(p.Accent, heat)
	showKnob := heat > 0.01 || focus
	var knobFill, knobStroke ui.Color
	if showKnob {
		alpha := max(heat, boolAlpha(focus))
		knobFill = p.PrimaryBg.Alpha(alpha)
		knobStroke = p.BgElevated.Alpha(alpha)
	}

	sl.Draw(func(pp *ui.Painter, r ui.Rect) {
		const railH float32 = 3.5
		const thumbD float32 = 10
		cy := r.Y + r.H/2
		track := ui.Rect{X: r.X, Y: cy - railH/2, W: r.W, H: railH}
		pp.Fill(track, trackCol, railH/2)

		fillW := r.W * frac
		if fillW > 0 {
			pp.Fill(ui.Rect{X: track.X, Y: track.Y, W: fillW, H: railH}, fillCol, railH/2)
		}
		if showKnob {
			cx := min(max(r.X+fillW, r.X+thumbD/2), r.X+r.W-thumbD/2)
			knob := ui.Rect{X: cx - thumbD/2, Y: cy - thumbD/2, W: thumbD, H: thumbD}
			pp.Fill(knob, knobFill, thumbD/2)
			pp.Stroke(knob, knobStroke, thumbD/2, 1.5)
			if focus {
				pp.FocusRing(knob, [4]float32{thumbD / 2, thumbD / 2, thumbD / 2, thumbD / 2})
			}
		}
	})
	return sl
}

func boolAlpha(on bool) float32 {
	if on {
		return 1
	}
	return 0
}

// setVolume 设音量。
//
// ⚠️ **「静音之前是多少」不用这一层记**：那是应用层的事（`App.SetVolume` 记的是
// 用户设的那一档，静音那一档是它自己的一格）。
func (s *Shell) setVolume(v float64) {
	s.app.SetVolume(v)
}

// toggleMute 静音 / 取消静音。
//
// 静音 = 按下静音键（音量那一格不动）；取消静音 = 放回用户设的那一档。
func (s *Shell) toggleMute() {
	s.app.ToggleMute()
}
