package app

import (
	"context"
	"errors"
	"time"

	"github.com/myclash/myclash/internal/config/uistate"
	"github.com/myclash/myclash/internal/core/logger"
	"github.com/myclash/myclash/internal/errs"
	"github.com/myclash/myclash/internal/privilege/install"
)

// 服务动作名，与界面 BusyAction 文案对应。
const (
	// ServiceActionInstall 是首次安装。
	ServiceActionInstall = "install"
	// ServiceActionUninstall 是卸载。
	ServiceActionUninstall = "uninstall"
	// ServiceActionRepair 是修复（替换为随应用分发的版本）。
	ServiceActionRepair = "repair"
	// ServiceActionReinstall 是重装。
	ServiceActionReinstall = "reinstall"
)

// 服务探测与失败项常量。
const (
	// serviceProbeInterval 是后台探测周期；设置页可见时也应 ≤ 10s。
	serviceProbeInterval = 10 * time.Second
	// serviceActionTimeout 是单个服务动作的上限。
	serviceActionTimeout = 3 * time.Minute
	// serviceFailurePrefix 是服务失败项的 ID 前缀。
	serviceFailurePrefix = "service:"
)

// ErrServiceBusy 表示已有服务动作在进行。
var ErrServiceBusy = errors.New("已有服务动作在进行")

// InstallService 安装提权服务。
func (a *App) InstallService() {
	a.runServiceAction(ServiceActionInstall, func(ctx context.Context) error {
		return a.installService(ctx, false)
	})
}

// RepairService 修复服务：替换为随应用分发的版本并重启。
func (a *App) RepairService() {
	a.runServiceAction(ServiceActionRepair, func(ctx context.Context) error {
		return a.installService(ctx, true)
	})
}

// ReinstallService 重装服务：先卸载再以新版本安装。
func (a *App) ReinstallService() {
	a.runServiceAction(ServiceActionReinstall, func(ctx context.Context) error {
		if err := a.uninstallService(ctx); err != nil {
			return err
		}
		return a.installService(ctx, true)
	})
}

// UninstallService 卸载服务：先停 TUN 与系统代理，再停内核、服务并删文件。
func (a *App) UninstallService() {
	a.runServiceAction(ServiceActionUninstall, func(ctx context.Context) error {
		return a.uninstallServiceWithCleanup(ctx)
	})
}

// installService 调用安装器；授权被拒等错误按分类返回。
func (a *App) installService(ctx context.Context, force bool) error {
	a.mu.RLock()
	inst := a.installer
	a.mu.RUnlock()
	if inst == nil {
		return errs.Wrap(errs.KindUnsupported, "安装提权服务",
			errors.New("安装器不可用"))
	}
	return inst.Install(ctx, force)
}

// uninstallService 调用安装器的卸载动作。
func (a *App) uninstallService(ctx context.Context) error {
	a.mu.RLock()
	inst := a.installer
	a.mu.RUnlock()
	if inst == nil {
		return errs.Wrap(errs.KindUnsupported, "卸载提权服务",
			errors.New("安装器不可用"))
	}
	return inst.Uninstall(ctx)
}

// runServiceAction 单飞执行一个服务动作：先标记进行中，结束后刷新状态。
func (a *App) runServiceAction(action string, fn func(ctx context.Context) error) {
	if !a.beginServiceAction() {
		return
	}
	a.publish(func(s *Snapshot) {
		s.System.Service.Busy = true
		s.System.Service.BusyAction = action
		s.System.Service.ErrorKind = ""
		s.System.Service.Error = ""
	})

	go func() {
		defer a.endServiceAction()
		ctx, cancel := context.WithTimeout(context.Background(), serviceActionTimeout)
		err := fn(ctx)
		cancel()
		if err != nil {
			a.recordServiceActionError(action, err)
		} else {
			a.clearServiceActionError()
		}
		a.publish(func(s *Snapshot) {
			s.System.Service.Busy = false
			s.System.Service.BusyAction = ""
		})
		a.RefreshServiceStatus(context.Background())
	}()
}

// beginServiceAction 尝试取得单飞令牌。
func (a *App) beginServiceAction() bool {
	select {
	case a.serviceOps <- struct{}{}:
		return true
	default:
		return false
	}
}

// endServiceAction 释放单飞令牌。
func (a *App) endServiceAction() { <-a.serviceOps }

// recordServiceActionError 把服务动作失败写进状态与失败项。
func (a *App) recordServiceActionError(action string, err error) {
	kind := string(errs.KindOf(err))
	message := serviceErrorMessage(kind, err)
	a.publish(func(s *Snapshot) {
		s.System.Service.ErrorKind = kind
		s.System.Service.Error = message
	})
	a.AddFailure(PendingFailure{
		ID:      serviceFailurePrefix + action,
		Kind:    uistate.FailureKindService,
		Message: message,
		Detail:  logger.Sanitize(err.Error()),
		Action:  uistate.FailureActionRetryService,
	})
}

// clearServiceActionError 在动作成功后清除最近错误与失败项。
func (a *App) clearServiceActionError() {
	a.publish(func(s *Snapshot) {
		s.System.Service.ErrorKind = ""
		s.System.Service.Error = ""
	})
	for _, action := range []string{
		ServiceActionInstall, ServiceActionUninstall,
		ServiceActionRepair, ServiceActionReinstall,
	} {
		a.ResolveFailure(serviceFailurePrefix + action)
	}
}

// serviceProbeMessage 把探测失败分类翻译成可读原因。
//
// 未安装时不显示错误行（状态行已经说明「未安装」）；已安装但探测失败才提示
// 「未运行 / 超时 / 版本不兼容」等，且不回显 socket 路径。
func serviceProbeMessage(kind string, installed bool) string {
	if kind == "" {
		return ""
	}
	if kind == string(errs.KindServiceAbsent) && !installed {
		return ""
	}
	switch errs.Kind(kind) {
	case errs.KindServiceAbsent:
		return "提权服务未运行"
	case errs.KindNoPrivilege:
		return "没有权限访问提权服务"
	case errs.KindConflict:
		return "提权服务协议或版本不兼容，需要修复"
	case errs.KindTimeout:
		return "提权服务响应超时"
	case errs.KindUnsupported:
		return "当前平台不支持提权服务"
	default:
		return "无法连接提权服务"
	}
}

// serviceErrorMessage 按错误分类给出「发生了什么 + 下一步」。
func serviceErrorMessage(kind string, err error) string {
	switch errs.Kind(kind) {
	case errs.KindNoPrivilege:
		return "管理员授权被取消或没有权限；可重试安装，应用仍以普通权限运行"
	case errs.KindUnsupported:
		return "当前平台不支持提权服务；可继续使用进程内内核"
	case errs.KindTimeout:
		return "安装超时；请重试，或查看应用日志"
	case errs.KindInvalidConfig:
		return "安装参数或文件不合法；请重新安装应用后再试"
	default:
		return "安装失败：" + logger.Sanitize(err.Error())
	}
}

// RefreshServiceStatus 探测一次服务状态并写进快照。
func (a *App) RefreshServiceStatus(ctx context.Context) {
	a.mu.RLock()
	prober := a.serviceProber
	a.mu.RUnlock()
	if prober == nil {
		return
	}
	status, err := prober.Probe(ctx)
	if err != nil {
		a.recordServiceActionError(ServiceActionInstall, err)
		return
	}
	a.applyServiceStatus(status)
	a.onServiceProbe(ctx, status)
}

// applyServiceStatus 把探测结果合并进快照，保留进行中标记。
func (a *App) applyServiceStatus(status install.Status) {
	expected := a.ExpectedVersion()
	versionMatch := status.Running && (expected == "" || status.Version == expected)
	a.publish(func(s *Snapshot) {
		busy := s.System.Service.Busy
		busyAction := s.System.Service.BusyAction
		s.System.Service = ServiceView{
			Installed:       status.Installed,
			Running:         status.Running,
			Version:         status.Version,
			ExpectedVersion: expected,
			VersionMatch:    versionMatch,
			ProtoVersion:    status.ProtoVersion,
			Busy:            busy,
			BusyAction:      busyAction,
			ErrorKind:       status.ErrorKind,
			Error:           serviceProbeMessage(status.ErrorKind, status.Installed),
			CheckedAt:       status.CheckedAt.Unix(),
		}
	})
	if status.Running && status.Version != "" {
		a.updateSystemState(func(st *uistate.SystemState) {
			st.ServiceVersionSeen = status.Version
		})
		a.ResolveFailure(serviceFailurePrefix + ServiceActionInstall)
	}
	if status.Running && versionMatch {
		a.ResolveFailure(serviceFailurePrefix + ServiceActionRepair)
	}
}

// onServiceProbe 在探测后推进健康检查与自动恢复。
//
// 服务模式：连续 2 次 ping 失败即降级；已降级且偏好为服务模式时，服务恢复
// 后自动切回（无需重启应用）。
func (a *App) onServiceProbe(ctx context.Context, status install.Status) {
	if a.ModeActual() == ModeService {
		a.CheckServiceHealth(ctx)
		return
	}
	if a.ModePreference() == ModeService && a.ModeDegraded() && status.Running {
		a.TryRecoverRuntimeMode(ctx)
	}
}

// StartServiceWatcher 周期探测服务状态，直到上下文结束。
func (a *App) StartServiceWatcher(ctx context.Context) {
	go func() {
		ticker := time.NewTicker(serviceProbeInterval)
		defer ticker.Stop()
		a.RefreshServiceStatus(ctx)
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				a.RefreshServiceStatus(ctx)
			}
		}
	}()
}

// ServiceVersionSeen 返回最近一次成功握手的服务版本。
func (a *App) ServiceVersionSeen() string {
	return a.systemStateSnapshot().ServiceVersionSeen
}

// systemStateSnapshot 返回当前 system 段的持久化副本。
func (a *App) systemStateSnapshot() uistate.SystemState {
	a.mu.RLock()
	path := a.uistatePath
	a.mu.RUnlock()
	if path == "" {
		return uistate.DefaultSystem()
	}
	st, err := uistate.Load(path)
	if err != nil {
		return uistate.DefaultSystem()
	}
	return st.System
}
