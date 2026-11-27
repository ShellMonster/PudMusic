package ui

import (
	"testing"
	"time"

	"github.com/ShellMonster/PudMusic/internal/ui/widgets/space"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/tok"
	mygoui "github.com/egoist/mygo/ui"
)

// TestTheAvatarMenuHeadShowsTheNicknameAndUID 锁定原型 app.js:1007 的菜单头部：40 的头像 +
// 名字（B 站昵称，和首页问候语同一份）+ 一行 UID 小字（DESIGN §0′.T1 不用原型假数据）。
// 曾经只有「已登录 / UID」两行字、没有头像；后来顶栏胶囊也显示昵称「我」，若只断 HasText("我")
// 即使菜单头部漏掉昵称也会误过，所以这里显式定位菜单浮层内的昵称并核对与 UID、40×40 头像的对齐。
func TestTheAvatarMenuHeadShowsTheNicknameAndUID(t *testing.T) {
	f := newAvatarFixture(t)
	f.withALoginIn()
	_, tt := newAvatarShell(t, f, "2")
	waitFrames(t, tt, "头像图到了", func() bool { return avatarShowsThePicture(tt) })
	openAvatarMenu(t, tt)
	tt.Advance(400 * time.Millisecond)
	homeFrame(tt)

	menu, ok := tt.Find(avatarMenuLabel)
	if !ok {
		t.Fatalf("没有找到头像菜单浮层 %q，文字有 %q", avatarMenuLabel, tt.Texts())
	}
	uid, ok := tt.Find("UID 2")
	if !ok {
		t.Fatalf("菜单头部没有 UID 那行小字，文字有 %q", tt.Texts())
	}
	if tt.HasText("已登录") {
		t.Errorf("有昵称时菜单头部还写着「已登录」")
	}

	// 顶栏胶囊与菜单头部各画了一处昵称「我」：
	//   1. tt.Texts() 里必须出现 2 次（顶栏胶囊 + 菜单头部），仅靠 HasText("我") 会在菜单头部漏掉昵称时误过；
	//   2. 通过 AccessAll 定位落在菜单浮层 menu 内的昵称文本，校验其位于「UID 2」正上方且左沿对齐。
	textHits := 0
	for _, s := range tt.Texts() {
		if s == "我" {
			textHits++
		}
	}
	if textHits != 2 {
		t.Fatalf("画面文本里昵称「我」出现 %d 次，want 2（顶栏胶囊 + 菜单头部），文字有 %q", textHits, tt.Texts())
	}

	var headName mygoui.Rect
	foundHeadName := false
	for _, a := range tt.AccessAll() {
		if a.Role != mygoui.RoleText || a.Name != "我" {
			continue
		}
		b := a.Bounds
		if b.X >= menu.X && b.X+b.W <= menu.X+menu.W && b.Y >= menu.Y && b.Y+b.H <= menu.Y+menu.H {
			headName = b
			foundHeadName = true
			break
		}
	}
	if !foundHeadName {
		t.Fatalf("菜单浮层 %v 内没有昵称「我」文本节点", menu)
	}
	if absF32(headName.X-uid.X) > 1 {
		t.Errorf("菜单头部昵称左沿 x=%.1f，与「UID 2」左沿 x=%.1f 未对齐", headName.X, uid.X)
	}
	gap := uid.Y - (headName.Y + headName.H)
	if headName.Y >= uid.Y || gap < 0 || absF32(gap-float32(space.Px2)) > 2 {
		t.Errorf("菜单头部昵称 %v 未紧贴在「UID 2」%v 正上方（间距 %.1f，want ~%d）", headName, uid, gap, space.Px2)
	}

	// 40×40 头像在昵称/UID 列左边，缝 12（space.Px12），垂直与两行字居中。
	// 使用独立的测试常量而非生产常量 avatarMenuHeadSide，确保生产尺寸改错时测试能捕获回归。
	const wantAvatarSide = 40
	textMidY := (headName.Y + uid.Y + uid.H) / 2
	face := mygoui.Rect{
		X: headName.X - float32(space.Px12) - wantAvatarSide,
		Y: textMidY - wantAvatarSide/2,
		W: wantAvatarSide,
		H: wantAvatarSide,
	}
	if face.X < menu.X || face.Y < menu.Y || face.Y+face.H > menu.Y+menu.H {
		t.Errorf("菜单头部 40×40 头像框 %v 落在浮层 %v 之外", face, menu)
	}
	// 40×40 圆形头像占方框面积约 π/4 ≈ 78.5%，至少超过一半像素应为假头像颜色。
	if n := countColorIn(tt.Image(), face, avatarImageColor); n < int(face.W*face.H)/2 {
		t.Errorf("菜单头部左边 40×40 区域 %v 里假头像颜色只有 %d 个像素（want ≥ %d）——头部没画对头像",
			face, n, int(face.W*face.H)/2)
	}
}

// TestTheAvatarRingSitsOutsideTheButton 锁定声学工作台已登录顶栏头像胶囊的激活描边：
// 收起态是 `line` 描边，展开用户菜单后胶囊描边切为 `accent` 以给出明确焦点/激活反馈。
func TestTheAvatarRingSitsOutsideTheButton(t *testing.T) {
	f := newAvatarFixture(t)
	f.withALoginIn()
	s, tt := newAvatarShell(t, f, "2")
	waitFrames(t, tt, "头像图到了", func() bool { return avatarShowsThePicture(tt) })
	tt.Move(600, 400)
	homeFrame(tt)

	hit, _ := avatarBox(tt)
	cx := hit.X + hit.W/2
	accent := tok.Of(BuildTheme(s.app.SettingsSnapshot(), false)).Accent
	if got := countNear(tt.Image(), rectAt(cx, hit.Y+0.5), accent); got != 0 {
		t.Errorf("菜单未展开时胶囊顶边就已经是 accent 色——未展开不该亮激活描边")
	}

	openAvatarMenu(t, tt) // 展开态：胶囊描边切为 accent
	tt.Move(600, 400)
	homeFrame(tt)

	hit, _ = avatarBox(tt)
	cx = hit.X + hit.W/2
	img := tt.Image()
	// 胶囊上沿 y = hit.Y..hit.Y+1 应画出 1px accent 描边。
	borderBand := mygoui.Rect{X: cx - 4, Y: hit.Y, W: 8, H: 2}
	if got := countNear(img, borderBand, accent); got == 0 {
		t.Errorf("菜单展开态下胶囊上沿 %v 没有 accent 激活描边", borderBand)
	}
}

// rectAt 是以 (x, y) 为中心的 1×1 一格。
func rectAt(x, y float32) mygoui.Rect { return mygoui.Rect{X: x - 0.5, Y: y - 0.5, W: 1, H: 1} }
