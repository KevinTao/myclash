package ui

import (
	mygoui "github.com/egoist/mygo/ui"

	"github.com/myclash/myclash/internal/app"
	"github.com/myclash/myclash/locales"
)

// homePage 在没有配置时给出导入引导，有配置时展示当前状态。
func (s *Shell) homePage(c *mygoui.Context, snap app.Snapshot) {
	mygoui.Column(c).Fill().Padding(16).Gap(12).Children(func() {
		if snap.Run.Phase == app.PhaseFailed {
			s.coreBanner(c, snap)
		}
		s.proxyCard(c, snap)
		if !snap.Home.Profile.HasProfile {
			s.homeEmpty(c, snap)
			return
		}
		s.profileCard(c, snap)
	})
}

// coreBanner 在首页顶部提示内核失败，并给出重试入口。
func (s *Shell) coreBanner(c *mygoui.Context, snap app.Snapshot) {
	mygoui.Column(c).Gap(4).Children(func() {
		mygoui.Row(c).Gap(8).AlignItems(mygoui.Center).Children(func() {
			mygoui.Text(c, locales.CoreFailedTitle()).Bold().TextColor(c.Theme().Danger)
			if mygoui.Button(c, locales.CoreRetry()).Clicked() {
				s.app.Restore()
			}
		})
		if snap.Run.FailureDetail != "" {
			mygoui.Text(c, snap.Run.FailureDetail).TextColor(c.Theme().TextMuted)
		}
	})
}

// proxyCard 是系统代理开关。开关值以系统实际状态为准，应用期间不被覆盖。
func (s *Shell) proxyCard(c *mygoui.Context, snap app.Snapshot) {
	st := snap.Sysproxy
	if !st.Busy {
		s.proxyOn = st.Enabled
	}

	mygoui.Row(c).Gap(10).AlignItems(mygoui.Center).Children(func() {
		mygoui.Text(c, locales.SysproxyLabel()).Bold()
		if mygoui.Switch(c, &s.proxyOn).Disabled(st.Busy).Changed() {
			s.app.ApplySysproxy(s.proxyOn)
		}
		mygoui.Text(c, proxyStatusText(st)).TextColor(c.Theme().TextMuted)
	})
}

// homeEmpty 是无配置时的导入引导。
func (s *Shell) homeEmpty(c *mygoui.Context, snap app.Snapshot) {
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
}

// profileCard 展示当前配置的名称、更新时间与可用性。
func (s *Shell) profileCard(c *mygoui.Context, snap app.Snapshot) {
	p := snap.Home.Profile
	mygoui.Column(c).Gap(4).Children(func() {
		mygoui.Text(c, p.Name).FontSize(16).Bold()
		if !p.Usable {
			mygoui.Text(c, locales.HomeProfileUnusable(p.Reason)).TextColor(c.Theme().Danger)
			return
		}
		if p.UpdatedAt != "" {
			mygoui.Text(c, locales.HomeProfileUpdatedAt(p.UpdatedAt)).TextColor(c.Theme().TextMuted)
		}
	})
}

// proxyStatusText 把系统代理状态映射为当前语言的说明。
func proxyStatusText(st app.SysproxyView) string {
	switch {
	case st.Busy:
		return locales.SysproxyBusy()
	case st.Kind == "noPrivilege":
		return locales.SysproxyNoPrivilege()
	case st.Kind == "unsupported":
		return locales.SysproxyUnsupported()
	case st.Kind != "":
		return locales.SysproxyFailed()
	case st.Enabled:
		return locales.SysproxyOn()
	default:
		return locales.SysproxyOff()
	}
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
