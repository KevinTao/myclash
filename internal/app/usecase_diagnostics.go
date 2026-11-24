package app

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/myclash/myclash/internal/config/verge"
	"github.com/myclash/myclash/internal/core/logger"
	"github.com/myclash/myclash/internal/errs"
)

// FormatProxyEnv 生成指定 shell 语法的终端代理环境变量导出命令（ST-27）。
func FormatProxyEnv(shellType, host string, port int) string {
	if strings.TrimSpace(host) == "" {
		host = verge.DefaultProxyHost
	}
	if port <= 0 {
		port = verge.DefaultMixedPort
	}
	httpURL := fmt.Sprintf("http://%s:%d", host, port)
	socksURL := fmt.Sprintf("socks5://%s:%d", host, port)

	switch strings.ToLower(strings.TrimSpace(shellType)) {
	case verge.EnvCmd:
		return fmt.Sprintf("set http_proxy=%s && set https_proxy=%s && set all_proxy=%s",
			httpURL, httpURL, socksURL)
	case verge.EnvPowerShell:
		return fmt.Sprintf(
			`$env:HTTP_PROXY="%s"; $env:HTTPS_PROXY="%s"; $env:ALL_PROXY="%s"`,
			httpURL, httpURL, socksURL,
		)
	case verge.EnvNushell:
		return fmt.Sprintf(
			`$env.http_proxy = "%s"; $env.https_proxy = "%s"; $env.all_proxy = "%s"`,
			httpURL, httpURL, socksURL,
		)
	case verge.EnvFish:
		return fmt.Sprintf(
			"set -gx http_proxy %s; set -gx https_proxy %s; set -gx all_proxy %s",
			httpURL, httpURL, socksURL,
		)
	default:
		return fmt.Sprintf("export https_proxy=%s http_proxy=%s all_proxy=%s",
			httpURL, httpURL, socksURL)
	}
}

// SetEnvType 保存复制代理环境变量的默认 shell 类型（ST-27）。
func (a *App) SetEnvType(shellType string) error {
	return a.UpdateSettings(func(cfg *verge.Config) error {
		cfg.EnvType = strings.TrimSpace(shellType)
		return nil
	})
}

// CopyProxyEnv 按当前生效混合端口格式化代理环境变量并写入剪贴板（ST-27）。
func (a *App) CopyProxyEnv(shellType string) (string, error) {
	cfg := a.loadCurrentVerge()
	if strings.TrimSpace(shellType) == "" {
		shellType = cfg.EnvType
	}
	host, port := a.effectiveProxyEndpoint(cfg)
	cmd := FormatProxyEnv(shellType, host, port)
	if err := a.copyText(cmd, "复制代理环境变量"); err != nil {
		return "", err
	}
	return cmd, nil
}

// BuildDiagnostics 生成全量脱敏的系统与运行态诊断摘要（ST-36）。
func (a *App) BuildDiagnostics() string {
	snap := a.Snapshot()
	cfg := a.loadCurrentVerge()
	host, port := a.effectiveProxyEndpoint(cfg)

	var b strings.Builder
	fmt.Fprintf(&b, "MyClash Diagnostics\n")
	fmt.Fprintf(&b, "App Version: %s\n", fallbackString(snap.Settings.AppVersion, "dev"))
	fmt.Fprintf(&b, "Core Version: %s\n", fallbackString(snap.Settings.CoreVersion, "mihomo"))
	fmt.Fprintf(&b, "Platform: %s/%s (%s)\n", runtime.GOOS, runtime.GOARCH, runtime.Version())
	fmt.Fprintf(&b, "Runtime Mode: pref=%s actual=%s phase=%s\n",
		snap.System.Mode.Preference, snap.System.Mode.Actual, snap.Run.Phase)
	fmt.Fprintf(&b, "Proxy Endpoint: %s:%d (sysproxy=%t pac=%t tun=%t)\n",
		host, port, snap.Sysproxy.Enabled, cfg.EnableSystemProxyPAC, snap.System.Tun.Active)
	fmt.Fprintf(&b, "Profiles: %d\n", len(snap.Profiles.Rows))
	a.appendRecentErrorLogs(&b, 5)
	return logger.Sanitize(b.String())
}

// CopyDiagnostics 生成脱敏诊断摘要并写入系统剪贴板（ST-36）。
func (a *App) CopyDiagnostics() (string, error) {
	text := a.BuildDiagnostics()
	if err := a.copyText(text, "复制诊断信息"); err != nil {
		return "", err
	}
	return text, nil
}

// CopyAppVersion 复制当前应用版本号到系统剪贴板（ST-37）。
func (a *App) CopyAppVersion() error {
	ver := fallbackString(a.Snapshot().Settings.AppVersion, "dev")
	return a.copyText(ver, "复制版本号")
}

// OpenConfigDir 在系统文件管理器中打开应用配置数据目录（ST-36）。
func (a *App) OpenConfigDir() error {
	return a.openDirectory(a.DataDir(), "打开配置目录")
}

// OpenCoreDir 在系统文件管理器中打开内核运行目录（ST-36）。
func (a *App) OpenCoreDir() error {
	dir := a.DataDir()
	if dir == "" {
		return errs.Wrap(errs.KindInvalidConfig, "打开内核目录", errors.New("数据目录未初始化"))
	}
	coreDir := filepath.Join(dir, "core")
	if _, err := os.Stat(coreDir); err != nil {
		coreDir = dir
	}
	return a.openDirectory(coreDir, "打开内核目录")
}

// OpenLogsDir 在系统文件管理器中打开应用日志目录（ST-36）。
func (a *App) OpenLogsDir() error {
	a.mu.RLock()
	dir := a.logDir
	a.mu.RUnlock()
	if strings.TrimSpace(dir) == "" && a.DataDir() != "" {
		dir = filepath.Join(a.DataDir(), "logs")
	}
	return a.openDirectory(dir, "打开日志目录")
}

// OpenExternalURL 在系统默认浏览器中打开安全的 http/https 外链（ST-37）。
func (a *App) OpenExternalURL(raw string) error {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return errs.Wrap(errs.KindInvalidConfig, "打开外部链接", errors.New("仅允许 http/https 链接"))
	}
	a.mu.RLock()
	open := a.openExternal
	a.mu.RUnlock()
	if open == nil {
		return errs.Wrap(errs.KindUnsupported, "打开外部链接", errors.New("未注册浏览器打开能力"))
	}
	return open(u.String())
}

// SetRelaunch 注入应用级重启回调（生产为 mygo.App.Relaunch，测试为替身）。
func (a *App) SetRelaunch(fn func()) {
	a.mu.Lock()
	a.relaunch = fn
	a.mu.Unlock()
}

// RelaunchApp 触发桌面应用整进程重启，与 RestartKernel（仅重启内核）区分（ST-37）。
func (a *App) RelaunchApp() error {
	a.mu.RLock()
	fn := a.relaunch
	a.mu.RUnlock()
	if fn == nil {
		return errs.Wrap(errs.KindUnsupported, "重启应用", errors.New("当前环境不支持重启应用"))
	}
	fn()
	return nil
}

// effectiveProxyEndpoint 返回当前生效的代理主机与端口。
func (a *App) effectiveProxyEndpoint(cfg verge.Config) (string, int) {
	a.mu.RLock()
	host, port := a.proxyHost, a.proxyPort
	mixed := a.mixedPort
	a.mu.RUnlock()
	if strings.TrimSpace(host) == "" {
		host = cfg.ProxyHost
	}
	if strings.TrimSpace(host) == "" {
		host = verge.DefaultProxyHost
	}
	if port <= 0 {
		port = mixed
	}
	if port <= 0 {
		port = cfg.MixedPort
	}
	if port <= 0 {
		port = verge.DefaultMixedPort
	}
	return host, port
}

// appendRecentErrorLogs 从应用日志内存环中提取最近 limit 条错误日志附加到诊断摘要。
func (a *App) appendRecentErrorLogs(b *strings.Builder, limit int) {
	a.mu.RLock()
	lg := a.appLogger
	a.mu.RUnlock()
	if lg == nil || limit <= 0 {
		return
	}
	entries, _, _ := lg.SnapshotEntries()
	var errsList []string
	for i := len(entries) - 1; i >= 0 && len(errsList) < limit; i-- {
		if entries[i].Level == logger.LevelError {
			errsList = append(errsList, entries[i].Time+" "+entries[i].Message)
		}
	}
	if len(errsList) == 0 {
		return
	}
	b.WriteString("Recent Errors:\n")
	for i := len(errsList) - 1; i >= 0; i-- {
		b.WriteString("  - ")
		b.WriteString(errsList[i])
		b.WriteByte('\n')
	}
}

// copyText 通过已注入的剪贴板钩子写入文本。
func (a *App) copyText(text, op string) error {
	a.mu.RLock()
	fn := a.writeClipboard
	a.mu.RUnlock()
	if fn == nil {
		return errs.Wrap(errs.KindUnsupported, op, errors.New("未注册剪贴板能力"))
	}
	if err := fn(text); err != nil {
		return errs.Wrap(errs.KindUnknown, op, err)
	}
	return nil
}

// openDirectory 通过已注入的文件管理器钩子打开指定目录。
func (a *App) openDirectory(dir, op string) error {
	if strings.TrimSpace(dir) == "" {
		return errs.Wrap(errs.KindInvalidConfig, op, errors.New("目标目录为空"))
	}
	a.mu.RLock()
	fn := a.openPath
	a.mu.RUnlock()
	if fn == nil {
		return errs.Wrap(errs.KindUnsupported, op, errors.New("未注册文件管理器能力"))
	}
	if err := fn(dir); err != nil {
		return errs.Wrap(errs.KindUnknown, op, err)
	}
	return nil
}

// fallbackString 在 s 去除空白后为空时返回 fallback。
func fallbackString(s, fallback string) string {
	if strings.TrimSpace(s) == "" {
		return fallback
	}
	return s
}
