package app

import "github.com/myclash/myclash/internal/config/verge"

// 服务界面状态常量（data-model §2.2）。
const (
	// ServiceNotInstalled 表示服务未安装。
	ServiceNotInstalled = "notInstalled"
	// ServiceInstalledNotRunning 表示已安装但未运行。
	ServiceInstalledNotRunning = "installedNotRunning"
	// ServiceNeedsRepair 表示版本不匹配，需要修复。
	ServiceNeedsRepair = "needsRepair"
	// ServiceRunning 表示服务运行中且版本一致。
	ServiceRunning = "running"
	// ServiceBusy 表示安装/卸载/修复/重装进行中。
	ServiceBusy = "busy"
)

// 运行模式取值，与 ui_state.json 的 system.mode 一致。
const (
	// ModeEmbedded 是进程内内核模式。
	ModeEmbedded = "embedded"
	// ModeService 是服务模式。
	ModeService = "service"
	// ModeStarting 表示正在切换到服务模式。
	ModeStarting = "starting"
)

// TUN 失败分类（data-model §4.3）。
const (
	// TunFailurePermission 表示授权被拒或无权限。
	TunFailurePermission = "permission"
	// TunFailureService 表示服务不可用。
	TunFailureService = "service"
	// TunFailureConfig 表示配置被内核拒绝。
	TunFailureConfig = "config"
	// TunFailureTimeout 表示等待就绪超时。
	TunFailureTimeout = "timeout"
	// TunFailureKernelRejected 表示内核拒绝启用 TUN。
	TunFailureKernelRejected = "kernelRejected"
	// TunFailureVerify 表示核实接管失败（网卡或 /configs 不符）。
	TunFailureVerify = "verify"
)

// ServiceView 是提权服务的展示状态。
type ServiceView struct {
	// Installed 表示注册项或二进制存在。
	Installed bool
	// Running 表示握手成功。
	Running bool
	// Version 是握手返回的服务版本；未知为空。
	Version string
	// ExpectedVersion 是应用期望的版本。
	ExpectedVersion string
	// VersionMatch 表示服务版本与期望一致。
	VersionMatch bool
	// ProtoVersion 是服务报告的协议版本。
	ProtoVersion uint16
	// Busy 表示安装/卸载/修复/重装进行中。
	Busy bool
	// BusyAction 取 install、uninstall、repair 或 reinstall。
	BusyAction string
	// ErrorKind 是 errs.Kind 字符串；最近一次动作失败时非空。
	ErrorKind string
	// Error 是已本地化、可直接展示的原因。
	Error string
	// CheckedAt 是最近一次探测时间（Unix 秒）。
	CheckedAt int64
}

// State 返回界面主状态，按 data-model §2.2 的派生规则计算。
//
// 动作失败不改变主状态：它体现在 ErrorKind/Error 上，由界面在状态行下方
// 追加「上一条动作失败 + 原因」，避免把「未安装」误显示成「失败」。
func (s ServiceView) State() string {
	switch {
	case s.Busy:
		return ServiceBusy
	case s.Running && !s.VersionMatch:
		return ServiceNeedsRepair
	case s.Running:
		return ServiceRunning
	case s.Installed:
		return ServiceInstalledNotRunning
	default:
		return ServiceNotInstalled
	}
}

// Usable 报告服务是否可用于服务模式与 TUN。
func (s ServiceView) Usable() bool {
	return s.State() == ServiceRunning
}

// ModeView 是运行模式的展示状态。
type ModeView struct {
	// Preference 是用户偏好：service 或 embedded。
	Preference string
	// Actual 是实际生效模式：service、embedded 或 starting。
	Actual string
	// Degraded 表示已从服务模式降级到进程内。
	Degraded bool
	// DegradeReason 是降级原因分类。
	DegradeReason string
	// Since 是最近一次切换时间（Unix 秒）。
	Since int64
}

// TunSettingsView 是 TUN 对话框与设置页读取的偏好值。
type TunSettingsView struct {
	// Stack 取 mips、gvisor、system 或 mixed。
	Stack string
	// Device 是自定义网卡名；空表示内核分配。
	Device string
	// AutoRoute 控制是否自动接管路由。
	AutoRoute bool
	// RouteExcludeAddress 是不接管的目标网段。
	RouteExcludeAddress []string
	// StrictRoute 控制是否启用严格路由。
	StrictRoute bool
	// AutoDetectInterface 控制是否自动探测出口网卡。
	AutoDetectInterface bool
	// DNSHijack 是劫持的 DNS 地址列表。
	DNSHijack []string
	// DNSMode 是内核 DNS 模式；空表示内核默认。
	DNSMode string
	// MTU 是网卡 MTU；0 表示内核默认。
	MTU int
	// AutoRedirect 仅 Linux 生效。
	AutoRedirect bool
}

// TunView 是 TUN 的偏好与运行状态。
type TunView struct {
	// Enabled 是用户偏好（verge.enable_tun_mode）。
	Enabled bool
	// Active 是内核实际接管（/configs + 网卡核实）。
	Active bool
	// Starting 表示切换进行中。
	Starting bool
	// FailureKind 是失败分类；空表示无失败。
	FailureKind string
	// Failure 是可读失败原因。
	Failure string
	// Interface 是探测到的 TUN 网卡名；空表示未知。
	Interface string
	// Settings 是用户保存的白名单偏好。
	Settings TunSettingsView
}

// GuardView 是系统代理守卫的展示状态。
type GuardView struct {
	// Enabled 表示守卫是否启用。
	Enabled bool
	// IntervalSeconds 是校验周期（秒）。
	IntervalSeconds int
	// LastCheck 是最近一次校验时间（Unix 秒）。
	LastCheck int64
	// LastRestore 是最近一次恢复时间（Unix 秒）。
	LastRestore int64
	// Failures 是连续失败次数。
	Failures int
	// Stopped 表示守卫已因连续失败停止。
	Stopped bool
	// StopReason 取 permission、repeatedFailure 或 disabled。
	StopReason string
}

// PendingFailure 是待处理失败项（界面只读，跨重启保留）。
type PendingFailure struct {
	// ID 是稳定标识，如 core:start、tun:enable。
	ID string
	// Kind 取 core、service、tun、guard 或 network。
	Kind string
	// Message 是已本地化、可读的原因。
	Message string
	// Detail 是脱敏技术细节，可为空。
	Detail string
	// At 是发生时间（Unix 秒）。
	At int64
	// Action 是建议动作：retryService、retryTun、restartCore 或 reenableGuard。
	Action string
	// Resolved 表示问题已解决（界面不再展示）。
	Resolved bool
}

// MigrationView 是迁移/修复向导的状态。
type MigrationView struct {
	// Open 表示向导正在展示。
	Open bool
	// Trigger 取 versionMismatch、tunWithoutService 或 protoMismatch。
	Trigger string
	// Fingerprint 是「不再提示」的指纹。
	Fingerprint string
	// ServiceVersion 是触发时的服务版本；未知为 none。
	ServiceVersion string
	// Busy 表示向导里的动作正在执行。
	Busy bool
	// Error 是动作失败的可读原因。
	Error string
}

// SystemView 是「系统与权限」相关状态的唯一来源（data-model §10）。
//
// 所有字段由 app.publish 写入，UI 只读；顶栏与设置页必须读同一份数据。
type SystemView struct {
	// Service 是提权服务状态。
	Service ServiceView
	// Mode 是运行模式。
	Mode ModeView
	// Tun 是 TUN 偏好与运行状态。
	Tun TunView
	// Guard 是系统代理守卫状态。
	Guard GuardView
	// Failures 是未解决的失败项。
	Failures []PendingFailure
	// Migration 是迁移向导状态。
	Migration MigrationView
	// Notes 是降级/离线/残留等一次性提示。
	Notes []string
}

// defaultSystemView 返回首次启动的系统状态：进程内模式、服务未安装。
func defaultSystemView() SystemView {
	return SystemView{
		Mode: ModeView{Preference: ModeEmbedded, Actual: ModeEmbedded},
		Guard: GuardView{
			Enabled:         true,
			IntervalSeconds: verge.DefaultProxyGuardDuration,
		},
		Tun: TunView{Settings: tunSettingsView(verge.DefaultTun())},
	}
}

// tunSettingsView 把配置模型转换成界面视图。
func tunSettingsView(in verge.TunSettings) TunSettingsView {
	out := TunSettingsView{
		Stack:               in.Stack,
		Device:              in.Device,
		AutoRoute:           in.AutoRoute,
		RouteExcludeAddress: append([]string(nil), in.RouteExcludeAddress...),
		StrictRoute:         in.StrictRoute,
		AutoDetectInterface: in.AutoDetectInterface,
		DNSHijack:           append([]string(nil), in.DNSHijack...),
		DNSMode:             in.DNSMode,
		MTU:                 in.MTU,
		AutoRedirect:        in.AutoRedirect,
	}
	return out
}

// vergeTunSettings 把界面视图还原成配置模型。
func vergeTunSettings(in TunSettingsView) verge.TunSettings {
	return verge.TunSettings{
		Stack:               in.Stack,
		Device:              in.Device,
		AutoRoute:           in.AutoRoute,
		RouteExcludeAddress: append([]string(nil), in.RouteExcludeAddress...),
		StrictRoute:         in.StrictRoute,
		AutoDetectInterface: in.AutoDetectInterface,
		DNSHijack:           append([]string(nil), in.DNSHijack...),
		DNSMode:             in.DNSMode,
		MTU:                 in.MTU,
		AutoRedirect:        in.AutoRedirect,
	}
}
