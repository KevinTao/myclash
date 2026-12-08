package widget

import (
	"time"

	mygoui "github.com/egoist/mygo/ui"
	ggbutton "github.com/kevintao/goglass/components/button"

	"github.com/myclash/myclash/internal/ui/theme"
)

// ColorFade 是控件在默认态与悬停态之间换色的时长，取自设计稿的 transition。
const ColorFade = 150 * time.Millisecond

var capsuleButtonShape = ggbutton.Circle(true)

// CapsuleButton 使用按钮高度的一半作为圆角，等宽高的图标按钮显示为圆形。
func CapsuleButton(c *mygoui.Context, label string, opts ...ggbutton.Option) ggbutton.Button {
	var options [12]ggbutton.Option
	withShape := append(options[:0], opts...)
	return ggbutton.New(c, label, append(withShape, capsuleButtonShape)...)
}

// IconButton 返回 28×28 的圆形玻璃图标按钮。
func IconButton(
	c *mygoui.Context, p theme.Palette, svg *mygoui.SVG, label string, active bool,
) mygoui.Element {
	variant := ggbutton.Ghost
	if active {
		variant = ggbutton.Primary
	}
	return CapsuleButton(c, "", variant, ggbutton.IconSM,
		buttonSkin(p),
		ggbutton.Name(label),
		ggbutton.Leading(svg),
	).Tooltip(label)
}

// SmallButton 返回 Liquid Glass 工具条按钮；primary 时使用实心主按钮，否则液态玻璃描边按钮。
func SmallButton(
	c *mygoui.Context, p theme.Palette, svg *mygoui.SVG, label string, primary bool,
) mygoui.Element {
	return smallButton(c, p, svg, label, primary, false)
}

// DangerButton 返回 Liquid Glass 危险动作按钮：确认删除、清空等不可撤销的操作。
func DangerButton(
	c *mygoui.Context, p theme.Palette, svg *mygoui.SVG, label string,
) mygoui.Element {
	return smallButton(c, p, svg, label, false, true)
}

// smallButton 统一封装 goglass SM 尺寸玻璃按钮（Primary / Outline / Destructive）。
func smallButton(
	c *mygoui.Context, p theme.Palette, svg *mygoui.SVG, label string,
	primary, danger bool,
) mygoui.Element {
	variant := ggbutton.Outline
	switch {
	case danger:
		variant = ggbutton.Destructive
	case primary:
		variant = ggbutton.Primary
	}
	return CapsuleButton(c, label, variant, ggbutton.SM,
		buttonSkin(p), ggbutton.Leading(svg)).Element
}

// buttonSkin 返回匹配当前材质风格的按钮选项。
func buttonSkin(p theme.Palette) ggbutton.Option {
	if p.Card == p.CardSolid {
		return ggbutton.Solid(true)
	}
	switch p.GlassStyle {
	case "solid":
		return ggbutton.Solid(true)
	case "lens":
		return ggbutton.Lens(true)
	default:
		return ggbutton.Liquid(true)
	}
}

// IconTile 返回带渐变的圆角图标块：订阅图标与对话框图标使用。
func IconTile(
	c *mygoui.Context, size, radius float32,
	from, to, fg mygoui.Color, svg *mygoui.SVG, iconSize float32,
) mygoui.Element {
	return mygoui.Box(c).
		Size(size, size).
		Radius(radius).
		Center().
		LinearGradient(mygoui.LinearGradient{From: from, To: to, Angle: 135, Oklab: true}).
		InsetShadow(0, 1, 0, 0, mygoui.RGBA(255, 255, 255, 0.35)).
		Shadow(0, 3, 10, 0, to.Alpha(0.28)).
		Children(func() {
			mygoui.Icon(c, svg).FontSize(iconSize).TextColor(fg)
		})
}
