package widget

import (
	mygoui "github.com/egoist/mygo/ui"

	"github.com/myclash/myclash/internal/ui/theme"
)

// Pill 返回一枚胶囊标签；dot 非透明时在文字前画一个带光晕的状态圆点。
//
// 数值统一用等宽数字（variance），刷新时胶囊宽度不跳。
func Pill(
	c *mygoui.Context, p theme.Palette, text string, fg, bg, dot mygoui.Color,
) mygoui.Element {
	return mygoui.Row(c).
		Height(theme.PillHeight).
		Padding(0, 9).
		Radius(theme.RadiusPill).
		Gap(theme.SpaceTiny).
		AlignItems(mygoui.Center).
		Background(bg).
		Children(func() {
			if dot != mygoui.Transparent {
				mygoui.Box(c).Size(6, 6).Radius(3).Background(dot).
					Shadow(0, 0, 6, 0, dot.Alpha(0.55))
			}
			mygoui.Text(c, text).
				FontSize(theme.TextMicro).
				FontWeight(500).
				TextColor(fg).
				SingleLine()
		})
}
