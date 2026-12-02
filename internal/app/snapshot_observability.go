package app

import (
	"time"

	"github.com/myclash/myclash/internal/config/uistate"
)

// 连接视图标签、排序方式及日志来源/级别常量。
const (
	ConnViewActive = "active"
	ConnViewClosed = "closed"

	ConnSortDefault = uistate.SortDefault
	ConnSortDlSpeed = uistate.SortDlSpeed
	ConnSortUlSpeed = uistate.SortUlSpeed

	LogSourceKernel = "kernel"
	LogSourceApp    = "app"

	LogLevelAll     = "all"
	LogLevelDebug   = "debug"
	LogLevelInfo    = "info"
	LogLevelWarning = "warning"
	LogLevelError   = "error"
)

// ConnColumnVM 描述连接表中单个可配置列的显示顺序与开关状态。
type ConnColumnVM struct {
	// ID 对应 uistate 中的 13 个内置列常量之一。
	ID string
	// Visible 表示当前列是否展示在连接表中。
	Visible bool
}

// ConnectionStats 展示连接页顶部的全球唯一汇总统计卡（不受搜索或视图切换影响）。
type ConnectionStats struct {
	// ActiveCount 为当前全部活动连接总数。
	ActiveCount int
	// DownloadSpeed 为全局当前下行实时速率（字节/秒）。
	DownloadSpeed int64
	// UploadSpeed 为全局当前上行实时速率（字节/秒）。
	UploadSpeed int64
	// DownloadSpeedText 为预格式化全局下行速率文本。
	DownloadSpeedText string
	// UploadSpeedText 为预格式化全局上行速率文本。
	UploadSpeedText string
	// DownloadTotal 为内核启动至今累计下行字节数。
	DownloadTotal int64
	// UploadTotal 为内核启动至今累计上行字节数。
	UploadTotal int64
	// DownloadTotalText 为预格式化累计下行流量文本。
	DownloadTotalText string
	// UploadTotalText 为预格式化累计上行流量文本。
	UploadTotalText string
	// Memory 为内核当前报告的运行内存字节数。
	Memory uint64
	// MemoryText 为预格式化内存文本。
	MemoryText string
}

// ConnectionItem 是连接页列表中单条活动或已关闭连接的只读视图模型。
type ConnectionItem struct {
	// ID 是内核分配的连接唯一标识符。
	ID string
	// Host 为目标域名；无域名时回退为目标 IP。
	Host string
	// Target 为 host:dstPort 完整目标地址展示文本。
	Target string
	// Type 为预格式化协议类型，如 HTTP · tcp。
	Type string
	// Network 为传输层协议（tcp/udp）。
	Network string
	// InboundType 为入站协议类型（HTTP/SOCKS5/Tun 等）。
	InboundType string
	// Rule 为命中的分流规则类型。
	Rule string
	// RulePayload 为命中规则的载荷参数。
	RulePayload string
	// MatchedRuleText 为预格式化规则展示文本，如 DOMAIN-SUFFIX · example.com。
	MatchedRuleText string
	// RuleSnippetText 为可一键复制的 Clash 分流规则片段，如 DOMAIN-SUFFIX,example.com。
	RuleSnippetText string
	// Chains 为原始转发链路切片。
	Chains []string
	// ChainsText 为预格式化链路文本，如 PROXY → HK 01。
	ChainsText string
	// LocateGroup 为链路中可跨页跳转的首个非内置策略组名；仅内置策略时为空。
	LocateGroup string
	// Process 为关联进程名称。
	Process string
	// ProcessPath 为关联进程完整路径。
	ProcessPath string
	// Source 为源地址端口文本（srcIP:srcPort）。
	Source string
	// SourceIP 为源 IP 地址。
	SourceIP string
	// DestinationIP 为目标 IP 地址。
	DestinationIP string
	// DestinationPort 为目标端口文本。
	DestinationPort string
	// DownloadTotal 为单条连接累计下行字节数。
	DownloadTotal int64
	// UploadTotal 为单条连接累计上行字节数。
	UploadTotal int64
	// DownloadTotalText 为预格式化累计下行字节文本。
	DownloadTotalText string
	// UploadTotalText 为预格式化累计上行字节文本。
	UploadTotalText string
	// DownloadSpeed 为由 500ms 差分得到的下行实时速率（字节/秒）；已关闭恒为 0。
	DownloadSpeed int64
	// UploadSpeed 为由 500ms 差分得到的上行实时速率（字节/秒）；已关闭恒为 0。
	UploadSpeed int64
	// DownloadSpeedText 为预格式化下行速率文本。
	DownloadSpeedText string
	// UploadSpeedText 为预格式化上行速率文本。
	UploadSpeedText string
	// Start 为连接建立时间。
	Start time.Time
	// ClosedAt 为连接进入已关闭归档的时间；活动连接为零值。
	ClosedAt time.Time
	// ElapsedText 为预格式化持续时长或结束时长文本。
	ElapsedText string
	// Closed 标明该条连接是否属于已关闭归档列表。
	Closed bool
}

// ConnectionsVM 是连接观测页的完整快照视图模型。
type ConnectionsVM struct {
	// View 为 "active" 或 "closed"。
	View string
	// Query 为当前搜索框关键词。
	Query string
	// Sort 为当前排序键（default/dlSpeed/ulSpeed）。
	Sort string
	// Columns 保存 13 列的展示先后与显隐配置。
	Columns []ConnColumnVM
	// Stats 为全局 4 统计卡数据。
	Stats ConnectionStats
	// Rows 为过滤与排序后的可见连接列表，由视图虚拟化渲染。
	Rows []ConnectionItem
	// ActiveTotal 记录未过滤前活动连接总条数。
	ActiveTotal int
	// ClosedTotal 记录未过滤前已关闭归档连接总条数。
	ClosedTotal int
	// Error 保存最近一次就绪态轮询或关闭操作失败提示；空串表示无错误。
	Error string
}

// RuleItem 表示分流规则表格中的一条只读规则行。
type RuleItem struct {
	// Index 为保留原顺序的 1-based 规则序号。
	Index int
	// Type 为规则类型，如 GEOIP、RuleSet、DOMAIN-SUFFIX、Match。
	Type string
	// Payload 为规则载荷；Match 等无载荷规则在视图展示为 —。
	Payload string
	// Proxy 为命中的策略组或内置策略名。
	Proxy string
	// Size 在 GEOIP/GEOSITE 上为词库大小，其他规则上为 -1。
	Size int
	// SizeText 为预格式化规则集条目数，-1 时为 "—"。
	SizeText string
	// CanLocate 表示点击策略列时是否可跨页跳转到代理页对应策略组。
	CanLocate bool
	// Raw 为规范化后的规则文本（如 DOMAIN-SUFFIX,google.com,Proxy），用于编辑与删除定位。
	Raw string
	// Custom 表示该规则来源于独立自定义规则覆写层（rules_config.yaml）。
	Custom bool
}

// RuleProviderItem 表示一条规则集的运行状态与更新能力。
type RuleProviderItem struct {
	// Name 为规则集唯一名称。
	Name string
	// Behavior 为 domain、ipcidr 或 classical。
	Behavior string
	// VehicleType 为 HTTP、File、Inline 或 Compatible。
	VehicleType string
	// Format 为规则格式；Inline 或未提供时为 "—"。
	Format string
	// RuleCount 为当前规则集加载条数。
	RuleCount int
	// UpdatedAtText 为预格式化最近更新时间，零值时为 "—"。
	UpdatedAtText string
	// CanUpdate 标明是否支持刷新（Inline 与 Compatible 为 false）。
	CanUpdate bool
	// Updating 表示当前规则集正在执行更新。
	Updating bool
	// LastError 记录最近一次更新失败详情；空表示成功。
	LastError string
}

// RulesVM 是规则与规则集观测页的完整视图模型。
type RulesVM struct {
	// Query 为当前规则搜索框关键词。
	Query string
	// Total 为全量生效规则总数（与 Home.RulesCount 严格一致）。
	Total int
	// Rules 为按原序过滤后的规则列表。
	Rules []RuleItem
	// Providers 为按名称升序排列的规则集卡片清单。
	Providers []RuleProviderItem
	// UpdatingAll 表示当前正在批量更新全部可刷新规则集。
	UpdatingAll bool
	// Error 记录最近一次就绪态规则拉取失败信息；非空时界面保留旧列表并显示重试横幅。
	Error string
}

// LogEntryVM 是日志观测列表中的单条脱敏日志记录。
type LogEntryVM struct {
	// Seq 为用于 UI 列表稳定 Key 的全局序号。
	Seq uint64
	// Time 为时间戳展示文本。
	Time string
	// Level 为 debug、info、warning 或 error。
	Level string
	// Source 为 kernel 或 app。
	Source string
	// Message 为经过脱敏处理的日志正文。
	Message string
}

// LogsVM 是日志观测页的完整视图模型。
type LogsVM struct {
	// Source 为 "kernel" 或 "app"。
	Source string
	// Level 为筛选级别门槛（debug/info/warning/error）。
	Level string
	// Query 为搜索关键词。
	Query string
	// Paused 表示是否已暂停展示新日志并锁定当前滚动视图。
	Paused bool
	// Descending 表示当前是否以最新日志在前的倒序排列；正序时新日志追加到底部。
	Descending bool
	// Entries 为过滤后的可渲染日志切片。
	Entries []LogEntryVM
	// DroppedNonErr 记录缓冲满时优先淘汰的非 error 条数。
	DroppedNonErr int
	// DroppedErr 记录极端全错风暴迫不得已淘汰的最旧 error 条数。
	DroppedErr int
	// StreamConnected 标明内核日志长连接流当前是否已建立连接。
	StreamConnected bool
	// StreamError 记录内核日志流断线与重连状态提示。
	StreamError string
	// Reconnecting 标明内核日志流正在指数退避重连中。
	Reconnecting bool
}

// defaultConnectionsVM 构造采用 uistate 默认 7 列可见的初始连接视图状态。
func defaultConnectionsVM() ConnectionsVM {
	def := uistate.Default()
	cols := make([]ConnColumnVM, len(def.Connections.Columns))
	for i, c := range def.Connections.Columns {
		cols[i] = ConnColumnVM{ID: c.ID, Visible: c.Visible}
	}
	return ConnectionsVM{
		View:    ConnViewActive,
		Sort:    def.Connections.Sort,
		Columns: cols,
	}
}

// defaultLogsVM 返回默认内核 info 级别的初始日志视图模型。
func defaultLogsVM() LogsVM {
	return LogsVM{
		Source: LogSourceKernel,
		Level:  LogLevelInfo,
	}
}
