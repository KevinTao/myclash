// Package guard 实现系统代理守卫与网络变化防抖。
//
// 守卫只做一件事：周期比对「系统当前代理」与「本应用期望值」，不一致就
// 重写；连续失败达到阈值后停止并回调一次，避免无限重试与通知轰炸。
package guard

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/myclash/myclash/internal/net/sysproxy"
)

// 守卫的默认与边界参数。
const (
	// DefaultIntervalSeconds 是默认校验周期。
	DefaultIntervalSeconds = 30
	// MinIntervalSeconds 与 MaxIntervalSeconds 是周期边界（秒）。
	MinIntervalSeconds = 5
	MaxIntervalSeconds = 300
	// DefaultFailureThreshold 是连续失败多少次后停止。
	DefaultFailureThreshold = 3
)

// 停止原因分类。
const (
	// StopReasonRepeatedFailure 表示连续失败达到阈值。
	StopReasonRepeatedFailure = "repeatedFailure"
	// StopReasonPermission 表示权限不足。
	StopReasonPermission = "permission"
	// StopReasonDisabled 表示用户关闭了守卫。
	StopReasonDisabled = "disabled"
)

// ErrOffline 表示当前离线，守卫跳过了本次校验。
var ErrOffline = errors.New("网络离线，跳过守卫校验")

// ClampInterval 把秒数钳制到 5–300 秒；0 或负数回落到默认值。
func ClampInterval(seconds int) time.Duration {
	switch {
	case seconds <= 0:
		return DefaultIntervalSeconds * time.Second
	case seconds < MinIntervalSeconds:
		return MinIntervalSeconds * time.Second
	case seconds > MaxIntervalSeconds:
		return MaxIntervalSeconds * time.Second
	default:
		return time.Duration(seconds) * time.Second
	}
}

// Config 是一次守卫比对需要的期望值。
type Config struct {
	// Host 与 Port 是期望的系统代理地址。
	Host string
	// Port 是期望的系统代理端口。
	Port int
	// Bypass 是期望的旁路列表。
	Bypass []string
}

// Controller 是守卫需要的系统代理能力。
type Controller interface {
	// Current 读取系统当前代理。
	Current(ctx context.Context) (sysproxy.Status, error)
	// Enable 写入期望的系统代理。
	Enable(ctx context.Context, cfg sysproxy.Config) error
}

// Options 是守卫的构造参数。
type Options struct {
	// Controller 是系统代理读写实现。
	Controller Controller
	// Expected 是期望写入的代理。
	Expected Config
	// Interval 是校验周期；零值使用默认值。
	Interval time.Duration
	// Online 报告网络是否在线；nil 视为在线。
	Online func() bool
	// ShouldGuard 报告当前是否需要守护系统代理；nil 视为需要，返回 false 时跳过校验且不计失败。
	ShouldGuard func() bool
	// FailureThreshold 是连续失败阈值；零值使用 3。
	FailureThreshold int
	// OnCheck 每次实际校验后调用（离线跳过时不调用）。
	OnCheck func(state State)
	// OnRestore 每次成功重写后调用。
	OnRestore func(state State)
	// OnStop 守卫停止时调用一次；reason 取 StopReason 常量。
	OnStop func(reason string)
	// Now 返回当前时间，测试可注入。
	Now func() time.Time
}

// State 是守卫的可观测状态。
type State struct {
	// Enabled 表示守卫是否在运行。
	Enabled bool
	// Interval 是当前校验周期。
	Interval time.Duration
	// LastCheck 是最近一次实际校验时间。
	LastCheck time.Time
	// LastRestore 是最近一次成功重写时间。
	LastRestore time.Time
	// Failures 是连续失败次数。
	Failures int
	// Stopped 表示守卫已停止。
	Stopped bool
	// StopReason 是停止原因。
	StopReason string
}

// Guard 是系统代理守卫。
type Guard struct {
	opts Options

	mu         sync.Mutex
	failures   int
	stopped    bool
	stopReason string
	lastCheck  time.Time
	lastRest   time.Time
	enabled    bool
	cancel     context.CancelFunc
	running    bool
}

// New 创建守卫并补齐默认值。
func New(opts Options) *Guard {
	if opts.Interval <= 0 {
		opts.Interval = DefaultIntervalSeconds * time.Second
	}
	if opts.FailureThreshold <= 0 {
		opts.FailureThreshold = DefaultFailureThreshold
	}
	if opts.Now == nil {
		opts.Now = time.Now
	}
	return &Guard{opts: opts}
}

// Start 启动周期校验；重复调用安全。
func (g *Guard) Start(ctx context.Context) {
	g.mu.Lock()
	if g.running {
		g.mu.Unlock()
		return
	}
	loopCtx, cancel := context.WithCancel(ctx)
	g.cancel = cancel
	g.running = true
	g.enabled = true
	g.stopped = false
	g.stopReason = ""
	g.mu.Unlock()

	go g.loop(loopCtx)
}

// loop 按周期执行校验。
func (g *Guard) loop(ctx context.Context) {
	ticker := time.NewTicker(g.opts.Interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if err := g.CheckOnce(ctx); err != nil && !errors.Is(err, ErrOffline) {
				continue
			}
		}
	}
}

// CheckOnce 执行一次比对；离线时跳过且不计入失败。
func (g *Guard) CheckOnce(ctx context.Context) error {
	g.mu.Lock()
	if g.stopped {
		g.mu.Unlock()
		return nil
	}
	g.mu.Unlock()

	if g.opts.ShouldGuard != nil && !g.opts.ShouldGuard() {
		return nil
	}
	if g.opts.Online != nil && !g.opts.Online() {
		return ErrOffline
	}
	cur, err := g.opts.Controller.Current(ctx)
	if err != nil {
		g.recordFailure()
		return err
	}
	if !g.mismatch(cur) {
		g.recordSuccess(false)
		return nil
	}
	cfg := sysproxy.Config{
		Host: g.opts.Expected.Host, Port: g.opts.Expected.Port,
		Bypass: g.opts.Expected.Bypass,
	}
	if err := g.opts.Controller.Enable(ctx, cfg); err != nil {
		g.recordFailure()
		return err
	}
	g.recordSuccess(true)
	return nil
}

// mismatch 判定系统代理是否与本应用期望值不一致。
func (g *Guard) mismatch(cur sysproxy.Status) bool {
	if !cur.Enabled {
		return true
	}
	if cur.Host != g.opts.Expected.Host {
		return true
	}
	return cur.Port != g.opts.Expected.Port
}

// recordFailure 累计失败；达到阈值时停止并回调。
func (g *Guard) recordFailure() {
	g.mu.Lock()
	g.failures++
	at := g.opts.Now()
	g.lastCheck = at
	state := g.stateLocked()
	stop := g.failures >= g.opts.FailureThreshold && !g.stopped
	if stop {
		g.stopped = true
		g.stopReason = StopReasonRepeatedFailure
		g.enabled = false
		state = g.stateLocked()
	}
	g.mu.Unlock()

	if g.opts.OnCheck != nil {
		g.opts.OnCheck(state)
	}
	if stop && g.opts.OnStop != nil {
		g.opts.OnStop(StopReasonRepeatedFailure)
	}
}

// recordSuccess 清零失败并记录时间。
func (g *Guard) recordSuccess(restored bool) {
	g.mu.Lock()
	g.failures = 0
	at := g.opts.Now()
	g.lastCheck = at
	if restored {
		g.lastRest = at
	}
	state := g.stateLocked()
	g.mu.Unlock()

	if g.opts.OnCheck != nil {
		g.opts.OnCheck(state)
	}
	if restored && g.opts.OnRestore != nil {
		g.opts.OnRestore(state)
	}
}

// Stop 停止守卫并记录原因；重复调用保留首次原因。
func (g *Guard) Stop(reason string) {
	g.mu.Lock()
	if !g.stopped {
		g.stopped = true
		g.stopReason = reason
	}
	g.enabled = false
	cancel := g.cancel
	g.cancel = nil
	g.running = false
	state := g.stateLocked()
	g.mu.Unlock()

	if cancel != nil {
		cancel()
	}
	if g.opts.OnStop != nil && reason != "" {
		g.opts.OnStop(reason)
	}
	if g.opts.OnCheck != nil {
		g.opts.OnCheck(state)
	}
}

// Reenable 清除停止状态并清零失败计数；调用方随后再 Start。
func (g *Guard) Reenable() {
	g.mu.Lock()
	g.stopped = false
	g.stopReason = ""
	g.failures = 0
	g.mu.Unlock()
}

// State 返回当前状态。
func (g *Guard) State() State {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.stateLocked()
}

// stateLocked 在持锁状态下生成状态快照。
func (g *Guard) stateLocked() State {
	return State{
		Enabled:     g.enabled,
		Interval:    g.opts.Interval,
		LastCheck:   g.lastCheck,
		LastRestore: g.lastRest,
		Failures:    g.failures,
		Stopped:     g.stopped,
		StopReason:  g.stopReason,
	}
}
