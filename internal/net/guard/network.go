package guard

import (
	"context"
	"sync"
	"time"
)

// DefaultDebounce 是网络事件的合并窗口。
const DefaultDebounce = time.Second

// WatcherOptions 是网络监视的构造参数。
type WatcherOptions struct {
	// Debounce 是事件合并窗口；零值使用 1 秒。
	Debounce time.Duration
	// OnRevalidate 在防抖窗口结束后调用一次，online 是最后一次事件的状态。
	OnRevalidate func(online bool)
	// Now 返回当前时间，测试可注入。
	Now func() time.Time
}

// Watcher 把频繁的网络/唤醒事件合并成一次重校验。
//
// 它不直接订阅系统事件：应用层把 mygo.Network.OnChanged 与
// mygo.Power.OnResume 转成 Notify 调用，这样 guard 保持无 UI 依赖、可测。
type Watcher struct {
	opts WatcherOptions

	mu      sync.Mutex
	pending bool
	timer   *time.Timer
	events  int
	fired   int
}

// NewWatcher 创建防抖监视器。
func NewWatcher(opts WatcherOptions) *Watcher {
	if opts.Debounce <= 0 {
		opts.Debounce = DefaultDebounce
	}
	if opts.Now == nil {
		opts.Now = time.Now
	}
	return &Watcher{opts: opts}
}

// Notify 投递一次事件；窗口内的后续事件只更新状态并顺延窗口。
func (w *Watcher) Notify(online bool) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.pending = online
	w.events++
	if w.timer != nil {
		w.timer.Stop()
	}
	w.timer = time.AfterFunc(w.opts.Debounce, w.fire)
}

// fire 在窗口结束后投递一次重校验。
func (w *Watcher) fire() {
	w.mu.Lock()
	online := w.pending
	w.timer = nil
	w.fired++
	w.mu.Unlock()
	if w.opts.OnRevalidate != nil {
		w.opts.OnRevalidate(online)
	}
}

// Stop 取消未触发的窗口。
func (w *Watcher) Stop() {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.timer != nil {
		w.timer.Stop()
		w.timer = nil
	}
}

// Stats 返回收到的事件数与实际触发的重校验次数，供测试与诊断。
func (w *Watcher) Stats() (events, fired int) {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.events, w.fired
}

// DebounceUntil 返回窗口剩余时间；没有待触发窗口时为 0。
func (w *Watcher) DebounceUntil() time.Duration {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.timer == nil {
		return 0
	}
	return w.opts.Debounce
}

// waitFired 在超时内等待至少一次触发（测试辅助）。
func (w *Watcher) waitFired(ctx context.Context) bool {
	ticker := time.NewTicker(time.Millisecond)
	defer ticker.Stop()
	for {
		_, fired := w.Stats()
		if fired > 0 {
			return true
		}
		select {
		case <-ctx.Done():
			return false
		case <-ticker.C:
		}
	}
}
