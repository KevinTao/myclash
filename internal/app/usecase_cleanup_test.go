package app

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/myclash/myclash/internal/config/verge"
	"github.com/myclash/myclash/internal/mihomo/client"
	"github.com/myclash/myclash/internal/net/sysproxy"
	"github.com/myclash/myclash/internal/privilege/proto"
)

// orderLog 记录清理步骤的先后顺序。
type orderLog struct {
	mu    sync.Mutex
	steps []string
}

// add 记录一步。
func (l *orderLog) add(step string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.steps = append(l.steps, step)
}

// index 返回步骤首次出现的下标；不存在为 -1。
func (l *orderLog) index(step string) int {
	l.mu.Lock()
	defer l.mu.Unlock()
	for i, s := range l.steps {
		if s == step {
			return i
		}
	}
	return -1
}

// orderEngine 记录内核停止。
type orderEngine struct {
	log *orderLog
	err error
}

// Start 实现内核能力。
func (e *orderEngine) Start(context.Context, []byte) error { return nil }

// Stop 记录停止。
func (e *orderEngine) Stop(context.Context) error {
	if e.log != nil {
		e.log.add("kernel")
	}
	return e.err
}

// SetMode 实现模式切换。
func (e *orderEngine) SetMode(string) error { return nil }

// Mode 返回固定模式。
func (e *orderEngine) Mode() string { return "rule" }

// orderProxy 记录系统代理关闭。
type orderProxy struct {
	log        *orderLog
	status     sysproxy.Status
	disableErr error
}

// Enable 实现写入。
func (p *orderProxy) Enable(context.Context, sysproxy.Config) error { return nil }

// Disable 记录关闭。
func (p *orderProxy) Disable(context.Context) error {
	if p.log != nil {
		p.log.add("sysproxy.off")
	}
	if p.disableErr != nil {
		return p.disableErr
	}
	p.status = sysproxy.Status{}
	return nil
}

// Current 返回状态。
func (p *orderProxy) Current(context.Context) (sysproxy.Status, error) {
	return p.status, nil
}

// orderService 记录 helper 断开与内核停止。
type orderService struct {
	*fakePrivilege
	log *orderLog
}

// StopCore 记录内核停止。
func (s *orderService) StopCore(ctx context.Context) (proto.StopCoreResponse, error) {
	if s.log != nil {
		s.log.add("core.stop")
	}
	return s.fakePrivilege.StopCore(ctx)
}

// Close 记录断开。
func (s *orderService) Close() error {
	if s.log != nil {
		s.log.add("helper")
	}
	return nil
}

// cleanupApp 组装带顺序记录的清理测试环境。
func cleanupApp(t *testing.T) (*App, *orderLog, *orderProxy, string) {
	t.Helper()
	dir := t.TempDir()
	log := &orderLog{}
	proxy := &orderProxy{log: log, status: sysproxy.Status{Enabled: true, Host: DefaultProxyHost, Port: DefaultProxyPort}}
	svc := &orderService{fakePrivilege: &fakePrivilege{version: "0.1.0", protoVersion: 1}, log: log}

	a := newTestApp()
	a.SetDataDir(dir)
	a.SetKernel(&orderEngine{log: log}, uiDelayClientStub{}, 0)
	a.SetSysproxy(proxy, DefaultProxyHost, DefaultProxyPort)
	a.proxyDesired.Store(true)
	a.SetServiceClient(svc)
	a.SetExpectedVersion("0.1.0")
	a.publish(func(s *Snapshot) {
		s.Sysproxy = SysproxyView{Enabled: true, Host: DefaultProxyHost, Port: DefaultProxyPort}
		s.System.Service = ServiceView{Installed: true, Running: true, Version: "0.1.0", VersionMatch: true}
		s.System.Tun = TunView{Enabled: true, Active: true}
	})
	a.flush()
	t.Cleanup(func() { waitAppIdle(t, a) })
	return a, log, proxy, dir
}

// uiDelayClientStub 是满足内核客户端接口的最小替身。
type uiDelayClientStub struct{}

// Proxies 返回空。
func (uiDelayClientStub) Proxies(context.Context) (map[string]client.Proxy, error) { return nil, nil }

// Select 忽略选择。
func (uiDelayClientStub) Select(context.Context, string, string) error { return nil }

// Delay 返回固定延迟。
func (uiDelayClientStub) Delay(context.Context, string, string, int) (int, error) { return 0, nil }

// Configs 返回空配置。
func (uiDelayClientStub) Configs(context.Context) (client.Configs, error) {
	return client.Configs{}, nil
}

func TestShutdownCleanup_OrderAndMarkerCleanup(t *testing.T) {
	t.Parallel()

	a, log, _, dir := cleanupApp(t)
	tunMarker := filepath.Join(dir, "tun.active")
	if err := os.WriteFile(tunMarker, []byte("1\n"), 0o600); err != nil {
		t.Fatalf("写 TUN 标记: %v", err)
	}
	a.writeSysproxyMarker(true)

	a.shutdownCleanup()

	kernel := log.index("kernel")
	proxy := log.index("sysproxy.off")
	helper := log.index("helper")
	if kernel < 0 || proxy < 0 || helper < 0 {
		t.Fatalf("步骤缺失：%v", log.steps)
	}
	if kernel >= proxy || proxy >= helper {
		t.Fatalf("清理顺序错误：%v", log.steps)
	}
	if _, err := os.Stat(tunMarker); !os.IsNotExist(err) {
		t.Fatal("TUN 标记未清理")
	}
	a.flush()
	if a.Snapshot().System.Tun.Active {
		t.Fatal("退出后不应保留 TUN 接管状态")
	}
}

func TestShutdownCleanup_StepFailureDoesNotBlock(t *testing.T) {
	t.Parallel()

	a, log, proxy, _ := cleanupApp(t)
	proxy.disableErr = errors.New("cannot disable")

	a.shutdownCleanup()

	if log.index("helper") < 0 {
		t.Fatalf("单步失败不应阻塞后续步骤：%v", log.steps)
	}
}

func TestCleanupSysproxy_FailedCleanupRetriedOnStartup(t *testing.T) {
	a, _, proxy, _ := cleanupApp(t)
	proxy.disableErr = errors.New("cannot disable")
	a.writeSysproxyMarker(true)
	if err := a.cleanupSysproxy(context.Background()); err == nil {
		t.Fatal("关闭系统代理失败应报告错误")
	}
	a.flush()
	if _, err := os.Stat(a.sysproxyMarkerPath()); err != nil || !a.Snapshot().Sysproxy.Enabled {
		t.Fatalf("清理失败应保留开启状态与恢复标记：%v", err)
	}
	a.adoptLeftoverSysproxy()
	if _, err := os.Stat(a.sysproxyMarkerPath()); err != nil {
		t.Fatalf("恢复失败应保留标记：%v", err)
	}
	proxy.disableErr = nil
	a.adoptLeftoverSysproxy()
	if _, err := os.Stat(a.sysproxyMarkerPath()); !os.IsNotExist(err) || proxy.status.Enabled {
		t.Fatalf("重试成功后应清除系统代理与标记：%v", err)
	}
}

func TestCleanupSysproxy_LeavesExternallyEnabledProxyAlone(t *testing.T) {
	a := newTestApp()
	a.SetDataDir(t.TempDir())
	log := &orderLog{}
	proxy := &orderProxy{log: log, status: sysproxy.Status{Enabled: true, PACURL: "http://example.test/proxy.pac"}}
	a.SetSysproxy(proxy, DefaultProxyHost, DefaultProxyPort)
	a.RefreshSysproxy()
	waitSnapshot(t, a, func(s Snapshot) bool { return s.Sysproxy.Enabled })
	if err := a.cleanupSysproxy(context.Background()); err != nil {
		t.Fatal(err)
	}
	if log.index("sysproxy.off") >= 0 {
		t.Fatal("应用只读取了系统代理，退出时应保留外部设置")
	}
}

func TestCleanupResidue_TunMarkerWithoutService(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	a := newTestApp()
	a.SetDataDir(dir)
	rec := &notificationRecorder{}
	a.SetNotifyFunc(rec.record)
	if err := os.WriteFile(filepath.Join(dir, "tun.active"), []byte("1\n"), 0o600); err != nil {
		t.Fatalf("写标记: %v", err)
	}

	a.CleanupResidue(context.Background())
	a.flush()
	if _, err := os.Stat(filepath.Join(dir, "tun.active")); !os.IsNotExist(err) {
		t.Fatal("残留标记未清理")
	}
	if len(rec.list()) != 1 {
		t.Fatalf("通知次数 = %d, want 1", len(rec.list()))
	}
	found := false
	for _, f := range a.Failures() {
		if f.ID == failureTunResidue {
			found = true
		}
	}
	if !found {
		t.Fatalf("缺少残留失败项：%+v", a.Failures())
	}
}

func TestCleanupResidue_WithServiceNoPrompt(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	a := newTestApp()
	a.SetDataDir(dir)
	rec := &notificationRecorder{}
	a.SetNotifyFunc(rec.record)
	a.publish(func(s *Snapshot) {
		s.System.Service = ServiceView{Installed: true, Running: true, Version: "0.1.0", VersionMatch: true}
	})
	a.flush()
	if err := os.WriteFile(filepath.Join(dir, "tun.active"), []byte("1\n"), 0o600); err != nil {
		t.Fatalf("写标记: %v", err)
	}

	a.CleanupResidue(context.Background())
	if len(rec.list()) != 0 {
		t.Fatalf("服务可用时不应提示：%v", rec.list())
	}
	if len(a.Failures()) != 0 {
		t.Fatalf("服务可用时不应写失败项：%+v", a.Failures())
	}
	if _, err := os.Stat(filepath.Join(dir, "tun.active")); !os.IsNotExist(err) {
		t.Fatal("残留标记未清理")
	}
}

func TestUninstallServiceWithCleanup_ClearsProxyAndTun(t *testing.T) {
	t.Parallel()

	a, _, proxy, dir := cleanupApp(t)
	inst := &fakeInstaller{}
	a.SetInstaller(inst)
	cfg := verge.Default()
	cfg.EnableTunMode = true
	if err := verge.Save(verge.Path(dir), cfg); err != nil {
		t.Fatalf("写 verge: %v", err)
	}

	if err := a.uninstallServiceWithCleanup(context.Background()); err != nil {
		t.Fatalf("uninstallServiceWithCleanup: %v", err)
	}
	if _, _, uninstalls := inst.counts(); uninstalls != 1 {
		t.Fatalf("卸载调用 = %d", uninstalls)
	}
	if log := proxy.log; log != nil && log.index("sysproxy.off") < 0 {
		t.Fatal("卸载前应关闭系统代理")
	}
	saved, err := verge.Load(verge.Path(dir))
	if err != nil {
		t.Fatalf("读取 verge: %v", err)
	}
	if saved.EnableTunMode {
		t.Fatal("卸载后应关闭 TUN 偏好")
	}
	if a.ModePreference() != ModeEmbedded {
		t.Fatalf("卸载后模式偏好 = %q", a.ModePreference())
	}
}
