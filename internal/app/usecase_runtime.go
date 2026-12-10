package app

import (
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/myclash/myclash/internal/config/profiles"
	"github.com/myclash/myclash/internal/core/logger"
)

// RestartKernel 停止当前运行态并按生效配置或最近配置重新启动内核。
func (a *App) RestartKernel() {
	slog.Info("请求重启代理内核")
	a.stopRuntime()

	a.mu.RLock()
	dir := a.dir
	lastCfg := append([]byte(nil), a.lastKernelCfg...)
	lastItem := a.lastKernelItem
	a.mu.RUnlock()

	if dir != "" {
		if idx, err := profiles.LoadIndex(profiles.IndexPath(dir)); err == nil {
			if _, ok := idx.CurrentItem(); ok {
				a.Restore()
				return
			}
		}
	}
	if len(lastCfg) > 0 {
		a.startKernel(lastCfg, lastItem)
		return
	}
	a.notify("warning", "没有可重启的配置", "请先导入并激活一份配置文件。", "")
}

// OpenLogDir 确保应用日志目录存在后，在系统文件管理器中打开该目录。
func (a *App) OpenLogDir() error {
	dir := a.resolvedLogDir()
	if dir == "" {
		return nil
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		slog.Error("创建日志目录失败", "dir", dir, "err", err)
		a.notify("error", "无法创建日志目录", err.Error(), "")
		return err
	}

	a.mu.RLock()
	fn := a.openPath
	a.mu.RUnlock()
	if fn == nil {
		return nil
	}
	if err := fn(dir); err != nil {
		slog.Error("打开日志目录失败", "dir", dir, "err", err)
		a.notify("error", "打开日志目录失败", err.Error(), "")
		return err
	}
	slog.Info("已打开应用日志目录", "dir", dir)
	return nil
}

// CopyText 对待复制文本执行全链路脱敏后再写入系统剪贴板。
func (a *App) CopyText(text string) error {
	safe := logger.Sanitize(text)
	a.mu.RLock()
	fn := a.writeClipboard
	a.mu.RUnlock()
	if fn == nil {
		return nil
	}
	if err := fn(safe); err != nil {
		a.notify("error", "复制失败", logger.Sanitize(err.Error()), "")
		return err
	}
	return nil
}

// resolvedLogDir 返回日志目录优先级：显式设置目录 > 数据目录/logs。
func (a *App) resolvedLogDir() string {
	a.mu.RLock()
	defer a.mu.RUnlock()
	if strings.TrimSpace(a.logDir) != "" {
		return a.logDir
	}
	if strings.TrimSpace(a.dir) != "" {
		return filepath.Join(a.dir, "logs")
	}
	return ""
}

// onKernelReady 在内核进入 Ready 阶段后启动观测能力同步（规则列表、内核日志流及激活连接轮询）。
func (a *App) onKernelReady(cli kernelClient) {
	a.refreshRulesOnReady(cli)
	a.startConnectionsIfActive(cli)
	a.startKernelLogStream(cli)
}

// stopConnectionsSampler 停止连接页 500ms 轮询协程。
func (a *App) stopConnectionsSampler() {
	a.obsMu.Lock()
	defer a.obsMu.Unlock()
	a.stopConnectionsSamplerLocked()
}

// stopConnectionsSamplerLocked cancels the sampler while obsMu is held.
func (a *App) stopConnectionsSamplerLocked() {
	if a.connsCancel != nil {
		a.connsCancel()
		a.connsCancel = nil
	}
}

// stopKernelLogStream 停止内核日志长连接流。
func (a *App) stopKernelLogStream() {
	a.obsMu.Lock()
	cancel := a.logsCancel
	a.logsCancel = nil
	a.obsMu.Unlock()
	if cancel != nil {
		cancel()
	}
}

// discardWindow 是同一配置同一字段重复提醒的最短间隔。
const discardWindow = 24 * time.Hour

// RuntimeConfig 返回当前已应用的运行配置文本；尚未生成时返回 nil。
func (a *App) RuntimeConfig() []byte {
	snap := a.Snapshot()
	if !snap.Runtime.Available {
		return nil
	}
	return []byte(snap.Runtime.Text)
}

// notifyDiscarded 提示被覆写覆盖的界面字段；同一配置同一路径一天只提醒一次。
func (a *App) notifyDiscarded(uid string, paths []string, now time.Time) {
	fresh := a.freshDiscarded(uid, paths, now)
	if len(fresh) == 0 {
		return
	}
	a.notify("warning", "运行配置覆盖了界面字段",
		"以下字段最终以界面设置为准："+strings.Join(fresh, "、")+
			"。打开「运行时配置」可核对最终结果。", "open-runtime")
}

// freshDiscarded 返回本次需要提醒的字段，并记录提醒时间。
func (a *App) freshDiscarded(uid string, paths []string, now time.Time) []string {
	if uid == "" || len(paths) == 0 {
		return nil
	}
	a.discardMu.Lock()
	defer a.discardMu.Unlock()
	if a.discardSeen == nil {
		a.discardSeen = map[string]int64{}
	}
	fresh := make([]string, 0, len(paths))
	for _, path := range paths {
		key := uid + "|" + path
		if at, ok := a.discardSeen[key]; ok && now.Sub(time.Unix(at, 0)) < discardWindow {
			continue
		}
		a.discardSeen[key] = now.Unix()
		fresh = append(fresh, path)
	}
	return fresh
}
