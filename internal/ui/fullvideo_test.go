package ui

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/ShellMonster/PudMusic/internal/app"
	"github.com/ShellMonster/PudMusic/internal/service/bili"
	"github.com/ShellMonster/PudMusic/internal/service/lyrics"
	"github.com/ShellMonster/PudMusic/internal/service/video"
	mygoui "github.com/egoist/mygo/ui"
)

func videoTester(t *testing.T) (*Shell, *mygoui.Tester) {
	s, tt, _ := videoTesterQN(t)
	return s, tt
}

// videoTesterQN 另外给出一份「每次开视频用了哪一档」的记录。
func videoTesterQN(t *testing.T) (*Shell, *mygoui.Tester, *[]bili.VideoQuality) {
	t.Helper()
	var qns []bili.VideoQuality
	if !video.Supported() {
		t.Skip("这个平台没有视频解码器")
	}
	s, tt := onlineTester(t, multiPages(), false)
	b, err := os.ReadFile("../service/video/testdata/frag.mp4")
	if err != nil {
		t.Fatal(err)
	}
	s.app.SetVideoOpener(func(_ context.Context, _ app.Item, pos time.Duration, qn bili.VideoQuality) (*video.Session, error) {
		qns = append(qns, qn)
		return video.Start(video.Config{TempDir: t.TempDir(), Fetch: func(_ context.Context, from, to int64) ([]byte, error) {
			return b[from:min(to, int64(len(b)))], nil
		}}, pos), nil
	})
	waitFrames(t, tt, "页面看到在线那首开始播", func() bool {
		return s.pageInput().Playback.HasTrack
	})
	s.openFullPlayer()
	tt.Frame()
	return s, tt, &qns
}

// TestAnOnlineVideoShowsSwitchMVPillInLyricsStage 锁定在线投稿在歌词舞台显示「切换看 MV →」胶囊。
func TestAnOnlineVideoShowsSwitchMVPillInLyricsStage(t *testing.T) {
	_, tt := videoTester(t)
	if _, ok := tt.Find("切换看 MV →"); !ok {
		t.Fatalf("在线曲目歌词舞台上没有「切换看 MV →」胶囊，文字有 %q", tt.Texts())
	}
}

// TestALocalFileHasNoSwitchMVPill 锁定本地音频不显示「切换看 MV →」胶囊。
func TestALocalFileHasNoSwitchMVPill(t *testing.T) {
	s, tt, _ := fullTester(t)
	s.openFullPlayer()
	tt.Frame()
	if _, ok := tt.Find("切换看 MV →"); ok {
		t.Fatal("本地文件没有视频，不该有「切换看 MV →」按钮")
	}
}

// TestSwitchingToMVCinemaStarts16x9VideoAndLeavingStopsItCleanly 锁定：
// 点击「切换看 MV →」进入 MV 影院模式并自动启动视频、呈现居中 16:9 画布与右上角弹幕药丸；
// 切回歌词舞台后干净停止视频解码、恢复「切换看 MV →」。
func TestSwitchingToMVCinemaStarts16x9VideoAndLeavingStopsItCleanly(t *testing.T) {
	s, tt := videoTester(t)
	if err := tt.Click("切换看 MV →"); err != nil {
		t.Fatal(err)
	}
	waitFrames(t, tt, "MV 影院画布出现", func() bool { _, ok := tt.Find("MV 影院画面"); return ok })
	r, _ := tt.Find("MV 影院画面")
	if got, want := r.H/r.W, float32(9)/16; got < want-0.01 || got > want+0.01 {
		t.Errorf("MV 影院画布 %.0f×%.0f，应当是 16:9", r.W, r.H)
	}
	if _, ok := tt.Find("弹幕：开"); !ok {
		t.Errorf("MV 影院右上角缺少弹幕开关药丸：%q", tt.Texts())
	}
	waitFrames(t, tt, "视频第一帧解码完成", func() bool { return s.vv.bm != nil })

	// 切回歌词舞台：视频干净停止。
	if err := tt.Click("歌词舞台"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if s.full.mode != fullModeLyrics || s.app.VideoPhase() != app.VideoOff {
		t.Fatalf("切回歌词舞台后视频未干净停止：mode=%v phase=%v", s.full.mode, s.app.VideoPhase())
	}
	if _, ok := tt.Find("切换看 MV →"); !ok {
		t.Fatal("切回歌词舞台后「切换看 MV →」胶囊没回来")
	}
}

// TestEscLeavesMVCinemaBeforeItClosesTheFullPlayer 锁定：在 MV 影院按第一下 Esc 退回歌词舞台并停视频，
// 第二下 Esc 才关闭满屏播放器。
func TestEscLeavesMVCinemaBeforeItClosesTheFullPlayer(t *testing.T) {
	s, tt := videoTester(t)
	if err := tt.Click("MV 影院"); err != nil {
		t.Fatal(err)
	}
	waitFrames(t, tt, "MV 影院画布出现", func() bool { _, ok := tt.Find("MV 影院画面"); return ok })

	tt.Key(0, mygoui.KeyEscape)
	tt.Frame()
	if s.full.mode != fullModeLyrics || s.full.theater || !s.full.open {
		t.Fatalf("第一下 Esc 应该只退出 MV 影院：mode=%v theater=%v open=%v", s.full.mode, s.full.theater, s.full.open)
	}
	if s.app.VideoPhase() != app.VideoOff {
		t.Error("退出 MV 影院后视频没有停止")
	}

	tt.Key(0, mygoui.KeyEscape)
	tt.Frame()
	if !s.full.open || s.full.phase != fullOut {
		t.Fatalf("第二下 Esc 应该进入满屏退场：open=%v phase=%v", s.full.open, s.full.phase)
	}
	settleFull(t, tt)
	if s.full.open {
		t.Fatal("退场动画完成后满屏还开着")
	}
}

// TestMVCinemaDanmakuPillTogglesDanmakuPref 锁定 MV 影院右上角弹幕药丸切换 ShowDanmaku 偏好。
func TestMVCinemaDanmakuPillTogglesDanmakuPref(t *testing.T) {
	s, tt := videoTester(t)
	if err := tt.Click("MV 影院"); err != nil {
		t.Fatal(err)
	}
	waitFrames(t, tt, "MV 影院画布出现", func() bool { _, ok := tt.Find("弹幕：开"); return ok })
	if err := tt.Click("弹幕：开"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if s.app.FullPlayerPrefs().ShowDanmaku {
		t.Fatal("点了「弹幕：开」后 ShowDanmaku 仍为 true")
	}
	if _, ok := tt.Find("弹幕：关"); !ok {
		t.Errorf("关闭弹幕后药丸未变成「弹幕：关」：%q", tt.Texts())
	}
}

func TestKaraokeSweepsAcrossTheLine(t *testing.T) {
	rows := []lyrics.Row{{At: 10 * time.Second, Text: "a"}, {At: 20 * time.Second, Text: "b"}}
	for _, c := range []struct {
		now  time.Duration
		want float32
	}{{9 * time.Second, 0}, {10 * time.Second, 0}, {14250 * time.Millisecond, 0.5}, {19 * time.Second, 1}} {
		if got := karaokeFrac(rows, 0, c.now); got < c.want-0.01 || got > c.want+0.01 {
			t.Errorf("at %v: %.2f, want %.2f", c.now, got, c.want)
		}
	}
	if got := karaokeFrac(rows, 1, 22*time.Second); got <= 0 || got >= 1 {
		t.Errorf("last line at 2s: %.2f", got)
	}
}

// TestTheQualityMenuListsTheAvailableTiersAndRestartsInPlace 锁定 MV 影院右上角清晰度药丸：
// 只有一档时不显示；多档时列出各清晰度并在原地切换重启解码，不离开 MV 影院。
func TestTheQualityMenuListsTheAvailableTiersAndRestartsInPlace(t *testing.T) {
	s, tt, qns := videoTesterQN(t)
	if err := tt.Click("MV 影院"); err != nil {
		t.Fatal(err)
	}
	waitFrames(t, tt, "MV 影院画布出现", func() bool { _, ok := tt.Find("MV 影院画面"); return ok })
	if _, ok := tt.Find("清晰度"); ok {
		t.Fatal("只有一档（或不知道有几档）时不该画画质键")
	}
	s.app.SetVideoQualitiesForTest([]bili.VideoQuality{bili.VideoQuality360, bili.VideoQuality480, bili.VideoQuality720, bili.VideoQuality1080}, bili.VideoQuality720)
	tt.Frame()
	if err := tt.Click("清晰度"); err != nil {
		t.Fatalf("没有画质键：%v（文字 %q）", err, tt.Texts())
	}
	tt.Frame()
	for _, q := range []string{"360P", "480P", "720P", "1080P"} {
		if _, ok := tt.Find(q); !ok {
			t.Fatalf("菜单里没有 %s，文字有 %q", q, tt.Texts())
		}
	}
	if err := tt.Click("1080P"); err != nil {
		t.Fatal(err)
	}
	waitFrames(t, tt, "按新画质重开", func() bool { return len(*qns) == 2 })
	if (*qns)[1] != bili.VideoQuality1080 {
		t.Errorf("重开用的画质 %v，应当是 1080P", (*qns)[1])
	}
	if s.full.mode != fullModeMV || s.app.VideoPhase() == app.VideoOff {
		t.Error("换画质不该退出 MV 影院或关掉视频")
	}
}

// TestMVCinemaStopsVideoOnNilOrNonVideoTrackAndRestartsOnReturn 锁定 MV 影院在切歌时的视频与 mvTrackKey 清理：
// 从在线视频切到本地无视频曲目、再切回同一首在线视频时，中间停止视频并清空 mvTrackKey，切回后重新启动视频；
// 从在线视频切到无曲目（空队列）、再切回同一首在线视频时同样停止并重启。
// 曾经出错的行为：无视频或无曲目时未清 mvTrackKey，切回同一首在线视频后不会再次拉起解码。
func TestMVCinemaStopsVideoOnNilOrNonVideoTrackAndRestartsOnReturn(t *testing.T) {
	s, tt, qns := videoTesterQN(t)
	onlineTrack, ok := s.app.CurrentItem()
	if !ok {
		t.Fatal("缺少初始在线视频曲目")
	}

	if err := tt.Click("MV 影院"); err != nil {
		t.Fatal(err)
	}
	waitFrames(t, tt, "首次启动 MV 视频", func() bool {
		return len(*qns) == 1 && s.vv.bm != nil && s.app.VideoPhase() != app.VideoOff
	})
	s.app.Pause()
	if s.full.mvTrackKey == "" {
		t.Fatal("MV 启动后 mvTrackKey 为空")
	}

	// 1. 切到本地无视频曲目：必须停止视频并清空 mvTrackKey。
	if err := s.app.Enqueue(app.LocalItem(flacPath(t))); err != nil {
		t.Fatalf("加入本地无视频曲目失败：%v", err)
	}
	localIdx := s.app.Queue().Len() - 1
	if err := s.app.PlayAt(localIdx); err != nil {
		t.Fatalf("切到本地无视频曲目失败：%v", err)
	}
	waitFrames(t, tt, "切到本地无视频曲目", func() bool {
		return s.app.Snapshot().HasTrack && !s.app.VideoAvailable()
	})
	s.app.Pause()
	tt.Frame()
	if s.app.VideoPhase() != app.VideoOff {
		t.Fatalf("切到本地无视频曲目后视频未停止：phase=%v", s.app.VideoPhase())
	}
	if s.vv.bm != nil {
		t.Error("切到本地无视频曲目后残留旧视频位图")
	}
	if s.full.mvTrackKey != "" {
		t.Errorf("切到本地无视频曲目后 mvTrackKey 未清空：%q", s.full.mvTrackKey)
	}
	if !tt.HasText("当前曲目无视频画面") {
		t.Errorf("本地无视频曲目未展示无视频提示卡：%q", tt.Texts())
	}

	// 2. 切回同一首在线视频：应重新拉起视频解码。
	beforeReturn := len(*qns)
	if err := s.app.PlayAt(0); err != nil {
		t.Fatalf("切回在线视频曲目失败：%v", err)
	}
	waitFrames(t, tt, "切回同一首在线视频后重启 MV", func() bool {
		return s.app.VideoAvailable() && len(*qns) == beforeReturn+1 && s.vv.bm != nil && s.app.VideoPhase() != app.VideoOff
	})
	s.app.Pause()
	if s.full.mode != fullModeMV || s.full.mvTrackKey == "" {
		t.Fatalf("切回同一首在线视频后状态不对：mode=%v mvTrackKey=%q", s.full.mode, s.full.mvTrackKey)
	}

	// 3. 切到无曲目（空队列）：必须停止视频并清空 mvTrackKey，同时保留 MV 模式。
	s.app.ClearQueue()
	waitFrames(t, tt, "清空队列进入无曲目态", func() bool { return !s.app.Snapshot().HasTrack })
	tt.Frame()
	if s.app.VideoPhase() != app.VideoOff {
		t.Fatalf("无曲目时视频未停止：phase=%v", s.app.VideoPhase())
	}
	if s.vv.bm != nil {
		t.Error("无曲目时残留旧视频位图")
	}
	if s.full.mvTrackKey != "" {
		t.Errorf("无曲目时 mvTrackKey 未清空：%q", s.full.mvTrackKey)
	}
	if s.full.mode != fullModeMV {
		t.Errorf("无曲目过渡不应丢掉 MV 模式：mode=%v", s.full.mode)
	}

	// 4. 再次放回同一首在线视频：应重新拉起视频解码。
	beforeNilReturn := len(*qns)
	if err := s.app.Enqueue(onlineTrack); err != nil {
		t.Fatalf("重新加入在线曲目失败：%v", err)
	}
	waitFrames(t, tt, "无曲目后放回同一首在线视频重启 MV", func() bool {
		return s.app.VideoAvailable() && len(*qns) == beforeNilReturn+1 && s.vv.bm != nil && s.app.VideoPhase() != app.VideoOff
	})
	if s.full.mvTrackKey == "" {
		t.Error("无曲目恢复后 mvTrackKey 为空")
	}
}

// TestClosingFullPlayerStopsMVImmediatelyAndDoesNotRestartDuringExit 锁定：
// 调用 closeFullPlayer 后立即停止 MV 视频（不等 240ms 退场动画结束），
// 且退场动画期间渲染的帧不会重新拉起 MV 解码或展示加载转圈。
// 曾经出错的行为：closeFullPlayer 等 finishFullPlayer 才停视频，退场期间仍可能维持或重启 MV。
func TestClosingFullPlayerStopsMVImmediatelyAndDoesNotRestartDuringExit(t *testing.T) {
	s, tt, qns := videoTesterQN(t)
	if err := tt.Click("MV 影院"); err != nil {
		t.Fatal(err)
	}
	waitFrames(t, tt, "MV 第一帧解码完成", func() bool {
		return len(*qns) == 1 && s.vv.bm != nil && s.app.VideoPhase() != app.VideoOff
	})

	// 开始 240ms 退场动画：调用返回时视频必须已经立刻停止。
	s.closeFullPlayer()
	if !s.fullClosing() {
		t.Fatalf("closeFullPlayer 后应进入 fullClosing：open=%v phase=%v", s.full.open, s.full.phase)
	}
	if s.app.VideoPhase() != app.VideoOff {
		t.Fatalf("closeFullPlayer 未立即停止视频：phase=%v", s.app.VideoPhase())
	}
	if s.vv.bm != nil {
		t.Error("closeFullPlayer 未立即回收视频位图")
	}
	if s.full.mvTrackKey != "" {
		t.Errorf("closeFullPlayer 未清空 mvTrackKey：%q", s.full.mvTrackKey)
	}

	// 退场 240ms 期间连续渲染多帧，均处于 fullClosing 且不得重启视频。
	tt.Frame()
	for range 4 {
		tt.Advance(40 * time.Millisecond)
		tt.Frame()
		if !s.fullClosing() {
			t.Fatalf("240ms 退场尚未结束不应提前拆树：open=%v phase=%v", s.full.open, s.full.phase)
		}
		if s.app.VideoPhase() != app.VideoOff {
			t.Fatalf("退场动画期间视频被重新启动：phase=%v", s.app.VideoPhase())
		}
		if len(*qns) != 1 {
			t.Fatalf("退场动画期间重复调用了 VideoOpener：count=%d want 1", len(*qns))
		}
		if s.full.mvTrackKey != "" {
			t.Errorf("退场动画期间重新写入了 mvTrackKey：%q", s.full.mvTrackKey)
		}
		if _, ok := tt.Find("正在加载视频"); ok {
			t.Error("退场动画期间不应展示视频加载转圈")
		}
	}

	// 推过 240ms 完成退场。
	tt.Advance(120 * time.Millisecond)
	tt.Frame()
	if s.full.open || s.full.phase != fullGone {
		t.Fatalf("超过 240ms 后退场未完成：open=%v phase=%v", s.full.open, s.full.phase)
	}
	if len(*qns) != 1 || s.app.VideoPhase() != app.VideoOff {
		t.Fatalf("退场结束后视频状态异常：opens=%d phase=%v", len(*qns), s.app.VideoPhase())
	}
}
