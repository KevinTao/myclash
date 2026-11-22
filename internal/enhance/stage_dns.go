package enhance

import (
	"context"
	"strings"

	"gopkg.in/yaml.v3"
)

// CORSConfig 是配置管道使用的外部控制器 CORS 参数。
type CORSConfig struct {
	// AllowOrigins 是允许访问外部控制器的来源列表。
	AllowOrigins []string
	// AllowPrivateNetwork 控制是否允许私有网络预检请求。
	AllowPrivateNetwork bool
}

// TunnelRule 是配置管道使用的单条隧道规则。
type TunnelRule struct {
	// Network 是传输协议，如 tcp、udp、tcp/udp。
	Network string
	// Address 是本地监听地址与端口。
	Address string
	// Target 是目标地址与端口。
	Target string
	// Proxy 是出站策略组或节点名。
	Proxy string
}

// CoreSettings 是界面下发的 Clash 内核行为配置（与 verge.Config 解耦）。
type CoreSettings struct {
	// AllowLAN 非 nil 时覆盖 allow-lan。
	AllowLAN *bool
	// BindAddress 非空时覆盖 bind-address。
	BindAddress string
	// IPv6 非 nil 时覆盖 ipv6。
	IPv6 *bool
	// UnifiedDelay 非 nil 时覆盖 unified-delay。
	UnifiedDelay *bool
	// LogLevel 非空时覆盖 log-level。
	LogLevel string
	// SocksPort 大于 0 时写入 socks-port。
	SocksPort int
	// HTTPPort 大于 0 时写入 port。
	HTTPPort int
	// RedirPort 大于 0 时写入 redir-port。
	RedirPort int
	// TProxyPort 大于 0 时写入 tproxy-port。
	TProxyPort int
	// EnableExternalController 为真且 ExternalController 非空时启用外部 TCP 控制器。
	EnableExternalController bool
	// ExternalController 是外部控制器监听地址。
	ExternalController string
	// ExternalSecret 是外部控制器密钥。
	ExternalSecret string
	// ExternalCORS 是外部控制器 CORS 设置。
	ExternalCORS CORSConfig
	// Tunnels 非空时写入内核 tunnels 字段。
	Tunnels []TunnelRule
	// BuiltinEnhanced 控制是否启用内置增强（nil 等价开启，ST-29a）。
	BuiltinEnhanced *bool
}

// DNSFallbackFilter 是独立 DNS 覆写的 fallback-filter 参数。
type DNSFallbackFilter struct {
	// GeoIP 控制是否启用 GeoIP 过滤。
	GeoIP bool
	// GeoIPCode 是直连国家码。
	GeoIPCode string
	// IPCIDR 是命中后走 fallback 的网段列表。
	IPCIDR []string
	// Domain 是命中后走 fallback 的域名列表。
	Domain []string
}

// DNSSettings 是配置管道使用的独立 DNS 覆写输入（与 config/dns 解耦）。
type DNSSettings struct {
	// Listen 是本地 DNS 监听地址。
	Listen string
	// IPv6 控制是否启用 IPv6 DNS 解析。
	IPv6 bool
	// EnhancedMode 取 fake-ip 或 redir-host。
	EnhancedMode string
	// FakeIPRange 是 Fake-IP 网段。
	FakeIPRange string
	// FakeIPFilter 是不走 Fake-IP 的域名列表。
	FakeIPFilter []string
	// PreferH3 控制 DoH 是否优先 HTTP/3。
	PreferH3 bool
	// RespectRules 控制是否遵循路由规则。
	RespectRules bool
	// UseHosts 控制是否启用配置内 hosts。
	UseHosts bool
	// UseSystemHosts 控制是否启用系统 hosts。
	UseSystemHosts bool
	// Nameserver 是主 DNS 列表。
	Nameserver []string
	// Fallback 是备用 DNS 列表。
	Fallback []string
	// ProxyServerNameserver 是解析代理服务器域名的 DNS 列表。
	ProxyServerNameserver []string
	// DirectNameserver 是直连出站使用的 DNS 列表。
	DirectNameserver []string
	// NameserverPolicy 是域名分流 DNS 策略表。
	NameserverPolicy map[string]string
	// Hosts 是静态 hosts 映射表。
	Hosts map[string]string
	// FallbackFilter 是 fallback 过滤配置。
	FallbackFilter DNSFallbackFilter
}

// applyCoreSettings 把界面下发的内核开关、端口、外部控制器与隧道写入文档。
func applyCoreSettings(m *yaml.Node, core CoreSettings) {
	if core.AllowLAN != nil {
		setValue(m, "allow-lan", *core.AllowLAN)
	}
	if strings.TrimSpace(core.BindAddress) != "" {
		setValue(m, "bind-address", strings.TrimSpace(core.BindAddress))
	}
	if core.IPv6 != nil {
		setValue(m, "ipv6", *core.IPv6)
	}
	if core.UnifiedDelay != nil {
		setValue(m, "unified-delay", *core.UnifiedDelay)
	}
	if strings.TrimSpace(core.LogLevel) != "" {
		setValue(m, "log-level", strings.TrimSpace(core.LogLevel))
	}
	applyOptionalPorts(m, core)
	applyExternalController(m, core)
	applyTunnels(m, core.Tunnels)
}

// applyOptionalPorts 写入大于 0 的附加监听端口。
func applyOptionalPorts(m *yaml.Node, core CoreSettings) {
	for _, item := range []struct {
		key  string
		port int
	}{
		{"socks-port", core.SocksPort},
		{"port", core.HTTPPort},
		{"redir-port", core.RedirPort},
		{"tproxy-port", core.TProxyPort},
	} {
		if item.port > 0 {
			setValue(m, item.key, item.port)
		}
	}
}

// applyExternalController 仅在开关开启且地址非空时写入外部控制器与 CORS。
func applyExternalController(m *yaml.Node, core CoreSettings) {
	if !core.EnableExternalController || strings.TrimSpace(core.ExternalController) == "" {
		return
	}
	setValue(m, "external-controller", strings.TrimSpace(core.ExternalController))
	if core.ExternalSecret != "" {
		setValue(m, "secret", core.ExternalSecret)
	}
	if len(core.ExternalCORS.AllowOrigins) > 0 || core.ExternalCORS.AllowPrivateNetwork {
		cors := map[string]any{
			"allow-private-network": core.ExternalCORS.AllowPrivateNetwork,
		}
		if len(core.ExternalCORS.AllowOrigins) > 0 {
			cors["allow-origins"] = core.ExternalCORS.AllowOrigins
		}
		setValue(m, "external-controller-cors", cors)
	}
}

// applyTunnels 将合法隧道规则序列化为内核 tunnels 序列。
func applyTunnels(m *yaml.Node, tunnels []TunnelRule) {
	if len(tunnels) == 0 {
		return
	}
	items := make([]map[string]any, 0, len(tunnels))
	for _, t := range tunnels {
		if strings.TrimSpace(t.Address) == "" || strings.TrimSpace(t.Target) == "" {
			continue
		}
		entry := map[string]any{
			"network": splitTunnelNetwork(t.Network),
			"address": strings.TrimSpace(t.Address),
			"target":  strings.TrimSpace(t.Target),
		}
		if p := strings.TrimSpace(t.Proxy); p != "" {
			entry["proxy"] = p
		}
		items = append(items, entry)
	}
	if len(items) > 0 {
		setValue(m, "tunnels", items)
	}
}

// splitTunnelNetwork 把 "tcp/udp" 等写法拆成协议数组。
func splitTunnelNetwork(raw string) []string {
	parts := strings.FieldsFunc(strings.ToLower(strings.TrimSpace(raw)), func(r rune) bool {
		return r == '/' || r == ',' || r == ' '
	})
	out := make([]string, 0, 2)
	for _, p := range parts {
		if p == "tcp" || p == "udp" {
			out = append(out, p)
		}
	}
	if len(out) == 0 {
		return []string{"tcp", "udp"}
	}
	return out
}

// stageDNS 在启用独立 DNS 覆写时构造 dns 节并覆盖订阅自带 DNS（ST-19）。
func stageDNS(_ context.Context, in *Input) error {
	if !in.DNSEnabled {
		return nil
	}
	dnsMap := buildDNSMap(in.DNS)
	setValue(in.doc, "dns", dnsMap)
	if len(in.DNS.Hosts) > 0 {
		setValue(in.doc, "hosts", in.DNS.Hosts)
	}
	return nil
}

// buildDNSMap 按非空原则组装内核 dns 节映射。
func buildDNSMap(d DNSSettings) map[string]any {
	out := map[string]any{
		"enable":           true,
		"ipv6":             d.IPv6,
		"prefer-h3":        d.PreferH3,
		"respect-rules":    d.RespectRules,
		"use-hosts":        d.UseHosts,
		"use-system-hosts": d.UseSystemHosts,
	}
	if s := strings.TrimSpace(d.Listen); s != "" {
		out["listen"] = s
	}
	if s := strings.TrimSpace(d.EnhancedMode); s != "" {
		out["enhanced-mode"] = s
	}
	if s := strings.TrimSpace(d.FakeIPRange); s != "" {
		out["fake-ip-range"] = s
	}
	setOptionalDNSLists(out, d)
	if len(d.NameserverPolicy) > 0 {
		out["nameserver-policy"] = d.NameserverPolicy
	}
	if ff := buildFallbackFilter(d.FallbackFilter); len(ff) > 0 {
		out["fallback-filter"] = ff
	}
	return out
}

// setOptionalDNSLists 写入非空的 DNS 服务器与过滤列表。
func setOptionalDNSLists(out map[string]any, d DNSSettings) {
	for _, item := range []struct {
		key  string
		vals []string
	}{
		{"fake-ip-filter", d.FakeIPFilter},
		{"nameserver", d.Nameserver},
		{"fallback", d.Fallback},
		{"proxy-server-nameserver", d.ProxyServerNameserver},
		{"direct-nameserver", d.DirectNameserver},
	} {
		if len(item.vals) > 0 {
			out[item.key] = item.vals
		}
	}
}

// buildFallbackFilter 组装 fallback-filter 子节。
func buildFallbackFilter(f DNSFallbackFilter) map[string]any {
	if !f.GeoIP && len(f.IPCIDR) == 0 && len(f.Domain) == 0 {
		return nil
	}
	out := map[string]any{"geoip": f.GeoIP}
	if f.GeoIPCode != "" {
		out["geoip-code"] = f.GeoIPCode
	}
	if len(f.IPCIDR) > 0 {
		out["ipcidr"] = f.IPCIDR
	}
	if len(f.Domain) > 0 {
		out["domain"] = f.Domain
	}
	return out
}
