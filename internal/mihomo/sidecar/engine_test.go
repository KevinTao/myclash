package sidecar

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"

	"github.com/myclash/myclash/internal/errs"
	mihomoclient "github.com/myclash/myclash/internal/mihomo/client"
	"github.com/myclash/myclash/internal/privilege/proto"
)

// fakeService 记录引擎发出的服务调用。
type fakeService struct {
	startReqs  []proto.StartCoreRequest
	starts     int
	stops      int
	replaces   []string
	startErr   error
	stopErr    error
	replaceErr error
}

// StartCore 记录启动请求。
func (f *fakeService) StartCore(_ context.Context, req proto.StartCoreRequest) (proto.StartCoreResponse, error) {
	f.starts++
	f.startReqs = append(f.startReqs, req)
	if f.startErr != nil {
		return proto.StartCoreResponse{}, f.startErr
	}
	return proto.StartCoreResponse{PID: 4242, Version: "0.1.0"}, nil
}

// StopCore 记录停止。
func (f *fakeService) StopCore(context.Context) (proto.StopCoreResponse, error) {
	f.stops++
	if f.stopErr != nil {
		return proto.StopCoreResponse{}, f.stopErr
	}
	return proto.StopCoreResponse{Stopped: true}, nil
}

// ReplaceCore 记录热加载。
func (f *fakeService) ReplaceCore(_ context.Context, path string) (proto.ReplaceCoreResponse, error) {
	f.replaces = append(f.replaces, path)
	if f.replaceErr != nil {
		return proto.ReplaceCoreResponse{}, f.replaceErr
	}
	return proto.ReplaceCoreResponse{Reloaded: true}, nil
}

// fakeREST 返回可控的内核状态。
type fakeREST struct {
	mode string
	err  error
}

// Configs 返回预设的内核配置。
func (f *fakeREST) Configs(context.Context) (mihomoclient.Configs, error) {
	if f.err != nil {
		return mihomoclient.Configs{}, f.err
	}
	return mihomoclient.Configs{Mode: f.mode, Tun: mihomoclient.TunConfig{Enable: true}}, nil
}

// engineFixture 组装引擎与假依赖。
type engineFixture struct {
	engine  *Engine
	svc     *fakeService
	rest    *fakeREST
	cfgPath string
	dir     string
}

// newEngine 创建指向临时目录的引擎。
func newEngine(t *testing.T) *engineFixture {
	t.Helper()

	dir := t.TempDir()
	f := &engineFixture{
		svc:     &fakeService{},
		rest:    &fakeREST{mode: "rule"},
		cfgPath: filepath.Join(dir, "clash-verge.yaml"),
		dir:     dir,
	}
	f.engine = New(Options{
		AppPath:    filepath.Join(dir, "MyClash"),
		ConfigPath: f.cfgPath,
		SocketPath: filepath.Join(dir, "core.sock"),
		LogPath:    filepath.Join(dir, "logs", "core.log"),
		Secret:     "0123456789abcdef",
		Service:    f.svc,
		REST:       func() RESTClient { return f.rest },
	})
	return f
}

func TestEngine_StartWritesConfigAndStartsCore(t *testing.T) {
	t.Parallel()

	f := newEngine(t)
	f.rest.mode = "global"
	cfg := []byte("mixed-port: 7897\nproxies: []\n")
	if err := f.engine.Start(context.Background(), cfg); err != nil {
		t.Fatalf("Start: %v", err)
	}
	data, err := os.ReadFile(f.cfgPath)
	if err != nil {
		t.Fatalf("读取运行配置: %v", err)
	}
	if !strings.Contains(string(data), "mixed-port: 7897") {
		t.Fatalf("运行配置未落盘：%s", data)
	}
	if f.svc.starts != 1 {
		t.Fatalf("StartCore 次数 = %d", f.svc.starts)
	}
	req := f.svc.startReqs[0]
	if req.ConfigPath != f.cfgPath || req.AppPath != f.engine.opts.AppPath ||
		req.Secret != f.engine.opts.Secret || req.Mode != "service" {
		t.Fatalf("启动请求 = %+v", req)
	}
	if got := f.engine.Mode(); got != "global" {
		t.Fatalf("Mode = %q, want global（应来自内核 REST）", got)
	}
}

func TestEngine_StartRejectsEmptyConfig(t *testing.T) {
	t.Parallel()

	f := newEngine(t)
	err := f.engine.Start(context.Background(), nil)
	if errs.KindOf(err) != errs.KindInvalidConfig {
		t.Fatalf("KindOf = %q（%v）", errs.KindOf(err), err)
	}
	if f.svc.starts != 0 {
		t.Fatal("空配置不应调用服务")
	}
}

func TestEngine_StartPropagatesServiceError(t *testing.T) {
	t.Parallel()

	f := newEngine(t)
	f.svc.startErr = errs.Wrap(errs.KindNoPrivilege, "startCore", errors.New("denied"))
	err := f.engine.Start(context.Background(), []byte("mixed-port: 7897\n"))
	if errs.KindOf(err) != errs.KindNoPrivilege {
		t.Fatalf("KindOf = %q（%v）", errs.KindOf(err), err)
	}
}

func TestEngine_StartRESTFailureIsCoreNotReady(t *testing.T) {
	t.Parallel()

	f := newEngine(t)
	f.rest.err = errors.New("socket refused")
	err := f.engine.Start(context.Background(), []byte("mixed-port: 7897\n"))
	if errs.KindOf(err) != errs.KindCoreNotReady {
		t.Fatalf("KindOf = %q（%v）", errs.KindOf(err), err)
	}
}

func TestEngine_StopDelegatesToService(t *testing.T) {
	t.Parallel()

	f := newEngine(t)
	if err := f.engine.Stop(context.Background()); err != nil {
		t.Fatalf("Stop: %v", err)
	}
	if f.svc.stops != 1 {
		t.Fatalf("StopCore 次数 = %d", f.svc.stops)
	}
	f.svc.stopErr = errs.Wrap(errs.KindServiceAbsent, "stopCore", errors.New("gone"))
	if err := f.engine.Stop(context.Background()); errs.KindOf(err) != errs.KindServiceAbsent {
		t.Fatalf("KindOf = %q（%v）", errs.KindOf(err), err)
	}
}

func TestEngine_SetModePatchesConfigAndReloads(t *testing.T) {
	t.Parallel()

	f := newEngine(t)
	cfg := []byte("mixed-port: 7897\nmode: rule\nlog-level: info\nproxies: []\n")
	if err := os.WriteFile(f.cfgPath, cfg, 0o600); err != nil {
		t.Fatalf("写入配置: %v", err)
	}
	if err := f.engine.SetMode("direct"); err != nil {
		t.Fatalf("SetMode: %v", err)
	}
	if len(f.svc.replaces) != 1 || f.svc.replaces[0] != f.cfgPath {
		t.Fatalf("ReplaceCore 调用 = %v", f.svc.replaces)
	}
	if got := f.engine.Mode(); got != "direct" {
		t.Fatalf("Mode = %q", got)
	}

	var doc map[string]any
	data, err := os.ReadFile(f.cfgPath)
	if err != nil {
		t.Fatalf("读取: %v", err)
	}
	if err := yaml.Unmarshal(data, &doc); err != nil {
		t.Fatalf("解析: %v", err)
	}
	if doc["mode"] != "direct" {
		t.Fatalf("mode = %v", doc["mode"])
	}
	if doc["mixed-port"] != 7897 || doc["log-level"] != "info" {
		t.Fatalf("其它键被破坏：%v", doc)
	}
}

func TestEngine_SetModeRejectsUnknownMode(t *testing.T) {
	t.Parallel()

	f := newEngine(t)
	err := f.engine.SetMode("script")
	if errs.KindOf(err) != errs.KindInvalidConfig {
		t.Fatalf("KindOf = %q（%v）", errs.KindOf(err), err)
	}
	if len(f.svc.replaces) != 0 {
		t.Fatal("非法模式不应触发重载")
	}
	if got := f.engine.Mode(); got != "rule" {
		t.Fatalf("Mode 应保持 rule，得到 %q", got)
	}
}

func TestEngine_SetModeReloadFailureKeepsMode(t *testing.T) {
	t.Parallel()

	f := newEngine(t)
	if err := os.WriteFile(f.cfgPath, []byte("mode: rule\n"), 0o600); err != nil {
		t.Fatalf("写入: %v", err)
	}
	f.svc.replaceErr = errs.Wrap(errs.KindCoreNotReady, "replaceCore", errors.New("gone"))
	if err := f.engine.SetMode("global"); err == nil {
		t.Fatal("重载失败应返回错误")
	}
	if got := f.engine.Mode(); got != "rule" {
		t.Fatalf("失败后 Mode 应为 rule，得到 %q", got)
	}
}

func TestEngine_SetModeMissingConfig(t *testing.T) {
	t.Parallel()

	f := newEngine(t)
	err := f.engine.SetMode("global")
	if errs.KindOf(err) != errs.KindInvalidConfig {
		t.Fatalf("KindOf = %q（%v）", errs.KindOf(err), err)
	}
}
