package widget

import (
	mygoui "github.com/egoist/mygo/ui"
	ggempty "github.com/kevintao/goglass/components/empty"

	"github.com/myclash/myclash/internal/ui/theme"
)

// EmptyState 使用 goglass/empty 返回居中的空态卡片；actions 可以为 nil。
func EmptyState(
	c *mygoui.Context, p theme.Palette, svg *mygoui.SVG,
	title, body string, width float32, actions func(),
) mygoui.Element {
	opts := []ggempty.Option{
		emptySkin(p),
	}
	if svg != nil {
		opts = append(opts, ggempty.Icon(svg))
	}
	if body != "" {
		opts = append(opts, ggempty.Description(body))
	}
	if actions != nil {
		opts = append(opts, ggempty.Action(actions))
	}
	el := ggempty.New(c, title, opts...).Element
	if width > 0 {
		el.MaxWidth(width)
	}
	return el
}

// emptySkin 返回匹配当前材质风格的空态视图选项。
func emptySkin(p theme.Palette) ggempty.Option {
	if p.Card == p.CardSolid {
		return ggempty.Solid(true)
	}
	switch p.GlassStyle {
	case "solid":
		return ggempty.Solid(true)
	case "lens":
		return ggempty.Lens(true)
	default:
		return ggempty.Liquid(true)
	}
}
