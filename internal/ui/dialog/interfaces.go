package dialog

import (
	"strings"

	mygoui "github.com/egoist/mygo/ui"

	"github.com/myclash/myclash/internal/app"
	"github.com/myclash/myclash/internal/ui/theme"
	"github.com/myclash/myclash/internal/ui/widget"
	"github.com/myclash/myclash/locales"
)

// Interfaces 是只读本机网络接口查看对话框的状态（ST-18）。
type Interfaces struct {
	// Open 控制对话框显隐。
	Open bool
	// Items 是读取到的网卡列表快照。
	Items []app.NetworkInterfaceInfo
	// Error 是枚举失败时的提示。
	Error string
}

// InterfacesActions 是网络接口对话框的刷新回调。
type InterfacesActions struct {
	// Refresh 重新枚举本机网络接口。
	Refresh func() ([]app.NetworkInterfaceInfo, error)
}

// InterfacesDialog 绘制只读网络接口列表对话框。
func InterfacesDialog(c *mygoui.Context, d *Interfaces, act InterfacesActions) {
	if !d.Open {
		return
	}
	p := theme.PaletteFor(c)
	mygoui.Modal(c, &d.Open, func() {
		mygoui.Column(c).Width(540).Gap(theme.SpaceM).Children(func() {
			mygoui.Row(c).AlignItems(mygoui.Center).Children(func() {
				mygoui.Text(c, locales.ClashInterfacesTitle()).
					FontSize(theme.TextTitle).FontWeight(600).TextColor(p.Text)
				mygoui.Spacer(c)
				if widget.SmallButton(c, p, nil, locales.ClashInterfacesRefresh(), false).Clicked() {
					refreshInterfaces(d, act)
				}
			})
			if d.Error != "" {
				mygoui.Text(c, d.Error).FontSize(theme.TextSmall).TextColor(p.RedText).Lines(0, 2)
			}
			mygoui.Scroll(c).MaxHeight(300).Gap(theme.SpaceS).Children(func() {
				for _, item := range d.Items {
					interfaceCardRow(c, p, item)
				}
			})
			mygoui.Row(c).Justify(mygoui.End).Children(func() {
				if widget.SmallButton(c, p, nil, locales.TunGuideClose(), true).Clicked() {
					d.Open = false
				}
			})
		})
	})
}

// refreshInterfaces 调用刷新回调更新列表。
func refreshInterfaces(d *Interfaces, act InterfacesActions) {
	if act.Refresh == nil {
		return
	}
	items, err := act.Refresh()
	if err != nil {
		d.Error = err.Error()
		return
	}
	d.Error = ""
	d.Items = items
}

// interfaceCardRow 渲染单张网卡的名称、MAC 与 IPv4/IPv6 地址。
func interfaceCardRow(c *mygoui.Context, p theme.Palette, item app.NetworkInterfaceInfo) {
	mygoui.Column(c).
		Padding(theme.SpaceS, theme.SpaceM).
		Radius(theme.RadiusRow).
		Background(p.Fill).
		Gap(2).
		Children(func() {
			header := item.Name
			if item.MAC != "" {
				header += "  (" + item.MAC + ")"
			}
			mygoui.Text(c, header).FontSize(theme.TextBody).FontWeight(600).TextColor(p.Text).SingleLine()
			if len(item.IPv4) > 0 {
				mygoui.Text(c, "IPv4: "+strings.Join(item.IPv4, ", ")).
					FontSize(theme.TextMicro).TextColor(p.TextMuted).Lines(0, 2)
			}
			if len(item.IPv6) > 0 {
				mygoui.Text(c, "IPv6: "+strings.Join(item.IPv6, ", ")).
					FontSize(theme.TextMicro).TextColor(p.TextFaint).Lines(0, 2)
			}
		})
}
