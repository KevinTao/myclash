package dialog

import (
	"strings"

	mygoui "github.com/egoist/mygo/ui"

	"github.com/myclash/myclash/internal/app"
	"github.com/myclash/myclash/internal/config/verge"
	"github.com/myclash/myclash/internal/net/sysproxy"
	"github.com/myclash/myclash/internal/ui/theme"
	"github.com/myclash/myclash/internal/ui/widget"
	"github.com/myclash/myclash/locales"
)

// SysproxyDetail 是系统代理细节与 PAC 编辑对话框的草稿状态（ST-30）。
type SysproxyDetail struct {
	// Open 控制对话框显隐。
	Open bool
	// ProxyHost 是代理主机输入值。
	ProxyHost string
	// Bypass 是绕过列表文本输入值。
	Bypass string
	// EnablePAC 控制是否启用 PAC 模式。
	EnablePAC bool
	// PACContent 是 PAC 脚本编辑缓冲。
	PACContent string
	// PACURL 是内置 PAC 服务地址提示（只读）。
	PACURL string
	// Error 是校验或保存失败的行内提示。
	Error string
}

// SysproxyDetailActions 是系统代理细节对话框的保存回调。
type SysproxyDetailActions struct {
	// Save 保存配置；返回非空错误时保留对话框并展示行内错误。
	Save func(app.SysproxyDetailInput) error
}

// NewSysproxyDetail 从设置视图初始化对话框草稿。
func NewSysproxyDetail(view app.SettingsView) SysproxyDetail {
	bypass := view.Config.SystemProxyBypass
	if strings.TrimSpace(bypass) == "" {
		bypass = strings.Join(sysproxy.DefaultBypass(), "\n")
	}
	pacScript := view.Config.PACContent
	if strings.TrimSpace(pacScript) == "" {
		pacScript = verge.DefaultPACContent
	}
	return SysproxyDetail{
		Open:       true,
		ProxyHost:  view.Config.ProxyHost,
		Bypass:     bypass,
		EnablePAC:  view.Config.EnableSystemProxyPAC,
		PACContent: pacScript,
		PACURL:     view.PACURL,
	}
}

// SysproxyDetailDialog 绘制系统代理细节与 PAC 编辑对话框。
func SysproxyDetailDialog(c *mygoui.Context, d *SysproxyDetail, actions SysproxyDetailActions) {
	if !d.Open {
		return
	}
	p := theme.PaletteFor(c)
	mygoui.Modal(c, &d.Open, func() {
		mygoui.Column(c).Width(500).Gap(theme.SpaceM).Children(func() {
			mygoui.Text(c, locales.SysproxyDetailTitle()).
				FontSize(theme.TextTitle).
				FontWeight(600).
				TextColor(p.Text)
			sysproxyHostRow(c, d, p)
			sysproxyBypassSection(c, d, p)
			sysproxyPACSection(c, d, p)
			if d.Error != "" {
				mygoui.Text(c, d.Error).
					FontSize(theme.TextSmall).
					TextColor(p.RedText).
					Lines(0, 3)
			}
			sysproxyDetailFooter(c, d, p, actions)
		})
	})
}

// sysproxyHostRow 绘制代理主机输入框。
func sysproxyHostRow(c *mygoui.Context, d *SysproxyDetail, p theme.Palette) {
	mygoui.Column(c).Gap(theme.SpaceXS).Children(func() {
		mygoui.Text(c, locales.SysproxyDetailHost()).
			FontSize(theme.TextSmall).
			TextColor(p.TextMuted).
			SingleLine()
		mygoui.TextInput(c, &d.ProxyHost).
			FillWidth().
			Label(locales.SysproxyDetailHost()).
			Placeholder(verge.DefaultProxyHost)
	})
}

// sysproxyBypassSection 绘制绕过列表编辑区与恢复默认按钮。
func sysproxyBypassSection(c *mygoui.Context, d *SysproxyDetail, p theme.Palette) {
	mygoui.Column(c).Gap(theme.SpaceXS).Children(func() {
		mygoui.Row(c).AlignItems(mygoui.Center).Children(func() {
			mygoui.Text(c, locales.SysproxyDetailBypass()).
				FontSize(theme.TextSmall).
				TextColor(p.TextMuted).
				SingleLine()
			mygoui.Spacer(c)
			if widget.SmallButton(c, p, nil, locales.SysproxyDetailResetBypass(), false).Clicked() {
				d.Bypass = strings.Join(sysproxy.DefaultBypass(), "\n")
				d.Error = ""
			}
		})
		mygoui.TextArea(c, &d.Bypass).
			Height(72).
			Label(locales.SysproxyDetailBypass())
	})
}

// sysproxyPACSection 绘制 PAC 开关、本地地址提示与脚本编辑区。
func sysproxyPACSection(c *mygoui.Context, d *SysproxyDetail, p theme.Palette) {
	mygoui.Column(c).Gap(theme.SpaceXS).Children(func() {
		mygoui.Row(c).Gap(theme.SpaceS).AlignItems(mygoui.Center).Children(func() {
			mygoui.Switch(c, &d.EnablePAC).Label(locales.SysproxyDetailEnablePAC())
			mygoui.Text(c, locales.SysproxyDetailEnablePAC()).
				FontSize(theme.TextBody).
				TextColor(p.Text).
				SingleLine()
			mygoui.Spacer(c)
			if widget.SmallButton(c, p, nil, locales.SysproxyDetailResetPAC(), false).Clicked() {
				d.PACContent = verge.DefaultPACContent
				d.Error = ""
			}
		})
		if d.PACURL != "" {
			mygoui.Text(c, locales.SysproxyDetailPACURLHint(d.PACURL)).
				FontSize(theme.TextMicro).
				TextColor(p.TextFaint).
				SingleLine()
		}
		mygoui.TextArea(c, &d.PACContent).
			Height(88).
			Label(locales.SysproxyDetailPACScript())
	})
}

// sysproxyDetailFooter 绘制取消与保存按钮。
func sysproxyDetailFooter(
	c *mygoui.Context, d *SysproxyDetail, p theme.Palette, actions SysproxyDetailActions,
) {
	mygoui.Row(c).Gap(theme.SpaceS).Justify(mygoui.End).Children(func() {
		if widget.SmallButton(c, p, nil, locales.ActionCancel(), false).Clicked() {
			d.Open = false
		}
		if widget.SmallButton(c, p, nil, locales.SysproxyDetailSave(), true).Clicked() {
			submitSysproxyDetail(d, actions)
		}
	})
}

// submitSysproxyDetail 触发保存回调并在出错时保留对话框展示原因。
func submitSysproxyDetail(d *SysproxyDetail, actions SysproxyDetailActions) {
	d.Error = ""
	if actions.Save == nil {
		d.Open = false
		return
	}
	err := actions.Save(app.SysproxyDetailInput{
		ProxyHost:  d.ProxyHost,
		Bypass:     d.Bypass,
		EnablePAC:  d.EnablePAC,
		PACContent: d.PACContent,
	})
	if err != nil {
		d.Error = err.Error()
		return
	}
	d.Open = false
}
