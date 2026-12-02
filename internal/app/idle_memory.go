package app

import (
	"runtime/debug"
	"runtime/metrics"
	"time"
)

// 等接管退出动画和连接清理完成后，再尝试归还 Go 堆的空闲页。
const idleMemoryDelay = 2500 * time.Millisecond

// ProxyTakeoverEnabled 报告系统代理或 TUN 接管是否开启。
func (s Snapshot) ProxyTakeoverEnabled() bool {
	return s.Sysproxy.Enabled || s.System.Tun.Enabled || s.System.Tun.Active
}

// updateIdleMemoryTimerLocked 只在从任一接管方式切换为全部关闭时安排一次回收。
func (a *App) updateIdleMemoryTimerLocked(hadTakeover bool) {
	if a.reclaimIdleMemory == nil {
		return
	}
	if a.snap.ProxyTakeoverEnabled() {
		if a.idleMemoryTimer != nil {
			a.idleMemoryTimer.Stop()
			a.idleMemoryTimer = nil
		}
		return
	}
	if !hadTakeover {
		return
	}
	var timer *time.Timer
	timer = time.AfterFunc(idleMemoryDelay, func() {
		a.mu.Lock()
		if a.idleMemoryTimer != timer {
			a.mu.Unlock()
			return
		}
		a.idleMemoryTimer = nil
		reclaim := a.reclaimIdleMemory
		switching := a.snap.Sysproxy.Busy || a.snap.System.Tun.Starting
		a.mu.Unlock()
		if reclaim != nil && !switching {
			reclaim()
		}
	})
	a.idleMemoryTimer = timer
}

// stopIdleMemoryReclaim 停止并清理待机空闲内存回收定时器。
func (a *App) stopIdleMemoryReclaim() {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.reclaimIdleMemory = nil
	if a.idleMemoryTimer != nil {
		a.idleMemoryTimer.Stop()
		a.idleMemoryTimer = nil
	}
}

// reclaimIdleMemory 避免小堆反复触发主动 GC。
func reclaimIdleMemory() {
	const minReclaimBytes = 8 << 20
	samples := [...]metrics.Sample{
		{Name: "/memory/classes/heap/free:bytes"},
		{Name: "/memory/classes/heap/objects:bytes"},
		{Name: "/gc/heap/live:bytes"},
	}
	metrics.Read(samples[:])
	free := samples[0].Value.Uint64()
	objects, live := samples[1].Value.Uint64(), samples[2].Value.Uint64()
	if free+(max(objects, live)-live) >= minReclaimBytes {
		debug.FreeOSMemory()
	}
}
