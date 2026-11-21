package guard

import (
	"context"
	"sync"
	"testing"
	"time"
)

// stateRecorder 记录重校验回调。
type stateRecorder struct {
	mu    sync.Mutex
	calls []bool
}

// record 记录一次回调。
func (r *stateRecorder) record(online bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.calls = append(r.calls, online)
}

// list 返回记录。
func (r *stateRecorder) list() []bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]bool(nil), r.calls...)
}

// waitCalls 在超时内等待回调次数达到 want。
func waitCalls(t *testing.T, r *stateRecorder, want int) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for len(r.list()) < want {
		if time.Now().After(deadline) {
			t.Fatalf("等待回调超时：%v", r.list())
		}
		time.Sleep(2 * time.Millisecond)
	}
}

func TestWatcher_DebouncesBurstIntoOne(t *testing.T) {
	t.Parallel()

	rec := &stateRecorder{}
	w := NewWatcher(WatcherOptions{Debounce: 30 * time.Millisecond, OnRevalidate: rec.record})
	for i := 0; i < 5; i++ {
		w.Notify(i%2 == 0)
		time.Sleep(2 * time.Millisecond)
	}
	waitCalls(t, rec, 1)
	time.Sleep(60 * time.Millisecond)
	if got := len(rec.list()); got != 1 {
		t.Fatalf("回调次数 = %d, want 1", got)
	}
	events, fired := w.Stats()
	if events != 5 || fired != 1 {
		t.Fatalf("stats = %d/%d", events, fired)
	}
}

func TestWatcher_LastStateWins(t *testing.T) {
	t.Parallel()

	rec := &stateRecorder{}
	w := NewWatcher(WatcherOptions{Debounce: 20 * time.Millisecond, OnRevalidate: rec.record})
	w.Notify(true)
	w.Notify(false)
	w.Notify(true)
	waitCalls(t, rec, 1)
	if got := rec.list()[0]; !got {
		t.Fatalf("应使用最后一次事件状态 true，得到 %v", rec.list())
	}
}

func TestWatcher_SeparateWindowsTriggerTwice(t *testing.T) {
	t.Parallel()

	rec := &stateRecorder{}
	w := NewWatcher(WatcherOptions{Debounce: 20 * time.Millisecond, OnRevalidate: rec.record})
	w.Notify(true)
	waitCalls(t, rec, 1)
	w.Notify(false)
	waitCalls(t, rec, 2)
	if got := len(rec.list()); got != 2 {
		t.Fatalf("回调次数 = %d, want 2", got)
	}
}

func TestWatcher_SleepWakeCountsAsOneEvent(t *testing.T) {
	t.Parallel()

	rec := &stateRecorder{}
	w := NewWatcher(WatcherOptions{Debounce: 25 * time.Millisecond, OnRevalidate: rec.record})
	// 模拟「休眠唤醒 + 网络恢复」在窗口内连续到达。
	w.Notify(false)
	w.Notify(false)
	w.Notify(true)
	waitCalls(t, rec, 1)
	if got := rec.list(); len(got) != 1 || !got[0] {
		t.Fatalf("回调 = %v, want [true]", got)
	}
}

func TestWatcher_StopCancelsPending(t *testing.T) {
	t.Parallel()

	rec := &stateRecorder{}
	w := NewWatcher(WatcherOptions{Debounce: 30 * time.Millisecond, OnRevalidate: rec.record})
	w.Notify(true)
	w.Stop()
	time.Sleep(60 * time.Millisecond)
	if got := len(rec.list()); got != 0 {
		t.Fatalf("Stop 后不应再回调：%v", rec.list())
	}
}

func TestWatcher_DefaultDebounce(t *testing.T) {
	t.Parallel()

	w := NewWatcher(WatcherOptions{})
	if w.opts.Debounce != DefaultDebounce {
		t.Fatalf("默认窗口 = %v", w.opts.Debounce)
	}
}

func TestWatcher_WaitFiredHelper(t *testing.T) {
	t.Parallel()

	rec := &stateRecorder{}
	w := NewWatcher(WatcherOptions{Debounce: 10 * time.Millisecond, OnRevalidate: rec.record})
	w.Notify(true)
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if !w.waitFired(ctx) {
		t.Fatal("waitFired 超时")
	}
	if w.DebounceUntil() != 0 {
		t.Fatal("触发后不应还有窗口")
	}
}
