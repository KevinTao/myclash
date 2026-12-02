package widget

import (
	mygoui "github.com/egoist/mygo/ui"
	ggbadge "github.com/kevintao/goglass/components/badge"

	"github.com/myclash/myclash/internal/ui/theme"
)

// Pill 返回一枚玻璃胶囊徽章；dot 非透明时在文字前显示状态圆点。
func Pill(
	c *mygoui.Context, p theme.Palette, text string, fg, _ mygoui.Color, dot mygoui.Color,
) mygoui.Element {
	variant := pillVariant(p, fg)
	if dot != mygoui.Transparent {
		return ggbadge.New(c, text, variant, ggbadge.SM,
			badgeSkin(p), ggbadge.Dot(true)).Element
	}
	return ggbadge.New(c, text, variant, ggbadge.SM, badgeSkin(p)).Element
}

// pillVariant 将项目语义前景色映射到 goglass/badge 的标准变体。
func pillVariant(p theme.Palette, fg mygoui.Color) ggbadge.Variant {
	switch fg {
	case p.GreenText, p.Green:
		return ggbadge.Success
	case p.OrangeText, p.Orange:
		return ggbadge.Warning
	case p.RedText, p.Red:
		return ggbadge.Destructive
	case p.AccentInk, p.Accent:
		return ggbadge.Primary
	default:
		return ggbadge.Default
	}
}
