package app

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/myclash/myclash/internal/errs"
	"github.com/myclash/myclash/internal/privilege/install"
)

// fakeInstaller 记录安装/卸载调用，并可注入错误与阻塞。
type fakeInstaller struct {
	mu           sync.Mutex
	installs     []bool
	uninstalls   int
	installErr   error
	uninstallErr error
	block        chan struct{}
}

// Install 记录一次安装。
func (f *fakeInstaller) Install(_ context.Context, force bool) error {
	f.mu.Lock()
	f.installs = append(f.installs, force)
	err := f.installErr
	block := f.block
	f.mu.Unlock()
	if block != nil {
		<-block
	}
	return err
}

// Uninstall 记录一次卸载。
func (f *fakeInstaller) Uninstall(context.Context) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.uninstalls++
	return f.uninstallErr
}

// counts 返回调用次数。
func (f *fakeInstaller) counts() (installs int, force bool, uninstalls int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.installs) > 0 {
		force = f.installs[len(f.installs)-1]
	}
	return len(f.installs), force, f.uninstalls
}

// fakeProber 返回预设的服务状态。
type fakeProber struct {
	mu     sync.Mutex
	status install.Status
	err    error
	calls  int
}

// Probe 记录一次探测。
func (p *fakeProber) Probe(context.Context) (install.Status, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.calls++
	return p.status, p.err
}

// setStatus 更新下一次探测结果。
func (p *fakeProber) setStatus(status install.Status) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.status = status
}

// callCount 返回探测次数。
func (p *fakeProber) callCount() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.calls
}

// runningStatus 构造「运行中且版本一致」的探测结果。
func runningStatus(version string) install.Status {
	return install.Status{
		Installed: true, Running: true, Version: version,
		ProtoVersion: 1, CheckedAt: time.Unix(1_700_000_000, 0),
	}
}

// newServiceTestApp 创建带假安装器与探测器的应用。
func newServiceTestApp(t *testing.T) (*App, *fakeInstaller, *fakeProber) {
	t.Helper()
	a := newTestApp()
	inst := &fakeInstaller{}
	prober := &fakeProber{status: install.Status{Installed: false}}
	a.SetExpectedVersion("0.1.0")
	a.SetInstaller(inst)
	a.SetServiceProber(prober)
	return a, inst, prober
}

func TestRefreshServiceStatus_FourStates(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name   string
		status install.Status
		want   string
	}{
		{"未安装", install.Status{Installed: false, ErrorKind: "serviceAbsent"}, ServiceNotInstalled},
		{"已安装未运行", install.Status{Installed: true, ErrorKind: "serviceAbsent"},
			ServiceInstalledNotRunning},
		{"版本不匹配", runningStatus("0.0.9"), ServiceNeedsRepair},
		{"运行中", runningStatus("0.1.0"), ServiceRunning},
	}
	for _, c := range cases {
		a, _, prober := newServiceTestApp(t)
		prober.setStatus(c.status)
		a.RefreshServiceStatus(context.Background())
		a.flush()
		if got := a.Snapshot().System.Service.State(); got != c.want {
			t.Fatalf("%s: State() = %q, want %q（%+v）",
				c.name, got, c.want, a.Snapshot().System.Service)
		}
	}
}

func TestRefreshServiceStatus_MarksRepairWhenVersionMismatch(t *testing.T) {
	t.Parallel()

	a, _, prober := newServiceTestApp(t)
	prober.setStatus(runningStatus("0.2.0"))
	a.RefreshServiceStatus(context.Background())
	a.flush()
	svc := a.Snapshot().System.Service
	if !svc.Running || svc.VersionMatch || svc.ExpectedVersion != "0.1.0" {
		t.Fatalf("服务状态 = %+v", svc)
	}
	if svc.Usable() {
		t.Fatal("版本不匹配不应可用")
	}
}

func TestInstallService_PermissionDeniedRecordsFailure(t *testing.T) {
	t.Parallel()

	a, inst, prober := newServiceTestApp(t)
	inst.installErr = errs.Wrap(errs.KindNoPrivilege, "安装服务", errors.New("cancelled"))
	prober.setStatus(install.Status{
		Installed: false, ErrorKind: string(errs.KindNoPrivilege),
		Error: "授权被取消", CheckedAt: time.Unix(1_700_000_000, 0),
	})

	a.InstallService()
	waitSnapshot(t, a, func(s Snapshot) bool {
		return !s.System.Service.Busy && s.System.Service.ErrorKind != ""
	})
	if got := a.Snapshot().System.Service.ErrorKind; got != string(errs.KindNoPrivilege) {
		t.Fatalf("ErrorKind = %q", got)
	}
	failures := a.Failures()
	if len(failures) != 1 || failures[0].ID != "service:install" ||
		failures[0].Action != "retryService" {
		t.Fatalf("失败项 = %+v", failures)
	}
}

func TestInstallService_SuccessClearsFailure(t *testing.T) {
	t.Parallel()

	a, inst, prober := newServiceTestApp(t)
	a.AddFailure(PendingFailure{ID: "service:install", Kind: "service", Message: "旧错误"})
	prober.setStatus(runningStatus("0.1.0"))

	a.InstallService()
	waitSnapshot(t, a, func(s Snapshot) bool {
		return !s.System.Service.Busy && s.System.Service.Running
	})
	if installs, force, _ := inst.counts(); installs != 1 || force {
		t.Fatalf("安装调用 = %d/force=%v", installs, force)
	}
	if got := a.Snapshot().System.Service.State(); got != ServiceRunning {
		t.Fatalf("State() = %q", got)
	}
	for _, f := range a.Failures() {
		if f.ID == "service:install" {
			t.Fatalf("成功安装后失败项未解决：%+v", f)
		}
	}
}

func TestRepairService_UsesForce(t *testing.T) {
	t.Parallel()

	a, inst, prober := newServiceTestApp(t)
	prober.setStatus(runningStatus("0.1.0"))
	a.RepairService()
	waitSnapshot(t, a, func(s Snapshot) bool { return !s.System.Service.Busy })
	if installs, force, _ := inst.counts(); installs != 1 || !force {
		t.Fatalf("修复应带 force：installs=%d force=%v", installs, force)
	}
}

func TestReinstallService_UninstallThenInstall(t *testing.T) {
	t.Parallel()

	a, inst, prober := newServiceTestApp(t)
	prober.setStatus(runningStatus("0.1.0"))
	a.ReinstallService()
	waitSnapshot(t, a, func(s Snapshot) bool { return !s.System.Service.Busy })
	installs, _, uninstalls := inst.counts()
	if installs != 1 || uninstalls != 1 {
		t.Fatalf("重装调用 = install %d / uninstall %d", installs, uninstalls)
	}
}

func TestUninstallService_StateBecomesNotInstalled(t *testing.T) {
	t.Parallel()

	a, inst, prober := newServiceTestApp(t)
	prober.setStatus(install.Status{Installed: false, ErrorKind: "serviceAbsent"})
	a.UninstallService()
	waitSnapshot(t, a, func(s Snapshot) bool { return !s.System.Service.Busy })
	if _, _, uninstalls := inst.counts(); uninstalls != 1 {
		t.Fatalf("卸载调用 = %d", uninstalls)
	}
	if got := a.Snapshot().System.Service.State(); got != ServiceNotInstalled {
		t.Fatalf("State() = %q", got)
	}
}

func TestServiceActions_SingleFlight(t *testing.T) {
	t.Parallel()

	a, inst, prober := newServiceTestApp(t)
	prober.setStatus(runningStatus("0.1.0"))
	block := make(chan struct{})
	inst.block = block

	a.InstallService()
	deadline := time.Now().Add(2 * time.Second)
	for {
		installs, _, _ := inst.counts()
		if installs == 1 || time.Now().After(deadline) {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	a.RepairService()
	if installs, _, _ := inst.counts(); installs != 1 {
		t.Fatalf("单飞期间不应启动第二次安装：%d", installs)
	}
	close(block)
	waitSnapshot(t, a, func(s Snapshot) bool { return !s.System.Service.Busy })
}

func TestServiceAction_UnsupportedWithoutInstaller(t *testing.T) {
	t.Parallel()

	a := newTestApp()
	a.SetExpectedVersion("0.1.0")
	a.InstallService()
	waitSnapshot(t, a, func(s Snapshot) bool {
		return !s.System.Service.Busy && s.System.Service.ErrorKind != ""
	})
	if got := a.Snapshot().System.Service.ErrorKind; got != string(errs.KindUnsupported) {
		t.Fatalf("ErrorKind = %q", got)
	}
}

func TestStartServiceWatcher_ProbesImmediatelyAndStops(t *testing.T) {
	t.Parallel()

	a, _, prober := newServiceTestApp(t)
	prober.setStatus(runningStatus("0.1.0"))
	ctx, cancel := context.WithCancel(context.Background())
	a.StartServiceWatcher(ctx)

	deadline := time.Now().Add(2 * time.Second)
	for prober.callCount() == 0 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if prober.callCount() == 0 {
		t.Fatal("启动后应立即探测一次")
	}
	cancel()
}

func TestServiceProbeMessage(t *testing.T) {
	t.Parallel()

	cases := []struct {
		kind      string
		installed bool
		want      string
	}{
		{"", false, ""},
		{"serviceAbsent", false, ""},
		{"serviceAbsent", true, "提权服务未运行"},
		{"noPrivilege", true, "没有权限访问提权服务"},
		{"conflict", true, "提权服务协议或版本不兼容，需要修复"},
		{"timeout", true, "提权服务响应超时"},
		{"unsupported", true, "当前平台不支持提权服务"},
		{"unknownKind", true, "无法连接提权服务"},
	}
	for _, c := range cases {
		if got := serviceProbeMessage(c.kind, c.installed); got != c.want {
			t.Fatalf("serviceProbeMessage(%q,%v) = %q, want %q", c.kind, c.installed, got, c.want)
		}
	}
}

func TestApplyServiceStatus_NotInstalledHidesRawError(t *testing.T) {
	t.Parallel()

	a := newTestApp()
	a.SetExpectedVersion("0.1.0")
	a.applyServiceStatus(install.Status{
		Installed: false, Running: false,
		ErrorKind: "serviceAbsent", Error: "ping: dial unix /var/run/x.sock: no such file",
	})
	a.flush()
	svc := a.Snapshot().System.Service
	if svc.ErrorKind != "serviceAbsent" {
		t.Fatalf("ErrorKind = %q", svc.ErrorKind)
	}
	if svc.Error != "" {
		t.Fatalf("未安装时不应显示错误行：%q", svc.Error)
	}
}
