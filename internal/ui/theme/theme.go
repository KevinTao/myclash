// Package theme 定义界面的设计令牌与主题。
//
// 取值来自设计稿 docs/desgin/index.html（Apple 风格、毛玻璃）：这里把样式表
// 翻译为原生 UI 的色板与主题。页面只允许使用这里的令牌，不得出现颜色字面量。
package theme

import (
	mygoui "github.com/egoist/mygo/ui"
)

// 主题模式。与设置中的 theme_mode 取值一致。
const (
	ModeSystem = "system"
	ModeLight  = "light"
	ModeDark   = "dark"
)

// 尺寸令牌，单位 DIP。
const (
	// RadiusCard 是卡片的圆角。
	RadiusCard float32 = 16
	// RadiusHero 是首屏卡片的圆角。
	RadiusHero float32 = 18
	// RadiusChip 是标签与延迟胶囊的圆角。
	RadiusChip float32 = 8
	// TopbarHeight 是顶部工具栏高度。
	TopbarHeight float32 = 54
	// TabbarHeight 是标签栏高度。
	TabbarHeight float32 = 46
	// ToolbarHeight 是页面工具条高度。
	ToolbarHeight float32 = 48
	// PagePaddingX 与 PagePaddingY 是内容区内边距。
	PagePaddingX float32 = 22
	PagePaddingY float32 = 18
)

// Palette 是一套浅色或深色的设计令牌。
type Palette struct {
	// Dark 表示这是深色方案。
	Dark bool

	// Window 是窗口底色，材质半透明时透出桌面。
	Window mygoui.Color
	// Topbar 是顶部工具栏底色。
	Topbar mygoui.Color
	// Tabbar 是标签栏底色。
	Tabbar mygoui.Color
	// Content 是内容区底色。
	Content mygoui.Color

	// Card 是卡片底色。
	Card mygoui.Color
	// CardSolid 是不透明卡片底色，用于需要压住下层内容的吸附组头。
	CardSolid mygoui.Color
	// CardHighlight 是卡片顶部的高光。
	CardHighlight mygoui.Color
	// CardBorder 是卡片描边。
	CardBorder mygoui.Color
	// Separator 是分隔线。
	Separator mygoui.Color
	// Fill 是控件底色。
	Fill mygoui.Color
	// FillStrong 是控件的按下态底色。
	FillStrong mygoui.Color

	// Text 是主文本色。
	Text mygoui.Color
	// TextMuted 是次要文本色。
	TextMuted mygoui.Color
	// TextFaint 是弱化提示色。
	TextFaint mygoui.Color

	// Accent 是主色。
	Accent mygoui.Color
	// AccentSoft 是主色的浅底。
	AccentSoft mygoui.Color
	// AccentBorder 是主色的描边色。
	AccentBorder mygoui.Color
	// AccentPressed 是主色按钮的按下态。
	AccentPressed mygoui.Color
	// AccentText 是主色之上的文字色。
	AccentText mygoui.Color

	// Blue 是辅助蓝，用于中性强调。
	Blue mygoui.Color
	// Purple 是辅助紫，用于渐变与上传曲线。
	Purple mygoui.Color

	// Green 表示正常与在线。
	Green mygoui.Color
	// GreenSoft 是 Green 的浅底。
	GreenSoft mygoui.Color
	// GreenText 是 Green 浅底上的文字色。
	GreenText mygoui.Color
	// Orange 表示需要留意。
	Orange mygoui.Color
	// OrangeSoft 是 Orange 的浅底。
	OrangeSoft mygoui.Color
	// OrangeText 是 Orange 浅底上的文字色。
	OrangeText mygoui.Color
	// Red 表示错误与不可用。
	Red mygoui.Color
	// RedSoft 是 Red 的浅底。
	RedSoft mygoui.Color
	// RedText 是 Red 浅底上的文字色。
	RedText mygoui.Color

	// HeroFrom 是首屏卡片渐变的起点色。
	HeroFrom mygoui.Color
	// HeroMid 是首屏卡片渐变的中段色。
	HeroMid mygoui.Color
	// HeroTo 是首屏卡片渐变的终点色。
	HeroTo mygoui.Color

	// ChartDown 是下载曲线的线色。
	ChartDown mygoui.Color
	// ChartDownTop 是下载曲线的填充顶色。
	ChartDownTop mygoui.Color
	// ChartUp 是上传曲线的线色。
	ChartUp mygoui.Color
	// ChartUpTop 是上传曲线的填充顶色。
	ChartUpTop mygoui.Color

	// RingTrack 是环形进度的底环。
	RingTrack mygoui.Color
	// Shadow 是卡片阴影色。
	Shadow mygoui.Color
	// GlowBlue 是首屏卡片左上角的冷色光晕。
	GlowBlue mygoui.Color
	// GlowWarm 是首屏卡片右下角的暖色光晕。
	GlowWarm mygoui.Color
}

// LightPalette 返回浅色方案的不透明色板。
func LightPalette() Palette {
	return Palette{
		Dark: false,

		Window:  mygoui.Hex("#f5f5f7"),
		Topbar:  mygoui.Hex("#ffffff"),
		Tabbar:  mygoui.Hex("#fbfbfd"),
		Content: mygoui.Hex("#fafafc"),

		Card:          mygoui.Hex("#ffffff"),
		CardSolid:     mygoui.Hex("#ffffff"),
		CardHighlight: mygoui.RGBA(255, 255, 255, 0.90),
		CardBorder:    mygoui.RGBA(60, 60, 67, 0.10),
		Separator:     mygoui.RGBA(60, 60, 67, 0.10),
		Fill:          mygoui.RGBA(120, 120, 128, 0.11),
		FillStrong:    mygoui.RGBA(120, 120, 128, 0.20),

		Text:      mygoui.Hex("#1d1d1f"),
		TextMuted: mygoui.RGBA(60, 60, 67, 0.62),
		TextFaint: mygoui.RGBA(60, 60, 67, 0.34),

		Accent:        mygoui.Hex("#007aff"),
		AccentSoft:    mygoui.RGBA(0, 122, 255, 0.12),
		AccentBorder:  mygoui.RGBA(0, 122, 255, 0.35),
		AccentPressed: mygoui.Hex("#0062cc"),
		AccentText:    mygoui.Hex("#ffffff"),

		Blue:   mygoui.Hex("#007aff"),
		Purple: mygoui.Hex("#af52de"),

		Green:      mygoui.Hex("#34c759"),
		GreenSoft:  mygoui.RGBA(52, 199, 89, 0.14),
		GreenText:  mygoui.Hex("#1d8a3a"),
		Orange:     mygoui.Hex("#ff9500"),
		OrangeSoft: mygoui.RGBA(255, 149, 0, 0.14),
		OrangeText: mygoui.Hex("#b26a00"),
		Red:        mygoui.Hex("#ff3b30"),
		RedSoft:    mygoui.RGBA(255, 59, 48, 0.14),
		RedText:    mygoui.Hex("#c0271e"),

		HeroFrom: mygoui.RGBA(0, 122, 255, 0.10),
		HeroMid:  mygoui.RGBA(175, 82, 222, 0.08),
		HeroTo:   mygoui.RGBA(255, 149, 0, 0.06),

		ChartDown:    mygoui.Hex("#007aff"),
		ChartDownTop: mygoui.RGBA(0, 122, 255, 0.28),
		ChartUp:      mygoui.Hex("#af52de"),
		ChartUpTop:   mygoui.RGBA(175, 82, 222, 0.26),

		RingTrack: mygoui.RGBA(60, 60, 67, 0.12),
		Shadow:    mygoui.RGBA(0, 0, 0, 0.10),
		GlowBlue:  mygoui.RGBA(0, 122, 255, 0.12),
		GlowWarm:  mygoui.RGBA(255, 149, 0, 0.10),
	}
}

// DarkPalette 返回深色方案的不透明色板。
//
// 与 LightPalette 结构一致、仅取值不同；合并两者会牺牲可读性。
func DarkPalette() Palette {
	return Palette{
		Dark: true,

		Window:  mygoui.Hex("#141416"),
		Topbar:  mygoui.Hex("#1f1f22"),
		Tabbar:  mygoui.Hex("#1b1b1e"),
		Content: mygoui.Hex("#1a1a1d"),

		Card:          mygoui.Hex("#26262a"),
		CardSolid:     mygoui.Hex("#26262a"),
		CardHighlight: mygoui.RGBA(255, 255, 255, 0.08),
		CardBorder:    mygoui.RGBA(255, 255, 255, 0.09),
		Separator:     mygoui.RGBA(255, 255, 255, 0.10),
		Fill:          mygoui.RGBA(120, 120, 128, 0.26),
		FillStrong:    mygoui.RGBA(120, 120, 128, 0.42),

		Text:      mygoui.Hex("#f5f5f7"),
		TextMuted: mygoui.RGBA(235, 235, 245, 0.62),
		TextFaint: mygoui.RGBA(235, 235, 245, 0.32),

		Accent:        mygoui.Hex("#0a84ff"),
		AccentSoft:    mygoui.RGBA(10, 132, 255, 0.22),
		AccentBorder:  mygoui.RGBA(10, 132, 255, 0.45),
		AccentPressed: mygoui.Hex("#0068d6"),
		AccentText:    mygoui.Hex("#ffffff"),

		Blue:   mygoui.Hex("#0a84ff"),
		Purple: mygoui.Hex("#bf5af2"),

		Green:      mygoui.Hex("#30d158"),
		GreenSoft:  mygoui.RGBA(48, 209, 88, 0.20),
		GreenText:  mygoui.Hex("#5fe07f"),
		Orange:     mygoui.Hex("#ff9f0a"),
		OrangeSoft: mygoui.RGBA(255, 159, 10, 0.20),
		OrangeText: mygoui.Hex("#ffb340"),
		Red:        mygoui.Hex("#ff453a"),
		RedSoft:    mygoui.RGBA(255, 69, 58, 0.20),
		RedText:    mygoui.Hex("#ff6961"),

		HeroFrom: mygoui.RGBA(10, 132, 255, 0.16),
		HeroMid:  mygoui.RGBA(191, 90, 242, 0.12),
		HeroTo:   mygoui.RGBA(255, 159, 10, 0.08),

		ChartDown:    mygoui.Hex("#0a84ff"),
		ChartDownTop: mygoui.RGBA(10, 132, 255, 0.30),
		ChartUp:      mygoui.Hex("#bf5af2"),
		ChartUpTop:   mygoui.RGBA(191, 90, 242, 0.28),

		RingTrack: mygoui.RGBA(255, 255, 255, 0.12),
		Shadow:    mygoui.RGBA(0, 0, 0, 0.55),
		GlowBlue:  mygoui.RGBA(10, 132, 255, 0.18),
		GlowWarm:  mygoui.RGBA(255, 159, 10, 0.12),
	}
}

// glass 把色板转为半透明版本，供窗口使用系统材质时叠在材质之上。
func glass(p Palette) Palette {
	blend := func(c mygoui.Color, alpha float32) mygoui.Color {
		return mygoui.RGBA(c.R, c.G, c.B, alpha)
	}

	p.Window = blend(p.Window, 0.55)
	p.Topbar = blend(p.Topbar, 0.42)
	p.Tabbar = blend(p.Tabbar, 0.30)
	p.Content = blend(p.Content, 0.42)
	p.Card = blend(p.Card, 0.62)
	p.CardSolid = mygoui.RGBA(p.CardSolid.R, p.CardSolid.G, p.CardSolid.B, 1)
	return p
}

// PaletteFor 返回当前上下文应使用的色板。
//
// 窗口使用系统材质时返回半透明版本，否则保持不透明——后者在 Linux 与
// Windows 上更可靠，也避免了「透出桌面」导致的文字对比度问题。
func PaletteFor(c *mygoui.Context) Palette {
	p := LightPalette()
	if c.Theme().Dark {
		p = DarkPalette()
	}
	if c.Vibrancy() {
		p = glass(p)
	}
	return p
}

// Light 返回浅色方案的 UI 主题。
func Light() *mygoui.Theme {
	p := LightPalette()
	t := *mygoui.LightTheme()
	t.Background = p.Content
	t.Surface = p.Card
	t.SurfaceHover = p.Fill
	t.SurfacePressed = p.FillStrong
	t.Border = p.CardBorder
	t.Text = p.Text
	t.TextMuted = p.TextMuted
	t.Accent = p.Accent
	t.AccentText = p.AccentText
	t.Danger = p.Red
	t.Warning = p.Orange
	t.Success = p.Green
	t.Selection = p.AccentSoft
	t.Radius = RadiusChip
	return &t
}

// Dark 返回深色方案的 UI 主题。
func Dark() *mygoui.Theme {
	p := DarkPalette()
	t := *mygoui.DarkTheme()
	t.Background = p.Content
	t.Surface = p.Card
	t.SurfaceHover = p.Fill
	t.SurfacePressed = p.FillStrong
	t.Border = p.CardBorder
	t.Text = p.Text
	t.TextMuted = p.TextMuted
	t.Accent = p.Accent
	t.AccentText = p.AccentText
	t.Danger = p.Red
	t.Warning = p.Orange
	t.Success = p.Green
	t.Selection = p.AccentSoft
	t.Radius = RadiusChip
	return &t
}

// Apply 按 mode 设置窗口主题。system 表示跟随桌面外观。
func Apply(c *mygoui.Context, mode string) {
	switch mode {
	case ModeLight:
		c.SetTheme(Light())
	case ModeDark:
		c.SetTheme(Dark())
	default:
		// 跟随系统：使用框架按桌面外观构造的主题，只覆盖设计令牌。
		t := *c.Theme()
		p := LightPalette()
		if t.Dark {
			p = DarkPalette()
		}
		t.Background = p.Content
		t.Surface = p.Card
		t.Border = p.CardBorder
		t.Text = p.Text
		t.TextMuted = p.TextMuted
		t.Accent = p.Accent
		t.AccentText = p.AccentText
		t.Danger = p.Red
		t.Warning = p.Orange
		t.Success = p.Green
		t.Radius = RadiusChip
		c.SetTheme(&t)
	}
}
