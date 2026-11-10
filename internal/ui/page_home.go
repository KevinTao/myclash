package ui

import (
	mygoui "github.com/egoist/mygo/ui"

	"github.com/myclash/myclash/internal/app"
	"github.com/myclash/myclash/locales"
)

// homePage 在没有配置时给出导入引导，有配置时展示当前状态。
func (s *Shell) homePage(c *mygoui.Context, snap app.Snapshot) {
	if !snap.Home.Profile.HasProfile {
		mygoui.Column(c).Fill().Center().Gap(10).Children(func() {
			mygoui.Text(c, locales.HomeEmptyTitle()).FontSize(16).Bold()
			mygoui.Text(c, locales.HomeEmptyBody()).TextColor(c.Theme().TextMuted)
			mygoui.Row(c).Gap(8).Children(func() {
				if mygoui.PrimaryButton(c, locales.HomeImportUrl()).Clicked() {
					s.importDlg.Open = true
				}
				if mygoui.Button(c, locales.HomeImportFile()).Clicked() {
					s.pickAndImport()
				}
			})
			if msg := statusText(snap.Home.Import); msg != "" {
				mygoui.Text(c, msg).TextColor(c.Theme().Danger)
			}
		})
		return
	}

	mygoui.Column(c).Fill().Padding(16).Gap(6).Children(func() {
		mygoui.Text(c, snap.Home.Profile.Name).FontSize(16).Bold()
		if !snap.Home.Profile.Usable {
			mygoui.Text(c, locales.HomeProfileUnusable(snap.Home.Profile.Reason)).
				TextColor(c.Theme().Danger)
			return
		}
		if snap.Home.Profile.UpdatedAt != "" {
			mygoui.Text(c, locales.HomeProfileUpdatedAt(snap.Home.Profile.UpdatedAt)).
				TextColor(c.Theme().TextMuted)
		}
	})
}

// statusText 把导入状态映射为当前语言的提示；无提示时返回空串。
func statusText(status app.ImportState) string {
	if status.Busy || status.Done || status.Kind == "" {
		return ""
	}
	switch status.Kind {
	case "network":
		return locales.ImportErrorNetwork()
	case "timeout":
		return locales.ImportErrorTimeout()
	case "invalidConfig":
		return locales.ImportErrorInvalidConfig()
	default:
		return locales.ImportErrorUnknown()
	}
}
