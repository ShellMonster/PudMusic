// Package tok 是 PC 声学工作台（Acoustic Studio）的颜色与尺寸令牌。
//
// 数值逐项对齐原型 `prototype/PudMusic-PC端全新原型/styles.css`：
//   - 静谧中性画布（浅色默认 / 深色镜像）
//   - 四套主控与点缀色预设：neutral（墨黑极简）/ cobalt（声学钴蓝）/ rose（玫瑰红）/ dynamic（跟随封面）
//
// # 怎么取
//
//	p := tok.Of(c.Theme())
//	ui.Text(c, "4:29").TextColor(p.Text3)
//	row.Background(p.Hover)              // 悬停压色（半透明，叠在任何底上）
//	btn.Background(p.PrimaryBg)          // 主控按钮底（neutral 为高对比墨黑/纯白）
//	btn.Border(1, p.LineStrong)          // 描边
//
// `Of` 是**纯函数**：只看主题的深浅（`t.Dark`）、主色（`t.Accent`）与主色上字色
// （`t.AccentText`），不读设置、不分配。
package tok

import (
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/ink"
	"github.com/egoist/mygo/ui"
)

// Palette 是一种深浅（加一种主控/点缀色预设）下的全部颜色令牌。字段名对齐原型 CSS 变量。
type Palette struct {
	Dark bool

	// Desk 是窗口外围参考底色（全屏播放器等暗底参考用）。
	Desk ui.Color
	// Bg 是 `--bg`：主内容画布底色。
	Bg ui.Color
	// BgElevated 是 `--bg-elevated`：底部播放坞、浮层、下拉菜单、独立伴生窗底色。
	BgElevated ui.Color
	// Side 是 `--side`：左侧导航栏底色。
	Side ui.Color
	// Inspector 是 `--inspector`：右侧上下文工作栏（队列/歌词/评论/分P）底色。
	Inspector ui.Color
	// Surface 是 `--surface`：卡片、设置面板、搜索框、次要按钮底色。
	Surface ui.Color
	// Surface2 是 `--surface-2`：分段控件槽、徽章、封面占位底、次要按钮悬停底。
	Surface2 ui.Color

	// Hover 是 `--hover`：悬停压色（半透明），叠在任何底上都成立。
	Hover ui.Color
	// Press 是 `--press`：按下压色（半透明）。
	Press ui.Color
	// ActiveBg 是 `--active-bg`：侧栏选中项、分段激活态、正在播放行底色。
	ActiveBg ui.Color

	// Line 是 `--line`：标准分割线、栏边界、卡片描边。
	Line ui.Color
	// LineSoft 是 `--line-soft`：更轻的内部行分割线、底栏顶边线。
	LineSoft ui.Color
	// LineStrong 是 `--line-strong`：强描边、次要按钮悬停描边、音量轨、滚动条。
	LineStrong ui.Color

	// Text / Text2 / Text3 是 `--text` / `--text-2` / `--text-3`：主正文、次要字、辅助元数据。
	Text, Text2, Text3 ui.Color

	// PrimaryBg / PrimaryFg 是 `--primary-btn-bg` / `--primary-btn-fg`：高对比主控按钮、
	// 主播放键、卡片悬浮播放键、批量操作栏底与前景。
	// neutral 与 dynamic 下为高对比墨黑/纯白；cobalt / rose 下跟随强调色。
	PrimaryBg, PrimaryFg ui.Color

	// Accent 是 `--accent`：声学点缀色（进度条、开关开启态、EQ 跳动柱、高亮指示）。
	Accent ui.Color
	// Accent2 是 `--accent-2`：渐变末端辅助点缀色（进度条、统计柱图渐变）。
	Accent2 ui.Color
	// AccentInk 是 Accent 作实心底色时上面的字和图标颜色。
	AccentInk ui.Color
	// AccentText 是 Accent 作文字色时保证可读性的那一档（浅色下按需加深到 ≥4.5:1）。
	AccentText ui.Color
	// AccentSoft 是 `--accent-soft`：点缀色淡底（合到 Bg 上的不透明色，供对比度计算和选中行用）。
	AccentSoft ui.Color
	// AccentBorder 是 `--accent-border`：点缀色描边（音质药丸、Hi-Res 徽章、批量选中行描边）。
	AccentBorder ui.Color
	// Focus 是键盘焦点环颜色。
	Focus ui.Color

	// Heart 是 `--heart`：喜欢/红心专属强调色。
	Heart ui.Color
	// Ok / Warn / Err 是语义色（`--success` / `--warning` / `--danger`）。
	Ok, Warn, Err ui.Color
}

// accentSet 是一种预设在一种深浅下的全部强调色值。
type accentSet struct {
	name      string
	primaryBg ui.Color
	primaryFg ui.Color
	accent    ui.Color
	accent2   ui.Color
	ink       ui.Color
	text      ui.Color
	focus     ui.Color
	softA     float32
	borderA   float32
}

// 原型 `styles.css` 第 27–38、91–101、111–146 行。
// 用定长数组（按设置页顺序）代替 map，避免 `Of` 反查时顺序不确定。
var (
	lightAccents = [...]accentSet{
		{
			name:      "neutral",
			primaryBg: ui.Hex("#18181B"),
			primaryFg: ui.Hex("#FFFFFF"),
			accent:    ui.Hex("#0284C7"),
			accent2:   ui.Hex("#4F46E5"),
			ink:       ui.Hex("#FFFFFF"),
			text:      ui.Hex("#0369A1"),
			focus:     ui.Hex("#0284C7"),
			softA:     0.10,
			borderA:   0.25,
		},
		{
			name:      "cobalt",
			primaryBg: ui.Hex("#2563EB"),
			primaryFg: ui.Hex("#FFFFFF"),
			accent:    ui.Hex("#2563EB"),
			accent2:   ui.Hex("#0EA5E9"),
			ink:       ui.Hex("#FFFFFF"),
			text:      ui.Hex("#2563EB"),
			focus:     ui.Hex("#2563EB"),
			softA:     0.11,
			borderA:   0.28,
		},
		{
			name:      "rose",
			primaryBg: ui.Hex("#E11D48"),
			primaryFg: ui.Hex("#FFFFFF"),
			accent:    ui.Hex("#E11D48"),
			accent2:   ui.Hex("#FB7185"),
			ink:       ui.Hex("#FFFFFF"),
			text:      ui.Hex("#E11D48"),
			focus:     ui.Hex("#E11D48"),
			softA:     0.10,
			borderA:   0.26,
		},
		{
			// dynamic 在还没取到封面色时使用原型 `--ambient-rgb: 14, 165, 233` (#0EA5E9)。
			name:      "dynamic",
			primaryBg: ui.Hex("#18181B"),
			primaryFg: ui.Hex("#FFFFFF"),
			accent:    ui.Hex("#0EA5E9"),
			accent2:   ui.Hex("#0EA5E9"),
			ink:       ui.Hex("#082F49"),
			text:      ui.Hex("#0369A1"),
			focus:     ui.Hex("#0EA5E9"),
			softA:     0.13,
			borderA:   0.30,
		},
	}
	darkAccents = [...]accentSet{
		{
			name:      "neutral",
			primaryBg: ui.Hex("#FFFFFF"),
			primaryFg: ui.Hex("#09090B"),
			accent:    ui.Hex("#38BDF8"),
			accent2:   ui.Hex("#818CF8"),
			ink:       ui.Hex("#09090B"),
			text:      ui.Hex("#38BDF8"),
			focus:     ui.Hex("#38BDF8"),
			softA:     0.13,
			borderA:   0.28,
		},
		{
			name:      "cobalt",
			primaryBg: ui.Hex("#38BDF8"),
			primaryFg: ui.Hex("#082F49"),
			accent:    ui.Hex("#38BDF8"),
			accent2:   ui.Hex("#60A5FA"),
			ink:       ui.Hex("#082F49"),
			text:      ui.Hex("#38BDF8"),
			focus:     ui.Hex("#38BDF8"),
			softA:     0.13,
			borderA:   0.28,
		},
		{
			name:      "rose",
			primaryBg: ui.Hex("#FB7185"),
			primaryFg: ui.Hex("#2A0610"),
			accent:    ui.Hex("#FB7185"),
			accent2:   ui.Hex("#F43F5E"),
			ink:       ui.Hex("#2A0610"),
			text:      ui.Hex("#FB7185"),
			focus:     ui.Hex("#FB7185"),
			softA:     0.13,
			borderA:   0.28,
		},
		{
			name:      "dynamic",
			primaryBg: ui.Hex("#FFFFFF"),
			primaryFg: ui.Hex("#09090B"),
			accent:    ui.Hex("#0EA5E9"),
			accent2:   ui.Hex("#0EA5E9"),
			ink:       ui.Hex("#09090B"),
			text:      ui.Hex("#38BDF8"),
			focus:     ui.Hex("#0EA5E9"),
			softA:     0.13,
			borderA:   0.30,
		},
	}
)

// AccentNames 是四种强调色预设的名字（和 `app.Accent` 一致），按设置页顺序。
var AccentNames = []string{"neutral", "cobalt", "rose", "dynamic"}

// canonicalAccent 把旧版强调色名映射到当前预设名，未知名字回落 neutral。
func canonicalAccent(name string) string {
	switch name {
	case "neutral", "cobalt", "rose", "dynamic":
		return name
	case "indigo":
		return "cobalt"
	default:
		return "neutral"
	}
}

// AccentColor 是一种预设在这一档深浅下的点缀色（`--accent`）。不认识的名字给 neutral。
func AccentColor(name string, dark bool) ui.Color {
	return accentOf(name, dark).accent
}

// PrimaryColor 是一种预设在这一档深浅下的主控色（`--primary-btn-bg`）。
func PrimaryColor(name string, dark bool) ui.Color {
	return accentOf(name, dark).primaryBg
}

// SwatchColor 是外观设置里色块圆点的展示色：neutral 显示高对比墨黑/纯白，
// cobalt / rose 显示对应主控色，dynamic 显示声学青蓝基色。
func SwatchColor(name string, dark bool) ui.Color {
	n := canonicalAccent(name)
	if n == "dynamic" {
		return accentOf(n, dark).accent
	}
	return accentOf(n, dark).primaryBg
}

func accentOf(name string, dark bool) accentSet {
	n := canonicalAccent(name)
	tab := &lightAccents
	if dark {
		tab = &darkAccents
	}
	for i := range tab {
		if tab[i].name == n {
			return tab[i]
		}
	}
	return tab[0]
}

// base 是不随强调色变的中性画布令牌（原型 `styles.css` 第 7–37、72–101 行）。
var (
	darkBase = Palette{
		Dark:       true,
		Desk:       ui.Hex("#09090B"),
		Bg:         ui.Hex("#111113"),
		BgElevated: ui.Hex("#18181C"),
		Side:       ui.Hex("#151518"),
		Inspector:  ui.Hex("#141417"),
		Surface:    ui.Hex("#1A1A1F"),
		Surface2:   ui.Hex("#232329"),
		Hover:      ui.RGBA(255, 255, 255, 0.06),
		Press:      ui.RGBA(255, 255, 255, 0.10),
		ActiveBg:   ui.RGBA(255, 255, 255, 0.095),
		Line:       ui.RGBA(255, 255, 255, 0.075),
		LineSoft:   ui.RGBA(255, 255, 255, 0.045),
		LineStrong: ui.RGBA(255, 255, 255, 0.14),
		Text:       ui.Hex("#F4F4F5"),
		Text2:      ui.Hex("#A1A1AA"),
		Text3:      ui.Hex("#71717A"),
		Heart:      ui.Hex("#F43F5E"),
		Ok:         ui.Hex("#34D399"),
		Warn:       ui.Hex("#FBBF24"),
		Err:        ui.Hex("#F87171"),
	}
	lightBase = Palette{
		Desk:       ui.Hex("#E5E7EB"),
		Bg:         ui.Hex("#FAFAFB"),
		BgElevated: ui.Hex("#FFFFFF"),
		Side:       ui.Hex("#F3F4F6"),
		Inspector:  ui.Hex("#F6F7F9"),
		Surface:    ui.Hex("#FFFFFF"),
		Surface2:   ui.Hex("#EFEFF2"),
		Hover:      ui.RGBA(17, 24, 39, 0.055),
		Press:      ui.RGBA(17, 24, 39, 0.09),
		ActiveBg:   ui.Hex("#FFFFFF"),
		Line:       ui.Hex("#E5E7EB"),
		LineSoft:   ui.Hex("#EEF0F3"),
		LineStrong: ui.Hex("#D1D5DB"),
		Text:       ui.Hex("#111827"),
		Text2:      ui.Hex("#52525B"),
		Text3:      ui.Hex("#8E8E98"),
		Heart:      ui.Hex("#F43F5E"),
		Ok:         ui.Hex("#059669"),
		Warn:       ui.Hex("#D97706"),
		Err:        ui.Hex("#DC2626"),
	}
)

func applyAccentSet(p *Palette, a accentSet) {
	p.PrimaryBg, p.PrimaryFg = a.primaryBg, a.primaryFg
	p.Accent, p.Accent2 = a.accent, a.accent2
	p.AccentInk, p.AccentText, p.Focus = a.ink, a.text, a.focus
	p.AccentSoft = p.Bg.Mix(a.accent, a.softA)
	p.AccentBorder = a.accent.Alpha(a.borderA)
}

// Base 是一种深浅、一种强调色预设下的整套令牌（不看主题）。`buildTheme` 用它装主题；
// 页面和控件请用 `Of`。
func Base(dark bool, accent string) Palette {
	p := lightBase
	if dark {
		p = darkBase
	}
	applyAccentSet(&p, accentOf(accent, dark))
	return p
}

// Dynamic 从一张封面的主题色推导出一套安全对比度的动态令牌：主控按钮保持高对比墨黑/纯白，
// 点缀色与字色按当前底色保证可读性。
func Dynamic(dark bool, cover ui.Color) Palette {
	p := lightBase
	def := lightAccents[0]
	if dark {
		p, def = darkBase, darkAccents[0]
	}
	if cover.A == 0 {
		applyAccentSet(&p, accentOf("dynamic", dark))
		return p
	}
	cover.A = 255
	p.PrimaryBg, p.PrimaryFg = def.primaryBg, def.primaryFg
	p.Accent = cover
	p.Accent2 = cover
	p.AccentInk = ui.RGB(255, 255, 255)
	if ink.Luminance(cover) > ink.PivotLuminance {
		p.AccentInk = ui.Hex("#09090B")
	}
	p.AccentText = ink.Ensure(cover, p.Bg, ink.TextContrast)
	p.AccentSoft = p.Bg.Mix(cover, 0.13)
	p.AccentBorder = cover.Alpha(0.30)
	p.Focus = cover
	return p
}

// matchPreset 按 (Accent, AccentText) 匹配预设。深色下 neutral 与 cobalt 共用 #38BDF8，
// 靠不同的 AccentInk（#09090B vs #082F49）精确区分，无需额外状态。
func matchPreset(tab *[4]accentSet, accent, accentInk ui.Color) (accentSet, bool) {
	firstIdx := -1
	for i := range tab {
		if tab[i].accent != accent {
			continue
		}
		if accentInk.A == 0 || tab[i].ink == accentInk {
			return tab[i], true
		}
		if firstIdx < 0 {
			firstIdx = i
		}
	}
	if firstIdx >= 0 {
		return tab[firstIdx], true
	}
	return accentSet{}, false
}

// Of 是这一份主题对应的整套令牌。
//
// 主色命中四种预设之一 → 原型对应的一组值；否则（封面动态取色）→ 主控保持墨黑/纯白，
// 点缀字色从当前底色现推到 ≥4.5:1（`ink.AccentOn`），底上字取主题的 `AccentText`，焦点环取主色本身。
func Of(t *ui.Theme) Palette {
	p := lightBase
	tab := &lightAccents
	if t.Dark {
		p, tab = darkBase, &darkAccents
	}
	if a, ok := matchPreset(tab, t.Accent, t.AccentText); ok {
		applyAccentSet(&p, a)
	} else {
		def := tab[0]
		p.PrimaryBg, p.PrimaryFg = def.primaryBg, def.primaryFg
		p.Accent = t.Accent
		p.Accent2 = t.Accent
		p.AccentInk = t.AccentText
		p.AccentText = ink.AccentOn(t)
		p.AccentSoft = p.Bg.Mix(t.Accent, 0.13)
		p.AccentBorder = t.Accent.Alpha(0.30)
		p.Focus = t.Accent
	}
	// 高对比度时主题会把 TextMuted 往正文推（`buildTheme`）；第三级跟着推一档，
	// 免得它反而比次要字更淡得多。
	if t.TextMuted != p.Text2 && t.TextMuted.A != 0 {
		p.Text2 = t.TextMuted
		p.Text3 = p.Text3.Mix(t.Text, 0.3)
	}
	return p
}

// OfFull 是全屏播放器**里面**的整套令牌：不随深浅变，强调色在浅色主题下切到对应的深色预设
// （保证在暗底上可读），封面取色出来的非预设主色保持原样并按暗底重算淡底与描边。
//
// 全屏里的 `pud` 组件靠它取色（见 `pud.WithFull`）。
func OfFull(t *ui.Theme) Palette {
	p := Of(t)
	if !t.Dark {
		if a, ok := matchPreset(&lightAccents, t.Accent, t.AccentText); ok {
			d := accentOf(a.name, true)
			p.PrimaryBg, p.PrimaryFg = d.primaryBg, d.primaryFg
			p.Accent, p.Accent2 = d.accent, d.accent2
			p.AccentInk, p.AccentText, p.Focus = d.ink, d.text, d.focus
		} else {
			d := darkAccents[0]
			p.PrimaryBg, p.PrimaryFg = d.primaryBg, d.primaryFg
		}
	}
	p.Dark = true
	p.Desk, p.Bg, p.BgElevated, p.Side = Full.Base, Full.Base, darkBase.BgElevated, darkBase.Side
	p.Inspector = darkBase.Inspector
	p.Surface, p.Surface2 = Full.Surface, Full.Surface2
	p.Hover, p.Press, p.ActiveBg = Full.Hover, ui.RGBA(255, 255, 255, 0.10), darkBase.ActiveBg
	p.Line, p.LineSoft, p.LineStrong = Full.Line, darkBase.LineSoft, Full.LineStrong
	p.Text, p.Text2, p.Text3 = Full.Text, Full.Text2, Full.Text3
	p.Heart = darkBase.Heart
	p.Ok, p.Warn, p.Err = darkBase.Ok, darkBase.Warn, darkBase.Err
	p.AccentSoft = p.Bg.Mix(p.Accent, 0.13)
	p.AccentBorder = p.Accent.Alpha(0.28)
	return p
}

// Full 是全屏播放器的固定暗色：深浅两套主题下全屏播放器都是暗底，这几档**不随主题变**。
var Full = struct {
	// Base 是混色基底：背景 = Base.Mix(封面色, TintMix)。
	Base ui.Color
	// TintMix 是封面色在背景里的占比。
	TintMix float32
	// Text / Text2 / Text3 是主文字、次要（歌手、专辑）、第三级（时间读数）。
	Text, Text2, Text3 ui.Color
	// LyricCurrent 是当前句；LyricIdle 是非当前句（38%），悬停到 LyricHover（70%）。
	LyricCurrent, LyricIdle, LyricHover ui.Color
	// Line / LineStrong 是描边（白 12% / 22%）；Hover 是悬停压色（白 7%）。
	Line, LineStrong, Hover ui.Color
	// Surface / Surface2 是全屏里的弹层底和控件底。
	Surface, Surface2 ui.Color
	// Spectrum 是频谱柱（装饰性，22%）。
	Spectrum ui.Color
	// PlayBg / PlayInk 是 64 的大播放键：纯白底深图形。
	PlayBg, PlayInk ui.Color
}{
	Base:         ui.Hex("#0A0B0E"),
	TintMix:      0.30,
	Text:         ui.Hex("#F4F4F5"),
	Text2:        ui.Hex("#A1A1AA"),
	Text3:        ui.Hex("#71717A"),
	LyricCurrent: ui.Hex("#FFFFFF"),
	LyricIdle:    ui.RGBA(244, 244, 245, 0.38),
	LyricHover:   ui.RGBA(244, 244, 245, 0.72),
	Line:         ui.RGBA(255, 255, 255, 0.12),
	LineStrong:   ui.RGBA(255, 255, 255, 0.22),
	Hover:        ui.RGBA(255, 255, 255, 0.07),
	Surface:      ui.Hex("#18181C"),
	Surface2:     ui.RGBA(255, 255, 255, 0.09),
	Spectrum:     ui.RGBA(244, 244, 245, 0.22),
	PlayBg:       ui.Hex("#FFFFFF"),
	PlayInk:      ui.Hex("#09090B"),
}

// 封面取色混合比例：底色 = Bg.Mix(封面色, 比例)。
const (
	// TintHero 是首页主视觉混合比例。
	TintHero = 0.22
	// TintCollection 是收藏夹 / 合集头部混合比例。
	TintCollection = 0.26
	// TintUpBand 是 UP 主空间头图带混合比例。
	TintUpBand = 0.34
	// TintVideoThumb 是视频卡缩略图留白底混合比例。
	TintVideoThumb = 0.40
)
