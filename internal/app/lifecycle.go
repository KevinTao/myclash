package app

import (
	"context"
	"log/slog"
)

// Shutdown 停止内核并还原系统代理，供退出流程调用。
//
// 它按「先停转发、再清系统设置」的顺序执行；重复调用安全。返回的错误
// 只用于日志，不应阻止退出。
func (a *App) Shutdown() error {
	a.shutdownOnce.Do(func() {
		slog.Info("应用正在关闭并清理运行环境")
		a.StopScheduler()
		a.SetSysInfoActive(false)
		a.stopIdleMemoryReclaim()
		// 退出顺序：停内核 → 清系统代理 → 拆 TUN → 断开 helper → flush 日志。
		a.shutdownCleanup()
		a.closeAppLogger()
	})
	return nil
}

// stopRuntime 停止内核、采样与日志流并还原系统代理，但不消耗退出用的 shutdownOnce。
func (a *App) stopRuntime() {
	a.StopProxyGuard("")
	a.StopNetworkWatch()
	a.stopTraffic()
	a.stopConnectionsSampler()
	a.stopKernelLogStream()
	ctx := context.Background()

	a.mu.RLock()
	eng := a.kernel
	proxy := a.proxy
	proxyOn := a.snap.Sysproxy.Enabled
	a.mu.RUnlock()

	a.stopSysproxyWatch()
	if eng != nil {
		_ = eng.Stop(ctx)
	}
	if proxy != nil && proxyOn {
		a.proxyDesired.Store(false)
		_ = proxy.Disable(ctx)
		a.writeSysproxyMarker(false)
	}
	a.publish(func(s *Snapshot) {
		s.Run.Phase = PhaseNotRunning
		s.Sysproxy = SysproxyView{}
	})
}

// SetSnapshotHook 注册状态变更后的回调，用于同步托盘等外部界面。
//
// 回调在主线程执行，收到的快照只读；同一时刻只有一个回调。
func (a *App) SetSnapshotHook(fn func(Snapshot)) {
	a.mu.Lock()
	a.onSnapshot = fn
	a.mu.Unlock()
}

// notifySnapshot 在提交后调用回调。
func (a *App) notifySnapshot() {
	a.mu.RLock()
	fn := a.onSnapshot
	a.mu.RUnlock()
	if fn != nil {
		fn(a.Snapshot())
	}
}
