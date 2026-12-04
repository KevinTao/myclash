package app

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/myclash/myclash/internal/config/uistate"
	"github.com/myclash/myclash/internal/config/verge"
	"github.com/myclash/myclash/internal/errs"
	"github.com/myclash/myclash/internal/privilege/proto"
)

// 运行模式的时序与失败阈值。
const (
	// serviceHealthTimeout 是单次健康检查的上限。
	serviceHealthTimeout = 2 * time.Second
	// modeSwitchTimeout 是切换模式的整体上限（含内核重启）。
	modeSwitchTimeout = 120 * time.Second
	// degradeFailureThreshold 是连续健康检查失败多少次后降级。
	degradeFailureThreshold = 2
	// modePhasePollInterval 是等待内核阶段的轮询间隔。
	modePhasePollInterval = 10 * time.Millisecond
	// degradeRestartTimeout 是降级后重启进程内内核的上限。
	degradeRestartTimeout = 90 * time.Second
)

// 降级原因分类（data-model §3）。
const (
	// DegradePermission 表示授权被拒或无权限。
	DegradePermission = "permission"
	// DegradeNotInstalled 表示服务未安装。
	DegradeNotInstalled = "notInstalled"
	// DegradeNotRunning 表示服务未运行或握手失败。
	DegradeNotRunning = "notRunning"
	// DegradeProtoMismatch 表示协议/版本不匹配。
	DegradeProtoMismatch = "protoMismatch"
	// DegradeTimeout 表示服务或内核超时。
	DegradeTimeout = "timeout"
	// DegradeCoreStartFailed 表示服务模式内核启动失败。
	DegradeCoreStartFailed = "coreStartFailed"
)

// 模式相关失败项 ID。
const (
	// failureModeSwitch 是切换运行模式失败的失败项 ID。
	failureModeSwitch = "mode:switch"
	// failureModeDegrade 是降级事件的失败项 ID。
	failureModeDegrade = "mode:degrade"
)

// ErrModeBusy 表示已有模式切换在进行。
var ErrModeBusy = errors.New("已有运行模式切换在进行")

// ModePreference 返回运行模式偏好（embedded/service）。
func (a *App) ModePreference() string {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.modePreference
}

// ModeActual 返回实际生效模式（embedded/service/starting）。
func (a *App) ModeActual() string {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.modeActual
}

// ModeDegraded 报告是否已从服务模式降级。
func (a *App) ModeDegraded() bool {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.modeDegraded
}

// ModeReason 返回降级原因分类。
func (a *App) ModeReason() string {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.modeReason
}

// SwitchRuntimeMode 记录模式偏好并异步切换；单飞期间忽略重复请求。
func (a *App) SwitchRuntimeMode(preference string) {
	if preference != ModeService && preference != ModeEmbedded {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), modeSwitchTimeout)
		defer cancel()
		if err := a.switchRuntimeMode(ctx, preference); err != nil {
			a.recordModeFailure(err)
		}
	}()
}

// switchRuntimeMode 是同步切换实现，测试可直接调用。
func (a *App) switchRuntimeMode(ctx context.Context, preference string) error {
	if preference != ModeService && preference != ModeEmbedded {
		return errs.Wrap(errs.KindInvalidConfig, "切换运行模式",
			fmt.Errorf("未知模式 %q", preference))
	}
	if !a.beginModeSwitch() {
		return ErrModeBusy
	}
	defer a.endModeSwitch()

	a.setModePreference(preference)
	if preference == ModeEmbedded {
		return a.switchToEmbedded(ctx)
	}
	return a.switchToService(ctx)
}

// switchToEmbedded 停服务模式内核并回到进程内模式。
func (a *App) switchToEmbedded(ctx context.Context) error {
	if a.ModeActual() == ModeService {
		if err := a.stopServiceCore(ctx); err != nil {
			logWarn("停止服务模式内核失败", err)
		}
	}
	a.setModeView(ModeEmbedded, false, "")
	if err := a.restartKernelForMode(ctx, ModeEmbedded); err != nil {
		return err
	}
	a.ResolveFailure(failureModeDegrade)
	a.ResolveFailure(failureModeSwitch)
	return nil
}

// switchToService 校验服务后切换到服务模式；失败回退进程内并记录降级。
func (a *App) switchToService(ctx context.Context) error {
	if err := a.validateServiceReady(ctx); err != nil {
		a.markModeDegraded(degradeReasonOf(err))
		return err
	}
	a.setModeView(ModeStarting, false, "")
	if err := a.restartKernelForMode(ctx, ModeService); err != nil {
		a.degradeToEmbedded(DegradeCoreStartFailed)
		return err
	}
	a.setModeView(ModeService, false, "")
	a.ResolveFailure(failureModeSwitch)
	return nil
}

// activateRuntimeMode 交换内核激活槽位；不启动内核。
func (a *App) activateRuntimeMode(mode string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if mode == ModeService && a.serviceEngine != nil && a.serviceREST != nil {
		a.modeActual = ModeService
		a.kernel = a.serviceEngine
		a.kernelClient = a.serviceREST
		return
	}
	a.modeActual = ModeEmbedded
	a.kernel = a.embeddedEngine
	a.kernelClient = a.embeddedClient
}

// restartKernelForMode 停止当前内核、切换引擎，并用最近配置重启。
func (a *App) restartKernelForMode(ctx context.Context, mode string) error {
	a.stopKernelOnly()
	a.activateRuntimeMode(mode)

	a.mu.RLock()
	cfg := append([]byte(nil), a.lastKernelCfg...)
	item := a.lastKernelItem
	a.mu.RUnlock()
	if len(cfg) == 0 {
		// 还没有配置：只切换引擎，等首次 Restore 时再启动。
		return nil
	}
	a.startKernel(cfg, item)
	return a.waitKernelPhase(ctx, PhaseReady, PhaseFailed)
}

// stopKernelOnly 停止当前激活的内核与观测，不触碰系统代理。
func (a *App) stopKernelOnly() {
	a.stopTraffic()
	a.stopConnectionsSampler()
	a.stopKernelLogStream()

	a.mu.RLock()
	eng := a.kernel
	a.mu.RUnlock()
	if eng != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		_ = eng.Stop(ctx)
		cancel()
	}
	a.publish(func(s *Snapshot) {
		s.Run.Phase = PhaseNotRunning
	})
}

// waitKernelPhase 等待内核进入目标阶段之一或上下文结束。
func (a *App) waitKernelPhase(ctx context.Context, want ...Phase) error {
	for {
		a.flush()
		phase := a.Snapshot().Run.Phase
		for _, target := range want {
			if phase == target {
				if phase == PhaseFailed {
					return errs.Wrap(errs.KindCoreNotReady, "启动内核",
						errors.New(a.Snapshot().Run.FailureDetail))
				}
				return nil
			}
		}
		select {
		case <-ctx.Done():
			return errs.Wrap(errs.KindTimeout, "等待内核就绪", ctx.Err())
		case <-time.After(modePhasePollInterval):
		}
	}
}

// validateServiceReady 用 ping 与版本比对确认服务可用于服务模式。
func (a *App) validateServiceReady(ctx context.Context) error {
	a.mu.RLock()
	cli := a.serviceClient
	a.mu.RUnlock()
	if cli == nil {
		return errs.Wrap(errs.KindServiceAbsent, "切换运行模式",
			errors.New("提权服务不可用"))
	}
	pingCtx, cancel := context.WithTimeout(ctx, serviceHealthTimeout)
	defer cancel()
	ping, err := cli.Ping(pingCtx)
	if err != nil {
		return err
	}
	if expected := a.ExpectedVersion(); expected != "" && ping.Version != expected {
		return proto.AsError("切换运行模式", proto.CodeVersionMismatch,
			"服务版本与应用不一致，需要修复")
	}
	return nil
}

// stopServiceCore 请求服务停止内核；服务不在时视为成功。
func (a *App) stopServiceCore(ctx context.Context) error {
	a.mu.RLock()
	cli := a.serviceClient
	a.mu.RUnlock()
	if cli == nil {
		return nil
	}
	stopCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	_, err := cli.StopCore(stopCtx)
	if err != nil && errs.KindOf(err) != errs.KindServiceAbsent {
		return err
	}
	return nil
}

// CheckServiceHealth 做一次服务健康检查；连续失败达到阈值即降级。
func (a *App) CheckServiceHealth(ctx context.Context) {
	if a.ModeActual() != ModeService {
		a.resetDegradeFails()
		return
	}
	a.mu.RLock()
	cli := a.serviceClient
	a.mu.RUnlock()
	if cli == nil {
		a.recordHealthFailure(errs.Wrap(errs.KindServiceAbsent, "检查服务健康",
			errors.New("服务客户端不可用")))
		return
	}
	pingCtx, cancel := context.WithTimeout(ctx, serviceHealthTimeout)
	defer cancel()
	if _, err := cli.Ping(pingCtx); err != nil {
		a.recordHealthFailure(err)
		return
	}
	a.resetDegradeFails()
}

// recordHealthFailure 累计连续失败；达到阈值触发降级。
func (a *App) recordHealthFailure(err error) {
	a.mu.Lock()
	a.degradeFails++
	fails := a.degradeFails
	a.mu.Unlock()
	if fails < degradeFailureThreshold {
		return
	}
	a.degradeToEmbedded(degradeReasonOf(err))
}

// resetDegradeFails 清零连续失败计数。
func (a *App) resetDegradeFails() {
	a.mu.Lock()
	a.degradeFails = 0
	a.mu.Unlock()
}

// degradeToEmbedded 在服务模式下发生故障时降级到进程内模式。
//
// 它只处理「已经在服务模式」的降级；切换服务模式在启动内核前失败时由
// markModeDegraded 记录，不需要重启内核。
func (a *App) degradeToEmbedded(reason string) {
	a.mu.Lock()
	if a.modeDegraded || a.modeActual != ModeService {
		a.mu.Unlock()
		return
	}
	a.mu.Unlock()

	a.markModeDegraded(reason)
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), degradeRestartTimeout)
		defer cancel()
		_ = a.stopServiceCore(ctx)
		if err := a.restartKernelForMode(ctx, ModeEmbedded); err != nil {
			logWarn("降级后重启进程内内核失败", err)
		}
	}()
}

// markModeDegraded 记录降级状态、关闭 TUN、写失败项并通知一次。
func (a *App) markModeDegraded(reason string) {
	a.mu.Lock()
	a.modeDegraded = true
	a.modeActual = ModeEmbedded
	a.modeReason = reason
	a.kernel = a.embeddedEngine
	a.kernelClient = a.embeddedClient
	a.degradeFails = 0
	preference := a.modePreference
	a.mu.Unlock()

	a.publishModeView(ModeEmbedded, true, reason, preference)
	a.forceTunOff()
	a.AddFailure(PendingFailure{
		ID: failureModeDegrade, Kind: "service",
		Message: "提权服务不可用，已降级到进程内内核；TUN 已关闭",
		Detail:  reason, Action: "retryService",
	})
	a.notifyEvent("mode:degrade", "已降级到进程内模式",
		"提权服务不可用，代理仍可用；TUN 已关闭。")
}

// TryRecoverRuntimeMode 在服务恢复后按偏好自动回到服务模式。
func (a *App) TryRecoverRuntimeMode(ctx context.Context) {
	if a.ModePreference() != ModeService || !a.ModeDegraded() {
		return
	}
	if a.ModeActual() != ModeEmbedded || a.ModeReason() == DegradeCoreStartFailed {
		return
	}
	if err := a.validateServiceReady(ctx); err != nil {
		return
	}
	if err := a.switchRuntimeMode(ctx, ModeService); err != nil && !errors.Is(err, ErrModeBusy) {
		logWarn("自动恢复服务模式失败", err)
	}
}

// RestoreRuntimeMode 在启动时按 TUN 偏好与模式确定引擎；未开启 TUN 时保持进程内模式，
// 仅在需要 TUN 时进入服务模式，服务不可用则降级但不阻塞启动。
func (a *App) RestoreRuntimeMode(ctx context.Context) {
	if !a.tunPreferenceEnabled() {
		a.setModePreference(ModeEmbedded)
		a.activateRuntimeMode(ModeEmbedded)
		a.setModeView(ModeEmbedded, false, "")
		return
	}
	a.setModePreference(a.ModePreference())
	if a.ModePreference() != ModeService {
		a.activateRuntimeMode(ModeEmbedded)
		a.setModeView(ModeEmbedded, false, "")
		return
	}
	if err := a.validateServiceReady(ctx); err != nil {
		reason := degradeReasonOf(err)
		a.activateRuntimeMode(ModeEmbedded)
		a.setModeView(ModeEmbedded, true, reason)
		a.forceTunOff()
		a.AddFailure(PendingFailure{
			ID: failureModeDegrade, Kind: "service",
			Message: "启动时提权服务不可用，已退回进程内模式；TUN 已关闭",
			Detail:  reason, Action: "retryService",
		})
		a.notifyEvent("mode:startup", "已退回进程内模式",
			"提权服务不可用，应用以普通权限运行；TUN 已关闭。")
		return
	}
	a.activateRuntimeMode(ModeService)
	a.setModeView(ModeService, false, "")
}

// setModePreference 记录偏好并持久化到 ui_state.json。
func (a *App) setModePreference(preference string) {
	a.mu.Lock()
	a.modePreference = preference
	a.mu.Unlock()
	a.updateSystemState(func(st *uistate.SystemState) {
		st.Mode = preference
	})
	a.publish(func(s *Snapshot) {
		s.System.Mode.Preference = preference
	})
}

// setModeView 更新实际模式与降级状态并写入快照。
func (a *App) setModeView(actual string, degraded bool, reason string) {
	a.mu.Lock()
	a.modeActual = actual
	a.modeDegraded = degraded && actual == ModeEmbedded
	a.modeReason = reason
	preference := a.modePreference
	a.mu.Unlock()
	a.publishModeView(actual, degraded && actual == ModeEmbedded, reason, preference)
}

// publishModeView 把模式状态写入快照。
//
// 时间在入队前取好：publish 的闭包在持写锁时执行，闭包里不能再调用会加锁
// 的访问器。
func (a *App) publishModeView(actual string, degraded bool, reason, preference string) {
	since := a.nowTime().Unix()
	a.publish(func(s *Snapshot) {
		s.System.Mode = ModeView{
			Preference:    preference,
			Actual:        actual,
			Degraded:      degraded,
			DegradeReason: reason,
			Since:         since,
		}
	})
}

// recordModeFailure 把切换失败写进失败项。
func (a *App) recordModeFailure(err error) {
	if errors.Is(err, ErrModeBusy) {
		return
	}
	a.AddFailure(PendingFailure{
		ID: failureModeSwitch, Kind: "service",
		Message: "切换到服务模式失败", Detail: err.Error(), Action: "retryService",
	})
}

// forceTunOff 关闭 TUN 偏好并清空运行状态；降级时不得保留「TUN 已开启」。
func (a *App) forceTunOff() {
	dir := a.DataDir()
	if dir != "" {
		cfg, err := verge.Load(verge.Path(dir))
		if err == nil && cfg.EnableTunMode {
			cfg.EnableTunMode = false
			if saveErr := verge.Save(verge.Path(dir), cfg); saveErr != nil {
				logWarn("关闭 TUN 偏好失败", saveErr)
			}
		}
	}
	a.publish(func(s *Snapshot) {
		s.System.Tun.Enabled = false
		s.System.Tun.Active = false
		s.System.Tun.Starting = false
	})
}

// degradeReasonOf 把错误映射为降级原因分类。
func degradeReasonOf(err error) string {
	switch errs.KindOf(err) {
	case errs.KindNoPrivilege:
		return DegradePermission
	case errs.KindServiceAbsent:
		return DegradeNotRunning
	case errs.KindConflict:
		return DegradeProtoMismatch
	case errs.KindTimeout:
		return DegradeTimeout
	case errs.KindUnsupported:
		return DegradeNotInstalled
	default:
		return DegradeCoreStartFailed
	}
}

// beginModeSwitch 尝试取得模式切换令牌。
func (a *App) beginModeSwitch() bool {
	select {
	case a.modeOps <- struct{}{}:
		return true
	default:
		return false
	}
}

// endModeSwitch 释放模式切换令牌。
func (a *App) endModeSwitch() { <-a.modeOps }
