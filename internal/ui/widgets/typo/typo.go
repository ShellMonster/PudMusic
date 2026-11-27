// Package typo 是 PC 声学工作台的字体入口：现代无衬线标题（加粗 + 紧凑负字距）、
// 等宽小字与等宽数字（`tnum`）、Eyebrow 小标。
//
// # 字体分层（对齐原型 `styles.css`）
//
//	Display  系统无衬线 700 + 负字距 (-0.015em)    页标题、分区标题、大数字
//	Mono     macOS SF Mono（回退 Menlo）/ Windows Consolas  Eyebrow、kbd、音质角标、时长
//	正文     系统默认无衬线（SF Pro / PingFang SC / Segoe UI / 微软雅黑）
//
// # 用法
//
//	typo.Display(ui.Text(c, "发现音乐"), scale.Font(c, scale.PageTitle))
//	typo.Mono(ui.Text(c, "⌘K")).FontSize(scale.Font(c, scale.Size11))
//	typo.Num(ui.Text(c, "4:29"))
//	typo.Eyebrow(c, "Studio")
package typo

import (
	"runtime"
	"strings"
	"sync"

	"github.com/ShellMonster/PudMusic/internal/ui/widgets/leading"
	"github.com/ShellMonster/PudMusic/internal/ui/widgets/tok"
	"github.com/egoist/mygo/ui"
)

// DisplayFamily 是标题用的字体族名：空串表示继承系统无衬线字体（现代 PC 声学工作台风格，
// 不再覆盖成衬线字体）。
const DisplayFamily = ""

// DisplayTrackingRatio / DisplayRegularTrackingRatio 是标题的负字距比例
// （原型 `.section-title { letter-spacing: -0.015em }` / `.brand-name { letter-spacing: -0.01em }`）。
const (
	DisplayTrackingRatio        float32 = 0.015
	DisplayRegularTrackingRatio float32 = 0.01
)

var (
	registerOnce sync.Once
	monoFamily   string
)

// Register 初始化字体族解析（定下等宽字体那一族）。可以重复调，只初始化一次。
func Register() error {
	registerOnce.Do(func() {
		monoFamily = pickMono()
	})
	return nil
}

// pickMono 按平台挑等宽字体：macOS 先找 SF Mono（系统自带，但不是每台都暴露给
// 应用），找不到用 Menlo；Windows 用 Consolas。
func pickMono() string {
	switch runtime.GOOS {
	case "darwin":
		for _, f := range ui.FontFamilies() {
			if f.Name == "SF Mono" {
				return "SF Mono"
			}
		}
		return "Menlo"
	case "windows":
		return "Consolas"
	}
	return "monospace"
}

// Display 给标题文字套上现代无衬线粗体（700）与紧凑负字距（-0.015em），字号为 size
// （已经乘过系统缩放的数，一般是 `scale.Font(c, scale.PageTitle)`）。
func Display(e ui.Element, size float32) ui.Element {
	_ = Register()
	return e.FontSize(size).FontWeight(700).LetterSpacing(-size * DisplayTrackingRatio)
}

// DisplayRegular 给次级标题 / 歌词 / 抽屉头套上现代无衬线半粗体（600）与轻微负字距（-0.01em）。
func DisplayRegular(e ui.Element, size float32) ui.Element {
	_ = Register()
	return e.FontSize(size).FontWeight(600).LetterSpacing(-size * DisplayRegularTrackingRatio)
}

// DisplayNatural 是系统无衬线标题一行字的自然高度与字号比（约 1.25；此前随包宋体为 1.437）。
// 框架的 `LineHeight` 只能把行高加大，不能压到自然高度以下；大标题需要更紧凑行高时，
// 用 `DisplayTrim` 算出上下各该缩回的像素。
const DisplayNatural = 1.25

// DisplayTrim 是 size 号标题要按行高 lh 排时，上下各该用负外边距缩回的像素。
func DisplayTrim(size, lh float32) float32 {
	if lh >= DisplayNatural {
		return 0
	}
	return (DisplayNatural - lh) * size / 2
}

// Mono 给文字套上等宽字体并打开等宽数字（`tnum`），用于 Eyebrow、kbd、音质角标与时间读数。
func Mono(e ui.Element) ui.Element {
	_ = Register()
	return e.Font(monoFamily).FontFeatures("tnum")
}

// Num 给数字打开等宽数字（`tnum`）：时长、播放量、统计数字。字体不变（还是正文字体），
// 只是数字一样宽，进度条两端的读数不再跳。
func Num(e ui.Element) ui.Element {
	return e.FontFeatures("tnum")
}

// EyebrowSize 是 Eyebrow 的字号；EyebrowTracking 是字距（0.12em–0.2em）。
const (
	EyebrowSize     float32 = 11
	EyebrowTracking float32 = EyebrowSize * 0.2
)

// Eyebrow 是页头 / 分区上面那一行小标：11 号等宽、全大写、宽字距、第三级文字色。
func Eyebrow(c *ui.Context, text string) ui.Element {
	return EyebrowText(c, strings.ToUpper(text))
}

// EyebrowText 是 Eyebrow 不转大写的那一半：排版一样，但文字原样画。
func EyebrowText(c *ui.Context, text string) ui.Element {
	return Mono(ui.Text(c, text)).
		FontSize(EyebrowSize).FontWeight(400).LetterSpacing(EyebrowTracking).LineHeight(leading.Body).
		TextColor(tok.Of(c.Theme()).Text3).SingleLine()
}
