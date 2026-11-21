package enhance

import (
	"context"
	"runtime"

	"gopkg.in/yaml.v3"
)

// tune 默认值，与 verge 的默认设置保持一致。
const (
	defaultTunStack     = "mips"
	defaultTunDNSHijack = "any:53"
)

// stageTun 按界面偏好写入 TUN 白名单键。
//
// 规则：
//  1. TUN 关闭时只强制 tun.enable=false，不改动其它键（配置保持原样）；
//  2. TUN 开启时写入白名单键，非白名单键（如 udp、gso）原样保留；
//  3. 未显式给出的可选项不写入，避免凭空造出内核不认识的空值；
//  4. auto-redirect 仅在 Linux 写入。
func stageTun(_ context.Context, in *Input) error {
	tun := mappingValue(in.doc, "tun")
	if !in.TUNEnabled {
		if tun == nil || tun.Kind != yaml.MappingNode {
			// 关闭且配置里没有 tun 块：不凭空创建。
			return nil
		}
		setNested(tun, "enable", false)
		in.tunKeys = []string{"enable"}
		return nil
	}

	if tun == nil || tun.Kind != yaml.MappingNode {
		setValue(in.doc, "tun", map[string]any{})
		tun = mappingValue(in.doc, "tun")
	}
	settings := normalizeTun(in.Tun)
	setTunScalar(tun, "enable", true, in)
	setTunScalar(tun, "stack", settings.Stack, in)
	if settings.Device != "" {
		setTunScalar(tun, "device", settings.Device, in)
	}
	setTunScalar(tun, "auto-route", settings.AutoRoute, in)
	setTunScalar(tun, "strict-route", settings.StrictRoute, in)
	setTunScalar(tun, "auto-detect-interface", settings.AutoDetectInterface, in)
	if len(settings.RouteExcludeAddress) > 0 {
		setTunScalar(tun, "route-exclude-address", settings.RouteExcludeAddress, in)
	}
	if len(settings.DNSHijack) > 0 {
		setTunScalar(tun, "dns-hijack", settings.DNSHijack, in)
	}
	if settings.DNSMode != "" {
		setTunScalar(tun, "dns-mode", settings.DNSMode, in)
	}
	if settings.MTU > 0 {
		setTunScalar(tun, "mtu", settings.MTU, in)
	}
	if runtime.GOOS == "linux" {
		setTunScalar(tun, "auto-redirect", settings.AutoRedirect, in)
	}
	return nil
}

// setTunScalar 写入一个白名单键，并登记为「界面权威」字段。
func setTunScalar(tun *yaml.Node, key string, value any, in *Input) {
	setNested(tun, key, value)
	in.tunKeys = append(in.tunKeys, key)
}

// normalizeTun 把非法 TUN 偏好归一到安全默认值。
func normalizeTun(in TunSettings) TunSettings {
	out := in
	switch out.Stack {
	case "mips", "gvisor", "system", "mixed":
	default:
		out.Stack = defaultTunStack
	}
	if out.MTU != 0 && (out.MTU < 576 || out.MTU > 9000) {
		out.MTU = 0
	}
	if out.DNSHijack == nil {
		out.DNSHijack = []string{defaultTunDNSHijack}
	}
	return out
}
