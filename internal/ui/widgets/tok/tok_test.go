package tok

import (
	"testing"

	"github.com/ShellMonster/PudMusic/internal/ui/widgets/ink"
	"github.com/egoist/mygo/ui"
)

// TestBasePaletteMatchesPrototypeTokens 锁住浅色 / 深色基础画布与语义令牌对齐原型 styles.css。
func TestBasePaletteMatchesPrototypeTokens(t *testing.T) {
	light := Base(false, "neutral")
	if light.Bg != ui.Hex("#FAFAFB") || light.BgElevated != ui.Hex("#FFFFFF") ||
		light.Side != ui.Hex("#F3F4F6") || light.Inspector != ui.Hex("#F6F7F9") ||
		light.Surface != ui.Hex("#FFFFFF") || light.Surface2 != ui.Hex("#EFEFF2") ||
		light.Line != ui.Hex("#E5E7EB") || light.LineSoft != ui.Hex("#EEF0F3") ||
		light.LineStrong != ui.Hex("#D1D5DB") || light.Text != ui.Hex("#111827") ||
		light.Text2 != ui.Hex("#52525B") || light.Text3 != ui.Hex("#8E8E98") ||
		light.Heart != ui.Hex("#F43F5E") || light.Ok != ui.Hex("#059669") ||
		light.Warn != ui.Hex("#D97706") || light.Err != ui.Hex("#DC2626") {
		t.Errorf("浅色基础令牌不匹配原型：%+v", light)
	}

	dark := Base(true, "neutral")
	if dark.Bg != ui.Hex("#111113") || dark.BgElevated != ui.Hex("#18181C") ||
		dark.Side != ui.Hex("#151518") || dark.Inspector != ui.Hex("#141417") ||
		dark.Surface != ui.Hex("#1A1A1F") || dark.Surface2 != ui.Hex("#232329") ||
		dark.Text != ui.Hex("#F4F4F5") || dark.Text2 != ui.Hex("#A1A1AA") ||
		dark.Text3 != ui.Hex("#71717A") || dark.Heart != ui.Hex("#F43F5E") ||
		dark.Ok != ui.Hex("#34D399") || dark.Warn != ui.Hex("#FBBF24") ||
		dark.Err != ui.Hex("#F87171") {
		t.Errorf("深色基础令牌不匹配原型：%+v", dark)
	}
}

// TestAccentPresetsDistinguishNeutralAndCobaltInDark 锁住深色下 neutral 与 cobalt 虽然共用
// #38BDF8 作为 Accent，但 PrimaryBg / PrimaryFg / Accent2 不同且 tok.Of 能准确区分。
func TestAccentPresetsDistinguishNeutralAndCobaltInDark(t *testing.T) {
	dn := Base(true, "neutral")
	dc := Base(true, "cobalt")
	if dn.PrimaryBg != ui.Hex("#FFFFFF") || dn.PrimaryFg != ui.Hex("#09090B") || dn.Accent2 != ui.Hex("#818CF8") {
		t.Errorf("深色 neutral 主控/辅助色不对：%+v", dn)
	}
	if dc.PrimaryBg != ui.Hex("#38BDF8") || dc.PrimaryFg != ui.Hex("#082F49") || dc.Accent2 != ui.Hex("#60A5FA") {
		t.Errorf("深色 cobalt 主控/辅助色不对：%+v", dc)
	}

	for _, name := range AccentNames {
		for _, dark := range []bool{false, true} {
			want := Base(dark, name)
			th := ui.LightTheme()
			if dark {
				th = ui.DarkTheme()
			}
			th.Background = want.Bg
			th.Text = want.Text
			th.TextMuted = want.Text2
			th.Accent = want.Accent
			th.AccentText = want.AccentInk
			if got := Of(th); got != want {
				t.Errorf("%s dark=%v: Of(th) = %+v, want %+v", name, dark, got, want)
			}
		}
	}
}

// TestDynamicPaletteClampsContrast 锁住动态封面色在深浅底上都保持主控高对比且点缀字 ≥4.5:1。
func TestDynamicPaletteClampsContrast(t *testing.T) {
	for _, dark := range []bool{false, true} {
		p := Dynamic(dark, ui.Hex("#FFE600"))
		if r := ink.Ratio(p.AccentText, p.Bg); r < ink.TextContrast {
			t.Errorf("dark=%v: Dynamic AccentText 对比度只有 %.2f:1", dark, r)
		}
		if r := ink.Ratio(p.PrimaryFg, p.PrimaryBg); r < ink.TextContrast {
			t.Errorf("dark=%v: Dynamic PrimaryFg/PrimaryBg 对比度只有 %.2f:1", dark, r)
		}
	}
}

// TestLayoutSizeConstantsMatchPrototype 锁住外壳尺寸常量对齐原型 styles.css。
func TestLayoutSizeConstantsMatchPrototype(t *testing.T) {
	if SideW != 236 || SideCollapsedW != 68 || TopH != 52 || BarH != 72 || InspectorW != 320 {
		t.Errorf("布局尺寸常量不匹配：SideW=%v SideCollapsedW=%v TopH=%v BarH=%v InspectorW=%v",
			SideW, SideCollapsedW, TopH, BarH, InspectorW)
	}
}
