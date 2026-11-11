package app

// Phase 是内核的运行阶段。取值与界面展示一一对应。
type Phase string

// 运行阶段。
const (
	PhaseNotRunning Phase = "notRunning"
	PhaseStarting   Phase = "starting"
	PhaseReady      Phase = "ready"
	PhaseFailed     Phase = "failed"
)

// RunState 是首页与托盘共同读取的运行状态。
type RunState struct {
	// Phase 是内核阶段；界面据它决定展示状态、进度还是失败原因。
	Phase Phase
	// Mode 是代理模式（rule/global/direct）；未知值原样展示。
	Mode string
	// Nodes 是当前配置的节点数量，用于空态判断。
	Nodes int
	// Failure 是失败类别，仅 PhaseFailed 时非空。
	Failure string
	// FailureDetail 是失败的技术细节，供界面展开与日志排查。
	FailureDetail string
	// MixedPort 是内核实际使用的混合端口。
	MixedPort int
	// PortFallback 表示首选端口被占用，已回退到 MixedPort。
	PortFallback bool
	// PreferredPort 是配置里的首选端口，用于向用户解释回退原因。
	PreferredPort int
}

// Settings 是界面直接读取的偏好。
type Settings struct {
	// ThemeMode 取 light、dark 或 system。
	ThemeMode string
	// Language 是 BCP 47 标签；空表示跟随系统。
	Language string
	// StartPage 是启动时显示的页面路径。
	StartPage string
	// TrayClick 取 showWindow、menu 或 none。
	TrayClick string
}

// ProfileView 是当前配置的展示信息。
type ProfileView struct {
	// HasProfile 表示是否已有生效配置。
	HasProfile bool
	// Name 是配置名称。
	Name string
	// UpdatedAt 是最近一次成功更新的时间，已格式化；未知为空。
	UpdatedAt string
	// Usable 表示配置是否可用；不可用时 Reason 说明原因。
	Usable bool
	// Reason 是不可用的原因。
	Reason string
}

// NodeView 是一个可选出口的展示信息。
type NodeView struct {
	// Name 是节点名，同时用作列表的稳定 Key。
	Name string
	// Delay 是最近一次延迟（毫秒）；0 表示未测。
	Delay int
	// Available 表示最近一次测试是否成功。
	Available bool
}

// GroupView 是一个策略组。
type GroupView struct {
	// Name 是组名。
	Name string
	// Now 是当前选中的节点名；空表示未选择。
	Now string
	// Nodes 是组内成员。
	Nodes []NodeView
}

// ProxyRow 是代理页列表中的一行：组头或某个节点。
type ProxyRow struct {
	// Kind 取 "group" 或 "node"。
	Kind string
	// Group 是所属策略组名（组头行即自身）。
	Group string
	// Name 是组名或节点名。
	Name string
	// Delay 是节点最近一次延迟（毫秒），仅节点行有意义。
	Delay int
	// Available 表示节点最近一次检查是否可用。
	Available bool
	// Selected 表示该节点是所在组的当前选择。
	Selected bool
	// Testing 表示该节点正在测速。
	Testing bool
}

// 行的种类。
const (
	RowGroup = "group"
	RowNode  = "node"
)

// ProxiesView 是代理页的展示数据。
type ProxiesView struct {
	// Groups 是已排序的策略组。
	Groups []GroupView
	// Rows 是扁平化后的列表行，供虚拟化列表直接绘制。
	Rows []ProxyRow
	// Filter 是当前的过滤词。
	Filter string
}

// ImportState 是一次导入的进行状态与结果。
type ImportState struct {
	// Busy 表示正在拉取或写入。
	Busy bool
	// Kind 是失败类别；空表示没有错误。
	Kind string
	// Detail 是失败的技术细节，供日志与「详情」使用。
	Detail string
	// Done 表示最近一次导入成功。
	Done bool
}

// SysproxyView 是系统代理的展示状态。
type SysproxyView struct {
	// Enabled 是系统当前实际是否启用代理，而不是用户意图。
	Enabled bool
	// Host 是系统记录的代理主机。
	Host string
	// Port 是系统记录的代理端口。
	Port int
	// Busy 表示正在应用开关。
	Busy bool
	// Kind 是最近一次失败类别；空表示没有错误。
	Kind string
}

// HomeView 是首页的展示数据。
type HomeView struct {
	// Profile 是当前配置。
	Profile ProfileView
	// Import 是导入状态。
	Import ImportState
}

// Snapshot 是窗口绘制所需的全部数据。
//
// 它只在主线程写入；视图读取时不得修改其中的切片。
type Snapshot struct {
	// Run 是内核与代理的当前状态。
	Run RunState
	// Verge 是界面偏好。
	Verge Settings
	// Home 是首页的数据。
	Home HomeView
	// Proxies 是代理页的数据。
	Proxies ProxiesView
	// Sysproxy 是系统代理的状态。
	Sysproxy SysproxyView
}

// DefaultSnapshot 返回首次启动时的状态：无配置、未启动、跟随系统主题。
func DefaultSnapshot() Snapshot {
	return Snapshot{
		Run:   RunState{Phase: PhaseNotRunning, Mode: "rule"},
		Verge: Settings{ThemeMode: "system", StartPage: "/"},
	}
}
