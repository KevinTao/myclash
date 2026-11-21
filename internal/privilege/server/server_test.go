//go:build darwin || linux

package server

import (
	"context"
	"errors"
	"net"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/myclash/myclash/internal/errs"
	"github.com/myclash/myclash/internal/privilege/client"
	"github.com/myclash/myclash/internal/privilege/proto"
)

// serviceFixture 组装一个在真实 unix socket 上运行的服务。
type serviceFixture struct {
	svc      *Service
	socket   string
	rec      InstallRecord
	children []*fakeChild
	spawnErr error
	block    chan struct{}
	entered  chan struct{}
	once     sync.Once
	cancel   context.CancelFunc
	served   chan error
}

// startService 启动服务并等待 socket 就绪。
func startService(t *testing.T) *serviceFixture {
	t.Helper()
	return startServiceWith(t, nil)
}

// startServiceWith 在启动前允许调整安装记录（如换成别的用户）。
func startServiceWith(t *testing.T, mutate func(*InstallRecord)) *serviceFixture {
	t.Helper()

	dataDir := shortTempDir(t)
	rec := testRecord(t, dataDir)
	if mutate != nil {
		mutate(&rec)
	}
	rec.AppPath = filepath.Join(dataDir, "MyClash")
	f := &serviceFixture{rec: rec, block: make(chan struct{}), entered: make(chan struct{})}

	opts := SupervisorOptions{
		Spawn: func(_ context.Context, spec LaunchSpec) (child, error) {
			if f.spawnErr != nil {
				return nil, f.spawnErr
			}
			// 通知用例「内核启动已进入在途状态」，避免依赖调度顺序。
			f.once.Do(func() { close(f.entered) })
			<-f.block
			ch := &fakeChild{pid: 3000 + len(f.children), done: make(chan struct{})}
			f.children = append(f.children, ch)
			_ = ch.WriteCommand("secret " + spec.Secret)
			return ch, nil
		},
		Probe:       func(context.Context, string) error { return nil },
		Procs:       &fakeProcs{alive: map[int]bool{}, cmdline: map[int]string{}},
		StatePath:   filepath.Join(dataDir, "state.json"),
		StopTimeout: 100 * time.Millisecond,
	}
	f.socket = filepath.Join(dataDir, "helper.sock")
	f.svc = NewService(Options{Record: rec, SocketPath: f.socket, Supervisor: opts})

	ctx, cancel := context.WithCancel(context.Background())
	f.cancel = cancel
	f.served = make(chan error, 1)
	go func() { f.served <- f.svc.Serve(ctx) }()
	waitSocketFile(t, f.socket)
	t.Cleanup(func() {
		cancel()
		_ = f.svc.Close()
		<-f.served //nolint:errcheck // Serve 在 Close 后返回 nil
	})
	return f
}

// shortTempDir 在 /tmp 下创建短路径临时目录（unix socket 路径上限约 104 字节）。
func shortTempDir(t *testing.T) string {
	t.Helper()
	dir, err := os.MkdirTemp("/tmp", "mc")
	if err != nil {
		t.Fatalf("创建临时目录: %v", err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	return dir
}

// waitSocketFile 等待 socket 文件出现且可连接。
func waitSocketFile(t *testing.T, path string) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if conn, err := net.Dial("unix", path); err == nil {
			_ = conn.Close()
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("socket %s 未就绪", path)
}

// startRequest 构造一次合法的启动请求。
func (f *serviceFixture) startRequest() proto.StartCoreRequest {
	return proto.StartCoreRequest{
		AppPath:    f.rec.AppPath,
		ConfigPath: filepath.Join(f.rec.DataDir, "clash-verge.yaml"),
		SocketPath: filepath.Join(f.rec.DataDir, "core.sock"),
		LogPath:    filepath.Join(f.rec.DataDir, "logs", "core.log"),
		Secret:     "0123456789abcdef",
		Mode:       "service",
	}
}

// newClient 创建一个指向测试服务的客户端。
func (f *serviceFixture) newClient() *client.Client {
	return client.NewWithOptions(client.Options{SocketPath: f.socket,
		RequestTimeout: 2 * time.Second, HandshakeTimeout: 2 * time.Second})
}

func TestService_PingAndStatus(t *testing.T) {
	f := startService(t)
	cli := f.newClient()
	defer func() { _ = cli.Close() }()

	ping, err := cli.Ping(context.Background())
	if err != nil {
		t.Fatalf("Ping: %v", err)
	}
	if ping.Proto != proto.Version || ping.Version != f.rec.Version {
		t.Fatalf("ping = %+v", ping)
	}
	status, err := cli.Status(context.Background())
	if err != nil {
		t.Fatalf("Status: %v", err)
	}
	if !status.Service.Running || status.Core.Running {
		t.Fatalf("status = %+v", status)
	}
}

func TestService_StartCoreOverSocket(t *testing.T) {
	f := startService(t)
	close(f.block) // 允许假的 spawn 返回
	cli := f.newClient()
	defer func() { _ = cli.Close() }()

	resp, err := cli.StartCore(context.Background(), f.startRequest())
	if err != nil {
		t.Fatalf("StartCore: %v", err)
	}
	if resp.PID != 3000 {
		t.Fatalf("PID = %d, want 3000", resp.PID)
	}
	status, err := cli.Status(context.Background())
	if err != nil {
		t.Fatalf("Status: %v", err)
	}
	if !status.Core.Running || status.Core.PID != 3000 {
		t.Fatalf("内核状态 = %+v", status.Core)
	}
	stopResp, err := cli.StopCore(context.Background())
	if err != nil {
		t.Fatalf("StopCore: %v", err)
	}
	if !stopResp.Stopped {
		t.Fatal("StopCore 应返回 stopped")
	}
}

func TestService_RejectsUnauthorizedPeer(t *testing.T) {
	f := startServiceWith(t, func(rec *InstallRecord) {
		// 安装用户是别人：实测 socket 上的对端 UID 与之不符。
		rec.UID = uint32(os.Getuid()) + 1
	})

	cli := f.newClient()
	defer func() { _ = cli.Close() }()

	_, err := cli.Ping(context.Background())
	if got := errs.KindOf(err); got != errs.KindNoPrivilege {
		t.Fatalf("KindOf = %q, want %q（%v）", got, errs.KindNoPrivilege, err)
	}
}

func TestService_StartCoreRejectsEscapingPaths(t *testing.T) {
	f := startService(t)
	close(f.block)
	cli := f.newClient()
	defer func() { _ = cli.Close() }()

	req := f.startRequest()
	req.ConfigPath = "/tmp/clash-verge.yaml"
	_, err := cli.StartCore(context.Background(), req)
	if got := errs.KindOf(err); got != errs.KindInvalidConfig {
		t.Fatalf("KindOf = %q, want %q（%v）", got, errs.KindInvalidConfig, err)
	}
}

func TestService_BusyWhileStartInFlight(t *testing.T) {
	f := startService(t)
	// 第一个客户端会阻塞在假的 spawn 上；第二个客户端的 startCore 应得到 busy。
	first := f.newClient()
	defer func() { _ = first.Close() }()
	firstErr := make(chan error, 1)
	go func() {
		_, err := first.StartCore(context.Background(), f.startRequest())
		firstErr <- err
	}()
	select {
	case <-f.entered:
	case <-time.After(3 * time.Second):
		close(f.block)
		t.Fatal("首个 startCore 未进入内核启动")
	}

	second := f.newClient()
	defer func() { _ = second.Close() }()
	_, err := second.StartCore(context.Background(), f.startRequest())
	var coded *proto.Error
	if !errors.As(err, &coded) || coded.Code != proto.CodeBusy {
		close(f.block)
		t.Fatalf("并发 startCore 应返回 busy，得到 %v", err)
	}
	close(f.block)
	if err := <-firstErr; err != nil {
		t.Fatalf("首个 startCore 失败: %v", err)
	}
}

func TestService_SpawnFailureMapsToInternal(t *testing.T) {
	f := startService(t)
	f.spawnErr = errors.New("exec failed")
	close(f.block)
	cli := f.newClient()
	defer func() { _ = cli.Close() }()

	_, err := cli.StartCore(context.Background(), f.startRequest())
	if got := errs.KindOf(err); got != errs.KindCoreNotReady {
		t.Fatalf("KindOf = %q, want %q（%v）", got, errs.KindCoreNotReady, err)
	}
}

func TestService_ClosesOnProtocolViolation(t *testing.T) {
	f := startService(t)
	conn, err := net.Dial("unix", f.socket)
	if err != nil {
		t.Fatalf("Dial: %v", err)
	}
	defer func() { _ = conn.Close() }()
	if _, err := conn.Write([]byte("GET / HTTP/1.1\r\n\r\n")); err != nil {
		t.Fatalf("Write: %v", err)
	}
	_ = conn.SetReadDeadline(time.Now().Add(2 * time.Second))
	buf := make([]byte, 64)
	if _, err := conn.Read(buf); err == nil {
		t.Fatal("非法帧应导致服务端关闭连接")
	}
}
