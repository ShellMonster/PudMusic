package app_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ShellMonster/PudMusic/internal/app"
)

// TestAccentDefaultsToNeutral：新设置的强调色是墨黑极简（PC 声学工作台默认）。
func TestAccentDefaultsToNeutral(t *testing.T) {
	st := app.DefaultSettings("")
	if got := st.Accent; got != app.AccentNeutral {
		t.Fatalf("默认强调色是 %q，想要 neutral", got)
	}
	if st.InspectorOpen || st.InspectorTab != app.InspectorTabLyrics {
		t.Fatalf("默认右侧工作栏状态错误：open=%v tab=%q", st.InspectorOpen, st.InspectorTab)
	}
	if st.DesktopLyricsOpen || st.DesktopLyricsLocked || st.DesktopLyricsLines != app.DefaultDesktopLyricsLines {
		t.Fatalf("默认桌面歌词状态错误：open=%v locked=%v lines=%d", st.DesktopLyricsOpen, st.DesktopLyricsLocked, st.DesktopLyricsLines)
	}
	if st.SideMenuWidth != app.DefaultSideMenuWidth {
		t.Fatalf("默认侧栏宽度是 %v，want %v", st.SideMenuWidth, app.DefaultSideMenuWidth)
	}
}

// loadAppSettings 把 appSettings 那一段写进临时设置文件再读回来。
func loadAppSettings(t *testing.T, body string) app.Settings {
	t.Helper()
	path := filepath.Join(t.TempDir(), "settings.json")
	doc := `{"schemaVersion": 1, "appSettings": {` + body + `}}`
	if err := os.WriteFile(path, []byte(doc), 0o600); err != nil {
		t.Fatal(err)
	}
	s, err := app.LoadSettings(path)
	if err != nil {
		t.Fatalf("读 %s 报错：%v", body, err)
	}
	return s
}

// TestAccentLoad：四种新强调色原样读回；旧版强调色平滑迁移，空的和不认识的落到 neutral。
func TestAccentLoad(t *testing.T) {
	cases := []struct {
		raw  string
		want app.Accent
	}{
		{`"neutral"`, app.AccentNeutral},
		{`"cobalt"`, app.AccentCobalt},
		{`"rose"`, app.AccentRose},
		{`"dynamic"`, app.AccentDynamic},
		// 旧版强调色平滑迁移
		{`"cinnabar"`, app.AccentNeutral},
		{`"indigo"`, app.AccentCobalt},
		{`"pine"`, app.AccentNeutral},
		{`"amber"`, app.AccentNeutral},
		// 空串与未知值回落默认
		{`""`, app.AccentNeutral},
		{`"neon"`, app.AccentNeutral},
	}
	for _, c := range cases {
		if got := loadAppSettings(t, `"accent": `+c.raw).Accent; got != c.want {
			t.Errorf("accent %s 读成 %q，想要 %q", c.raw, got, c.want)
		}
	}
}

// TestWorkspaceSettingsNormalize：右侧工作栏与桌面歌词字段的默认值、合法枚举与边界钳制。
func TestWorkspaceSettingsNormalize(t *testing.T) {
	// 旧文件没有这些键时：InspectorOpen 默认 false，InspectorTab 默认 lyrics，DesktopLyricsLines 默认 2。
	legacy := loadAppSettings(t, `"themeMode": "light"`)
	if legacy.InspectorOpen {
		t.Errorf("缺少 inspectorOpen 时应默认 false")
	}
	if legacy.InspectorTab != app.InspectorTabLyrics {
		t.Errorf("缺少 inspectorTab 时是 %q，want lyrics", legacy.InspectorTab)
	}
	if legacy.DesktopLyricsOpen || legacy.DesktopLyricsLocked || legacy.DesktopLyricsLines != 2 {
		t.Errorf("缺少桌面歌词字段时为 open=%v locked=%v lines=%d",
			legacy.DesktopLyricsOpen, legacy.DesktopLyricsLocked, legacy.DesktopLyricsLines)
	}

	// 显式开启 inspectorOpen 必须保持 true。
	opened := loadAppSettings(t, `"inspectorOpen": true, "inspectorTab": "parts", "desktopLyricsLines": 1`)
	if !opened.InspectorOpen || opened.InspectorTab != app.InspectorTabParts || opened.DesktopLyricsLines != 1 {
		t.Errorf("显式开启值被覆盖：open=%v tab=%q lines=%d", opened.InspectorOpen, opened.InspectorTab, opened.DesktopLyricsLines)
	}

	// 显式关闭 inspectorOpen 必须保持 false。
	closed := loadAppSettings(t, `"inspectorOpen": false, "inspectorTab": "queue", "desktopLyricsLines": 1`)
	if closed.InspectorOpen || closed.InspectorTab != app.InspectorTabQueue || closed.DesktopLyricsLines != 1 {
		t.Errorf("显式关闭值被覆盖：open=%v tab=%q lines=%d", closed.InspectorOpen, closed.InspectorTab, closed.DesktopLyricsLines)
	}

	// 非法 tab 回落 lyrics；超出 1..2 的行数钳制到 2。
	clamped := loadAppSettings(t, `"inspectorTab": "unknown", "desktopLyricsLines": 9`)
	if clamped.InspectorTab != app.InspectorTabLyrics {
		t.Errorf("非法 inspectorTab 读成 %q，want lyrics", clamped.InspectorTab)
	}
	if clamped.DesktopLyricsLines != app.MaxDesktopLyricsLines {
		t.Errorf("desktopLyricsLines=9 没钳到 2：%d", clamped.DesktopLyricsLines)
	}
	if got := loadAppSettings(t, `"desktopLyricsLines": -3`).DesktopLyricsLines; got != app.DefaultDesktopLyricsLines {
		t.Errorf("desktopLyricsLines=-3 读成 %d，want 2", got)
	}
	for _, tab := range []string{app.InspectorTabQueue, app.InspectorTabLyrics, app.InspectorTabComments, app.InspectorTabParts} {
		if got := loadAppSettings(t, `"inspectorTab": "`+tab+`"`).InspectorTab; got != tab {
			t.Errorf("合法 inspectorTab %q 读成 %q", tab, got)
		}
	}
}

// TestOldThemeSettingsMigrateSilently：老用户的设置文件里还有旧方案、自定义颜色、
// 「定时」档——读进来不报错，旧字段丢掉，外观落到默认值（定时 → 跟随系统）。
func TestOldThemeSettingsMigrateSilently(t *testing.T) {
	for _, body := range []string{
		`"themePreset": "warm-paper", "primaryColor": "#1ed760", "backgroundColor": "#101010", "themeMode": "schedule"`,
		`"themePreset": "classic", "primaryColor": "红色", "backgroundColor": "#zzz", "themeMode": "dark"`,
		`"themePreset": 3, "primaryColor": null, "backgroundColor": ""`,
	} {
		s := loadAppSettings(t, body)
		if s.Accent != app.AccentNeutral {
			t.Errorf("%s：强调色读成 %q，想要 neutral", body, s.Accent)
		}
	}
	if got := loadAppSettings(t, `"themeMode": "schedule"`).ThemeMode; got != app.ThemeModeSystem {
		t.Errorf("定时档读成 %q，想要跟随系统", got)
	}
	if got := loadAppSettings(t, `"themeMode": "dark", "themePreset": "ink-paper"`).ThemeMode; got != app.ThemeModeDark {
		t.Errorf("深色档跟着旧方案一起丢了：%q", got)
	}
}

// TestSavedSettingsDropOldThemeKeys：写回去的文件里不再有那三个旧键。
func TestSavedSettingsDropOldThemeKeys(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	doc := `{"schemaVersion": 1, "appSettings": {"themePreset": "celadon", "primaryColor": "#ff0000", "backgroundColor": "#000000"}}`
	if err := os.WriteFile(path, []byte(doc), 0o600); err != nil {
		t.Fatal(err)
	}
	st, err := app.OpenSettingsStore(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.Update(func(s *app.Settings) { s.Accent = app.AccentRose }); err != nil {
		t.Fatal(err)
	}
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	// backgroundColor 不在这里查：全屏播放器偏好里另有一个同名键（omitempty）。
	for _, key := range []string{`"themePreset"`, `"primaryColor"`} {
		if strings.Contains(string(b), key) {
			t.Errorf("写回去的设置里还有旧键 %s：\n%s", key, b)
		}
	}
	if !strings.Contains(string(b), `"accent": "rose"`) {
		t.Errorf("新的 accent 没写进去：\n%s", b)
	}
}
