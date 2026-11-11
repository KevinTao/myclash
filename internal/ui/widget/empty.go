package widget

import (
	mygoui "github.com/egoist/mygo/ui"

	"github.com/myclash/myclash/internal/ui/theme"
)

// EmptyState 返回居中的空态卡片；actions 可以为 nil。
func EmptyState(
	c *mygoui.Context, p theme.Palette, svg *mygoui.SVG,
	title, body string, width float32, actions func(),
) mygoui.Element {
	card := Card(c, p).
		Width(width).
		Padding(36, 32).
		Gap(14).
		AlignItems(mygoui.Center).
		TextAlign(mygoui.Center)
	card.Children(func() {
		IconTile(c, 56, 16, p.Accent, p.Purple, p.AccentText, svg, 26)
		mygoui.Text(c, title).
			FontSize(18).
			FontWeight(600).
			TextColor(p.Text).
			TextAlign(mygoui.Center)
		if body != "" {
			mygoui.Text(c, body).
				FontSize(12.5).
				TextColor(p.TextMuted).
				TextAlign(mygoui.Center).
				MaxWidth(400).
				Lines(0, 3)
		}
		if actions != nil {
			mygoui.Row(c).Gap(8).AlignItems(mygoui.Center).Children(actions)
		}
	})
	return card
}
