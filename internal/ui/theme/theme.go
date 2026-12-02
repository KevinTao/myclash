// Package theme 定义界面的设计令牌与主题。
//
// 取值来自设计稿 docs/desgin/index.html（Apple 风格、毛玻璃）：这里把样式表
// 翻译为原生 UI 的色板与主题。页面只允许使用这里的令牌，不得出现颜色字面量。
package theme

import (
	mygoui "github.com/egoist/mygo/ui"
)

// 尺寸令牌，单位 DIP。数值取自设计稿 docs/desgin/index.html 的样式表；
// 同名组件在页面与对话框里必须用同一档。
const (
	// RadiusHero 是首屏卡片的圆角。
	RadiusHero float32 = 18
	// RadiusCard 是流量卡与配置卡的圆角。
	RadiusCard float32 = 16
	// RadiusBox 是分区容器（订阅列表）的圆角。
	RadiusBox float32 = 13
	// RadiusRow 是列表行与胶囊容器的圆角。
	RadiusRow float32 = 8
	// RadiusPopover 是下拉菜单浮层的圆角。
	RadiusPopover float32 = 12
	// RadiusButton 是按钮的圆角。
	RadiusButton float32 = 7
	// RadiusPill 是胶囊标签的圆角。
	RadiusPill float32 = 11
	// RadiusBadge 是计数徽标的圆角。
	RadiusBadge float32 = 6
	// RadiusTag 是表格里规则类型这类等宽标签的圆角。
	RadiusTag float32 = 5
	// RadiusTile 是 34 DIP 图标块的圆角。
	RadiusTile float32 = 9

	// TopbarHeight 是顶部工具栏高度。
	TopbarHeight float32 = 54
	// TabbarHeight 是标签栏高度。
	TabbarHeight float32 = 46
	// ToolbarHeight 是页面工具条高度。
	ToolbarHeight float32 = 48
	// ControlHeight 是按钮与输入框的高度。
	ControlHeight float32 = 28
	// TabHeight 是标签按钮的高度。
	TabHeight float32 = 30
	// SegmentHeight 是分段控件里一段的高度。
	SegmentHeight float32 = 22
	// SegmentHeightLarge 是首页快捷控制里分段控件一段的高度，比工具条高一档。
	SegmentHeightLarge float32 = 24
	// TypeBadgeHeight 是策略组类型徽标的高度。
	TypeBadgeHeight float32 = 18
	// ChartHeight 是首页图表卡里图表区的高度。
	ChartHeight float32 = 132
	// PillHeight 是胶囊标签的高度。
	PillHeight float32 = 21
	// NodeRowHeight 是节点行的高度。
	NodeRowHeight float32 = 34

	// ProxiesRailWidth 是代理页左侧组总览的宽度。
	ProxiesRailWidth float32 = 248
	// ProxiesNarrowWidth 是组栏降级为头部下拉的内容宽阈值：页面内容宽
	// （窗口宽减去左右内边距）小于它时不再占用 248 DIP 画组栏。
	ProxiesNarrowWidth float32 = 760
	// ProxiesGroupRowHeight 是组总览单行高度。
	ProxiesGroupRowHeight float32 = 44
	// ProxiesHeaderHeight 是右侧工作台头部高度。
	ProxiesHeaderHeight float32 = 64
	// ProxiesCardMinWidth 是节点卡片在常规窗口下的最小宽度。
	ProxiesCardMinWidth float32 = 200
	// ProxiesCardNarrowMinWidth 是窄窗下卡片实际可收缩到的下限。
	// 900 宽窗口减去页面内边距、组栏与两栏间距只剩 592，按 200 排不下
	// 三列；184 是保持三列且不横向溢出的下限（572 = 3×184 + 2×10）。
	ProxiesCardNarrowMinWidth float32 = 184
	// ProxiesCardGap 是节点卡片之间的间距。
	ProxiesCardGap float32 = 10
	// ProxiesCardDetailedHeight 是详细密度卡片的高度。
	ProxiesCardDetailedHeight float32 = 60
	// ProxiesCardCompactHeight 是紧凑密度卡片的高度。
	ProxiesCardCompactHeight float32 = 36
	// PathbarHeight 是代理页当前链路条的高度。
	PathbarHeight float32 = 40

	// TableHeaderHeight 是表格表头的高度。
	TableHeaderHeight float32 = 30
	// TableRowHeight 是表格数据行的高度。
	TableRowHeight float32 = 32
	// TablePaddingX 是表头与数据行的左右内边距。
	TablePaddingX float32 = 15
	// TableColumnGap 是表格列与列之间的间距。
	TableColumnGap float32 = 12
	// TableHeaderTracking 是表头大写字距，对应设计稿的 0.03em。
	TableHeaderTracking float32 = 0.35
	// ListGlassClarity 是列表/表格玻璃面板的澄清度：0 是磨砂材质，
	// 1 是几乎透明。表格文字密，取中间偏低的一档，让背景透出但保住对比度。
	ListGlassClarity float32 = 0.30

	// PagePaddingX 与 PagePaddingY 是内容区内边距。
	PagePaddingX float32 = 22
	PagePaddingY float32 = 18
	// PagePaddingBottom 是内容区底部留白，比顶部更松，滚动到底不贴边。
	PagePaddingBottom float32 = 40
)

// 间距刻度，单位 DIP。成对出现的内外边距与间隙都取自这里，避免魔法数字。
const (
	// SpaceHair 用于标题与紧随其后的副标题之间。
	SpaceHair float32 = 2
	// SpaceTiny 用于同一控件内紧邻的两段文字之间。
	SpaceTiny float32 = 4
	// SpaceXS 用于同一行内紧邻元素之间。
	SpaceXS float32 = 6
	// SpaceS 用于图标与文字、按钮之间。
	SpaceS float32 = 8
	// SpaceM 用于卡片内小节之间。
	SpaceM float32 = 12
	// SpaceL 用于卡片内边距与卡片之间。
	SpaceL float32 = 16
	// SpaceXL 用于内容区左右内边距与页面级分隔。
	SpaceXL float32 = 22
	// Space2XL 用于需要比页面留白更松的独立区块。
	Space2XL float32 = 28
	// Space3XL 用于区块之间的最大间隔。
	Space3XL float32 = 36
)

// 字号令牌，单位 DIP。档位与设计稿一致：眉标、元信息、说明、控件、行文、
// 标题、数值，各有固定用途，页面不再自选字号。
const (
	// TextEyebrow 是眉标与图表刻度。
	TextEyebrow float32 = 10.5
	// TextMicro 是胶囊、小节说明与辅助信息。
	TextMicro float32 = 11
	// TextSmall 是分段控件、说明文字与摘要。
	TextSmall float32 = 11.5
	// TextBody 是按钮、搜索框与正文。
	TextBody float32 = 12.5
	// TextRow 是列表行、页面标题与卡片标题。
	TextRow float32 = 13
	// TextValue 是概览数值。
	TextValue float32 = 17
	// TextHero 是页首主标题。
	TextHero float32 = 19
	// TextMetric 是流量数值。
	TextMetric float32 = 20
	// TextRing 是延迟环中央的数值。
	TextRing float32 = 21
	// TextTitle 是对话框标题与空态标题。
	TextTitle float32 = 17
)

// FontMono 是等宽字体族。表格里的规则类型与匹配内容用它对齐，
// 与设计稿的 --mono 一致；按平台顺序回退，缺字体时仍有可读的等宽效果。
const FontMono = "SF Mono, Menlo, Consolas, monospace"

// Radii 返回四角同值的圆角数组，供 Painter 的 FillRadii 直接使用。
func Radii(r float32) [4]float32 { return [4]float32{r, r, r, r} }

// Shade 返回压暗 t 比例的 c，用于填充色之上的悬停、按下与危险底色。
//
// 只改变亮度不改变色相：同一枚按钮在三种状态之间换色时不会偏色，白色文字
// 在其上的对比度也只升不降。
func Shade(c mygoui.Color, t float32) mygoui.Color {
	if t <= 0 {
		return c
	}
	return c.Mix(mygoui.RGBA(0, 0, 0, 1), t)
}

// DarkPalette 返回不透明的深色色板。
func DarkPalette() Palette {
	var p Palette
	darkChrome(&p)
	darkAccents(&p)
	darkEffects(&p)
	return p
}

// darkChrome 填充深色的容器、卡片与文字颜色。
func darkChrome(p *Palette) {
	p.Window = mygoui.Hex("#141416")
	p.Topbar = mygoui.Hex("#1f1f22")
	p.Tabbar = mygoui.Hex("#1b1b1e")
	p.Content = mygoui.Hex("#1a1a1d")
	p.Toolbar = mygoui.RGBA(30, 30, 34, 0.18)

	p.Card = mygoui.Hex("#26262a")
	p.CardSubtle = mygoui.RGBA(255, 255, 255, 0.07)
	p.CardHover = mygoui.RGBA(255, 255, 255, 0.13)
	p.CardSolid = mygoui.Hex("#26262a")
	p.CardHighlight = mygoui.RGBA(255, 255, 255, 0.08)
	p.CardBorder = mygoui.RGBA(255, 255, 255, 0.09)
	p.Separator = mygoui.RGBA(255, 255, 255, 0.10)
	p.Fill = mygoui.RGBA(120, 120, 128, 0.26)
	p.FillStrong = mygoui.RGBA(120, 120, 128, 0.42)

	p.Text = mygoui.Hex("#f5f5f7")
	p.TextMuted = mygoui.RGBA(235, 235, 245, 0.62)
	p.TextFaint = mygoui.RGBA(235, 235, 245, 0.44)
}

// darkAccents 填充深色的强调色、语义色与首屏渐变。
func darkAccents(p *Palette) {
	p.Accent = mygoui.Hex("#0a84ff")
	p.AccentSoft = mygoui.RGBA(10, 132, 255, 0.22)
	p.AccentBorder = mygoui.RGBA(10, 132, 255, 0.45)
	p.AccentPressed = mygoui.Hex("#0068d6")
	p.AccentInk = mygoui.Hex("#62b0ff")
	p.AccentText = mygoui.Hex("#ffffff")
	p.PrimaryFrom = mygoui.Hex("#1a8cff")
	p.PrimaryTo = mygoui.Hex("#0077ed")

	p.Blue = mygoui.Hex("#0a84ff")
	p.Purple = mygoui.Hex("#bf5af2")
	p.PurpleSoft = mygoui.RGBA(191, 90, 242, 0.18)
	p.PurpleText = mygoui.Hex("#d18cff")

	p.Green = mygoui.Hex("#30d158")
	p.GreenSoft = mygoui.RGBA(48, 209, 88, 0.20)
	p.GreenText = mygoui.Hex("#5fe07f")
	p.Orange = mygoui.Hex("#ff9f0a")
	p.OrangeSoft = mygoui.RGBA(255, 159, 10, 0.20)
	p.OrangeText = mygoui.Hex("#ffb340")
	p.Red = mygoui.Hex("#ff453a")
	p.RedSoft = mygoui.RGBA(255, 69, 58, 0.20)
	p.RedText = mygoui.Hex("#ff7a72")

	p.HeroFrom = mygoui.RGBA(10, 132, 255, 0.16)
	p.HeroMid = mygoui.RGBA(191, 90, 242, 0.12)
	p.HeroTo = mygoui.RGBA(255, 159, 10, 0.08)

	p.ChartDown = mygoui.Hex("#0a84ff")
	p.ChartDownTop = mygoui.RGBA(10, 132, 255, 0.30)
	p.ChartUp = mygoui.Hex("#bf5af2")
	p.ChartUpTop = mygoui.RGBA(191, 90, 242, 0.28)
}

// darkEffects 填充深色的阴影、光效、分段与文档图标渐变。
func darkEffects(p *Palette) {
	p.RingTrack = mygoui.RGBA(255, 255, 255, 0.10)
	p.Shadow = mygoui.RGBA(0, 0, 0, 0.55)
	p.ShadowSoft = mygoui.RGBA(0, 0, 0, 0.15)
	p.ShadowDeep = mygoui.RGBA(0, 0, 0, 0.30)
	p.RimAlpha = 0.40
	p.BgFrom = mygoui.Hex("#151428")
	p.BgMid = mygoui.Hex("#14192b")
	p.BgTo = mygoui.Hex("#101d26")
	p.GlowBlue = mygoui.RGBA(42, 157, 255, 0.26)
	p.GlowPurple = mygoui.RGBA(168, 85, 247, 0.24)
	p.GlowTeal = mygoui.RGBA(20, 184, 166, 0.18)
	p.GlowWarm = mygoui.RGBA(99, 102, 241, 0.20)

	p.HeroInsetTop = mygoui.RGBA(255, 255, 255, 0.10)
	p.HeroInsetEdge = mygoui.RGBA(255, 255, 255, 0.04)
	p.HeroShadow = mygoui.RGBA(0, 0, 0, 0.30)

	p.TabFrom = mygoui.RGBA(84, 84, 90, 0.95)
	p.TabTo = mygoui.RGBA(70, 70, 76, 0.90)
	p.SegmentFrom = mygoui.RGBA(84, 84, 90, 1)
	p.SegmentTo = mygoui.RGBA(72, 72, 78, 0.90)

	p.GroupHeadFrom = mygoui.RGBA(255, 255, 255, 0.04)
	p.RowFrom = mygoui.RGBA(10, 132, 255, 0.18)
	p.RowTo = mygoui.RGBA(10, 132, 255, 0.06)
	p.DotRing = mygoui.RGBA(10, 132, 255, 0.24)

	p.DocBlueFrom = mygoui.Hex("#5e9eff")
	p.DocBlueTo = mygoui.Hex("#007aff")
	p.DocPurpleFrom = mygoui.Hex("#c77af5")
	p.DocPurpleTo = mygoui.Hex("#9b4dd6")
	p.DocGrayFrom = mygoui.Hex("#a3a3ab")
	p.DocGrayTo = mygoui.Hex("#7a7a82")
	p.DocOrangeFrom = mygoui.Hex("#ffc400")
	p.DocOrangeTo = mygoui.Hex("#f28b00")
}

// ListTheme 返回列表行使用的框架主题：选中行铺强调色浅底，而不是框架
// 默认的实心强调色，圆角交给外层玻璃面板裁切，避免行内出现圆角蓝块。
//
// 只在列表启用 Selected/Selection 时使用；其余控件仍跟着窗口主题。
func ListTheme(p Palette) *mygoui.Theme {
	t := Dark()
	t.Background = mygoui.Transparent
	t.Accent = p.AccentSoft
	t.InactiveAccent = p.AccentSoft
	t.AccentText = p.Text
	t.SurfaceHover = p.Fill
	t.Radius = 0
	return t
}

// style 把色板写进框架主题。
func style(t *mygoui.Theme, p Palette) {
	t.Background = p.Content
	t.Surface = p.Card
	t.SurfaceHover = p.Fill
	t.SurfacePressed = p.FillStrong
	t.Border = p.CardBorder
	t.Text = p.Text
	t.TextMuted = p.TextMuted
	t.Accent = p.Accent
	t.AccentHover = p.Accent
	t.AccentPressed = p.AccentPressed
	t.AccentText = p.AccentText
	t.Danger = p.Red
	t.Warning = p.Orange
	t.Success = p.Green
	t.Selection = p.AccentSoft
	t.Focus = p.Accent
	t.Scrollbar = p.TextFaint
	t.Radius = RadiusRow
	t.Spacing = 4
}

// Dark 返回深色方案的 UI 主题。
func Dark() *mygoui.Theme {
	t := *mygoui.DarkTheme()
	style(&t, DarkPalette())
	return &t
}

// Apply 为当前界面应用深色主题。
func Apply(c *mygoui.Context) {
	c.SetTheme(Dark())
}
