package app

import (
	"context"
	"errors"
	"strings"
	"unicode"

	"github.com/myclash/myclash/internal/config/verge"
	"github.com/myclash/myclash/internal/errs"
	"github.com/myclash/myclash/internal/net/pac"
	"github.com/myclash/myclash/internal/net/sysproxy"
)

// SysproxyDetailInput 是系统代理细节与 PAC 对话框提交的保存参数（ST-30）。
type SysproxyDetailInput struct {
	// ProxyHost 是代理主机，空回落 127.0.0.1。
	ProxyHost string
	// Bypass 是多行或逗号/分号分隔的绕过列表文本。
	Bypass string
	// EnablePAC 控制是否启用 PAC 自动配置模式。
	EnablePAC bool
	// PACContent 是自定义 PAC 脚本内容。
	PACContent string
}

// StartPACServer 启动本机 127.0.0.1 PAC HTTP 服务并同步当前配置（ST-31）。
func (a *App) StartPACServer() error {
	a.mu.Lock()
	srv := a.pacServer
	if srv == nil {
		srv = pac.New()
		a.pacServer = srv
	}
	port := a.proxyPort
	a.mu.Unlock()

	if err := srv.Start(0); err != nil {
		return err
	}
	cfg := a.Snapshot().Settings.Config
	if port <= 0 {
		port = cfg.MixedPort
	}
	srv.Update(cfg.EnableSystemProxyPAC, cfg.PACContent, port)
	url := srv.URL()
	a.publish(func(s *Snapshot) {
		s.Settings.PACRunning = url != ""
		s.Settings.PACURL = url
	})
	return nil
}

// StopPACServer 关闭本地 PAC HTTP 服务并清空快照地址。
func (a *App) StopPACServer(ctx context.Context) error {
	a.mu.Lock()
	srv := a.pacServer
	a.pacServer = nil
	a.mu.Unlock()
	a.publish(func(s *Snapshot) {
		s.Settings.PACRunning = false
		s.Settings.PACURL = ""
	})
	if srv == nil {
		return nil
	}
	return srv.Close(ctx)
}

// SyncPACPort 在混合端口变更或回退时实时更新本地 PAC 服务端口。
func (a *App) SyncPACPort(port int) {
	if port <= 0 {
		return
	}
	a.mu.RLock()
	srv := a.pacServer
	a.mu.RUnlock()
	if srv != nil {
		srv.SetMixedPort(port)
	}
	a.publish(func(s *Snapshot) {
		s.Settings.EffectivePort = port
	})
}

// PACHandler 返回内置 PAC 服务的 HTTP 处理器（供无端口测试使用）。
func (a *App) PACHandler() *pac.Server {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.pacServer == nil {
		a.pacServer = pac.New()
	}
	return a.pacServer
}

// ParseBypassList 把逗号、分号或换行分隔的绕过文本解析并校验为条目切片。
func ParseBypassList(raw string) ([]string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return sysproxy.DefaultBypass(), nil
	}
	parts := strings.FieldsFunc(trimmed, func(r rune) bool {
		return r == ',' || r == ';' || r == '\n' || r == '\r'
	})
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		item := strings.TrimSpace(p)
		if item == "" {
			continue
		}
		if err := validateBypassEntry(item); err != nil {
			return nil, err
		}
		out = append(out, item)
	}
	if len(out) == 0 {
		return sysproxy.DefaultBypass(), nil
	}
	return out, nil
}

// validateBypassEntry 拒绝含空白或控制字符的非法绕过项。
func validateBypassEntry(item string) error {
	for _, r := range item {
		if unicode.IsSpace(r) || unicode.IsControl(r) {
			return errs.Wrap(errs.KindInvalidConfig, "校验绕过列表",
				errors.New("绕过项不能包含空白或控制字符: "+item))
		}
	}
	return nil
}

// SaveSysproxyDetail 校验并保存代理主机、绕过列表与 PAC 设置，并在需要时重新应用系统代理。
func (a *App) SaveSysproxyDetail(in SysproxyDetailInput) error {
	host := strings.TrimSpace(in.ProxyHost)
	if host == "" {
		host = verge.DefaultProxyHost
	}
	if err := validateBypassEntry(host); err != nil {
		return errs.Wrap(errs.KindInvalidConfig, "校验代理主机", errors.New("代理主机格式非法"))
	}
	if _, err := ParseBypassList(in.Bypass); err != nil {
		return err
	}
	script := in.PACContent
	if in.EnablePAC && strings.TrimSpace(script) == "" {
		return errs.Wrap(errs.KindInvalidConfig, "校验 PAC 脚本", errors.New("启用 PAC 时脚本不能为空"))
	}
	if strings.TrimSpace(script) == "" {
		script = verge.DefaultPACContent
	}

	if err := a.UpdateSettings(func(cfg *verge.Config) error {
		cfg.ProxyHost = host
		cfg.SystemProxyBypass = strings.TrimSpace(in.Bypass)
		cfg.EnableSystemProxyPAC = in.EnablePAC
		cfg.PACContent = script
		return nil
	}); err != nil {
		return err
	}

	a.mu.Lock()
	a.proxyHost = host
	port := a.proxyPort
	srv := a.pacServer
	a.mu.Unlock()
	if port <= 0 {
		port = a.Snapshot().Settings.EffectivePort
	}
	if srv != nil {
		srv.Update(in.EnablePAC, script, port)
	}
	if a.proxyDesired.Load() {
		a.ApplySysproxy(true)
	}
	return nil
}

// effectiveBypassList 读取当前生效的绕过列表（非法或空回落默认值）。
func (a *App) effectiveBypassList() []string {
	raw := a.Snapshot().Settings.Config.SystemProxyBypass
	list, err := ParseBypassList(raw)
	if err != nil || len(list) == 0 {
		return sysproxy.DefaultBypass()
	}
	return list
}

// effectivePACURL 在启用 PAC 且本地 PAC 服务就绪时返回 PAC URL。
func (a *App) effectivePACURL() string {
	if !a.Snapshot().Settings.Config.EnableSystemProxyPAC {
		return ""
	}
	a.mu.RLock()
	srv := a.pacServer
	a.mu.RUnlock()
	if srv == nil {
		return ""
	}
	return srv.URL()
}
