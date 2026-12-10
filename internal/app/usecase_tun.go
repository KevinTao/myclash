package app

import (
	"context"
	"errors"
	"github.com/myclash/myclash/internal/config/store"
	"github.com/myclash/myclash/internal/config/verge"
	"os"
	"path/filepath"
)

// 说明：TUN 开关、核实与回滚。真实内核操作在服务模式下完成；测试通过
// verifyTun 与 fake 内核注入，不触碰系统网卡。

// ErrTunBusy 表示已有 TUN 切换在进行。
var ErrTunBusy = errors.New("已有 TUN 切换在进行")

// TunVerifier 核实内核是否真的接管了流量，返回 TUN 网卡名。
type TunVerifier func(ctx context.Context, settings TunSettingsView) (iface string, err error)

// tunSnapshot 是开启/关闭前的可回滚状态。
type tunSnapshot struct {
	enabled  bool
	active   bool
	settings TunSettingsView
	mode     string
}

// failureTunEnable 是 TUN 开启失败的失败项 ID。
const failureTunEnable = "tun:enable"

// SetTunVerifier 注入 TUN 核实实现；传 nil 恢复默认实现。

// SetTunVerifier 注入 TUN 核实实现；传 nil 恢复默认实现。
func (a *App) SetTunVerifier(fn TunVerifier) {
	a.mu.Lock()
	a.tunVerifier = fn
	a.mu.Unlock()
}

// EnableTun 异步开启 TUN。

// EnableTun 异步开启 TUN。
func (a *App) EnableTun() {
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), modeSwitchTimeout)
		defer cancel()
		if err := a.enableTunBlocking(ctx); err != nil {
			logWarn("开启 TUN 失败", err)
		}
	}()
}

// DisableTun 异步关闭 TUN。

// DisableTun 异步关闭 TUN。
func (a *App) DisableTun() {
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), modeSwitchTimeout)
		defer cancel()
		if err := a.disableTunBlocking(ctx); err != nil {
			logWarn("关闭 TUN 失败", err)
		} else {
			a.triggerAutoNetDiag()
		}
	}()
}

// enableTunBlocking 是同步开启实现：校验服务 → 写偏好 → 服务模式重启内核 → 核实。

// enableTunBlocking 是同步开启实现：校验服务 → 写偏好 → 服务模式重启内核 → 核实。
func (a *App) enableTunBlocking(ctx context.Context) error {
	if !a.beginTunSwitch() {
		return ErrTunBusy
	}
	defer a.endTunSwitch()

	before := a.captureTunSnapshot()
	a.captureIfaceBaseline()
	a.publishTunStarting(true)

	settings, err := a.currentTunSettings()
	if err != nil {
		a.publishTunFailure(TunFailureConfig, before)
		return err
	}
	if err := a.saveTunPreference(true, settings); err != nil {
		a.publishTunFailure(TunFailureConfig, before)
		return err
	}
	a.publishTunPreference(true, settings)

	restartErr := a.restartForTun(ctx)
	if restartErr != nil {
		// 按错误本身分类：降级可能已经把实际模式改回进程内，不能再据此判断。
		kind := tunRestartFailureKind(restartErr)
		a.rollbackTun(before, kind, restartErr)
		return restartErr
	}

	iface, verifyErr := a.verifyTun(ctx, settings)
	if verifyErr != nil {
		a.rollbackTun(before, tunFailureKind(verifyErr), verifyErr)
		return verifyErr
	}
	a.finishTunOn(iface, settings)
	return nil
}

// restartForTun 在服务模式下用当前偏好重启内核（必要时先切服务模式）。

// restartForTun 在服务模式下用当前偏好重启内核（必要时先切服务模式）。
func (a *App) restartForTun(ctx context.Context) error {
	if a.ModeActual() == ModeService {
		return a.restartKernelForMode(ctx, ModeService)
	}
	return a.switchRuntimeMode(ctx, ModeService)
}

// disableTunBlocking 是同步关闭实现：写偏好 → 非 TUN 重启 → 核实关闭。

// disableTunBlocking 是同步关闭实现：写偏好 → 切回进程内模式重启 → 核实关闭。
//
// 平时停留在进程内模式，只有开启 TUN 时才进入服务模式；关闭 TUN 时自动切回
// 进程内模式，避免无 TUN 时仍依赖提权服务并反复触发降级提示。
func (a *App) disableTunBlocking(ctx context.Context) error {
	if !a.beginTunSwitch() {
		return ErrTunBusy
	}
	defer a.endTunSwitch()

	before := a.captureTunSnapshot()
	a.publishTunStarting(false)

	if err := a.saveTunPreference(false, before.settings); err != nil {
		a.publishTunFailure(TunFailureConfig, before)
		return err
	}
	a.publishTunPreference(false, before.settings)

	var err error
	if a.ModeActual() == ModeService || a.ModePreference() == ModeService {
		err = a.switchRuntimeMode(ctx, ModeEmbedded)
	} else {
		err = a.restartKernelForMode(ctx, ModeEmbedded)
	}
	if err != nil {
		a.rollbackTun(before, TunFailureKernelRejected, err)
		return err
	}
	if err := a.verifyTunOff(ctx); err != nil {
		a.rollbackTun(before, tunFailureKind(err), err)
		return err
	}
	a.writeTunMarker(false)
	a.publish(func(s *Snapshot) {
		s.System.Tun = TunView{Enabled: false, Active: false, Settings: before.settings}
	})
	a.ResolveFailure(failureTunEnable)
	a.sendSystemNotification("TUN 已关闭", "流量不再由内核接管，已切回进程内模式。")
	return nil
}

// verifyTun 用注入的实现或默认实现核实接管。

// tunPreferenceEnabled 报告 verge.yaml 中的 TUN 偏好是否为开启。
func (a *App) tunPreferenceEnabled() bool {
	dir := a.DataDir()
	if dir == "" {
		return false
	}
	cfg, err := verge.Load(verge.Path(dir))
	return err == nil && cfg.EnableTunMode
}

// captureTunSnapshot 记录开启/关闭前的偏好与模式。
func (a *App) captureTunSnapshot() tunSnapshot {
	settings, _ := a.currentTunSettings()
	dir := a.DataDir()
	enabled := false
	if dir != "" {
		if cfg, err := verge.Load(verge.Path(dir)); err == nil {
			enabled = cfg.EnableTunMode
		}
	}
	return tunSnapshot{
		enabled: enabled, active: a.Snapshot().System.Tun.Active, settings: settings, mode: a.ModeActual(),
	}
}

// currentTunSettings 读取已保存的 TUN 白名单设置。

// currentTunSettings 读取已保存的 TUN 白名单设置。
func (a *App) currentTunSettings() (TunSettingsView, error) {
	dir := a.DataDir()
	if dir == "" {
		return tunSettingsView(verge.DefaultTun()), nil
	}
	cfg, err := verge.Load(verge.Path(dir))
	if err != nil {
		return TunSettingsView{}, err
	}
	return tunSettingsView(cfg.Tun), nil
}

// saveTunPreference 把开关与设置写入 verge.yaml。

// saveTunPreference 把开关与设置写入 verge.yaml。
func (a *App) saveTunPreference(enabled bool, settings TunSettingsView) error {
	dir := a.DataDir()
	if dir == "" {
		return errors.New("数据目录未就绪")
	}
	cfg, err := verge.Load(verge.Path(dir))
	if err != nil {
		return err
	}
	cfg.EnableTunMode = enabled
	cfg.Tun = vergeTunSettings(settings)
	return verge.Save(verge.Path(dir), cfg)
}

// publishTunStarting 标记 TUN 切换进行中。

// publishTunStarting 标记 TUN 切换进行中。
func (a *App) publishTunStarting(enabled bool) {
	a.publish(func(s *Snapshot) {
		s.System.Tun.Enabled = enabled
		s.System.Tun.Starting = true
		s.System.Tun.FailureKind = ""
		s.System.Tun.Failure = ""
	})
}

// publishTunPreference 更新偏好（不改变 Active）。

// publishTunPreference 更新偏好（不改变 Active）。
func (a *App) publishTunPreference(enabled bool, settings TunSettingsView) {
	a.publish(func(s *Snapshot) {
		s.System.Tun.Enabled = enabled
		s.System.Tun.Settings = settings
	})
}

// publishTunFailure 在切换前失败时恢复偏好并记录分类。

// publishTunFailure 在切换前失败时恢复偏好并记录分类。
func (a *App) publishTunFailure(kind string, before tunSnapshot) {
	a.publish(func(s *Snapshot) {
		tun := &s.System.Tun
		tun.Enabled, tun.Starting, tun.Settings = before.enabled, false, before.settings
		tun.FailureKind, tun.Failure = kind, tunFailureText(kind)
	})
}

// finishTunOn 记录接管成功。

// finishTunOn 记录接管成功。
func (a *App) finishTunOn(iface string, settings TunSettingsView) {
	a.writeTunMarker(true)
	a.publish(func(s *Snapshot) {
		s.System.Tun = TunView{
			Enabled: true, Active: true, Interface: iface, Settings: settings,
		}
	})
	a.ResolveFailure(failureTunEnable)
	a.sendSystemNotification("TUN 已开启", "全部流量将由内核接管。")
	a.triggerAutoNetDiag()
}

// rollbackTun 回滚到开启/关闭前的偏好与模式，并记录失败项。

// rollbackTun 回滚到开启/关闭前的偏好与模式，并记录失败项。
func (a *App) rollbackTun(before tunSnapshot, kind string, cause error) {
	a.mu.Lock()
	a.tunRollback = true
	a.mu.Unlock()
	defer func() {
		a.mu.Lock()
		a.tunRollback = false
		a.mu.Unlock()
	}()
	_ = a.saveTunPreference(before.enabled, before.settings)
	a.publishTunPreference(before.enabled, before.settings)

	// 内核健康、只是配置/核实失败时，恢复操作前的模式和偏好；
	// 内核本身启动失败时不再强行回到服务模式，交给降级路径恢复进程内内核。
	var iface string
	var active bool
	if tunFailureNeedsModeRestore(kind) {
		ctx, cancel := context.WithTimeout(context.Background(), degradeRestartTimeout)
		defer cancel()
		var restoreErr error
		if before.mode != a.ModeActual() {
			restoreErr = a.switchRuntimeMode(ctx, before.mode)
		} else {
			restoreErr = a.restartKernelForMode(ctx, a.ModeActual())
		}
		if restoreErr == nil && before.active && a.ModeActual() == ModeService && !a.ModeDegraded() {
			iface, restoreErr = a.verifyTun(ctx, before.settings)
			active = restoreErr == nil
		}
		if restoreErr != nil {
			logWarn("核实 TUN 回滚状态失败", restoreErr)
		}
	} else if !before.enabled && before.mode == ModeEmbedded && a.ModeActual() == ModeEmbedded {
		// 从进程内模式开启 TUN 失败后，还原模式偏好为进程内并清除降级态，
		// 避免后台持续重试服务模式并重复弹出降级通知。
		a.setModePreference(ModeEmbedded)
		a.setModeView(ModeEmbedded, false, "")
		a.ResolveFailure(failureModeDegrade)
	}
	// 降级后不得保留「TUN 已开启」的假象（data-model §3.1）。
	enabled := before.enabled
	if a.ModeDegraded() {
		enabled, active, iface = false, false, ""
	}
	a.writeTunMarker(active)
	a.publish(func(s *Snapshot) {
		s.System.Tun = TunView{
			Enabled: enabled, Active: active, Interface: iface,
			FailureKind: kind, Failure: tunFailureText(kind), Settings: before.settings,
		}
	})
	a.AddFailure(PendingFailure{
		ID: failureTunEnable, Kind: "tun",
		Message: "TUN 操作失败，已恢复到操作前的可用状态",
		Detail:  cause.Error(), Action: "retryTun",
	})
}

// SaveTunSettings 保存 TUN 设置；TUN 已接管时按新设置重建并重启内核。

// SaveTunSettings 保存 TUN 设置；TUN 已接管时按新设置重建并重启内核。
func (a *App) SaveTunSettings(view TunSettingsView) error {
	settings := vergeTunSettings(view).Normalize()
	active := a.Snapshot().System.Tun.Active
	enabled := a.Snapshot().System.Tun.Enabled
	if err := a.saveTunPreference(enabled, tunSettingsView(settings)); err != nil {
		return err
	}
	a.publish(func(s *Snapshot) {
		s.System.Tun.Settings = tunSettingsView(settings)
		s.System.Tun.Starting = active
	})
	if !active {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), modeSwitchTimeout)
	defer cancel()
	if err := a.restartKernelForMode(ctx, a.ModeActual()); err != nil {
		a.ReportTunSettingsFailure(err)
		return err
	}
	if _, err := a.verifyTun(ctx, tunSettingsView(settings)); err != nil {
		a.ReportTunSettingsFailure(err)
		return err
	}
	a.publish(func(s *Snapshot) { s.System.Tun.Starting = false })
	return nil
}

// ReportTunSettingsFailure 记录「设置已保存但重建失败」，并清除进行中态。

// ReportTunSettingsFailure 记录「设置已保存但重建失败」，并清除进行中态。
func (a *App) ReportTunSettingsFailure(err error) {
	if err == nil {
		return
	}
	kind := tunFailureKind(err)
	a.publish(func(s *Snapshot) {
		s.System.Tun.Starting = false
		s.System.Tun.Active = false
		s.System.Tun.FailureKind = kind
		s.System.Tun.Failure = tunFailureText(kind)
	})
	a.AddFailure(PendingFailure{
		ID: "tun:settings", Kind: "tun",
		Message: "TUN 设置已保存，但重建配置失败",
		Detail:  err.Error(), Action: "retryTun",
	})
}

// RecoverTunPreference 启动自愈：服务不可用时关闭 TUN 偏好并通知一次。

// RecoverTunPreference 启动自愈：服务不可用时关闭 TUN 偏好并通知一次。
func (a *App) RecoverTunPreference(ctx context.Context) {
	dir := a.DataDir()
	if dir == "" {
		return
	}
	cfg, err := verge.Load(verge.Path(dir))
	if err != nil || !cfg.EnableTunMode {
		return
	}
	if a.ModeActual() == ModeService {
		a.publish(func(s *Snapshot) {
			s.System.Tun.Enabled = true
			s.System.Tun.Settings = tunSettingsView(cfg.Tun)
		})
		return
	}
	cfg.EnableTunMode = false
	if saveErr := verge.Save(verge.Path(dir), cfg); saveErr != nil {
		logWarn("启动时关闭 TUN 偏好失败", saveErr)
	}
	a.publish(func(s *Snapshot) {
		s.System.Tun = TunView{
			Enabled: false, Active: false, FailureKind: TunFailureService,
			Failure:  tunFailureText(TunFailureService),
			Settings: tunSettingsView(cfg.Tun),
		}
	})
	a.AddFailure(PendingFailure{
		ID: failureTunEnable, Kind: "tun",
		Message: "启动时提权服务不可用，TUN 已自动关闭",
		Detail:  TunFailureService, Action: "retryTun",
	})
	a.notifyEvent("tun:autoOff", "TUN 已自动关闭",
		"提权服务不可用，应用以普通权限运行；代理仍可用。")
	a.writeTunMarker(false)
}

// writeTunMarker 写入或清除 tun.active 残留标记。

// writeTunMarker 写入或清除 tun.active 残留标记。
func (a *App) writeTunMarker(active bool) {
	dir := a.DataDir()
	if dir == "" {
		return
	}
	path := filepath.Join(dir, "tun.active")
	if !active {
		if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
			logWarn("清理 TUN 标记失败", err)
		}
		return
	}
	if err := store.WriteFileAtomic(path, []byte("1\n"), 0o600); err != nil {
		logWarn("写入 TUN 标记失败", err)
	}
}

// tunFailureNeedsModeRestore 报告该失败是否需要把内核恢复到操作前的模式。

// beginTunSwitch 尝试取得 TUN 单飞令牌。
func (a *App) beginTunSwitch() bool {
	select {
	case a.tunOps <- struct{}{}:
		return true
	default:
		return false
	}
}

// endTunSwitch 释放 TUN 单飞令牌。

// endTunSwitch 释放 TUN 单飞令牌。
func (a *App) endTunSwitch() { <-a.tunOps }
