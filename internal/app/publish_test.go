package app

import "testing"

// newTestApp 建一个不依赖墙钟时间的应用：提交由测试显式触发。
func newTestApp() *App {
	a := New()
	a.schedule = func(*App) {} // 不注册定时器，测试手动 flush
	return a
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
