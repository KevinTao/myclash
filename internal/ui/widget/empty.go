package widget

import (
	mygoui "github.com/egoist/mygo/ui"

	"github.com/myclash/myclash/internal/ui/theme"
)

// EmptyState 返回居中的空态卡片；actions 可以为 nil。
//
// 空态是页面唯一的内容时，它就是页面的主视觉：标题、一句说明、一组动作，
// 上下留白比卡片内的间距更松，避免它看起来像一张没填完的表单。
func EmptyState(
	c *mygoui.Context, p theme.Palette, svg *mygoui.SVG,
	title, body string, width float32, actions func(),
) mygoui.Element {
	card := Card(c, p).
		Width(width).
		Padding(theme.SpaceXL+14, theme.SpaceXL+10).
		Gap(theme.SpaceL).
		AlignItems(mygoui.Center).
		TextAlign(mygoui.Center)
	card.Children(func() {
		IconTile(c, 52, 15, p.Accent, p.Purple, p.AccentText, svg, 24)
		mygoui.Text(c, title).
			FontSize(theme.TextTitle).
			FontWeight(600).
			TextColor(p.Text).
			TextAlign(mygoui.Center)
		if body != "" {
			mygoui.Text(c, body).
				FontSize(theme.TextBody).
				TextColor(p.TextMuted).
				TextAlign(mygoui.Center).
				MaxWidth(400).
				Lines(0, 3)
		}
		if actions != nil {
			mygoui.Row(c).Gap(theme.SpaceS).AlignItems(mygoui.Center).Children(actions)
		}
	})
	return card
}
