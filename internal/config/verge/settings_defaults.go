package verge

import (
	"net"
	"runtime"
	"strings"
)

// CORSConfig 描述外部控制器的 CORS 访问控制（ST-13）。
type CORSConfig struct {
	// AllowOrigins 是允许访问外部控制器的来源列表。
	AllowOrigins []string `yaml:"allow-origins,omitempty"`
	// AllowPrivateNetwork 控制是否允许私有网络预检请求。
	AllowPrivateNetwork bool `yaml:"allow-private-network,omitempty"`
}

// TunnelRule 描述一条内核隧道转发规则（ST-17）。
type TunnelRule struct {
	// Network 是允许的传输协议，如 tcp、udp 或 tcp/udp。
	Network string `yaml:"network"`
	// Address 是本地监听地址与端口，如 127.0.0.1:6553。
	Address string `yaml:"address"`
	// Target 是远端目标地址与端口，如 1.1.1.1:53。
	Target string `yaml:"target"`
	// Proxy 是转发使用的策略组或节点名。
	Proxy string `yaml:"proxy"`
}

// ThemeSetting 描述自定义主题预设与令牌覆盖（ST-22）。
type ThemeSetting struct {
	// Preset 是内置主题预设标识，默认 default。
	Preset string `yaml:"preset,omitempty"`
	// PrimaryColor 是主强调色（#RRGGBB）。
	PrimaryColor string `yaml:"primary_color,omitempty"`
	// SecondaryColor 是辅强调色（#RRGGBB）。
	SecondaryColor string `yaml:"secondary_color,omitempty"`
	// InfoColor 是信息语义色（#RRGGBB）。
	InfoColor string `yaml:"info_color,omitempty"`
	// WarningColor 是警告语义色（#RRGGBB）。
	WarningColor string `yaml:"warning_color,omitempty"`
	// ErrorColor 是错误语义色（#RRGGBB）。
	ErrorColor string `yaml:"error_color,omitempty"`
	// SuccessColor 是成功语义色（#RRGGBB）。
	SuccessColor string `yaml:"success_color,omitempty"`
	// RadiusScale 是圆角档位：compact、default 或 large。
	RadiusScale string `yaml:"radius_scale,omitempty"`
	// Density 是间距密度：compact、default 或 comfortable。
	Density string `yaml:"density,omitempty"`
}

// LayoutSetting 描述界面与托盘展示偏好（ST-23）。
type LayoutSetting struct {
	// TrafficGraph 控制首页是否显示流量图。
	TrafficGraph *bool `yaml:"traffic_graph,omitempty"`
	// MemoryUsage 控制是否显示内核内存占用。
	MemoryUsage *bool `yaml:"memory_usage,omitempty"`
	// ProxyGroupIcon 控制是否显示策略组图标。
	ProxyGroupIcon *bool `yaml:"proxy_group_icon,omitempty"`
	// CollapseNav 控制侧栏导航是否折叠。
	CollapseNav bool `yaml:"collapse_nav,omitempty"`
	// SystemTitleBar 控制是否优先使用系统标题栏。
	SystemTitleBar bool `yaml:"system_title_bar,omitempty"`
	// NotificationPosition 是通知弹出位置：topRight/bottomRight/topLeft/bottomLeft。
	NotificationPosition string `yaml:"notification_position,omitempty"`
	// TrayIconStyle 是托盘图标风格：monochrome、colorful 或 hidden。
	TrayIconStyle string `yaml:"tray_icon_style,omitempty"`
	// TrayShowSpeed 控制托盘标题是否显示实时网速。
	TrayShowSpeed bool `yaml:"tray_show_speed,omitempty"`
	// PauseTrafficOnBlur 控制窗口失焦时是否暂停流量图渲染。
	PauseTrafficOnBlur *bool `yaml:"pause_traffic_on_blur,omitempty"`
}

// M5 新增设置项的默认值与合法枚举常量。
const (
	DefaultProxyHost              = "127.0.0.1"
	DefaultBindAddress            = "*"
	DefaultLogLevel               = "info"
	DefaultMixedPort              = 7897
	DefaultExternalController     = "127.0.0.1:9097"
	DefaultLatencyTestURL         = "https://www.gstatic.com/generate_204"
	DefaultLatencyTimeoutMs       = 5000
	DefaultAppLogMaxSizeMB        = 10
	DefaultAppLogMaxFiles         = 5
	DefaultAutoLogCleanDays       = 7
	DefaultAutoDelayMinutes       = 5
	DefaultAutoLightWeightMinutes = 10
	DefaultAutoBackupHours        = 24
	MinAutoBackupHours            = 1
	MaxAutoBackupHours            = 720

	MinUserPort = 1024
	MaxUserPort = 65535

	EnvBash       = "bash"
	EnvCmd        = "cmd"
	EnvPowerShell = "powershell"
	EnvNushell    = "nushell"
	EnvFish       = "fish"

	TrayStyleMonochrome = "monochrome"
	TrayStyleColorful   = "colorful"
	TrayStyleHidden     = "hidden"

	NotifyTopRight    = "topRight"
	NotifyBottomRight = "bottomRight"
	NotifyTopLeft     = "topLeft"
	NotifyBottomLeft  = "bottomLeft"

	ScaleCompact     = "compact"
	ScaleDefault     = "default"
	ScaleLarge       = "large"
	DensityComfy     = "comfortable"
	ThemePresetGlass = "default"
)

// DefaultPACContent 是内置默认 PAC 脚本，%mixed-port% 会被本地 PAC 服务替换为当前生效混合端口。
const DefaultPACContent = `function FindProxyForURL(url, host) {
  if (isPlainHostName(host) || shExpMatch(host, "*.local") ||
      isInNet(dnsResolve(host), "127.0.0.0", "255.0.0.0")) {
    return "DIRECT";
  }
  return "PROXY 127.0.0.1:%mixed-port%; SOCKS5 127.0.0.1:%mixed-port%; DIRECT";
}
`

// DefaultWebUIList 返回内置 Web UI 面板地址模板副本（ST-14）。
func DefaultWebUIList() []string {
	return []string{
		"https://metacubex.github.io/metacubexd/#/setup" +
			"?http=true&hostname=%host&port=%port&secret=%secret",
		"https://yacd.metacubex.one/?hostname=%host&port=%port&secret=%secret",
		"https://board.zash.run.place/#/setup?http=true&hostname=%host&port=%port&secret=%secret",
	}
}

// DefaultThemeSetting 返回默认主题定制配置。
func DefaultThemeSetting() ThemeSetting {
	return ThemeSetting{
		Preset:      ThemePresetGlass,
		RadiusScale: ScaleDefault,
		Density:     ScaleDefault,
	}
}

// DefaultLayoutSetting 返回默认布局配置。
func DefaultLayoutSetting() LayoutSetting {
	return LayoutSetting{
		NotificationPosition: NotifyTopRight,
		TrayIconStyle:        TrayStyleMonochrome,
	}
}

// DefaultEnvType 按运行平台返回默认代理环境变量格式（ST-27）。
func DefaultEnvType() string {
	if runtime.GOOS == "windows" {
		return EnvPowerShell
	}
	return EnvBash
}

// UnifiedDelayEnabled 返回是否启用统一延时；未设置时默认开启（ST-08）。
func (c Config) UnifiedDelayEnabled() bool {
	return c.UnifiedDelay == nil || *c.UnifiedDelay
}

// AutoCheckUpdateEnabled 返回是否自动检查更新；未设置时默认开启（ST-29）。
func (c Config) AutoCheckUpdateEnabled() bool {
	return c.AutoCheckUpdate == nil || *c.AutoCheckUpdate
}

// BuiltinEnhancedEnabled 返回是否启用内置增强；未设置时默认开启（ST-29a）。
func (c Config) BuiltinEnhancedEnabled() bool {
	return c.EnableBuiltinEnhanced == nil || *c.EnableBuiltinEnhanced
}

// ShowTrafficGraph 返回首页是否显示流量图；未设置时默认开启。
func (l LayoutSetting) ShowTrafficGraph() bool {
	return l.TrafficGraph == nil || *l.TrafficGraph
}

// ShowMemoryUsage 返回是否显示内存占用；未设置时默认开启。
func (l LayoutSetting) ShowMemoryUsage() bool {
	return l.MemoryUsage == nil || *l.MemoryUsage
}

// ShowProxyGroupIcon 返回是否显示策略组图标；未设置时默认开启。
func (l LayoutSetting) ShowProxyGroupIcon() bool {
	return l.ProxyGroupIcon == nil || *l.ProxyGroupIcon
}

// ShouldPauseTrafficOnBlur 返回失焦时是否暂停流量渲染；未设置时默认开启。
func (l LayoutSetting) ShouldPauseTrafficOnBlur() bool {
	return l.PauseTrafficOnBlur == nil || *l.PauseTrafficOnBlur
}

// ValidPort 报告端口是否在用户态可用范围 1024–65535。
func ValidPort(port int) bool {
	return port >= MinUserPort && port <= MaxUserPort
}

// ValidOptionalPort 报告可选端口是否合法（0 表示禁用，或 1024–65535）。
func ValidOptionalPort(port int) bool {
	return port == 0 || ValidPort(port)
}

// ValidClashLogLevel 报告内核日志级别是否合法。
func ValidClashLogLevel(level string) bool {
	switch level {
	case "debug", "info", "warning", "error", "silent":
		return true
	}
	return false
}

// ValidAppLogLevel 报告应用日志级别是否合法。
func ValidAppLogLevel(level string) bool {
	switch level {
	case "debug", "info", "warning", "error":
		return true
	}
	return false
}

// ValidHexColor 报告 s 是否为空或标准 #RRGGBB 十六进制颜色。
func ValidHexColor(s string) bool {
	if s == "" {
		return true
	}
	if len(s) != 7 || s[0] != '#' {
		return false
	}
	for _, r := range s[1:] {
		isDigit := r >= '0' && r <= '9'
		isLower := r >= 'a' && r <= 'f'
		isUpper := r >= 'A' && r <= 'F'
		if !isDigit && !isLower && !isUpper {
			return false
		}
	}
	return true
}

// ValidEnvType 报告 shell 格式是否属于五种受支持格式。
func ValidEnvType(env string) bool {
	switch env {
	case EnvBash, EnvCmd, EnvPowerShell, EnvNushell, EnvFish:
		return true
	}
	return false
}

// normalizeSettings 归一化 M5 新增的各类设置字段。
func (c Config) normalizeSettings() Config {
	out := c.normalizeProxyAndCore()
	out = out.normalizeMiscAndAdvanced()
	out.ThemeSetting = out.ThemeSetting.normalize()
	out.Layout = out.Layout.normalize()
	return out
}

// normalizeProxyAndCore 归一化系统代理细节与 Clash 内核参数。
func (c Config) normalizeProxyAndCore() Config {
	out := c
	if strings.TrimSpace(out.ProxyHost) == "" {
		out.ProxyHost = DefaultProxyHost
	}
	if strings.TrimSpace(out.PACContent) == "" {
		out.PACContent = DefaultPACContent
	}
	if strings.TrimSpace(out.BindAddress) == "" {
		out.BindAddress = DefaultBindAddress
	}
	if !ValidClashLogLevel(out.ClashLogLevel) {
		out.ClashLogLevel = DefaultLogLevel
	}
	if !ValidPort(out.MixedPort) {
		out.MixedPort = DefaultMixedPort
	}
	out.SocksPort = clampOptionalPort(out.SocksPort)
	out.HTTPPort = clampOptionalPort(out.HTTPPort)
	out.RedirPort = clampOptionalPort(out.RedirPort)
	out.TProxyPort = clampOptionalPort(out.TProxyPort)
	if _, _, err := net.SplitHostPort(strings.TrimSpace(out.ExternalController)); err != nil {
		out.ExternalController = DefaultExternalController
	}
	if out.WebUIList == nil {
		out.WebUIList = DefaultWebUIList()
	}
	return out
}

// normalizeMiscAndAdvanced 归一化日志、测速、列数、轻量模式与环境变量格式。
func (c Config) normalizeMiscAndAdvanced() Config {
	out := c
	if !ValidAppLogLevel(out.AppLogLevel) {
		out.AppLogLevel = DefaultLogLevel
	}
	out.AppLogMaxSizeMB = clampRange(out.AppLogMaxSizeMB, 1, 100, DefaultAppLogMaxSizeMB)
	out.AppLogMaxFiles = clampRange(out.AppLogMaxFiles, 1, 30, DefaultAppLogMaxFiles)
	out.AutoLogCleanDays = normalizeLogCleanDays(out.AutoLogCleanDays)
	if out.ProxyLayoutColumn < 0 || out.ProxyLayoutColumn > 4 {
		out.ProxyLayoutColumn = 0
	}
	if strings.TrimSpace(out.DefaultLatencyTest) == "" {
		out.DefaultLatencyTest = DefaultLatencyTestURL
	}
	out.DefaultLatencyTimeout = clampRange(
		out.DefaultLatencyTimeout, 1000, 30000, DefaultLatencyTimeoutMs)
	out.AutoDelayDetectionInterval = clampRange(
		out.AutoDelayDetectionInterval, 1, 1440, DefaultAutoDelayMinutes)
	out.AutoLightWeightMinutes = clampRange(
		out.AutoLightWeightMinutes, 1, 1440, DefaultAutoLightWeightMinutes)
	if !ValidEnvType(out.EnvType) {
		out.EnvType = DefaultEnvType()
	}
	out.AutoBackupIntervalHours = clampRange(
		out.AutoBackupIntervalHours, MinAutoBackupHours, MaxAutoBackupHours, DefaultAutoBackupHours)
	out.WebDAVURL = strings.TrimSpace(out.WebDAVURL)
	out.WebDAVUsername = strings.TrimSpace(out.WebDAVUsername)
	return out
}

// normalize 归一化自定义主题参数。
func (t ThemeSetting) normalize() ThemeSetting {
	out := t
	if strings.TrimSpace(out.Preset) == "" {
		out.Preset = ThemePresetGlass
	}
	out.PrimaryColor = sanitizeHex(out.PrimaryColor)
	out.SecondaryColor = sanitizeHex(out.SecondaryColor)
	out.InfoColor = sanitizeHex(out.InfoColor)
	out.WarningColor = sanitizeHex(out.WarningColor)
	out.ErrorColor = sanitizeHex(out.ErrorColor)
	out.SuccessColor = sanitizeHex(out.SuccessColor)
	switch out.RadiusScale {
	case ScaleCompact, ScaleDefault, ScaleLarge:
	default:
		out.RadiusScale = ScaleDefault
	}
	switch out.Density {
	case ScaleCompact, ScaleDefault, DensityComfy:
	default:
		out.Density = ScaleDefault
	}
	return out
}

// normalize 归一化布局设置。
func (l LayoutSetting) normalize() LayoutSetting {
	out := l
	switch out.NotificationPosition {
	case NotifyTopRight, NotifyBottomRight, NotifyTopLeft, NotifyBottomLeft:
	default:
		out.NotificationPosition = NotifyTopRight
	}
	switch out.TrayIconStyle {
	case TrayStyleMonochrome, TrayStyleColorful, TrayStyleHidden:
	default:
		out.TrayIconStyle = TrayStyleMonochrome
	}
	return out
}

// clampOptionalPort 将非法可选端口归零。
func clampOptionalPort(port int) int {
	if ValidOptionalPort(port) {
		return port
	}
	return 0
}

// clampRange 将数值钳制到 [minV, maxV]，0 或负数回落到 fallback。
func clampRange(v, minV, maxV, fallback int) int {
	if v <= 0 {
		return fallback
	}
	if v < minV {
		return minV
	}
	if v > maxV {
		return maxV
	}
	return v
}

// normalizeLogCleanDays 仅保留合法的清理周期（0/1/7/30/90）。
func normalizeLogCleanDays(days int) int {
	switch days {
	case 0, 1, 7, 30, 90:
		return days
	default:
		return DefaultAutoLogCleanDays
	}
}

// sanitizeHex 丢弃非法 hex 色值并去除首尾空白。
func sanitizeHex(s string) string {
	trimmed := strings.TrimSpace(s)
	if !ValidHexColor(trimmed) {
		return ""
	}
	return trimmed
}
