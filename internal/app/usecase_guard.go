package app

import (
	"context"
	"time"

	"github.com/myclash/myclash/internal/config/uistate"
	"github.com/myclash/myclash/internal/config/verge"
	"github.com/myclash/myclash/internal/net/guard"
	"github.com/myclash/myclash/internal/net/sysproxy"
)

// 守卫相关失败项 ID 与通知键。
const (
	// failureGuardStopped 是守卫停止的失败项 ID。
	failureGuardStopped = "guard:stopped"
	// notifyKeyGuardStopped 是守卫停止通知的去重键。
	notifyKeyGuardStopped = "guard:stopped"
)

// ProxyGuardState 返回守卫当前状态；未启动时返回 Enabled=false。
func (a *App) ProxyGuardState() guard.State {
	a.mu.RLock()
	g := a.proxyGuard
	a.mu.RUnlock()
	if g == nil {
		return guard.State{}
	}
	return g.State()
}

// CheckProxyGuardOnce 执行一次守卫比对（网络事件与测试使用）。
func (a *App) CheckProxyGuardOnce(ctx context.Context) error {
	a.mu.RLock()
	g := a.proxyGuard
	a.mu.RUnlock()
	if g == nil {
		return nil
	}
	return g.CheckOnce(ctx)
}

// StartProxyGuard 按 verge 偏好启动守卫；关闭或不支持时什么也不做。
func (a *App) StartProxyGuard(ctx context.Context) {
	dir := a.DataDir()
	if dir == "" {
		return
	}
	cfg, err := verge.Load(verge.Path(dir))
	if err != nil || !cfg.ProxyGuardEnabled() {
		a.publishGuardState(guard.State{Interval: guard.ClampInterval(cfg.ProxyGuardDuration)})
		return
	}
	a.mu.RLock()
	proxy := a.proxy
	host, port := a.proxyHost, a.proxyPort
	a.mu.RUnlock()
	if proxy == nil {
		return
	}

	g := guard.New(guard.Options{
		Controller: proxy,
		Expected: guard.Config{
			Host: host, Port: port, Bypass: sysproxy.DefaultBypass(),
		},
		Interval:    guard.ClampInterval(cfg.ProxyGuardDuration),
		Online:      func() bool { return !a.networkKnown.Load() || a.networkOnline.Load() },
		ShouldGuard: func() bool { return a.proxyDesired.Load() },
		OnCheck:     func(state guard.State) { a.publishGuardState(state) },
		OnRestore: func(state guard.State) {
			a.writeSysproxyMarker(true)
			a.publishGuardState(state)
			// 守卫写成功后，界面要以系统真实值为准。
			a.RefreshSysproxy()
		},
		OnStop: func(reason string) { a.handleGuardStopped(reason) },
	})
	a.mu.Lock()
	a.proxyGuard = g
	a.mu.Unlock()

	g.Start(ctx)
	a.publishGuardState(g.State())
}

// StopProxyGuard 停止守卫；reason 为空表示静默停止（退出时）。
func (a *App) StopProxyGuard(reason string) {
	a.mu.RLock()
	g := a.proxyGuard
	a.mu.RUnlock()
	if g == nil {
		return
	}
	g.Stop(reason)
	if reason == "" {
		a.publishGuardState(g.State())
	}
}

// ReenableProxyGuard 清除停止原因并重新启动守卫。
func (a *App) ReenableProxyGuard() error {
	dir := a.DataDir()
	if dir != "" {
		cfg, err := verge.Load(verge.Path(dir))
		if err != nil {
			return err
		}
		cfg.EnableProxyGuard = verge.Bool(true)
		if err := verge.Save(verge.Path(dir), cfg); err != nil {
			return err
		}
	}
	a.updateSystemState(func(st *uistate.SystemState) {
		st.GuardStopped = false
	})
	a.ResolveFailure(failureGuardStopped)

	a.mu.RLock()
	existing := a.proxyGuard
	a.mu.RUnlock()
	if existing != nil {
		existing.Reenable()
		existing.Start(context.Background())
		a.publishGuardState(existing.State())
		return nil
	}
	a.StartProxyGuard(context.Background())
	return nil
}

// SetProxyGuardEnabled 开关守卫并持久化偏好。
func (a *App) SetProxyGuardEnabled(enabled bool) error {
	dir := a.DataDir()
	if dir == "" {
		return nil
	}
	cfg, err := verge.Load(verge.Path(dir))
	if err != nil {
		return err
	}
	cfg.EnableProxyGuard = verge.Bool(enabled)
	if err := verge.Save(verge.Path(dir), cfg); err != nil {
		return err
	}
	if enabled {
		a.updateSystemState(func(st *uistate.SystemState) {
			st.GuardStopped = false
		})
		a.ResolveFailure(failureGuardStopped)
		a.StartProxyGuard(context.Background())
		return nil
	}
	a.StopProxyGuard(guard.StopReasonDisabled)
	return nil
}

// SetProxyGuardInterval 更新校验周期（钳制到 5–300 秒）并重启守卫。
func (a *App) SetProxyGuardInterval(seconds int) error {
	clamped := guard.ClampInterval(seconds)
	dir := a.DataDir()
	if dir == "" {
		return nil
	}
	cfg, err := verge.Load(verge.Path(dir))
	if err != nil {
		return err
	}
	cfg.ProxyGuardDuration = int(clamped / time.Second)
	if err := verge.Save(verge.Path(dir), cfg); err != nil {
		return err
	}
	a.StopProxyGuard("")
	a.StartProxyGuard(context.Background())
	return nil
}

// handleGuardStopped 记录守卫停止：持久化、失败项与一次性通知。
func (a *App) handleGuardStopped(reason string) {
	a.publish(func(s *Snapshot) {
		s.System.Guard.Stopped = true
		s.System.Guard.StopReason = reason
	})
	a.updateSystemState(func(st *uistate.SystemState) {
		st.GuardStopped = true
	})
	a.AddFailure(PendingFailure{
		ID: failureGuardStopped, Kind: "guard",
		Message: "系统代理无法保持，已停止自动恢复",
		Detail:  reason, Action: "reenableGuard",
	})
	if reason == guard.StopReasonRepeatedFailure {
		a.notifyEvent(notifyKeyGuardStopped, "代理守卫已停止",
			"系统代理无法保持，已停止自动恢复；可在设置页重新启用。")
	}
}

// publishGuardState 把守卫状态写进快照。
func (a *App) publishGuardState(state guard.State) {
	a.publish(func(s *Snapshot) {
		s.System.Guard = GuardView{
			Enabled:         state.Enabled,
			IntervalSeconds: int(state.Interval / time.Second),
			LastCheck:       unixOrZero(state.LastCheck),
			LastRestore:     unixOrZero(state.LastRestore),
			Failures:        state.Failures,
			Stopped:         state.Stopped,
			StopReason:      state.StopReason,
		}
	})
}

// unixOrZero 把零时间转成 0，便于界面判断「从未发生」。
func unixOrZero(t time.Time) int64 {
	if t.IsZero() {
		return 0
	}
	return t.Unix()
}
