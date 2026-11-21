package proto

// 系统代理写入与清除的操作名。
const (
	// OpSetProxy 以管理员权限写入系统代理。
	OpSetProxy = "setProxy"
	// OpClearProxy 以管理员权限关闭系统代理。
	OpClearProxy = "clearProxy"
)

// SetProxyRequest 请求以 root/SYSTEM 写入系统代理。
type SetProxyRequest struct {
	// Host 是代理主机，通常是 127.0.0.1。
	Host string `json:"host"`
	// Port 是代理端口。
	Port int `json:"port"`
	// Bypass 是直连旁路列表。
	Bypass []string `json:"bypass"`
	// PAC 是自动配置脚本地址；非空时优先于 Host/Port。本切片只透传。
	PAC string `json:"pac"`
}

// Validate 校验主机、端口与旁路列表。
func (r SetProxyRequest) Validate() error {
	if r.PAC != "" {
		if len(r.PAC) > MaxPathLen {
			return newProtocolError(CodeInvalidRequest, "pac 地址过长")
		}
		return ValidateBypass(r.Bypass)
	}
	if r.Host == "" {
		return newProtocolError(CodeInvalidRequest, "host 不能为空")
	}
	if len(r.Host) > MaxBypassLen {
		return newProtocolError(CodeInvalidRequest, "host 过长")
	}
	if r.Port <= 0 || r.Port > 65535 {
		return newProtocolError(CodeInvalidRequest, "port 超出范围")
	}
	return ValidateBypass(r.Bypass)
}

// SetProxyResponse 报告写入结果。
type SetProxyResponse struct {
	// Applied 为 true 表示系统代理已按请求写入。
	Applied bool `json:"applied"`
}

// ClearProxyRequest 没有字段：关闭本应用写入的系统代理。
type ClearProxyRequest struct{}

// ClearProxyResponse 报告清除结果。
type ClearProxyResponse struct {
	// Cleared 为 true 表示系统代理已关闭。
	Cleared bool `json:"cleared"`
}
