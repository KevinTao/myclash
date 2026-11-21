package server

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/myclash/myclash/internal/errs"
	"github.com/myclash/myclash/internal/net/sysproxy"
	"github.com/myclash/myclash/internal/privilege/proto"
)

// fakeProxy 是可注入的系统代理管理器。
type fakeProxy struct {
	enabled bool
	cfg     sysproxy.Config
	err     error
	calls   int
}

// Enable 记录写入的系统代理。
func (p *fakeProxy) Enable(_ context.Context, cfg sysproxy.Config) error {
	p.calls++
	if p.err != nil {
		return p.err
	}
	p.enabled = true
	p.cfg = cfg
	return nil
}

// Disable 记录关闭。
func (p *fakeProxy) Disable(context.Context) error {
	p.calls++
	if p.err != nil {
		return p.err
	}
	p.enabled = false
	return nil
}

// Current 返回当前系统代理。
func (p *fakeProxy) Current(context.Context) (sysproxy.Status, error) {
	return sysproxy.Status{Enabled: p.enabled, Host: p.cfg.Host, Port: p.cfg.Port}, nil
}

// newHandler 创建带假依赖的分发器。
func newHandler(t *testing.T) (*handler, *fakeProxy) {
	t.Helper()

	dataDir := shortTempDir(t)
	rec := testRecord(t, dataDir)
	proxy := &fakeProxy{}
	sup := NewSupervisor(rec, SupervisorOptions{
		Spawn: func(context.Context, LaunchSpec) (child, error) {
			return &fakeChild{pid: 9000, done: make(chan struct{})}, nil
		},
		Probe:     func(context.Context, string) error { return nil },
		Procs:     &fakeProcs{alive: map[int]bool{}, cmdline: map[int]string{}},
		StatePath: filepath.Join(dataDir, "state.json"),
	})
	return &handler{rec: rec, sup: sup, proxy: proxy, opsMu: newKernelOps()}, proxy
}

// mustJSON 把请求编码成 body。
func mustJSON(t *testing.T, v any) json.RawMessage {
	t.Helper()
	data, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}
	return data
}

func TestHandler_UnknownOp(t *testing.T) {
	t.Parallel()

	h, _ := newHandler(t)
	resp := h.dispatch(context.Background(), "exec", nil)
	if resp.OK || resp.Code != proto.CodeInvalidRequest {
		t.Fatalf("resp = %+v", resp)
	}
}

func TestHandler_PingVersionStatus(t *testing.T) {
	t.Parallel()

	h, _ := newHandler(t)
	for _, op := range []string{proto.OpPing, proto.OpVersion, proto.OpStatus} {
		resp := h.dispatch(context.Background(), op, nil)
		if !resp.OK {
			t.Fatalf("%s: %+v", op, resp)
		}
	}
	var status proto.StatusResponse
	if err := h.dispatch(context.Background(), proto.OpStatus, nil).Decode(&status); err != nil {
		t.Fatalf("Decode: %v", err)
	}
	if !status.Service.Running || status.Service.Version != h.rec.Version {
		t.Fatalf("status = %+v", status)
	}
}

func TestHandler_StartCoreRejectsBadFields(t *testing.T) {
	t.Parallel()

	h, _ := newHandler(t)
	bad := map[string]proto.StartCoreRequest{
		"相对路径": {AppPath: "rel", ConfigPath: "/x/clash-verge.yaml",
			SocketPath: "/x/core.sock", LogPath: "/x/core.log", Secret: "0123456789abcdef"},
		"secret 太短": {AppPath: "/x/app", ConfigPath: "/x/clash-verge.yaml",
			SocketPath: "/x/core.sock", LogPath: "/x/core.log", Secret: "short"},
	}
	for name, req := range bad {
		resp := h.dispatch(context.Background(), proto.OpStartCore, mustJSON(t, req))
		if resp.OK || resp.Code != proto.CodeInvalidRequest {
			t.Fatalf("%s: %+v", name, resp)
		}
	}
}

func TestHandler_StartCoreSucceeds(t *testing.T) {
	t.Parallel()

	h, _ := newHandler(t)
	req := proto.StartCoreRequest{
		AppPath:    h.rec.AppPath,
		ConfigPath: filepath.Join(h.rec.DataDir, "clash-verge.yaml"),
		SocketPath: filepath.Join(h.rec.DataDir, "core.sock"),
		LogPath:    filepath.Join(h.rec.DataDir, "core.log"),
		Secret:     "0123456789abcdef",
	}
	resp := h.dispatch(context.Background(), proto.OpStartCore, mustJSON(t, req))
	if !resp.OK {
		t.Fatalf("StartCore: %+v", resp)
	}
	stop := h.dispatch(context.Background(), proto.OpStopCore, nil)
	if !stop.OK {
		t.Fatalf("StopCore: %+v", stop)
	}
}

func TestHandler_StopCoreBusy(t *testing.T) {
	t.Parallel()

	h, _ := newHandler(t)
	h.opsMu.tryLock()
	defer h.opsMu.unlock()
	for _, op := range []string{proto.OpStartCore, proto.OpStopCore, proto.OpReplaceCore} {
		resp := h.dispatch(context.Background(), op, mustJSON(t, proto.StartCoreRequest{
			AppPath: h.rec.AppPath, ConfigPath: filepath.Join(h.rec.DataDir, "clash-verge.yaml"),
			SocketPath: filepath.Join(h.rec.DataDir, "core.sock"),
			LogPath:    filepath.Join(h.rec.DataDir, "core.log"), Secret: "0123456789abcdef",
		}))
		if resp.Code != proto.CodeBusy {
			t.Fatalf("%s: %+v", op, resp)
		}
	}
}

func TestHandler_SetProxyAndClear(t *testing.T) {
	t.Parallel()

	h, proxy := newHandler(t)
	req := proto.SetProxyRequest{Host: "127.0.0.1", Port: 7897, Bypass: []string{"localhost"}}
	resp := h.dispatch(context.Background(), proto.OpSetProxy, mustJSON(t, req))
	if !resp.OK || !proxy.enabled || proxy.cfg.Port != 7897 {
		t.Fatalf("resp = %+v, proxy = %+v", resp, proxy)
	}
	resp = h.dispatch(context.Background(), proto.OpClearProxy, nil)
	if !resp.OK || proxy.enabled {
		t.Fatalf("clear resp = %+v, proxy = %+v", resp, proxy)
	}
}

func TestHandler_SetProxyRejectsPAC(t *testing.T) {
	t.Parallel()

	h, _ := newHandler(t)
	req := proto.SetProxyRequest{PAC: "http://127.0.0.1:7890/pac"}
	resp := h.dispatch(context.Background(), proto.OpSetProxy, mustJSON(t, req))
	if resp.Code != proto.CodeUnsupported {
		t.Fatalf("resp = %+v, want unsupported", resp)
	}
}

func TestHandler_SetProxyErrorMapping(t *testing.T) {
	t.Parallel()

	h, proxy := newHandler(t)
	proxy.err = errs.Wrap(errs.KindNoPrivilege, "写入系统代理", errors.New("denied"))
	resp := h.dispatch(context.Background(), proto.OpSetProxy, mustJSON(t, proto.SetProxyRequest{
		Host: "127.0.0.1", Port: 7897,
	}))
	if resp.Code != proto.CodePermission {
		t.Fatalf("resp = %+v, want permission", resp)
	}
}

func TestHandler_ReplaceCoreWhenNotRunning(t *testing.T) {
	t.Parallel()

	h, _ := newHandler(t)
	resp := h.dispatch(context.Background(), proto.OpReplaceCore, mustJSON(t, proto.ReplaceCoreRequest{
		ConfigPath: filepath.Join(h.rec.DataDir, "clash-verge.yaml"),
	}))
	if resp.Code != proto.CodeCoreNotRunning {
		t.Fatalf("resp = %+v, want coreNotRunning", resp)
	}
}

func TestFailureOf_MapsKinds(t *testing.T) {
	t.Parallel()

	cases := map[error]proto.Code{
		errs.Wrap(errs.KindUnsupported, "x", errors.New("no")):   proto.CodeUnsupported,
		errs.Wrap(errs.KindNoPrivilege, "x", errors.New("no")):   proto.CodePermission,
		errs.Wrap(errs.KindInvalidConfig, "x", errors.New("no")): proto.CodeInvalidRequest,
		errs.Wrap(errs.KindTimeout, "x", errors.New("no")):       proto.CodeTimeout,
		errs.Wrap(errs.KindConflict, "x", errors.New("no")):      proto.CodeBusy,
		errors.New("boom"): proto.CodeInternal,
	}
	for err, want := range cases {
		if got := failureOf(err); got.Code != want {
			t.Fatalf("failureOf(%v).Code = %q, want %q", err, got.Code, want)
		}
	}
	if got := failureOf(proto.AsError("op", proto.CodePermission, "拒绝")); got.Code != proto.CodePermission {
		t.Fatalf("结果码未透传：%+v", got)
	}
}

func TestTimeoutFor(t *testing.T) {
	t.Parallel()

	if got := timeoutFor(proto.OpStartCore); got < 90*time.Second {
		t.Fatalf("startCore 超时 = %v", got)
	}
	if got := timeoutFor(proto.OpStatus); got != 2*time.Second {
		t.Fatalf("status 超时 = %v", got)
	}
	if got := timeoutFor(proto.OpStopCore); got != 15*time.Second {
		t.Fatalf("stopCore 超时 = %v", got)
	}
	if got := timeoutFor(proto.OpSetProxy); got != 10*time.Second {
		t.Fatalf("setProxy 超时 = %v", got)
	}
}

func TestService_CloseIsIdempotent(t *testing.T) {
	t.Parallel()

	dataDir := shortTempDir(t)
	rec := testRecord(t, dataDir)
	svc := NewService(Options{Record: rec, SocketPath: filepath.Join(dataDir, "helper.sock")})
	if err := svc.Close(); err != nil {
		t.Fatalf("首次 Close: %v", err)
	}
	if err := svc.Close(); err != nil {
		t.Fatalf("重复 Close: %v", err)
	}
	if !strings.Contains(svc.SocketPath(), "helper.sock") {
		t.Fatalf("SocketPath = %q", svc.SocketPath())
	}
}
