package ui

import (
	mygoui "github.com/egoist/mygo/ui"

	"github.com/myclash/myclash/locales"
)

// placeholderPage 是尚未实现页面的统一占位，说明预计可用的版本。
func placeholderPage(c *mygoui.Context, planned string) {
	mygoui.Column(c).Fill().Center().Gap(8).Children(func() {
		mygoui.Text(c, locales.PlaceholderTitle()).FontSize(16).Bold()
		mygoui.Text(c, locales.PlaceholderBody(planned)).TextColor(c.Theme().TextMuted)
	})
}
