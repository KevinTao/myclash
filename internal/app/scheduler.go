package app

import (
	"context"
	"strconv"
	"time"

	"github.com/myclash/myclash/internal/config/profiles"
)

// 调度器的固定节奏。
const (
	// schedulerInterval 是例行检查周期。
	schedulerInterval = 30 * time.Second
	// schedulerStartupDelay 是启动后补更新的延迟，避免与窗口启动争抢资源。
	schedulerStartupDelay = 5 * time.Second
	// schedulerStopTimeout 是退出时等待在途更新结束的上限。
	schedulerStopTimeout = 2 * time.Second
)

// schedulerConfig 是调度器的可注入依赖；测试用通道替代真实计时器。
type schedulerConfig struct {
	// tick 是例行检查信号。
	tick <-chan time.Time
	// startup 是启动补更新信号，只触发一次。
	startup <-chan time.Time
	// cleanup 停止底层计时器。
	cleanup func()
}

// scheduler 是应用内的单 goroutine 自动更新调度器。
type scheduler struct {
	app    *App
	cfg    schedulerConfig
	wake   chan struct{}
	cancel context.CancelFunc
	done   chan struct{}
}

// StartScheduler 启动自动更新调度器；重复调用无副作用。
func (a *App) StartScheduler() {
	ticker := time.NewTicker(schedulerInterval)
	timer := time.NewTimer(schedulerStartupDelay)
	a.startScheduler(schedulerConfig{
		tick:    ticker.C,
		startup: timer.C,
		cleanup: func() {
			ticker.Stop()
			timer.Stop()
		},
	})
}

// startScheduler 用给定信号启动调度器；测试直接传入可控制的通道。
func (a *App) startScheduler(cfg schedulerConfig) {
	ctx, cancel := context.WithCancel(context.Background())
	s := &scheduler{
		app: a, cfg: cfg, wake: make(chan struct{}, 1),
		cancel: cancel, done: make(chan struct{}),
	}

	a.schedMu.Lock()
	if a.sched != nil {
		a.schedMu.Unlock()
		cancel()
		return
	}
	a.sched = s
	a.schedMu.Unlock()

	go s.run(ctx)
}

// StopScheduler 停止调度器并等待在途任务结束；可重复调用。
func (a *App) StopScheduler() {
	a.schedMu.Lock()
	s := a.sched
	a.sched = nil
	a.schedMu.Unlock()
	if s == nil {
		return
	}
	s.cancel()
	select {
	case <-s.done:
	case <-time.After(schedulerStopTimeout):
	}
}

// WakeScheduler 唤醒调度器重新计算到期项；不阻塞调用方。
func (a *App) WakeScheduler() {
	a.schedMu.Lock()
	s := a.sched
	a.schedMu.Unlock()
	if s == nil {
		return
	}
	select {
	case s.wake <- struct{}{}:
	default:
	}
}

// run 是调度器主循环。
func (s *scheduler) run(ctx context.Context) {
	defer close(s.done)
	if s.cfg.cleanup != nil {
		defer s.cfg.cleanup()
	}
	for {
		select {
		case <-ctx.Done():
			return
		case <-s.cfg.startup:
			s.cfg.startup = nil
			s.app.runDueUpdates(ctx)
		case <-s.cfg.tick:
			s.app.runDueUpdates(ctx)
		case <-s.wake:
			s.app.runDueUpdates(ctx)
		}
	}
}

// runDueUpdates 串行更新全部到期项。
func (a *App) runDueUpdates(ctx context.Context) {
	dir := a.DataDir()
	if dir == "" {
		return
	}
	idx, err := profiles.LoadIndex(profiles.IndexPath(dir))
	if err != nil {
		return
	}
	now := a.nowTime()
	for _, it := range idx.Items {
		if ctx.Err() != nil {
			return
		}
		due, retry := updateDue(it, now)
		if !due {
			continue
		}
		mode := updateAuto
		if retry {
			mode = updateRetry
		}
		_ = a.runUpdate(ctx, it.UID, mode)
	}
}

// updateDue 判断一项是否到期，以及本次是否为失败后的那次重试。
func updateDue(it profiles.Item, now time.Time) (due, retry bool) {
	if it.Type != profiles.SourceRemote || !it.Option.AutoUpdateEnabled() || it.Editable {
		return false, false
	}
	retry = it.Extra["update_retry"] == "1"

	next := time.Time{}
	if it.Updated > 0 {
		next = time.Unix(it.Updated, 0).Add(time.Duration(it.Option.UpdateInterval) * time.Minute)
	}
	if raw := it.Extra["next_attempt"]; raw != "" {
		if ts, err := strconv.ParseInt(raw, 10, 64); err == nil && ts > 0 {
			next = time.Unix(ts, 0)
		}
	}
	if next.IsZero() {
		return true, false
	}
	if now.Before(next) {
		return false, false
	}
	return true, retry
}
