package app

import (
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/myclash/myclash/internal/config/profiles"
)

func TestCommit_ReclaimsMemoryOnlyAfterTakeoverStops(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a := newTestApp()
		var reclaims atomic.Int32
		a.reclaimIdleMemory = func(bool) { reclaims.Add(1) }
		update := func(system, tun bool) {
			a.set(func(s *Snapshot) {
				s.Sysproxy.Enabled = system
				s.System.Tun.Active = tun
			})
			a.flush()
		}
		waitForReclaim := func() {
			time.Sleep(idleMemoryDelay + time.Nanosecond)
			synctest.Wait()
		}

		update(true, true)
		update(false, true)
		waitForReclaim()
		if reclaims.Load() != 0 {
			t.Fatal("TUN 仍在接管时不应回收")
		}

		update(false, false)
		update(true, false)
		waitForReclaim()
		if reclaims.Load() != 0 {
			t.Fatal("重新开启后应取消待回收任务")
		}

		update(false, false)
		synctest.Wait()
		if reclaims.Load() != 0 {
			t.Fatal("应在关闭动画结束后回收")
		}
		waitForReclaim()
		update(false, false)
		waitForReclaim()
		if count := reclaims.Load(); count != 1 {
			t.Fatalf("持续关闭只应回收一次，实际 %d 次", count)
		}
	})
}

func TestPageMemoryReclaim_DebouncesWhileProxyIsEnabled(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a := newTestApp()
		reclaims := make(chan bool, 2)
		a.reclaimIdleMemory = func(forPage bool) { reclaims <- forPage }
		a.set(func(s *Snapshot) { s.Sysproxy.Enabled = true })
		a.flush()

		a.SchedulePageMemoryReclaim()
		time.Sleep(idleMemoryDelay / 2)
		a.SchedulePageMemoryReclaim()
		a.set(func(s *Snapshot) { s.Run.Nodes++ })
		a.flush()
		time.Sleep(idleMemoryDelay/2 + time.Nanosecond)
		synctest.Wait()
		if len(reclaims) != 0 {
			t.Fatal("应从最后一次切页开始计算回收延时")
		}

		time.Sleep(idleMemoryDelay / 2)
		synctest.Wait()
		select {
		case forPage := <-reclaims:
			if !forPage {
				t.Fatal("应使用切页回收阈值")
			}
		default:
			t.Fatal("切页稳定后应检查可回收内存")
		}

		a.SchedulePageMemoryReclaim()
		a.stopIdleMemoryReclaim()
		time.Sleep(idleMemoryDelay + time.Nanosecond)
		synctest.Wait()
		if len(reclaims) != 0 {
			t.Fatal("退出时应取消待执行的回收任务")
		}
	})
}

func TestPublish_MultipleChanges_CommitOnce(t *testing.T) {
	t.Parallel()

	a := newTestApp()
	for range 5 {
		a.set(func(s *Snapshot) { s.Run.Nodes++ })
	}

	if a.Commits() != 0 {
		t.Fatalf("提交数 = %d, want 0（尚未 flush）", a.Commits())
	}

	a.flush()

	if got, want := a.Commits(), int64(1); got != want {
		t.Fatalf("提交数 = %d, want %d", got, want)
	}
	if got, want := a.Snapshot().Run.Nodes, 5; got != want {
		t.Fatalf("Nodes = %d, want %d（合并后应应用全部变更）", got, want)
	}
}

func TestFlush_WithoutPendingChanges_DoesNotCommit(t *testing.T) {
	t.Parallel()

	a := newTestApp()
	a.flush()

	if got := a.Commits(); got != 0 {
		t.Fatalf("提交数 = %d, want 0", got)
	}
}

func TestSnapshot_IsStableWhilePublishing(t *testing.T) {
	t.Parallel()

	a := newTestApp()
	a.set(func(s *Snapshot) { s.Run.Phase = PhaseReady })
	a.flush()

	if got := a.Snapshot().Run.Phase; got != PhaseReady {
		t.Fatalf("Phase = %q, want %q", got, PhaseReady)
	}
}

// TestWriteMu_ConcurrentCreatesKeepAllItems 是写锁的并发用例：
// 多个 goroutine 同时创建配置时，索引不能因为读改写竞态丢失条目。
func TestWriteMu_ConcurrentCreatesKeepAllItems(t *testing.T) {
	a, dir := newProfilesTestApp(t)

	const workers = 20
	var wg sync.WaitGroup
	wg.Add(workers)
	for i := range workers {
		go func(i int) {
			defer wg.Done()
			a.CreateLocalProfile(fmt.Sprintf("并发 %02d", i))
		}(i)
	}
	wg.Wait()

	idx := loadTestIndex(t, dir)
	if len(idx.Items) != workers {
		t.Fatalf("条目数 = %d, want %d", len(idx.Items), workers)
	}
	seen := make(map[string]bool, workers)
	for _, it := range idx.Items {
		if seen[it.UID] {
			t.Fatalf("uid 重复：%s", it.UID)
		}
		seen[it.UID] = true
		if _, err := profiles.ReadBody(dir, it.UID); err != nil {
			t.Fatalf("正文缺失：%s (%v)", it.UID, err)
		}
	}
	if !seen[idx.Current] {
		t.Fatalf("Current = %q 不在条目中", idx.Current)
	}
}
