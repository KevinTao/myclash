package widget

import (
	mygoui "github.com/egoist/mygo/ui"

	"github.com/myclash/myclash/internal/ui/theme"
)

// Pill 返回一枚胶囊标签；dot 非透明时在文字前画一个状态圆点。
func Pill(
	c *mygoui.Context, p theme.Palette, text string, fg, bg, dot mygoui.Color,
) mygoui.Element {
	return mygoui.Row(c).
		Height(22).
		Padding(0, 9).
		Radius(11).
		Gap(5).
		AlignItems(mygoui.Center).
		Background(bg).
		Children(func() {
			if dot != mygoui.Transparent {
				mygoui.Box(c).Size(6, 6).Radius(3).Background(dot)
			}
			mygoui.Text(c, text).
				FontSize(11).
				FontWeight(500).
				TextColor(fg).
				SingleLine()
		})
}
