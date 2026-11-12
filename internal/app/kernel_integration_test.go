package app

import (
	"net"
	"os"
	"strconv"
	"testing"
	"time"

	"github.com/myclash/myclash/internal/mihomo/client"
	"github.com/myclash/myclash/internal/mihomo/embed"
)

// testKernelConfig 是最小可用的内核配置：不监听端口、定义一个策略组。
const testKernelConfig = `
mode: rule
log-level: silent
proxies:
  - {name: N1, type: socks5, server: 127.0.0.1, port: 1080}
  - {name: N2, type: socks5, server: 127.0.0.1, port: 1081}
proxy-groups:
  - {name: GROUP, type: select, proxies: [N1, N2]}
rules:
  - MATCH,GROUP
`

// TestStartKernel_PortOccupied_StartsOnFallback 用真实内嵌内核验证：
// 首选端口被占用时，内核在回退端口上启动并照常列出节点。
func TestStartKernel_PortOccupied_StartsOnFallback(t *testing.T) {
	if testing.Short() {
		t.Skip("启动真实内核，-short 下跳过")
	}
	if raceDetectorEnabled {
		t.Skip("mihomo 的真实监听器在 -race 下会报告上游竞态，性能/集成验证单独运行")
	}

	// 占用一个随机端口，并把它当作「首选端口」。
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("占用端口: %v", err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	occupied := ln.Addr().(*net.TCPAddr).Port

	// 用短路径：unix socket 的 sun_path 有长度上限，t.TempDir 往往超限。
	dir, dirErr := os.MkdirTemp("", "mc")
	if dirErr != nil {
		t.Fatalf("创建临时目录: %v", dirErr)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	socket := embed.SocketPath(dir)

	a := New()
	a.schedule = func(*App) {}
	a.SetDataDir(dir)
	a.SetKernel(
		embed.New(embed.Options{SocketPath: socket, Secret: "s", HomeDir: dir}),
		client.NewUnix(socket, "s"),
		occupied,
	)

	a.StartKernel([]byte(testKernelConfig))

	// 本轮不注册定时器（避免测试依赖墙钟节奏），由测试自己驱动 flush，
	// 直到内核就绪或超时；超时只用于把「起不来」变成失败。
	deadline := time.Now().Add(60 * time.Second)
	for {
		a.flush()
		if a.Snapshot().Run.Phase == PhaseReady {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("内核未在 60s 内就绪：%+v", a.Snapshot().Run)
		}
		time.Sleep(10 * time.Millisecond)
	}

	snap := a.Snapshot()
	if !snap.Run.PortFallback {
		t.Fatalf("应标记端口回退：%+v", snap.Run)
	}
	if snap.Run.MixedPort == occupied {
		t.Fatalf("MixedPort 仍是占用端口 %d", occupied)
	}
	if snap.Run.MixedPort <= 0 || snap.Run.MixedPort > 65535 {
		t.Fatalf("回退端口非法：%d", snap.Run.MixedPort)
	}
	if len(snap.Proxies.Rows) == 0 {
		t.Fatalf("回退端口上仍应列出节点，实际行数 %d", len(snap.Proxies.Rows))
	}

	// 回退端口应真的在监听。
	conn, dialErr := net.DialTimeout("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(snap.Run.MixedPort)), 3*time.Second)
	if dialErr != nil {
		t.Fatalf("回退端口 %d 未监听：%v", snap.Run.MixedPort, dialErr)
	}
	_ = conn.Close()
}
