package app

import (
	"context"
	"errors"
	"testing"

	"github.com/myclash/myclash/internal/config/verge"
	"github.com/myclash/myclash/internal/errs"
)

// migrationSnapshot 构造带服务状态的快照。
func migrationSnapshot(view ServiceView, tun TunView) Snapshot {
	snap := DefaultSnapshot()
	snap.System.Service = view
	snap.System.Tun = tun
	return snap
}

// openMigration 用快照触发一次向导。
func openMigration(t *testing.T, view ServiceView, tun TunView) *App {
	t.Helper()
	a := newTestApp()
	a.SetDataDir(t.TempDir())
	a.snap = migrationSnapshot(view, tun)
	t.Cleanup(func() { waitAppIdle(t, a) })
	a.CheckMigration()
	a.flush()
	return a
}

func TestCheckMigration_VersionMismatch(t *testing.T) {
	t.Parallel()

	a := openMigration(t, ServiceView{
		Installed: true, Running: true, Version: "0.0.9", VersionMatch: false,
	}, TunView{})
	mig := a.Snapshot().System.Migration
	if !mig.Open || mig.Trigger != MigrationTriggerVersionMismatch {
		t.Fatalf("迁移状态 = %+v", mig)
	}
	if mig.Fingerprint != "versionMismatch:0.0.9" {
		t.Fatalf("指纹 = %q", mig.Fingerprint)
	}
}

func TestCheckMigration_ProtoMismatch(t *testing.T) {
	t.Parallel()

	a := openMigration(t, ServiceView{
		Installed: true, Running: false, ErrorKind: string(errs.KindConflict),
	}, TunView{})
	mig := a.Snapshot().System.Migration
	if !mig.Open || mig.Trigger != MigrationTriggerProtoMismatch {
		t.Fatalf("迁移状态 = %+v", mig)
	}
}

func TestCheckMigration_TunWithoutService(t *testing.T) {
	t.Parallel()

	a := openMigration(t, ServiceView{Installed: false}, TunView{Enabled: true})
	mig := a.Snapshot().System.Migration
	if !mig.Open || mig.Trigger != MigrationTriggerTunWithoutService {
		t.Fatalf("迁移状态 = %+v", mig)
	}
	if mig.Fingerprint != "tunWithoutService:none" {
		t.Fatalf("指纹 = %q", mig.Fingerprint)
	}
}

func TestCheckMigration_NoTrigger(t *testing.T) {
	t.Parallel()

	a := openMigration(t, ServiceView{
		Installed: true, Running: true, Version: "0.1.0", VersionMatch: true,
	}, TunView{Enabled: true, Active: true})
	if a.Snapshot().System.Migration.Open {
		t.Fatalf("不应出现向导：%+v", a.Snapshot().System.Migration)
	}
}

func TestDismissMigration_DontShowWritesFingerprint(t *testing.T) {
	t.Parallel()

	a := openMigration(t, ServiceView{
		Installed: true, Running: true, Version: "0.0.9", VersionMatch: false,
	}, TunView{})
	a.DismissMigration(true)
	a.flush()
	if a.Snapshot().System.Migration.Open {
		t.Fatal("关闭后向导仍打开")
	}
	if a.MigrationAck() != "versionMismatch:0.0.9" {
		t.Fatalf("指纹 = %q", a.MigrationAck())
	}

	// 同一条件不再提示。
	a.CheckMigration()
	a.flush()
	if a.Snapshot().System.Migration.Open {
		t.Fatal("已确认的条件不应再次提示")
	}
}

func TestDismissMigration_WithoutDontShowKeepsNoAck(t *testing.T) {
	t.Parallel()

	a := openMigration(t, ServiceView{
		Installed: true, Running: true, Version: "0.0.9", VersionMatch: false,
	}, TunView{})
	a.DismissMigration(false)
	a.flush()
	if a.MigrationAck() != "" {
		t.Fatalf("Esc 不应写指纹：%q", a.MigrationAck())
	}
	// 下次启动仍提示。
	a.CheckMigration()
	a.flush()
	if !a.Snapshot().System.Migration.Open {
		t.Fatal("未确认的条件应再次提示")
	}
}

func TestCheckMigration_RepeatsWhenFingerprintChanges(t *testing.T) {
	t.Parallel()

	a := openMigration(t, ServiceView{
		Installed: true, Running: true, Version: "0.0.9", VersionMatch: false,
	}, TunView{})
	a.DismissMigration(true)

	a.snap = migrationSnapshot(ServiceView{
		Installed: true, Running: true, Version: "0.0.8", VersionMatch: false,
	}, TunView{})
	a.CheckMigration()
	a.flush()
	mig := a.Snapshot().System.Migration
	if !mig.Open || mig.Fingerprint != "versionMismatch:0.0.8" {
		t.Fatalf("条件变化后应再次提示：%+v", mig)
	}
}

func TestChooseMigrationEmbedded_TurnsOffTunAndAcks(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	a := newTestApp()
	a.SetDataDir(dir)
	cfg := verge.Default()
	cfg.EnableTunMode = true
	if err := verge.Save(verge.Path(dir), cfg); err != nil {
		t.Fatalf("写 verge: %v", err)
	}
	a.snap = migrationSnapshot(ServiceView{}, TunView{Enabled: true})
	a.CheckMigration()
	a.flush()

	if err := a.chooseMigrationEmbedded(context.Background()); err != nil {
		t.Fatalf("chooseMigrationEmbedded: %v", err)
	}
	a.flush()
	saved, err := verge.Load(verge.Path(dir))
	if err != nil {
		t.Fatalf("读取 verge: %v", err)
	}
	if saved.EnableTunMode {
		t.Fatal("继续普通模式应关闭 TUN 偏好")
	}
	if a.ModePreference() != ModeEmbedded {
		t.Fatalf("模式偏好 = %q", a.ModePreference())
	}
	if a.MigrationAck() == "" {
		t.Fatal("选择后应记录指纹")
	}
	if a.Snapshot().System.Migration.Open {
		t.Fatal("选择后应关闭向导")
	}
}

func TestChooseMigrationService_Success(t *testing.T) {
	t.Parallel()

	a := newTestApp()
	a.SetDataDir(t.TempDir())
	t.Cleanup(func() { waitAppIdle(t, a) })
	a.SetExpectedVersion("0.1.0")
	inst := &fakeInstaller{}
	prober := &fakeProber{status: runningStatus("0.1.0")}
	a.SetInstaller(inst)
	a.SetServiceProber(prober)
	a.snap = migrationSnapshot(ServiceView{Installed: false}, TunView{Enabled: true})
	a.CheckMigration()
	a.flush()

	a.ChooseMigrationServiceMode()
	waitSnapshot(t, a, func(s Snapshot) bool { return !s.System.Migration.Open })
	if installs, _, _ := inst.counts(); installs != 1 {
		t.Fatalf("安装调用 = %d", installs)
	}
	if a.ModePreference() != ModeService {
		t.Fatalf("模式偏好 = %q", a.ModePreference())
	}
	if a.MigrationAck() == "" {
		t.Fatal("选择后应记录指纹")
	}
}

func TestChooseMigrationService_FailureKeepsDialog(t *testing.T) {
	t.Parallel()

	a := newTestApp()
	a.SetDataDir(t.TempDir())
	t.Cleanup(func() { waitAppIdle(t, a) })
	a.SetExpectedVersion("0.1.0")
	inst := &fakeInstaller{installErr: errs.Wrap(errs.KindNoPrivilege, "安装", errors.New("denied"))}
	a.SetInstaller(inst)
	a.SetServiceProber(&fakeProber{})
	a.snap = migrationSnapshot(ServiceView{Installed: false}, TunView{Enabled: true})
	a.CheckMigration()
	a.flush()

	a.ChooseMigrationServiceMode()
	waitSnapshot(t, a, func(s Snapshot) bool { return s.System.Migration.Error != "" })
	if !a.Snapshot().System.Migration.Open {
		t.Fatal("失败后应保留向导")
	}
	if a.MigrationAck() != "" {
		t.Fatal("失败不应记录指纹")
	}
}

func TestChooseMigrationService_RepairsWhenInstalled(t *testing.T) {
	t.Parallel()

	a := newTestApp()
	a.SetDataDir(t.TempDir())
	t.Cleanup(func() { waitAppIdle(t, a) })
	a.SetExpectedVersion("0.1.0")
	inst := &fakeInstaller{}
	a.SetInstaller(inst)
	a.SetServiceProber(&fakeProber{status: runningStatus("0.1.0")})
	a.snap = migrationSnapshot(ServiceView{Installed: true}, TunView{Enabled: true})
	a.CheckMigration()
	a.flush()

	a.ChooseMigrationServiceMode()
	waitSnapshot(t, a, func(s Snapshot) bool { return !s.System.Migration.Open })
	if _, force, _ := inst.counts(); !force {
		t.Fatal("已安装时应按修复（force）安装")
	}
}
