package app

import (
	"os"
	"testing"
	"time"

	"github.com/myclash/myclash/internal/mihomo/client"
	"github.com/myclash/myclash/internal/mihomo/embed"
)

// TestSetMode_RealKernel_SwitchesAndReadsBack 用真实内嵌内核验证模式切换：
// PATCH /configs 是否被接受、GET /configs 是否读回新模式、快照是否更新。
func TestSetMode_RealKernel_SwitchesAndReadsBack(t *testing.T) {
	if testing.Short() {
		t.Skip("启动真实内核，-short 下跳过")
	}
	if raceDetectorEnabled {
		t.Skip("mihomo 的真实监听器在 -race 下会报告上游竞态，性能/集成验证单独运行")
	}

	dir, err := os.MkdirTemp("", "mc")
	if err != nil {
		t.Fatalf("创建临时目录: %v", err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })

	socket := embed.SocketPath(dir)
	cli := client.NewUnix(socket, "s")

	engine := embed.New(embed.Options{SocketPath: socket, Secret: "s", HomeDir: dir})

	a := New()
	a.schedule = func(*App) {}
	a.SetKernel(engine, cli, 0)

	a.StartKernel([]byte(testKernelConfig))
	waitReadyPhase(t, a, 60*time.Second)

	// 直接从内核读回初始模式，确认基线。
	before := engine.Mode()

	a.SetMode("global")
	waitMode(t, a, "global", 20*time.Second)
	a.flush()

	if got := a.Snapshot().Run.Mode; got != "global" {
		t.Fatalf("快照模式 = %q, want global", got)
	}
	after := engine.Mode()
	if after != "global" {
		t.Fatalf("内核模式 = %q（切换前 %q），PATCH 未生效", after, before)
	}

	// 切回规则模式，确认可往复。
	a.SetMode("rule")
	waitMode(t, a, "rule", 20*time.Second)
	a.flush()
	if got := a.Snapshot().Run.Mode; got != "rule" {
		t.Fatalf("切回后快照模式 = %q, want rule", got)
	}

	_ = a.Shutdown()
}

// waitReadyPhase 驱动 flush 直到内核就绪或超时。
func waitReadyPhase(t *testing.T, a *App, timeout time.Duration) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for {
		a.flush()
		if a.Snapshot().Run.Phase == PhaseReady {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("未在 %v 内到达 %s：%+v", timeout, PhaseReady, a.Snapshot().Run)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// waitMode 驱动 flush 直到快照模式变为目标值或超时。
func waitMode(t *testing.T, a *App, want string, timeout time.Duration) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for {
		a.flush()
		if a.Snapshot().Run.Mode == want {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("未在 %v 内切到 %q：%+v", timeout, want, a.Snapshot().Run)
		}
		time.Sleep(10 * time.Millisecond)
	}
}
