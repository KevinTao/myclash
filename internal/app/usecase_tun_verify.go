package app

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/myclash/myclash/internal/errs"
)

// 说明：TUN 接管核实与失败分类。

// verifyTun 用注入的实现或默认实现核实接管。
func (a *App) verifyTun(ctx context.Context, settings TunSettingsView) (string, error) {
	a.mu.RLock()
	fn := a.tunVerifier
	a.mu.RUnlock()
	if fn != nil {
		return fn(ctx, settings)
	}
	return a.pollTunTakeover(ctx, settings)
}

// captureIfaceBaseline 记录开启前的网卡名，用于识别本次新建的 TUN 网卡。
func (a *App) captureIfaceBaseline() {
	names, err := a.interfaceNames()
	if err != nil {
		return
	}
	baseline := make(map[string]bool, len(names))
	for _, name := range names {
		baseline[name] = true
	}
	a.mu.Lock()
	a.tunIfaceBaseline = baseline
	a.mu.Unlock()
}

// pollTunTakeover 轮询「/configs 与网卡」直到接管成立或预算耗尽。
//
// 内核的 TUN 监听是异步建立的：刚启动时 /configs 可能仍报 enable=false，
// 网卡也要过一会儿才出现。只看一次会产生「内核未启用 TUN」的假失败。
func (a *App) pollTunTakeover(ctx context.Context, settings TunSettingsView) (string, error) {
	a.mu.RLock()
	budget := a.tunVerifyBudget
	a.mu.RUnlock()
	if budget <= 0 {
		budget = 8 * time.Second
	}
	deadline := time.Now().Add(budget)
	var lastErr error
	for {
		iface, err := a.checkTunTakeover(ctx, settings)
		if err == nil {
			return iface, nil
		}
		lastErr = err
		if time.Now().After(deadline) {
			return "", lastErr
		}
		select {
		case <-ctx.Done():
			return "", lastErr
		case <-time.After(250 * time.Millisecond):
		}
	}
}

// checkTunTakeover 做一次核实：新出现的 TUN 网卡或 /configs 的 enable 为真。
func (a *App) checkTunTakeover(ctx context.Context, settings TunSettingsView) (string, error) {
	names, err := a.interfaceNames()
	if err != nil {
		return "", err
	}
	a.mu.RLock()
	baseline := a.tunIfaceBaseline
	a.mu.RUnlock()
	newNames := make([]string, 0, len(names))
	for _, name := range names {
		if baseline == nil || !baseline[name] {
			newNames = append(newNames, name)
		}
	}
	if iface, ok := matchTunInterface(newNames, settings.Device); ok {
		return iface, nil
	}

	cli := a.kernelClientOrNil()
	if cli == nil {
		return "", errors.New("内核不可用，无法核实 TUN")
	}
	cfg, cfgErr := cli.Configs(ctx)
	if cfgErr != nil {
		return "", cfgErr
	}
	if !cfg.Tun.Enable {
		return "", errors.New("内核未启用 TUN，且未出现新的 TUN 网卡")
	}
	if iface, ok := matchTunInterface(names, settings.Device); ok {
		return iface, nil
	}
	return "", errors.New("内核报告 TUN 已启用，但未找到网卡")
}

// verifyTunOff 轮询直到内核确实关闭 TUN（关闭同样需要一点时间）。
func (a *App) verifyTunOff(ctx context.Context) error {
	cli := a.kernelClientOrNil()
	if cli == nil {
		return nil
	}
	deadline := time.Now().Add(a.verifyBudget())
	var lastErr error
	for {
		cfg, err := cli.Configs(ctx)
		if err == nil && !cfg.Tun.Enable {
			return nil
		}
		if err != nil {
			lastErr = err
		} else if cfg.Tun.Enable {
			lastErr = errors.New("内核仍在 TUN 模式")
		}
		if time.Now().After(deadline) {
			return lastErr
		}
		select {
		case <-ctx.Done():
			return lastErr
		case <-time.After(250 * time.Millisecond):
		}
	}
}

// verifyBudget 返回等待 TUN 状态变化的预算。
func (a *App) verifyBudget() time.Duration {
	a.mu.RLock()
	defer a.mu.RUnlock()
	if a.tunVerifyBudget <= 0 {
		return 8 * time.Second
	}
	return a.tunVerifyBudget
}

// interfaceNames 返回本机网卡名，注入缺失时回退系统实现。

// interfaceNames 返回本机网卡名，注入缺失时回退系统实现。
func (a *App) interfaceNames() ([]string, error) {
	a.mu.RLock()
	fn := a.ifaceLister
	a.mu.RUnlock()
	if fn == nil {
		fn = listInterfaceNames
	}
	return fn()
}

// matchTunInterface 按自定义名或平台前缀匹配 TUN 网卡。

// matchTunInterface 按自定义名或平台前缀匹配 TUN 网卡。
func matchTunInterface(names []string, device string) (string, bool) {
	if device != "" {
		for _, name := range names {
			if name == device {
				return name, true
			}
		}
		return "", false
	}
	prefixes := []string{"utun", "Meta", "mihomo", "tun", "TUN", "wg"}
	for _, name := range names {
		for _, prefix := range prefixes {
			if strings.HasPrefix(name, prefix) {
				return name, true
			}
		}
	}
	return "", false
}

// captureTunSnapshot 记录开启/关闭前的偏好与模式。

// tunRestartFailureKind 把「重建内核失败」映射为界面分类。
func tunRestartFailureKind(err error) string {
	switch errs.KindOf(err) {
	case errs.KindServiceAbsent, errs.KindNoPrivilege:
		return TunFailureService
	case errs.KindTimeout:
		return TunFailureTimeout
	case errs.KindInvalidConfig:
		return TunFailureConfig
	default:
		return TunFailureKernelRejected
	}
}

// tunFailureNeedsModeRestore 报告该失败是否需要把内核恢复到操作前的模式。
func tunFailureNeedsModeRestore(kind string) bool {
	switch kind {
	case TunFailureVerify, TunFailureTimeout, TunFailureConfig:
		return true
	default:
		return false
	}
}

// tunFailureKind 把核实错误映射为界面分类。

// tunFailureKind 把核实错误映射为界面分类。
func tunFailureKind(err error) string {
	switch errs.KindOf(err) {
	case errs.KindNoPrivilege:
		return TunFailurePermission
	case errs.KindServiceAbsent:
		return TunFailureService
	case errs.KindTimeout:
		return TunFailureTimeout
	case errs.KindInvalidConfig:
		return TunFailureConfig
	default:
		return TunFailureVerify
	}
}

// tunFailureText 返回失败分类的可读原因（界面会按分类再本地化）。

// tunFailureText 返回失败分类的可读原因（界面会按分类再本地化）。
func tunFailureText(kind string) string {
	switch kind {
	case TunFailurePermission:
		return "管理员授权被拒绝"
	case TunFailureService:
		return "提权服务不可用"
	case TunFailureConfig:
		return "配置被拒绝"
	case TunFailureTimeout:
		return "等待内核就绪超时"
	case TunFailureKernelRejected:
		return "内核拒绝了 TUN 配置"
	case TunFailureVerify:
		return "未核实到 TUN 接管"
	default:
		return "未知原因"
	}
}

// beginTunSwitch 尝试取得 TUN 单飞令牌。
