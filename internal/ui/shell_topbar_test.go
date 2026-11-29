package ui

import (
	"context"
	"testing"
	"time"

	mygoui "github.com/egoist/mygo/ui"

	"github.com/myclash/myclash/internal/app"
	"github.com/myclash/myclash/internal/mihomo/client"
	"github.com/myclash/myclash/internal/privilege/proto"
	"github.com/myclash/myclash/locales"
)

// uiFakeEngine 实现内核引擎的最小接口。
type uiFakeEngine struct {
	started bool
	err     error
}

// Start 记录启动。
func (f *uiFakeEngine) Start(context.Context, []byte) error {
	f.started = true
	return f.err
}

// Stop 实现停止。
func (f *uiFakeEngine) Stop(context.Context) error { return nil }

// SetMode 实现模式切换。
func (f *uiFakeEngine) SetMode(string) error { return nil }

// Mode 返回固定模式。
func (f *uiFakeEngine) Mode() string { return "rule" }

// uiFakeKernelClient 实现内核 REST 客户端的最小接口。
type uiFakeKernelClient struct{}

// Proxies 返回空代理表。
func (uiFakeKernelClient) Proxies(context.Context) (map[string]client.Proxy, error) {
	return nil, nil
}

// Select 忽略选择。
func (uiFakeKernelClient) Select(context.Context, string, string) error { return nil }

// Delay 返回固定延迟。
func (uiFakeKernelClient) Delay(context.Context, string, string, int) (int, error) {
	return 0, nil
}

// uiFakeService 实现提权服务客户端的最小接口。
type uiFakeService struct {
	version string
	pingErr error
}

// Ping 返回握手结果。
func (f *uiFakeService) Ping(context.Context) (proto.PingResponse, error) {
	if f.pingErr != nil {
		return proto.PingResponse{}, f.pingErr
	}
	return proto.PingResponse{Version: f.version, Proto: proto.Version}, nil
}

// Close 关闭服务客户端。
func (f *uiFakeService) Close() error { return nil }

// Status 返回空状态。
func (f *uiFakeService) Status(context.Context) (proto.StatusResponse, error) {
	return proto.StatusResponse{}, nil
}

// StartCore 返回成功。
func (f *uiFakeService) StartCore(context.Context, proto.StartCoreRequest) (proto.StartCoreResponse, error) {
	return proto.StartCoreResponse{PID: 1, Version: f.version}, nil
}

// StopCore 返回成功。
func (f *uiFakeService) StopCore(context.Context) (proto.StopCoreResponse, error) {
	return proto.StopCoreResponse{Stopped: true}, nil
}

// ReplaceCore 返回成功。
func (f *uiFakeService) ReplaceCore(context.Context, string) (proto.ReplaceCoreResponse, error) {
	return proto.ReplaceCoreResponse{Reloaded: true}, nil
}

// SetProxy 返回成功。
func (f *uiFakeService) SetProxy(context.Context, proto.SetProxyRequest) (proto.SetProxyResponse, error) {
	return proto.SetProxyResponse{Applied: true}, nil
}

// ClearProxy 返回成功。
func (f *uiFakeService) ClearProxy(context.Context) (proto.ClearProxyResponse, error) {
	return proto.ClearProxyResponse{Cleared: true}, nil
}

// topbarTester 用给定快照渲染外壳。
func topbarTester(t *testing.T, snap app.Snapshot) (*app.App, *mygoui.Tester) {
	t.Helper()
	a := app.NewWithState(snap)
	shell := New(a)
	return a, mygoui.NewTester(shell.View, 1180, 760)
}

func TestTopbar_DegradedBadgeFollowsRuntimeMode(t *testing.T) {
	snap := app.DefaultSnapshot()
	snap.Run.Phase = app.PhaseReady
	snap.System.Mode = app.ModeView{
		Preference: app.ModeService, Actual: app.ModeEmbedded,
		Degraded: true, DegradeReason: app.DegradeNotRunning,
	}
	_, tt := topbarTester(t, snap)
	if !tt.HasText(locales.CoreReady() + locales.ModeDegradedBadge()) {
		t.Fatalf("顶栏缺少降级徽标；文本 %q", tt.Texts())
	}

	healthy := app.DefaultSnapshot()
	healthy.Run.Phase = app.PhaseReady
	healthy.System.Mode = app.ModeView{Preference: app.ModeService, Actual: app.ModeService}
	_, tt = topbarTester(t, healthy)
	if tt.HasText(locales.CoreReady() + locales.ModeDegradedBadge()) {
		t.Fatal("未降级时不应出现降级徽标")
	}
}

func TestSettingsPage_ModeSegmentDisabledWithoutService(t *testing.T) {
	snap := app.DefaultSnapshot()
	a, tt := topbarTester(t, snap)
	if err := tt.Click(locales.NavSettings()); err != nil {
		t.Fatalf("打开设置: %v", err)
	}
	if !tt.HasText(locales.ModeLabel()) || !tt.HasText(locales.ModeEmbedded()) ||
		!tt.HasText(locales.ModeService()) {
		t.Fatalf("缺少运行模式分段；文本 %q", tt.Texts())
	}
	if !tt.HasText(locales.ModeServiceUnavailableHint()) {
		t.Fatalf("缺少不可用解释；文本 %q", tt.Texts())
	}
	// 禁用项被点击也不应改变偏好。
	_ = tt.Click(locales.ModeService())
	if got := a.ModePreference(); got != app.ModeEmbedded {
		t.Fatalf("禁用状态下偏好被改变：%q", got)
	}
}

func TestSettingsPage_ModeSegmentSwitchesToService(t *testing.T) {
	snap := app.DefaultSnapshot()
	snap.System.Service = app.ServiceView{
		Installed: true, Running: true, Version: "0.1.0",
		ExpectedVersion: "0.1.0", VersionMatch: true,
	}
	a, tt := topbarTester(t, snap)
	svc := &uiFakeService{version: "0.1.0"}
	a.SetExpectedVersion("0.1.0")
	a.SetServiceClient(svc)
	a.SetServiceKernel(&uiFakeEngine{}, uiFakeKernelClient{})

	if err := tt.Click(locales.NavSettings()); err != nil {
		t.Fatalf("打开设置: %v", err)
	}
	if err := tt.Click(locales.ModeService()); err != nil {
		t.Fatalf("点击服务模式: %v", err)
	}
	deadline := time.Now().Add(3 * time.Second)
	for a.ModePreference() != app.ModeService || a.ModeActual() != app.ModeService {
		if time.Now().After(deadline) {
			t.Fatalf("未切换到服务模式：pref=%q actual=%q", a.ModePreference(), a.ModeActual())
		}
		time.Sleep(10 * time.Millisecond)
	}
	snapDeadline := time.Now().Add(3 * time.Second)
	for a.Snapshot().System.Mode.Preference != app.ModeService {
		if time.Now().After(snapDeadline) {
			t.Fatalf("快照偏好 = %q", a.Snapshot().System.Mode.Preference)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestSettingsPage_DegradeNoteShown(t *testing.T) {
	snap := app.DefaultSnapshot()
	snap.System.Mode = app.ModeView{
		Preference: app.ModeService, Actual: app.ModeEmbedded,
		Degraded: true, DegradeReason: app.DegradeTimeout,
	}
	_, tt := topbarTester(t, snap)
	if err := tt.Click(locales.NavSettings()); err != nil {
		t.Fatalf("打开设置: %v", err)
	}
	want := locales.ModeDegradeNote(locales.ModeReasonTimeout())
	if !tt.HasText(want) {
		t.Fatalf("缺少降级说明 %q；文本 %q", want, tt.Texts())
	}
}

// Configs 实现内核客户端；UI 用例不关心 TUN 状态。
func (uiFakeKernelClient) Configs(context.Context) (client.Configs, error) {
	return client.Configs{}, nil
}

// newTunApp 组装一个可开启 TUN 的应用（服务可用、核实成功）。
func newTunApp(t *testing.T) (*app.App, *mygoui.Tester) {
	t.Helper()
	a, _, tt := newTunShell(t)
	return a, tt
}

// newTunShell 同 newTunApp，另外返回外壳以断言标签栏的选中档。
func newTunShell(t *testing.T) (*app.App, *Shell, *mygoui.Tester) {
	t.Helper()
	snap := app.DefaultSnapshot()
	snap.Home.Profile = app.ProfileView{HasProfile: true, Name: "测试订阅", Usable: true}
	snap.System.Service = app.ServiceView{
		Installed: true, Running: true, Version: "0.1.0",
		ExpectedVersion: "0.1.0", VersionMatch: true,
	}
	a := app.NewWithState(snap)
	a.SetDataDir(t.TempDir())
	a.SetExpectedVersion("0.1.0")
	a.SetServiceClient(&uiFakeService{version: "0.1.0"})
	a.SetServiceKernel(&uiFakeEngine{}, uiFakeKernelClient{})
	a.SetTunVerifier(func(context.Context, app.TunSettingsView) (string, error) {
		return "utun3", nil
	})
	a.SetIfaceLister(func() ([]string, error) { return []string{"utun3"}, nil })
	shell := New(a)
	return a, shell, mygoui.NewTester(shell.View, 1180, 760)
}

func TestTopbar_TunWithoutService_ShowsGuideWithoutChangingSettings(t *testing.T) {
	snap := app.DefaultSnapshot()
	snap.Home.Profile = app.ProfileView{HasProfile: true, Name: "测试订阅", Usable: true}
	a, tt := topbarTester(t, snap)
	if err := tt.Click(locales.SysproxyModeTun()); err != nil {
		t.Fatalf("点击 TUN: %v", err)
	}
	if !tt.HasText(locales.TunGuideTitle()) {
		t.Fatalf("服务不可用时应出现引导卡片；文本 %q", tt.Texts())
	}
	if a.Snapshot().System.Tun.Enabled || a.Snapshot().System.Tun.Starting {
		t.Fatalf("引导不应改变设置：%+v", a.Snapshot().System.Tun)
	}
}

func TestTopbar_TunGuide_WhyExpandsAndInstallNavigates(t *testing.T) {
	snap := app.DefaultSnapshot()
	snap.Home.Profile = app.ProfileView{HasProfile: true, Name: "测试订阅", Usable: true}
	_, tt := topbarTester(t, snap)
	if err := tt.Click(locales.SysproxyModeTun()); err != nil {
		t.Fatalf("点击 TUN: %v", err)
	}
	if err := tt.Click(locales.TunGuideWhy()); err != nil {
		t.Fatalf("点击了解原因: %v", err)
	}
	if !tt.HasText(locales.TunGuideWhyBody()) {
		t.Fatalf("未展开原因说明；文本 %q", tt.Texts())
	}
	if err := tt.Click(locales.TunGuideInstall()); err != nil {
		t.Fatalf("点击去安装: %v", err)
	}
	if !tt.HasText(locales.SettingsGroupSystem()) {
		t.Fatalf("未跳转到设置页；文本 %q", tt.Texts())
	}
}

func TestTopbar_TunEnable_SucceedsAndSelectsTab(t *testing.T) {
	a, shell, tt := newTunShell(t)
	if err := tt.Click(locales.SysproxyModeTun()); err != nil {
		t.Fatalf("点击 TUN: %v", err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for !a.Snapshot().System.Tun.Active {
		if time.Now().After(deadline) {
			t.Fatalf("TUN 未接管：%+v", a.Snapshot().System.Tun)
		}
		time.Sleep(10 * time.Millisecond)
	}
	if got := a.ModeActual(); got != app.ModeService {
		t.Fatalf("开启 TUN 应处于服务模式，得到 %q", got)
	}
	if a.Snapshot().System.Tun.Interface != "utun3" {
		t.Fatalf("网卡 = %q", a.Snapshot().System.Tun.Interface)
	}
	tt.Frame()
	if shell.homeTakeoverTab != homeTakeoverTun {
		t.Fatalf("接管方式选中档 = %d，期望 TUN（%d）", shell.homeTakeoverTab, homeTakeoverTun)
	}
}

// TestTopbar_ProxyModeTabFollowsTunPreference 验证接管方式选中档来自 TUN 偏好。
func TestTopbar_ProxyModeTabFollowsTunPreference(t *testing.T) {
	snap := app.DefaultSnapshot()
	snap.Home.Profile = app.ProfileView{HasProfile: true, Name: "测试订阅", Usable: true}
	snap.System.Tun = app.TunView{Enabled: true, Active: true}
	shell := New(app.NewWithState(snap))
	_ = mygoui.NewTester(shell.View, 1180, 760)
	if shell.homeTakeoverTab != homeTakeoverTun {
		t.Fatalf("TUN 偏好为开时选中档 = %d", shell.homeTakeoverTab)
	}
}

// TestTopbar_TunGuideKeepsTabOnSystem 验证服务不可用时点 TUN 只弹引导，
// 接管方式不留下一次假选中。
func TestTopbar_TunGuideKeepsTabOnSystem(t *testing.T) {
	snap := app.DefaultSnapshot()
	snap.Home.Profile = app.ProfileView{HasProfile: true, Name: "测试订阅", Usable: true}
	snap.Sysproxy.Enabled = true
	shell := New(app.NewWithState(snap))
	tt := mygoui.NewTester(shell.View, 1180, 760)
	if err := tt.Click(locales.SysproxyModeTun()); err != nil {
		t.Fatalf("点击 TUN: %v", err)
	}
	if !tt.HasText(locales.TunGuideTitle()) {
		t.Fatalf("服务不可用时应出现引导卡片；文本 %q", tt.Texts())
	}
	tt.Frame()
	if shell.homeTakeoverTab != homeTakeoverSystem {
		t.Fatalf("引导后选中档 = %d，期望系统代理", shell.homeTakeoverTab)
	}
}

func TestTopbar_TunEnableFailure_RecordsFailureItem(t *testing.T) {
	snap := app.DefaultSnapshot()
	snap.Home.Profile = app.ProfileView{HasProfile: true, Name: "测试订阅", Usable: true}
	snap.System.Service = app.ServiceView{
		Installed: true, Running: true, Version: "0.1.0",
		ExpectedVersion: "0.1.0", VersionMatch: true,
	}
	a := app.NewWithState(snap)
	a.SetDataDir(t.TempDir())
	a.SetExpectedVersion("0.1.0")
	a.SetServiceClient(&uiFakeService{version: "0.1.0"})
	a.SetServiceKernel(&uiFakeEngine{}, uiFakeKernelClient{})
	a.SetTunVerifier(func(context.Context, app.TunSettingsView) (string, error) {
		return "", errNoTunInterface
	})
	shell := New(a)
	tt := mygoui.NewTester(shell.View, 1180, 760)

	if err := tt.Click(locales.SysproxyModeTun()); err != nil {
		t.Fatalf("点击 TUN: %v", err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for a.Snapshot().System.Tun.FailureKind == "" {
		if time.Now().After(deadline) {
			t.Fatalf("未记录失败：%+v", a.Snapshot().System.Tun)
		}
		time.Sleep(10 * time.Millisecond)
	}
	found := false
	for _, f := range a.Failures() {
		if f.ID == "tun:enable" {
			found = true
		}
	}
	if !found {
		t.Fatalf("缺少 tun:enable 失败项：%+v", a.Failures())
	}
	if a.Snapshot().System.Tun.Active {
		t.Fatal("失败后不应标记接管")
	}
}

func TestSettingsPage_TunSection_DisabledWithoutService(t *testing.T) {
	_, tt := topbarTester(t, app.DefaultSnapshot())
	if err := tt.Click(locales.NavSettings()); err != nil {
		t.Fatalf("打开设置: %v", err)
	}
	if !tt.HasText(locales.TunLabel()) || !tt.HasText(locales.TunNeedService()) {
		t.Fatalf("缺少 TUN 分组或原因；文本 %q", tt.Texts())
	}
}

func TestSettingsPage_TunSettingsDialogOpens(t *testing.T) {
	a, tt := newTunApp(t)
	_ = a
	if err := tt.Click(locales.NavSettings()); err != nil {
		t.Fatalf("打开设置: %v", err)
	}
	if err := tt.Click(locales.TunSettingsButton()); err != nil {
		t.Fatalf("点击 TUN 设置: %v", err)
	}
	if !tt.HasText(locales.TunSettingsTitle()) {
		t.Fatalf("未打开 TUN 设置对话框；文本 %q", tt.Texts())
	}
}

// errNoTunInterface 是核实失败的测试错误。
var errNoTunInterface = testError("no tun interface")

// testError 是最小的 error 实现。
type testError string

// Error 实现 error 接口。
func (e testError) Error() string { return string(e) }
