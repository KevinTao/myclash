package ui

import (
	mygoui "github.com/egoist/mygo/ui"

	"github.com/myclash/myclash/internal/app"
	"github.com/myclash/myclash/locales"
)

// proxiesPage 在没有任何策略组时给出空态与下一步动作。
func proxiesPage(c *mygoui.Context, snap app.Snapshot) {
	if len(snap.Proxies.Groups) == 0 {
		mygoui.Column(c).Fill().Center().Gap(8).Children(func() {
			mygoui.Text(c, locales.ProxiesEmptyTitle()).FontSize(16).Bold()
			mygoui.Text(c, locales.ProxiesEmptyBody()).TextColor(c.Theme().TextMuted)
		})
		return
	}

	mygoui.Column(c).Fill().Padding(16).Gap(8).Children(func() {
		for _, g := range snap.Proxies.Groups {
			mygoui.Text(c, g.Name).Bold()
			mygoui.Text(c, g.Now).TextColor(c.Theme().TextMuted)
		}
	})
}
