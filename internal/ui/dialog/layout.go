package dialog

import (
	mygoui "github.com/egoist/mygo/ui"

	"github.com/myclash/myclash/internal/config/verge"
	"github.com/myclash/myclash/internal/ui/theme"
	"github.com/myclash/myclash/internal/ui/widget"
	"github.com/myclash/myclash/locales"
)

// 布局对话框的下拉枚举选项。
var (
	trayStyleOptions = []string{
		verge.TrayStyleMonochrome, verge.TrayStyleColorful, verge.TrayStyleHidden,
	}
	notifyPosOptions = []string{
		verge.NotifyTopRight, verge.NotifyBottomRight, verge.NotifyTopLeft, verge.NotifyBottomLeft,
	}
)

// LayoutSettings 是布局与托盘细节对话框的草稿状态（ST-23）。
type LayoutSettings struct {
	// Open 控制对话框显隐。
	Open bool
	// TrafficGraph 控制首页流量图显隐。
	TrafficGraph bool
	// MemoryUsage 控制内核内存占用显隐。
	MemoryUsage bool
	// ProxyGroupIcon 控制策略组图标显隐。
	ProxyGroupIcon bool
	// CollapseNav 控制侧栏导航折叠。
	CollapseNav bool
	// SystemTitleBar 控制优先系统标题栏。
	SystemTitleBar bool
	// PauseTrafficOnBlur 控制失焦暂停流量图渲染。
	PauseTrafficOnBlur bool
	// TrayShowSpeed 控制托盘显示实时网速。
	TrayShowSpeed bool
	// TrayIconStyle 是托盘图标风格。
	TrayIconStyle string
	// NotificationPosition 是通知弹出位置。
	NotificationPosition string
	// Error 是保存失败的行内提示。
	Error string
}

// LayoutSettingsActions 是布局对话框的保存回调。
type LayoutSettingsActions struct {
	// Save 保存布局与托盘偏好。
	Save func(verge.LayoutSetting) error
}

// NewLayoutSettings 从 verge.LayoutSetting 初始化对话框草稿。
func NewLayoutSettings(ls verge.LayoutSetting) LayoutSettings {
	return LayoutSettings{
		Open:                 true,
		TrafficGraph:         ls.ShowTrafficGraph(),
		MemoryUsage:          ls.ShowMemoryUsage(),
		ProxyGroupIcon:       ls.ShowProxyGroupIcon(),
		CollapseNav:          ls.CollapseNav,
		SystemTitleBar:       ls.SystemTitleBar,
		PauseTrafficOnBlur:   ls.ShouldPauseTrafficOnBlur(),
		TrayShowSpeed:        ls.TrayShowSpeed,
		TrayIconStyle:        ls.TrayIconStyle,
		NotificationPosition: ls.NotificationPosition,
	}
}

// LayoutSettingsDialog 绘制布局与托盘细节对话框。
func LayoutSettingsDialog(c *mygoui.Context, d *LayoutSettings, act LayoutSettingsActions) {
	renderSettingsModal(c, &d.Open, 480, locales.LayoutDialogTitle(), d.Error,
		func(p theme.Palette) {
			layoutCheckboxes(c, d)
			layoutSelects(c, p, d)
		},
		func(p theme.Palette) {
			layoutFooter(c, p, d, act)
		},
	)
}

// layoutCheckboxes 绘制全部布局与托盘布尔选项。
func layoutCheckboxes(c *mygoui.Context, d *LayoutSettings) {
	mygoui.Column(c).Gap(6).Children(func() {
		mygoui.Checkbox(c, &d.TrafficGraph, locales.LayoutTrafficGraph())
		mygoui.Checkbox(c, &d.MemoryUsage, locales.LayoutMemoryUsage())
		mygoui.Checkbox(c, &d.ProxyGroupIcon, locales.LayoutProxyGroupIcon())
		mygoui.Checkbox(c, &d.CollapseNav, locales.LayoutCollapseNav())
		mygoui.Checkbox(c, &d.SystemTitleBar, locales.LayoutSystemTitleBar())
		mygoui.Checkbox(c, &d.PauseTrafficOnBlur, locales.LayoutPauseTrafficOnBlur())
		mygoui.Checkbox(c, &d.TrayShowSpeed, locales.LayoutTrayShowSpeed())
	})
}

// layoutSelects 绘制托盘图标风格与通知位置下拉框。
func layoutSelects(c *mygoui.Context, p theme.Palette, d *LayoutSettings) {
	mygoui.Row(c).Gap(theme.SpaceM).Children(func() {
		mygoui.Column(c).Grow(1).Gap(4).Children(func() {
			mygoui.Text(c, locales.LayoutTrayStyle()).FontSize(theme.TextMicro).TextColor(p.TextMuted)
			mygoui.Select(c, &d.TrayIconStyle, trayStyleOptions).Label(locales.LayoutTrayStyle())
		})
		mygoui.Column(c).Grow(1).Gap(4).Children(func() {
			mygoui.Text(c, locales.LayoutNotifyPosition()).FontSize(theme.TextMicro).TextColor(p.TextMuted)
			mygoui.Select(c, &d.NotificationPosition, notifyPosOptions).Label(locales.LayoutNotifyPosition())
		})
	})
}

// layoutFooter 绘制取消与保存按钮。
func layoutFooter(
	c *mygoui.Context, p theme.Palette, d *LayoutSettings, act LayoutSettingsActions,
) {
	mygoui.Row(c).Gap(theme.SpaceS).Justify(mygoui.End).Children(func() {
		if widget.SmallButton(c, p, nil, locales.ActionCancel(), false).Clicked() {
			d.Open = false
		}
		if widget.SmallButton(c, p, nil, locales.LayoutSave(), true).Clicked() {
			d.Error = ""
			if act.Save != nil {
				err := act.Save(verge.LayoutSetting{
					TrafficGraph:         verge.Bool(d.TrafficGraph),
					MemoryUsage:          verge.Bool(d.MemoryUsage),
					ProxyGroupIcon:       verge.Bool(d.ProxyGroupIcon),
					CollapseNav:          d.CollapseNav,
					SystemTitleBar:       d.SystemTitleBar,
					PauseTrafficOnBlur:   verge.Bool(d.PauseTrafficOnBlur),
					TrayShowSpeed:        d.TrayShowSpeed,
					TrayIconStyle:        d.TrayIconStyle,
					NotificationPosition: d.NotificationPosition,
				})
				if err != nil {
					d.Error = err.Error()
					return
				}
			}
			d.Open = false
		}
	})
}
