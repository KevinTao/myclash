package app

import "github.com/egoist/mygo"

// publish 把一次状态变更排入队列，并在合并窗口结束时提交一次并请求主窗口重绘。
//
// 多次快速调用只产生一次提交，避免高频数据（流量、连接）拖垮重绘。
func (a *App) publish(apply func(*Snapshot)) {
	a.enqueue(apply, true)
}

// publishSilent 把一次状态变更排入队列并通知快照订阅者（如托盘面板），
// 但不触发主窗口重绘，避免主窗口失焦或未显示对应卡片时做无效重绘。
func (a *App) publishSilent(apply func(*Snapshot)) {
	a.enqueue(apply, false)
}

// enqueue 将快照变更写入合并队列并记录是否需要触发主窗口重绘。
func (a *App) enqueue(apply func(*Snapshot), invalidate bool) {
	a.queueMu.Lock()
	a.queue = append(a.queue, apply)
	if invalidate {
		a.needInvalidate = true
	}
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

// flush 提交队列中的全部变更；仅当本次批次包含需要重绘主窗口的变更时才唤醒主线程重绘。
func (a *App) flush() {
	a.queueMu.Lock()
	wantInvalidate := a.needInvalidate
	a.queueMu.Unlock()

	// 保持 scheduled，直到真正取得队列。主线程繁忙时，后台发布者
	// 继续合并更新，避免每 16ms 再启动一个阻塞在 RunOnMain 上的协程。
	if wantInvalidate && a.window() != nil {
		mygo.RunOnMain(func() {
			if _, inv := a.commitPending(); inv {
				if win := a.window(); win != nil {
					win.Invalidate()
				}
			}
		})
		return
	}
	if _, inv := a.commitPending(); inv {
		if a.window() != nil {
			mygo.RunOnMain(func() {
				if win := a.window(); win != nil {
					win.Invalidate()
				}
			})
		}
	}
}

// commitPending 批量合并队列中的快照变更并触发一次订阅者通知。
// 返回值依次表示是否有变更提交、以及是否需要触发主窗口重绘。
func (a *App) commitPending() (committed, invalidate bool) {
	a.queueMu.Lock()
	pending := a.queue
	invalidate = a.needInvalidate
	a.queue = nil
	a.scheduled = false
	a.needInvalidate = false
	a.queueMu.Unlock()

	if len(pending) == 0 {
		return false, false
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
	return true, invalidate
}

// set 是 publish 的便捷形式，用于单字段更新。
func (a *App) set(apply func(*Snapshot)) { a.publish(apply) }

// window 返回已挂载的窗口；未挂载时为 nil，此时 publish 同步提交。
func (a *App) window() *mygo.Window {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.win
}
