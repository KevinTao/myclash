package app

import (
	"context"
	"errors"
	"testing"

	"github.com/myclash/myclash/internal/updater"
)

type fakeUpdaterBackend struct {
	enabled    bool
	prerelease bool
	release    *updater.Release
	checkErr   error
}

func (f *fakeUpdaterBackend) Enabled() bool          { return f.enabled }
func (f *fakeUpdaterBackend) SetPrereleases(on bool) { f.prerelease = on }
func (f *fakeUpdaterBackend) Check(_ context.Context) (*updater.Release, error) {
	if f.checkErr != nil {
		return nil, f.checkErr
	}
	return f.release, nil
}

func TestUpdaterUsecase_DisabledAvailableDownloadCancelAndReady(t *testing.T) {
	t.Parallel()
	a := New()
	a.SetDataDir(t.TempDir())

	// 1. Disabled 状态。
	disabled := &fakeUpdaterBackend{enabled: false}
	a.SetUpdater(disabled)
	if err := a.CheckUpdate(context.Background()); !errors.Is(err, updater.ErrDisabled) {
		t.Fatalf("expected ErrDisabled, got %v", err)
	}
	a.FlushForTest()
	if a.Snapshot().Updater.Phase != updater.PhaseDisabled {
		t.Fatalf("phase = %s, want disabled", a.Snapshot().Updater.Phase)
	}

	// 2. 发现新版本 -> 进度更新 -> 安装就绪。
	var installed bool
	b := &fakeUpdaterBackend{
		enabled: true,
		release: &updater.Release{
			Version: "0.7.0",
			Date:    "2026-11-25",
			Notes:   "> [!WARNING]\n> 注意备份\n- 新特性",
			Install: func(_ context.Context, progress func(downloaded, total int64)) error {
				progress(512, 1024)
				progress(1024, 1024)
				installed = true
				return nil
			},
		},
	}
	a.SetUpdater(b)
	if err := a.SetUpdaterPrerelease(true); err != nil || !b.prerelease {
		t.Fatalf("SetUpdaterPrerelease err=%v pre=%v", err, b.prerelease)
	}
	if err := a.CheckUpdate(context.Background()); err != nil {
		t.Fatalf("CheckUpdate: %v", err)
	}
	a.FlushForTest()
	st := a.Snapshot().Updater
	if st.Phase != updater.PhaseAvailable || st.Version != "0.7.0" || len(st.Notes) != 2 {
		t.Fatalf("unexpected available state: %+v", st)
	}

	if err := a.DownloadAndInstallUpdate(); err != nil || !installed {
		t.Fatalf("DownloadAndInstallUpdate err=%v installed=%v", err, installed)
	}
	a.FlushForTest()
	st = a.Snapshot().Updater
	if st.Phase != updater.PhaseReadyRelaunch || st.Downloaded != 1024 || st.Total != 1024 {
		t.Fatalf("unexpected ready state: %+v", st)
	}

	// 3. 取消下载恢复 Available 态。
	b.release.Install = func(ctx context.Context, _ func(int64, int64)) error {
		a.CancelUpdateDownload()
		<-ctx.Done()
		return ctx.Err()
	}
	if err := a.CheckUpdate(context.Background()); err != nil {
		t.Fatalf("CheckUpdate 2: %v", err)
	}
	if err := a.DownloadAndInstallUpdate(); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled, got %v", err)
	}
	a.FlushForTest()
	if a.Snapshot().Updater.Phase != updater.PhaseAvailable {
		t.Fatalf("phase after cancel = %s, want available", a.Snapshot().Updater.Phase)
	}
}
