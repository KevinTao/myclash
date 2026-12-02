package sysproxy

import (
	"bufio"
	"context"
	"log/slog"
	"net"
	"strconv"
	"strings"

	"github.com/myclash/myclash/internal/errs"
)

// platformManager 返回 macOS 的实现：通过 networksetup 修改每个网络服务。
func platformManager(run Runner) Manager { return &darwinManager{run: run} }

// darwinManager 用 networksetup 读写 macOS 的系统代理。
type darwinManager struct{ run Runner }

// Enable 实现 Manager。
func (m *darwinManager) Enable(ctx context.Context, cfg Config) error {
	services, err := m.services(ctx)
	if err != nil {
		return err
	}
	if len(services) == 0 {
		return errs.Wrap(errs.KindUnsupported, "设置系统代理", errNoService)
	}

	var ok int
	var firstErr error
	// 逐个服务设置；某个服务失败不影响其余服务，全部失败才算失败。
	for _, svc := range services {
		if svcErr := m.applyService(ctx, svc, cfg); svcErr != nil {
			slog.Warn("设置系统代理失败", "service", svc, "err", svcErr)
			if firstErr == nil {
				firstErr = svcErr
			}
			continue
		}
		ok++
	}

	slog.Info("系统代理设置完成", "ok", ok, "total", len(services))
	if ok == 0 && firstErr != nil {
		return firstErr
	}
	return nil
}

// applyService 为一个网络服务设置 HTTP/HTTPS 或 PAC 代理与绕过列表。
func (m *darwinManager) applyService(ctx context.Context, svc string, cfg Config) error {
	if cfg.PACURL != "" {
		for _, cmd := range [][]string{
			{"-setwebproxystate", svc, "off"},
			{"-setsecurewebproxystate", svc, "off"},
			{"-setautoproxyurl", svc, cfg.PACURL},
			{"-setautoproxystate", svc, "on"},
		} {
			if out, err := m.run(ctx, "networksetup", cmd...); err != nil {
				return wrapCommandError("设置系统 PAC 代理", out, err)
			}
		}
		return nil
	}
	port := portString(cfg.Port)
	for _, cmd := range [][]string{
		{"-setautoproxystate", svc, "off"},
		{"-setwebproxy", svc, cfg.Host, port},
		{"-setsecurewebproxy", svc, cfg.Host, port},
	} {
		if out, err := m.run(ctx, "networksetup", cmd...); err != nil {
			return wrapCommandError("设置系统代理", out, err)
		}
	}
	if len(cfg.Bypass) == 0 {
		return nil
	}
	args := append([]string{"-setproxybypassdomains", svc}, cfg.Bypass...)
	if out, err := m.run(ctx, "networksetup", args...); err != nil {
		return wrapCommandError("设置代理绕过列表", out, err)
	}
	return nil
}

// Disable 实现 Manager。
func (m *darwinManager) Disable(ctx context.Context) error {
	services, err := m.services(ctx)
	if err != nil {
		return err
	}
	var firstErr error
	for _, svc := range services {
		for _, cmd := range [][]string{
			{"-setwebproxystate", svc, "off"},
			{"-setsecurewebproxystate", svc, "off"},
			{"-setautoproxystate", svc, "off"},
		} {
			if out, runErr := m.run(ctx, "networksetup", cmd...); runErr != nil {
				slog.Warn("关闭系统代理失败", "service", svc, "err", runErr)
				if firstErr == nil {
					firstErr = wrapCommandError("关闭系统代理", out, runErr)
				}
			}
		}
	}
	return firstErr
}

// Current 实现 Manager：读取第一个启用代理或 PAC 的网络服务。
func (m *darwinManager) Current(ctx context.Context) (Status, error) {
	services, err := m.services(ctx)
	if err != nil {
		return Status{}, err
	}
	for _, svc := range services {
		out, runErr := m.run(ctx, "networksetup", "-getwebproxy", svc)
		if runErr != nil {
			return Status{}, wrapCommandError("读取系统代理", out, runErr)
		}
		st := parseDarwinProxy(string(out))
		if st.Enabled {
			bypass, bypassErr := m.run(ctx, "networksetup", "-getproxybypassdomains", svc)
			if bypassErr == nil {
				st.Bypass = parseLines(string(bypass))
			}
			return st, nil
		}
		if pacOut, pacErr := m.run(ctx, "networksetup", "-getautoproxyurl", svc); pacErr == nil {
			if pacURL, ok := parseDarwinPAC(string(pacOut)); ok {
				return Status{Enabled: true, PACURL: pacURL}, nil
			}
		}
	}
	return Status{}, nil
}

// services 列出可配置的网络服务，跳过被禁用的（以 * 开头）。
func (m *darwinManager) services(ctx context.Context) ([]string, error) {
	out, err := m.run(ctx, "networksetup", "-listallnetworkservices")
	if err != nil {
		return nil, wrapCommandError("列出网络服务", out, err)
	}
	var list []string
	sc := bufio.NewScanner(strings.NewReader(string(out)))
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "An asterisk") || strings.HasPrefix(line, "*") {
			continue
		}
		list = append(list, line)
	}
	return list, nil
}

// parseDarwinProxy 解析 `networksetup -getwebproxy` 的输出。
func parseDarwinProxy(out string) Status {
	var st Status
	for _, line := range strings.Split(out, "\n") {
		key, val, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		key, val = strings.TrimSpace(key), strings.TrimSpace(val)
		switch key {
		case "Enabled":
			st.Enabled = strings.EqualFold(val, "yes")
		case "Server":
			st.Host = val
		case "Port":
			if n, err := strconv.Atoi(val); err == nil {
				st.Port = n
			}
		}
	}
	if st.Host == "" {
		st.Host = net.IPv4zero.String()
	}
	return st
}

// parseDarwinPAC 解析 `networksetup -getautoproxyurl` 输出。
func parseDarwinPAC(out string) (string, bool) {
	var url string
	var enabled bool
	for _, line := range strings.Split(out, "\n") {
		key, val, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		key, val = strings.TrimSpace(key), strings.TrimSpace(val)
		switch key {
		case "Enabled":
			enabled = strings.EqualFold(val, "yes")
		case "URL":
			url = val
		}
	}
	return url, enabled && url != "" && !strings.EqualFold(url, "(null)")
}

// parseLines 把多行输出切成非空行。
func parseLines(s string) []string {
	var out []string
	for _, line := range strings.Split(s, "\n") {
		if line = strings.TrimSpace(line); line != "" {
			out = append(out, line)
		}
	}
	return out
}

// errNoService 表示系统里没有可配置的网络服务。
var errNoService = errStr("没有可配置的网络服务")

// errStr 是最小的 error 实现。
type errStr string

// Error 实现 error 接口。
func (e errStr) Error() string { return string(e) }
