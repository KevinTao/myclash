package ui

import (
	mygoui "github.com/egoist/mygo/ui"
	gginput "github.com/kevintao/goglass/components/input"

	"github.com/myclash/myclash/internal/app"
	"github.com/myclash/myclash/internal/config/verge"
	"github.com/myclash/myclash/internal/ui/dialog"
	"github.com/myclash/myclash/internal/ui/icons"
	"github.com/myclash/myclash/internal/ui/theme"
	"github.com/myclash/myclash/internal/ui/widget"
	"github.com/myclash/myclash/locales"
)

// generalDialogs 归组基础与热键分组的 2 个弹窗状态及脚本草稿。
type generalDialogs struct {
	hotkeys       dialog.Hotkeys
	misc          dialog.MiscSettings
	scriptDraft   string
	scriptSynced  bool
	lastScriptCfg string
}

// settingsGeneralGroup 绘制「基础与热键」分组卡片（ST-24～ST-29a）。
func (s *Shell) settingsGeneralGroup(c *mygoui.Context, snap app.Snapshot, p theme.Palette) {
	cfg := snap.Settings.Config
	s.syncStartupScriptDraft(cfg.StartupScript)
	widget.CardTitled(c, p, locales.SettingsGroupGeneral(), func() {
		mygoui.Text(c, locales.GeneralBody()).
			FontSize(theme.TextSmall).TextColor(p.TextMuted).Lines(0, 2)
		s.generalTrayClickRow(c, cfg, p)
		widget.Divider(c, p)
		s.generalStartPageRow(c, cfg, p)
		widget.Divider(c, p)
		s.generalStartupScriptRow(c, p)
		widget.Divider(c, p)
		s.generalDialogButtons(c, cfg, p)
	})
}

// syncStartupScriptDraft 仅在磁盘值变化或首次进入时同步启动脚本草稿。
func (s *Shell) syncStartupScriptDraft(saved string) {
	if !s.generalDlgs.scriptSynced || s.generalDlgs.lastScriptCfg != saved {
		s.generalDlgs.scriptDraft = saved
		s.generalDlgs.lastScriptCfg = saved
		s.generalDlgs.scriptSynced = true
	}
}

// generalTrayClickRow 绘制托盘左键点击行为切换行（ST-24）。
func (s *Shell) generalTrayClickRow(c *mygoui.Context, cfg verge.Config, p theme.Palette) {
	settingsChoiceRow(c, p, locales.GeneralTrayClick(), cfg.TrayClick, []settingChoice{
		{verge.TrayPopover, locales.GeneralTrayPopover()},
		{verge.TrayShowWindow, locales.GeneralTrayShowWindow()},
		{verge.TrayMenu, locales.GeneralTrayMenu()},
		{verge.TrayNone, locales.GeneralTrayNone()},
	}, func(action string) {
		logUIFailure("保存托盘点击行为失败", s.app.SetTrayClick(action))
	})
}

// generalStartPageRow 绘制启动页选择行（含「记住上次」，ST-25）。
func (s *Shell) generalStartPageRow(c *mygoui.Context, cfg verge.Config, p theme.Palette) {
	settingsChoiceRow(c, p, locales.GeneralStartPage(), cfg.StartPage, []settingChoice{
		{app.StartPageLast, locales.GeneralStartPageLast()},
		{"/", locales.NavHome()},
		{"/proxies", locales.NavProxies()},
		{"/profiles", locales.NavProfiles()},
		{"/connections", locales.NavConnections()},
		{"/logs", locales.NavLogs()},
	}, func(route string) {
		logUIFailure("保存启动页失败", s.app.SetStartPage(route))
	})
}

// generalStartupScriptRow 绘制启动脚本路径输入框与保存按钮（ST-26）。
func (s *Shell) generalStartupScriptRow(c *mygoui.Context, p theme.Palette) {
	mygoui.Row(c).Gap(theme.SpaceS).AlignItems(mygoui.Center).Children(func() {
		gginput.New(c, &s.generalDlgs.scriptDraft,
			gginput.SM,
			inputSkin(p),
			gginput.Name(locales.GeneralStartupScript()),
			gginput.Placeholder(locales.GeneralStartupScriptPlaceholder()),
		).Grow(1)
		if widget.SmallButton(c, p, nil, locales.GeneralStartupScriptSave(), false).Clicked() {
			logUIFailure("保存启动脚本失败", s.app.SetStartupScript(s.generalDlgs.scriptDraft))
		}
	})
}

// generalDialogButtons 绘制全局热键与杂项设置弹窗入口（ST-28、ST-29、ST-29a）。
func (s *Shell) generalDialogButtons(c *mygoui.Context, cfg verge.Config, p theme.Palette) {
	mygoui.Row(c).Gap(theme.SpaceS).Wrap().Children(func() {
		if widget.SmallButton(c, p, icons.Settings,
			locales.GeneralHotkeysButton(), false).Clicked() {
			s.generalDlgs.hotkeys.OpenFrom(cfg)
		}
		if widget.SmallButton(c, p, icons.Settings,
			locales.GeneralMiscButton(), false).Clicked() {
			s.generalDlgs.misc.OpenFrom(cfg)
		}
	})
}

// generalOverlay 渲染全局热键与杂项设置对话框。
func (s *Shell) generalOverlay(c *mygoui.Context) {
	dialog.HotkeysDialog(c, &s.generalDlgs.hotkeys, dialog.HotkeysActions{
		Save: s.app.SaveHotkeys,
	})
	dialog.MiscSettingsDialog(c, &s.generalDlgs.misc, dialog.MiscSettingsActions{
		Save: s.app.SaveMiscSettings,
	})
}
