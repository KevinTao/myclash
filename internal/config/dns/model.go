// Package dns 读写独立 DNS 覆写配置（dns_config.yaml）。
//
// 结构与 Clash Verge / mihomo 的 dns 节对齐；写入时保留未知字段，
// 关闭开关时配置管道不覆盖订阅自带 DNS。
package dns

import (
	"net"
	"strings"
)

// 增强模式合法枚举值。
const (
	ModeFakeIP    = "fake-ip"
	ModeRedirHost = "redir-host"

	DefaultListen      = "0.0.0.0:1053"
	DefaultFakeIPRange = "198.18.0.1/16"
)

// FallbackFilter 描述 fallback 过滤规则。
type FallbackFilter struct {
	// GeoIP 控制是否启用 GeoIP 过滤。
	GeoIP bool `yaml:"geoip,omitempty"`
	// GeoIPCode 是直连国家码，默认 CN。
	GeoIPCode string `yaml:"geoip-code,omitempty"`
	// IPCIDR 是命中后触发 fallback 的网段列表。
	IPCIDR []string `yaml:"ipcidr,omitempty"`
	// Domain 是命中后触发 fallback 的域名列表。
	Domain []string `yaml:"domain,omitempty"`
}

// Config 是 dns_config.yaml 的结构化模型（ST-19）。
type Config struct {
	// Enable 控制是否启用 DNS 覆写。
	Enable bool `yaml:"enable"`
	// Listen 是本地 DNS 监听地址。
	Listen string `yaml:"listen,omitempty"`
	// IPv6 控制 DNS 解析是否返回 AAAA 记录。
	IPv6 bool `yaml:"ipv6,omitempty"`
	// EnhancedMode 取 fake-ip 或 redir-host。
	EnhancedMode string `yaml:"enhanced-mode,omitempty"`
	// FakeIPRange 是 Fake-IP 网段（CIDR）。
	FakeIPRange string `yaml:"fake-ip-range,omitempty"`
	// FakeIPFilter 是不走 Fake-IP 的域名通配列表。
	FakeIPFilter []string `yaml:"fake-ip-filter,omitempty"`
	// PreferH3 控制 DoH 是否优先 HTTP/3。
	PreferH3 bool `yaml:"prefer-h3,omitempty"`
	// RespectRules 控制 DNS 查询是否遵循路由规则。
	RespectRules bool `yaml:"respect-rules,omitempty"`
	// UseHosts 控制是否使用配置内 hosts 映射。
	UseHosts bool `yaml:"use-hosts,omitempty"`
	// UseSystemHosts 控制是否读取操作系统 hosts 文件。
	UseSystemHosts bool `yaml:"use-system-hosts,omitempty"`
	// Nameserver 是主 DNS 服务器列表。
	Nameserver []string `yaml:"nameserver,omitempty"`
	// Fallback 是备用 DNS 服务器列表。
	Fallback []string `yaml:"fallback,omitempty"`
	// ProxyServerNameserver 是解析代理节点域名使用的 DNS 列表。
	ProxyServerNameserver []string `yaml:"proxy-server-nameserver,omitempty"`
	// DirectNameserver 是直连出站使用的 DNS 列表。
	DirectNameserver []string `yaml:"direct-nameserver,omitempty"`
	// NameserverPolicy 是按域名分流的 DNS 策略映射。
	NameserverPolicy map[string]string `yaml:"nameserver-policy,omitempty"`
	// Hosts 是静态域名到 IP 的映射表。
	Hosts map[string]string `yaml:"hosts,omitempty"`
	// FallbackFilter 控制 fallback 触发过滤条件。
	FallbackFilter FallbackFilter `yaml:"fallback-filter,omitempty"`
}

// Default 返回安全可用的默认 DNS 覆写配置（默认关闭）。
func Default() Config {
	return Config{
		Enable:         false,
		Listen:         DefaultListen,
		EnhancedMode:   ModeFakeIP,
		FakeIPRange:    DefaultFakeIPRange,
		UseHosts:       true,
		UseSystemHosts: true,
		Nameserver: []string{
			"223.5.5.5",
			"119.29.29.29",
		},
		Fallback: []string{
			"https://dns.cloudflare.com/dns-query",
			"https://dns.google/dns-query",
		},
		FallbackFilter: FallbackFilter{
			GeoIP:     true,
			GeoIPCode: "CN",
		},
	}
}

// ValidEnhancedMode 报告 mode 是否为合法的增强模式。
func ValidEnhancedMode(mode string) bool {
	return mode == ModeFakeIP || mode == ModeRedirHost
}

// Normalize 把非法或缺失字段回落到默认值，并清洗空字符串项。
func (c Config) Normalize() Config {
	out := c
	if !ValidEnhancedMode(out.EnhancedMode) {
		out.EnhancedMode = ModeFakeIP
	}
	if _, _, err := net.ParseCIDR(strings.TrimSpace(out.FakeIPRange)); err != nil {
		out.FakeIPRange = DefaultFakeIPRange
	}
	if strings.TrimSpace(out.Listen) != "" {
		if _, _, err := net.SplitHostPort(strings.TrimSpace(out.Listen)); err != nil {
			out.Listen = DefaultListen
		}
	}
	out.Nameserver = cleanStrings(out.Nameserver)
	out.Fallback = cleanStrings(out.Fallback)
	out.ProxyServerNameserver = cleanStrings(out.ProxyServerNameserver)
	out.DirectNameserver = cleanStrings(out.DirectNameserver)
	out.FakeIPFilter = cleanStrings(out.FakeIPFilter)
	out.FallbackFilter.IPCIDR = cleanCIDRs(out.FallbackFilter.IPCIDR)
	out.FallbackFilter.Domain = cleanStrings(out.FallbackFilter.Domain)
	if strings.TrimSpace(out.FallbackFilter.GeoIPCode) == "" {
		out.FallbackFilter.GeoIPCode = "CN"
	}
	return out
}

// cleanStrings 去除首尾空白并丢弃空条目。
func cleanStrings(in []string) []string {
	if len(in) == 0 {
		return nil
	}
	out := make([]string, 0, len(in))
	for _, s := range in {
		if trimmed := strings.TrimSpace(s); trimmed != "" {
			out = append(out, trimmed)
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// cleanCIDRs 仅保留合法 CIDR 条目。
func cleanCIDRs(in []string) []string {
	if len(in) == 0 {
		return nil
	}
	out := make([]string, 0, len(in))
	for _, s := range in {
		trimmed := strings.TrimSpace(s)
		if _, _, err := net.ParseCIDR(trimmed); err == nil {
			out = append(out, trimmed)
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}
