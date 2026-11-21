package ui

import (
	"context"
	"sync"
	"testing"

	mygoui "github.com/egoist/mygo/ui"

	"github.com/myclash/myclash/internal/app"
	"github.com/myclash/myclash/locales"
)

// serviceFakeInstaller 记录安装/卸载调用，供设置页动作断言。
type serviceFakeInstaller struct {
	mu         sync.Mutex
	installs   int
	uninstalls int
	lastForce  bool
}

// Install 记录安装。
func (f *serviceFakeInstaller) Install(_ context.Context, force bool) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.installs++
	f.lastForce = force
	return nil
}

// Uninstall 记录卸载。
func (f *serviceFakeInstaller) Uninstall(context.Context) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.uninstalls++
	return nil
}

// counts 返回调用次数。
func (f *serviceFakeInstaller) counts() (int, int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.installs, f.uninstalls
}

// settingsTester 用给定快照与安装器打开设置页。
func settingsTester(t *testing.T, snap app.Snapshot, inst *serviceFakeInstaller) *mygoui.Tester {
	t.Helper()
	a := app.NewWithState(snap)
	if inst != nil {
		a.SetInstaller(inst)
	}
	shell := New(a)
	tt := mygoui.NewTester(shell.View, 1180, 760)
	if err := tt.Click(locales.NavSettings()); err != nil {
		t.Fatalf("打开设置页: %v", err)
	}
	return tt
}

// serviceSnapshot 构造带服务状态的快照。
func serviceSnapshot(view app.ServiceView) app.Snapshot {
	snap := app.DefaultSnapshot()
	snap.System.Service = view
	return snap
}

func TestSettingsPage_FourServiceStates(t *testing.T) {
	cases := []struct {
		name  string
		view  app.ServiceView
		wants []string
	}{
		{
			name:  "未安装",
			view:  app.ServiceView{ExpectedVersion: "0.1.0"},
			wants: []string{locales.ServiceStateNotInstalled(), locales.ServiceActionInstall()},
		},
		{
			name: "已安装未运行",
			view: app.ServiceView{Installed: true, ExpectedVersion: "0.1.0"},
			wants: []string{
				locales.ServiceStateInstalledNotRunning(),
				locales.ServiceActionRepair(),
				locales.ServiceActionUninstall(),
			},
		},
		{
			name: "版本不匹配",
			view: app.ServiceView{
				Installed: true, Running: true, Version: "0.0.9",
				ExpectedVersion: "0.1.0",
			},
			wants: []string{locales.ServiceStateNeedsRepair(), locales.ServiceActionRepair()},
		},
		{
			name: "运行中",
			view: app.ServiceView{
				Installed: true, Running: true, Version: "0.1.0",
				ExpectedVersion: "0.1.0", VersionMatch: true,
			},
			wants: []string{
				locales.ServiceStateRunning("0.1.0"),
				locales.ServiceActionReinstall(),
				locales.ServiceActionUninstall(),
			},
		},
	}
	for _, c := range cases {
		tt := settingsTester(t, serviceSnapshot(c.view), nil)
		for _, want := range c.wants {
			if !tt.HasText(want) {
				t.Fatalf("%s: 缺少 %q；文本 %q", c.name, want, tt.Texts())
			}
		}
	}
}

func TestSettingsPage_BusyDisablesActions(t *testing.T) {
	snap := serviceSnapshot(app.ServiceView{
		Installed: true, Running: true, Version: "0.1.0",
		ExpectedVersion: "0.1.0", VersionMatch: true,
		Busy: true, BusyAction: app.ServiceActionRepair,
	})
	tt := settingsTester(t, snap, nil)
	if !tt.HasText(locales.ServiceStateBusy(locales.ServiceActionBusyRepair())) {
		t.Fatalf("缺少进行中文案；文本 %q", tt.Texts())
	}
	for _, action := range []string{
		locales.ServiceActionInstall(), locales.ServiceActionRepair(),
		locales.ServiceActionReinstall(), locales.ServiceActionUninstall(),
	} {
		if tt.HasText(action) {
			t.Fatalf("进行中不应显示动作 %q", action)
		}
	}
}

func TestSettingsPage_InstallButtonCallsUseCase(t *testing.T) {
	inst := &serviceFakeInstaller{}
	snap := serviceSnapshot(app.ServiceView{ExpectedVersion: "0.1.0"})
	tt := settingsTester(t, snap, inst)

	if err := tt.Click(locales.ServiceActionInstall()); err != nil {
		t.Fatalf("点击安装: %v", err)
	}
	installs, _ := inst.counts()
	if installs != 1 {
		t.Fatalf("安装调用 = %d, want 1", installs)
	}
}

func TestSettingsPage_RepairUsesForce(t *testing.T) {
	inst := &serviceFakeInstaller{}
	snap := serviceSnapshot(app.ServiceView{Installed: true, ExpectedVersion: "0.1.0"})
	tt := settingsTester(t, snap, inst)

	if err := tt.Click(locales.ServiceActionRepair()); err != nil {
		t.Fatalf("点击修复: %v", err)
	}
	installs, _ := inst.counts()
	if installs != 1 || !inst.lastForce {
		t.Fatalf("修复调用 = %d, force = %v", installs, inst.lastForce)
	}
}

func TestSettingsPage_UninstallAsksConfirmation(t *testing.T) {
	inst := &serviceFakeInstaller{}
	snap := serviceSnapshot(app.ServiceView{
		Installed: true, Running: true, Version: "0.1.0",
		ExpectedVersion: "0.1.0", VersionMatch: true,
	})
	tt := settingsTester(t, snap, inst)

	if err := tt.Click(locales.ServiceActionUninstall()); err != nil {
		t.Fatalf("点击卸载: %v", err)
	}
	if !tt.HasText(locales.ServiceUninstallConfirmTitle()) {
		t.Fatalf("未出现二次确认；文本 %q", tt.Texts())
	}
	if _, uninstalls := inst.counts(); uninstalls != 0 {
		t.Fatalf("确认前不应卸载：%d", uninstalls)
	}
}

func TestSettingsPage_UnsupportedErrorShowsLogEntry(t *testing.T) {
	snap := serviceSnapshot(app.ServiceView{
		Installed: false, ExpectedVersion: "0.1.0",
		ErrorKind: "unsupported", Error: locales.ServiceUnsupportedReason(),
	})
	tt := settingsTester(t, snap, nil)
	if !tt.HasText(locales.ServiceLastError(locales.ServiceUnsupportedReason())) {
		t.Fatalf("缺少失败原因；文本 %q", tt.Texts())
	}
	if !tt.HasText(locales.ServiceViewLogs()) {
		t.Fatalf("缺少日志入口；文本 %q", tt.Texts())
	}
}

func TestSettingsPage_RailAndBody(t *testing.T) {
	tt := settingsTester(t, app.DefaultSnapshot(), nil)
	for _, want := range []string{
		locales.SettingsGroupsTitle(),
		locales.SettingsGroupSystem(),
		locales.SettingsSystemBody(),
		locales.ServiceLabel(),
	} {
		if !tt.HasText(want) {
			t.Fatalf("缺少 %q；文本 %q", want, tt.Texts())
		}
	}
}
