package proto

// OpStartCore 是「以服务模式启动内核」的操作名。
const OpStartCore = "startCore"

// StartCoreRequest 请求提权服务拉起内核进程。
type StartCoreRequest struct {
	// AppPath 是应用二进制路径；必须与安装记录的 app_path 完全一致。
	AppPath string `json:"appPath"`
	// ConfigPath 是运行配置路径，必须位于数据目录之下。
	ConfigPath string `json:"configPath"`
	// SocketPath 是内核 REST 的 unix socket 路径。
	SocketPath string `json:"socketPath"`
	// LogPath 是内核日志路径。
	LogPath string `json:"logPath"`
	// Secret 是内核 REST 的访问令牌，只经内存传递。
	Secret string `json:"secret"`
	// Mode 是启动模式；空或 service。
	Mode string `json:"mode"`
}

// Validate 校验请求字段的基本合法性（不含安装目录白名单，那由服务端做）。
func (r StartCoreRequest) Validate() error {
	if err := ValidatePath("appPath", r.AppPath); err != nil {
		return err
	}
	if err := ValidatePath("configPath", r.ConfigPath); err != nil {
		return err
	}
	if err := ValidatePath("socketPath", r.SocketPath); err != nil {
		return err
	}
	if err := ValidatePath("logPath", r.LogPath); err != nil {
		return err
	}
	if err := ValidateSecret(r.Secret); err != nil {
		return err
	}
	return ValidateMode(r.Mode)
}

// StartCoreResponse 返回内核进程信息。
type StartCoreResponse struct {
	// PID 是内核进程号；复用已有内核时为原 PID。
	PID int `json:"pid"`
	// Version 是服务构建版本。
	Version string `json:"version"`
}
