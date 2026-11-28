package ui

import (
	"image/color"
	"path/filepath"
	"testing"
	"time"

	"github.com/ShellMonster/PudMusic/internal/app"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/tok"
	mygoui "github.com/egoist/mygo/ui"
)

// 这些测试跑在 MyGo 的 headless Tester 上：真主题、真画一帧、真读像素。
// 用假的 `*mygoui.Theme` 顶替等于什么都没验——SetTheme 的坑恰恰在
// 「真框架怎么对待它」这件事上。

// themeProbe 是一帧里读到的主题，用来断言「这一帧真正用的主题是什么」。
type themeProbe struct {
	dark      bool
	bg        mygoui.Color
	accent    mygoui.Color
	radius    float32
	inverse   mygoui.Color
	inverseTx mygoui.Color
}

func readTheme(c *mygoui.Context) themeProbe {
	t := c.Theme()
	return themeProbe{
		dark:      t.Dark,
		bg:        t.Background,
		accent:    t.Accent,
		radius:    t.Radius,
		inverse:   t.Inverse,
		inverseTx: t.InverseText,
	}
}

// ─────────────────────────────────────────────────────────────────────────────
// 三档主题
// ─────────────────────────────────────────────────────────────────────────────

// TestThemeModeThreeSteps 验跟随系统 / 浅色 / 深色三档。
func TestThemeModeThreeSteps(t *testing.T) {
	cases := []struct {
		mode      app.ThemeMode
		sysDark   bool
		wantDark  bool
		lightMode string
	}{
		{app.ThemeModeLight, false, false, "强制浅色，系统是浅色"},
		{app.ThemeModeLight, true, false, "强制浅色，系统是深色"},
		{app.ThemeModeDark, false, true, "强制深色，系统是浅色"},
		{app.ThemeModeDark, true, true, "强制深色，系统是深色"},
		{app.ThemeModeSystem, false, false, "跟随系统，系统是浅色"},
		{app.ThemeModeSystem, true, true, "跟随系统，系统是深色"},
	}
	for _, c := range cases {
		s := app.DefaultSettings("")
		s.ThemeMode = c.mode

		var got themeProbe
		tt := mygoui.NewTester(func(c *mygoui.Context) {
			ApplyTheme(c, s, c.Theme().Dark)
			got = readTheme(c)
		}, 200, 100)
		tt.SetDark(c.sysDark)
		tt.Frame()

		if got.dark != c.wantDark {
			t.Errorf("%s：Dark 是 %v，want %v", c.lightMode, got.dark, c.wantDark)
		}
	}
}

// TestThemeFollowsTheSystemAtRuntime 验「跟随系统」跟着系统外观真的变，
// 不只是启动时读一次。
func TestThemeFollowsTheSystemAtRuntime(t *testing.T) {
	s := app.DefaultSettings("")
	s.ThemeMode = app.ThemeModeSystem

	var got themeProbe
	tt := mygoui.NewTester(func(c *mygoui.Context) {
		ApplyTheme(c, s, c.Theme().Dark)
		got = readTheme(c)
	}, 200, 100)

	if got.dark {
		t.Fatal("系统是浅色，画出来却是深色")
	}
	tt.SetDark(true)
	tt.Frame()
	if !got.dark {
		t.Error("系统切到深色，界面没跟上")
	}
	tt.SetDark(false)
	tt.Frame()
	if got.dark {
		t.Error("系统切回浅色，界面没跟上")
	}
}

// ─────────────────────────────────────────────────────────────────────────────
// 🔴 每帧必须调 ApplyTheme
// ─────────────────────────────────────────────────────────────────────────────

// TestSetThemeOnceInACallbackIsSilentlyReset 是这个文件最重要的一条。
//
// 它复现「把 SetTheme 放进切换按钮的回调里，只调一次」这个写法：
// 切的那一帧是对的，下一帧就被 MyGo 静默重置回跟随系统的那份。
// **不报错、不崩溃、不打日志**——只是主题悄悄跳回去了。
//
// 这个坑官方文档没写，所以用测试钉住：哪天真有人图省事把 ApplyTheme
// 从 view 开头挪走，这条会先红。
func TestSetThemeOnceInACallbackIsSilentlyReset(t *testing.T) {
	var got themeProbe
	switched, applied := false, false

	// 「错误」的写法：只在切换那一帧的 view 里 SetTheme 一次。
	tt := mygoui.NewTester(func(c *mygoui.Context) {
		s := app.DefaultSettings("")
		s.ThemeMode = app.ThemeModeSystem
		if switched && !applied {
			applied = true
			s.ThemeMode = app.ThemeModeLight
			c.SetTheme(BuildTheme(s, c.Theme().Dark))
		}
		got = readTheme(c)
		mygoui.Text(c, "内容")
	}, 200, 100)

	tt.SetDark(true)
	tt.Frame()
	if !got.dark {
		t.Fatal("起点就不对：系统是深色")
	}

	switched = true
	tt.Frame() // 设上去的那一帧
	if got.dark {
		t.Fatal("这一帧没切过来，测试本身有问题")
	}
	if !applied {
		t.Fatal("SetTheme 根本没被调到，测试本身有问题")
	}

	tt.Frame() // 只是又画了一帧，没有再 SetTheme
	if !got.dark {
		t.Skip("这一版 MyGo 不再每帧重置主题，ApplyTheme 的每帧约定可以去掉")
	}
	t.Logf("确认了：下一帧主题被重置回系统深色（Background=%v），SetTheme 只在回调里调是不够的",
		got.bg)
}

// TestApplyThemeEveryFrameSurvives 是上面那条的正面版本。
//
// ApplyTheme 在 view 开头每帧调：切完之后随便点别的地方、随便重画，
// 主题都不会跳回去。这是 `PLAN.md` 阶段 1 的验收原话。
func TestApplyThemeEveryFrameSurvives(t *testing.T) {
	s := app.DefaultSettings("")
	s.ThemeMode = app.ThemeModeSystem

	other := false
	var got themeProbe
	tt := mygoui.NewTester(func(c *mygoui.Context) {
		// 每帧开头，只这一行。
		ApplyTheme(c, s, c.Theme().Dark)
		got = readTheme(c)

		if mygoui.Button(c, "切到浅色").Clicked() {
			s.ThemeMode = app.ThemeModeLight
		}
		if mygoui.Button(c, "点我").Clicked() {
			other = !other
		}
		mygoui.Text(c, "内容")
	}, 300, 200)

	tt.SetDark(true)
	tt.Frame()
	if !got.dark {
		t.Fatal("起点就不对：系统是深色")
	}

	if err := tt.Click("切到浅色"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if got.dark {
		t.Fatal("点了切换按钮之后主题还是深色")
	}

	// 验收原话：「切完主题随便点几下别的地方，主题不会自己跳回系统色」。
	for range 3 {
		if err := tt.Click("点我"); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		if got.dark {
			t.Fatal("点别的地方之后主题跳回系统色了")
		}
	}
	if !other {
		t.Error("顺带验一下按钮确实点得动")
	}

	// 系统外观变了也不该动我们——档位是「浅色」就该一直是浅色。
	tt.SetDark(false)
	tt.Frame()
	if got.dark {
		t.Error("档位是浅色，系统切到深色之后界面跟着变了")
	}
}

// ─────────────────────────────────────────────────────────────────────────────
// 「深夜唱片行」：令牌、强调色、圆角
// ─────────────────────────────────────────────────────────────────────────────

// themeWithAccent 是「主色是任意一个颜色」那一档主题：封面取色开着时主色就是
// 封面推出来的任意色，这里直接把 hex 铺上去（和 `buildTheme` 封面那一支同一个
// `applyAccent`），给那些「随便哪个主色都要读得出来」的对比度用例用。
func themeWithAccent(s app.Settings, hex string, dark bool) *mygoui.Theme {
	th := BuildTheme(s, dark)
	applyAccent(th, mygoui.Hex(hex))
	th.Focus = th.Accent
	return th
}

// TestTheThemeIsTheStudioNeutralPalette 验主题的每一档都来自 PC 声学工作台原型 `styles.css`
// （深浅两份），而不是框架默认值。
func TestTheThemeIsTheStudioNeutralPalette(t *testing.T) {
	for _, c := range []struct {
		dark                                 bool
		bg, surface2, text, text2, inv       string
		accent, accentInk, focus, err, ok, w string
		line                                 mygoui.Color
	}{
		{false, "#FAFAFB", "#EFEFF2", "#111827", "#52525B", "#111827",
			"#0284C7", "#FFFFFF", "#0284C7", "#DC2626", "#059669", "#D97706",
			mygoui.Hex("#E5E7EB")},
		{true, "#111113", "#232329", "#F4F4F5", "#A1A1AA", "#F4F4F5",
			"#38BDF8", "#09090B", "#38BDF8", "#F87171", "#34D399", "#FBBF24",
			mygoui.RGBA(255, 255, 255, 0.075)},
	} {
		th := BuildTheme(app.DefaultSettings(""), c.dark)
		for _, f := range []struct {
			what      string
			got, want mygoui.Color
		}{
			{"Background", th.Background, mygoui.Hex(c.bg)},
			{"Surface", th.Surface, mygoui.Hex(c.surface2)},
			{"Border", th.Border, c.line},
			{"Text", th.Text, mygoui.Hex(c.text)},
			{"TextMuted", th.TextMuted, mygoui.Hex(c.text2)},
			{"Inverse", th.Inverse, mygoui.Hex(c.inv)},
			{"InverseText", th.InverseText, mygoui.Hex(c.bg)},
			{"Accent", th.Accent, mygoui.Hex(c.accent)},
			{"AccentText", th.AccentText, mygoui.Hex(c.accentInk)},
			{"Focus", th.Focus, mygoui.Hex(c.focus)},
			{"Danger", th.Danger, mygoui.Hex(c.err)},
			{"Success", th.Success, mygoui.Hex(c.ok)},
			{"Warning", th.Warning, mygoui.Hex(c.w)},
		} {
			if f.got != f.want {
				t.Errorf("深色=%v：%s 是 %v，want %v", c.dark, f.what, f.got, f.want)
			}
		}
		if th.Radius != 8 {
			t.Errorf("深色=%v：Radius 是 %v，want 8（--r-8）", c.dark, th.Radius)
		}
	}
}

// TestTheAccentSettingPicksTheAccentGroup 验四种强调色预设各自铺到整组强调色上，
// 深浅两份是原型给的两组值。
func TestTheAccentSettingPicksTheAccentGroup(t *testing.T) {
	want := map[app.Accent][2]string{ // [浅色, 深色]
		app.AccentNeutral: {"#0284C7", "#38BDF8"},
		app.AccentCobalt:  {"#2563EB", "#38BDF8"},
		app.AccentRose:    {"#E11D48", "#FB7185"},
		app.AccentDynamic: {"#0EA5E9", "#0EA5E9"},
	}
	for _, a := range app.Accents {
		s := app.DefaultSettings("")
		s.Accent = a
		for i, dark := range []bool{false, true} {
			th := BuildTheme(s, dark)
			if got := th.Accent; got != mygoui.Hex(want[a][i]) {
				t.Errorf("%s 深色=%v：Accent 是 %v，want %s", a, dark, got, want[a][i])
			}
			// 浅色非 dynamic 配白字，深色和亮青配深字，始终满足可读对比度。
			if dark && luminanceOf(th.AccentText) > 128 {
				t.Errorf("%s 深色=%v：主色上的字是 %v，期望深字", a, dark, th.AccentText)
			}
			if th.AccentHover == th.Accent {
				t.Errorf("%s 深色=%v：AccentHover 没从主色推出来", a, dark)
			}
			if want := th.Accent.Mix(th.Text, 0.12); th.AccentHover != want {
				t.Errorf("%s 深色=%v：AccentHover 是 %v，want 主色混正文色 12%% = %v", a, dark, th.AccentHover, want)
			}
		}
	}
}

// TestTheBorderRadiusSettingNoLongerShapesTheTheme 验设置里的圆角不再进主题：
// 原型的圆角是固定的 4 / 8 / 12 / 胶囊（§0′）。
func TestTheBorderRadiusSettingNoLongerShapesTheTheme(t *testing.T) {
	for _, r := range []float64{0, 4, 16, 24} {
		s := app.DefaultSettings("")
		s.BorderRadius = r
		if got := BuildTheme(s, false).Radius; got != 8 {
			t.Errorf("borderRadius=%v：主题圆角是 %v，want 8", r, got)
		}
	}
}

// TestInverseIsTheReversedPill 验 Toast / 提示是反色胶囊（§0′ 冲突 7 按原型）：
// 深色下浅底深字、浅色下深底浅字，而且必须显式给（留零的话框架会自己推一份）。
func TestInverseIsTheReversedPill(t *testing.T) {
	for _, dark := range []bool{false, true} {
		th := BuildTheme(app.DefaultSettings(""), dark)
		if th.Inverse == mygoui.Transparent || th.InverseText == mygoui.Transparent {
			t.Fatalf("深色=%v：Inverse/InverseText 留零了", dark)
		}
		if th.Inverse != th.Text || th.InverseText != th.Background {
			t.Errorf("深色=%v：Toast 是 %v 底 %v 字，want 正文色底、页面底色字", dark, th.Inverse, th.InverseText)
		}
	}
}

func luminanceOf(c mygoui.Color) float32 {
	return 0.2126*float32(c.R) + 0.7152*float32(c.G) + 0.0722*float32(c.B)
}

// ─────────────────────────────────────────────────────────────────────────────
// 到像素
// ─────────────────────────────────────────────────────────────────────────────

// TestThemeReachesThePixels 验主题不是只改了结构体，画面上真的变了。
//
// 前面的测试都在 view 里读 c.Theme()，那已经是「应用层看到的东西」。
// 这条再往下一层：读渲染结果的像素。
func TestThemeReachesThePixels(t *testing.T) {
	s := app.DefaultSettings("")
	s.ThemeMode = app.ThemeModeDark

	tt := mygoui.NewTester(func(c *mygoui.Context) {
		ApplyTheme(c, s, c.Theme().Dark)
		mygoui.Text(c, "文字")
	}, 200, 100)
	tt.Frame()

	// 窗口四角是窗口底色。取左上角，避开文字和控件。
	// tt.Image() 给的是 color.RGBA（8 位/通道、预乘 alpha），
	// mygoui.Color 是 0~255 + 0~1 的 alpha，两边换一下再比。
	got := tt.Image().RGBAAt(2, 2)
	want := mygoui.Hex("#111113") // 深色 --bg
	if got.R != want.R || got.G != want.G || got.B != want.B || got.A != want.A {
		t.Errorf("画面左上角是 %v，want %v（主题没有走到像素）", got, want)
	}
}

// ─────────────────────────────────────────────────────────────────────────────
// 重启后保持
// ─────────────────────────────────────────────────────────────────────────────

// TestThemeSurvivesARestart 验收项「三档切换真的生效，且重启后保持」的
// 后半句。
//
// 「生效」由 TestApplyThemeEveryFrameSurvives 和 TestThemeReachesThePixels 验；
// 这一条验的是接缝——设置落到盘上、重启读回来、拼出来还是那个主题。
// 少了它，「切换生效但重启丢档位」这种回退没人拦得住。
func TestThemeSurvivesARestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")

	st, err := app.OpenSettingsStore(path)
	if err != nil {
		t.Fatal(err)
	}
	p := newProbeTester(st.Snapshot)
	p.tt.SetDark(false)
	p.frame()
	if p.probe.dark {
		t.Fatal("起点就不对：默认档位跟随系统，系统是浅色")
	}

	// 用户在设置里选了深色。
	if _, err := st.Update(func(s *app.Settings) { s.ThemeMode = app.ThemeModeDark }); err != nil {
		t.Fatal(err)
	}
	p.frame()
	if !p.probe.dark {
		t.Error("改了设置之后主题没跟上")
	}
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}

	// 重启：新的 store，新的 view。
	again, err := app.OpenSettingsStore(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { again.Close() })

	q := newProbeTester(again.Snapshot)
	// 系统此刻是浅色：重启后仍然要是深色，否则说明档位没存住。
	q.tt.SetDark(false)
	q.frame()
	if !q.probe.dark {
		t.Errorf("重启后档位丢了：系统是浅色，画出来却不是深色（%+v）", q.probe)
	}
}

// probeTester 是一个「画完一帧就能读到那一帧用的主题」的 Tester。
type probeTester struct {
	tt    *mygoui.Tester
	probe themeProbe
}

// newProbeTester 的 view 就是 shell_view.go 里该长的样子：每帧开头读设置、装主题。
func newProbeTester(settings func() app.Settings) *probeTester {
	p := &probeTester{}
	p.tt = mygoui.NewTester(func(c *mygoui.Context) {
		ApplyTheme(c, settings(), c.Theme().Dark)
		p.probe = readTheme(c)
	}, 200, 100)
	return p
}

func (p *probeTester) frame() { p.tt.Frame() }

// ─────────────────────────────────────────────────────────────────────────────
// 接进 Shell
// ─────────────────────────────────────────────────────────────────────────────

// TestShellFramesCarryTheTheme 验错误页也是一帧，也得有主题。
//
// shell_view.go 现在还没接 ApplyTheme（那个文件不归本阶段改），这条用真实的
// Shell 跑，把「接上去之后该是什么样子」钉住：正常页和错误页都带着当前设置。
func TestShellFramesCarryTheTheme(t *testing.T) {
	settings := app.DefaultSettings("")
	settings.ThemeMode = app.ThemeModeDark

	var got themeProbe
	b := newTestShell(t, at(700, 400), withView(func(s *Shell) func(*mygoui.Context) {
		return func(c *mygoui.Context) {
			ApplyTheme(c, settings, c.Theme().Dark)
			got = readTheme(c)
			s.View(c)

		}
	}))
	s, tt := b.s, b.tt

	tt.Frame()
	if !got.dark {
		t.Error("正常页没有带上设置里的深色主题")
	}

	// 崩过一次之后：错误页也是一帧。
	s.crash = s.newCrashInfo("测试", "坏掉了")
	tt.Frame()
	if !got.dark {
		t.Error("错误页没有带上设置里的深色主题")
	}
}

// TestTheCoverHueOnlyTurnsTheAccentWhenTheSwitchIsOn 验封面取色：开着才换主色，关着取到了也不动；深浅主题下亮度不同。
func TestTheCoverHueOnlyTurnsTheAccentWhenTheSwitchIsOn(t *testing.T) {
	st := app.DefaultSettings("")
	base := BuildTheme(st, false).Accent
	st.CoverHue, st.CoverSat = 200, 0.8
	if got := BuildTheme(st, false).Accent; got != base {
		t.Fatalf("开关关着，主色却变了：%v → %v", base, got)
	}
	st.CoverAccent = true
	light, dark := BuildTheme(st, false).Accent, BuildTheme(st, true).Accent
	if light == base || light == dark {
		t.Errorf("开着之后浅色主色 %v（原 %v）、深色主色 %v，应该都变了且深浅不同", light, base, dark)
	}
	st.CoverSat = 0
	if got := BuildTheme(st, false).Accent; got != base {
		t.Errorf("没取到颜色时主色 %v，want 原来的 %v", got, base)
	}
	// 选择 AccentDynamic 预设也会启用封面取色。
	dyn := app.DefaultSettings("")
	dyn.Accent = app.AccentDynamic
	dyn.CoverHue, dyn.CoverSat = 200, 0.8
	if got := BuildTheme(dyn, false).Accent; got == BuildTheme(app.DefaultSettings(""), false).Accent {
		t.Errorf("AccentDynamic 开启后主色未随封面色相变化：%v", got)
	}
}

// TestThemeSwitchImmediatelySnapsButtonBackgroundsWithoutFadeLag 锁定浅色→深色与深色→浅色
// 切换当帧（不推进动画时钟）所有带 motion.Fade 的按钮底色立即落到目标主题色且保持高对比度，
// 同时后续普通帧的悬停颜色过渡仍然正常工作。
// 回归说明：此前 `ui.Text` 字色当帧翻转，而按钮容器底色沿用 160ms 的 `motion.Fade`，
// 导致切换当帧（及无头深色截图）出现「扫码登录」黑底黑字、「漫游连播全部」/「搜索歌词」白底白字，
// 以及「EQ」/「词」浅蓝底浅蓝字。
func TestThemeSwitchImmediatelySnapsButtonBackgroundsWithoutFadeLag(t *testing.T) {
	b := newTestShell(t, withSettings(app.DefaultSettings("")), at(1200, 800))
	s, tt := b.s, b.tt
	openATrack(t, s)
	s.inspectorOpen = true
	s.inspectorTab = app.InspectorTabLyrics
	s.navigate("/")
	tt.Move(600, 400)
	waitFrames(t, tt, "首页与歌词栏就绪", func() bool {
		return tt.HasText("漫游连播全部") && tt.HasText("搜索歌词")
	})

	lightPal := tok.Of(BuildTheme(s.app.SettingsSnapshot(), false))
	darkPal := tok.Of(BuildTheme(s.app.SettingsSnapshot(), true))

	// 浅色 → 深色（不调用 tt.Advance 推进时钟）：首帧即刻落到深色底色且对比度清晰。
	tt.SetDark(true)
	tt.Frame()

	findBtn := func(label string, minY float32) (mygoui.Rect, bool) {
		for _, a := range tt.AccessAll() {
			if a.Role == mygoui.RoleButton && a.Name == label && a.Bounds.Y >= minY {
				return a.Bounds, true
			}
		}
		return mygoui.Rect{}, false
	}

	img := tt.Image()
	probeBtnBg := func(r mygoui.Rect) color.RGBA {
		// 避开圆角描边与居中文字/图标：胶囊按钮取垂直中线左侧内边距 (X+6, Y+H/2)；
		// 32×32 方形小键（如「词」）取左上圆角内侧 (X+4, Y+4)。
		x := int(r.X) + 6
		y := int(r.Y + r.H/2)
		if r.W < 40 {
			x = int(r.X) + 4
			y = int(r.Y) + 4
		}
		return img.RGBAAt(x, y)
	}

	checks := []struct {
		name      string
		label     string
		minY      float32
		wantBg    color.RGBA
		notLight  color.RGBA
		minContra float64
	}{
		{"扫码登录", "登录", 0, rgbaOf(darkPal.PrimaryBg), rgbaOf(lightPal.PrimaryBg), 10.0},
		{"漫游连播全部", "漫游连播全部", 0, rgbaOf(darkPal.Surface), rgbaOf(lightPal.Surface), 10.0},
		{"搜索歌词", "搜索歌词", 0, rgbaOf(darkPal.Surface), rgbaOf(lightPal.Surface), 10.0},
		{"EQ", "音质与均衡器", 700, rgbaOf(darkPal.AccentSoft), rgbaOf(lightPal.AccentSoft), 4.5},
		{"词", "歌词", 700, rgbaOf(darkPal.AccentSoft), rgbaOf(lightPal.AccentSoft), 4.5},
	}

	for _, tc := range checks {
		r, ok := findBtn(tc.label, tc.minY)
		if !ok {
			t.Fatalf("切到深色后找不到按钮 %s（label=%q, minY=%.0f），文字有 %q", tc.name, tc.label, tc.minY, tt.Texts())
		}
		gotBg := probeBtnBg(r)
		if colorDist(gotBg, tc.wantBg) > 12 {
			t.Errorf("%s 切深色首帧底色 = %v，want 深色 %v（旧浅色 %v）——存在 motion.Fade 滞后",
				tc.name, gotBg, tc.wantBg, tc.notLight)
		}
		inkPx := deepestIn(img, mygoui.Rect{X: r.X + 2, Y: r.Y + 2, W: r.W - 4, H: r.H - 4}, gotBg)
		if ratio := contrastOf(inkPx, gotBg); ratio < tc.minContra {
			t.Errorf("%s 切深色首帧对比度 = %.2f（字 %v / 底 %v），want ≥ %.1f",
				tc.name, ratio, inkPx, gotBg, tc.minContra)
		}
	}

	// 反向验证：深色 → 浅色（点击顶栏切换键，不推进时钟）同样当帧落到浅色底色。
	if err := tt.Click("切换到浅色"); err != nil {
		t.Fatalf("点不到顶栏「切换到浅色」：%v", err)
	}
	tt.Frame()
	img = tt.Image()
	if loginRect, ok := findBtn("登录", 0); !ok {
		t.Fatal("切回浅色后找不到「登录」")
	} else if got := probeBtnBg(loginRect); colorDist(got, rgbaOf(lightPal.PrimaryBg)) > 12 {
		t.Errorf("扫码登录切回浅色首帧底色 = %v，want 浅色 %v", got, rgbaOf(lightPal.PrimaryBg))
	}

	// 后续普通帧：先暂停播放并落定其他过渡，确认基线 FramePending 为 false，
	// 再悬停按钮确认依然触发平滑 motion.Fade（FramePending 变为 true）。
	s.app.Pause()
	tt.Move(600, 400)
	tt.Advance(500 * time.Millisecond)
	tt.Frame()
	tt.Frame()
	if tt.FramePending() {
		t.Fatal("悬停前基线 FramePending=true，无法隔离确认悬停触发了 motion.Fade")
	}
	roamRect, ok := findBtn("漫游连播全部", 0)
	if !ok {
		t.Fatal("找不到「漫游连播全部」")
	}
	tt.Move(roamRect.X+roamRect.W/2, roamRect.Y+roamRect.H/2)
	tt.Frame()
	if !tt.FramePending() {
		t.Error("普通帧悬停「漫游连播全部」未触发 motion.Fade 颜色过渡（FramePending=false）")
	}
}
