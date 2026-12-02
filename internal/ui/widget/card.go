// Package widget 提供跨页面复用的视觉控件。
//
// 控件只负责画；状态由调用方从 app.Snapshot 读出后传入。颜色一律来自
// theme.Palette，不出现颜色字面量；尺寸取 theme 的同名令牌，与设计稿
// docs/desgin/index.html 的样式表一一对应。
package widget

import (
	mygoui "github.com/egoist/mygo/ui"
	ggbadge "github.com/kevintao/goglass/components/badge"
	ggcard "github.com/kevintao/goglass/components/card"
	ggseparator "github.com/kevintao/goglass/components/separator"

	"github.com/myclash/myclash/internal/ui/theme"
)

// Card 返回按当前组件风格渲染的玻璃卡片；开启「减少透明度」时回退不透明卡片底色。
func Card(c *mygoui.Context, p theme.Palette) mygoui.Element {
	if p.Card == p.CardSolid {
		return mygoui.Column(c).
			Padding(theme.SpaceL).Gap(theme.SpaceM).
			Radius(theme.RadiusCard).Background(p.Card).Border(1, p.CardBorder)
	}
	return ggcard.New(c, cardSkin(p)).
		Padding(theme.SpaceL).
		Gap(theme.SpaceM)
}

// CardTitled 返回带小标题的玻璃卡片。
func CardTitled(c *mygoui.Context, p theme.Palette, title string, fn func()) mygoui.Element {
	return Card(c, p).Children(func() {
		if title != "" {
			SectionTitle(c, p, title)
		}
		fn()
	})
}

// Boxed 返回无内边距的玻璃分区容器；开启「减少透明度」时回退不透明卡片底色。
func Boxed(c *mygoui.Context, p theme.Palette) mygoui.Element {
	if p.Card == p.CardSolid {
		return mygoui.Column(c).
			Radius(theme.RadiusBox).Background(p.Card).Border(1, p.CardBorder)
	}
	return ggcard.New(c, cardSkin(p)).Element
}

// cardSkin 返回匹配当前材质风格的卡片选项。
func cardSkin(p theme.Palette) ggcard.Option {
	switch p.GlassStyle {
	case "solid":
		return ggcard.Solid(true)
	case "lens":
		return ggcard.Lens(true)
	default:
		return ggcard.Liquid(true)
	}
}

// badgeSkin 返回匹配当前材质风格的徽标选项。
func badgeSkin(p theme.Palette) ggbadge.Option {
	if p.Card == p.CardSolid {
		return ggbadge.Solid(true)
	}
	switch p.GlassStyle {
	case "solid":
		return ggbadge.Solid(true)
	case "lens":
		return ggbadge.Lens(true)
	default:
		return ggbadge.Liquid(true)
	}
}

// SectionTitle 返回分区标题：小号、加大字距、弱化颜色。
func SectionTitle(c *mygoui.Context, p theme.Palette, text string) mygoui.Element {
	return mygoui.Text(c, text).
		FontSize(theme.TextMicro).
		FontWeight(600).
		LetterSpacing(0.4).
		TextColor(p.TextMuted).
		SingleLine().
		Padding(0, 3, theme.SpaceS, 3)
}

// Badge 返回按当前组件风格渲染的计数徽标，用在策略组头与分区标题旁。
func Badge(c *mygoui.Context, p theme.Palette, text string) mygoui.Element {
	return ggbadge.New(c, text, ggbadge.Secondary, ggbadge.SM, badgeSkin(p)).Element
}

// Divider 返回一条 goglass 玻璃发丝分隔线，用作行与行之间、工具条与内容之间的界线。
func Divider(c *mygoui.Context, _ theme.Palette) mygoui.Element {
	return ggseparator.New(c).Element
}

// ActiveDot 返回「当前项」圆点：实心点外带一圈同色光圈。
func ActiveDot(c *mygoui.Context, p theme.Palette) mygoui.Element {
	return mygoui.Box(c).
		Size(7, 7).
		Radius(4).
		Background(p.Accent).
		Shadow(0, 0, 0, 3, p.DotRing)
}
