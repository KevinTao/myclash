package app

import (
	"errors"
	"time"

	"github.com/myclash/myclash/internal/config/verge"
	"github.com/myclash/myclash/internal/errs"
)

// 轻量模式自动进入延时的合法分钟闭区间（ST-38）。
const (
	MinLightweightMinutes = 1
	MaxLightweightMinutes = 1440
)

// LightweightHooks 封装轻量模式销毁窗口与托盘重建窗口的回调（ST-38）。
type LightweightHooks struct {
	// DestroyWindow 在进入轻量模式时销毁渲染窗口，释放前端内存（内核继续运行）。
	DestroyWindow func()
	// CreateWindow 在托盘或单实例唤醒时重新创建主窗口并恢复上次路由。
	CreateWindow func()
}

// SetLightweightHooks 注入轻量模式窗口生命周期回调。
func (a *App) SetLightweightHooks(h LightweightHooks) {
	a.lwMu.Lock()
	a.lwHooks = h
	a.lwMu.Unlock()
}

// SaveLightweightSettings 校验并持久化自动进入轻量模式的开关与延时分钟数（ST-38）。
func (a *App) SaveLightweightSettings(auto bool, minutes int) error {
	if minutes < MinLightweightMinutes || minutes > MaxLightweightMinutes {
		return errs.Wrap(errs.KindInvalidConfig, "保存轻量模式设置",
			errors.New("延时分钟数需在 1–1440 之间"))
	}
	if err := a.UpdateSettings(func(cfg *verge.Config) error {
		cfg.EnableAutoLightWeightMode = auto
		cfg.AutoLightWeightMinutes = minutes
		return nil
	}); err != nil {
		return err
	}
	if !auto {
		a.CancelAutoLightweight()
	}
	return nil
}

// IsLightweightMode 报告应用当前是否处于轻量模式（无窗口、内核存活）。
func (a *App) IsLightweightMode() bool {
	return a.lwActive.Load()
}

// EnterLightweightMode 立即进入轻量模式：取消延时计时、标记轻量态并销毁窗口（ST-38）。
func (a *App) EnterLightweightMode() {
	a.CancelAutoLightweight()
	if !a.lwActive.CompareAndSwap(false, true) {
		return
	}
	a.lwMu.Lock()
	destroy := a.lwHooks.DestroyWindow
	a.lwMu.Unlock()
	if destroy != nil {
		destroy()
	}
}

// ExitLightweightMode 退出轻量模式并通过窗口工厂重建主窗口（ST-38）。
func (a *App) ExitLightweightMode() {
	a.CancelAutoLightweight()
	if !a.lwActive.CompareAndSwap(true, false) {
		return
	}
	a.lwMu.Lock()
	create := a.lwHooks.CreateWindow
	a.lwMu.Unlock()
	if create != nil {
		create()
	}
}

// ScheduleAutoLightweight 在窗口隐藏到托盘后按配置延时调度自动进入轻量模式（ST-38）。
func (a *App) ScheduleAutoLightweight() {
	cfg := a.loadCurrentVerge()
	if !cfg.EnableAutoLightWeightMode || a.lwActive.Load() {
		return
	}
	minutes := cfg.AutoLightWeightMinutes
	if minutes < MinLightweightMinutes {
		minutes = verge.DefaultAutoLightWeightMinutes
	}

	a.lwMu.Lock()
	if a.lwTimer != nil {
		a.lwTimer.Stop()
	}
	delayFn := a.lwDelay
	if delayFn == nil {
		delayFn = func(m int) time.Duration { return time.Duration(m) * time.Minute }
	}
	a.lwTimer = time.AfterFunc(delayFn(minutes), a.EnterLightweightMode)
	a.lwMu.Unlock()
}

// CancelAutoLightweight 取消尚未触发的自动轻量模式计时（如重新打开窗口或退出时）。
func (a *App) CancelAutoLightweight() {
	a.lwMu.Lock()
	if a.lwTimer != nil {
		a.lwTimer.Stop()
		a.lwTimer = nil
	}
	a.lwMu.Unlock()
}
