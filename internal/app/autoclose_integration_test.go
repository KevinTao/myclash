package app

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"net"
	"os"
	"testing"
	"time"

	"github.com/myclash/myclash/internal/config/profiles"
	"github.com/myclash/myclash/internal/mihomo/client"
	"github.com/myclash/myclash/internal/mihomo/embed"
)

func TestAutoClose_RealEmbedActivateProfileClosesTrackedConnection(t *testing.T) {
	if testing.Short() {
		t.Skip("启动真实内核，-short 下跳过")
	}
	if raceDetectorEnabled {
		t.Skip("mihomo 真实监听器在 -race 下报告上游竞态，集成测试单独运行")
	}

	// 启动一个本地持久化 TCP 目标端，避免产生任何外网请求。
	targetLn, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("监听测试目标端失败: %v", err)
	}
	t.Cleanup(func() { _ = targetLn.Close() })
	go func() {
		for {
			c, err := targetLn.Accept()
			if err != nil {
				return
			}
			go func(conn net.Conn) {
				_, _ = io.Copy(io.Discard, conn)
				_ = conn.Close()
			}(c)
		}
	}()

	freeLn, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("分配混合端口失败: %v", err)
	}
	mixPort := freeLn.Addr().(*net.TCPAddr).Port
	_ = freeLn.Close()

	// Unix socket 路径需控制在 104 字节以内，避免 sun_path 溢出。
	dir, err := os.MkdirTemp("", "mcac")
	if err != nil {
		t.Fatalf("创建短临时目录失败: %v", err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	socket := embed.SocketPath(dir)

	a := New()
	a.schedule = func(*App) {}
	a.SetDataDir(dir)
	cfg := fmt.Sprintf(`mixed-port: %d
mode: rule
log-level: silent
proxies:
  - {name: DIRECT-ONE, type: direct}
rules:
  - MATCH,DIRECT
`, mixPort)

	a.CreateLocalProfile("ac-1")
	a.CreateLocalProfile("ac-2")
	idx, err := profiles.LoadIndex(profiles.IndexPath(dir))
	if err != nil || len(idx.Items) < 2 {
		t.Fatalf("初始化两份配置失败: idx=%+v err=%v", idx, err)
	}
	for _, it := range idx.Items {
		_ = profiles.WriteItemBody(dir, it, []byte(cfg))
	}
	_ = profiles.SaveIndex(profiles.IndexPath(dir), profiles.Index{Current: idx.Items[0].UID, Items: idx.Items})

	eng := embed.New(embed.Options{SocketPath: socket, Secret: "ac-sec", HomeDir: dir})
	cli := client.NewUnix(socket, "ac-sec")
	a.SetKernel(eng, cli, mixPort)
	t.Cleanup(func() { _ = eng.Stop(context.Background()) })

	a.StartKernel([]byte(cfg))
	deadline := time.Now().Add(60 * time.Second)
	for {
		a.flush()
		phase := a.Snapshot().Run.Phase
		if phase == PhaseReady {
			break
		}
		if phase == PhaseFailed {
			t.Fatalf("真实内核启动失败: %+v", a.Snapshot().Run)
		}
		if time.Now().After(deadline) {
			t.Fatalf("真实内核未就绪: %+v", a.Snapshot().Run)
		}
		time.Sleep(15 * time.Millisecond)
	}

	// 通过内核 mixed-port 建立一条保持存活的 CONNECT 隧道，确认 /connections 可观测。
	actualPort := a.Snapshot().Run.MixedPort
	proxyConn, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", actualPort), 2*time.Second)
	if err != nil {
		t.Fatalf("拨号混合端口失败: %v", err)
	}
	t.Cleanup(func() { _ = proxyConn.Close() })
	targetAddr := targetLn.Addr().String()
	_, _ = fmt.Fprintf(proxyConn, "CONNECT %s HTTP/1.1\r\nHost: %s\r\n\r\n", targetAddr, targetAddr)
	resp, err := bufio.NewReader(proxyConn).ReadString('\n')
	if err != nil {
		t.Fatalf("读取 CONNECT 握手响应失败: %v", err)
	}
	_ = resp
	_, _ = proxyConn.Write([]byte("keepalive\n"))

	var snapBefore client.ConnectionSnapshot
	regDeadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(regDeadline) {
		snapBefore, err = cli.ConnectionsDetail(context.Background())
		if err == nil && len(snapBefore.Connections) > 0 {
			break
		}
		time.Sleep(15 * time.Millisecond)
	}
	if err != nil || len(snapBefore.Connections) == 0 {
		t.Fatalf("切换到第二配置前内核未追踪到活跃连接: count=%d err=%v", len(snapBefore.Connections), err)
	}

	// 激活第二份配置（触发 ApplyConfig(force=true) 与自动断连）：验证真实活跃连接被清空。
	a.ActivateProfile(idx.Items[1].UID)
	closeDeadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(closeDeadline) {
		after, err := cli.ConnectionsDetail(context.Background())
		if err == nil && len(after.Connections) == 0 {
			return
		}
		time.Sleep(25 * time.Millisecond)
	}
	after, _ := cli.ConnectionsDetail(context.Background())
	t.Fatalf("ActivateProfile 后真实内核仍有 %d 条未关闭连接", len(after.Connections))
}
