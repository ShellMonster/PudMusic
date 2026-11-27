package ui

import (
	"testing"
	"time"

	"github.com/ShellMonster/PudMusic/internal/app"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/tok"
	"github.com/egoist/mygo/ui"
)

// pbWideW 是「播放条按宽排摆全部键」的测试窗口宽（> 1024，原型 index.html:938 断点之上）。
const pbWideW = 1200

// pbShell 建一个放着本地 FLAC 的外壳（窗口 w×800）。
func pbShell(t *testing.T, w int) (*Shell, *ui.Tester) {
	t.Helper()
	b := newTestShell(t, at(w, 800), withSettings(app.DefaultSettings("")))
	openATrack(t, b.s)
	homeFrame(b.tt)
	return b.s, b.tt
}

// settlePop 推钟让弹层的 PopIn 走完（Tester 的钟站着不动）。
func settlePop(tt *ui.Tester) {
	tt.Frame()
	tt.Advance(400 * time.Millisecond)
	homeFrame(tt)
}

// TestThePlayBarDropsSecondaryKeysInANarrowWindow 锁定底部播放坞响应式收起规则：
//   - 宽窗口（1280）：全部主控与右侧控件都可见（含音质·EQ 药丸、静音+76px 音量滑块、倍速与定时、播放模式）；
//   - 中等窗口（960）：仍保留音质·EQ 药丸、播放模式、倍速与定时、静音与音量滑块；
//   - 窄窗口（760 < 820）：仅隐藏 76px 音量滑块，保留静音键与所有核心控制。
func TestThePlayBarDropsSecondaryKeysInANarrowWindow(t *testing.T) {
	core := []string{"播放模式", "上一首", "下一首", "倍速与定时", "音质与均衡器", "静音", "歌词", "播放列表"}

	_, wide := pbShell(t, 1280)
	for _, l := range append(append([]string{}, core...), "音量") {
		if _, ok := wide.Find(l); !ok {
			t.Errorf("1280 宽时播放条上没有「%s」", l)
		}
	}

	_, mid := pbShell(t, 960)
	for _, l := range append(append([]string{}, core...), "音量") {
		if _, ok := mid.Find(l); !ok {
			t.Errorf("960 宽时播放条上丢了「%s」（新播放坞 960 仍应保留）", l)
		}
	}

	_, narrow := pbShell(t, 760)
	if _, ok := narrow.Find("音量"); ok {
		t.Errorf("760 宽（< 820）时播放条上还有音量滑块")
	}
	for _, l := range core {
		if _, ok := narrow.Find(l); !ok {
			t.Errorf("760 宽时播放条上丢了核心键「%s」", l)
		}
	}
}

// TestTheSleepPopChecksTheCurrentStep 锁定合并弹层中当前睡眠定时档位高亮（AccentSoft / AccentText），
// 其余未选档位不高亮。
func TestTheSleepPopChecksTheCurrentStep(t *testing.T) {
	s, tt := pbShell(t, 1280)
	s.app.SetSleepTimer(30 * time.Minute)
	t.Cleanup(s.app.CancelSleepTimer)
	homeFrame(tt)
	if err := tt.Click("倍速与定时"); err != nil {
		t.Fatal(err)
	}
	settlePop(tt)

	accent := tok.Of(BuildTheme(s.app.SettingsSnapshot(), false)).AccentText
	on, ok := tt.Find("睡眠定时 30 分钟")
	if !ok {
		t.Fatalf("倍速与定时弹层没有 30 分钟那一档，文字 %q", tt.Texts())
	}
	off, ok := tt.Find("睡眠定时 15 分钟")
	if !ok {
		t.Fatalf("倍速与定时弹层没有 15 分钟那一档，文字 %q", tt.Texts())
	}
	if n := countNear(tt.Image(), on, accent); n == 0 {
		t.Error("当前那一档（30 分钟）没有高亮 accent-text")
	}
	if n := countNear(tt.Image(), off, accent); n != 0 {
		t.Errorf("没选的 15 分钟那一档有 %d 个 accent 像素", n)
	}
}

// TestPlayBarPopsNearTheRightEdgeAlignRight 锁定弹层防溢出对齐：靠右的音质·EQ 弹层右对齐贴锚点右缘，
// 居中的倍速与定时弹层左对齐贴锚点左缘。
func TestPlayBarPopsNearTheRightEdgeAlignRight(t *testing.T) {
	s, tt := pbShell(t, 1280)

	pill, ok := tt.Find("音质与均衡器")
	if !ok {
		t.Fatalf("播放条上找不到音质与均衡器药丸，文字 %q", tt.Texts())
	}
	if err := tt.Click("音质与均衡器"); err != nil {
		t.Fatal(err)
	}
	settlePop(tt)
	// 弹层内容在窗口右边界之内且贴药丸右缘（由 pbPopAlignEnd 决定）
	eqTitle, ok := tt.Find("在线音质档位")
	if !ok || !s.qualityOpen {
		t.Fatalf("音质与均衡器弹层没开，文字 %q", tt.Texts())
	}
	if eqTitle.X+392-28 > 1280 {
		t.Errorf("音质与均衡器弹层超出了 1280 宽的右边界（内容左缘 %.1f）", eqTitle.X)
	}
	if pill.X+pill.W < eqTitle.X {
		t.Errorf("音质与均衡器弹层（x=%.1f）跑到锚点右缘（%.1f）之外了", eqTitle.X, pill.X+pill.W)
	}
	s.qualityOpen = false
	homeFrame(tt)

	more, _ := tt.Find("倍速与定时")
	if err := tt.Click("倍速与定时"); err != nil {
		t.Fatal(err)
	}
	settlePop(tt)
	heading, ok := tt.Find("播放倍速")
	if !ok || !s.sleepOpen {
		t.Fatalf("倍速与定时弹层没开")
	}
	// 面板内边距为 14（space.Px14），居中锚点离右缘 > 320，因此弹层左缘贴锚点左缘。
	if d := heading.X - 14 - more.X; d < -1 || d > 1 {
		t.Errorf("倍速与定时键左缘 %.1f、弹层左缘 %.1f：离右边远的弹层该左对齐", more.X, heading.X-14)
	}
}
