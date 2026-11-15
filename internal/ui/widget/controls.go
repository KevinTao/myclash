package widget

import (
	"time"

	mygoui "github.com/egoist/mygo/ui"

	"github.com/myclash/myclash/internal/ui/theme"
)

// ColorFade 是控件在默认态与悬停态之间换色的时长，取自设计稿的 transition。
const ColorFade = 150 * time.Millisecond

// IconButton 返回 28×28 的方形图标按钮。
func IconButton(
	c *mygoui.Context, p theme.Palette, svg *mygoui.SVG, label string, active bool,
) mygoui.Element {
	b := mygoui.ButtonBase(c).
		Size(theme.ControlHeight, theme.ControlHeight).
		Center().
		Radius(theme.RadiusButton).
		Border(1, mygoui.Transparent).
		Tooltip(label).
		Label(label).
		Transition(mygoui.ElementTransition{Duration: ColorFade, Colors: true})
	color := p.TextMuted
	switch {
	case active:
		b.Background(p.AccentSoft).Border(1, p.AccentBorder)
		color = p.Accent
	case b.Hovered():
		b.Background(p.Fill).Border(1, p.CardBorder)
		color = p.Text
	}
	b.TextColor(color)
	b.Children(func() {
		mygoui.Icon(c, svg).FontSize(15).TextColor(color)
	})
	return b
}

// SmallButton 返回工具条里的按钮；primary 时用强调色渐变的实心按钮。
func SmallButton(
	c *mygoui.Context, p theme.Palette, svg *mygoui.SVG, label string, primary bool,
) mygoui.Element {
	return smallButton(c, p, svg, label, primary, false)
}

// DangerButton 返回危险动作按钮：确认删除、清空等不可撤销的操作。
func DangerButton(
	c *mygoui.Context, p theme.Palette, svg *mygoui.SVG, label string,
) mygoui.Element {
	return smallButton(c, p, svg, label, false, true)
}

// smallButton 绘制 28 DIP 高、7 DIP 圆角的按钮，统一三种外观。
func smallButton(
	c *mygoui.Context, p theme.Palette, svg *mygoui.SVG, label string,
	primary, danger bool,
) mygoui.Element {
	b := mygoui.ButtonBase(c).
		Height(theme.ControlHeight).
		Padding(0, 12).
		Radius(theme.RadiusButton).
		Gap(theme.SpaceXS).
		AlignItems(mygoui.Center).
		Transition(mygoui.ElementTransition{Duration: ColorFade, Colors: true})

	bg, border, fg, icon := buttonLook(p, primary, danger, b.Hovered())
	if primary {
		b.LinearGradient(mygoui.LinearGradient{From: p.PrimaryFrom, To: p.PrimaryTo, Angle: 180})
	} else {
		b.Background(bg)
	}
	b.Border(1, border).TextColor(fg)
	switch {
	case primary, danger:
		b.InsetShadow(0, 1, 0, 0, p.CardHighlight.Alpha(0.30)).
			Shadow(0, 2, 8, 0, bg.Alpha(0.32))
	case b.Hovered():
		b.InsetShadow(0, 1, 0, 0, p.CardHighlight).
			Shadow(0, 2, 8, 0, p.ShadowSoft)
	}
	b.Children(func() {
		if svg != nil {
			mygoui.Icon(c, svg).FontSize(13).TextColor(icon)
		}
		mygoui.Text(c, label).
			FontSize(theme.TextBody).
			FontWeight(500).
			TextColor(fg).
			SingleLine()
	})
	return b
}

// buttonLook 返回按钮的底色、描边、文字与图标颜色；hovered 只影响次要按钮。
func buttonLook(
	p theme.Palette, primary, danger, hovered bool,
) (bg, border, fg, icon mygoui.Color) {
	switch {
	case danger:
		return theme.Shade(p.Red, 0.26), theme.Shade(p.Red, 0.34), p.AccentText, p.AccentText
	case primary:
		return p.PrimaryTo, mygoui.RGBA(0, 0, 0, 0.10), p.AccentText, p.AccentText
	case hovered:
		return p.Fill, p.CardBorder, p.Text, p.Text
	default:
		return p.Card, p.CardBorder, p.Text, p.TextMuted
	}
}

// Segment 返回分段控件里的一段：选中时是带高光的白色浮块。
func Segment(
	c *mygoui.Context, p theme.Palette, label string, active bool,
) mygoui.Element {
	return SegmentSized(c, p, label, active, theme.SegmentHeight)
}

// SegmentSized 返回指定高度的分段控件段；首页快捷控制用比工具条高一档的尺寸。
func SegmentSized(
	c *mygoui.Context, p theme.Palette, label string, active bool, height float32,
) mygoui.Element {
	b := mygoui.ButtonBase(c).
		Height(height).
		Padding(0, 10).
		Radius(6).
		Center().
		Transition(mygoui.ElementTransition{Duration: 160 * time.Millisecond, Colors: true})
	fg := p.TextMuted
	switch {
	case active:
		b.LinearGradient(mygoui.LinearGradient{
			From: p.SegmentFrom, To: p.SegmentTo, Angle: 180,
		})
		b.Shadow(0, 1, 2, 0, p.Shadow).InsetShadow(0, 0.5, 0, 0, p.CardHighlight)
		fg = p.Text
	case b.Hovered():
		fg = p.Text
	}
	b.Children(func() {
		mygoui.Text(c, label).
			FontSize(theme.TextSmall).
			FontWeight(500).
			TextColor(fg).
			SingleLine()
	})
	return b
}

// SegmentTrack 返回分段控件的外槽：浅色底、内阴影、2 DIP 内边距。
func SegmentTrack(c *mygoui.Context, p theme.Palette) mygoui.Element {
	return mygoui.Row(c).
		Padding(2).
		Radius(theme.RadiusRow).
		Gap(0).
		Background(p.Fill).
		InsetShadow(0, 0.5, 1, 0, p.Shadow.Alpha(0.06)).
		AlignItems(mygoui.Center)
}

// IconTile 返回带渐变的圆角图标块：首屏图标、订阅图标都用它。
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
