package app

import "github.com/myclash/myclash/internal/updater"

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
	// ModePending 是正在切换的分流模式；空表示没有待处理的切换。
	ModePending string
	// ModeError 是最近一次切换分流模式失败的可读原因；切换成功时清空。
	ModeError string
	// ModeRejectSeq 每次切换分流模式失败时递增，供界面触发回弹抖动反馈。
	ModeRejectSeq int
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
	// GlassStyle 取 solid、liquid 或 lens。
	GlassStyle string
	// Language 是 BCP 47 标签；空表示跟随系统。
	Language string
	// StartPage 是启动时显示的页面路径。
	StartPage string
	// TrayClick 取 popover、showWindow、menu 或 none。
	TrayClick string
	// AutoCloseConnection 控制切换节点、模式或系统代理时是否自动断开活动连接。
	AutoCloseConnection bool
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
	// Usage 是当前订阅的流量额度与到期信息。
	Usage ProfileUsage
}

// RegionRef 是从节点名派生出的地区引用。解析失败时 Label 为「未标注」，
// Code 与 Flag 为空；地区只做离线派生，不发起任何网络查询。
type RegionRef struct {
	// Code 是 ISO 3166-1 alpha-2 代码；未识别时为空。
	Code string
	// Label 是中文地区名，如「香港」；未识别时为「未标注」。
	Label string
	// Flag 是地区旗帜 emoji；未识别时为空。
	Flag string
}

// NodeView 是一个可选出口的展示信息。
type NodeView struct {
	// Name 是节点名，同时用作列表的稳定 Key。
	Name string
	// Delay 是最近一次延迟（毫秒）；0 表示未测。
	Delay int
	// Available 表示最近一次测试是否成功。
	Available bool
	// GroupType 是成员本身为策略组时的内核类型；空表示具体节点。
	GroupType string
	// Protocol 是具体节点的协议短标签，如 hy2、trojan；成员是组时为空。
	Protocol string
	// Region 是从节点名解析出的地区；解析失败时 Label 为「未标注」。
	Region RegionRef
	// Testing 表示该节点正在测速；全部测速时同一节点在所有组里都为 true。
	Testing bool
	// Favorite 表示这个节点已收藏，跨策略组共享。
	Favorite bool
}

// GroupStats 是由同一个组的完整成员列表派生的统计值；它不受搜索、
// 筛选与地区筛选影响，保证组行概览不会因为过滤而失真。
type GroupStats struct {
	// Total 是成员总数（含嵌套组）。
	Total int
	// Available 是最近一次检查可用的成员数。
	Available int
	// Untested 是可用但尚未测出延时的成员数。
	Untested int
	// Attention 是不可用或延时超过 300ms 的成员数。
	Attention int
	// AverageDelay 是已测且可用成员的平均延时（毫秒）；0 表示没有数据。
	AverageDelay int
}

// GroupView 是一个策略组。
type GroupView struct {
	// Name 是组名。
	Name string
	// Type 是内核给出的组类型，如 Selector、URLTest；界面据此判断能否手动选节点。
	Type string
	// Now 是当前选中的节点名；空表示未选择。
	Now string
	// Nodes 是组内成员。
	Nodes []NodeView
	// Selectable 表示用户能否手动改变该组的当前成员。自动测速、负载均衡、
	// 链式组以及内核不支持写入的组都为 false。
	Selectable bool
	// Stats 是基于完整成员列表派生的概览统计。
	Stats GroupStats
	// MatchCount 是「全部」搜索作用域下该组命中的成员数；仅搜索时有意义。
	MatchCount int
}

// RegionFacet 是当前活动组内某个地区的节点计数。
type RegionFacet struct {
	// Code 是 ISO 3166-1 alpha-2 代码；未识别时为空。
	Code string
	// Label 是中文地区名或「未标注」。
	Label string
	// Flag 是地区旗帜 emoji；未标注时为空。
	Flag string
	// Count 是当前组内该地区的节点数。
	Count int
}

// ChainStep 的取值。
const (
	// ChainStepGroup 表示这一层是策略组。
	ChainStepGroup = "group"
	// ChainStepNode 表示这一层是具体节点。
	ChainStepNode = "node"
)

// ChainStep 是链路中的一层：策略组或最终节点。
type ChainStep struct {
	// Name 是组名或节点名。
	Name string
	// Kind 取 ChainStepGroup 或 ChainStepNode。
	Kind string
	// Delay 是该层节点的延时（毫秒）；组层通常为 0。
	Delay int
	// Available 是该层最近一次检查是否可用。
	Available bool
}

// ChainView 是从当前组沿 Now 下钻到具体节点得到的解析结果。
type ChainView struct {
	// Steps 是从活动组到末端节点的完整路径，最多 9 层（8 个组 + 节点）。
	Steps []ChainStep
	// Terminal 是末端节点；无法解析到具体节点时为零值。
	Terminal NodeView
	// Depth 是经过的策略组层数，上限 8。
	Depth int
	// Loop 表示解析时检测到循环引用。
	Loop bool
	// Truncated 表示链路超过深度上限被截断。
	Truncated bool
}

// ProxiesPrefs 是代理页的视图偏好。ActiveGroup、Sort、Density、Filter、Scope
// 的取值与 ui_state.json 中 proxies 段一致；Query 与 Region 只存在于内存中。
type ProxiesPrefs struct {
	// ActiveGroup 是当前活动组名；空或不存在时回退第一个组。
	ActiveGroup string
	// Sort 取 default、delay、name 或 region。
	Sort string
	// Density 取 detailed 或 compact。
	Density string
	// Filter 取 all、available、untested、attention 或 favorite。
	Filter string
	// Scope 取 group 或 all。
	Scope string
	// Query 是当前搜索词；不持久化，避免重启后出现空页面。
	Query string
	// Region 是当前地区筛选的中文名；空表示不筛选，不持久化。
	Region string
}

// TestProgress 是一次「全部测速」的进度。
type TestProgress struct {
	// Testing 表示是否有全部测速在进行。
	Testing bool
	// Done 是已完成唯一节点数。
	Done int
	// Total 是唯一节点总数。
	Total int
}

// ProxyRouteNode 是地球航线使用的具体代理节点元数据。
type ProxyRouteNode struct {
	// Region 是从节点名解析出的地区。
	Region RegionRef
	// DialerProxy 是此节点连接前经过的代理或策略组。
	DialerProxy string
	// GeoName 是用于解析地理坐标的原始节点名；链式出口节点指向原落地跳点名，
	// 避免自定义链名包含入口地名或不含地区关键词时误判坐标。
	GeoName string
}

// ProxySelectionView 记录最新一次节点选择的目标和结果。
type ProxySelectionView struct {
	// Seq 是请求序号，0 表示还没有节点切换请求。
	Seq uint64
	// Group 和 Node 是用户请求切换到的策略组与成员。
	Group, Node string
	// Pending 和 Failed 表示请求尚未确认或已失败。
	Pending, Failed bool
}

// ProxiesView 是代理页的展示数据。
type ProxiesView struct {
	// Groups 是全部策略组；组顺序保持不变，成员已按偏好排序与筛选。
	// 过滤只会清空组的成员，不会删除组本身，保证当前选择所在组始终存在。
	Groups []GroupView
	// AllGroups 以原始顺序保留完整成员，供托盘快捷面板等独立视图使用。
	AllGroups []GroupView
	// Selection 是最新一次节点选择的进度与结果。
	Selection ProxySelectionView
	// RouteNodes 保存未过滤的具体代理节点，包含不属于任何策略组的中转节点。
	RouteNodes map[string]ProxyRouteNode
	// Regions 是活动组的地区计数，供地区筛选条使用。
	Regions []RegionFacet
	// Prefs 是当前视图偏好。
	Prefs ProxiesPrefs
	// Chain 是活动组解析到具体节点的链路。
	Chain ChainView
	// Testing 是「全部测速」的进度。
	Testing TestProgress
	// ActiveGroup 是当前活动组名（偏好非法时回退到第一个组）。
	ActiveGroup string
	// ActiveNode 是活动组的当前成员；为空表示尚未选择。
	ActiveNode string
	// ActiveDelay 是链路末端节点的延迟（毫秒）；0 表示未知。
	ActiveDelay int
	// ActiveAvailable 表示链路末端节点最近一次检查是否可用。
	ActiveAvailable bool
	// AverageDelay 是全部唯一节点中已知延迟的平均值（毫秒）；0 表示没有数据。
	AverageDelay int
	// Online 是全局唯一节点中可用的数量。
	Online int
	// Total 是全局唯一节点总数。
	Total int
	// LocatedGroup 是规则页或连接页请求跨页定位高亮的目标策略组名。
	LocatedGroup string
	// LocateSeq 为单调递增定位序号，代理页据此区分「新一轮跨页跳转定位」。
	LocateSeq uint64
}

// TrafficSamples 是流量图保留的每秒采样数。
const TrafficSamples = 60

// TrafficMinutes 是流量统计保留的每分钟桶数。
const TrafficMinutes = 60

// TrafficView 是实时流量与累计流量的展示数据。
type TrafficView struct {
	// Ready 表示内核已返回过至少一次流量数据。
	Ready bool
	// Down 与 Up 是最近一秒的速率（字节/秒）。
	Down, Up float64
	// DownValue 是下行速率的数值部分。
	DownValue string
	// UpValue 是上行速率的数值部分。
	UpValue string
	// DownUnit 是下行速率的单位。
	DownUnit string
	// UpUnit 是上行速率的单位。
	UpUnit string
	// DownHistory 与 UpHistory 是最近 60 秒的速率，旧到新。
	DownHistory, UpHistory [TrafficSamples]float64
	// Count 是有效采样数，历史从数组开头向后取。
	Count int
	// Active 是当前活动连接数。
	Active int
	// TotalDown 与 TotalUp 是内核启动以来的累计字节数。
	TotalDown, TotalUp int64
	// TotalDownText 与 TotalUpText 是累计流量的展示文本。
	TotalDownText, TotalUpText string
	// TotalDownValue 与 TotalDownUnit 是累计下行流量的数值与单位。
	TotalDownValue string
	// TotalDownUnit 是累计下行流量的单位。
	TotalDownUnit string
	// TotalUpValue 是累计上行流量的数值。
	TotalUpValue string
	// TotalUpUnit 是累计上行流量的单位。
	TotalUpUnit string
	// PeakDownText 是最近 60 秒的下行峰值，已带单位。
	PeakDownText string
	// PeakUpText 是最近 60 秒的上行峰值，已带单位。
	PeakUpText string
	// AvgDownText 是最近 60 秒的下行均值，已带单位。
	AvgDownText string
	// AvgUpText 是最近 60 秒的上行均值，已带单位。
	AvgUpText string
	// MinuteDown 与 MinuteUp 是最近每分钟的流量（字节），旧到新。
	MinuteDown, MinuteUp [TrafficMinutes]float64
	// MinuteCount 是有效分钟桶数。
	MinuteCount int
	// MinutePeakText 是单分钟下载与上传合计的峰值，已带单位。
	MinutePeakText string
	// MinuteYMax 是分钟柱状图的纵轴上限。
	MinuteYMax float64
	// MinuteYLabels 是从上到下的 5 个分钟刻度文本。
	MinuteYLabels [5]string
	// YMax 是图表纵轴上限。
	YMax float64
	// YLabels 是从上到下的 5 个刻度文本。
	YLabels [5]string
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
	// PACURL 是系统当前启用的 PAC 地址；非 PAC 模式时为空。
	PACURL string
	// BypassSummary 是系统当前绕过列表的只读摘要文本。
	BypassSummary string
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
	// RulesCount 为当前内核加载的生效规则总数，与规则页头部保持完全一致。
	RulesCount int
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
	// FollowProxy 是跟随当前代理的已确认出口，等待绑定时没有成员。
	FollowProxy FollowProxyView
	// Sysproxy 是系统代理的状态。
	Sysproxy SysproxyView
	// Traffic 是实时与累计流量。
	Traffic TrafficView
	// Profiles 是配置页的数据。
	Profiles ProfilesVM
	// Editor 是 YAML 编辑器的状态。
	Editor EditorVM
	// Overrides 是覆写对话框的状态。
	Overrides OverridesVM
	// Runtime 是运行时配置。
	Runtime RuntimeVM
	// Conns 是连接观测页的数据。
	Conns ConnectionsVM
	// Rules 是规则与规则集页的数据。
	Rules RulesVM
	// Logs 是实时日志页的数据。
	Logs LogsVM
	// System 是服务模式、TUN 与守卫的系统状态。
	System SystemView
	// Settings 是设置页全量分组与对话框共享的只读视图。
	Settings SettingsView
	// Backup 是备份与 WebDAV 同步视图（M6）。
	Backup BackupView
	// Unlock 是流媒体与 AI 解锁检测视图（M6）。
	Unlock UnlockView
	// NetDiag 是首页网络诊断（出口 IP 与站点连通性）视图。
	NetDiag NetDiagView
	// SysInfo 是首页系统信息（程序内存/CPU 占用、系统版本、内核版本）视图。
	SysInfo SystemInfoView
	// Updater 是应用自动更新视图（M6）。
	Updater updater.State
	// Notices 是待展示的非阻塞通知。
	Notices []Notice
}

// DefaultSnapshot 返回首次启动时的状态：无配置、未启动、跟随系统主题。
func DefaultSnapshot() Snapshot {
	return Snapshot{
		Run:      RunState{Phase: PhaseNotRunning, Mode: "rule"},
		Verge:    Settings{GlassStyle: "liquid", StartPage: "/", AutoCloseConnection: true},
		Proxies:  ProxiesView{Prefs: defaultProxiesPrefs()},
		Conns:    defaultConnectionsVM(),
		Logs:     defaultLogsVM(),
		System:   defaultSystemView(),
		Settings: defaultSettingsView(),
		Backup:   defaultBackupView(),
		Unlock:   defaultUnlockView(),
		NetDiag:  defaultNetDiagView(),
		SysInfo:  defaultSystemInfoView(),
		Updater:  defaultUpdaterState(),
	}
}
