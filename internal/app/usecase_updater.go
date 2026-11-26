package app

import (
	"context"
	"errors"

	"github.com/myclash/myclash/internal/config/verge"
	"github.com/myclash/myclash/internal/updater"
)

// SetUpdater 注入应用自动更新后端（生产为 updater.NewMygoBackend()，测试为替身）。
func (a *App) SetUpdater(b updater.Backend) {
	a.m6.updaterMu.Lock()
	a.m6.updaterBackend = b
	a.m6.updaterMu.Unlock()

	enabled := b != nil && b.Enabled()
	pre := a.loadCurrentVerge().UpdaterPrerelease
	if b != nil {
		b.SetPrereleases(pre)
	}
	a.publish(func(s *Snapshot) {
		s.Updater.Enabled = enabled
		s.Updater.Prerelease = pre
	})
}

// SetUpdaterPrerelease 切换是否接收预发布版本更新并持久化（ST-37）。
func (a *App) SetUpdaterPrerelease(on bool) error {
	if err := a.UpdateSettings(func(cfg *verge.Config) error {
		cfg.UpdaterPrerelease = on
		return nil
	}); err != nil {
		return err
	}
	a.m6.updaterMu.Lock()
	b := a.m6.updaterBackend
	a.m6.updaterMu.Unlock()
	if b != nil {
		b.SetPrereleases(on)
	}
	a.publish(func(s *Snapshot) {
		s.Updater.Prerelease = on
	})
	return nil
}

// CheckUpdate 检查是否有可用新版本并更新 Snapshot.Updater（ST-37）。
func (a *App) CheckUpdate(ctx context.Context) error {
	a.m6.updaterMu.Lock()
	b := a.m6.updaterBackend
	a.m6.updaterMu.Unlock()

	if b == nil || !b.Enabled() {
		a.publish(func(s *Snapshot) {
			s.Updater.Enabled = false
			s.Updater.Phase = updater.PhaseDisabled
			s.Updater.Error = ""
		})
		return updater.ErrDisabled
	}

	b.SetPrereleases(a.loadCurrentVerge().UpdaterPrerelease)
	a.publish(func(s *Snapshot) {
		s.Updater.Enabled = true
		s.Updater.Phase = updater.PhaseChecking
		s.Updater.Error = ""
	})

	rel, err := b.Check(ctx)
	if err != nil {
		a.publishCheckUpdateError(err)
		return err
	}
	a.publishUpdateRelease(rel)
	return nil
}

// publishCheckUpdateError 把检查更新错误映射到 Disabled 或 Error 阶段。
func (a *App) publishCheckUpdateError(err error) {
	if errors.Is(err, updater.ErrDisabled) {
		a.publish(func(s *Snapshot) {
			s.Updater.Enabled = false
			s.Updater.Phase = updater.PhaseDisabled
			s.Updater.Error = ""
		})
		return
	}
	a.publish(func(s *Snapshot) {
		s.Updater.Phase = updater.PhaseError
		s.Updater.Error = err.Error()
	})
}

// publishUpdateRelease 缓存新版本对象并把分级版本说明发布到快照。
func (a *App) publishUpdateRelease(rel *updater.Release) {
	a.m6.updaterMu.Lock()
	a.m6.updaterRelease = rel
	a.m6.updaterMu.Unlock()

	if rel == nil {
		a.publish(func(s *Snapshot) {
			s.Updater.Phase = updater.PhaseUpToDate
			s.Updater.Version = ""
			s.Updater.Notes = nil
			s.Updater.Error = ""
		})
		return
	}
	notes := updater.ParseNotes(rel.Notes)
	a.publish(func(s *Snapshot) {
		s.Updater.Phase = updater.PhaseAvailable
		s.Updater.Version = rel.Version
		s.Updater.Date = rel.Date
		s.Updater.Notes = notes
		s.Updater.Downloaded = 0
		s.Updater.Total = 0
		s.Updater.Error = ""
	})
}

// DownloadAndInstallUpdate 下载、验签并安装已发现的新版本，支持取消与实时进度（ST-37）。
func (a *App) DownloadAndInstallUpdate() error {
	a.m6.updaterMu.Lock()
	rel := a.m6.updaterRelease
	if rel == nil || rel.Install == nil {
		a.m6.updaterMu.Unlock()
		return errors.New("当前没有可安装的更新")
	}
	if a.m6.updaterCancel != nil {
		a.m6.updaterCancel()
	}
	ctx, cancel := context.WithCancel(context.Background())
	a.m6.updaterCancel = cancel
	a.m6.updaterMu.Unlock()

	defer func() {
		a.m6.updaterMu.Lock()
		a.m6.updaterCancel = nil
		a.m6.updaterMu.Unlock()
		cancel()
	}()

	a.publish(func(s *Snapshot) {
		s.Updater.Phase = updater.PhaseDownloading
		s.Updater.Downloaded = 0
		s.Updater.Total = 0
		s.Updater.Error = ""
	})

	err := rel.Install(ctx, func(downloaded, total int64) {
		a.publish(func(s *Snapshot) {
			s.Updater.Downloaded = downloaded
			s.Updater.Total = total
		})
	})
	a.publishInstallResult(err)
	return err
}

// publishInstallResult 按安装返回值推进更新器到就绪、取消回退或错误态。
func (a *App) publishInstallResult(err error) {
	if err == nil {
		a.publish(func(s *Snapshot) {
			s.Updater.Phase = updater.PhaseReadyRelaunch
			s.Updater.Error = ""
		})
		return
	}
	if errors.Is(err, context.Canceled) {
		a.publish(func(s *Snapshot) {
			s.Updater.Phase = updater.PhaseAvailable
			s.Updater.Downloaded = 0
			s.Updater.Error = ""
		})
		return
	}
	a.publish(func(s *Snapshot) {
		s.Updater.Phase = updater.PhaseError
		s.Updater.Error = err.Error()
	})
}

// CancelUpdateDownload 取消正在进行的更新包下载并恢复可重试状态（ST-37）。
func (a *App) CancelUpdateDownload() {
	a.m6.updaterMu.Lock()
	cancel := a.m6.updaterCancel
	a.m6.updaterMu.Unlock()
	if cancel != nil {
		cancel()
	}
}

// CheckUpdateOnStartup 在用户启用「自动检查更新」时异步执行一次静默检查（ST-29、ST-37）。
func (a *App) CheckUpdateOnStartup() {
	if !a.loadCurrentVerge().AutoCheckUpdateEnabled() {
		return
	}
	go func() {
		_ = a.CheckUpdate(context.Background())
	}()
}
