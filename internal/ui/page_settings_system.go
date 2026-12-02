package ui

import (
	mygoui "github.com/egoist/mygo/ui"
	ggsegmented "github.com/kevintao/goglass/components/segmented"
	ggtoggle "github.com/kevintao/goglass/components/toggle"

	"github.com/myclash/myclash/internal/app"
	"github.com/myclash/myclash/internal/ui/dialog"
	"github.com/myclash/myclash/internal/ui/icons"
	"github.com/myclash/myclash/internal/ui/theme"
	"github.com/myclash/myclash/internal/ui/widget"
	"github.com/myclash/myclash/locales"
)

// settingsSystemGroup 绘制「系统与权限」分组的第一张卡片：提权服务。
//
// 其余分组（TUN、守卫、网络监视、待处理、卸载）在后续用户故事里追加到本
// 文件，保持每张卡片一个函数。
func (s *Shell) settingsSystemGroup(c *mygoui.Context, snap app.Snapshot, p theme.Palette) {
	widget.CardTitled(c, p, locales.SettingsGroupSystem(), func() {
		mygoui.Text(c, locales.SettingsSystemBody()).
			FontSize(theme.TextSmall).
			TextColor(p.TextMuted).
			Lines(0, 3)
		s.settingsModeSection(c, snap, p)
		widget.Divider(c, p)
		s.settingsServiceSection(c, snap, p)
		widget.Divider(c, p)
		s.settingsTunSection(c, snap, p)
		widget.Divider(c, p)
		s.settingsGuardSection(c, snap, p)
		widget.Divider(c, p)
		s.settingsNetworkSection(c, p)
		if len(snap.System.Failures) > 0 {
			widget.Divider(c, p)
			s.settingsFailuresSection(c, snap, p)
		}
		widget.Divider(c, p)
		s.settingsStartupSection(c, snap, p)
		widget.Divider(c, p)
		s.settingsSysproxyDetailSection(c, snap, p)
	})
}

// settingsTunSection 绘制 TUN 开关、设置入口与失败原因。
func (s *Shell) settingsTunSection(c *mygoui.Context, snap app.Snapshot, p theme.Palette) {
	tun := snap.System.Tun
	usable := snap.System.Service.Usable()
	busy := tun.Starting
	if !busy {
		s.tunOn = tun.Enabled
	}
	want := s.tunOn

	mygoui.Column(c).Gap(theme.SpaceXS).Children(func() {
		mygoui.Row(c).Gap(theme.SpaceS).AlignItems(mygoui.Center).Children(func() {
			ggtoggle.New(c, &s.tunOn,
				ggtoggle.SM,
				ggtoggle.Liquid(true),
				ggtoggle.Label(locales.TunLabel()),
				ggtoggle.Disabled(busy || !usable),
			)
			if s.tunOn != want && !busy && usable {
				if s.tunOn {
					s.app.EnableTun()
				} else {
					s.app.DisableTun()
				}
			}
			mygoui.Text(c, locales.TunLabel()).
				FontSize(theme.TextBody).
				TextColor(p.Text).
				SingleLine()
			mygoui.Spacer(c)
			if widget.SmallButton(c, p, icons.Sliders, locales.TunSettingsButton(), false).
				Clicked() {
				s.tunDlg = dialog.NewTunSettings(tun.Settings)
			}
		})
		switch {
		case !usable:
			mygoui.Text(c, locales.TunNeedService()).
				FontSize(theme.TextMicro).
				TextColor(p.TextFaint).
				SingleLine()
		case tun.FailureKind != "":
			mygoui.Text(c, locales.TunFailed()+": "+tunFailureLabel(tun.FailureKind)).
				FontSize(theme.TextMicro).
				TextColor(p.OrangeText).
				Lines(0, 2)
		}
	})
}

// tunFailureLabel 把 TUN 失败分类翻译成可读文案。
func tunFailureLabel(kind string) string {
	switch kind {
	case app.TunFailurePermission:
		return locales.TunFailurePermission()
	case app.TunFailureService:
		return locales.TunFailureService()
	case app.TunFailureConfig:
		return locales.TunFailureConfig()
	case app.TunFailureTimeout:
		return locales.TunFailureTimeout()
	case app.TunFailureKernelRejected:
		return locales.TunFailureKernelRejected()
	case app.TunFailureVerify:
		return locales.TunFailureVerify()
	default:
		return kind
	}
}

// settingsModeSection 绘制「运行模式」分段与降级说明。
func (s *Shell) settingsModeSection(c *mygoui.Context, snap app.Snapshot, p theme.Palette) {
	mode := snap.System.Mode
	mygoui.Column(c).Gap(theme.SpaceXS).Children(func() {
		mygoui.Row(c).Gap(theme.SpaceS).AlignItems(mygoui.Center).Children(func() {
			mygoui.Text(c, locales.ModeLabel()).
				FontSize(theme.TextBody).
				FontWeight(600).
				TextColor(p.Text).
				SingleLine()
			mygoui.Spacer(c)
			s.settingsModeSegments(c, snap, p)
		})
		if mode.Degraded {
			mygoui.Text(c, locales.ModeDegradeNote(modeReasonText(mode.DegradeReason))).
				FontSize(theme.TextSmall).
				TextColor(p.OrangeText).
				Lines(0, 2)
		}
		if !snap.System.Service.Usable() && mode.Preference != app.ModeService {
			mygoui.Text(c, locales.ModeServiceUnavailableHint()).
				FontSize(theme.TextMicro).
				TextColor(p.TextFaint).
				Lines(0, 2)
		}
	})
}

// settingsModeSegments 使用 goglass/segmented 绘制「进程内 / 服务模式」分段控件。
func (s *Shell) settingsModeSegments(c *mygoui.Context, snap app.Snapshot, p theme.Palette) {
	mode := snap.System.Mode
	switching := mode.Actual == app.ModeStarting
	usable := snap.System.Service.Usable()

	current := 0
	if mode.Preference == app.ModeService {
		current = 1
	}
	pendingIdx := -1
	if switching {
		pendingIdx = current
	}
	serviceBlocked := switching || (!usable && mode.Preference != app.ModeService)

	seg := ggsegmented.New(c, current, []ggsegmented.Item{
		{Label: locales.ModeEmbedded(), Disabled: switching},
		{Label: locales.ModeService(), Tint: p.Accent, Disabled: serviceBlocked},
	},
		ggsegmented.SM,
		ggsegmented.Pending(pendingIdx),
		segmentedSkin(p),
		ggsegmented.Name(locales.ModeLabel()),
		ggsegmented.OnSelect(func(i int) {
			if switching {
				return
			}
			if i == 0 {
				s.app.SwitchRuntimeMode(app.ModeEmbedded)
			} else if !serviceBlocked {
				s.app.SwitchRuntimeMode(app.ModeService)
			}
		}),
	)
	if !usable && mode.Preference != app.ModeService {
		seg.Tooltip(locales.ModeServiceUnavailable())
	}
}

// modeReasonText 把降级原因分类翻译成可读文案。
func modeReasonText(reason string) string {
	switch reason {
	case app.DegradePermission:
		return locales.ModeReasonPermission()
	case app.DegradeNotInstalled:
		return locales.ModeReasonNotInstalled()
	case app.DegradeNotRunning:
		return locales.ModeReasonNotRunning()
	case app.DegradeProtoMismatch:
		return locales.ModeReasonProtoMismatch()
	case app.DegradeTimeout:
		return locales.ModeReasonTimeout()
	case app.DegradeCoreStartFailed:
		return locales.ModeReasonCoreStartFailed()
	default:
		return reason
	}
}

// settingsServiceSection 绘制提权服务的状态行、动作与最近错误。
func (s *Shell) settingsServiceSection(c *mygoui.Context, snap app.Snapshot, p theme.Palette) {
	svc := snap.System.Service
	mygoui.Column(c).Gap(theme.SpaceS).Children(func() {
		mygoui.Row(c).Gap(theme.SpaceS).AlignItems(mygoui.Center).Children(func() {
			mygoui.Text(c, locales.ServiceLabel()).
				FontSize(theme.TextBody).
				FontWeight(600).
				TextColor(p.Text).
				SingleLine()
			text, fg, bg := serviceStateLook(svc, p)
			widget.Pill(c, p, text, fg, bg, mygoui.Transparent)
			mygoui.Spacer(c)
			s.settingsServiceActions(c, snap, p)
		})
		if svc.ExpectedVersion != "" {
			mygoui.Text(c, locales.ServiceExpectedVersion(svc.ExpectedVersion)).
				FontSize(theme.TextMicro).
				TextColor(p.TextFaint).
				SingleLine()
		}
		if svc.ErrorKind != "" && svc.Error != "" {
			s.settingsServiceError(c, p, svc)
		}
		mygoui.Text(c, locales.ServiceInstallHint()).
			FontSize(theme.TextMicro).
			TextColor(p.TextFaint).
			Lines(0, 3)
	})
}

// settingsServiceActions 绘制与当前状态匹配的动作按钮。
func (s *Shell) settingsServiceActions(
	c *mygoui.Context, snap app.Snapshot, p theme.Palette,
) {
	svc := snap.System.Service
	if svc.Busy {
		return
	}
	switch svc.State() {
	case app.ServiceNotInstalled:
		if widget.SmallButton(c, p, icons.Download, locales.ServiceActionInstall(), true).
			Clicked() {
			s.app.InstallService()
		}
	case app.ServiceInstalledNotRunning, app.ServiceNeedsRepair:
		if widget.SmallButton(c, p, icons.Refresh, locales.ServiceActionRepair(), true).
			Clicked() {
			s.app.RepairService()
		}
		s.settingsUninstallButton(c, p)
	case app.ServiceRunning:
		if widget.SmallButton(c, p, icons.Refresh, locales.ServiceActionReinstall(), false).
			Clicked() {
			s.app.ReinstallService()
		}
		s.settingsUninstallButton(c, p)
	}
}

// confirmForServiceUninstall 返回卸载服务的确认框状态。
func confirmForServiceUninstall() dialog.Confirm {
	return dialog.Confirm{
		Open:         true,
		Title:        locales.ServiceUninstallConfirmTitle(),
		Body:         locales.ServiceUninstallConfirmBody(),
		ConfirmLabel: locales.ServiceActionUninstall(),
		Danger:       true,
	}
}

// settingsUninstallButton 绘制卸载入口，点击后先二次确认。
func (s *Shell) settingsUninstallButton(c *mygoui.Context, p theme.Palette) {
	if widget.DangerButton(c, p, icons.Trash, locales.ServiceActionUninstall()).Clicked() {
		s.serviceConfirm = confirmForServiceUninstall()
	}
}

// settingsServiceError 绘制最近一次动作失败的原因与日志入口。
func (s *Shell) settingsServiceError(
	c *mygoui.Context, p theme.Palette, svc app.ServiceView,
) {
	mygoui.Row(c).Gap(theme.SpaceS).AlignItems(mygoui.Center).Children(func() {
		mygoui.Icon(c, icons.Warning).FontSize(13).TextColor(p.OrangeText)
		mygoui.Text(c, locales.ServiceLastError(svc.Error)).
			FontSize(theme.TextSmall).
			TextColor(p.OrangeText).
			Lines(0, 2)
		mygoui.Spacer(c)
		if widget.SmallButton(c, p, icons.Logs, locales.ServiceViewLogs(), false).Clicked() {
			s.Navigate("/logs")
		}
	})
}

// serviceStateLook 返回服务状态文案与配色。
func serviceStateLook(svc app.ServiceView, p theme.Palette) (
	text string, fg, bg mygoui.Color,
) {
	switch svc.State() {
	case app.ServiceBusy:
		return locales.ServiceStateBusy(serviceActionLabel(svc.BusyAction)),
			p.TextMuted, p.Fill
	case app.ServiceRunning:
		return locales.ServiceStateRunning(svc.Version), p.GreenText, p.GreenSoft
	case app.ServiceNeedsRepair:
		return locales.ServiceStateNeedsRepair(), p.OrangeText, p.OrangeSoft
	case app.ServiceInstalledNotRunning:
		return locales.ServiceStateInstalledNotRunning(), p.OrangeText, p.OrangeSoft
	default:
		return locales.ServiceStateNotInstalled(), p.TextMuted, p.Fill
	}
}

// serviceActionLabel 把动作名映射为界面文案。
func serviceActionLabel(action string) string {
	switch action {
	case app.ServiceActionInstall:
		return locales.ServiceActionBusyInstall()
	case app.ServiceActionRepair:
		return locales.ServiceActionBusyRepair()
	case app.ServiceActionReinstall:
		return locales.ServiceActionBusyReinstall()
	case app.ServiceActionUninstall:
		return locales.ServiceActionBusyUninstall()
	default:
		return action
	}
}
