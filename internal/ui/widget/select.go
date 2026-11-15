package widget

import (
	mygoui "github.com/egoist/mygo/ui"

	"github.com/myclash/myclash/internal/ui/theme"
)

// FieldSelect 返回设计稿里的下拉字段：28 DIP 高、7 DIP 圆角、内嵌浅底，
// 触发器内容由调用方用 Trigger.Children 填充。
//
// 只负责触发器的外观；选项与浮层由调用方按同一套令牌继续构建。
func FieldSelect[T comparable](
	c *mygoui.Context, p theme.Palette, selected *T,
) mygoui.SelectParts[T] {
	sel := mygoui.SelectBase(c, selected)
	sel.Trigger.
		Height(theme.ControlHeight).
		Padding(0, 9).
		Radius(theme.RadiusButton).
		Gap(theme.SpaceXS).
		AlignItems(mygoui.Center).
		FillWidth().
		Background(p.CardSubtle).
		Border(1, p.CardBorder).
		InsetShadow(0, 1, 0, 0, p.CardHighlight)
	if sel.Trigger.Hovered() {
		sel.Trigger.Background(p.CardHover)
	}
	return sel
}

// SelectPanel 给下拉浮层套上设计稿的玻璃面板：圆角、细边、内高光与外阴影。
func SelectPanel(panel mygoui.Element, p theme.Palette, width float32) {
	panel.Width(width).
		MaxHeight(330).
		Padding(6).
		Radius(theme.RadiusPopover).
		Background(p.CardSolid).
		Border(1, p.CardBorder).
		InsetShadow(0, 1, 0, 0, p.CardHighlight).
		Shadow(0, 6, 18, 0, p.ShadowSoft).
		Shadow(0, 18, 48, 0, p.Shadow)
}

// SelectHead 返回浮层顶部的小标题。
func SelectHead(c *mygoui.Context, p theme.Palette, text string) mygoui.Element {
	return mygoui.Text(c, text).
		FontSize(theme.TextEyebrow).
		FontWeight(600).
		LetterSpacing(0.42).
		TextColor(p.TextMuted).
		SingleLine().
		Padding(6, 8, 8, 8)
}

// SelectFoot 返回浮层底部的说明文字。
func SelectFoot(c *mygoui.Context, p theme.Palette, text string) mygoui.Element {
	return mygoui.Text(c, text).
		FontSize(theme.TextEyebrow).
		TextColor(p.TextMuted).
		Lines(0, 3).
		Padding(7, 8, 5, 8)
}

// MenuAction 返回浮层底部的一行动作按钮，如「查看全部节点」「测速本组」。
func MenuAction(c *mygoui.Context, p theme.Palette, label string) mygoui.Element {
	b := mygoui.ButtonBase(c).
		Height(theme.ControlHeight).
		Radius(theme.RadiusButton).
		Center().
		Margin(theme.SpaceTiny, 0, 0, 0).
		Transition(mygoui.ElementTransition{Duration: ColorFade, Colors: true})
	bg := p.Fill
	if b.Hovered() {
		bg = p.FillStrong
	}
	b.Background(bg)
	b.Children(func() {
		mygoui.Text(c, label).
			FontSize(theme.TextSmall).
			FontWeight(500).
			TextColor(p.AccentInk).
			SingleLine()
	})
	return b
}

// TypeBadge 返回策略组类型的彩色徽标，如「手动」「自动」。
func TypeBadge(
	c *mygoui.Context, p theme.Palette, text string, fg, bg mygoui.Color,
) mygoui.Element {
	return mygoui.Row(c).
		Height(theme.TypeBadgeHeight).
		Padding(0, 6).
		Radius(theme.RadiusTag).
		Center().
		Background(bg).
		Children(func() {
			mygoui.Text(c, text).
				FontSize(theme.TextEyebrow).
				FontWeight(600).
				TextColor(fg).
				SingleLine()
		})
}
