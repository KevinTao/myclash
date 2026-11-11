package app

import (
	"context"
	"testing"
)

// countingEngine 记录启停次数。
type countingEngine struct {
	starts int
	stops  int
}

func (c *countingEngine) Start(context.Context, []byte) error { c.starts++; return nil }
func (c *countingEngine) Stop(context.Context) error          { c.stops++; return nil }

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
	a.SetKernel(&fakeEngine{}, &modeKernelClient{}, 7897)

	published := make(chan struct{}, 4)
	a.onPublish = func() { published <- struct{}{} }

	a.SetMode("direct")
	<-published
	a.flush()

	if got := a.Snapshot().Run.Mode; got != "direct" {
		t.Fatalf("Mode = %q, want direct", got)
	}
}

// modeKernelClient 记录 SetMode 调用。
type modeKernelClient struct {
	fakeKernelClient
	modes []string
}

func (m *modeKernelClient) SetMode(_ context.Context, mode string) error {
	m.modes = append(m.modes, mode)
	return nil
}
