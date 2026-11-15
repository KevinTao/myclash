// Package widget 提供跨页面复用的视觉控件。
//
// 控件只负责画；状态由调用方从 app.Snapshot 读出后传入。颜色一律来自
// theme.Palette，不出现颜色字面量；尺寸取 theme 的同名令牌，与设计稿
// docs/desgin/index.html 的样式表一一对应。
package widget

import (
	mygoui "github.com/egoist/mygo/ui"

	"github.com/myclash/myclash/internal/ui/theme"
)

// Card 返回设计稿里的玻璃卡片：圆角、细边、内侧顶光，外加两层外阴影。
//
// 阴影分两层——贴边的一层勾出轮廓，铺开的一层给浮起感；只有一层的卡片
// 在浅色底上会显得发灰。
func Card(c *mygoui.Context, p theme.Palette) mygoui.Element {
	return mygoui.Column(c).
		Padding(theme.SpaceL).
		Gap(theme.SpaceM).
		Radius(theme.RadiusCard).
		Background(p.Card).
		Border(1, p.CardBorder).
		InsetShadow(0, 1, 0, 0, p.CardHighlight).
		Shadow(0, 1, 2, 0, p.ShadowSoft).
		Shadow(0, 10, 28, 0, p.ShadowDeep)
}

// CardTitled 返回带小标题的卡片。
func CardTitled(c *mygoui.Context, p theme.Palette, title string, fn func()) mygoui.Element {
	return Card(c, p).Children(func() {
		if title != "" {
			SectionTitle(c, p, title)
		}
		fn()
	})
}

// Boxed 返回分区容器：订阅列表、设置组这类「一张卡装多行」的容器。
//
// 行与行之间靠分隔线断开，容器本身不再留内边距，行的左右内边距由行自己给，
// 悬停底色才能铺满整行。
func Boxed(c *mygoui.Context, p theme.Palette) mygoui.Element {
	return mygoui.Column(c).
		Radius(theme.RadiusBox).
		Background(p.Card).
		Border(1, p.CardBorder).
		InsetShadow(0, 1, 0, 0, p.CardHighlight).
		Shadow(0, 1, 2, 0, p.ShadowSoft).
		Shadow(0, 10, 28, 0, p.ShadowDeep)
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

// Badge 返回计数徽标，用在策略组头与分区标题旁。
func Badge(c *mygoui.Context, p theme.Palette, text string) mygoui.Element {
	return mygoui.Row(c).
		Height(19).
		Padding(0, 7).
		Radius(theme.RadiusBadge).
		Center().
		Background(p.Fill).
		Children(func() {
			mygoui.Text(c, text).
				FontSize(theme.TextMicro).
				FontWeight(600).
				TextColor(p.TextMuted).
				SingleLine()
		})
}

// Divider 返回一条 1 DIP 的分隔线，用作行与行之间、工具条与内容之间的界线。
func Divider(c *mygoui.Context, p theme.Palette) mygoui.Element {
	return mygoui.Box(c).Height(1).Background(p.Separator)
}

// ActiveDot 返回「当前项」圆点：实心点外带一圈同色光圈。
func ActiveDot(c *mygoui.Context, p theme.Palette) mygoui.Element {
	return mygoui.Box(c).
		Size(7, 7).
		Radius(4).
		Background(p.Accent).
		Shadow(0, 0, 0, 3, p.DotRing)
}
