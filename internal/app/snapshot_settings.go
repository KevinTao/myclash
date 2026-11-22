package app

import (
	"github.com/myclash/myclash/internal/config/uistate"
	"github.com/myclash/myclash/internal/config/verge"
)

// SysproxyDetailView 描述系统代理当前生效的只读摘要（ST-30a）。
type SysproxyDetailView struct {
	// Enabled 表示系统代理或 PAC 当前是否处于开启状态。
	Enabled bool
	// Host 是当前生效的代理主机。
	Host string
	// Port 是当前生效的代理端口。
	Port int
	// PACURL 是当前生效的 PAC 地址；非 PAC 模式时为空。
	PACURL string
	// BypassSummary 是绕过列表的只读摘要文本。
	BypassSummary string
}

// SettingsView 聚合设置页 7 个分组与 12 个对话框共享的只读状态。
type SettingsView struct {
	// Config 是归一化后的完整 verge.yaml 设置快照。
	Config verge.Config
	// ActiveGroup 是当前或上次打开的设置分组 ID。
	ActiveGroup string
	// LastPage 是上次访问的主路由（供启动页「记住上次」恢复）。
	LastPage string
	// AutoLaunch 反映系统登录项当前的真实开启状态。
	AutoLaunch bool
	// EffectiveHost 是内核与代理当前实际生效的主机。
	EffectiveHost string
	// EffectivePort 是内核当前实际生效的混合端口。
	EffectivePort int
	// PACRunning 表示内置本地 PAC HTTP 服务是否已启动。
	PACRunning bool
	// PACURL 是内置 PAC 服务的本机访问地址。
	PACURL string
	// SysproxyDetail 是系统代理只读生效状态摘要。
	SysproxyDetail SysproxyDetailView
	// DNSEnabled 表示当前配置是否启用独立 DNS 覆写。
	DNSEnabled bool
	// GeoUpdating 表示是否正在更新 Geo 数据。
	GeoUpdating bool
	// GeoLastError 是最近一次 Geo 更新失败原因。
	GeoLastError string
	// HotkeyErrors 记录各热键动作最近一次注册失败原因。
	HotkeyErrors map[string]string
	// AppVersion 是应用版本号。
	AppVersion string
	// CoreVersion 是内核版本号。
	CoreVersion string
}

// defaultSettingsView 返回首次启动时的默认设置视图。
func defaultSettingsView() SettingsView {
	cfg := verge.Default()
	return SettingsView{
		Config:        cfg,
		ActiveGroup:   uistate.DefaultSettingsGroup,
		EffectiveHost: cfg.ProxyHost,
		EffectivePort: cfg.MixedPort,
	}
}
