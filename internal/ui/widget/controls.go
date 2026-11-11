package widget

import (
	mygoui "github.com/egoist/mygo/ui"

	"github.com/myclash/myclash/internal/ui/theme"
)

// IconButton 返回一个方形图标按钮。
func IconButton(
	c *mygoui.Context, p theme.Palette, svg *mygoui.SVG, label string, active bool,
) mygoui.Element {
	b := mygoui.ButtonBase(c).
		Size(30, 30).
		Center().
		Radius(8).
		Tooltip(label).
		Label(label)
	color := p.TextMuted
	switch {
	case active:
		b.Background(p.AccentSoft).Border(1, p.AccentBorder)
		color = p.Accent
	case b.Hovered():
		b.Background(p.Fill)
		color = p.Text
	}
	b.TextColor(color)
	b.Children(func() {
		mygoui.Icon(c, svg).FontSize(15).TextColor(color)
	})
	return b
}

// SmallButton 返回工具栏中使用的小按钮；primary 时用强调色填充。
func SmallButton(
	c *mygoui.Context, p theme.Palette, svg *mygoui.SVG, label string, primary bool,
) mygoui.Element {
	b := mygoui.ButtonBase(c).
		Height(28).
		Padding(0, 11).
		Radius(8).
		Gap(6).
		AlignItems(mygoui.Center)
	border := p.CardBorder
	bg := p.Card
	fg := p.Text
	icon := p.TextMuted
	switch {
	case primary:
		bg = p.AccentPressed
		border = p.AccentPressed
		fg = p.AccentText
		icon = p.AccentText
	case b.Hovered():
		bg = p.Fill
		fg = p.Text
		icon = p.Text
	}
	b.Background(bg).Border(1, border).TextColor(fg)
	if b.Hovered() && !primary {
		b.Border(1, p.AccentBorder)
	}
	if primary {
		b.Shadow(0, 2, 6, 0, p.Shadow)
	}
	b.Children(func() {
		if svg != nil {
			mygoui.Icon(c, svg).FontSize(13).TextColor(icon)
		}
		mygoui.Text(c, label).FontSize(12).FontWeight(500).TextColor(fg).SingleLine()
	})
	return b
}

// IconTile 返回一个带渐变的圆角图标块。
func IconTile(
	c *mygoui.Context, size, radius float32,
	from, to, fg mygoui.Color, svg *mygoui.SVG, iconSize float32,
) mygoui.Element {
	return mygoui.Box(c).
		Size(size, size).
		Radius(radius).
		Center().
		LinearGradient(mygoui.LinearGradient{From: from, To: to, Angle: 135, Oklab: true}).
		Shadow(0, 3, 9, 0, to.Alpha(0.28)).
		Children(func() {
			mygoui.Icon(c, svg).FontSize(iconSize).TextColor(fg)
		})
}
