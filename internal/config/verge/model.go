// Package verge 读写应用设置（verge.yaml）。
//
// 只描述本阶段使用的字段；写入时经 store.MergeYAMLKeepingUnknown 保留用户
// 手写的其他键，保证与 Clash Verge 的配置互相兼容。
package verge

import (
	"errors"
	"io/fs"
	"net"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/myclash/myclash/internal/config/store"
)

// Config 是应用设置。字段名与 Clash Verge 的 verge.yaml 一致。
type Config struct {
	// ThemeMode 保留旧配置字段，读写时统一为 dark。
	ThemeMode string `yaml:"theme_mode"`
	// GlassStyle 控制 goglass 组件材质风格：solid、liquid 或 lens。
	GlassStyle string `yaml:"glass_style,omitempty"`
	// EnableEarthRotation 控制背景 3D 地球是否持续缓慢自转（默认关闭以降低空闲 GPU 占用）。
	// 不使用 omitempty，避免 MergeYAMLKeepingUnknown 在关闭时保留磁盘上旧的 true。
	EnableEarthRotation bool `yaml:"enable_earth_rotation"`
	// ReduceMotion 控制是否减少应用内动态效果（切页过渡、仪表盘补间、地球动效等）。
	ReduceMotion bool `yaml:"reduce_motion"`
	// Language 是 BCP 47 标签；空表示跟随系统。
	Language string `yaml:"language"`
	// StartPage 是启动时显示的页面路径。
	StartPage string `yaml:"start_page"`
	// TrayClick 取 popover、showWindow、menu 或 none。
	TrayClick string `yaml:"tray_event"`
	// EnableGlobalMerge 控制全局 Merge 是否启用；nil 表示文件存在即启用。
	EnableGlobalMerge *bool `yaml:"enable_global_merge,omitempty"`
	// EnableGlobalScript 控制全局 Script 是否启用；nil 表示文件存在即启用。
	EnableGlobalScript *bool `yaml:"enable_global_script,omitempty"`
	// AutoCloseConnection 控制链路变更时是否自动关闭活动连接；nil 等价开启。
	AutoCloseConnection *bool `yaml:"auto_close_connection,omitempty"`
	// EnableTunMode 是 TUN 开关的用户偏好；实际是否接管由内核与网卡核实。
	EnableTunMode bool `yaml:"enable_tun_mode"`
	// Tun 是 TUN 的白名单设置；未写的键回落到默认值。
	Tun TunSettings `yaml:"tun,omitempty"`
	// EnableProxyGuard 控制系统代理守卫是否启用；nil 等价开启。
	EnableProxyGuard *bool `yaml:"enable_proxy_guard,omitempty"`
	// ProxyGuardDuration 是守卫校验周期（秒）；0 表示使用默认值。
	ProxyGuardDuration int `yaml:"proxy_guard_duration,omitempty"`

	// EnableAutoLaunch 控制是否开机自启（ST-03）。
	EnableAutoLaunch bool `yaml:"enable_auto_launch"`
	// EnableSilentStart 控制开机自启时是否静默启动（ST-04）。
	EnableSilentStart bool `yaml:"enable_silent_start"`
	// ProxyHost 是系统代理与环境变量使用的代理主机，默认 127.0.0.1（ST-30）。
	ProxyHost string `yaml:"proxy_host,omitempty"`
	// EnableSystemProxyPAC 控制是否启用系统代理 PAC 自动配置（ST-30）。
	EnableSystemProxyPAC bool `yaml:"proxy_auto_config"`
	// PACContent 是自定义 PAC 脚本内容，支持 %mixed-port% 占位符（ST-30）。
	PACContent string `yaml:"pac_file_content,omitempty"`
	// SystemProxyBypass 是自定义系统代理绕过列表（ST-30）。
	SystemProxyBypass string `yaml:"system_proxy_bypass"`

	// AllowLAN 控制是否允许局域网设备连接混合端口（ST-06）。
	AllowLAN bool `yaml:"allow_lan"`
	// BindAddress 是允许局域网连接时的绑定地址，默认 *（ST-06）。
	BindAddress string `yaml:"bind_address,omitempty"`
	// IPv6 控制内核是否启用 IPv6（ST-07）。
	IPv6 bool `yaml:"ipv6"`
	// UnifiedDelay 控制是否启用统一延时；nil 等价开启（ST-08）。
	UnifiedDelay *bool `yaml:"unified_delay,omitempty"`
	// ClashLogLevel 是内核日志级别：debug/info/warning/error/silent（ST-09）。
	ClashLogLevel string `yaml:"clash_log_level,omitempty"`
	// MixedPort 是首选混合端口，默认 7897（ST-10）。
	MixedPort int `yaml:"verge_mixed_port,omitempty"`
	// SocksPort 是可选 SOCKS 端口；0 表示不单独监听（ST-10）。
	SocksPort int `yaml:"verge_socks_port"`
	// HTTPPort 是可选 HTTP 端口；0 表示不单独监听（ST-10）。
	HTTPPort int `yaml:"verge_port"`
	// RedirPort 是可选 Redir 端口；0 表示不监听（ST-10）。
	RedirPort int `yaml:"verge_redir_port"`
	// TProxyPort 是可选 TProxy 端口；0 表示不监听（ST-10）。
	TProxyPort int `yaml:"verge_tproxy_port"`
	// EnableRandomPort 控制启动时是否随机挑选混合端口（ST-10）。
	EnableRandomPort bool `yaml:"enable_random_port"`
	// EnableExternalController 控制是否启用外部 TCP 控制器；默认关闭（ST-12）。
	EnableExternalController bool `yaml:"enable_external_controller"`
	// ExternalController 是外部控制器监听地址，默认 127.0.0.1:9097（ST-12）。
	ExternalController string `yaml:"external_controller,omitempty"`
	// ExternalSecret 是外部控制器密钥；首次启用时自动生成（ST-12）。
	ExternalSecret string `yaml:"secret"`
	// ExternalCORS 是外部控制器的 CORS 配置（ST-13）。
	ExternalCORS CORSConfig `yaml:"external_controller_cors,omitempty"`
	// WebUIList 是内置与用户自定义的 Web UI 模板列表（ST-14）。
	WebUIList []string `yaml:"web_ui_list,omitempty"`
	// Tunnels 是内核隧道规则列表（ST-17）。
	Tunnels []TunnelRule `yaml:"tunnels,omitempty"`

	// ThemeSetting 是自定义主题预设与色板/圆角/密度配置（ST-22）。
	ThemeSetting ThemeSetting `yaml:"theme_setting,omitempty"`
	// Layout 是界面与托盘布局开关集合（ST-23）。
	Layout LayoutSetting `yaml:"layout,omitempty"`
	// StartupScript 是启动后异步执行的脚本路径（ST-26）。
	StartupScript string `yaml:"startup_script"`
	// EnableGlobalHotkey 控制是否启用全局热键（ST-28）。
	EnableGlobalHotkey bool `yaml:"enable_global_hotkey"`
	// Hotkeys 保存「action,accelerator」形式的热键映射（ST-28）。
	Hotkeys []string `yaml:"hotkeys,omitempty"`

	// AppLogLevel 是应用日志级别：debug/info/warning/error（ST-29）。
	AppLogLevel string `yaml:"app_log_level,omitempty"`
	// AppLogMaxSizeMB 是单份应用日志轮转阈值（MiB），默认 10（ST-29）。
	AppLogMaxSizeMB int `yaml:"app_log_max_size,omitempty"`
	// AppLogMaxFiles 是应用日志保留份数，默认 5（ST-29）。
	AppLogMaxFiles int `yaml:"app_log_max_files,omitempty"`
	// AutoLogCleanDays 是历史日志自动清理天数：0(永不)/1/7/30/90（ST-29）。
	AutoLogCleanDays int `yaml:"auto_log_clean"`
	// AutoCheckUpdate 控制是否自动检查更新；nil 等价开启（ST-29）。
	AutoCheckUpdate *bool `yaml:"auto_check_update,omitempty"`
	// ProxyLayoutColumn 是代理页列数偏好：0(自动) 或 1–4（ST-29）。
	ProxyLayoutColumn int `yaml:"proxy_layout_column"`
	// DefaultLatencyTest 是默认测速 URL（ST-29）。
	DefaultLatencyTest string `yaml:"default_latency_test,omitempty"`
	// DefaultLatencyTimeout 是默认测速超时（毫秒），默认 5000（ST-29）。
	DefaultLatencyTimeout int `yaml:"default_latency_timeout,omitempty"`
	// EnableAutoDelayDetection 控制是否启用定时自动测速（ST-29）。
	EnableAutoDelayDetection bool `yaml:"enable_auto_delay_detection"`
	// AutoDelayDetectionInterval 是自动测速间隔（分钟），默认 5（ST-29）。
	AutoDelayDetectionInterval int `yaml:"auto_delay_detection_interval,omitempty"`
	// EnableBuiltinEnhanced 控制是否启用内置增强；nil 等价开启（ST-29a）。
	EnableBuiltinEnhanced *bool `yaml:"enable_builtin_enhanced,omitempty"`

	// EnableAutoLightWeightMode 控制关闭窗口后是否自动进入轻量模式（ST-38）。
	EnableAutoLightWeightMode bool `yaml:"enable_auto_light_weight_mode"`
	// AutoLightWeightMinutes 是自动进入轻量模式的延时（分钟），默认 10（ST-38）。
	AutoLightWeightMinutes int `yaml:"auto_light_weight_minutes,omitempty"`
	// EnvType 是复制代理环境变量的默认 shell 格式（ST-27）。
	EnvType string `yaml:"env_type,omitempty"`

	// EnableAutoBackupSchedule 控制是否启用定时自动备份（ST-34）。
	EnableAutoBackupSchedule bool `yaml:"enable_auto_backup_schedule"`
	// AutoBackupIntervalHours 是定时自动备份间隔（小时），默认 24（ST-34）。
	AutoBackupIntervalHours int `yaml:"auto_backup_interval_hours,omitempty"`
	// EnableAutoBackupOnChange 控制配置/订阅变更时是否防抖自动备份（ST-34）。
	EnableAutoBackupOnChange bool `yaml:"enable_auto_backup_on_change"`
	// WebDAVURL 是 WebDAV 备份目录地址（ST-33）。
	WebDAVURL string `yaml:"webdav_url"`
	// WebDAVUsername 是 WebDAV 认证用户名（ST-33）。
	WebDAVUsername string `yaml:"webdav_username"`
	// WebDAVPassword 是本地加密存储的 WebDAV 密码密文（ST-33）。
	WebDAVPassword string `yaml:"webdav_password"`
	// UpdaterPrerelease 控制应用自动更新是否接收预发布版本（ST-37）。
	UpdaterPrerelease bool `yaml:"updater_prerelease"`
}

// TunSettings 是 TUN 只允许写入内核的白名单字段（FR-018）。
//
// 内核配置里的其它 TUN 高级键不在这里出现：管道只覆盖本节字段，其余键
// 保持用户在配置里写的值。
type TunSettings struct {
	// Stack 取 mips、gvisor、system 或 mixed。
	Stack string `yaml:"stack"`
	// Device 是自定义网卡名；空表示由内核分配。
	Device string `yaml:"device"`
	// AutoRoute 控制是否自动接管路由。
	AutoRoute bool `yaml:"auto-route"`
	// RouteExcludeAddress 是不接管的目标网段（CIDR）。
	RouteExcludeAddress []string `yaml:"route-exclude-address"`
	// StrictRoute 控制是否启用严格路由，避免流量绕过。
	StrictRoute bool `yaml:"strict-route"`
	// AutoDetectInterface 控制是否自动探测出口网卡。
	AutoDetectInterface bool `yaml:"auto-detect-interface"`
	// DNSHijack 是劫持的 DNS 地址列表，如 any:53、tcp://any:53。
	DNSHijack []string `yaml:"dns-hijack"`
	// DNSMode 是内核的 DNS 模式；空表示由内核决定。
	DNSMode string `yaml:"dns-mode"`
	// MTU 是 TUN 网卡的最大传输单元；0 表示内核默认，合法区间 576–9000。
	MTU int `yaml:"mtu"`
	// AutoRedirect 仅在 Linux 生效，其他平台忽略。
	AutoRedirect bool `yaml:"auto-redirect"`
}

// 设置项的默认值与合法取值。
const (
	ThemeDark = "dark"

	GlassStyleSolid  = "solid"
	GlassStyleLiquid = "liquid"
	GlassStyleLens   = "lens"

	// TrayPopover 左键托盘图标弹出/收起快捷面板。
	TrayPopover = "popover"
	// TrayShowWindow 左键托盘图标显示并聚焦主窗口。
	TrayShowWindow = "showWindow"
	// TrayMenu 左键托盘图标弹出原生托盘菜单。
	TrayMenu = "menu"
	// TrayNone 左键托盘图标不执行操作。
	TrayNone = "none"

	DefaultStartPage = "/"

	TunStackMips   = "mips"
	TunStackGvisor = "gvisor"
	TunStackSystem = "system"
	TunStackMixed  = "mixed"

	// DefaultTunStack 是新建 TUN 设置时的协议栈。
	DefaultTunStack = TunStackMips
	// DefaultTunDNSHijack 是默认劫持全部 DNS 查询。
	DefaultTunDNSHijack = "any:53"
	// DefaultTunMTU 表示由内核决定 MTU。
	DefaultTunMTU = 0
	// MinTunMTU 与 MaxTunMTU 是 MTU 的合法闭区间。
	MinTunMTU = 576
	MaxTunMTU = 9000

	// DefaultProxyGuardDuration 是守卫的默认校验周期（秒）。
	DefaultProxyGuardDuration = 30
	// MinProxyGuardDuration 与 MaxProxyGuardDuration 是周期钳制边界（秒）。
	MinProxyGuardDuration = 5
	MaxProxyGuardDuration = 300
)

// Default 返回默认设置：跟随系统外观与语言、启动进首页、点击托盘显示窗口。
func Default() Config {
	return Config{
		ThemeMode:                  ThemeDark,
		GlassStyle:                 GlassStyleLiquid,
		StartPage:                  DefaultStartPage,
		TrayClick:                  TrayPopover,
		Tun:                        DefaultTun(),
		ProxyGuardDuration:         DefaultProxyGuardDuration,
		ProxyHost:                  DefaultProxyHost,
		PACContent:                 DefaultPACContent,
		BindAddress:                DefaultBindAddress,
		ClashLogLevel:              DefaultLogLevel,
		MixedPort:                  DefaultMixedPort,
		ExternalController:         DefaultExternalController,
		WebUIList:                  DefaultWebUIList(),
		ThemeSetting:               DefaultThemeSetting(),
		Layout:                     DefaultLayoutSetting(),
		AppLogLevel:                DefaultLogLevel,
		AppLogMaxSizeMB:            DefaultAppLogMaxSizeMB,
		AppLogMaxFiles:             DefaultAppLogMaxFiles,
		AutoLogCleanDays:           DefaultAutoLogCleanDays,
		DefaultLatencyTest:         DefaultLatencyTestURL,
		DefaultLatencyTimeout:      DefaultLatencyTimeoutMs,
		AutoDelayDetectionInterval: DefaultAutoDelayMinutes,
		AutoLightWeightMinutes:     DefaultAutoLightWeightMinutes,
		EnvType:                    DefaultEnvType(),
		AutoBackupIntervalHours:    DefaultAutoBackupHours,
	}
}

// DefaultTun 返回 TUN 的默认白名单设置：mips、自动路由、自动探测出口、
// 劫持 any:53，网卡与 MTU 交给内核。
func DefaultTun() TunSettings {
	return TunSettings{
		Stack:               DefaultTunStack,
		AutoRoute:           true,
		AutoDetectInterface: true,
		DNSHijack:           []string{DefaultTunDNSHijack},
		MTU:                 DefaultTunMTU,
	}
}

// Bool 返回 v 的指针，便于给 Config 的布尔字段赋值。
func Bool(v bool) *bool { return &v }

// GlobalMergeEnabled 返回全局 Merge 是否启用；未设置时默认启用。
func (c Config) GlobalMergeEnabled() bool {
	return c.EnableGlobalMerge == nil || *c.EnableGlobalMerge
}

// GlobalScriptEnabled 返回全局 Script 是否启用；未设置时默认启用。
func (c Config) GlobalScriptEnabled() bool {
	return c.EnableGlobalScript == nil || *c.EnableGlobalScript
}

// ShouldAutoCloseConnection 返回链路变化时是否自动关闭旧连接；未设置时默认开启。
func (c Config) ShouldAutoCloseConnection() bool {
	return c.AutoCloseConnection == nil || *c.AutoCloseConnection
}

// ProxyGuardEnabled 返回系统代理守卫是否启用；未设置时默认开启。
func (c Config) ProxyGuardEnabled() bool {
	return c.EnableProxyGuard == nil || *c.EnableProxyGuard
}

// GuardIntervalSeconds 返回守卫的校验周期（秒），已钳制到合法区间。
func (c Config) GuardIntervalSeconds() int {
	return ClampGuardDuration(c.ProxyGuardDuration)
}

// ClampGuardDuration 把守卫周期钳制到 5–300 秒；0 或负数回落到默认值。
func ClampGuardDuration(sec int) int {
	if sec == 0 {
		return DefaultProxyGuardDuration
	}
	if sec < MinProxyGuardDuration {
		return MinProxyGuardDuration
	}
	if sec > MaxProxyGuardDuration {
		return MaxProxyGuardDuration
	}
	return sec
}

// ValidTunStack 报告 stack 是否属于四个合法协议栈。
func ValidTunStack(stack string) bool {
	switch stack {
	case TunStackMips, TunStackGvisor, TunStackSystem, TunStackMixed:
		return true
	}
	return false
}

// ValidTunMTU 报告 mtu 是否合法：0（内核默认）或 576–9000。
func ValidTunMTU(mtu int) bool {
	return mtu == DefaultTunMTU || (mtu >= MinTunMTU && mtu <= MaxTunMTU)
}

// ValidDNSHijack 报告单条 DNS 劫持项是否合法。
//
// 接受 `any:53`、`tcp://any:53`、`udp://any:53` 以及 `[::]:53` 这类写法：
// 去掉可选协议前缀后必须是 host:port，且端口为 1–65535。
func ValidDNSHijack(value string) bool {
	raw := strings.TrimSpace(value)
	for _, prefix := range []string{"tcp://", "udp://"} {
		raw = strings.TrimPrefix(raw, prefix)
	}
	host, port, err := net.SplitHostPort(raw)
	if err != nil || host == "" {
		return false
	}
	n, convErr := strconv.Atoi(port)
	return convErr == nil && n > 0 && n <= 65535
}

// ValidCIDR 报告 value 是否是合法 CIDR。
func ValidCIDR(value string) bool {
	_, _, err := net.ParseCIDR(strings.TrimSpace(value))
	return err == nil
}

// validTunDevice 报告自定义网卡名是否合法（空表示交给内核分配）。
func validTunDevice(device string) bool {
	if device == "" {
		return true
	}
	if len(device) > 32 {
		return false
	}
	for _, r := range device {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
		case r == '.' || r == '_' || r == '-':
		default:
			return false
		}
	}
	return true
}

// Normalize 把非法字段回落到安全值，并保留合法的高级设置。
func (t TunSettings) Normalize() TunSettings {
	out := t
	if !ValidTunStack(out.Stack) {
		out.Stack = DefaultTunStack
	}
	if !validTunDevice(out.Device) {
		out.Device = ""
	}
	if !ValidTunMTU(out.MTU) {
		out.MTU = DefaultTunMTU
	}
	out.RouteExcludeAddress = filterValid(out.RouteExcludeAddress, ValidCIDR)
	if out.DNSHijack == nil {
		out.DNSHijack = []string{DefaultTunDNSHijack}
	} else {
		out.DNSHijack = filterValid(out.DNSHijack, ValidDNSHijack)
		if out.DNSHijack == nil {
			// 显式写的空列表表示「不劫持任何 DNS」，不要回落成默认值。
			out.DNSHijack = []string{}
		}
	}
	return out
}

// filterValid 保留通过校验的项，并去掉首尾空白；没有合法项时返回 nil。
func filterValid(in []string, valid func(string) bool) []string {
	if len(in) == 0 {
		return nil
	}
	out := make([]string, 0, len(in))
	for _, item := range in {
		trimmed := strings.TrimSpace(item)
		if trimmed == "" || !valid(trimmed) {
			continue
		}
		out = append(out, trimmed)
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// Path 返回数据目录下的 verge.yaml 路径。
func Path(dir string) string { return filepath.Join(dir, "verge.yaml") }

// Normalize 把非法或缺失的值回落到默认值，并保证 StartPage 非空。
func (c Config) Normalize() Config {
	out := c
	out.ThemeMode = ThemeDark
	switch out.GlassStyle {
	case GlassStyleSolid, GlassStyleLiquid, GlassStyleLens:
	default:
		out.GlassStyle = GlassStyleLiquid
	}
	switch out.TrayClick {
	case TrayPopover, TrayShowWindow, TrayMenu, TrayNone:
	default:
		out.TrayClick = TrayPopover
	}
	if out.StartPage == "" {
		out.StartPage = DefaultStartPage
	}
	out.Tun = out.Tun.Normalize()
	out.ProxyGuardDuration = ClampGuardDuration(out.ProxyGuardDuration)
	return out.normalizeSettings()
}

// Load 读取 path 的设置。文件不存在时返回默认值且不报错。
func Load(path string) (Config, error) {
	var c Config
	if err := store.ReadYAML(path, &c); err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return Default(), nil
		}
		return Default(), err
	}
	return c.Normalize(), nil
}

// Save 写入设置，保留文件中的其他键。
func Save(path string, c Config) error {
	return store.MergeYAMLKeepingUnknown(path, c.Normalize())
}
