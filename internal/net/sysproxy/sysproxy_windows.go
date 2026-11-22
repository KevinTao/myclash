package sysproxy

import (
	"context"
	"strconv"
	"strings"
)

// platformManager 返回 Windows 的实现：通过 reg.exe 修改当前用户的 Internet 设置。
func platformManager(run Runner) Manager { return &windowsManager{run: run} }

// windowsManager 用 reg.exe 读写当前用户的 Internet 代理设置。
type windowsManager struct{ run Runner }

// 注册表位置与 reg.exe 的参数。
const (
	inetSettingsKey = `HKCU\Software\Microsoft\Windows\CurrentVersion\Internet Settings`
	regExe          = "reg"
)

// Enable 实现 Manager。
func (m *windowsManager) Enable(ctx context.Context, cfg Config) error {
	if cfg.PACURL != "" {
		steps := [][]string{
			{regExe, "add", inetSettingsKey, "/v", "ProxyEnable", "/t", "REG_DWORD", "/d", "0", "/f"},
			{regExe, "add", inetSettingsKey, "/v", "AutoConfigURL", "/t", "REG_SZ", "/d", cfg.PACURL, "/f"},
		}
		for _, step := range steps {
			if out, err := m.run(ctx, step[0], step[1:]...); err != nil {
				return wrapCommandError("设置系统 PAC 代理", out, err)
			}
		}
		return nil
	}
	server := cfg.Host + ":" + portString(cfg.Port)
	steps := [][]string{
		{regExe, "add", inetSettingsKey, "/v", "ProxyEnable", "/t", "REG_DWORD", "/d", "1", "/f"},
		{regExe, "add", inetSettingsKey, "/v", "ProxyServer", "/t", "REG_SZ", "/d", server, "/f"},
	}
	if len(cfg.Bypass) > 0 {
		steps = append(steps, []string{regExe, "add", inetSettingsKey, "/v", "ProxyOverride",
			"/t", "REG_SZ", "/d", joinBypass(";", cfg.Bypass), "/f"})
	}

	for _, step := range steps {
		if out, err := m.run(ctx, step[0], step[1:]...); err != nil {
			return wrapCommandError("设置系统代理", out, err)
		}
	}
	_, _ = m.run(ctx, regExe, "delete", inetSettingsKey, "/v", "AutoConfigURL", "/f")
	return nil
}

// Disable 实现 Manager。
func (m *windowsManager) Disable(ctx context.Context) error {
	out, err := m.run(ctx, regExe, "add", inetSettingsKey, "/v", "ProxyEnable",
		"/t", "REG_DWORD", "/d", "0", "/f")
	if err != nil {
		return wrapCommandError("关闭系统代理", out, err)
	}
	_, _ = m.run(ctx, regExe, "delete", inetSettingsKey, "/v", "AutoConfigURL", "/f")
	return nil
}

// Current 实现 Manager。
func (m *windowsManager) Current(ctx context.Context) (Status, error) {
	enableOut, err := m.run(ctx, regExe, "query", inetSettingsKey, "/v", "ProxyEnable")
	if err != nil {
		return Status{}, wrapCommandError("读取系统代理", enableOut, err)
	}
	st := Status{Enabled: strings.Contains(string(enableOut), "0x1")}
	if !st.Enabled {
		if pacOut, pacErr := m.run(ctx, regExe, "query", inetSettingsKey, "/v", "AutoConfigURL"); pacErr == nil {
			if url := lastField(string(pacOut)); strings.HasPrefix(url, "http") {
				return Status{Enabled: true, PACURL: url}, nil
			}
		}
		return st, nil
	}

	serverOut, serverErr := m.run(ctx, regExe, "query", inetSettingsKey, "/v", "ProxyServer")
	if serverErr == nil {
		if host, port, ok := splitHostPort(lastField(string(serverOut))); ok {
			st.Host, st.Port = host, port
		}
	}
	return st, nil
}

// joinBypass 用分隔符拼接绕过列表。
func joinBypass(sep string, list []string) string { return strings.Join(list, sep) }

// lastField 返回一行注册表输出里的最后一个字段（即数据）。
func lastField(s string) string {
	fields := strings.Fields(strings.TrimSpace(s))
	if len(fields) == 0 {
		return ""
	}
	return fields[len(fields)-1]
}

// splitHostPort 把 host:port 拆开。
func splitHostPort(s string) (string, int, bool) {
	host, portStr, ok := strings.Cut(s, ":")
	if !ok {
		return s, 0, false
	}
	n, err := strconv.Atoi(portStr)
	if err != nil {
		return s, 0, false
	}
	return host, n, true
}
