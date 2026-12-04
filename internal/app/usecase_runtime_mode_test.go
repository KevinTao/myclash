package app

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/myclash/myclash/internal/config/profiles"
	"github.com/myclash/myclash/internal/config/uistate"
	"github.com/myclash/myclash/internal/config/verge"
	"github.com/myclash/myclash/internal/errs"
	"github.com/myclash/myclash/internal/privilege/install"
	"github.com/myclash/myclash/internal/privilege/proto"
)

// fakePrivilege 是应用层看到的提权服务替身。
type fakePrivilege struct {
	mu           sync.Mutex
	version      string
	protoVersion uint16
	pingErr      error
	startErr     error
	stopCalls    int
	starts       []proto.StartCoreRequest
	replaces     []string
	setProxyReqs []proto.SetProxyRequest
	clears       int
}

// Ping 返回预设的握手结果。
func (f *fakePrivilege) Ping(context.Context) (proto.PingResponse, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.pingErr != nil {
		return proto.PingResponse{}, f.pingErr
	}
	return proto.PingResponse{Version: f.version, Proto: f.protoVersion}, nil
}

// Status 返回固定状态。
func (f *fakePrivilege) Status(context.Context) (proto.StatusResponse, error) {
	return proto.StatusResponse{}, nil
}

// StartCore 记录启动请求。
func (f *fakePrivilege) StartCore(_ context.Context, req proto.StartCoreRequest) (proto.StartCoreResponse, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.starts = append(f.starts, req)
	if f.startErr != nil {
		return proto.StartCoreResponse{}, f.startErr
	}
	return proto.StartCoreResponse{PID: 4242, Version: f.version}, nil
}

// StopCore 记录停止次数。
func (f *fakePrivilege) StopCore(context.Context) (proto.StopCoreResponse, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.stopCalls++
	return proto.StopCoreResponse{Stopped: true}, nil
}

// ReplaceCore 记录热加载。
func (f *fakePrivilege) ReplaceCore(_ context.Context, path string) (proto.ReplaceCoreResponse, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.replaces = append(f.replaces, path)
	return proto.ReplaceCoreResponse{Reloaded: true}, nil
}

// SetProxy 记录请求并返回成功。
func (f *fakePrivilege) SetProxy(_ context.Context, req proto.SetProxyRequest) (proto.SetProxyResponse, error) {
	f.mu.Lock()
	f.setProxyReqs = append(f.setProxyReqs, req)
	f.mu.Unlock()
	return proto.SetProxyResponse{Applied: true}, nil
}

// ClearProxy 记录调用并返回成功。
func (f *fakePrivilege) ClearProxy(context.Context) (proto.ClearProxyResponse, error) {
	f.mu.Lock()
	f.clears++
	f.mu.Unlock()
	return proto.ClearProxyResponse{Cleared: true}, nil
}

// 设置错误需要加锁，测试用 helper 统一处理。
func (f *fakePrivilege) setPingErr(err error) {
	f.mu.Lock()
	f.pingErr = err
	f.mu.Unlock()
}

// Close 关闭服务客户端。
func (f *fakePrivilege) Close() error { return nil }

// setProxyCount 返回经服务写入系统代理的次数。
func (f *fakePrivilege) setProxyCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.setProxyReqs)
}

// stopCount 返回停止次数。
func (f *fakePrivilege) stopCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.stopCalls
}

// runtimeModeFixture 是运行模式测试的完整环境。
type runtimeModeFixture struct {
	app      *App
	dir      string
	embed    *fakeEngine
	embedCli *fakeKernelClient
	service  *fakeEngine
	svcCli   *fakeKernelClient
	priv     *fakePrivilege
	prober   *fakeProber
	notify   *notificationRecorder
}

// newRuntimeModeFixture 建一个已运行进程内内核的应用。
func newRuntimeModeFixture(t *testing.T) *runtimeModeFixture {
	t.Helper()

	f := &runtimeModeFixture{dir: t.TempDir()}
	f.app = newTestApp()
	f.app.SetExpectedVersion("0.1.0")
	f.app.SetDataDir(f.dir)

	f.embed = &fakeEngine{}
	f.embedCli = &fakeKernelClient{proxies: sampleProxies()}
	f.service = &fakeEngine{}
	f.svcCli = &fakeKernelClient{proxies: sampleProxies()}
	f.priv = &fakePrivilege{version: "0.1.0", protoVersion: proto.Version}
	f.prober = &fakeProber{status: install.Status{Installed: true, Running: true, Version: "0.1.0"}}
	f.notify = &notificationRecorder{}

	f.app.SetKernel(f.embed, f.embedCli, DefaultMixedPort)
	f.app.SetServiceKernel(f.service, f.svcCli)
	f.app.SetServiceClient(f.priv)
	f.app.SetServiceProber(f.prober)
	f.app.SetNotifyFunc(f.notify.record)

	f.app.startKernelForItem(profiles.Item{}, []byte("mixed-port: 7897\nproxies: []\n"))
	waitKernelReadyPhase(t, f.app)
	// 先于 TempDir 清理执行：等后台内核/降级流程落定，避免清理与写文件竞争。
	t.Cleanup(func() { waitKernelSettled(t, f.app) })
	return f
}

// waitKernelReadyPhase 等待内核进入 Ready。
func waitKernelReadyPhase(t *testing.T, a *App) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		a.flush()
		if a.Snapshot().Run.Phase == PhaseReady {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("等待内核就绪超时：%+v", a.Snapshot().Run)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// waitMode 等待实际模式与降级状态满足条件。
func waitRuntimeMode(t *testing.T, a *App, actual string, degraded bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		a.flush()
		if a.ModeActual() == actual && a.ModeDegraded() == degraded {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("等待模式超时：actual=%q degraded=%v reason=%q",
				a.ModeActual(), a.ModeDegraded(), a.ModeReason())
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func TestSwitchRuntimeMode_ToServiceSucceeds(t *testing.T) {
	t.Parallel()

	f := newRuntimeModeFixture(t)
	if err := f.app.switchRuntimeMode(context.Background(), ModeService); err != nil {
		t.Fatalf("switchRuntimeMode: %v", err)
	}
	f.app.flush()
	if got := f.app.ModeActual(); got != ModeService {
		t.Fatalf("ModeActual = %q", got)
	}
	if f.app.ModeDegraded() {
		t.Fatal("切换成功不应标记降级")
	}
	if !f.service.started {
		t.Fatal("服务模式引擎未被启动")
	}
	if f.app.kernelClient != f.svcCli {
		t.Fatal("激活的 REST 客户端未切换到服务模式")
	}
	if !f.app.Snapshot().System.Mode.Degraded &&
		f.app.Snapshot().System.Mode.Actual != ModeService {
		t.Fatalf("快照模式 = %+v", f.app.Snapshot().System.Mode)
	}
	// 偏好已持久化。
	st, err := uistate.Load(uistate.Path(f.dir))
	if err != nil {
		t.Fatalf("读取 ui_state: %v", err)
	}
	if st.System.Mode != uistate.SystemModeService {
		t.Fatalf("持久化模式 = %q", st.System.Mode)
	}
}

func TestSwitchRuntimeMode_BackToEmbeddedStopsServiceCore(t *testing.T) {
	t.Parallel()

	f := newRuntimeModeFixture(t)
	if err := f.app.switchRuntimeMode(context.Background(), ModeService); err != nil {
		t.Fatalf("切服务模式: %v", err)
	}
	if err := f.app.switchRuntimeMode(context.Background(), ModeEmbedded); err != nil {
		t.Fatalf("切回进程内: %v", err)
	}
	if got := f.app.ModeActual(); got != ModeEmbedded {
		t.Fatalf("ModeActual = %q", got)
	}
	if f.priv.stopCount() == 0 {
		t.Fatal("切回进程内应请求停止服务模式内核")
	}
	if f.app.kernelClient != f.embedCli {
		t.Fatal("激活的 REST 客户端未切回进程内")
	}
}

func TestSwitchRuntimeMode_ServiceUnavailableDegrades(t *testing.T) {
	t.Parallel()

	f := newRuntimeModeFixture(t)
	cfg := verge.Default()
	cfg.EnableTunMode = true
	if err := verge.Save(verge.Path(f.dir), cfg); err != nil {
		t.Fatalf("写 verge: %v", err)
	}
	f.priv.setPingErr(errs.Wrap(errs.KindServiceAbsent, "ping", errors.New("no service")))

	err := f.app.switchRuntimeMode(context.Background(), ModeService)
	if err == nil {
		t.Fatal("服务不可用应返回错误")
	}
	waitRuntimeMode(t, f.app, ModeEmbedded, true)
	if got := f.app.ModeReason(); got != DegradeNotRunning {
		t.Fatalf("降级原因 = %q", got)
	}
	if got := f.app.ModePreference(); got != ModeService {
		t.Fatalf("偏好应保留 service，得到 %q", got)
	}
	// 降级必须关闭 TUN 偏好。
	saved, err := verge.Load(verge.Path(f.dir))
	if err != nil {
		t.Fatalf("读 verge: %v", err)
	}
	if saved.EnableTunMode {
		t.Fatal("降级后 TUN 偏好未关闭")
	}
	if len(f.app.Failures()) == 0 {
		t.Fatal("降级应写入失败项")
	}
	if len(f.notify.list()) == 0 {
		t.Fatal("降级应发一次通知")
	}
}

func TestSwitchRuntimeMode_CoreStartFailureDegrades(t *testing.T) {
	t.Parallel()

	f := newRuntimeModeFixture(t)
	f.service.err = errors.New("exec failed")
	err := f.app.switchRuntimeMode(context.Background(), ModeService)
	if err == nil {
		t.Fatal("服务模式内核启动失败应返回错误")
	}
	waitRuntimeMode(t, f.app, ModeEmbedded, true)
	if got := f.app.ModeReason(); got != DegradeCoreStartFailed {
		t.Fatalf("降级原因 = %q", got)
	}
	if len(f.app.Failures()) == 0 {
		t.Fatal("内核启动失败应写入失败项")
	}
	// 降级后进程内内核应恢复可用。
	waitKernelReadyPhase(t, f.app)
	if f.app.kernelClient != f.embedCli {
		t.Fatal("降级后应使用进程内内核")
	}
}

func TestCheckServiceHealth_TwoFailuresDegrade(t *testing.T) {
	t.Parallel()

	f := newRuntimeModeFixture(t)
	if err := f.app.switchRuntimeMode(context.Background(), ModeService); err != nil {
		t.Fatalf("切服务模式: %v", err)
	}
	f.priv.setPingErr(errs.Wrap(errs.KindTimeout, "ping", errors.New("timeout")))

	f.app.CheckServiceHealth(context.Background())
	if f.app.ModeDegraded() {
		t.Fatal("一次失败不应降级")
	}
	f.app.CheckServiceHealth(context.Background())
	waitRuntimeMode(t, f.app, ModeEmbedded, true)
	if got := f.app.ModeReason(); got != DegradeTimeout {
		t.Fatalf("降级原因 = %q", got)
	}
	waitKernelReadyPhase(t, f.app)
}

func TestCheckServiceHealth_ResetsOnSuccess(t *testing.T) {
	t.Parallel()

	f := newRuntimeModeFixture(t)
	if err := f.app.switchRuntimeMode(context.Background(), ModeService); err != nil {
		t.Fatalf("切服务模式: %v", err)
	}
	f.priv.setPingErr(errs.Wrap(errs.KindTimeout, "ping", errors.New("timeout")))
	f.app.CheckServiceHealth(context.Background())
	f.priv.setPingErr(nil)
	f.app.CheckServiceHealth(context.Background())
	f.priv.setPingErr(errs.Wrap(errs.KindTimeout, "ping", errors.New("timeout")))
	f.app.CheckServiceHealth(context.Background())
	if f.app.ModeDegraded() {
		t.Fatal("中间成功应清零连续失败计数")
	}
}

func TestTryRecoverRuntimeMode_ReturnsToService(t *testing.T) {
	t.Parallel()

	f := newRuntimeModeFixture(t)
	f.priv.setPingErr(errs.Wrap(errs.KindServiceAbsent, "ping", errors.New("no service")))
	if err := f.app.switchRuntimeMode(context.Background(), ModeService); err == nil {
		t.Fatal("服务不可用应失败")
	}
	waitRuntimeMode(t, f.app, ModeEmbedded, true)
	waitKernelReadyPhase(t, f.app)

	// 服务恢复：自动回到服务模式。
	f.priv.setPingErr(nil)
	f.prober.setStatus(install.Status{Installed: true, Running: true, Version: "0.1.0"})
	f.app.TryRecoverRuntimeMode(context.Background())
	waitRuntimeMode(t, f.app, ModeService, false)
	if f.app.ModeReason() != "" {
		t.Fatalf("恢复后仍保留降级原因 %q", f.app.ModeReason())
	}
}

func TestRestoreRuntimeMode_PreferenceServiceUnavailableFallsBack(t *testing.T) {
	t.Parallel()

	f := newRuntimeModeFixture(t)
	cfg := verge.Default()
	cfg.EnableTunMode = true
	if err := verge.Save(verge.Path(f.dir), cfg); err != nil {
		t.Fatalf("写 verge.yaml: %v", err)
	}
	state := uistate.Default()
	state.System.Mode = uistate.SystemModeService
	if err := uistate.Save(uistate.Path(f.dir), state); err != nil {
		t.Fatalf("写 ui_state: %v", err)
	}
	// 重新载入偏好并模拟服务不可用。
	f.app.SetDataDir(f.dir)
	f.priv.setPingErr(errs.Wrap(errs.KindServiceAbsent, "ping", errors.New("no service")))

	f.app.RestoreRuntimeMode(context.Background())
	if got := f.app.ModeActual(); got != ModeEmbedded {
		t.Fatalf("ModeActual = %q", got)
	}
	if !f.app.ModeDegraded() || f.app.ModeReason() != DegradeNotRunning {
		t.Fatalf("降级状态 = %v/%q", f.app.ModeDegraded(), f.app.ModeReason())
	}
	if got := f.app.ModePreference(); got != ModeService {
		t.Fatalf("偏好应保留 service，得到 %q", got)
	}
}

func TestRestoreRuntimeMode_TunOffResetsServicePreferenceToEmbedded(t *testing.T) {
	t.Parallel()

	f := newRuntimeModeFixture(t)
	state := uistate.Default()
	state.System.Mode = uistate.SystemModeService
	if err := uistate.Save(uistate.Path(f.dir), state); err != nil {
		t.Fatalf("写 ui_state: %v", err)
	}
	f.app.SetDataDir(f.dir)
	f.priv.setPingErr(errs.Wrap(errs.KindServiceAbsent, "ping", errors.New("no service")))

	f.app.RestoreRuntimeMode(context.Background())
	if got := f.app.ModeActual(); got != ModeEmbedded {
		t.Fatalf("未开 TUN 时应停留在进程内模式，ModeActual = %q", got)
	}
	if got := f.app.ModePreference(); got != ModeEmbedded {
		t.Fatalf("未开 TUN 时偏好应回到 embedded，ModePreference = %q", got)
	}
	if f.app.ModeDegraded() {
		t.Fatalf("未开 TUN 时不应触发降级：reason=%q", f.app.ModeReason())
	}
	if len(f.notify.list()) != 0 {
		t.Fatalf("未开 TUN 时不应发降级系统通知：%v", f.notify.list())
	}
}

func TestRestoreRuntimeMode_PreferenceEmbedded(t *testing.T) {
	t.Parallel()

	f := newRuntimeModeFixture(t)
	f.app.RestoreRuntimeMode(context.Background())
	if f.app.ModeActual() != ModeEmbedded || f.app.ModeDegraded() {
		t.Fatalf("模式 = %q/%v", f.app.ModeActual(), f.app.ModeDegraded())
	}
}

func TestSwitchRuntimeMode_SingleFlight(t *testing.T) {
	t.Parallel()

	f := newRuntimeModeFixture(t)
	if !f.app.beginModeSwitch() {
		t.Fatal("首次应取得令牌")
	}
	err := f.app.switchRuntimeMode(context.Background(), ModeService)
	if !errors.Is(err, ErrModeBusy) {
		t.Fatalf("err = %v, want ErrModeBusy", err)
	}
	f.app.endModeSwitch()
}

func TestSwitchRuntimeMode_RejectsUnknownPreference(t *testing.T) {
	t.Parallel()

	f := newRuntimeModeFixture(t)
	err := f.app.switchRuntimeMode(context.Background(), "quantum")
	if errs.KindOf(err) != errs.KindInvalidConfig {
		t.Fatalf("KindOf = %q（%v）", errs.KindOf(err), err)
	}
	if f.app.ModePreference() != ModeEmbedded {
		t.Fatalf("偏好被非法值改写：%q", f.app.ModePreference())
	}
}

func TestStopRuntime_UsesActiveEngine(t *testing.T) {
	t.Parallel()

	f := newRuntimeModeFixture(t)
	if err := f.app.switchRuntimeMode(context.Background(), ModeService); err != nil {
		t.Fatalf("切服务模式: %v", err)
	}
	serviceStops := f.service.stops
	f.app.stopRuntime()
	if f.service.stops <= serviceStops {
		t.Fatal("服务模式下 stopRuntime 应停止服务模式内核")
	}
	if f.embed.stops == 0 {
		// 切换过程中旧引擎已停止过一次，这里只要求服务模式引擎被停止。
		t.Log("进程内引擎未在 stopRuntime 中停止（符合预期）")
	}
}

func TestCheckServiceHealth_IgnoresEmbeddedMode(t *testing.T) {
	t.Parallel()

	f := newRuntimeModeFixture(t)
	f.priv.setPingErr(errs.Wrap(errs.KindTimeout, "ping", errors.New("timeout")))
	f.app.CheckServiceHealth(context.Background())
	f.app.CheckServiceHealth(context.Background())
	if f.app.ModeDegraded() {
		t.Fatal("进程内模式不应触发服务降级")
	}
}
