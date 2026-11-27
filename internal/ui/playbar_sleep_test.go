package ui

import "testing"

func TestTheSleepMenuSetsAndClearsTheTimer(t *testing.T) {
	tt, a, s := rateBarTester(t, pbWideW)

	if err := tt.Click("倍速与定时"); err != nil {
		t.Fatalf("点不开倍速与定时：%v（画面：%q）", err, tt.Texts())
	}
	if !tt.HasText("30 分钟") || !tt.HasText("放完这首") {
		t.Fatalf("合并浮层缺睡眠定时档位：%q", tt.Texts())
	}
	if err := tt.Click("睡眠定时 30 分钟"); err != nil {
		t.Fatal(err)
	}
	if a.Snapshot().SleepAt.IsZero() {
		t.Fatalf("选完 30 分钟之后：SleepAt=%v", a.Snapshot().SleepAt)
	}
	tt.Frame()
	if !hasToast(s, "将在 30 分钟后暂停播放") {
		t.Fatalf("设了定时没说一句，提示有 %q", dropToastTexts(s))
	}
	if !tt.HasText("30m") && !tt.HasText("29m") {
		t.Errorf("设了 30 分钟睡眠定时后按钮上没有迷你角标：%q", tt.Texts())
	}

	if !s.sleepOpen {
		if err := tt.Click("倍速与定时"); err != nil {
			t.Fatal(err)
		}
	}
	if err := tt.Click("关闭定时"); err != nil {
		t.Fatal(err)
	}
	if !a.Snapshot().SleepAt.IsZero() {
		t.Error("点了关闭定时，定时器还在")
	}
	tt.Frame()
	if !hasToast(s, "已关闭睡眠定时") {
		t.Errorf("关了定时没说一句，提示有 %q", dropToastTexts(s))
	}
}
