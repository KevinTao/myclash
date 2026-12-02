package app

import "github.com/egoist/mygo"

// publish 把一次状态变更排入队列，并在合并窗口结束时提交一次。
//
// 多次快速调用只产生一次提交，避免高频数据（流量、连接）拖垮重绘。
func (a *App) publish(apply func(*Snapshot)) {
	a.queueMu.Lock()
	a.queue = append(a.queue, apply)
	needSchedule := !a.scheduled
	a.scheduled = true
	a.queueMu.Unlock()

	if a.onPublish != nil {
		a.onPublish()
	}
	if needSchedule {
		a.schedule(a)
	}
}

// flush 在主线程应用队列中的全部变更，然后重绘一次。
func (a *App) flush() {
	// 保持 scheduled，直到主线程真正取得队列。主线程繁忙时，后台发布者
	// 继续合并更新，避免每 16ms 再启动一个阻塞在 RunOnMain 上的协程。
	if a.window() != nil {
		mygo.RunOnMain(func() {
			if a.commitPending() {
				if win := a.window(); win != nil {
					win.Invalidate()
				}
			}
		})
		return
	}
	a.commitPending()
}

// commitPending 批量合并队列中的快照变更并触发一次订阅者通知。
func (a *App) commitPending() bool {
	a.queueMu.Lock()
	pending := a.queue
	a.queue = nil
	a.scheduled = false
	a.queueMu.Unlock()

	if len(pending) == 0 {
		return false
	}

	a.mu.Lock()
	hadTakeover := a.snap.ProxyTakeoverEnabled()
	for _, apply := range pending {
		apply(&a.snap)
	}
	a.updateIdleMemoryTimerLocked(hadTakeover)
	a.mu.Unlock()
	a.commits.Add(1)
	a.notifySnapshot()
	return true
}

// set 是 publish 的便捷形式，用于单字段更新。
func (a *App) set(apply func(*Snapshot)) { a.publish(apply) }

// window 返回已挂载的窗口；未挂载时为 nil，此时 publish 同步提交。
func (a *App) window() *mygo.Window {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.win
}
