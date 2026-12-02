package ui

import (
	"context"
	"runtime"

	mygoui "github.com/egoist/mygo/ui"
	ggcheckbox "github.com/kevintao/goglass/components/checkbox"
	ggdropdown "github.com/kevintao/goglass/components/dropdown"
	gginput "github.com/kevintao/goglass/components/input"

	"github.com/myclash/myclash/internal/app"
	"github.com/myclash/myclash/internal/ui/dialog"
	"github.com/myclash/myclash/internal/ui/icons"
	"github.com/myclash/myclash/internal/ui/theme"
	"github.com/myclash/myclash/internal/ui/widget"
	"github.com/myclash/myclash/locales"
)

// clashLogLevels 是内核日志级别下拉选项（ST-09）。
var clashLogLevels = []string{"debug", "info", "warning", "error", "silent"}

// clashBasicDraft 保存 Clash 基础开关的界面编辑状态。
type clashBasicDraft struct {
	initialized  bool
	allowLAN     bool
	bindAddress  string
	ipv6         bool
	unifiedDelay bool
	logLevel     string
}

// clashDialogs 归组 Clash 内核分组下的 6 个对话框状态。
type clashDialogs struct {
	ports      dialog.Ports
	controller dialog.Controller
	webui      dialog.WebUI
	tunnels    dialog.Tunnels
	interfaces dialog.Interfaces
	dns        dialog.DNSOverride
}

// settingsClashGroup 绘制「Clash 内核」设置分组卡片（ST-06～ST-19）。
func (s *Shell) settingsClashGroup(c *mygoui.Context, snap app.Snapshot, p theme.Palette) {
	s.syncClashBasicDraft(snap)
	widget.CardTitled(c, p, locales.SettingsGroupClash(), func() {
		mygoui.Text(c, locales.ClashSettingsBody()).
			FontSize(theme.TextSmall).
			TextColor(p.TextMuted).
			Lines(0, 3)
		s.clashBasicSection(c, p)
		widget.Divider(c, p)
		s.clashDialogsSection(c, snap, p)
		widget.Divider(c, p)
		s.clashGeoSection(c, snap, p)
	})
}

// syncClashBasicDraft 首次进入分组时从快照初始化编辑草稿。
func (s *Shell) syncClashBasicDraft(snap app.Snapshot) {
	if s.clashBasic.initialized {
		return
	}
	cfg := snap.Settings.Config
	s.clashBasic = clashBasicDraft{
		initialized:  true,
		allowLAN:     cfg.AllowLAN,
		bindAddress:  cfg.BindAddress,
		ipv6:         cfg.IPv6,
		unifiedDelay: cfg.UnifiedDelayEnabled(),
		logLevel:     cfg.ClashLogLevel,
	}
}

// clashBasicSection 绘制 allow-lan、绑定地址、IPv6、统一延时与日志级别表单。
func (s *Shell) clashBasicSection(c *mygoui.Context, p theme.Palette) {
	d := &s.clashBasic
	mygoui.Column(c).Gap(theme.SpaceS).Children(func() {
		mygoui.Row(c).Gap(theme.SpaceL).Wrap().Children(func() {
			ggcheckbox.New(c, &d.allowLAN, ggcheckbox.Label(locales.ClashAllowLAN()), checkboxSkin(p))
			ggcheckbox.New(c, &d.ipv6, ggcheckbox.Label(locales.ClashIPv6()), checkboxSkin(p))
			ggcheckbox.New(c, &d.unifiedDelay, ggcheckbox.Label(locales.ClashUnifiedDelay()), checkboxSkin(p))
		})
		mygoui.Row(c).Gap(theme.SpaceM).AlignItems(mygoui.End).Children(func() {
			mygoui.Column(c).Grow(1).Gap(4).Children(func() {
				mygoui.Text(c, locales.ClashBindAddress()).
					FontSize(theme.TextMicro).TextColor(p.TextMuted).SingleLine()
				gginput.New(c, &d.bindAddress, gginput.SM, inputSkin(p), gginput.Name(locales.ClashBindAddress())).FillWidth()
			})
			mygoui.Column(c).Width(160).Gap(4).Children(func() {
				mygoui.Text(c, locales.ClashLogLevel()).
					FontSize(theme.TextMicro).TextColor(p.TextMuted).SingleLine()
				idx := 0
				for i, lv := range clashLogLevels {
					if lv == d.logLevel {
						idx = i
						break
					}
				}
				dd := ggdropdown.New(c, &idx, ggdropdown.Labels(clashLogLevels...),
					ggdropdown.SM, dropdownSkin(p), ggdropdown.Name(locales.ClashLogLevel()),
				)
				dd.FillWidth()
				if idx >= 0 && idx < len(clashLogLevels) {
					d.logLevel = clashLogLevels[idx]
				}
			})
			if widget.SmallButton(c, p, nil, locales.ClashApplyBasic(), true).Clicked() {
				err := s.app.UpdateClashBasic(
					d.allowLAN, d.bindAddress, d.ipv6, d.unifiedDelay, d.logLevel,
				)
				logUIFailure("保存 Clash 基础设置失败", err)
			}
		})
	})
}

// clashDialogsSection 绘制 6 个 Clash 内核设置弹窗入口（含 Windows 专属 UWP 提示）。
func (s *Shell) clashDialogsSection(c *mygoui.Context, snap app.Snapshot, p theme.Palette) {
	cfg := snap.Settings.Config
	mygoui.Row(c).Gap(theme.SpaceS).Wrap().Children(func() {
		if widget.SmallButton(c, p, icons.Settings, locales.ClashPortsButton(), false).Clicked() {
			s.clashDlgs.ports = dialog.NewPorts(cfg)
		}
		if widget.SmallButton(c, p, icons.Settings, locales.ClashControllerButton(), false).Clicked() {
			s.clashDlgs.controller = dialog.NewController(cfg)
		}
		if widget.SmallButton(c, p, icons.Profiles, locales.ClashWebUIButton(), false).Clicked() {
			s.clashDlgs.webui = dialog.NewWebUI(cfg.WebUIList)
		}
		if widget.SmallButton(c, p, icons.Rules, locales.ClashTunnelsButton(), false).Clicked() {
			s.clashDlgs.tunnels = dialog.NewTunnels(cfg.Tunnels)
		}
		if widget.SmallButton(c, p, icons.Connections, locales.ClashInterfacesButton(), false).Clicked() {
			s.openInterfacesDialog()
		}
		if widget.SmallButton(c, p, icons.Settings, locales.ClashDNSButton(), false).Clicked() {
			s.openDNSOverrideDialog()
		}
		if runtime.GOOS == "windows" {
			widget.SmallButton(c, p, icons.Settings, locales.ClashUWPButton(), false)
		}
	})
}

// clashGeoSection 绘制 Geo 数据手动更新按钮与最近错误提示（ST-15）。
func (s *Shell) clashGeoSection(c *mygoui.Context, snap app.Snapshot, p theme.Palette) {
	label := locales.ClashGeoUpdate()
	if snap.Settings.GeoUpdating {
		label = locales.ClashGeoUpdating()
	}
	mygoui.Column(c).Gap(theme.SpaceXS).Children(func() {
		mygoui.Row(c).Gap(theme.SpaceS).AlignItems(mygoui.Center).Children(func() {
			btn := widget.SmallButton(c, p, icons.Refresh, label, false)
			btn.Disabled(snap.Settings.GeoUpdating)
			if btn.Clicked() && !snap.Settings.GeoUpdating {
				go func() {
					if err := s.app.UpdateGeoData(context.Background()); err != nil {
						logUIFailure("更新 Geo 数据失败", err)
					}
				}()
			}
		})
		if snap.Settings.GeoLastError != "" {
			mygoui.Text(c, snap.Settings.GeoLastError).
				FontSize(theme.TextMicro).TextColor(p.RedText).Lines(0, 2)
		}
	})
}

// openInterfacesDialog 枚举本机网络接口并打开只读查看弹窗。
func (s *Shell) openInterfacesDialog() {
	items, err := s.app.ListNetworkInterfaces()
	dlg := dialog.Interfaces{Open: true, Items: items}
	if err != nil {
		dlg.Error = err.Error()
	}
	s.clashDlgs.interfaces = dlg
}

// openDNSOverrideDialog 读取 dns_config.yaml 并打开 DNS 覆写对话框。
func (s *Shell) openDNSOverrideDialog() {
	cfg, err := s.app.LoadDNSOverride()
	dlg := dialog.NewDNSOverride(cfg)
	if err != nil {
		dlg.Error = err.Error()
	}
	s.clashDlgs.dns = dlg
}

// clashOverlay 渲染全部 6 个 Clash 内核设置对话框。
func (s *Shell) clashOverlay(c *mygoui.Context) {
	dialog.PortsDialog(c, &s.clashDlgs.ports, dialog.PortsActions{
		Save: s.app.SavePorts,
	})
	dialog.ControllerDialog(c, &s.clashDlgs.controller, dialog.ControllerActions{
		Save: s.app.SaveExternalController,
	})
	dialog.WebUIDialog(c, &s.clashDlgs.webui, dialog.WebUIActions{
		Save: s.app.SaveWebUIList,
		Open: s.app.OpenWebUI,
	})
	dialog.TunnelsDialog(c, &s.clashDlgs.tunnels, dialog.TunnelsActions{
		Save: s.app.SaveTunnels,
	})
	dialog.InterfacesDialog(c, &s.clashDlgs.interfaces, dialog.InterfacesActions{
		Refresh: s.app.ListNetworkInterfaces,
	})
	dialog.DNSOverrideDialog(c, &s.clashDlgs.dns, dialog.DNSOverrideActions{
		Save: s.app.SaveDNSOverride,
	})
}
