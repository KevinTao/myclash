package proto

// 状态类操作名：健康检查、版本与服务/内核状态。
const (
	// OpPing 是最轻量的健康检查。
	OpPing = "ping"
	// OpVersion 返回服务构建版本与协议版本。
	OpVersion = "version"
	// OpStatus 返回服务与内核的运行状态。
	OpStatus = "status"
)

// KnownOps 是允许的操作白名单，供服务端与测试共用。
var KnownOps = []string{
	OpPing, OpVersion, OpStatus, OpStartCore, OpStopCore, OpReplaceCore, OpSetProxy, OpClearProxy,
}

// KnownOp 报告 op 是否在允许的操作白名单内。
func KnownOp(op string) bool {
	for _, known := range KnownOps {
		if known == op {
			return true
		}
	}
	return false
}

// PingRequest 没有字段。
type PingRequest struct{}

// PingResponse 是健康检查结果。
type PingResponse struct {
	// Version 是服务构建版本。
	Version string `json:"version"`
	// Proto 是协议版本，必须等于 Version 常量。
	Proto uint16 `json:"proto"`
}

// VersionRequest 没有字段。
type VersionRequest struct{}

// VersionResponse 比 Ping 多一个安装时间。
type VersionResponse struct {
	// Version 是服务构建版本。
	Version string `json:"version"`
	// Proto 是协议版本。
	Proto uint16 `json:"proto"`
	// InstalledAt 是安装时间（RFC 3339）；未知为空。
	InstalledAt string `json:"installedAt,omitempty"`
}

// StatusRequest 没有字段。
type StatusRequest struct{}

// ServiceInfo 是服务自身的状态。
type ServiceInfo struct {
	// Running 恒为 true（能回答就说明在跑）。
	Running bool `json:"running"`
	// Version 是服务构建版本。
	Version string `json:"version"`
	// Proto 是协议版本。
	Proto uint16 `json:"proto"`
}

// CoreInfo 是服务托管的内核状态。
type CoreInfo struct {
	// Running 表示内核进程是否存在。
	Running bool `json:"running"`
	// PID 是内核进程号；未运行时为 0。
	PID int `json:"pid,omitempty"`
	// Config 是内核当前使用的配置路径。
	Config string `json:"config,omitempty"`
	// StartedAt 是内核启动时间（RFC 3339）；未知为空。
	StartedAt string `json:"startedAt,omitempty"`
}

// StatusResponse 是服务与内核状态的组合。
type StatusResponse struct {
	// Service 是服务自身状态。
	Service ServiceInfo `json:"service"`
	// Core 是内核状态。
	Core CoreInfo `json:"core"`
}
