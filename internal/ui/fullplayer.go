// 全屏播放器（PC 声学工作台三态沉浸舞台，原型 `.full-player` / `renderFullPlayer`）。
//
// # 结构（三行：顶栏 / 三态舞台 / 底栏）
//
//	顶栏   收起键 · NOW PLAYING · 居中三态切换药丸（歌词舞台 | MV 影院 | 频谱与 EQ）· 译 · 封面墙 · 评论 · 队列 （fullplayer_stage.go）
//	舞台   模式 1（歌词舞台）：宽窗（>1024）两栏封面 + 同步歌词；窄窗（≤1024）顶部 64×64 紧凑曲目条 + 通栏同步歌词
//	       模式 2（MV 影院）：居中 16:9 高清视频画布 + 右上角弹幕/清晰度悬浮药丸 + 底部双行卡拉 OK / 译文歌词
//	       模式 3（频谱与 EQ）：紧凑曲目头 + 实时多柱频谱可视化 + 半透明十段均衡器（EQ）卡片
//	       封面墙（独立浮层切换）：铺满中间区域的播放队列封面墙
//	底栏   章节名 · 居中进度条（左右等宽 mm:ss + 章节标记）· 居中主控区（喜欢 / 上一首 / 52×52 白色播放键 / 下一首 / 桌面歌词 + 左右快捷控制）（fullplayer_bottom.go）
//
// # 固定暗色
//
// 深浅主题下它都是同一套暗色（`tok.Full`）：底是 `#0A0B0E` 和封面取色混出来的径向氛围暗底，
// 上面叠一层 50% 的模糊封面。里面的 `pud` 组件靠 `pud.WithFull` 取暗色那一档令牌。
//
// 🔴 铁律二：这里**不调 SetTheme**。它在 `viewMain` 的同一个 build pass 里建
// （`viewMain` 第一行就 `applyFrameTheme` 过）。
//
// ⚠️ 外面那层 `Guard` 是 `viewMain` 加的（铁律三）：这一层一崩，崩掉的是整个窗口。
package ui

import (
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/ShellMonster/PudMusic/internal/app"
	"github.com/ShellMonster/PudMusic/internal/notice"
	"github.com/ShellMonster/PudMusic/internal/service/bili"
	"github.com/ShellMonster/PudMusic/internal/ui/rowkey"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/motion"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/pud"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/scale"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/space"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/tok"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/typo"
	"github.com/egoist/mygo/plugins/glass"
	"github.com/egoist/mygo/ui"
)

// fullStageMode 是全屏播放器的三种舞台模式（原型 `state.fullMode`）。
type fullStageMode uint8

const (
	// fullModeLyrics 是默认模式：歌词舞台。
	fullModeLyrics fullStageMode = iota
	// fullModeMV 是 MV 影院模式。
	fullModeMV
	// fullModeStudio 是频谱与 EQ 声学工作台模式。
	fullModeStudio
)

// 全屏播放器的尺寸（对齐 PC 声学工作台原型 `.full-*`）。
const (
	// fullTopH 是顶栏高：上下各 16 + 36 的图标键。
	fullTopH = 68
	// fullTopPadX 是顶栏左右内边距。
	fullTopPadX = 20
	// fullBottomPadTop / fullBottomPadBottom 是底栏上下内边距。
	fullBottomPadTop    = 10
	fullBottomPadBottom = 22
	// fullBottomGap 是底栏里各行之间的缝。
	fullBottomGap = 10
	// fullSpectrumH 保留给频谱截图测试使用（旧底栏频谱高度 40）。
	fullSpectrumH = 40
	// fullMiniSpecH 是歌词舞台底栏可选的极简氛围频谱条高（18px，仅在歌词舞台且开启频谱偏好时绘制；
	// 频谱与 EQ 模式使用舞台中央的 96px 多柱频谱）。
	fullMiniSpecH = 18
	// fullChapH 是章节名那一行的最小高。
	fullChapH = 16
	// fullSeekH 是进度那一行的高。
	fullSeekH = 18
	// fullPlayHit 是 52×52 白色圆形主播放键（原型 `width: 52px; height: 52px`），
	// fullPlayGlyph 是里面图形的边长（22）。
	fullPlayHit   = 52
	fullPlayGlyph = 22
	// fullBottomH 是整条底栏预留的高：10 + 18 + 16 + 10 + 18 + 10 + 52 + 22 = 156。
	fullBottomH = fullBottomPadTop + fullMiniSpecH + fullChapH + fullBottomGap +
		fullSeekH + fullBottomGap + fullPlayHit + fullBottomPadBottom

	// fullLyricsGridMaxW 是宽窗下歌词舞台两栏最大宽（原型 `.full-lyrics-grid { max-width: 1080px }`）。
	fullLyricsGridMaxW = 1080
	// fullCoverMax 是宽窗左栏封面最大边（原型 `minmax(280px, 400px)`）。
	fullCoverMax = 400
	// fullCoverRadius 是封面圆角（原型 `.full-art { border-radius: 16px }`）。
	fullCoverRadius = 16
	// fullLeftGap 是封面和歌名信息块之间的缝。
	fullLeftGap = 20
	// fullInfoH 是宽窗左栏歌名信息块的高：标题 + 歌手 + 徽章/MV 切换行 + 弹幕统计。
	fullInfoH = 108
	// fullLyricsMaxH 是歌词区最大高。
	fullLyricsMaxH = 500
	// fullLyHeadH 是歌词来源那一行的高；fullKnobH 是旋钮行的高。
	fullLyHeadH = 26
	fullKnobH   = 32
	// fullRightGap 是歌词区三行之间的缝。
	fullRightGap = 8

	// fullNarrowHeaderH / fullNarrowCoverSize 是窄窗（≤1024）顶部紧凑曲目条的高与封面边长（64×64）。
	fullNarrowHeaderH   = 76
	fullNarrowCoverSize = 64
	fullNarrowHeaderGap = 12

	// fullCinemaMaxW / fullCinemaKaraokeH / fullCinemaKaraokeGap 是 MV 影院画布与底部双行歌词尺寸。
	fullCinemaMaxW       = 920
	fullCinemaKaraokeH   = 58
	fullCinemaKaraokeGap = 14

	// fullStudioMaxW / fullStudioSpecMaxW / fullStudioSpecH / fullStudioSpecBars 是频谱与 EQ 模式尺寸。
	fullStudioMaxW     = 740
	fullStudioSpecMaxW = 680
	fullStudioSpecH    = 96
	fullStudioSpecBars = 32
)

// fullPadX 是中间和底栏左右的留白：窗口 > 1180 是 80，≤ 1180 是 40，≤ 760 是 20。
func fullPadX(winW float32) float32 {
	switch {
	case winW <= 760:
		return 20
	case winW <= 1180:
		return 40
	}
	return 80
}

// fullColGap 是两栏之间的缝：窗口 > 1180 是 56（原型 `.full-lyrics-grid { gap: 56px }`），≤ 1180 是 40。
func fullColGap(winW float32) float32 {
	if winW <= 1180 {
		return 40
	}
	return 56
}

// fullNarrowBelow 是窗口宽 ≤ 它时切入窄窗堆叠布局（顶部 64×64 曲目条 + 下方通栏同步歌词，不再隐藏歌词）。
const fullNarrowBelow = 1024

// fullGeo 是这一帧各块在窗口里的矩形。
type fullGeo struct {
	winW, winH float32
	padX       float32
	narrow     bool
	// mainTop / mainBottom 是中间舞台的上下沿（顶栏下沿、底栏上沿）。
	mainTop, mainBottom float32
	// left 是宽窗左栏（或窄窗隐藏歌词时居中的封面与歌名）。
	leftX, leftW float32
	cover        ui.Rect
	info         ui.Rect
	// narrowHeader 是窄窗（≤1024）顶部 64×64 紧凑曲目条矩形。
	narrowHeader ui.Rect
	// right 是歌词区：歌词来源行、歌词、旋钮行（宽窗为右栏，窄窗为通栏堆叠在曲目条下方）。
	rightX, rightW float32
	lyHead         ui.Rect
	lyrics         ui.Rect
	knobs          ui.Rect
	// cinema 是 MV 影院模式下 16:9 视频画布和底部双行歌词。
	cinema, karaoke ui.Rect
	// studio 是频谱与 EQ 模式的居中内容盒。
	studio ui.Rect
}

// fullGeometry 算这一帧各舞台块的几何。
func (s *Shell) fullGeometry(c *ui.Context, showCover, showLyrics bool) fullGeo {
	winW, winH := c.Size()
	g := fullGeo{
		winW:       winW,
		winH:       winH,
		padX:       fullPadX(winW),
		narrow:     winW <= fullNarrowBelow,
		mainTop:    fullTopH,
		mainBottom: winH - fullBottomH,
	}
	avail := max(winW-2*g.padX, 240)
	stageH := max(g.mainBottom-g.mainTop, 200)

	if g.narrow && showLyrics {
		// 窄窗（≤1024）且显示歌词：顶部 64×64 紧凑曲目条 + 下方通栏同步歌词，始终可见。
		hdrW := min(float32(720), avail)
		hdrX := (winW - hdrW) / 2
		g.narrowHeader = ui.Rect{X: hdrX, Y: g.mainTop + 8, W: hdrW, H: fullNarrowHeaderH}
		if showCover {
			g.cover = ui.Rect{
				X: hdrX,
				Y: g.narrowHeader.Y + (fullNarrowHeaderH-fullNarrowCoverSize)/2,
				W: fullNarrowCoverSize,
				H: fullNarrowCoverSize,
			}
		}
		g.rightX, g.rightW = hdrX, hdrW
		lyTop := g.narrowHeader.Y + g.narrowHeader.H + fullNarrowHeaderGap
		rem := max(g.mainBottom-8-lyTop, 180)
		lyH := max(rem-fullLyHeadH-fullRightGap-fullRightGap-fullKnobH, 96)
		g.lyHead = ui.Rect{X: g.rightX, Y: lyTop, W: g.rightW, H: fullLyHeadH}
		g.lyrics = ui.Rect{X: g.rightX, Y: lyTop + fullLyHeadH + fullRightGap, W: g.rightW, H: lyH}
		g.knobs = ui.Rect{X: g.rightX, Y: g.lyrics.Y + lyH + fullRightGap, W: g.rightW, H: fullKnobH}
	} else if g.narrow {
		// 窄窗且用户主动关闭歌词：居中大封面与曲目信息。
		g.leftW = min(360, avail)
		g.leftX = (winW - g.leftW) / 2
		side := min(g.leftW, max(200, stageH-fullLeftGap-fullInfoH-16))
		hc := float32(fullInfoH)
		if showCover {
			hc += side + fullLeftGap
		}
		top := max(g.mainTop+12, g.mainTop+(stageH-hc)/2)
		if showCover {
			g.cover = ui.Rect{X: g.leftX + (g.leftW-side)/2, Y: top, W: side, H: side}
			g.info = ui.Rect{X: g.cover.X, Y: top + side + fullLeftGap, W: g.cover.W, H: fullInfoH}
		} else {
			g.info = ui.Rect{X: g.leftX, Y: top, W: g.leftW, H: fullInfoH}
		}
	} else {
		// 宽窗（>1024）：原型 `.full-lyrics-grid`（max-width 1080，左栏 280~400 + 缝 + 右栏 1fr）。
		gridW := min(float32(fullLyricsGridMaxW), avail)
		gridX := (winW - gridW) / 2
		gap := fullColGap(winW)
		g.leftW = min(float32(fullCoverMax), max(float32(280), (gridW-gap)*0.42))
		g.leftX = gridX
		g.rightX = gridX + g.leftW + gap
		g.rightW = max(gridW-g.leftW-gap, 240)

		side := min(g.leftW, max(220, stageH-fullLeftGap-fullInfoH-20))
		hc := float32(fullInfoH)
		if showCover {
			hc += side + fullLeftGap
		}
		top := max(g.mainTop+12, g.mainTop+(stageH-hc)/2)
		if showCover {
			g.cover = ui.Rect{X: g.leftX + (g.leftW-side)/2, Y: top, W: side, H: side}
			g.info = ui.Rect{X: g.cover.X, Y: top + side + fullLeftGap, W: g.cover.W, H: fullInfoH}
		} else {
			g.info = ui.Rect{X: g.leftX, Y: top, W: g.leftW, H: fullInfoH}
		}

		// 右栏歌词区：上下留 12px 呼吸，整体落在 [mainTop, mainBottom] 内不与底栏重叠。
		maxLyH := stageH - 24 - fullLyHeadH - fullRightGap - fullRightGap - fullKnobH
		lyH := min(float32(fullLyricsMaxH), max(maxLyH, 140))
		colH := fullLyHeadH + fullRightGap + lyH + fullRightGap + fullKnobH
		lyTop := max(g.mainTop+12, g.mainTop+(stageH-colH)/2)
		g.lyHead = ui.Rect{X: g.rightX, Y: lyTop, W: g.rightW, H: fullLyHeadH}
		g.lyrics = ui.Rect{X: g.rightX, Y: lyTop + fullLyHeadH + fullRightGap, W: g.rightW, H: lyH}
		g.knobs = ui.Rect{X: g.rightX, Y: g.lyrics.Y + lyH + fullRightGap, W: g.rightW, H: fullKnobH}
	}

	// MV 影院：居中 16:9 画布（maxW 920）+ 下方 14px 缝 + 58px 双行歌词。
	maxVW := min(float32(fullCinemaMaxW), avail)
	maxVH := max(stageH-fullCinemaKaraokeH-fullCinemaKaraokeGap-16, 140)
	vw := maxVW
	vh := vw * 9 / 16
	if vh > maxVH {
		vh = maxVH
		vw = vh * 16 / 9
	}
	totalH := vh + fullCinemaKaraokeGap + fullCinemaKaraokeH
	cinTop := max(g.mainTop+8, g.mainTop+(stageH-totalH)/2)
	g.cinema = ui.Rect{X: (winW - vw) / 2, Y: cinTop, W: vw, H: vh}
	g.karaoke = ui.Rect{X: g.cinema.X, Y: cinTop + vh + fullCinemaKaraokeGap, W: vw, H: fullCinemaKaraokeH}

	// 频谱与 EQ：居中 maxW 740。
	studioW := min(float32(fullStudioMaxW), avail)
	g.studio = ui.Rect{X: (winW - studioW) / 2, Y: g.mainTop, W: studioW, H: stageH}
	return g
}

// fullEnter 是满屏进场（从下 24 淡入，360ms）。
var fullEnter = ui.ElementTransition{
	Duration: motion.Slow, Ease: motion.EaseOut,
	Enter: &ui.Motion{Y: 24, Opacity: 0},
}

// fullExitPose 是满屏退场的目标姿态。它用 AnimatePose 保留整棵树，让进度条、
// 频谱和弹幕在动画完成前继续拿到有效的元素。
var fullExitPose = ui.Pose{Y: 24, Fade: 1}

// fullExitAnim 是退场曲线：240ms ease-in。
var fullExitAnim = ui.Animation{Duration: motion.Med, Ease: motion.EaseIn}

// fullBgBase 是背景的底：`color-mix(in srgb, tint 30%, #0a0b0e)`。取不到封面色时兜底 `#222`。
// 关掉虚化背景并挑了颜色时就是那个颜色。
func (s *Shell) fullBgBase(url string) ui.Color {
	p := s.pagePrefs()
	if !p.ShowBlurredBackground && p.BackgroundColor != "" {
		if col, ok := parseHexColor(p.BackgroundColor); ok {
			return col
		}
	}
	if s.glowWake == nil {
		s.glowWake = s.wake.invalidate
	}
	tint := ui.Hex("#222222")
	if col, ok := s.tint.glow(url, s.glowWake); ok {
		tint = col
	}
	return tok.Full.Base.Mix(tint, tok.Full.TintMix)
}

// fullBlurOpacity 是模糊封面那一层的不透明度（原型 `.full-ambient` 柔和封面光晕）。
const fullBlurOpacity = 0.5

// coverMatch 是「封面在两个地方是同一个东西」的身份。
//
// 🔴 **用自己定义的类型**（框架文档明说：「Use a type of your own for the
// identity, so that it is no other's」）。值是当前这一首的判重标识——换一首歌就是
// 另一个身份，于是转场不会把 A 的封面拉到 B 的位置上。
type coverMatch struct{ id string }

// coverTransition 是封面那一次转场。`Snappy` 是框架自带的弹簧。
func coverTransition(id string) ui.ElementTransition {
	return ui.ElementTransition{Animation: &ui.Snappy, Match: coverMatch{id: id}}
}

type fullPhase uint8

const (
	fullGone fullPhase = iota
	fullIn
	fullShown
	fullOut
)

// fullPlayer 是全屏播放器自己那一摊。**只由 view 在主线程上读写**（铁律一）。
type fullPlayer struct {
	// open 是它开着没有。
	open bool
	// phase 描述满屏的生命周期。退场期间仍保持 open，等动画完成后才拆树。
	phase fullPhase
	// exitBuilt 标记退场目标是否至少提交过一帧，避免 ReduceMotion 关闭前误拆。
	exitBuilt bool
	// exitReadyAt 防止同一 build pass 里重复建树时把退场动画提前收掉。
	exitReadyAt time.Time
	// mode 是全屏三态舞台的当前模式（歌词舞台 / MV 影院 / 频谱与 EQ）。
	mode fullStageMode
	// theater 标记影院模式状态（与 fullModeMV 同步，兼容历史与视频控件状态）。
	theater bool
	// mvTrackKey 记着上一次在 MV 影院模式里自动拉起视频的曲目身份，避免失败后每帧重复 StartVideo。
	mvTrackKey string

	// pop* 是底栏上五个弹层开着没有；同一时刻只开一个（`closeFullPops`）。
	popQuality, popRate, popSleep, popEQ, popPrefs bool
	// popWas 记着「按下那一帧弹层是不是开着」：弹层是「按在外面就关」的，按在它自己的
	// 按钮上也算外面，不记的话松手那一下 `Clicked` 会把刚关掉的又开开。
	popWas [5]bool
	// popHeld 是五个按钮各自「按着没有」，用来认出「刚按下的那一帧」。
	popHeld [5]bool

	// lyTrans 是「歌词翻译」开关（原型 `state.showTrans` / `S.lyTrans`）。
	lyTrans bool

	// partsOpen 只剩 `notfound.go` 在复位它：分集面板已随旧版一起删除，数据层
	// （`app.Parts`）和播放条上的分集抽屉不动。
	partsOpen bool
	// partsRows / partsList / partsRowKeys 同上（分集抽屉 `partdrawer.go` 共用 `partRow`）。
	partsRows    []partRow
	partsList    ui.ListState
	partsRowKeys rowkey.Memo[string, any]

	// bg 是背景那一层的画布：封面糊过一次画进去，稳态下每一帧只是一张图
	// （见 viewFullBackdropCanvas 为什么是画布而不是一层材质）。
	bg *ui.Canvas
	// bgW/bgH 是这张画布的尺寸（窗口改了尺寸要重建）。
	bgW, bgH int
	// bgURL/bgBitmap/bgSigma 是这张画布画的是哪一张封面以及实际使用的模糊半径。
	bgURL    string
	bgBitmap *ui.Bitmap
	bgSigma  float32
	// bgDirty 是「画布要重画」那一下（画它要一个 Painter，只有画的时候有）。
	bgDirty bool
	// bgDraws 是这张画布被重画了几次。**给测试看的**。
	bgDraws int

	// coverRect 是**满屏那张封面（或影院视频）此刻在窗口里的那块**。
	//
	// ⚠️ **弹幕要画在它上面**（见 `danmaku.go`），而弹幕层是**另一个浮层**
	// ——浮层拿不到主树里那个元素的位置，所以这一块由 `viewFullPlayer` 算好写下来。
	// 零值 = 没有封面可放（封面关着 / 频谱模式 / 封面墙）：弹幕那一层就不建。
	coverRect ui.Rect

	// danmaku 是弹幕那一摊跨帧的状态（见 `danmaku.go`）。
	danmaku danmakuLayer

	// txt 是每帧都要的几行字（序号、倍速、偏移、播放模式、格式）按输入记好的那一份：
	// 每帧现拼就是每帧多几次分配（满屏的每帧分配预算盯着，见 framebudget_test.go）。
	txt fullTexts

	// eqSel 是均衡器弹层里的预设下拉展开了没有。
	eqSel bool

	// wall 是封面墙（见 fullplayer_wall.go）：开着时它顶替中间舞台。
	wall queueWall
}

// partRow 是分集列表里的一行。
//
// 这一份是**播放条上的分集抽屉**（`partdrawer.go`）用的行模型。「正在放的那一集」只有
// 一处认——认两处的话，迟早有一处认错，而那正是用户在找的那一句。
type partRow struct {
	key string
	cid string
	// page 是第几集。播放条那个抽屉画它（见 partdrawer.go）。
	page   int
	title  string
	active bool
}

// wantFullSpectrum 统一判定满屏播放器这一帧是否应当申请 SpectrumFull、读取 SpectrumBars 并请求动画帧。
func (s *Shell) wantFullSpectrum(st app.State, prefs app.FullPlayerPrefs) bool {
	return s.app != nil && st.Playing && s.presence.seen() && prefs.ShowSpectrum && !s.fullClosing()
}

// setFullMode 切换全屏三态舞台模式，并干净管理视频与封面墙生命周期。
func (s *Shell) setFullMode(mode fullStageMode) {
	s.full.wall.open = false
	prev := s.full.mode
	s.full.mode = mode
	if mode == fullModeMV {
		if s.fullClosing() {
			s.stopFullVideo()
			return
		}
		s.full.mvTrackKey = ""
		s.ensureFullMVStarted()
		return
	}
	if prev == fullModeMV || s.full.theater || s.full.mvTrackKey != "" || (s.app != nil && s.app.VideoPhase() != app.VideoOff) {
		s.stopFullVideo()
	}
}

// ensureFullMVStarted 在 MV 影院模式下自动启动当前有视频曲目的解码（同一首只拉起一次）。
// 退场中、无当前曲目或当前曲目不支持视频时，立刻停止视频并清空 mvTrackKey；
// 切换到新曲目时先清理上一首残留的视频状态再拉起新曲目。
func (s *Shell) ensureFullMVStarted() {
	if s.app == nil {
		return
	}
	if s.fullClosing() {
		s.stopFullVideo()
		return
	}
	cur, ok := s.app.CurrentItem()
	st := s.app.Snapshot()
	if !ok || !st.HasTrack || !s.app.VideoAvailable() {
		s.stopFullVideo()
		return
	}
	key := cur.Identity()
	if key == "" {
		key = coverIdentity(s, st)
	}
	if s.full.mvTrackKey == key {
		return
	}
	s.stopFullVideo()
	s.full.theater = true
	s.full.mvTrackKey = key
	s.app.StartVideo()
}

// stopFullVideo 离开 MV 影院或关闭全屏时停止视频解码并回收位图与系统全屏状态。
func (s *Shell) stopFullVideo() {
	s.full.theater = false
	s.full.mvTrackKey = ""
	if s.fullScreen && s.videoMadeFull {
		s.setScreenFull(false)
	}
	if s.app != nil && s.app.VideoPhase() != app.VideoOff {
		s.app.StopVideo()
	}
	s.vv.reset()
}

// viewFullPlayer 画全屏播放器。没开就一个字都不建。
//
// ⚠️ **状态是外面递进来的**（和 `viewPlayBar` 同一个样子）：`viewMain` 那一帧
// 已经取过一份快照了（`st`），这里再取一份就是**两份快照、两个时刻**。
func (s *Shell) viewFullPlayer(c *ui.Context, st app.State) {
	if !s.full.open {
		return
	}
	if s.full.phase == fullGone {
		// 一些测试和旧入口直接写 open；把这种状态视为已经显示，保持兼容。
		s.full.phase = fullShown
	}
	// 记一笔「满屏建了一遍」——给「一帧建了几遍」那条测试数（见 builds.go）。
	s.builds.full++
	// ⚠️ **每一帧先清掉封面那一块**：弹幕是画在它**上面**的，不清的话画在上一帧的位置。
	s.full.coverRect = ui.Rect{}
	if !st.HasTrack {
		// ⚠️ **没有歌的时候弹幕、MV 视频和频谱都要收掉**，留着锚点、轨道或 mvTrackKey 的话
		// 换歌回来那一帧会把上一首的荡回来，或让同一首在线 MV 无法重新拉起。
		s.full.danmaku.reset()
		if s.full.mode == fullModeMV || s.full.theater || s.full.mvTrackKey != "" || (s.app != nil && s.app.VideoPhase() != app.VideoOff) {
			s.stopFullVideo()
		}
		if s.app != nil {
			s.app.SetSpectrumWantedFor(app.SpectrumFull, false)
		}
		// 🔴 **不能在这里关掉自己**：换歌的那一瞬在线流是后台取流，这几百毫秒里
		// `HasTrack` 恒为 false——关掉的话每一次换歌都会把满屏踢回普通窗口。
		s.viewFullEmpty(c)
		return
	}

	// 兼容直接设置 theater 的调用方：视作进入 MV 影院。
	if !s.fullClosing() && s.full.theater && s.full.mode == fullModeLyrics {
		s.full.mode = fullModeMV
	}
	if s.full.mode == fullModeMV && !s.full.wall.open {
		if s.fullClosing() {
			s.stopFullVideo()
		} else {
			s.ensureFullMVStarted()
		}
	}
	phase := s.app.VideoPhase()
	if phase == app.VideoOff {
		s.vv.reset()
		if s.full.mode != fullModeMV {
			s.full.theater = false
			if s.videoMadeFull {
				s.setScreenFull(false)
			}
		}
	}

	// 封面墙 / MV 影院 / 退场时立刻关掉 SpectrumFull，避免空闲 FFT 计算；
	// 频谱与 EQ 模式由 viewFullStudioSpectrum 申报，歌词舞台由底栏极简频谱条申报。
	wall := s.full.wall.open
	if wall || s.full.mode == fullModeMV || s.fullClosing() {
		s.app.SetSpectrumWantedFor(app.SpectrumFull, false)
	}

	prefs := s.pagePrefs()
	g := s.fullGeometry(c, prefs.ShowCover, prefs.ShowLyrics)

	pud.WithFull(func() {
		ui.Overlay(c, func() {
			frame := ui.Box(c).Key("full-frame").
				Absolute().Left(0).Top(0).Right(0).Bottom(0).
				AnimatePose(s.fullPose(), fullExitAnim)
			frame.Children(func() {
				// 背景先摆：它是整窗的一层，后面那些控件都压在它上面。
				s.viewFullBackdrop(c, st.CoverURL)

				// 铺满整窗的那一层：吃掉底下那一层的点击。
				root := ui.Box(c).Key("full-root").
					Absolute().Left(0).Top(0).Right(0).Bottom(0).
					Modal().Role(ui.RoleDialog).Label("满屏播放器").Transition(fullEnter)
				root.Children(func() {
					s.viewFullTop(c, st, g)
					switch {
					case wall:
						s.viewQueueWall(c, st, g)
					case s.full.mode == fullModeMV:
						s.viewFullCinema(c, st, g, phase)
					case s.full.mode == fullModeStudio:
						s.viewFullStudio(c, st, g, prefs)
					default:
						if g.narrow && prefs.ShowLyrics {
							s.viewFullNarrowHeader(c, st, g, prefs)
						} else {
							s.viewFullLeft(c, st, g, prefs)
						}
					}
					s.viewFullBottom(c, st, g)
					// 歌词区（宽窗右栏 / 窄窗顶部曲目条下方通栏）：只在歌词舞台模式且非封面墙、开启歌词时绘制。
					if !wall && s.full.mode == fullModeLyrics && prefs.ShowLyrics {
						s.viewFullRight(c, st, g)
					}
				})
				if root.OverlayShortcut(0, ui.KeyEscape) {
					switch {
					case s.fullScreen && s.videoMadeFull:
						s.setScreenFull(false)
					case s.full.mode == fullModeMV || s.full.theater:
						s.setFullMode(fullModeLyrics)
					default:
						s.closeFullPlayer()
					}
				}
			})
			s.finishFullPlayerIfReady(c)
		})
	})

	// 弹幕：压在封面（或影院视频）上。🔴 它必须走 `ui.Overlay`，而且建在满屏那一层**之后**
	// （后建的浮层在上）。
	s.viewFullDanmaku(c, st)

	// 抽屉画在满屏**上面**。`viewMain` 在满屏开着的时候跳过它们。
	s.viewQueueDrawer(c)
	s.guardAt("评论抽屉", s.viewCommentsDrawer)(c)
}

// fullNothing 是「满屏开着、此刻没有歌」那一句。
var fullNothing = emptyState{
	Title: "暂无播放内容",
	Hint:  "按 Esc 退回去，在主窗口里放几首歌进来",
	Icon:  iconEmptyMusic,
}

// viewFullEmpty 是「满屏开着、此刻没有歌」的那一屏：背景 + 收起键 + 一句话。
// 换歌的那几百毫秒正好会走到这里，所以收起键和抽屉都留着。
func (s *Shell) viewFullEmpty(c *ui.Context) {
	pud.WithFull(func() {
		ui.Overlay(c, func() {
			frame := ui.Box(c).Key("full-frame").
				Absolute().Left(0).Top(0).Right(0).Bottom(0).
				AnimatePose(s.fullPose(), fullExitAnim)
			frame.Children(func() {
				s.viewFullBackdrop(c, "")
				root := ui.Box(c).Key("full-root").
					Absolute().Left(0).Top(0).Right(0).Bottom(0).
					Modal().Role(ui.RoleDialog).Label("满屏播放器").Transition(fullEnter)
				root.Children(func() {
					s.viewFullTop(c, app.State{}, fullGeo{})
					ui.Column(c).Key("full-empty").
						Absolute().Left(0).Top(0).Right(0).Bottom(0).
						Center().Gap(space.Px6).Children(func() {
						ui.Text(c, fullNothing.Title).FontSize(scale.Font(c, scale.Size16)).TextColor(tok.Full.Text)
					})
				})
				if root.OverlayShortcut(0, ui.KeyEscape) {
					s.closeFullPlayer()
				}
			})
			s.finishFullPlayerIfReady(c)
		})
	})
	// 换歌的那几百毫秒里 `HasTrack` 是 false，抽屉得跟着留着。
	s.viewQueueDrawer(c)
	s.guardAt("评论抽屉", s.viewCommentsDrawer)(c)
}

// fullPose 是满屏外壳的退场姿态。
func (s *Shell) fullPose() ui.Pose {
	if s.full.phase == fullOut {
		return fullExitPose
	}
	return ui.Pose{}
}

func (s *Shell) fullClosing() bool {
	return s.full.open && s.full.phase == fullOut
}

// finishFullPlayerIfReady 在退场动画完成后拆掉满屏树。
func (s *Shell) finishFullPlayerIfReady(c *ui.Context) {
	if s.full.phase != fullOut {
		return
	}
	if !s.full.exitBuilt {
		s.full.exitBuilt = true
		if !c.Preferences().ReduceMotion {
			s.full.exitReadyAt = c.Now().Add(fullExitAnim.Duration)
			c.After(fullExitAnim.Duration)
			return
		}
	} else if !s.full.exitReadyAt.IsZero() && c.Now().Before(s.full.exitReadyAt) {
		return
	}
	s.finishFullPlayer()
}

func (s *Shell) finishFullPlayer() {
	s.stopFullVideo()
	s.full = fullPlayer{}
	// 没人画频谱了：告诉 App 把 FFT 停掉（它自己不知道满屏关没关）。
	if s.app != nil {
		s.app.SetSpectrumWantedFor(app.SpectrumFull, false)
	}
}

// closeFullPlayer 开始全屏播放器的退场动画，并立刻停止 MV 视频解码与频谱采集，
// 不必等到 240ms 退场动画结束才释放解码器。
func (s *Shell) closeFullPlayer() {
	if !s.full.open || s.full.phase == fullOut {
		return
	}
	s.full.phase = fullOut
	s.full.exitBuilt = false
	s.stopFullVideo()
	if s.app != nil {
		s.app.SetSpectrumWantedFor(app.SpectrumFull, false)
	}
}

// openFullPlayer 开全屏播放器。
//
// 必须有一首歌在放：播放条上那一张封面没有的时候就没有东西可点，而这儿也还有
// 别处会走这条路（快捷键将来就有），所以这里再判一次。
func (s *Shell) openFullPlayer() {
	if !s.pageInput().Playback.HasTrack {
		s.addToast("还没有在放什么，先进一首歌", notice.Warning)
		return
	}
	if s.full.open {
		return
	}
	s.full.open = true
	s.full.phase = fullIn
	s.full.exitBuilt = false
	// ⚠️ **播放条上那个分集抽屉也得收掉**：满屏开着的时候播放条根本不画，于是那个键不在、
	// 浮层也不建，而 `partOpen` 还留着 true，退回普通窗口时这一列会自己弹出来。
	s.partOpen = false
	// 主工作区 Context Rail 不自动弹出成满屏覆盖抽屉；保留 inspectorOpen/inspectorTab
	// 供退出全屏后恢复，满屏内需要时再由顶栏按钮单独打开队列/评论浮层。
	s.drawerOpen = false
	s.commentsOpen = false
	s.drawerPhase = drawerGone
	s.commentsPhase = drawerGone
	s.lastDrawerOpen = false
	s.lastCommentsOpen = false
}

// ---- 背景 ----

// viewFullBackdrop 是满屏背景：径向封面氛围暗底 + 一层 50% 的模糊封面光晕。
//
// 封面取不到（本地音乐没有封面地址，见 `app.State.CoverURL`）时只有氛围暗底。关掉虚化
// 背景只剩纯底色。
func (s *Shell) viewFullBackdrop(c *ui.Context, url string) {
	bg := s.fullBgBase(url)
	showBlur := s.pagePrefs().ShowBlurredBackground
	ui.Box(c).Key("full-backdrop").
		Absolute().Left(0).Top(0).Right(0).Bottom(0).
		Background(bg).
		Children(func() {
			if showBlur {
				s.viewFullBackdropCanvas(c, url)
			} else {
				s.full.clearBackdrop()
			}
		})
}

// clarityBlurSigma 是某一档在**画布上**的模糊半径（画布像素）。
func clarityBlurSigma(clarity app.BackdropClarity, canvasW, winW float32) float32 {
	blur := float32(clarity.BlurDIP())
	if winW <= 0 {
		return blur
	}
	return blur * canvasW / winW
}

// fullBackdropBlur 是背景那一层糊掉多少（DIP，标准差）。
const fullBackdropBlur = 32

// fullBackdropSigma 是画布上的模糊半径（画布像素）。
func fullBackdropSigma(canvasW, winW float32) float32 {
	if winW <= 0 {
		return fullBackdropBlur
	}
	return fullBackdropBlur * canvasW / winW
}

// fullBackdropMaterial 是背景那一层糊的那一份材质：框架自带的 `glass.Blur`，不是自绘的
// 等效效果。sigma 是**画布上的**半径。
func fullBackdropMaterial(sigma float32) ui.Material { return glass.Blur{Radius: sigma} }

// backdropChanged 报「背景那张画布要不要重画」：换了封面、换了位图、窗口改了尺寸或者
// 实际 blur sigma 变了才重画。五个判据分开比（拼字符串每帧一次分配）。
func (f *fullPlayer) backdropChanged(url string, bm *ui.Bitmap, w, h int, sigma float32) bool {
	return f.bgURL != url || f.bgBitmap != bm || f.bgW != w || f.bgH != h || f.bgSigma != sigma
}

// clearBackdrop drops the retained canvas and bitmap references as soon as the
// blurred layer is no longer needed. mygo's renderer can then discard the
// canvas texture when the scene no longer references it, instead of waiting for
// a later full-player reset or a renderer sweep.
func (f *fullPlayer) clearBackdrop() {
	f.bg = nil
	f.bgW, f.bgH = 0, 0
	f.bgURL = ""
	f.bgBitmap = nil
	f.bgSigma = 0
	f.bgDirty = false
}

// viewFullBackdropCanvas 是背景那一层：封面糊过一次画进一张画布，之后每一帧只是把那张
// 画布放大铺上去（毛玻璃每帧重渲在软件渲染上要多花 80~140 毫秒）。
func (s *Shell) viewFullBackdropCanvas(c *ui.Context, url string) {
	if url == "" {
		s.full.clearBackdrop()
		return
	}
	winW, winH := c.Size()
	clarity := s.app.SettingsSnapshot().BackdropClarity
	div := float32(clarity.CanvasDivisor())
	cw := max(int(winW/div), 1)
	ch := max(int(winH/div), 1)
	// 背景要的源图是「画布尺寸 × 屏幕倍率」，不是整窗那么大（票 #664 / #666）。
	st := s.pageImages().GetSizedStoredAt(url, float32(cw), float32(ch), max(cw, ch))
	if !st.Ready() {
		// 封面还没来：底下是底色（外头那一层），画布先不动。
		return
	}
	if s.full.backdropChanged(url, st.Bitmap, cw, ch, clarityBlurSigma(clarity, float32(cw), winW)) {
		if s.full.bg == nil || s.full.bgW != cw || s.full.bgH != ch {
			s.full.bg = ui.NewCanvas(cw, ch)
			s.full.bgW, s.full.bgH = cw, ch
		}
		s.full.bgURL, s.full.bgBitmap = url, st.Bitmap
		s.full.bgSigma = clarityBlurSigma(clarity, float32(cw), winW)
		s.full.bgDirty = true
	}
	if s.full.bg == nil {
		return
	}
	// 画布的内容要一个 Painter，只有画的时候有：放在 Draw 回调里。
	ui.Box(c).Key("full-backdrop-canvas").
		Absolute().Left(0).Top(0).Right(0).Bottom(0).
		Draw(func(p *ui.Painter, r ui.Rect) {
			if !s.full.bgDirty {
				return
			}
			s.full.bgDirty = false
			s.full.bgDraws++
			box := ui.Rect{W: float32(cw), H: float32(ch)}
			s.full.bg.Draw(p, func(cp *ui.Painter) {
				cp.Image(st.Bitmap, box, ui.Cover)
				// 叠加原型 `.full-ambient` 的柔和暗晕与靛蓝副光斑，让封面光晕沉稳不刺眼。
				cp.Fill(ui.Rect{X: float32(cw) * 0.48, Y: float32(ch) * 0.36, W: float32(cw) * 0.56, H: float32(ch) * 0.58},
					ui.RGBA(99, 102, 241, 0.22), float32(cw)*0.28)
				fullBackdropMaterial(clarityBlurSigma(clarity, float32(cw), winW)).
					PaintMaterial(cp, box, [4]float32{})
				cp.Fill(box, ui.RGBA(9, 10, 13, 0.36), 0)
			})
		})
	// 把它放大铺满整窗，不透明度 50%。
	ui.Image(c, s.full.bg.Bitmap()).Fill().Fit(ui.FillBox).Opacity(fullBlurOpacity)
}

// ---- 分集的行模型（播放条上的分集抽屉共用）----

// partRowsFor 是分集列表这一帧要画的那几行。
//
// ⚠️ 铁律四：行的 key 是**这一集的 cid**，不是行号（见 queue_drawer.go 的
// queueRowKey）。
func partRowsFor(parts []bili.VideoPart, cur app.Item) []partRow {
	rows := make([]partRow, 0, len(parts))
	for _, p := range parts {
		rows = append(rows, partRow{
			key:    "part:" + p.Cid,
			cid:    p.Cid,
			page:   p.Page,
			title:  partTitle(p),
			active: p.Cid == cur.Cid,
		})
	}
	return rows
}

// partTitle 是一行显示的字。分 P 的标题是空的时说「第 N 集」。
func partTitle(p bili.VideoPart) string {
	if p.Part != "" {
		return p.Part
	}
	return "第 " + strconv.Itoa(p.Page) + " 集"
}

// fullMono 是满屏里那种「等宽小字」：Mono、给定字号 / 字重 / 字距、颜色。
func fullMono(c *ui.Context, text string, size float32, weight int, tracking float32, col ui.Color) ui.Element {
	return typo.Mono(ui.Text(c, text)).FontSize(size).FontWeight(weight).LetterSpacing(tracking).
		TextColor(col).SingleLine()
}

// fullBarAnim 是「淡入淡出 + 位移」那一档动画：「减少动态效果」时用一次到位。
//
// 全屏播放器自己不再用它（旧版藏 / 显界面的动画已删），首页的「今日一张」轮播
// （`homepage_overview.go`）还在用，所以留在这里。
func fullBarAnim(c *ui.Context) ui.Animation {
	if c.Preferences().ReduceMotion {
		return motion.Snap
	}
	return ui.Smooth
}

// fullTexts 记着几行「由几个数拼出来」的字，输入不变就原样返回。
type fullTexts struct {
	nowIdx, nowN int
	now          string
	rate         float64
	rateStr      string
	off          int
	offStr       string
	mode         app.PlayMode
	modeStr      string
	qualKey      string
	qualBadge    string
	qualHiRes    bool
	qualNote     string
	pathKey      string
	localFormat  string
}

// nowPlaying 是顶栏元数据 `NOW PLAYING · i / n`。
func (t *fullTexts) nowPlaying(idx, n int) string {
	if t.now == "" || t.nowIdx != idx || t.nowN != n {
		t.nowIdx, t.nowN = idx, n
		t.now = "NOW PLAYING"
		if n > 0 && idx >= 0 {
			t.now += " · " + strconv.Itoa(idx+1) + " / " + strconv.Itoa(n)
		}
	}
	return t.now
}

// rateText 是倍速键上的字（`1×`）。
func (t *fullTexts) rateText(r float64) string {
	if t.rateStr == "" || t.rate != r {
		t.rate, t.rateStr = r, fullRateText(r)
	}
	return t.rateStr
}

// offsetText 是歌词偏移的读数。
func (t *fullTexts) offsetText(ms int) string {
	if t.offStr == "" || t.off != ms {
		t.off, t.offStr = ms, fullOffsetText(ms)
	}
	return t.offStr
}

// modeLabel 是播放模式键的无障碍名字。
func (t *fullTexts) modeLabel(m app.PlayMode) string {
	if t.modeStr == "" || t.mode != m {
		t.mode, t.modeStr = m, "切换播放模式："+m.Desc()
	}
	return t.modeStr
}

// qualityMeta 缓存音质徽章与码率说明（避免每帧 strings.ToUpper 分配）。
func (t *fullTexts) qualityMeta(q string) (badge string, hires bool, note string) {
	if q == "" {
		return "", false, ""
	}
	if t.qualKey != q {
		t.qualKey = q
		t.qualBadge, t.qualHiRes = fullQualityLabel(q)
		t.qualNote = q
	}
	return t.qualBadge, t.qualHiRes, t.qualNote
}

// formatBadge 返回本地音频扩展名格式徽章（如 FLAC / MP3 / M4A），按路径缓存。
func (t *fullTexts) formatBadge(path string) string {
	if path == "" {
		return ""
	}
	if t.pathKey != path {
		t.pathKey = path
		ext := strings.TrimPrefix(filepath.Ext(path), ".")
		t.localFormat = strings.ToUpper(ext)
	}
	return t.localFormat
}
