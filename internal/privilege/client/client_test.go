package client

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"sync"
	"testing"
	"time"

	"github.com/myclash/myclash/internal/errs"
	"github.com/myclash/myclash/internal/privilege/proto"
)

// fakeHelper 是在 net.Pipe 上实现的假提权服务，用于无权限、无 socket 测试。
type fakeHelper struct {
	mu sync.Mutex
	// version 与 protoVersion 是 ping/version 的返回值。
	version      string
	protoVersion uint16
	// delay 是回复前的延迟，用于超时用例。
	delay time.Duration
	// failures 按 op 注入失败信封。
	failures map[string]proto.Response
	// ops 记录收到的操作名，按顺序。
	ops []string
	// lastStart 是最近一次 startCore 请求。
	lastStart proto.StartCoreRequest
	// closeAfter 表示回复后关闭连接，用于断线用例。
	closeAfter bool
}

// newFakeHelper 创建假服务并返回一个可注入的拨号函数。
func newFakeHelper(t *testing.T) (*fakeHelper, dialFunc) {
	t.Helper()

	h := &fakeHelper{
		version:      "0.1.0",
		protoVersion: proto.Version,
		failures:     map[string]proto.Response{},
	}
	dialFn := func(ctx context.Context, _ string) (net.Conn, error) {
		clientConn, serverConn := net.Pipe()
		go h.serve(serverConn)
		return clientConn, nil
	}
	return h, dialFn
}

// serve 循环处理一个连接上的请求。
func (h *fakeHelper) serve(conn net.Conn) {
	defer func() { _ = conn.Close() }()
	for {
		id, op, body, err := proto.ReadRequest(conn)
		if err != nil {
			return
		}
		h.mu.Lock()
		h.ops = append(h.ops, op)
		delay := h.delay
		failure, injected := h.failures[op]
		h.mu.Unlock()

		if delay > 0 {
			time.Sleep(delay)
		}
		var resp proto.Response
		if injected {
			resp = failure
		} else {
			resp = h.respond(op, body)
		}
		if err := proto.WriteResponse(conn, id, resp); err != nil {
			return
		}
		h.mu.Lock()
		closeAfter := h.closeAfter && op != proto.OpPing
		h.mu.Unlock()
		if closeAfter {
			return
		}
	}
}

// respond 生成成功响应。
func (h *fakeHelper) respond(op string, body json.RawMessage) proto.Response {
	h.mu.Lock()
	defer h.mu.Unlock()

	switch op {
	case proto.OpPing:
		return proto.Success(proto.PingResponse{Version: h.version, Proto: h.protoVersion})
	case proto.OpVersion:
		return proto.Success(proto.VersionResponse{
			Version: h.version, Proto: h.protoVersion, InstalledAt: "2026-11-17T01:00:00Z",
		})
	case proto.OpStatus:
		return proto.Success(proto.StatusResponse{
			Service: proto.ServiceInfo{Running: true, Version: h.version, Proto: h.protoVersion},
			Core:    proto.CoreInfo{Running: true, PID: 4242, Config: "/tmp/clash-verge.yaml"},
		})
	case proto.OpStartCore:
		var req proto.StartCoreRequest
		_ = json.Unmarshal(body, &req)
		h.lastStart = req
		return proto.Success(proto.StartCoreResponse{PID: 4242, Version: h.version})
	case proto.OpStopCore:
		return proto.Success(proto.StopCoreResponse{Stopped: true})
	case proto.OpReplaceCore:
		return proto.Success(proto.ReplaceCoreResponse{Reloaded: true})
	case proto.OpSetProxy:
		return proto.Success(proto.SetProxyResponse{Applied: true})
	case proto.OpClearProxy:
		return proto.Success(proto.ClearProxyResponse{Cleared: true})
	default:
		return proto.Failure(proto.CodeInvalidRequest, "未知操作")
	}
}

// startRequest 构造一个合法的 startCore 请求。
func startRequest() proto.StartCoreRequest {
	return proto.StartCoreRequest{
		AppPath:    "/opt/myclash",
		ConfigPath: "/tmp/clash-verge.yaml",
		SocketPath: "/tmp/core.sock",
		LogPath:    "/tmp/core.log",
		Secret:     "0123456789abcdef",
		Mode:       "service",
	}
}

func TestClient_HandshakeAndStatus(t *testing.T) {
	t.Parallel()

	helper, dialFn := newFakeHelper(t)
	c := NewWithOptions(Options{Dial: dialFn})
	defer func() { _ = c.Close() }()

	status, err := c.Status(context.Background())
	if err != nil {
		t.Fatalf("Status: %v", err)
	}
	if !status.Service.Running || status.Core.PID != 4242 {
		t.Fatalf("status = %+v", status)
	}
	version, protoVersion, ok := c.Negotiated()
	if !ok || version != helper.version || protoVersion != proto.Version {
		t.Fatalf("握手结果 = %q/%d/%v", version, protoVersion, ok)
	}
	// 握手只做一次 ping：后续请求复用同一连接。
	if got := len(helper.ops); got != 2 {
		t.Fatalf("请求次数 = %d, want 2（ping + status）：%v", got, helper.ops)
	}
}

func TestClient_ProtoMismatchIsConflict(t *testing.T) {
	t.Parallel()

	helper, dialFn := newFakeHelper(t)
	helper.protoVersion = 2
	c := NewWithOptions(Options{Dial: dialFn})
	defer func() { _ = c.Close() }()

	_, err := c.Ping(context.Background())
	if got := errs.KindOf(err); got != errs.KindConflict {
		t.Fatalf("KindOf = %q, want %q（%v）", got, errs.KindConflict, err)
	}
	var coded *proto.Error
	if !errors.As(err, &coded) || coded.Code != proto.CodeProtoMismatch {
		t.Fatalf("结果码未保留：%v", err)
	}
}

func TestClient_VersionMismatchBlocksMutatingOps(t *testing.T) {
	t.Parallel()

	helper, dialFn := newFakeHelper(t)
	c := NewWithOptions(Options{Dial: dialFn, ExpectVersion: "0.2.0"})
	defer func() { _ = c.Close() }()

	if _, err := c.Ping(context.Background()); err != nil {
		t.Fatalf("只读 ping 应可用: %v", err)
	}
	if !c.VersionMismatch() {
		t.Fatal("应记录版本不一致")
	}
	_, err := c.StartCore(context.Background(), startRequest())
	if got := errs.KindOf(err); got != errs.KindConflict {
		t.Fatalf("KindOf = %q, want %q（%v）", got, errs.KindConflict, err)
	}
	helper.mu.Lock()
	defer helper.mu.Unlock()
	for _, op := range helper.ops {
		if op == proto.OpStartCore {
			t.Fatal("版本不一致时不应把 startCore 发给服务")
		}
	}
}

func TestClient_TimeoutMapsToKindTimeout(t *testing.T) {
	t.Parallel()

	helper, dialFn := newFakeHelper(t)
	helper.delay = 200 * time.Millisecond
	c := NewWithOptions(Options{
		Dial: dialFn, RequestTimeout: 20 * time.Millisecond, HandshakeTimeout: 20 * time.Millisecond,
	})
	defer func() { _ = c.Close() }()

	_, err := c.Ping(context.Background())
	if got := errs.KindOf(err); got != errs.KindTimeout {
		t.Fatalf("KindOf = %q, want %q（%v）", got, errs.KindTimeout, err)
	}
}

func TestClient_ServerFailureCodeMapping(t *testing.T) {
	t.Parallel()

	helper, dialFn := newFakeHelper(t)
	helper.failures[proto.OpSetProxy] = proto.Failure(proto.CodePermission, "授权被取消")
	helper.failures[proto.OpStatus] = proto.Failure(proto.CodeNotInstalled, "未安装")
	c := NewWithOptions(Options{Dial: dialFn})
	defer func() { _ = c.Close() }()

	_, err := c.SetProxy(context.Background(), proto.SetProxyRequest{Host: "127.0.0.1", Port: 7897})
	if got := errs.KindOf(err); got != errs.KindNoPrivilege {
		t.Fatalf("setProxy KindOf = %q, want %q（%v）", got, errs.KindNoPrivilege, err)
	}
	_, err = c.Status(context.Background())
	if got := errs.KindOf(err); got != errs.KindServiceAbsent {
		t.Fatalf("status KindOf = %q, want %q（%v）", got, errs.KindServiceAbsent, err)
	}
}

func TestClient_ReconnectsAfterBrokenConnection(t *testing.T) {
	t.Parallel()

	helper, dialFn := newFakeHelper(t)
	helper.closeAfter = true
	c := NewWithOptions(Options{Dial: dialFn})
	defer func() { _ = c.Close() }()

	// 第一次请求成功后服务端关闭连接，下一次调用应拨号重连。
	if _, err := c.Status(context.Background()); err != nil {
		t.Fatalf("首次 Status: %v", err)
	}
	if _, err := c.Status(context.Background()); err != nil {
		t.Fatalf("重连后 Status: %v", err)
	}
	if got := len(helper.ops); got != 4 {
		t.Fatalf("请求次数 = %d, want 4（两次 ping + 两次 status）：%v", got, helper.ops)
	}
}

func TestClient_ConcurrentRequestsKeepResponsesMatched(t *testing.T) {
	t.Parallel()

	_, dialFn := newFakeHelper(t)
	c := NewWithOptions(Options{Dial: dialFn})
	defer func() { _ = c.Close() }()
	// 先握手，避免并发测试把握手也算进在途请求。
	if _, err := c.Ping(context.Background()); err != nil {
		t.Fatalf("Ping: %v", err)
	}

	const n = 16
	var wg sync.WaitGroup
	errsCh := make(chan error, n)
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			status, err := c.Status(context.Background())
			if err != nil {
				errsCh <- err
				return
			}
			if status.Core.PID != 4242 {
				errsCh <- fmt.Errorf("响应错配: %+v", status)
			}
		}()
	}
	wg.Wait()
	close(errsCh)
	for err := range errsCh {
		t.Fatalf("并发请求失败: %v", err)
	}
}

func TestClient_CloseThenCallFails(t *testing.T) {
	t.Parallel()

	_, dialFn := newFakeHelper(t)
	c := NewWithOptions(Options{Dial: dialFn})
	if _, err := c.Ping(context.Background()); err != nil {
		t.Fatalf("Ping: %v", err)
	}
	if err := c.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	_, err := c.Status(context.Background())
	if got := errs.KindOf(err); got != errs.KindServiceAbsent {
		t.Fatalf("Close 后 KindOf = %q, want %q", got, errs.KindServiceAbsent)
	}
}

func TestClient_DialFailureIsServiceAbsent(t *testing.T) {
	t.Parallel()

	c := NewWithOptions(Options{Dial: func(context.Context, string) (net.Conn, error) {
		return nil, errors.New("no such file")
	}})
	defer func() { _ = c.Close() }()

	_, err := c.Ping(context.Background())
	if got := errs.KindOf(err); got != errs.KindServiceAbsent {
		t.Fatalf("KindOf = %q, want %q（%v）", got, errs.KindServiceAbsent, err)
	}
}

func TestClient_StartCorePassesRequestThrough(t *testing.T) {
	t.Parallel()

	helper, dialFn := newFakeHelper(t)
	c := NewWithOptions(Options{Dial: dialFn})
	defer func() { _ = c.Close() }()

	resp, err := c.StartCore(context.Background(), startRequest())
	if err != nil {
		t.Fatalf("StartCore: %v", err)
	}
	if resp.PID != 4242 {
		t.Fatalf("PID = %d", resp.PID)
	}
	if helper.lastStart.Secret != "0123456789abcdef" || helper.lastStart.Mode != "service" {
		t.Fatalf("请求未透传：%+v", helper.lastStart)
	}
}

func TestClient_CloseIdempotent(t *testing.T) {
	t.Parallel()

	c := NewWithOptions(Options{Dial: func(context.Context, string) (net.Conn, error) {
		return nil, errors.New("unused")
	}})
	if err := c.Close(); err != nil {
		t.Fatalf("首次 Close: %v", err)
	}
	if err := c.Close(); err != nil {
		t.Fatalf("重复 Close: %v", err)
	}
}
