package app

import (
	"errors"
	"os"
	"os/exec"
	"strings"

	"github.com/myclash/myclash/internal/config/uistate"
	"github.com/myclash/myclash/internal/config/verge"
	"github.com/myclash/myclash/internal/core/logger"
	"github.com/myclash/myclash/internal/errs"
)

// StartPageLast 表示启动页使用「记住上次退出页面」（ST-25）。
const StartPageLast = "last"

// MiscSettingsInput 封装杂项设置弹窗提交的完整字段（ST-29 / ST-29a）。
type MiscSettingsInput struct {
	// AppLogLevel 是应用日志级别（debug/info/warning/error）。
	AppLogLevel string
	// AppLogMaxSizeMB 是单份应用日志轮转阈值（MiB）。
	AppLogMaxSizeMB int
	// AppLogMaxFiles 是应用日志保留份数。
	AppLogMaxFiles int
	// AutoLogCleanDays 是历史日志自动清理天数（0 表示永不清理）。
	AutoLogCleanDays int
	// AutoCloseConnection 控制切换节点或模式时是否自动关闭活动连接。
	AutoCloseConnection bool
	// AutoCheckUpdate 控制是否自动检查应用更新。
	AutoCheckUpdate bool
	// ProxyLayoutColumn 是代理页卡片列数（0 表示自动，1–4 为固定列数）。
	ProxyLayoutColumn int
	// DefaultLatencyTest 是默认测速 URL。
	DefaultLatencyTest string
	// DefaultLatencyTimeout 是默认测速超时（毫秒）。
	DefaultLatencyTimeout int
	// EnableAutoDelayDetection 控制是否启用定时自动测速。
	EnableAutoDelayDetection bool
	// AutoDelayDetectionInterval 是自动测速间隔（分钟）。
	AutoDelayDetectionInterval int
	// EnableBuiltinEnhanced 控制是否启用内置配置增强（ST-29a）。
	EnableBuiltinEnhanced bool
}

// SetTrayClick 更新托盘左键点击行为并持久化（ST-24）。
func (a *App) SetTrayClick(action string) error {
	return a.UpdateSettings(func(cfg *verge.Config) error {
		cfg.TrayClick = strings.TrimSpace(action)
		return nil
	})
}

// SetStartPage 更新启动页路由偏好并持久化（ST-25）。
func (a *App) SetStartPage(page string) error {
	page = strings.TrimSpace(page)
	if !validStartPage(page) {
		return errs.Wrap(errs.KindInvalidConfig, "保存启动页", errors.New("未知启动页路由"))
	}
	return a.UpdateSettings(func(cfg *verge.Config) error {
		cfg.StartPage = page
		return nil
	})
}

// ResolveStartPage 计算本次启动应进入的主路由（ST-25）。
func (a *App) ResolveStartPage() string {
	cfg := a.loadCurrentVerge()
	pref := cfg.StartPage
	if pref == StartPageLast {
		last := a.Snapshot().Settings.LastPage
		if dir := a.DataDir(); dir != "" {
			if st, err := uistate.Load(uistate.Path(dir)); err == nil {
				last = st.Settings.LastPage
			}
		}
		if validConcreteRoute(last) {
			return last
		}
		return verge.DefaultStartPage
	}
	if validConcreteRoute(pref) {
		return pref
	}
	return verge.DefaultStartPage
}

// SetStartupScript 保存启动脚本路径（ST-26）；留空表示清除。
func (a *App) SetStartupScript(path string) error {
	return a.UpdateSettings(func(cfg *verge.Config) error {
		cfg.StartupScript = strings.TrimSpace(path)
		return nil
	})
}

// SetScriptRunner 注入启动脚本执行器，供单元测试替换默认 os/exec。
func (a *App) SetScriptRunner(fn func(string) error) {
	a.mu.Lock()
	a.runScript = fn
	a.mu.Unlock()
}

// RunStartupScript 异步执行已配置的启动脚本；失败仅写脱敏日志，不阻塞启动（ST-26）。
func (a *App) RunStartupScript() {
	script := strings.TrimSpace(a.loadCurrentVerge().StartupScript)
	if script == "" {
		return
	}
	a.mu.RLock()
	runner := a.runScript
	a.mu.RUnlock()
	if runner == nil {
		runner = defaultRunStartupScript
	}
	go func() {
		if err := runner(script); err != nil {
			logWarn("执行启动脚本失败", err)
		}
	}()
}

// SaveMiscSettings 校验并保存杂项设置，同步日志轮转/清理与内置增强开关（ST-29 / ST-29a）。
func (a *App) SaveMiscSettings(in MiscSettingsInput) error {
	prevBuiltin := a.loadCurrentVerge().BuiltinEnhancedEnabled()
	var saved verge.Config
	if err := a.UpdateSettings(func(cfg *verge.Config) error {
		cfg.AppLogLevel = strings.TrimSpace(in.AppLogLevel)
		cfg.AppLogMaxSizeMB = in.AppLogMaxSizeMB
		cfg.AppLogMaxFiles = in.AppLogMaxFiles
		cfg.AutoLogCleanDays = in.AutoLogCleanDays
		cfg.AutoCloseConnection = verge.Bool(in.AutoCloseConnection)
		cfg.AutoCheckUpdate = verge.Bool(in.AutoCheckUpdate)
		cfg.ProxyLayoutColumn = in.ProxyLayoutColumn
		cfg.DefaultLatencyTest = strings.TrimSpace(in.DefaultLatencyTest)
		cfg.DefaultLatencyTimeout = in.DefaultLatencyTimeout
		cfg.EnableAutoDelayDetection = in.EnableAutoDelayDetection
		cfg.AutoDelayDetectionInterval = in.AutoDelayDetectionInterval
		cfg.EnableBuiltinEnhanced = verge.Bool(in.EnableBuiltinEnhanced)
		saved = cfg.Normalize()
		return nil
	}); err != nil {
		return err
	}

	a.applyLogRetention(saved)
	if saved.BuiltinEnhancedEnabled() != prevBuiltin {
		a.reloadKernelIfRunning()
	}
	return nil
}

// applyLogRetention 把单份日志上限热更新到应用日志器，并按保留天数清理过期历史日志。
func (a *App) applyLogRetention(cfg verge.Config) {
	a.mu.RLock()
	lg := a.appLogger
	logDir := a.logDir
	nowFn := a.now
	a.mu.RUnlock()

	if lg != nil && cfg.AppLogMaxSizeMB > 0 {
		lg.SetMaxBytes(int64(cfg.AppLogMaxSizeMB) << 20)
	}
	if logDir != "" && cfg.AutoLogCleanDays > 0 {
		if _, err := logger.CleanOldLogs(logDir, cfg.AutoLogCleanDays, nowFn()); err != nil {
			logWarn("清理历史日志失败", err)
		}
	}
}

// defaultRunStartupScript 直接拉起用户指定的可执行脚本文件。
func defaultRunStartupScript(path string) error {
	info, err := os.Stat(path)
	if err != nil {
		return err
	}
	if info.IsDir() {
		return errors.New("启动脚本不能是目录")
	}
	// #nosec G204 -- 用户在设置页显式配置的本地启动脚本路径。
	cmd := exec.Command(path)
	return cmd.Start()
}

// validStartPage 报告 page 是否属于允许的启动页取值（含「记住上次」）。
func validStartPage(page string) bool {
	return page == StartPageLast || validConcreteRoute(page)
}

// validConcreteRoute 报告 route 是否属于 7 个合法主路由之一。
func validConcreteRoute(route string) bool {
	switch route {
	case "/", "/proxies", "/profiles", "/connections", "/rules", "/logs", "/settings":
		return true
	}
	return false
}
