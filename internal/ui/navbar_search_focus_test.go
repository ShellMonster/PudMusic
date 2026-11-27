package ui

import (
	"image/color"
	"testing"

	"github.com/ShellMonster/PudMusic/internal/ui/widgets/tok"
	"github.com/egoist/mygo/ui"
)

// 这一族钉的是票 #453 的头两条：**顶栏那个搜索框聚焦时有一圈看得见的指示**，
// 而且那一圈**和同应用另一个搜索框是同一档**。
//
// ## 为什么这两条要钉在一起
//
// 顶栏这一枚的框里装的是 `ui.TextInputBase`——**没有描边**；而框架对 `kindInput`
// 一律不画焦点环（`mygo@v0.7.3/ui/paint.go:384` 的 `e.kind != kindInput`）。
// 于是聚焦时唯一的变化是底色 20% → 30%，浅色底上几乎读不出来。
//
// 而同一个应用里另两枚搜索框（收藏夹 / 本地音乐那枚可展开的搜索、歌词搜索框）
// 走的是框架的 `ui.TextInput`——**有 1px 描边，聚焦时描边变主色**。
//
// **同一个动作两种反应**：所以这一票不是「给顶栏加一圈环」，是「照那一档来」。

// TestTheTopBarSearchBoxHasAVisibleFocusRing 钉验收第 1 条：**聚焦时有一圈看得见
// 的指示**（浅色主题也要看得见）。
//
// 判据是**那一圈和没聚焦时不一样，而且明显不一样**：聚焦前是主题的描边色，
// 聚焦后是主色——两者差得开，用户才知道「焦点在这儿」。
//
// ⚠️ **深浅两套都量**：浅色下主色和描边色的差比深色下小（深色下描边是半透明白），
// 只量一套就只验了一半。
func TestTheTopBarSearchBoxHasAVisibleFocusRing(t *testing.T) {
	for _, dark := range []bool{false, true} {
		name := "浅色"
		if dark {
			name = "深色"
		}
		t.Run(name, func(t *testing.T) {
			s, tt := newShell(t, systemIsDark(dark))
			tt.SetFocused(true)
			tt.Move(900, 500)
			tt.Frame()
			th := BuildTheme(s.app.SettingsSnapshot(), dark)

			r, ok := tt.Find(searchLabel)
			if !ok {
				t.Fatalf("顶栏上没有搜索框，文字有 %q", tt.Texts())
			}
			mid := int(r.Y + r.H/2)
			borderX := clampX(tt.Image(), int(r.X)-(searchPadX+int(tok.IconSm)+searchGap)-1)

			// ① 静止那一档：描边是主题的 `line` 压在 `surface-2` 底色上。
			idle := tt.Image().RGBAAt(borderX, mid)
			wantIdle := over(tok.Of(th).Line, tok.Of(th).Surface2)
			if d := maxDiff(idle, wantIdle); d > 8 {
				t.Errorf("静止时搜索框的描边是 %v，want %v（line 描边压在 surface-2 底色上）", idle, wantIdle)
			}

			// ② 聚焦那一档：描边换主色（`accent`）。
			if err := tt.Click(searchLabel); err != nil {
				t.Fatalf("点不到搜索框：%v", err)
			}
			tt.Move(900, 500)
			tt.Frame()
			focused := tt.Image().RGBAAt(borderX, mid)
			wantFocused := rgb(tok.Of(th).Accent)
			if d := maxDiff(focused, wantFocused); d > 10 {
				t.Errorf("聚焦时搜索框的描边是 %v，want accent %v（差 %d）", focused, wantFocused, d)
			}
			// ③ 两档要**分得开**：不然这一圈线就白画了。
			if d := maxDiff(focused, idle); d < 8 {
				t.Errorf("聚焦那一档的描边 %v 和静止那一档 %v 几乎一样（差 %d）——"+
					"用户看不出焦点在哪儿", focused, idle, d)
			}
		})
	}
}

// overRGBA 把一层半透明的 fg 合到已经合成好的 bg 上。
//
// ⚠️ **框里那层底自己也是半透明的**（20% 的灰压在顶栏底色上），而描边压的是
// **合成之后**的那一层——所以要合成两次。
func overRGBA(fg ui.Color, bg color.RGBA) color.RGBA {
	return over(fg, ui.Color{R: bg.R, G: bg.G, B: bg.B, A: 255})
}
