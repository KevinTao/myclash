package app

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"time"

	"github.com/myclash/myclash/internal/errs"
)

// 退出清理的步骤名，用于脱敏日志定位。
const (
	cleanupStepCore    = "stopCore"
	cleanupStepProxy   = "clearSysproxy"
	cleanupStepTun     = "tearDownTun"
	cleanupStepHelper  = "disconnectHelper"
	cleanupStepLogs    = "flushLogs"
	cleanupStepTimeout = 20 * time.Second
)

// 残留检测的失败项 ID 与通知键。
const (
	failureTunResidue = "tun:residue"
)

// shutdownCleanup 按「停内核 → 清系统代理 → 拆 TUN → 断开 helper → flush 日志」
// 执行退出清理；单步失败只记脱敏日志，不阻塞其余步骤（FR-031）。
func (a *App) shutdownCleanup() {
	steps := []struct {
		name string
		fn   func(context.Context) error
	}{
		{cleanupStepCore, a.cleanupStopCore},
		{cleanupStepProxy, a.cleanupSysproxy},
		{cleanupStepTun, a.cleanupTun},
		{cleanupStepHelper, a.cleanupHelper},
		{cleanupStepLogs, a.cleanupLogs},
	}
	for _, step := range steps {
		ctx, cancel := context.WithTimeout(context.Background(), cleanupStepTimeout)
		err := step.fn(ctx)
		cancel()
		if err != nil {
			logWarn("退出清理步骤失败："+step.name, err)
		}
	}
}

// cleanupStopCore 停止守卫、网络监视、PAC 服务、全局热键与内核。
func (a *App) cleanupStopCore(ctx context.Context) error {
	a.StopProxyGuard("")
	a.StopNetworkWatch()
	a.UnregisterHotkeys()
	a.CancelAutoLightweight()
	a.StopBackupScheduler()
	a.CancelUnlock()
	a.CancelUpdateDownload()
	_ = a.StopPACServer(ctx)
	a.stopTraffic()
	a.stopConnectionsSampler()
	a.stopKernelLogStream()

	a.mu.RLock()
	eng := a.kernel
	a.mu.RUnlock()
	var stopErr error
	if eng != nil {
		stopErr = eng.Stop(ctx)
	}
	// 服务模式下内核由 helper 托管；即使本进程引擎已停也要让服务回收。
	if a.ModeActual() == ModeService || a.Snapshot().System.Service.Running {
		if err := a.stopServiceCore(ctx); err != nil && stopErr == nil {
			stopErr = err
		}
	}
	a.publish(func(s *Snapshot) {
		s.Run.Phase = PhaseNotRunning
	})
	return stopErr
}

// cleanupSysproxy 关闭本应用设置的系统代理并清标记。
func (a *App) cleanupSysproxy(ctx context.Context) error {
	a.mu.RLock()
	m := a.proxy
	a.mu.RUnlock()
	a.proxyDesired.Store(false)
	if m == nil || !a.Snapshot().Sysproxy.Enabled {
		a.writeSysproxyMarker(false)
		return nil
	}
	err := a.applySysproxyOnce(ctx, false)
	if err != nil && errs.KindOf(err) == errs.KindNoPrivilege {
		if retryErr := a.applySysproxyViaService(ctx, false); retryErr == nil {
			err = nil
		}
	}
	a.writeSysproxyMarker(false)
	a.publish(func(s *Snapshot) {
		s.Sysproxy = SysproxyView{}
	})
	return err
}

// cleanupTun 清除 TUN 标记与运行态；内核停止后 TUN 设备随之消失。
func (a *App) cleanupTun(ctx context.Context) error {
	a.writeTunMarker(false)
	if a.Snapshot().System.Tun.Active {
		a.publish(func(s *Snapshot) {
			s.System.Tun.Active = false
			s.System.Tun.Starting = false
		})
	}
	_ = ctx
	return nil
}

// cleanupHelper 断开与服务端的连接。
func (a *App) cleanupHelper(ctx context.Context) error {
	a.mu.RLock()
	cli := a.serviceClient
	a.mu.RUnlock()
	if cli == nil {
		return nil
	}
	_ = ctx
	return cli.Close()
}

// cleanupLogs 冲刷应用日志。
func (a *App) cleanupLogs(ctx context.Context) error {
	a.mu.RLock()
	lg := a.appLogger
	a.mu.RUnlock()
	_ = ctx
	if lg == nil {
		return nil
	}
	return lg.Flush()
}

// CleanupResidue 检测并清理上次强杀/崩溃留下的残留（FR-032）。
//
// TUN 设备随进程消失，真正可能残留的是「偏好为开但未接管」的标记与系统代理
// 标记；系统代理由 adoptLeftoverSysproxy 在 Restore 时处理。
func (a *App) CleanupResidue(ctx context.Context) {
	a.cleanupTunResidue(ctx)
}

// cleanupTunResidue 清理 tun.active 标记，并在服务不可用时给出可读提示。
func (a *App) cleanupTunResidue(ctx context.Context) {
	dir := a.DataDir()
	if dir == "" {
		return
	}
	marker := filepath.Join(dir, "tun.active")
	if _, err := os.Stat(marker); err != nil {
		return
	}
	if err := os.Remove(marker); err != nil && !errors.Is(err, os.ErrNotExist) {
		logWarn("清理 TUN 残留标记失败", err)
	}
	a.publish(func(s *Snapshot) {
		s.System.Tun.Active = false
		s.System.Tun.Starting = false
	})
	if a.Snapshot().System.Service.Usable() {
		return
	}
	a.AddFailure(PendingFailure{
		ID: failureTunResidue, Kind: "tun",
		Message: "上次异常退出后 TUN 可能仍有残留；如无法联网请重启系统",
		Detail:  "tun.active", Action: "retryTun",
	})
	a.notifyEvent("tun:residue", "检测到 TUN 残留",
		"上次异常退出；如仍无法联网，请重启系统。")
	_ = ctx
}

// uninstallServiceWithCleanup 卸载前先停 TUN 与系统代理，再移除服务（FR-033）。
func (a *App) uninstallServiceWithCleanup(ctx context.Context) error {
	if a.Snapshot().System.Tun.Active {
		if err := a.disableTunBlocking(ctx); err != nil {
			logWarn("卸载前关闭 TUN 失败", err)
		}
	}
	a.forceTunOff()

	a.mu.RLock()
	proxy := a.proxy
	a.mu.RUnlock()
	if proxy != nil && a.Snapshot().Sysproxy.Enabled {
		a.proxyDesired.Store(false)
		err := a.applySysproxyOnce(ctx, false)
		if err != nil && errs.KindOf(err) == errs.KindNoPrivilege {
			if retryErr := a.applySysproxyViaService(ctx, false); retryErr == nil {
				err = nil
			}
		}
		a.writeSysproxyMarker(false)
		a.publish(func(s *Snapshot) { s.Sysproxy = SysproxyView{} })
		if err != nil {
			logWarn("卸载前关闭系统代理失败", err)
		}
	}

	if err := a.uninstallService(ctx); err != nil {
		return err
	}
	a.setModePreference(ModeEmbedded)
	a.setModeView(ModeEmbedded, false, "")
	return nil
}
