package app

import (
	"errors"
	"fmt"
	"strings"

	"github.com/myclash/myclash/internal/config/verge"
	"github.com/myclash/myclash/internal/errs"
)

// 支持的 6 类全局热键动作标识（ST-28）。
const (
	HotkeyToggleWindow   = "open_or_close_dashboard"
	HotkeyModeRule       = "clash_mode_rule"
	HotkeyModeGlobal     = "clash_mode_global"
	HotkeyModeDirect     = "clash_mode_direct"
	HotkeyToggleSysproxy = "toggle_system_proxy"
	HotkeyToggleTun      = "toggle_tun_mode"
)

// hotkeyRegistrar 是全局热键系统注册面（生产为 mygo.GlobalShortcut，测试为替身）。
type hotkeyRegistrar interface {
	// Register 注册单个全局热键及触发回调。
	Register(accelerator string, fn func()) error
	// Unregister 反注册指定快捷键。
	Unregister(accelerator string)
	// UnregisterAll 反注册当前应用已注册的全部热键。
	UnregisterAll()
}

// HotkeyBinding 表示一条已解析的「动作 -> 快捷键」映射。
type HotkeyBinding struct {
	// Action 是热键动作标识。
	Action string
	// Accelerator 是快捷键组合字符串（如 CmdOrCtrl+Shift+M）。
	Accelerator string
}

// SetHotkeys 注入全局热键注册器与窗口显示/隐藏回调。
func (a *App) SetHotkeys(reg hotkeyRegistrar, toggleWindow func()) {
	a.mu.Lock()
	a.hotkeys = reg
	a.toggleWindow = toggleWindow
	a.mu.Unlock()
}

// SaveHotkeys 校验冲突、保存热键配置并立即重新注册或反注册系统热键（ST-28）。
func (a *App) SaveHotkeys(enabled bool, bindings []string) error {
	parsed, err := parseAndValidateHotkeys(bindings)
	if err != nil {
		return err
	}
	normalized := formatHotkeyBindings(parsed)
	if err := a.UpdateSettings(func(cfg *verge.Config) error {
		cfg.EnableGlobalHotkey = enabled
		cfg.Hotkeys = normalized
		return nil
	}); err != nil {
		return err
	}
	return a.applyHotkeyConfig(enabled, parsed)
}

// ApplyHotkeys 按当前设置重新向系统注册全部全局热键；总开关关闭时仅反注册。
func (a *App) ApplyHotkeys() error {
	cfg := a.loadCurrentVerge()
	parsed, err := parseAndValidateHotkeys(cfg.Hotkeys)
	if err != nil {
		return err
	}
	return a.applyHotkeyConfig(cfg.EnableGlobalHotkey, parsed)
}

// applyHotkeyConfig 先清空已注册热键，再按 enabled 与 parsed 逐条向系统注册。
func (a *App) applyHotkeyConfig(enabled bool, parsed []HotkeyBinding) error {
	a.mu.RLock()
	reg := a.hotkeys
	a.mu.RUnlock()
	if reg == nil {
		return nil
	}
	reg.UnregisterAll()
	if !enabled {
		return nil
	}
	var failed []string
	for _, b := range parsed {
		if b.Accelerator == "" {
			continue
		}
		action := b.Action
		if regErr := reg.Register(b.Accelerator, func() {
			a.dispatchHotkey(action)
		}); regErr != nil {
			failed = append(failed, fmt.Sprintf("%s (%s): %v", action, b.Accelerator, regErr))
		}
	}
	if len(failed) > 0 {
		return errs.Wrap(errs.KindUnknown, "注册全局热键", errors.New(strings.Join(failed, "; ")))
	}
	return nil
}

// loadCurrentVerge 优先从磁盘读取最新 verge.yaml，无数据目录或读取失败时回落快照。
func (a *App) loadCurrentVerge() verge.Config {
	if dir := a.DataDir(); dir != "" {
		if loaded, err := verge.Load(verge.Path(dir)); err == nil {
			return loaded
		}
	}
	return a.Snapshot().Settings.Config
}

// UnregisterHotkeys 反注册全部已注册的系统热键，在退出清理时调用。
func (a *App) UnregisterHotkeys() {
	a.mu.RLock()
	reg := a.hotkeys
	a.mu.RUnlock()
	if reg != nil {
		reg.UnregisterAll()
	}
}

// dispatchHotkey 执行单条全局热键对应的业务动作。
func (a *App) dispatchHotkey(action string) {
	switch action {
	case HotkeyToggleWindow:
		a.mu.RLock()
		fn := a.toggleWindow
		a.mu.RUnlock()
		if fn != nil {
			fn()
		}
	case HotkeyModeRule:
		a.SetMode("rule")
	case HotkeyModeGlobal:
		a.SetMode("global")
	case HotkeyModeDirect:
		a.SetMode("direct")
	case HotkeyToggleSysproxy:
		a.ApplySysproxy(!a.Snapshot().Sysproxy.Enabled)
	case HotkeyToggleTun:
		if a.Snapshot().System.Tun.Enabled {
			a.DisableTun()
		} else {
			a.EnableTun()
		}
	}
}

// parseAndValidateHotkeys 解析「action,accelerator」条目并拦截非法动作或重复快捷键冲突。
func parseAndValidateHotkeys(raw []string) ([]HotkeyBinding, error) {
	seenAction := make(map[string]bool, len(raw))
	seenAccel := make(map[string]string, len(raw))
	out := make([]HotkeyBinding, 0, len(raw))
	for _, entry := range raw {
		action, accel, ok := strings.Cut(strings.TrimSpace(entry), ",")
		if !ok {
			continue
		}
		action = strings.TrimSpace(action)
		accel = strings.TrimSpace(accel)
		if !validHotkeyAction(action) {
			return nil, errs.Wrap(errs.KindInvalidConfig, "校验全局热键",
				fmt.Errorf("未知热键动作: %s", action))
		}
		if seenAction[action] {
			continue
		}
		seenAction[action] = true
		if accel != "" {
			key := strings.ToLower(accel)
			if prev, dup := seenAccel[key]; dup {
				return nil, errs.Wrap(errs.KindInvalidConfig, "校验全局热键",
					fmt.Errorf("快捷键 %s 与 %s 冲突", accel, prev))
			}
			seenAccel[key] = action
		}
		out = append(out, HotkeyBinding{Action: action, Accelerator: accel})
	}
	return out, nil
}

// formatHotkeyBindings 把解析后的热键绑定序列化回 verge.yaml 存储格式。
func formatHotkeyBindings(bindings []HotkeyBinding) []string {
	out := make([]string, 0, len(bindings))
	for _, b := range bindings {
		if b.Accelerator == "" {
			continue
		}
		out = append(out, b.Action+","+b.Accelerator)
	}
	return out
}

// validHotkeyAction 报告 action 是否属于 6 类内置全局热键动作。
func validHotkeyAction(action string) bool {
	switch action {
	case HotkeyToggleWindow, HotkeyModeRule, HotkeyModeGlobal,
		HotkeyModeDirect, HotkeyToggleSysproxy, HotkeyToggleTun:
		return true
	}
	return false
}
