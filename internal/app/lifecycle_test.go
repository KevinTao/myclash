package app

import (
	"context"
	"sync"
	"testing"
	"time"
)

// countingEngine 记录启停次数。
type countingEngine struct {
	starts int
	stops  int
}

func (c *countingEngine) Start(context.Context, []byte) error { c.starts++; return nil }
func (c *countingEngine) Stop(context.Context) error          { c.stops++; return nil }
func (c *countingEngine) SetMode(string) error                { return nil }
func (c *countingEngine) Mode() string                        { return "rule" }

func TestShutdown_StopsKernelOnce(t *testing.T) {
	t.Parallel()

	a := New()
	a.schedule = func(*App) {}
	eng := &countingEngine{}
	a.SetKernel(eng, &fakeKernelClient{}, 7897)

	_ = a.Shutdown()
	_ = a.Shutdown() // 重复调用应无副作用

	if eng.stops != 1 {
		t.Fatalf("Stop 调用次数 = %d, want 1", eng.stops)
	}
}

func TestShutdown_ClearsSysproxyWhenEnabled(t *testing.T) {
	t.Parallel()

	a := New()
	a.schedule = func(*App) {}
	proxy := &fakeProxy{done: make(chan struct{}, 1)}
	a.SetSysproxy(proxy, "127.0.0.1", 7897)

	// 先假装系统代理是开着的。
	published := make(chan struct{}, 4)
	a.onPublish = func() { published <- struct{}{} }
	a.ApplySysproxy(true)
	<-published
	<-proxy.done
	<-published
	a.flush()
	if !a.Snapshot().Sysproxy.Enabled {
		t.Fatal("前置条件：系统代理应为开启")
	}

	_ = a.Shutdown()
	a.flush()

	if a.Snapshot().Sysproxy.Enabled {
		t.Fatal("退出后系统代理应显示为关闭")
	}
}

func TestSetSnapshotHook_ReceivesSnapshots(t *testing.T) {
	t.Parallel()

	a := New()
	a.schedule = func(*App) {}

	var got int
	a.SetSnapshotHook(func(s Snapshot) { got = s.Run.Nodes })

	a.publish(func(s *Snapshot) { s.Run.Nodes = 42 })
	a.flush()

	if got != 42 {
		t.Fatalf("回调收到 Nodes = %d, want 42", got)
	}
}

func TestSetMode_UpdatesSnapshot(t *testing.T) {
	t.Parallel()

	a := New()
	a.schedule = func(*App) {}
	a.SetKernel(&fakeEngine{}, &fakeKernelClient{}, 7897)

	published := make(chan struct{}, 4)
	a.onPublish = func() { published <- struct{}{} }

	a.SetMode("direct")
	<-published // 待确认
	<-published
	a.flush()

	if got := a.Snapshot().Run.Mode; got != "direct" {
		t.Fatalf("Mode = %q, want direct", got)
	}
}

type blockingModeEngine struct {
	fakeEngine
	started chan struct{}
	release chan struct{}
}

func (e *blockingModeEngine) SetMode(mode string) error {
	if mode == "global" {
		close(e.started)
		<-e.release
	}
	return e.fakeEngine.SetMode(mode)
}

func TestSetMode_LatestRequestWinsDuringSlowWrite(t *testing.T) {
	a := newTestApp()
	eng := &blockingModeEngine{started: make(chan struct{}), release: make(chan struct{})}
	a.SetKernel(eng, &fakeKernelClient{}, 7897)
	release := sync.OnceFunc(func() { close(eng.release) })
	t.Cleanup(release)
	a.SetMode("global")
	select {
	case <-eng.started:
	case <-time.After(time.Second):
		t.Fatal("全局模式请求未到达内核")
	}
	a.SetMode("direct")
	a.flush()
	if got := a.Snapshot().Run.ModePending; got != "direct" {
		t.Fatalf("待确认模式 = %q，want direct", got)
	}
	release()
	waitSnapshot(t, a, func(s Snapshot) bool { return s.Run.ModePending == "" && s.Run.Mode == "direct" })
	if got := eng.Mode(); got != "direct" {
		t.Fatalf("内核实际模式 = %q，want direct", got)
	}
}
