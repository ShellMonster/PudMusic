package typo

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// TestRegisterInitializesMonoWithoutBundledSerif：Register 定下等宽字体族，
// 不再向系统字体表注册随包宋体。
func TestRegisterInitializesMonoWithoutBundledSerif(t *testing.T) {
	if err := Register(); err != nil {
		t.Fatalf("Register 失败：%v", err)
	}
	if DisplayFamily != "" {
		t.Errorf("DisplayFamily = %q，期望空串（使用系统无衬线）", DisplayFamily)
	}
	if monoFamily == "" {
		t.Error("等宽字体那一族没定下来")
	}
	for _, f := range ui.FontFamilies() {
		if f.Name == "PudMusic Serif" {
			t.Errorf("字体表里不应再注册随包宋体 %q", f.Name)
		}
	}
}

// TestDisplayUsesModernSansWithTightTracking：Display 用系统无衬线粗体加紧凑负字距，
// 同一段标题比不加负字距的系统粗体更紧（更窄）。
func TestDisplayUsesModernSansWithTightTracking(t *testing.T) {
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Column(c).Children(func() {
			ui.Row(c).Children(func() {
				Display(ui.Text(c, "Acoustic Studio 发现音乐"), 32).SingleLine()
			})
			ui.Row(c).Children(func() {
				ui.Text(c, "Acoustic Studio 发现音乐 ").FontSize(32).FontWeight(700).SingleLine()
			})
		})
	}, 700, 140)
	tt.Frame()
	tight, ok := tt.Find("Acoustic Studio 发现音乐")
	if !ok {
		t.Fatalf("没画出 Display 标题，文字有 %q", tt.Texts())
	}
	plain, ok := tt.Find("Acoustic Studio 发现音乐 ")
	if !ok {
		t.Fatalf("没画出对照无衬线粗体")
	}
	if tight.W >= plain.W {
		t.Errorf("Display 宽 %.1f，不小于无负字距对照行 %.1f——紧凑负字距没生效", tight.W, plain.W)
	}
}

// TestMonoUsesTabularNumbers：Mono 等宽字体下 1111 与 8888 占同样宽。
func TestMonoUsesTabularNumbers(t *testing.T) {
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Column(c).Children(func() {
			ui.Row(c).Children(func() { Mono(ui.Text(c, "11:11")).FontSize(14).SingleLine() })
			ui.Row(c).Children(func() { Mono(ui.Text(c, "88:88")).FontSize(14).SingleLine() })
		})
	}, 300, 80)
	tt.Frame()
	a, okA := tt.Find("11:11")
	b, okB := tt.Find("88:88")
	if !okA || !okB {
		t.Fatalf("没画出等宽数字：%q", tt.Texts())
	}
	diff := a.W - b.W
	if diff < 0 {
		diff = -diff
	}
	if diff > 1.0 {
		t.Errorf("Mono 下 11:11 宽 %.2f 与 88:88 宽 %.2f 不一致", a.W, b.W)
	}
}

// TestEyebrowIsUppercaseMonoAndTracked：Eyebrow 全大写、比不加字距宽。
func TestEyebrowIsUppercaseMonoAndTracked(t *testing.T) {
	tt := ui.NewTester(func(c *ui.Context) {
		// 放进 Row：根上的 Text 默认占满整行宽，量不出字本身多宽。
		ui.Column(c).Children(func() {
			ui.Row(c).Children(func() { Eyebrow(c, "album of the day") })
			ui.Row(c).Children(func() {
				Mono(ui.Text(c, "ALBUM OF THE DAY! ")).FontSize(EyebrowSize).FontWeight(400).SingleLine()
			})
		})
	}, 600, 100)
	tt.Frame()
	tracked, ok := tt.Find("ALBUM OF THE DAY")
	if !ok {
		t.Fatalf("没有全大写的那一行，文字有 %q", tt.Texts())
	}
	plain, ok := tt.Find("ALBUM OF THE DAY! ")
	if !ok {
		t.Fatalf("对照行没画出来")
	}
	// 对照行多两个字符；加了 0.2em 字距的那一行仍然更宽，说明字距真的加上了。
	if tracked.W <= plain.W {
		t.Errorf("Eyebrow 宽 %.1f，不加字距的对照行宽 %.1f——字距没加上", tracked.W, plain.W)
	}
}
