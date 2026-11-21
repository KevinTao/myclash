package proto

// 停止与热加载内核的操作名。
const (
	// OpStopCore 停止内核进程。
	OpStopCore = "stopCore"
	// OpReplaceCore 让已在运行的内核重新加载配置。
	OpReplaceCore = "replaceCore"
)

// StopCoreRequest 没有字段：服务端按自身状态停止内核。
type StopCoreRequest struct{}

// StopCoreResponse 报告是否确实停止了一个内核。
type StopCoreResponse struct {
	// Stopped 为 true 表示本次调用停止了内核；无内核在跑时为 false 且仍算成功。
	Stopped bool `json:"stopped"`
}

// ReplaceCoreRequest 让内核重新读取指定配置。
type ReplaceCoreRequest struct {
	// ConfigPath 是新的运行配置路径，白名单规则与 startCore 相同。
	ConfigPath string `json:"configPath"`
}

// Validate 校验配置路径的基本合法性。
func (r ReplaceCoreRequest) Validate() error {
	return ValidatePath("configPath", r.ConfigPath)
}

// ReplaceCoreResponse 报告热加载是否完成。
type ReplaceCoreResponse struct {
	// Reloaded 为 true 表示内核已确认加载新配置。
	Reloaded bool `json:"reloaded"`
}
