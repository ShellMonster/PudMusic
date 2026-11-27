package tok

// 圆角令牌（对齐 PC 声学工作台原型 `--r-xs` 4 / `--r-sm` 6 / `--r-md` 10 / `--r-lg` 14 / `--r-xl` 18，
// 同时保留既有导出常量名 R2..R12 / Pill 供全仓复用）。
const (
	R2   float32 = 2
	R3   float32 = 3
	R4   float32 = 4  // --r-xs：小封面、角标、kbd
	R6   float32 = 6  // --r-sm：导航项、曲目行、小按钮、菜单项
	R8   float32 = 8  // 控件、标准按钮、输入框、封面（也是 `ui.Theme.Radius`）
	R10  float32 = 10 // --r-md：音乐卡、快捷卡、搜索联想层、右键菜单
	R12  float32 = 12 // 卡片、抽屉、对话框
	R14  float32 = 14 // --r-lg：设置卡、主视觉封面、浮层、桌面歌词条
	R18  float32 = 18 // --r-xl：大浮窗与模态容器
	Pill float32 = 999
)

// 外壳尺寸（对齐原型 `styles.css`：`--side-w: 236px`、折叠 `68px`、`--top-h: 52px`、
// `--dock-h: 72px`、`--inspector-w: 320px`）。
const (
	// SideW 是侧栏展开默认宽。
	SideW float32 = 236
	// SideCollapsedW 是侧栏收起宽（仅图标）；内容区 < AutoCollapseBelow 时自动收起。
	SideCollapsedW float32 = 68
	// TopH 是顶栏高。
	TopH float32 = 52
	// BarH 是底部播放坞高（原型 `--dock-h`）。
	BarH float32 = 72
	// InspectorW 是右侧上下文工作栏宽（原型 `--inspector-w`）。
	InspectorW float32 = 320
	// AutoCollapseBelow 是窗口内容宽小于它时侧栏自动收起。
	AutoCollapseBelow float32 = 1024
)

// 组件尺寸（公共组件包 `widgets/pud` 使用）。
const (
	// IconHit 是图标键命中区（`.icon-btn`）；IconHitRow 是列表行内那一档（32）。
	IconHit    float32 = 36
	IconHitRow float32 = 32
	// Icon 是图标本身（18）；IconSm 是按钮 / 搜索框里的 16；IconXs 是 Chip 里的 12。
	Icon   float32 = 18
	IconSm float32 = 16
	IconXs float32 = 12
	// BtnH / BtnSmH 是按钮标准高与小号高。
	BtnH   float32 = 40
	BtnSmH float32 = 32
	// PlayBtn 是播放条播放键（44）；PlayBtnFull 是全屏那一枚（64）。
	PlayBtn     float32 = 44
	PlayBtnFull float32 = 64
	// ChipH 是 Chip 高（30）。
	ChipH float32 = 30
	// SearchW / SearchH 是顶栏搜索框尺寸。
	SearchW float32 = 440
	SearchH float32 = 38
	// MiniSearchH 是列表工具栏里的小搜索框（32）。
	MiniSearchH float32 = 32
	// RowH / RowCompactH 是曲目行高 60 / 紧凑 44；NavRowH 是侧栏导航行高 40。
	RowH        float32 = 60
	RowCompactH float32 = 44
	NavRowH     float32 = 40
	// CoverRow / CoverBar / CoverMini 是行内封面 40、播放条封面 56、迷你 / 动态 72。
	CoverRow  float32 = 40
	CoverBar  float32 = 56
	CoverMini float32 = 72
	// CoverPlay 是卡片封面上悬停出现的播放键（44），离封面右下各 12。
	CoverPlay      float32 = 44
	CoverPlayInset float32 = 12
	// DrawerW 是抽屉宽（400）；DialogW 是对话框宽（440）。
	DrawerW float32 = 400
	DialogW float32 = 440
	// PopMinW 是弹层最小宽（200）。
	PopMinW float32 = 200
	// SwitchW / SwitchH 是开关（44 × 26），旋钮 20。
	SwitchW    float32 = 44
	SwitchH    float32 = 26
	SwitchKnob float32 = 20
	// SelectH 是下拉高（36）。
	SelectH float32 = 36
	// BadgeH 是音质角标高（18）。
	BadgeH float32 = 18
	// RangeTrack 是进度条轨道高（4）；RangeThumb 是悬停时出现的旋钮（12）。
	RangeTrack float32 = 4
	RangeThumb float32 = 12
)
