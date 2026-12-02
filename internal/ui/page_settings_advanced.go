package ui

import (
	"context"

	mygoui "github.com/egoist/mygo/ui"
	ggcheckbox "github.com/kevintao/goglass/components/checkbox"

	"github.com/myclash/myclash/internal/app"
	"github.com/myclash/myclash/internal/config/verge"
	"github.com/myclash/myclash/internal/ui/dialog"
	"github.com/myclash/myclash/internal/ui/icons"
	"github.com/myclash/myclash/internal/ui/theme"
	"github.com/myclash/myclash/internal/ui/widget"
	"github.com/myclash/myclash/locales"
)

// 关于页公开外链常量（均走系统浏览器打开，绝不使用 WebView）。
const (
	aboutGitHubURL = "https://github.com/myclash/myclash"
	aboutDocsURL   = "https://github.com/myclash/myclash/tree/main/docs"
)

// settingsAdvancedGroup 绘制「高级设置」分组卡片（ST-27、ST-36、ST-37、ST-38）。
func (s *Shell) settingsAdvancedGroup(c *mygoui.Context, snap app.Snapshot, p theme.Palette) {
	cfg := snap.Settings.Config
	widget.CardTitled(c, p, locales.SettingsGroupAdvanced(), func() {
		mygoui.Text(c, locales.AdvancedBody()).
			FontSize(theme.TextSmall).TextColor(p.TextMuted).Lines(0, 2)
		s.advancedEnvRow(c, cfg, p)
		widget.Divider(c, p)
		s.advancedLightweightRow(c, cfg, p)
		widget.Divider(c, p)
		s.advancedDirAndDiagRow(c, p)
	})
	widget.CardTitled(c, p, locales.AdvancedRecoveryTitle(), func() {
		s.advancedRecoveryRow(c, p)
	})
}

// advancedEnvRow 绘制 5 种 shell 代理环境变量选择与一键复制行（ST-27）。
func (s *Shell) advancedEnvRow(c *mygoui.Context, cfg verge.Config, p theme.Palette) {
	mygoui.Column(c).Gap(theme.SpaceS).Children(func() {
		settingsChoiceRow(c, p, locales.AdvancedEnvType(), cfg.EnvType, []settingChoice{
			{verge.EnvBash, "Bash / Zsh"},
			{verge.EnvCmd, "CMD"},
			{verge.EnvPowerShell, "PowerShell"},
			{verge.EnvNushell, "Nushell"},
			{verge.EnvFish, "Fish"},
		}, func(sh string) {
			logUIFailure("保存终端类型失败", s.app.SetEnvType(sh))
		})
		mygoui.Row(c).Gap(theme.SpaceS).Children(func() {
			if widget.SmallButton(c, p, nil, locales.AdvancedCopyEnv(), true).Clicked() {
				_, err := s.app.CopyProxyEnv(cfg.EnvType)
				logUIFailure("复制代理环境变量失败", err)
			}
		})
	})
}

// advancedLightweightRow 绘制轻量模式配置弹窗与立即进入入口（ST-38）。
func (s *Shell) advancedLightweightRow(c *mygoui.Context, cfg verge.Config, p theme.Palette) {
	mygoui.Row(c).Gap(theme.SpaceS).Wrap().Children(func() {
		if widget.SmallButton(c, p, icons.Settings,
			locales.AdvancedLightweightButton(), false).Clicked() {
			s.lwDlg.OpenFrom(cfg)
		}
		if widget.SmallButton(c, p, nil, locales.AdvancedLightweightNow(), false).Clicked() {
			s.app.EnterLightweightMode()
		}
	})
}

// advancedDirAndDiagRow 绘制配置/内核/日志目录入口与脱敏诊断复制按钮（ST-36）。
func (s *Shell) advancedDirAndDiagRow(c *mygoui.Context, p theme.Palette) {
	mygoui.Row(c).Gap(theme.SpaceS).Wrap().Children(func() {
		if widget.SmallButton(c, p, icons.Folder,
			locales.AdvancedOpenConfigDir(), false).Clicked() {
			logUIFailure("打开配置目录失败", s.app.OpenConfigDir())
		}
		if widget.SmallButton(c, p, icons.Folder,
			locales.AdvancedOpenCoreDir(), false).Clicked() {
			logUIFailure("打开内核目录失败", s.app.OpenCoreDir())
		}
		if widget.SmallButton(c, p, icons.Folder,
			locales.AdvancedOpenLogsDir(), false).Clicked() {
			logUIFailure("打开日志目录失败", s.app.OpenLogsDir())
		}
		if widget.SmallButton(c, p, nil, locales.AdvancedCopyDiag(), false).Clicked() {
			_, err := s.app.CopyDiagnostics()
			logUIFailure("复制诊断信息失败", err)
		}
	})
}

// advancedRecoveryRow 明确区分「重启内核」与「重启应用」两种恢复动作（ST-37）。
func (s *Shell) advancedRecoveryRow(c *mygoui.Context, p theme.Palette) {
	mygoui.Row(c).Gap(theme.SpaceS).Wrap().Children(func() {
		if widget.SmallButton(c, p, icons.Refresh,
			locales.AdvancedRestartCore(), false).Clicked() {
			s.app.RestartKernel()
		}
		if widget.SmallButton(c, p, icons.Refresh,
			locales.AdvancedRelaunchApp(), false).Clicked() {
			logUIFailure("重启应用失败", s.app.RelaunchApp())
		}
	})
}

// settingsAboutGroup 绘制「关于」分组卡片（版本复制、内核版本、GPL-3.0 与系统浏览器外链）。
func (s *Shell) settingsAboutGroup(c *mygoui.Context, snap app.Snapshot, p theme.Palette) {
	appVer := snap.Settings.AppVersion
	if appVer == "" {
		appVer = "dev"
	}
	coreVer := snap.Settings.CoreVersion
	if coreVer == "" {
		coreVer = "mihomo"
	}
	widget.CardTitled(c, p, locales.SettingsGroupAbout(), func() {
		mygoui.Text(c, locales.AboutBody()).
			FontSize(theme.TextSmall).TextColor(p.TextMuted).Lines(0, 2)
		aboutMetaRow(c, p, locales.AboutAppVersion(), appVer)
		aboutMetaRow(c, p, locales.AboutCoreVersion(), coreVer+" · "+locales.AboutCoreEmbeddedNote())
		aboutMetaRow(c, p, locales.AboutLicense(), "GPL-3.0")
		pre := snap.Settings.Config.UpdaterPrerelease
		ggcheckbox.New(c, &pre, ggcheckbox.Label(locales.AboutPrerelease()), checkboxSkin(p))
		if pre != snap.Settings.Config.UpdaterPrerelease {
			logUIFailure("保存预发布更新开关失败", s.app.SetUpdaterPrerelease(pre))
		}
		widget.Divider(c, p)
		mygoui.Row(c).Gap(theme.SpaceS).Wrap().Children(func() {
			if widget.SmallButton(c, p, icons.Refresh, locales.AboutCheckUpdate(), true).Clicked() {
				s.m6Dlgs.updater.Open = true
				go func() { _ = s.app.CheckUpdate(context.Background()) }()
			}
			if widget.SmallButton(c, p, nil, locales.AboutCopyVersion(), false).Clicked() {
				logUIFailure("复制版本号失败", s.app.CopyAppVersion())
			}
			if widget.SmallButton(c, p, nil, locales.AboutOpenGitHub(), false).Clicked() {
				logUIFailure("打开 GitHub 仓库失败", s.app.OpenExternalURL(aboutGitHubURL))
			}
			if widget.SmallButton(c, p, nil, locales.AboutOpenDocs(), false).Clicked() {
				logUIFailure("打开使用文档失败", s.app.OpenExternalURL(aboutDocsURL))
			}
		})
	})
}

// aboutMetaRow 绘制关于页的单行键值展示。
func aboutMetaRow(c *mygoui.Context, p theme.Palette, label, value string) {
	mygoui.Row(c).Gap(theme.SpaceS).AlignItems(mygoui.Center).Children(func() {
		mygoui.Text(c, label).FontSize(theme.TextBody).TextColor(p.TextMuted).SingleLine()
		mygoui.Spacer(c)
		mygoui.Text(c, value).FontSize(theme.TextBody).TextColor(p.Text).SingleLine()
	})
}

// advancedOverlay 渲染轻量模式设置弹窗。
func (s *Shell) advancedOverlay(c *mygoui.Context) {
	dialog.LightweightDialog(c, &s.lwDlg, dialog.LightweightActions{
		Save:     s.app.SaveLightweightSettings,
		EnterNow: s.app.EnterLightweightMode,
	})
}
