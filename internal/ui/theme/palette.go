package theme

import (
	mygoui "github.com/egoist/mygo/ui"
)

// Palette 保存深色界面的设计令牌。
type Palette struct {
	// GlassStyle 控制 goglass 组件材质风格：solid、liquid 或 lens。
	GlassStyle string
	// RimAlpha 控制首页卡片顶部语义微光描边的透明度强度。
	RimAlpha float32

	// Window 是窗口底色，材质半透明时透出桌面。
	Window mygoui.Color
	// Topbar 是顶部工具栏底色。
	Topbar mygoui.Color
	// Tabbar 是标签栏底色。
	Tabbar mygoui.Color
	// Content 是内容区底色。
	Content mygoui.Color
	// Toolbar 是页面工具条底色，叠在内容区之上。
	Toolbar mygoui.Color

	// Card 是卡片底色。
	Card mygoui.Color
	// CardSubtle 是卡片内嵌字段的底色，比卡片本身略深或略浅一档。
	CardSubtle mygoui.Color
	// CardHover 是卡片内嵌字段的悬停底色，两种外观下都比 CardSubtle 更亮。
	CardHover mygoui.Color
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
	// AccentInk 是浅底色（AccentSoft）上的强调文字色，对比度按正文要求选取。
	// Accent 本身只用于图标与描边。
	AccentInk mygoui.Color
	// AccentText 是主色之上的文字色。
	AccentText mygoui.Color
	// PrimaryFrom 是实心主按钮渐变的上端。
	PrimaryFrom mygoui.Color
	// PrimaryTo 是实心主按钮渐变的下端，也是悬停阴影的取色。
	PrimaryTo mygoui.Color

	// Blue 是辅助蓝，用于中性强调。
	Blue mygoui.Color
	// Purple 是辅助紫，用于渐变与上传曲线。
	Purple mygoui.Color
	// PurpleSoft 是 Purple 的浅底，用于负载均衡徽标。
	PurpleSoft mygoui.Color
	// PurpleText 是 Purple 浅底上的文字色。
	PurpleText mygoui.Color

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
	// Shadow 是浮层与控件阴影色。
	Shadow mygoui.Color
	// ShadowSoft 是卡片贴边的第一层外阴影。
	ShadowSoft mygoui.Color
	// ShadowDeep 是卡片铺开的第二层外阴影。
	ShadowDeep mygoui.Color

	// BgFrom 是窗口底布对角渐变的起点色。
	BgFrom mygoui.Color
	// BgMid 是窗口底布对角渐变的中段过渡色。
	BgMid mygoui.Color
	// BgTo 是窗口底布对角渐变的终点色。
	BgTo mygoui.Color

	// GlowBlue 是内容区右上角的冷蓝光晕。
	GlowBlue mygoui.Color
	// GlowPurple 是内容区左上角的紫罗兰光晕。
	GlowPurple mygoui.Color
	// GlowTeal 是内容区右下角的青绿光晕。
	GlowTeal mygoui.Color
	// GlowWarm 是内容区左下角的靛蓝/暖粉氛围光晕。
	GlowWarm mygoui.Color

	// HeroInsetTop 是首屏卡片顶部的内高光。
	HeroInsetTop mygoui.Color
	// HeroInsetEdge 是首屏卡片四周的描边光。
	HeroInsetEdge mygoui.Color
	// HeroShadow 是首屏卡片投下的有色阴影。
	HeroShadow mygoui.Color

	// TabFrom 是选中标签渐变底色的上端。
	TabFrom mygoui.Color
	// TabTo 是选中标签渐变底色的下端。
	TabTo mygoui.Color
	// SegmentFrom 是分段控件选中段渐变的上端。
	SegmentFrom mygoui.Color
	// SegmentTo 是分段控件选中段渐变的下端。
	SegmentTo mygoui.Color

	// GroupHeadFrom 是策略组头的顶部高光，向下淡出。
	GroupHeadFrom mygoui.Color
	// RowFrom 是选中节点行横向渐变的起点（强调色）。
	RowFrom mygoui.Color
	// RowTo 是选中节点行横向渐变的过渡色。
	RowTo mygoui.Color
	// DotRing 是「当前」圆点外的光圈。
	DotRing mygoui.Color

	// DocBlueFrom 是蓝色订阅图标渐变的上端。
	DocBlueFrom mygoui.Color
	// DocBlueTo 是蓝色订阅图标渐变的下端。
	DocBlueTo mygoui.Color
	// DocPurpleFrom 是紫色订阅图标渐变的上端。
	DocPurpleFrom mygoui.Color
	// DocPurpleTo 是紫色订阅图标渐变的下端。
	DocPurpleTo mygoui.Color
	// DocGrayFrom 是灰色订阅图标渐变的上端。
	DocGrayFrom mygoui.Color
	// DocGrayTo 是灰色订阅图标渐变的下端。
	DocGrayTo mygoui.Color
	// DocOrangeFrom 是橙色订阅图标渐变的上端。
	DocOrangeFrom mygoui.Color
	// DocOrangeTo 是橙色订阅图标渐变的下端。
	DocOrangeTo mygoui.Color
}

// glass 把色板转为半透明版本，供窗口使用系统材质时叠在材质之上。
func glass(p Palette) Palette {
	blend := func(c mygoui.Color, alpha float32) mygoui.Color {
		return mygoui.RGBA(c.R, c.G, c.B, alpha)
	}

	p.Window = blend(p.Window, 0.55)
	p.BgFrom = blend(p.BgFrom, 0.62)
	p.BgMid = blend(p.BgMid, 0.56)
	p.BgTo = blend(p.BgTo, 0.62)
	p.Topbar = blend(p.Topbar, 0.42)
	p.Tabbar = blend(p.Tabbar, 0.30)
	p.Content = blend(p.Content, 0.42)
	p.Card = blend(p.Card, 0.62)
	p.CardSolid = mygoui.RGBA(p.CardSolid.R, p.CardSolid.G, p.CardSolid.B, 1)
	return p
}

// GlassPalette 返回在系统材质之上使用的半透明色板。
//
// 窗口内容叠在系统材质上时调用它：容器与卡片底色转为半透明，让材质透出，
// 同时保持 Card 与 CardSolid 不同，使 goglass 的 solid/liquid/lens 材质选择
// 继续生效；不透明窗口应直接使用原始色板。
func GlassPalette(p Palette) Palette { return glass(p) }

// PaletteFor 返回当前上下文应使用的色板。
//
// 窗口使用系统材质时返回半透明版本，否则保持不透明——后者在 Linux 与
// Windows 上更可靠，也避免了「透出桌面」导致的文字对比度问题。
func PaletteFor(c *mygoui.Context) Palette {
	p := DarkPalette()
	if c.Vibrancy() {
		p = glass(p)
	}
	return p
}
