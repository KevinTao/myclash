package app

import (
	"errors"

	"github.com/myclash/myclash/internal/config/verge"
	"github.com/myclash/myclash/internal/errs"
)

// autostartManager 是开机自启与静默启动所需的系统登录项调用面。
type autostartManager interface {
	// OpenAtLogin 报告应用当前是否已注册为登录项。
	OpenAtLogin() bool
	// SetOpenAtLogin 注册或取消系统登录项。
	SetOpenAtLogin(open bool) error
	// WasOpenedAtLogin 报告本次启动是否由系统登录项触发。
	WasOpenedAtLogin() bool
}

// SetAutostart 注入系统登录项实现（生产为 mygo.App，测试为替身）。
func (a *App) SetAutostart(m autostartManager) {
	a.mu.Lock()
	a.autostart = m
	a.mu.Unlock()
}

// RefreshAutoLaunch 读取系统登录项真实状态并写进快照。
func (a *App) RefreshAutoLaunch() {
	a.mu.RLock()
	m := a.autostart
	a.mu.RUnlock()
	if m == nil {
		return
	}
	on := m.OpenAtLogin()
	a.publish(func(s *Snapshot) {
		s.Settings.AutoLaunch = on
	})
}

// SetAutoLaunch 切换开机自启（ST-03）：先写系统登录项，成功后再持久化偏好。
func (a *App) SetAutoLaunch(enabled bool) error {
	a.mu.RLock()
	m := a.autostart
	a.mu.RUnlock()
	if m == nil {
		return errs.Wrap(errs.KindUnsupported, "设置开机自启", errors.New("当前平台不支持开机自启"))
	}
	if err := m.SetOpenAtLogin(enabled); err != nil {
		actual := m.OpenAtLogin()
		a.publish(func(s *Snapshot) {
			s.Settings.AutoLaunch = actual
		})
		return errs.Wrap(errs.KindUnknown, "设置开机自启", err)
	}
	err := a.UpdateSettings(func(cfg *verge.Config) error {
		cfg.EnableAutoLaunch = enabled
		return nil
	})
	a.publish(func(s *Snapshot) {
		s.Settings.AutoLaunch = enabled
	})
	return err
}

// SetSilentStart 切换静默启动偏好（ST-04）。
func (a *App) SetSilentStart(enabled bool) error {
	return a.UpdateSettings(func(cfg *verge.Config) error {
		cfg.EnableSilentStart = enabled
		return nil
	})
}

// ShouldStartSilently 报告本次启动是否应静默运行（ST-04）。
//
// 仅当用户开启静默启动且本次确实由系统登录项拉起时返回 true，
// 手动双击图标启动时始终正常显示主窗口。
func (a *App) ShouldStartSilently() bool {
	a.mu.RLock()
	m := a.autostart
	a.mu.RUnlock()
	if m == nil || !m.WasOpenedAtLogin() {
		return false
	}
	dir := a.DataDir()
	if dir == "" {
		return a.Snapshot().Settings.Config.EnableSilentStart
	}
	cfg, err := verge.Load(verge.Path(dir))
	if err != nil {
		return false
	}
	return cfg.EnableSilentStart
}
