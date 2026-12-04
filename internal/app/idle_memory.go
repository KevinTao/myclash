package app

import (
	"runtime/debug"
	"runtime/metrics"
	"time"
)

// 等切页或接管退出动画稳定后，再尝试归还 Go 堆的空闲页。
const idleMemoryDelay = 2500 * time.Millisecond

// ProxyTakeoverEnabled 报告系统代理或 TUN 接管是否开启。
func (s Snapshot) ProxyTakeoverEnabled() bool {
	return s.Sysproxy.Enabled || s.System.Tun.Enabled || s.System.Tun.Active
}

// updateIdleMemoryTimerLocked 只在从任一接管方式切换为全部关闭时安排一次回收。
func (a *App) updateIdleMemoryTimerLocked(hadTakeover bool) {
	if a.snap.ProxyTakeoverEnabled() {
		if !a.idleMemoryForPage {
			a.cancelIdleMemoryTimerLocked()
		}
		return
	}
	if hadTakeover {
		a.scheduleIdleMemoryTimerLocked(false)
	}
}

// SchedulePageMemoryReclaim 在切页停止后检查是否有足够的空闲堆页可归还。
func (a *App) SchedulePageMemoryReclaim() {
	a.mu.Lock()
	defer a.mu.Unlock()
	// 已安排的接管退出回收优先，它适用更低的回收阈值。
	if a.idleMemoryTimer == nil || a.idleMemoryForPage {
		a.scheduleIdleMemoryTimerLocked(true)
	}
}

// scheduleIdleMemoryTimerLocked 合并回收请求，并在计时器触发时重新检查接管状态。
func (a *App) scheduleIdleMemoryTimerLocked(forPage bool) {
	if a.reclaimIdleMemory == nil {
		return
	}
	a.cancelIdleMemoryTimerLocked()
	var timer *time.Timer
	timer = time.AfterFunc(idleMemoryDelay, func() {
		a.mu.Lock()
		if a.idleMemoryTimer != timer {
			a.mu.Unlock()
			return
		}
		a.idleMemoryTimer = nil
		a.idleMemoryForPage = false
		reclaim := a.reclaimIdleMemory
		switching := a.snap.Sysproxy.Busy || a.snap.System.Tun.Starting
		a.mu.Unlock()
		if reclaim != nil && !switching {
			reclaim(forPage)
		}
	})
	a.idleMemoryTimer = timer
	a.idleMemoryForPage = forPage
}

// stopIdleMemoryReclaim 停止并清理待机空闲内存回收定时器。
func (a *App) stopIdleMemoryReclaim() {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.reclaimIdleMemory = nil
	a.cancelIdleMemoryTimerLocked()
}

// cancelIdleMemoryTimerLocked 清除待回收任务。
func (a *App) cancelIdleMemoryTimerLocked() {
	if a.idleMemoryTimer != nil {
		a.idleMemoryTimer.Stop()
		a.idleMemoryTimer = nil
	}
	a.idleMemoryForPage = false
}

// reclaimIdleMemory 避免小堆反复触发主动 GC。
func reclaimIdleMemory(forPage bool) {
	minReclaimBytes := uint64(8 << 20)
	if forPage {
		if currentProcessMemoryBytes() < 96<<20 {
			return
		}
		minReclaimBytes = 32 << 20
	}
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
