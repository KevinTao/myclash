package dialog

import (
	"strings"

	mygoui "github.com/egoist/mygo/ui"

	"github.com/myclash/myclash/internal/config/dns"
	"github.com/myclash/myclash/internal/ui/theme"
	"github.com/myclash/myclash/internal/ui/widget"
	"github.com/myclash/myclash/locales"
)

// DNSModeOptions 是 DNS 增强模式的合法选项。
var DNSModeOptions = []string{dns.ModeFakeIP, dns.ModeRedirHost}

// DNSOverride 是独立 DNS 覆写对话框的编辑状态（ST-19）。
type DNSOverride struct {
	// Open 控制对话框显隐。
	Open bool
	// Enable 控制是否启用独立 DNS 覆写。
	Enable bool
	// EnhancedMode 取 fake-ip 或 redir-host。
	EnhancedMode string
	// Listen 是本地 DNS 监听地址。
	Listen string
	// FakeIPRange 是 Fake-IP 网段。
	FakeIPRange string
	// Nameserver 是每行一条的主 DNS 列表。
	Nameserver string
	// Fallback 是每行一条的备用 DNS 列表。
	Fallback string
	// UseHosts 控制是否使用配置内 hosts。
	UseHosts bool
	// UseSystemHosts 控制是否使用系统 hosts。
	UseSystemHosts bool
	// base 保存打开时的原始配置以保留未展示的高级字段。
	base dns.Config
	// Error 是校验或保存失败的行内提示。
	Error string
}

// DNSOverrideActions 是 DNS 覆写对话框的保存回调。
type DNSOverrideActions struct {
	// Save 保存 DNS 覆写配置。
	Save func(dns.Config) error
}

// NewDNSOverride 从 dns.Config 初始化对话框草稿。
func NewDNSOverride(cfg dns.Config) DNSOverride {
	norm := cfg.Normalize()
	return DNSOverride{
		Open:           true,
		Enable:         norm.Enable,
		EnhancedMode:   norm.EnhancedMode,
		Listen:         norm.Listen,
		FakeIPRange:    norm.FakeIPRange,
		Nameserver:     strings.Join(norm.Nameserver, "\n"),
		Fallback:       strings.Join(norm.Fallback, "\n"),
		UseHosts:       norm.UseHosts,
		UseSystemHosts: norm.UseSystemHosts,
		base:           norm,
	}
}

// DNSOverrideDialog 绘制独立 DNS 覆写对话框。
func DNSOverrideDialog(c *mygoui.Context, d *DNSOverride, act DNSOverrideActions) {
	renderSettingsModal(c, &d.Open, 500, locales.ClashDNSTitle(), d.Error,
		func(p theme.Palette) {
			mygoui.Checkbox(c, &d.Enable, locales.ClashDNSEnable())
			dnsBasicFields(c, p, d)
			dnsServerFields(c, p, d)
		},
		func(p theme.Palette) {
			dnsFooter(c, p, d, act)
		},
	)
}

// dnsBasicFields 绘制模式、监听地址、Fake-IP 网段与 hosts 开关。
func dnsBasicFields(c *mygoui.Context, p theme.Palette, d *DNSOverride) {
	mygoui.Row(c).Gap(theme.SpaceM).Children(func() {
		mygoui.Column(c).Grow(1).Gap(4).Children(func() {
			mygoui.Text(c, locales.ClashDNSMode()).FontSize(theme.TextMicro).TextColor(p.TextMuted)
			mygoui.Select(c, &d.EnhancedMode, DNSModeOptions).Label(locales.ClashDNSMode())
		})
		mygoui.Column(c).Grow(1).Gap(4).Children(func() {
			mygoui.Text(c, locales.ClashDNSListen()).FontSize(theme.TextMicro).TextColor(p.TextMuted)
			mygoui.TextInput(c, &d.Listen).FillWidth().Label(locales.ClashDNSListen())
		})
	})
	mygoui.Column(c).Gap(4).Children(func() {
		mygoui.Text(c, locales.ClashDNSFakeIPRange()).FontSize(theme.TextMicro).TextColor(p.TextMuted)
		mygoui.TextInput(c, &d.FakeIPRange).FillWidth().Label(locales.ClashDNSFakeIPRange())
	})
	mygoui.Row(c).Gap(theme.SpaceL).Children(func() {
		mygoui.Checkbox(c, &d.UseHosts, locales.ClashDNSUseHosts())
		mygoui.Checkbox(c, &d.UseSystemHosts, locales.ClashDNSUseSystemHosts())
	})
}

// dnsServerFields 绘制主 DNS 与备用 DNS 多行编辑框。
func dnsServerFields(c *mygoui.Context, p theme.Palette, d *DNSOverride) {
	mygoui.Column(c).Gap(4).Children(func() {
		mygoui.Text(c, locales.ClashDNSNameserver()).FontSize(theme.TextMicro).TextColor(p.TextMuted)
		mygoui.TextArea(c, &d.Nameserver).Height(64).Label(locales.ClashDNSNameserver())
	})
	mygoui.Column(c).Gap(4).Children(func() {
		mygoui.Text(c, locales.ClashDNSFallback()).FontSize(theme.TextMicro).TextColor(p.TextMuted)
		mygoui.TextArea(c, &d.Fallback).Height(64).Label(locales.ClashDNSFallback())
	})
}

// dnsFooter 绘制取消与保存按钮。
func dnsFooter(c *mygoui.Context, p theme.Palette, d *DNSOverride, act DNSOverrideActions) {
	mygoui.Row(c).Gap(theme.SpaceS).Justify(mygoui.End).Children(func() {
		if widget.SmallButton(c, p, nil, locales.ActionCancel(), false).Clicked() {
			d.Open = false
		}
		if widget.SmallButton(c, p, nil, locales.ClashDNSSave(), true).Clicked() {
			submitDNSOverride(d, act)
		}
	})
}

// submitDNSOverride 将草稿合并回原配置并调用保存回调。
func submitDNSOverride(d *DNSOverride, act DNSOverrideActions) {
	d.Error = ""
	out := d.base
	out.Enable = d.Enable
	out.EnhancedMode = d.EnhancedMode
	out.Listen = strings.TrimSpace(d.Listen)
	out.FakeIPRange = strings.TrimSpace(d.FakeIPRange)
	out.Nameserver = splitLines(d.Nameserver)
	out.Fallback = splitLines(d.Fallback)
	out.UseHosts = d.UseHosts
	out.UseSystemHosts = d.UseSystemHosts
	if act.Save != nil {
		if err := act.Save(out); err != nil {
			d.Error = err.Error()
			return
		}
	}
	d.Open = false
}
