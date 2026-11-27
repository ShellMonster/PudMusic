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
