package ui

import (
	mygoui "github.com/egoist/mygo/ui"

	"github.com/myclash/myclash/internal/app"
	"github.com/myclash/myclash/locales"
)

// homePage 在没有配置时给出导入引导，有配置时展示当前状态。
func homePage(c *mygoui.Context, snap app.Snapshot) {
	if !snap.Home.Profile.HasProfile {
		mygoui.Column(c).Fill().Center().Gap(10).Children(func() {
			mygoui.Text(c, locales.HomeEmptyTitle()).FontSize(16).Bold()
			mygoui.Text(c, locales.HomeEmptyBody()).TextColor(c.Theme().TextMuted)
			mygoui.Row(c).Gap(8).Children(func() {
				mygoui.PrimaryButton(c, locales.HomeImportUrl())
				mygoui.Button(c, locales.HomeImportFile())
			})
		})
		return
	}

	mygoui.Column(c).Fill().Padding(16).Gap(8).Children(func() {
		mygoui.Text(c, snap.Home.Profile.Name).FontSize(16).Bold()
		mygoui.Text(c, snap.Home.Profile.UpdatedAt).TextColor(c.Theme().TextMuted)
	})
}
