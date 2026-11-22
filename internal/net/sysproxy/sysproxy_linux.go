package sysproxy

import (
	"context"
	"strconv"
	"strings"

	"github.com/myclash/myclash/internal/errs"
)

// platformManager 返回 Linux 的实现：通过 gsettings 修改 GNOME 的代理设置。
func platformManager(run Runner) Manager { return &linuxManager{run: run} }

// linuxManager 用 gsettings 读写 GNOME 的系统代理。
type linuxManager struct{ run Runner }

// 代理设置所在的 schema 与键。
const (
	gnomeProxy      = "org.gnome.system.proxy"
	gnomeHTTP       = "org.gnome.system.proxy.http"
	gnomeHTTPS      = "org.gnome.system.proxy.https"
	gnomeSocks      = "org.gnome.system.proxy.socks"
	modeManual      = "manual"
	modeAuto        = "auto"
	modeNone        = "none"
	gsettingsSet    = "set"
	gsettingsGet    = "get"
	gsettingsScheme = "gsettings"
)

// Enable 实现 Manager。
func (m *linuxManager) Enable(ctx context.Context, cfg Config) error {
	if cfg.PACURL != "" {
		steps := [][]string{
			{gsettingsScheme, gsettingsSet, gnomeProxy, "mode", modeAuto},
			{gsettingsScheme, gsettingsSet, gnomeProxy, "autoconfig-url", cfg.PACURL},
		}
		for _, step := range steps {
			if out, err := m.run(ctx, step[0], step[1:]...); err != nil {
				return wrapCommandError("设置系统 PAC 代理", out, err)
			}
		}
		return nil
	}
	steps := [][]string{
		{gsettingsScheme, gsettingsSet, gnomeProxy, "mode", modeManual},
		{gsettingsScheme, gsettingsSet, gnomeHTTP, "host", cfg.Host},
		{gsettingsScheme, gsettingsSet, gnomeHTTP, "port", portString(cfg.Port)},
		{gsettingsScheme, gsettingsSet, gnomeHTTPS, "host", cfg.Host},
		{gsettingsScheme, gsettingsSet, gnomeHTTPS, "port", portString(cfg.Port)},
		{gsettingsScheme, gsettingsSet, gnomeSocks, "host", cfg.Host},
		{gsettingsScheme, gsettingsSet, gnomeSocks, "port", portString(cfg.Port)},
	}
	if len(cfg.Bypass) > 0 {
		quoted := make([]string, 0, len(cfg.Bypass))
		for _, host := range cfg.Bypass {
			quoted = append(quoted, "'"+host+"'")
		}
		steps = append(steps, []string{gsettingsScheme, gsettingsSet, gnomeProxy, "ignore-hosts",
			"[" + strings.Join(quoted, ", ") + "]"})
	}

	for _, step := range steps {
		if out, err := m.run(ctx, step[0], step[1:]...); err != nil {
			return wrapCommandError("设置系统代理", out, err)
		}
	}
	return nil
}

// Disable 实现 Manager。
func (m *linuxManager) Disable(ctx context.Context) error {
	out, err := m.run(ctx, gsettingsScheme, gsettingsSet, gnomeProxy, "mode", modeNone)
	if err != nil {
		return wrapCommandError("关闭系统代理", out, err)
	}
	return nil
}

// Current 实现 Manager：读取 GNOME 的代理模式与地址。
func (m *linuxManager) Current(ctx context.Context) (Status, error) {
	modeOut, err := m.run(ctx, gsettingsScheme, gsettingsGet, gnomeProxy, "mode")
	if err != nil {
		return Status{}, wrapCommandError("读取系统代理", modeOut, err)
	}
	st := Status{Enabled: strings.Contains(string(modeOut), modeManual)}
	if !st.Enabled {
		if strings.Contains(string(modeOut), modeAuto) {
			if urlOut, urlErr := m.run(ctx, gsettingsScheme, gsettingsGet, gnomeProxy, "autoconfig-url"); urlErr == nil {
				if url := strings.Trim(strings.TrimSpace(string(urlOut)), "'"); url != "" {
					return Status{Enabled: true, PACURL: url}, nil
				}
			}
		}
		return st, nil
	}

	hostOut, hostErr := m.run(ctx, gsettingsScheme, gsettingsGet, gnomeHTTP, "host")
	if hostErr == nil {
		st.Host = strings.Trim(strings.TrimSpace(string(hostOut)), "'")
	}
	portOut, portErr := m.run(ctx, gsettingsScheme, gsettingsGet, gnomeHTTP, "port")
	if portErr == nil {
		if n, convErr := strconv.Atoi(strings.TrimSpace(string(portOut))); convErr == nil {
			st.Port = n
		}
	}
	return st, nil
}

// 保证在未使用 gsettings 的错误路径上也返回带类别的错误。
var _ = errs.KindUnsupported
