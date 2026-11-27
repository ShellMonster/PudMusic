package ui

import (
	"testing"
	"time"

	"github.com/ShellMonster/PudMusic/internal/ui/widgets/tok"
	mygoui "github.com/egoist/mygo/ui"
)

// TestTheAvatarMenuHeadShowsTheNicknameAndUID 锁定原型 app.js:1007 的菜单头部：40 的头像 +
// 名字（B 站昵称，和首页问候语同一份）+ 一行 UID 小字（DESIGN §0′.T1 不用原型假数据）。
// 曾经只有「已登录 / UID」两行字、没有头像。
func TestTheAvatarMenuHeadShowsTheNicknameAndUID(t *testing.T) {
	f := newAvatarFixture(t)
	f.withALoginIn()
	_, tt := newAvatarShell(t, f, "2")
	waitFrames(t, tt, "头像图到了", func() bool { return avatarShowsThePicture(tt) })
	openAvatarMenu(t, tt)
	tt.Advance(400 * time.Millisecond)
	homeFrame(tt)

	if !tt.HasText("我") {
		t.Fatalf("菜单头部没有昵称「我」，文字有 %q", tt.Texts())
	}
	uid, ok := tt.Find("UID 2")
	if !ok {
		t.Fatalf("菜单头部没有 UID 那行小字，文字有 %q", tt.Texts())
	}
	if tt.HasText("已登录") {
		t.Errorf("有昵称时菜单头部还写着「已登录」")
	}
	// 用菜单头部独有的「UID 2」定位（顶栏胶囊里也有昵称「我」，直接 Find("我") 会先命中顶栏）：
	// 40×40 头像在昵称/UID 列左边，缝 12，垂直与两行字居中。
	face := mygoui.Rect{
		X: uid.X - 12 - avatarMenuHeadSide,
		Y: uid.Y - 16,
		W: avatarMenuHeadSide,
		H: avatarMenuHeadSide - 16,
	}
	if n := countColorIn(tt.Image(), face, avatarImageColor); n < int(face.W*face.H)/3 {
		t.Errorf("菜单头部左边那 40 见方里假头像的颜色只有 %d 个像素——头部没画头像", n)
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
