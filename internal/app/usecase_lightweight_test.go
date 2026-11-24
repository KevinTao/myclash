package app

import (
	"sync/atomic"
	"testing"
	"time"

	"github.com/myclash/myclash/internal/errs"
)

func TestLightweight_AutoScheduleCancelAndRecreate(t *testing.T) {
	t.Parallel()
	a := New()
	a.SetDataDir(t.TempDir())
	a.lwDelay = func(minutes int) time.Duration {
		return time.Duration(minutes) * 20 * time.Millisecond
	}

	var destroyed, created atomic.Int32
	entered := make(chan struct{}, 2)
	a.SetLightweightHooks(LightweightHooks{
		DestroyWindow: func() {
			destroyed.Add(1)
			entered <- struct{}{}
		},
		CreateWindow: func() {
			created.Add(1)
		},
	})

	if err := a.SaveLightweightSettings(true, 0); errs.KindOf(err) != errs.KindInvalidConfig {
		t.Fatalf("minutes=0 err=%v, want KindInvalidConfig", err)
	}
	if err := a.SaveLightweightSettings(true, 2); err != nil {
		t.Fatalf("SaveLightweightSettings: %v", err)
	}

	// 调度后立刻取消，不应进入轻量模式。
	a.ScheduleAutoLightweight()
	a.CancelAutoLightweight()
	time.Sleep(60 * time.Millisecond)
	if a.IsLightweightMode() || destroyed.Load() != 0 {
		t.Fatalf("expected cancel to prevent lightweight mode, active=%v destroyed=%d",
			a.IsLightweightMode(), destroyed.Load())
	}

	// 重新调度并等待自动触发。
	a.ScheduleAutoLightweight()
	select {
	case <-entered:
	case <-time.After(2 * time.Second):
		t.Fatal("auto lightweight did not trigger")
	}
	if !a.IsLightweightMode() || destroyed.Load() != 1 {
		t.Fatalf("active=%v destroyed=%d", a.IsLightweightMode(), destroyed.Load())
	}

	// 托盘唤醒退出轻量模式应调用重建工厂。
	a.ExitLightweightMode()
	if a.IsLightweightMode() || created.Load() != 1 {
		t.Fatalf("after exit: active=%v created=%d", a.IsLightweightMode(), created.Load())
	}
}
