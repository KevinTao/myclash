package ui

import (
	mygoui "github.com/egoist/mygo/ui"

	"github.com/myclash/myclash/internal/app"
	"github.com/myclash/myclash/internal/ui/theme"
	"github.com/myclash/myclash/internal/ui/widget"
	"github.com/myclash/myclash/locales"
)

// settingsRailWidth 是设置页左侧分组栏的宽度。
const settingsRailWidth float32 = 188

// settingsPage 绘制设置页：左侧分组栏 + 右侧分组内容。
//
// 本切片只有「系统与权限」一组；分组栏结构保持可扩展，M5 增组时不需要改
// 路由或页面骨架。
func (s *Shell) settingsPage(c *mygoui.Context, snap app.Snapshot, p theme.Palette) {
	s.pageShell(c, p, locales.NavSettings(), nil, nil, func() {
		mygoui.Row(c).Grow(1).AlignItems(mygoui.Stretch).Children(func() {
			settingsRail(c, p)
			mygoui.Scroll(c).
				Grow(1).
				Padding(theme.PagePaddingY, theme.SpaceXL, theme.PagePaddingBottom, theme.PagePaddingX).
				Gap(theme.SpaceL).
				Children(func() {
					s.settingsSystemGroup(c, snap, p)
				})
		})
	})
}

// settingsRail 绘制分组栏。
func settingsRail(c *mygoui.Context, p theme.Palette) {
	mygoui.Column(c).
		Width(settingsRailWidth).
		Padding(theme.PagePaddingY, theme.SpaceL, 0, theme.SpaceS).
		Gap(theme.SpaceXS).
		Children(func() {
			widget.SectionTitle(c, p, locales.SettingsGroupsTitle())
			settingsRailItem(c, p, locales.SettingsGroupSystem(), true)
			mygoui.Spacer(c)
			mygoui.Text(c, locales.SettingsMoreGroups()).
				FontSize(theme.TextMicro).
				TextColor(p.TextFaint).
				Lines(0, 3)
		})
}

// settingsRailItem 绘制一个分组项；active 时用浮块样式。
func settingsRailItem(c *mygoui.Context, p theme.Palette, label string, active bool) {
	row := mygoui.Row(c).
		Height(theme.TabHeight).
		Padding(0, 12).
		Radius(theme.RadiusRow).
		AlignItems(mygoui.Center)
	fg := p.TextMuted
	if active {
		row.Background(p.Fill).Border(1, p.CardBorder)
		fg = p.Text
	}
	row.Children(func() {
		mygoui.Text(c, label).
			FontSize(theme.TextBody).
			FontWeight(weight(active)).
			TextColor(fg).
			SingleLine()
	})
}
