// 满屏播放器 MV 影院模式里的视频画布、右上角弹幕/清晰度悬浮药丸与卡拉 OK 进度计算。
//
// # 画面怎么到屏幕上
//
// 视频的帧在 `Draw` 里取：`App.VideoFrame(pos)` 按**音频的实时进度**挑该显示的
// 那一帧，再 `Bitmap.Update` 上传。放在 Draw 而不是 view 里，是因为播放中只靠
// `AnimationFrame` 重画、根本不重建 view——放在 view 里画面会一顿一顿。
package ui

import (
	"image"
	"time"

	"github.com/ShellMonster/PudMusic/internal/app"
	"github.com/ShellMonster/PudMusic/internal/service/lyrics"
	"github.com/ShellMonster/PudMusic/internal/service/video"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/scale"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/scrim"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/space"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/tok"
	"github.com/egoist/mygo/ui"
)

const (
	fullVideoKey        = "full:video"
	fullVideoScreenKey  = "full:video:screen"
	fullVideoDanmakuKey = "full:cinema:danmaku"

	fullVideoEdge   = 14
	fullVideoRadius = 14
	// 画面停下后再要多久的帧（等拖动进度之后解码器追上来）。
	videoIdleFrames = time.Second

	fullVideoQualityKey = "full:video:quality"
	fullVideoQItemKey   = "full:video:quality:item:"
)

// videoView 是画面这一边的状态，**只在界面线程读写**。
type videoView struct {
	bm    *ui.Bitmap
	w, h  int
	frame time.Time
	// qOpen 是画质菜单开着没有。
	qOpen bool
}

func (v *videoView) upload(f video.Frame, now time.Time) {
	img := &image.RGBA{Pix: f.Pix, Stride: f.W * 4, Rect: image.Rect(0, 0, f.W, f.H)}
	if v.bm == nil || v.w != f.W || v.h != f.H {
		v.bm, v.w, v.h = ui.NewBitmap(img), f.W, f.H
	} else {
		v.bm.Update(img)
	}
	v.frame = now
}

func (v *videoView) reset() { v.bm, v.w, v.h, v.frame, v.qOpen = nil, 0, 0, time.Time{}, false }

// drawVideo 取帧、上传、画。radius 为 0 就是直角。
func (s *Shell) drawVideo(p *ui.Painter, r ui.Rect, radius float32) {
	p.Fill(r, ui.RGBA(0, 0, 0, 1), radius)
	if s.app == nil || s.fullClosing() || s.app.VideoPhase() == app.VideoOff {
		return
	}
	v := &s.vv
	st := s.app.Snapshot()
	if f, ok := s.app.VideoFrame(st.Position); ok {
		v.upload(f, p.Now())
	}
	if v.bm != nil {
		p.Clip(r, radius, func() { p.Image(v.bm, r, ui.Contain) })
	}
	if s.presence.seen() && (st.Playing || p.Now().Sub(v.frame) < videoIdleFrames || v.bm == nil) {
		p.AnimationFrame()
	}
}

// viewVideoWindow 是 MV 影院里的 16:9 高清视频画布，w×h 是它的框。
// 右上角悬浮「弹幕：开/关」与清晰度选择药丸（以及系统全屏切换键）。
func (s *Shell) viewVideoWindow(c *ui.Context, phase app.VideoPhase, w, h float32, big bool) {
	box := ui.Box(c).Key(fullVideoKey).Role(ui.RoleButton).Label("MV 影院画面").
		Absolute().Left(0).Top(0).Size(w, h).Cursor(ui.CursorPointer)
	box.Draw(func(p *ui.Painter, r ui.Rect) {
		s.drawVideo(p, r, fullVideoRadius)
	})
	box.Children(func() {
		if !s.fullClosing() && phase != app.VideoOff && (phase == app.VideoLoading || s.vv.bm == nil) {
			ui.Box(c).Absolute().Left(0).Top(0).Size(w, h).Center().Children(func() {
				ui.Spinner(c).Label("正在加载视频")
			})
		}
	})
	if box.Clicked() {
		s.runShortcut("togglePlay")
	}
	s.viewVideoOverlayPills(c, fullVideoEdge, fullVideoEdge)
}

// viewVideoOverlayPills 是 MV 影院画布右上角的悬浮药丸栏：弹幕开/关、视频画质、屏幕全屏。
func (s *Shell) viewVideoOverlayPills(c *ui.Context, right, top float32) {
	row := ui.Row(c).Key("full:video:modes").Absolute().Right(right).Top(top).Gap(space.Px6).AlignItems(ui.Center)
	row.Children(func() {
		s.viewVideoDanmakuPill(c)
		s.viewVideoQuality(c, right, 0, top)
		scrLabel := "屏幕全屏"
		if s.fullScreen {
			scrLabel = "退出屏幕全屏"
		}
		if s.videoModeKey(c, fullVideoScreenKey, iconFullscreenLine, scrLabel).Clicked() {
			s.setScreenFull(!s.fullScreen)
		}
	})
}

// viewVideoDanmakuPill 是画布右上角的「弹幕：开 / 弹幕：关」药丸（原型 `弹幕：开`）。
func (s *Shell) viewVideoDanmakuPill(c *ui.Context) {
	on := s.pagePrefs().ShowDanmaku
	txt := "弹幕：关"
	if on {
		txt = "弹幕：开"
	}
	pill := ui.ButtonBase(c).Key(fullVideoDanmakuKey).Label(txt).
		Height(28).PaddingX(space.Px10).Radius(tok.Pill).
		Background(ui.RGBA(0, 0, 0, scrim.Media)).Border(1, ui.RGBA(255, 255, 255, 0.14)).
		Center().Cursor(ui.CursorPointer)
	pill.Children(func() {
		ui.Text(c, txt).FontSize(scale.Font(c, scale.Size12)).FontWeight(600).
			TextColor(ui.RGBA(255, 255, 255, 0.95)).SingleLine()
	})
	if pill.Clicked() {
		s.setFullPrefs(func(p *app.FullPlayerPrefs) { p.ShowDanmaku = !on })
	}
}

func (s *Shell) videoModeKey(c *ui.Context, key, name, label string) ui.Element {
	b := ui.Box(c).Key(key).Role(ui.RoleButton).Label(label).Size(28, 28).
		Radius(tok.Pill).Background(ui.RGBA(0, 0, 0, scrim.Media)).Border(1, ui.RGBA(255, 255, 255, 0.14)).
		Center().Cursor(ui.CursorPointer)
	b.Children(func() {
		ui.Icon(c, icon(name)).FontSize(15).TextColor(ui.RGBA(255, 255, 255, 0.95))
	})
	return b
}

// setScreenFull 让窗口进出系统全屏，并记下是不是**我们**让它进的：
// 视频关掉的时候只有我们进的才替用户退回来。
func (s *Shell) setScreenFull(v bool) {
	if s.win == nil || s.fullScreen == v {
		return
	}
	s.videoMadeFull = v
	s.win.SetFullScreen(v)
}

// paintKaraoke 画两句：正在唱的那句边唱边从左往右扫亮，下一句淡着。
func paintKaraoke(p *ui.Painter, r ui.Rect, rows []lyrics.Row, offsetMS int, pos time.Duration) {
	now := lyricNow(pos, offsetMS)
	i := lyrics.ActiveAt(rows, now)
	if i < 0 {
		return
	}
	size := min(max(r.W/38, 22), 40)
	cur := rows[i].Text
	w, _ := p.MeasureText(0, ui.Span{Text: cur, Size: size})
	if maxW := r.W - 96; w > maxW {
		size *= maxW / w
		w = maxW
	}
	x, y := r.X+(r.W-w)/2, r.Y+r.H-size*2.6

	frac := karaokeFrac(rows, i, now)
	shadow, base, lit := ui.RGBA(0, 0, 0, 0.6), ui.RGBA(255, 255, 255, 0.55), ui.RGBA(255, 255, 255, 1)
	p.Text(x+1, y+2, cur, size, shadow)
	p.Text(x, y, cur, size, base)
	p.Clip(ui.Rect{X: x, Y: y - 4, W: w * frac, H: size * 1.6}, 0, func() { p.Text(x, y, cur, size, lit) })

	if i+1 < len(rows) {
		ns := size * 0.62
		nt := rows[i+1].Text
		nw, _ := p.MeasureText(0, ui.Span{Text: nt, Size: ns})
		nw = min(nw, r.W-96)
		p.Text(r.X+(r.W-nw)/2+1, y+size*1.35+1, nt, ns, shadow)
		p.Text(r.X+(r.W-nw)/2, y+size*1.35, nt, ns, ui.RGBA(255, 255, 255, 0.4))
	}
}

// karaokeFrac 是第 i 句已经唱到了几成（0..1）。
//
// 按「这一句到下一句」的时长走，走到 85% 就扫满：留一小段空当作换气，
// 字不会比歌慢半拍。最后一句没有下一句，按 5 秒算。
func karaokeFrac(rows []lyrics.Row, i int, now time.Duration) float32 {
	if i < 0 || i >= len(rows) || now < rows[i].At {
		return 0
	}
	end := rows[i].At + 5*time.Second
	if i+1 < len(rows) {
		end = rows[i+1].At
	}
	d := end - rows[i].At
	if d <= 0 {
		return 1
	}
	return min(float32(now-rows[i].At)/float32(d)/0.85, 1)
}

// viewVideoQuality 是画质键：一枚写着当前档（如 720P）的小药丸，点开是一列可选的档。
// 这一集只有一档（没登录时常见）就不画——只有一个选项的菜单是噪音。
func (s *Shell) viewVideoQuality(c *ui.Context, right, bottom, top float32) {
	list, cur := s.app.VideoQualities()
	if len(list) < 2 {
		s.vv.qOpen = false
		return
	}
	white := ui.RGBA(255, 255, 255, 0.95)
	pill := ui.Box(c).Key(fullVideoQualityKey).Role(ui.RoleButton).Label("清晰度").
		Height(28).PaddingX(space.Px10).Radius(tok.Pill).
		Background(ui.RGBA(0, 0, 0, scrim.Media)).Border(1, ui.RGBA(255, 255, 255, 0.14)).
		Center().Cursor(ui.CursorPointer)
	pill.Children(func() {
		ui.Text(c, cur.Label()).FontSize(12).FontWeight(600).TextColor(white).SingleLine()
	})
	if pill.Clicked() {
		s.vv.qOpen = !s.vv.qOpen
	}
	if !s.vv.qOpen {
		return
	}
	menu := ui.Column(c).Key("full:video:quality:menu").Absolute().Right(0).Gap(space.Px2).Padding(space.Px6).
		Radius(tok.R10).Background(ui.RGBA(0, 0, 0, scrim.Badge))
	if top > 0 {
		menu = menu.Top(34)
	} else {
		menu = menu.Bottom(34)
	}
	menu.Children(func() {
		for i := len(list) - 1; i >= 0; i-- {
			q := list[i]
			col := ui.RGBA(255, 255, 255, 0.75)
			if q == cur {
				col = ui.Color{R: 0x38, G: 0xBD, B: 0xF8, A: 255}
			}
			item := ui.Box(c).Key(fullVideoQItemKey + q.Label()).Role(ui.RoleButton).Label(q.Label()).
				Height(30).PaddingX(space.Px12).Radius(tok.R6).Center().Cursor(ui.CursorPointer)
			item.Children(func() { ui.Text(c, q.Label()).FontSize(13).TextColor(col) })
			if item.Clicked() {
				s.vv.qOpen = false
				s.app.SetVideoQuality(q)
			}
		}
	})
}
