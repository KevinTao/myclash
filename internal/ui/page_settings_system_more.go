package ui

import (
	"log/slog"
	"strconv"

	mygoui "github.com/egoist/mygo/ui"
	ggtoggle "github.com/kevintao/goglass/components/toggle"

	"github.com/myclash/myclash/internal/app"
	"github.com/myclash/myclash/internal/core/logger"
	"github.com/myclash/myclash/internal/ui/dialog"
	"github.com/myclash/myclash/internal/ui/icons"
	"github.com/myclash/myclash/internal/ui/theme"
	"github.com/myclash/myclash/internal/ui/widget"
	"github.com/myclash/myclash/locales"
)

// settingsGuardSection 绘制代理守卫开关、周期与停止说明。
func (s *Shell) settingsGuardSection(c *mygoui.Context, snap app.Snapshot, p theme.Palette) {
	gd := snap.System.Guard
	if !gd.Stopped {
		s.guardOn = gd.Enabled
	}
	want := s.guardOn

	mygoui.Column(c).Gap(theme.SpaceXS).Children(func() {
		mygoui.Row(c).Gap(theme.SpaceS).AlignItems(mygoui.Center).Children(func() {
			ggtoggle.New(c, &s.guardOn,
				ggtoggle.SM,
				toggleSkin(p),
				ggtoggle.Label(locales.GuardLabel()),
				ggtoggle.Disabled(gd.Stopped),
			)
			if s.guardOn != want && !gd.Stopped {
				if err := s.app.SetProxyGuardEnabled(s.guardOn); err != nil {
					logUIFailure("切换代理守卫失败", err)
				}
			}
			mygoui.Text(c, locales.GuardLabel()).
				FontSize(theme.TextBody).
				TextColor(p.Text).
				SingleLine()
			mygoui.Spacer(c)
			if gd.IntervalSeconds > 0 {
				s.guardInterval = float64(gd.IntervalSeconds)
				period := mygoui.Stepper(c, &s.guardInterval, 5, 300, 5)
				period.Label(locales.GuardIntervalLabel())
				if int(s.guardInterval) != gd.IntervalSeconds {
					if err := s.app.SetProxyGuardInterval(int(s.guardInterval)); err != nil {
						logUIFailure("更新守卫周期失败", err)
					}
				}
			}
		})
		if gd.Stopped {
			mygoui.Row(c).Gap(theme.SpaceS).AlignItems(mygoui.Center).Children(func() {
				mygoui.Icon(c, icons.Warning).FontSize(13).TextColor(p.OrangeText)
				mygoui.Text(c, guardStopText(gd.StopReason)).
					FontSize(theme.TextSmall).
					TextColor(p.OrangeText).
					Lines(0, 2)
				mygoui.Spacer(c)
				if widget.SmallButton(c, p, icons.Refresh, locales.GuardReenable(), true).Clicked() {
					if err := s.app.ReenableProxyGuard(); err != nil {
						logUIFailure("重新启用守卫失败", err)
					}
				}
			})
		}
	})
}

// guardStopText 把守卫停止原因翻译成可读文案。
func guardStopText(reason string) string {
	switch reason {
	case "permission":
		return locales.GuardStoppedPermissionBody()
	case "disabled":
		return locales.GuardStoppedDisabledBody()
	default:
		return locales.GuardStoppedRepeatedBody()
	}
}

// settingsStartupSection 绘制开机自启与静默启动开关（ST-03、ST-04）。
func (s *Shell) settingsStartupSection(c *mygoui.Context, snap app.Snapshot, p theme.Palette) {
	s.autoLaunchOn = snap.Settings.AutoLaunch
	wantAuto := s.autoLaunchOn
	s.silentStartOn = snap.Settings.Config.EnableSilentStart
	wantSilent := s.silentStartOn

	box := mygoui.Column(c).Gap(theme.SpaceS)
	if s.isSettingHighlighted(c, "system.autolaunch") || s.isSettingHighlighted(c, "system.silent") {
		box.Padding(theme.SpaceXS, theme.SpaceS).Radius(theme.RadiusRow).Border(1, p.Accent)
	}
	box.Children(func() {
		mygoui.Row(c).Gap(theme.SpaceS).AlignItems(mygoui.Center).Children(func() {
			ggtoggle.New(c, &s.autoLaunchOn,
				ggtoggle.SM,
				toggleSkin(p),
				ggtoggle.Label(locales.SettingsAutoLaunchLabel()),
			)
			if s.autoLaunchOn != wantAuto {
				if err := s.app.SetAutoLaunch(s.autoLaunchOn); err != nil {
					logUIFailure("设置开机自启失败", err)
				}
			}
			mygoui.Column(c).Children(func() {
				mygoui.Text(c, locales.SettingsAutoLaunchLabel()).
					FontSize(theme.TextBody).TextColor(p.Text).SingleLine()
				mygoui.Text(c, locales.SettingsAutoLaunchBody()).
					FontSize(theme.TextMicro).TextColor(p.TextFaint).SingleLine()
			})
		})
		mygoui.Row(c).Gap(theme.SpaceS).AlignItems(mygoui.Center).Children(func() {
			ggtoggle.New(c, &s.silentStartOn,
				ggtoggle.SM,
				toggleSkin(p),
				ggtoggle.Label(locales.SettingsSilentStartLabel()),
			)
			if s.silentStartOn != wantSilent {
				if err := s.app.SetSilentStart(s.silentStartOn); err != nil {
					logUIFailure("设置静默启动失败", err)
				}
			}
			mygoui.Column(c).Children(func() {
				mygoui.Text(c, locales.SettingsSilentStartLabel()).
					FontSize(theme.TextBody).TextColor(p.Text).SingleLine()
				mygoui.Text(c, locales.SettingsSilentStartBody()).
					FontSize(theme.TextMicro).TextColor(p.TextFaint).SingleLine()
			})
		})
	})
}

// settingsSysproxyDetailSection 只读展示系统代理当前状态并提供 PAC/绕过细节入口（ST-30/30a）。
func (s *Shell) settingsSysproxyDetailSection(
	c *mygoui.Context, snap app.Snapshot, p theme.Palette,
) {
	detail := snap.Settings.SysproxyDetail
	statusText := locales.SettingsSysproxyStatusOff()
	tagBg, tagFg, dot := p.Fill, p.TextMuted, mygoui.Transparent
	if detail.Enabled {
		statusText = locales.SettingsSysproxyStatusOn()
		tagBg, tagFg, dot = p.GreenSoft, p.GreenText, p.Green
	}

	box := mygoui.Column(c).Gap(theme.SpaceXS)
	if s.isSettingHighlighted(c, "system.sysproxy") {
		box.Padding(theme.SpaceXS, theme.SpaceS).Radius(theme.RadiusRow).Border(1, p.Accent)
	}
	box.Children(func() {
		mygoui.Row(c).Gap(theme.SpaceS).AlignItems(mygoui.Center).Children(func() {
			mygoui.Text(c, locales.SettingsSysproxyCurrentTitle()).
				FontSize(theme.TextBody).TextColor(p.Text).SingleLine()
			widget.Pill(c, p, statusText, tagFg, tagBg, dot)
			mygoui.Spacer(c)
			if widget.SmallButton(c, p, icons.Settings,
				locales.SettingsSysproxyDetailButton(), false).Clicked() {
				s.sysproxyDlg = dialog.NewSysproxyDetail(snap.Settings)
			}
		})
		if detail.PACURL != "" {
			mygoui.Text(c, locales.SettingsSysproxyPACLabel(detail.PACURL)).
				FontSize(theme.TextMicro).TextColor(p.TextMuted).SingleLine()
		} else if detail.Host != "" && detail.Port > 0 {
			mygoui.Text(c, locales.SettingsSysproxyAddrLabel(detail.Host, strconv.Itoa(detail.Port))).
				FontSize(theme.TextMicro).TextColor(p.TextMuted).SingleLine()
		}
		if detail.BypassSummary != "" {
			mygoui.Text(c, locales.SettingsSysproxyBypassLabel(detail.BypassSummary)).
				FontSize(theme.TextMicro).TextColor(p.TextFaint).Lines(0, 2)
		}
	})
}

// settingsNetworkSection 绘制网络监视的只读说明。
func (s *Shell) settingsNetworkSection(c *mygoui.Context, p theme.Palette) {
	mygoui.Column(c).Gap(theme.SpaceXS).Children(func() {
		mygoui.Text(c, locales.NetworkLabel()).
			FontSize(theme.TextBody).
			TextColor(p.Text).
			SingleLine()
		mygoui.Text(c, locales.NetworkBody()).
			FontSize(theme.TextMicro).
			TextColor(p.TextFaint).
			Lines(0, 2)
	})
}

// settingsFailuresSection 绘制待处理失败项列表。
func (s *Shell) settingsFailuresSection(c *mygoui.Context, snap app.Snapshot, p theme.Palette) {
	mygoui.Column(c).Gap(theme.SpaceXS).Children(func() {
		widget.SectionTitle(c, p, locales.FailuresTitle())
		for _, f := range snap.System.Failures {
			s.failureRow(c, p, f)
		}
	})
}

// failureRow 绘制一条失败项：原因、重试与查看日志。
func (s *Shell) failureRow(c *mygoui.Context, p theme.Palette, f app.PendingFailure) {
	summary := failureSummary(f.Message)
	mygoui.Row(c).Gap(theme.SpaceS).AlignItems(mygoui.Center).Children(func() {
		mygoui.Icon(c, icons.Warning).FontSize(12).TextColor(p.OrangeText)
		mygoui.Text(c, f.Message).
			FontSize(theme.TextSmall).
			TextColor(p.TextMuted).
			Lines(0, 2)
		mygoui.Spacer(c)
		if widget.SmallButton(c, p, icons.Refresh, locales.FailureRetry(summary), false).Clicked() {
			if err := s.app.RetryFailure(f.ID); err != nil {
				logUIFailure("重试失败项失败", err)
			}
		}
		if widget.SmallButton(c, p, icons.Logs, locales.FailureViewLogs(), false).Clicked() {
			s.Navigate("/logs")
		}
	})
}

// failureSummary 取失败原因的前 24 个字符作为按钮摘要。
func failureSummary(message string) string {
	runes := []rune(message)
	if len(runes) <= 24 {
		return message
	}
	return string(runes[:24]) + "…"
}

// logUIFailure 记录界面动作失败（脱敏，不打断交互）。
func logUIFailure(msg string, err error) {
	if err == nil {
		return
	}
	slog.Warn(msg, "err", logger.Sanitize(err.Error()))
}
