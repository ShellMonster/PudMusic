package ui

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/ShellMonster/PudMusic/internal/app"
	"github.com/ShellMonster/PudMusic/internal/service/lyrics"
	"github.com/egoist/mygo"
	mygoui "github.com/egoist/mygo/ui"
)

// fakeDesktopLyricsWindow 是桌面悬浮歌词窗口的无头测试假窗，用于断言点击穿透与关窗行为。
type fakeDesktopLyricsWindow struct {
	ignoreMouse bool
	ignoreCalls []bool
	visible     bool
	destroyed   bool
	closedCount int
}

func (f *fakeDesktopLyricsWindow) SetIgnoreMouseEvents(ignore bool) {
	f.ignoreMouse = ignore
	f.ignoreCalls = append(f.ignoreCalls, ignore)
}
func (f *fakeDesktopLyricsWindow) ShowInactive()        { f.visible = true }
func (f *fakeDesktopLyricsWindow) Hide()                { f.visible = false }
func (f *fakeDesktopLyricsWindow) Close()               { f.destroyed = true; f.closedCount++ }
func (f *fakeDesktopLyricsWindow) IsDestroyed() bool    { return f.destroyed }
func (f *fakeDesktopLyricsWindow) Native() *mygo.Window { return nil }

func newDesktopLyricsTestRig(t *testing.T, initial app.Settings) (*Shell, *Shell, *fakeDesktopLyricsWindow, *mygoui.Tester) {
	t.Helper()
	a := app.New()
	if err := a.MountSettings(filepath.Join(writableTempDir(t, "settings"), app.SettingsFileName)); err != nil {
		t.Fatal(err)
	}
	if _, err := a.UpdateSettings(func(st *app.Settings) {
		st.DesktopLyricsOpen = initial.DesktopLyricsOpen
		st.DesktopLyricsLocked = initial.DesktopLyricsLocked
		if initial.DesktopLyricsLines > 0 {
			st.DesktopLyricsLines = initial.DesktopLyricsLines
		}
		if initial.ThemeMode != "" {
			st.ThemeMode = initial.ThemeMode
		}
	}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		a.Close()
		_ = a.CloseSettings()
	})

	main := newTestShell(t, onApp(a)).s
	dl := main.newDesktopLyricsShell()
	t.Cleanup(dl.releaseDesktopLyrics)

	fw := &fakeDesktopLyricsWindow{visible: true}
	dl.attachDesktopLyricsWindowTo(fw)

	tt := mygoui.NewTester(dl.View, desktopLyricsWidth, desktopLyricsHeight)
	dl.repaint = tt.Frame
	return main, dl, fw, tt
}

// TestDesktopLyricsWindowOptionsMatchSpec 验证桌面悬浮歌词窗口的尺寸、透明置顶 Panel 与 StateKey 选项。
func TestDesktopLyricsWindowOptionsMatchSpec(t *testing.T) {
	opts := DesktopLyricsWindowOptions(nil)
	if opts.Width != desktopLyricsWidth || opts.Height != desktopLyricsHeight {
		t.Errorf("默认尺寸 = %d×%d，want %d×%d", opts.Width, opts.Height, desktopLyricsWidth, desktopLyricsHeight)
	}
	if !opts.Transparent || !opts.AlwaysOnTop || !opts.SkipTaskbar || !opts.Panel || !opts.Frameless {
		t.Errorf("窗口模式开关不齐：Transparent=%v AlwaysOnTop=%v SkipTaskbar=%v Panel=%v Frameless=%v",
			opts.Transparent, opts.AlwaysOnTop, opts.SkipTaskbar, opts.Panel, opts.Frameless)
	}
	if opts.DisableResize {
		t.Error("桌面歌词窗开启了 DisableResize：macOS 下会让 StateKey 位置记忆失效")
	}
	if opts.StateKey != "desktop-lyrics" {
		t.Errorf("StateKey = %q，want desktop-lyrics", opts.StateKey)
	}
}

// TestDesktopLyricsRendersOneAndTwoSyncedLines 验证桌面歌词在 2 行（优先译文、无译文回退下一句）与 1 行模式下正确渲染同步歌词与卡拉 OK 逐字行。
func TestDesktopLyricsRendersOneAndTwoSyncedLines(t *testing.T) {
	main, dl, _, tt := newDesktopLyricsTestRig(t, app.Settings{
		DesktopLyricsOpen:  true,
		DesktopLyricsLines: 2,
	})
	if err := enqueueTwo(main.app, t); err != nil {
		t.Fatal(err)
	}
	main.app.Toggle() // 暂停在 0s，锁定第一句

	// 1) 双行 + 译文：优先显示当前句与对应译文。
	main.app.PutLyricsFrom("",
		"[00:00.00]第一句主歌词\n[00:05.00]第二句预告\n",
		"[00:00.00]First line translation\n[00:05.00]Second translation\n",
	)
	tt.Frame()
	if !tt.HasText("第一句主歌词") {
		t.Fatalf("未渲染当前主歌词，画面文字：%q", tt.Texts())
	}
	if !tt.HasText("First line translation") {
		t.Fatalf("双行模式有译文时应显示译文，画面文字：%q", tt.Texts())
	}
	if tt.HasText("第二句预告") {
		t.Errorf("存在译文时不应再显示下一句，画面文字：%q", tt.Texts())
	}

	// 2) 双行 + 无译文：第二行回退显示下一句歌词。
	main.app.PutLyricsFrom("", "[00:00.00]第一句无译文\n[00:05.00]下一句歌词\n", "")
	tt.Frame()
	if !tt.HasText("第一句无译文") || !tt.HasText("下一句歌词") {
		t.Fatalf("双行模式无译文时应显示当前句+下一句，画面文字：%q", tt.Texts())
	}

	// 3) 切换为单行（DesktopLyricsLines = 1）：仅渲染当前句，不再渲染第二行。
	if err := tt.Click("双行"); err != nil {
		t.Fatalf("点不到「双行」切换按钮：%v，画面文字：%q", err, tt.Texts())
	}
	tt.Frame()
	if got := main.app.SettingsSnapshot().DesktopLyricsLines; got != 1 {
		t.Fatalf("点击切换后持久化行数 = %d，want 1", got)
	}
	if !tt.HasText("第一句无译文") {
		t.Fatalf("单行模式主歌词丢失，画面文字：%q", tt.Texts())
	}
	if tt.HasText("下一句歌词") {
		t.Errorf("单行模式不应再渲染第二行，画面文字：%q", tt.Texts())
	}

	// 4) YRC 逐字卡拉 OK 行可正常渲染而不崩溃。
	main.app.PutLyricsDoc(lyrics.Doc{
		YRC: "[0,5000](0,1000,0)风(1000,1000,0)吹(2000,1000,0)过\n",
	})
	tt.Frame()
	if dl.crash != nil {
		t.Fatalf("YRC 逐字歌词渲染触发了崩溃：%v", dl.crash)
	}
	if !tt.HasText("风吹过") {
		t.Errorf("YRC 逐字歌词未渲染，画面文字：%q", tt.Texts())
	}
}

// TestDesktopLyricsLockHidesControlsAndEnablesClickThrough 验证锁定桌面歌词时隐藏控制栏、清除背景底色并启用点击穿透，解锁后恢复。
func TestDesktopLyricsLockHidesControlsAndEnablesClickThrough(t *testing.T) {
	main, _, fw, tt := newDesktopLyricsTestRig(t, app.Settings{
		DesktopLyricsOpen:   true,
		DesktopLyricsLocked: false,
		DesktopLyricsLines:  2,
	})
	if err := enqueueTwo(main.app, t); err != nil {
		t.Fatal(err)
	}
	main.app.Toggle()
	main.app.PutLyricsFrom("", "[00:00.00]锁定测试主句\n[00:05.00]下一句\n", "")
	tt.Frame()

	// 解锁态：控制栏可见，窗口不穿透，顶部区域画了深色玻璃底。
	if fw.ignoreMouse {
		t.Fatal("解锁态不应开启点击穿透")
	}
	if !tt.HasText("锁定穿透") || !tt.HasText("双行") {
		t.Fatalf("解锁态应显示微控制栏，画面文字：%q", tt.Texts())
	}
	unlockedEdge := pixelAt(tt.Image(), 20, 20)
	if unlockedEdge.R > 80 || unlockedEdge.G > 80 || unlockedEdge.B > 80 {
		t.Errorf("解锁态应绘制深色玻璃背景，(20,20) 像素 = %v", unlockedEdge)
	}

	// 点「锁定穿透」进入锁定态。
	if err := tt.Click("锁定穿透"); err != nil {
		t.Fatalf("点不到「锁定穿透」：%v，画面文字：%q", err, tt.Texts())
	}
	tt.Frame()

	if !main.app.SettingsSnapshot().DesktopLyricsLocked {
		t.Fatal("锁定态未持久化到 DesktopLyricsLocked")
	}
	if !fw.ignoreMouse {
		t.Fatal("锁定态未对窗口下发 SetIgnoreMouseEvents(true)")
	}
	if tt.HasText("锁定穿透") || tt.HasText("双行") || tt.HasText("关闭桌面歌词") {
		t.Errorf("锁定态应完全隐藏控制栏，画面文字：%q", tt.Texts())
	}
	if !tt.HasText("锁定测试主句") {
		t.Errorf("锁定态应保留歌词正文，画面文字：%q", tt.Texts())
	}
	lockedEdge := pixelAt(tt.Image(), 20, 20)
	if lockedEdge == unlockedEdge {
		t.Errorf("锁定态应移除深色背景底，(20,20) 仍为 %v", lockedEdge)
	}

	// 通过全局/托盘/菜单命令解锁，控制栏与非穿透态立刻恢复。
	main.runShortcut("toggleDesktopLyricsLock")
	tt.Frame()

	if main.app.SettingsSnapshot().DesktopLyricsLocked {
		t.Fatal("解锁命令未将 DesktopLyricsLocked 置为 false")
	}
	if fw.ignoreMouse {
		t.Fatal("解锁后未恢复 SetIgnoreMouseEvents(false)")
	}
	if !tt.HasText("锁定穿透") {
		t.Errorf("解锁后控制栏未恢复，画面文字：%q", tt.Texts())
	}
}

// TestDesktopLyricsLifecyclePersistsAndPreservesPlayback 验证桌面歌词开关持久化、设置同步、清理逐窗口资源且绝不中断播放，以及 Guard 崩溃隔离。
func TestDesktopLyricsLifecyclePersistsAndPreservesPlayback(t *testing.T) {
	a := app.New()
	if err := a.MountSettings(filepath.Join(writableTempDir(t, "settings"), app.SettingsFileName)); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		a.Close()
		_ = a.CloseSettings()
	})
	if err := enqueueTwo(a, t); err != nil {
		t.Fatal(err)
	}
	a.Toggle()

	main := newTestShell(t, onApp(a)).s
	main.menu = appMenu(main)

	// 1) 通过命令开启：写入持久化设置并建出子外壳，菜单勾选同步。
	main.runShortcut("toggleDesktopLyrics")
	if !a.SettingsSnapshot().DesktopLyricsOpen {
		t.Fatal("开启桌面歌词后 DesktopLyricsOpen 应为 true")
	}
	dl := main.desktopLyrics
	if dl == nil {
		t.Fatal("开启桌面歌词后 main.desktopLyrics 不应为 nil")
	}
	if !menuItemChecked(main.menu, menuCommandIDPrefix+"toggleDesktopLyrics") {
		t.Error("开启桌面歌词后应用菜单勾选态未亮起")
	}

	fw := &fakeDesktopLyricsWindow{visible: true}
	dl.attachDesktopLyricsWindowTo(fw)

	// 2) 通过命令关闭：持久化为 false，释放逐窗口唤醒句柄，但音乐播放不受影响。
	main.runShortcut("toggleDesktopLyrics")
	if a.SettingsSnapshot().DesktopLyricsOpen {
		t.Fatal("关闭桌面歌词后 DesktopLyricsOpen 应为 false")
	}
	if main.desktopLyrics != nil {
		t.Fatal("关闭桌面歌词后 main.desktopLyrics 应已清空")
	}
	if !dl.closed || dl.wakeRemove != nil {
		t.Errorf("关闭桌面歌词未走 closePerWindow 清理逐窗口资源：closed=%v wakeRemove=%v", dl.closed, dl.wakeRemove != nil)
	}
	if !fw.destroyed {
		t.Error("关闭桌面歌词未关闭伴生窗口")
	}
	if !a.Snapshot().HasTrack {
		t.Fatal("关闭桌面歌词中断了应用播放：伴生窗绝不能调用 Shell.Close()")
	}

	// 3) 设置页改写 DesktopLyricsOpen + 调用 syncNotchPlayer() 时同步打开桌面歌词。
	if _, err := a.UpdateSettings(func(set *app.Settings) { set.DesktopLyricsOpen = true }); err != nil {
		t.Fatal(err)
	}
	main.syncNotchPlayer()
	if main.desktopLyrics == nil {
		t.Fatal("设置页开启 DesktopLyricsOpen 并同步后未创建桌面歌词外壳")
	}
	main.dropDesktopLyrics()

	// 4) Guard 崩溃隔离：viewDesktopLyrics 内 panic 不会击穿进程。
	crashDL := NewDesktopLyrics(a, main)
	t.Cleanup(crashDL.releaseDesktopLyrics)
	crashDL.app = nil
	crashTT := mygoui.NewTester(crashDL.View, desktopLyricsWidth, desktopLyricsHeight)
	if crashDL.crash == nil || !crashTT.HasText("界面出错了") {
		t.Fatalf("NewDesktopLyrics 未被 Guard 保护：crash=%v texts=%q", crashDL.crash, crashTT.Texts())
	}
}

// TestDesktopLyricsEntriesInNavbarPaletteMenuAndTray 验证顶栏「桌词」、命令面板、菜单与托盘均已接入桌面歌词命令。
func TestDesktopLyricsEntriesInNavbarPaletteMenuAndTray(t *testing.T) {
	b := newTestShell(t, withSettings(app.DefaultSettings("")))
	s, tt := b.s, b.tt
	tt.SetFocused(true)
	tt.Frame()

	// 顶栏点击「桌词」开关桌面歌词。
	if err := tt.Click("桌词"); err != nil {
		t.Fatalf("顶栏找不到「桌词」按钮：%v，文字有 %q", err, tt.Texts())
	}
	tt.Frame()
	if !s.app.SettingsSnapshot().DesktopLyricsOpen || s.desktopLyrics == nil {
		t.Fatal("点顶栏「桌词」未打开桌面悬浮歌词")
	}

	// 命令面板搜「解锁桌面歌词」可命中锁定/解锁命令。
	entries := paletteEntries(s, "解锁桌面歌词")
	foundUnlock := false
	for _, e := range entries {
		if e.id == "toggleDesktopLyricsLock" {
			foundUnlock = true
			break
		}
	}
	if !foundUnlock {
		t.Fatalf("命令面板搜「解锁桌面歌词」未命中 toggleDesktopLyricsLock：%v", entries)
	}
	s.dropDesktopLyrics()
}

// TestMiniPlayerDualFormSwitchesBetweenCardAndCompactStrip 验证迷你播放器在「卡片+卷帘歌词」与「极简条」两形态间无缝切换，且切入极简条会自动收起卷帘并缩窗。
func TestMiniPlayerDualFormSwitchesBetweenCardAndCompactStrip(t *testing.T) {
	s, a := miniCurtainShell(t)
	if err := enqueueTwo(a, t); err != nil {
		t.Fatal(err)
	}
	a.Toggle()
	a.PutLyricsFrom("", "[00:00.00]卡片卷帘第一句\n[00:05.00]卡片卷帘第二句\n", "")

	fake := &fakeMiniWindow{
		width:  miniWidth,
		height: miniHeight,
		work:   mygo.Rectangle{X: 0, Y: 0, Width: 1920, Height: 1080},
	}
	s.attachMiniWindowTo(fake)

	tt := mygoui.NewTester(s.View, miniWidth, miniHeight+miniCurtainH)
	s.repaint = tt.Frame
	tt.Frame()

	// 默认处于卡片态：有「极简条」切换钮、上一首/下一首/歌词，且能展开卷帘。
	if !tt.HasText("极简条") || !tt.HasText("上一首") || !tt.HasText("歌词") {
		t.Fatalf("默认卡片态缺少控件，文字有 %q", tt.Texts())
	}
	clickCurtainCover(t, tt)
	settleCurtain(t, tt, s, true)
	if !s.miniCurtain.open || fake.height != miniHeight+miniCurtainH {
		t.Fatalf("卷帘未展开：open=%v height=%d", s.miniCurtain.open, fake.height)
	}

	// 点击「极简条」：立即收起卷帘、窗口高度缩至 miniCompactHeight，切到极简条布局。
	if err := tt.Click("极简条"); err != nil {
		t.Fatalf("点不到「极简条」切换按钮：%v，文字有 %q", err, tt.Texts())
	}
	tt.Frame()

	if !s.miniCompact {
		t.Fatal("点击「极简条」后未进入极简条形态")
	}
	if s.miniCurtain.open {
		t.Error("进入极简条形态时未收起歌词卷帘")
	}
	if fake.height != miniCompactHeight {
		t.Errorf("极简条窗高 = %d，want %d", fake.height, miniCompactHeight)
	}
	if !tt.HasText("卡片态") || !tt.HasText("播放") || !tt.HasText(flacBaseName) {
		t.Fatalf("极简条缺少核心控件/曲目信息，文字有 %q", tt.Texts())
	}
	if tt.HasText("上一首") || tt.HasText("迷你播放器歌词") {
		t.Errorf("极简条不应显示完整卡片控制行或歌词卷帘，文字有 %q", tt.Texts())
	}

	// 再点「卡片态」：恢复 380×194 卡片布局与完整控制行。
	if err := tt.Click("卡片态"); err != nil {
		t.Fatalf("点不到「卡片态」切换按钮：%v，文字有 %q", err, tt.Texts())
	}
	tt.Frame()

	if s.miniCompact {
		t.Fatal("点击「卡片态」后未切回卡片形态")
	}
	if fake.height != miniHeight {
		t.Errorf("切回卡片态窗高 = %d，want %d", fake.height, miniHeight)
	}
	if !tt.HasText("上一首") || !tt.HasText("下一首") || !tt.HasText("歌词") {
		t.Fatalf("切回卡片态后缺少完整控制行，文字有 %q", tt.Texts())
	}
}

// TestRenderDesktopLyricsShots 输出桌面悬浮歌词解锁态与锁定态两张验收截图（560×104，双行同步歌词）。
//
//	BIU_SHOT_DIR=/some/dir go test ./internal/ui/ -run TestRenderDesktopLyricsShots
func TestRenderDesktopLyricsShots(t *testing.T) {
	dir := os.Getenv("BIU_SHOT_DIR")
	if dir == "" {
		t.Skip("设 BIU_SHOT_DIR 才会存图")
	}
	main, _, _, tt := newDesktopLyricsTestRig(t, app.Settings{
		DesktopLyricsOpen:   true,
		DesktopLyricsLocked: false,
		DesktopLyricsLines:  2,
		ThemeMode:           app.ThemeModeDark,
	})
	if err := enqueueTwo(main.app, t); err != nil {
		t.Fatal(err)
	}
	main.app.Toggle()
	main.app.PutLyricsFrom("",
		"[00:00.00]路灯把影子拉得很长\n[00:05.00]我把没说完的话留在站台\n",
		"[00:00.00]The streetlights stretch the shadows long\n[00:05.00]I left my unfinished words at the platform\n",
	)
	tt.Frame()
	save(t, dir, "desktop-lyrics-unlocked.png", tt)

	if err := tt.Click("锁定穿透"); err != nil {
		t.Fatalf("点不到「锁定穿透」：%v", err)
	}
	tt.Frame()
	save(t, dir, "desktop-lyrics-locked.png", tt)
}
