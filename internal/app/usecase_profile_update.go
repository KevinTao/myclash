package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"sync/atomic"
	"time"

	"github.com/myclash/myclash/internal/config/profiles"
	"github.com/myclash/myclash/internal/core/logger"
	"github.com/myclash/myclash/internal/errs"
	"github.com/myclash/myclash/internal/profile"
)

// updateMode 说明一次更新由谁发起，决定失败退避与通知方式。
type updateMode int

const (
	// updateManual 是用户点「更新」或保存字段触发的更新。
	updateManual updateMode = iota
	// updateBatch 是「全部更新」中的单条，结果由汇总通知。
	updateBatch
	// updateAuto 是调度器发起的例行更新。
	updateAuto
	// updateRetry 是调度器在失败 10 分钟后的重试。
	updateRetry
)

// updateCall 是一次在途更新；并发请求等待同一个结果。
type updateCall struct {
	done    chan struct{}
	waiters atomic.Int32
	err     error
}

// UpdateSummary 是一次「全部更新」的汇总。
type UpdateSummary struct {
	// Succeeded 与 Failed 是成功/失败的条数。
	Succeeded, Failed int
	// Skipped 是本地配置或暂停项的条数。
	Skipped int
}

// UpdateProfile 手动更新一份远程订阅；并发调用同一个 uid 会合并。
func (a *App) UpdateProfile(uid string) error {
	return a.runUpdate(context.Background(), uid, updateManual)
}

// UpdateAllProfiles 依次更新全部远程订阅，返回成功/失败汇总。
func (a *App) UpdateAllProfiles() UpdateSummary {
	dir := a.DataDir()
	if dir == "" {
		return UpdateSummary{}
	}
	idx, err := profiles.LoadIndex(profiles.IndexPath(dir))
	if err != nil {
		a.notify("error", "全部更新失败", err.Error(), "")
		return UpdateSummary{}
	}

	summary := UpdateSummary{}
	for _, it := range idx.Items {
		if it.Type != profiles.SourceRemote || it.Editable {
			summary.Skipped++
			continue
		}
		if err := a.runUpdate(context.Background(), it.UID, updateBatch); err != nil {
			summary.Failed++
			continue
		}
		summary.Succeeded++
	}

	if summary.Succeeded+summary.Failed == 0 {
		a.notify("warning", "没有可更新的订阅", "全部配置都是本地配置或已暂停更新。", "")
		return summary
	}
	title := fmt.Sprintf("全部更新完成：成功 %d，失败 %d", summary.Succeeded, summary.Failed)
	kind := "success"
	if summary.Failed > 0 {
		kind = "warning"
	}
	a.notify(kind, title, "可在列表中查看每条配置的更新结果。", "open-profiles")
	return summary
}

// runUpdate 合并同一个 uid 的并发请求，并串行执行更新。
func (a *App) runUpdate(ctx context.Context, uid string, mode updateMode) error {
	a.updMu.Lock()
	if call := a.updating[uid]; call != nil {
		call.waiters.Add(1)
		a.updMu.Unlock()
		select {
		case <-call.done:
			return call.err
		case <-ctx.Done():
			return errs.Wrap(errs.KindTimeout, "更新订阅", ctx.Err())
		}
	}
	call := &updateCall{done: make(chan struct{})}
	a.updating[uid] = call
	a.updMu.Unlock()

	err := a.performUpdate(ctx, uid, mode)

	call.err = err
	close(call.done)
	a.updMu.Lock()
	delete(a.updating, uid)
	a.updMu.Unlock()
	return err
}

// startUpdate 在后台更新一份配置；界面不等待网络结果。
func (a *App) startUpdate(uid string) {
	go func() { _ = a.UpdateProfile(uid) }()
}

// performUpdate 执行一次完整的拉取、校验、落盘与生效。
func (a *App) performUpdate(ctx context.Context, uid string, mode updateMode) error {
	item, err := a.profileForUpdate(uid)
	if err != nil {
		return err
	}

	proxy, err := a.updateProxy(ctx, item)
	if err != nil {
		a.notifyUpdateFailure(mode, item, err)
		return err
	}

	a.setBusy(uid, "update")
	a.RefreshProfiles()
	defer func() {
		a.clearBusy(uid)
		a.RefreshProfiles()
	}()

	res, err := a.applyProfileUpdate(ctx, item, proxy, a.nowTime(), mode)
	if err != nil {
		a.notifyUpdateFailure(mode, item, err)
		a.WakeScheduler()
		return err
	}
	a.finishUpdate(uid, item, res, mode)
	return nil
}

// profileForUpdate 读取可更新的远程项；本地项与暂停项直接返回错误。
func (a *App) profileForUpdate(uid string) (profiles.Item, error) {
	item, err := a.profileItem(uid)
	if err != nil {
		return profiles.Item{}, err
	}
	if item.Type != profiles.SourceRemote {
		return profiles.Item{}, errs.Wrap(
			errs.KindInvalidConfig, "更新订阅", errors.New("本地配置不支持更新"),
		)
	}
	if item.Editable {
		return profiles.Item{}, errs.Wrap(errs.KindConflict, "更新订阅",
			errors.New("配置已解锁编辑，更新已暂停"))
	}
	return item, nil
}

// applyProfileUpdate 在写锁内拉取、校验并写回索引。
func (a *App) applyProfileUpdate(
	ctx context.Context, item profiles.Item, proxy *url.URL, now time.Time, mode updateMode,
) (profile.UpdateResult, error) {
	a.writeMu.Lock()
	defer a.writeMu.Unlock()
	return profile.Update(ctx, profile.UpdateOptions{
		Dir:      a.DataDir(),
		Item:     item,
		Proxy:    proxy,
		Now:      now,
		Auto:     mode == updateAuto || mode == updateRetry,
		Retry:    mode == updateRetry,
		Validate: a.validateUpdateBody(item),
	})
}

// finishUpdate 刷新列表、唤醒调度器，并在需要时重新应用当前配置。
func (a *App) finishUpdate(
	uid string, item profiles.Item, res profile.UpdateResult, mode updateMode,
) {
	if res.Changed && a.isCurrent(uid) {
		a.startKernelForItem(res.Item, res.Body)
	}
	a.RefreshProfiles()
	a.WakeScheduler()
	slog.Info("订阅更新成功", "uid", uid, "name", res.Item.Name, "changed", res.Changed)
	switch {
	case res.OverwroteLocal:
		a.notify("warning", "订阅更新已覆盖本地修改", item.Name+"：已拉取最新订阅内容。", "")
	case mode == updateManual && res.Changed:
		a.notify("success", "订阅已更新", item.Name, "")
	}
}

// validateUpdateBody 用配置管道校验新正文；失败时不落盘。
func (a *App) validateUpdateBody(item profiles.Item) func(context.Context, []byte) error {
	return func(ctx context.Context, body []byte) error {
		_, err := a.prepareRuntimeConfig(ctx, body, a.preferredPort(), item)
		return err
	}
}

// notifyUpdateFailure 把更新失败反馈给用户；批量更新由汇总负责。
func (a *App) notifyUpdateFailure(mode updateMode, item profiles.Item, err error) {
	slog.Warn("更新订阅失败", "uid", item.UID, "name", item.Name, "err", logger.Sanitize(err.Error()))
	if mode == updateBatch {
		return
	}
	a.notify("error", "更新订阅失败", item.Name+"："+err.Error(), "retry")
}

// isCurrent 判断 uid 是否是当前生效项。
func (a *App) isCurrent(uid string) bool {
	dir := a.DataDir()
	if dir == "" {
		return false
	}
	idx, err := profiles.LoadIndex(profiles.IndexPath(dir))
	return err == nil && idx.Current == uid
}

// updateProxy 按订阅字段选择更新请求的出口。
//
// 两项都开启时优先走内核代理；代理不可用时返回明确原因，避免长时间无响应。
func (a *App) updateProxy(ctx context.Context, item profiles.Item) (*url.URL, error) {
	if item.Option.SelfProxy {
		if a.Snapshot().Run.Phase != PhaseReady {
			return nil, errs.Wrap(errs.KindCoreNotReady, "选择更新出口",
				errors.New("内核未就绪，无法通过内核代理更新"))
		}
		return url.Parse(fmt.Sprintf("http://%s:%d", DefaultProxyHost, a.preferredPort()))
	}
	if item.Option.WithProxy {
		a.mu.RLock()
		m := a.proxy
		a.mu.RUnlock()
		if m == nil {
			return nil, errs.Wrap(errs.KindNetwork, "选择更新出口",
				errors.New("系统代理不可用"))
		}
		st, err := m.Current(ctx)
		if err != nil {
			return nil, errs.Wrap(errs.KindNetwork, "读取系统代理", err)
		}
		if !st.Enabled || st.Host == "" || st.Port == 0 {
			return nil, errs.Wrap(errs.KindNetwork, "选择更新出口",
				errors.New("系统代理未开启，无法通过系统代理更新"))
		}
		return url.Parse(fmt.Sprintf("http://%s:%d", st.Host, st.Port))
	}
	return nil, nil
}

// setBusy 标记某 uid 正在进行的操作，并同步到快照。
func (a *App) setBusy(uid, op string) {
	a.mu.Lock()
	if a.busy == nil {
		a.busy = map[string]string{}
	}
	a.busy[uid] = op
	a.mu.Unlock()
	a.publish(func(s *Snapshot) {
		if s.Profiles.Busy == nil {
			s.Profiles.Busy = map[string]string{}
		}
		s.Profiles.Busy[uid] = op
	})
}

// busyOps 返回忙碌集合的副本，供列表投影读取。
func (a *App) busyOps() map[string]string {
	a.mu.RLock()
	defer a.mu.RUnlock()
	out := make(map[string]string, len(a.busy))
	for k, v := range a.busy {
		out[k] = v
	}
	return out
}

// nowTime 返回当前时间；未注入时退回系统时间。
func (a *App) nowTime() time.Time {
	a.mu.RLock()
	fn := a.now
	a.mu.RUnlock()
	if fn == nil {
		return time.Now()
	}
	return fn()
}
