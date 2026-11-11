package app

import (
	"context"
	"sync"

	"github.com/myclash/myclash/internal/errs"
)

// Shutdown 停止内核并还原系统代理，供退出流程调用。
//
// 它按「先停转发、再清系统设置」的顺序执行；重复调用安全。返回的错误
// 只用于日志，不应阻止退出。
func (a *App) Shutdown() error {
	a.shutdownOnce.Do(func() {
		a.stopTraffic()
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
			_ = proxy.Disable(ctx)
			a.writeSysproxyMarker(false)
		}
		a.publish(func(s *Snapshot) {
			s.Run.Phase = PhaseNotRunning
			s.Sysproxy = SysproxyView{}
		})
	})
	return nil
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

// RestartKernel 重新启动内核（托盘菜单用）。
func (a *App) RestartKernel() {
	if err := a.Shutdown(); err != nil {
		_ = errs.KindOf(err)
	}
	a.shutdownOnce = sync.Once{}
	a.Restore()
}
