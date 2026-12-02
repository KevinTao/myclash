package app

import (
	"context"
	"time"

	"github.com/egoist/mygo"

	"github.com/myclash/myclash/internal/core/logger"
	"github.com/myclash/myclash/internal/net/guard"
)

// networkDebounce 是网络/唤醒事件的合并窗口。
const networkDebounce = time.Second

// 网络事件失败项与通知键。
const (
	// failureTunVerify 是网络变化后 TUN 核实失败的失败项 ID。
	failureTunVerify = "tun:verify"
)

// StartNetworkWatch 订阅系统网络变化与唤醒事件，并合并成一次重校验。
//
// 回调只做投递；真正的校验在防抖窗口结束后的 goroutine 里执行，避免阻塞
// 主线程。
func (a *App) StartNetworkWatch(ctx context.Context) {
	a.StopNetworkWatch()
	w := a.startNetworkWatcher(ctx, networkDebounce)

	// 先记录初始在线状态；After WhenReady 调用，可安全读取。
	a.networkOnline.Store(mygo.Network.Status().Online)
	a.networkKnown.Store(true)

	offNetwork := mygo.Network.OnChanged(func(st mygo.NetworkStatus) {
		a.networkOnline.Store(st.Online)
		a.networkKnown.Store(true)
		w.Notify(st.Online)
	})
	offResume := mygo.Power.OnResume(func() {
		online := mygo.Network.Status().Online
		a.networkOnline.Store(online)
		a.networkKnown.Store(true)
		w.Notify(online)
	})
	a.mu.Lock()
	a.netUnsub = []func(){offNetwork, offResume}
	a.mu.Unlock()
}

// startNetworkWatcher 创建防抖器并登记；系统事件订阅由调用方负责。
func (a *App) startNetworkWatcher(ctx context.Context, debounce time.Duration) *guard.Watcher {
	w := guard.NewWatcher(guard.WatcherOptions{
		Debounce:     debounce,
		OnRevalidate: func(online bool) { a.handleNetworkEvent(ctx, online) },
	})
	a.mu.Lock()
	a.netWatcher = w
	a.mu.Unlock()
	return w
}

// StopNetworkWatch 取消订阅并丢弃未触发的窗口。
func (a *App) StopNetworkWatch() {
	a.mu.Lock()
	watcher := a.netWatcher
	unsubs := a.netUnsub
	a.netWatcher = nil
	a.netUnsub = nil
	a.mu.Unlock()

	for _, off := range unsubs {
		if off != nil {
			off()
		}
	}
	if watcher != nil {
		watcher.Stop()
	}
}

// NotifyNetworkChange 投递一次网络事件（测试与手动重试用）。
func (a *App) NotifyNetworkChange(online bool) {
	a.networkOnline.Store(online)
	a.networkKnown.Store(true)
	a.mu.RLock()
	w := a.netWatcher
	a.mu.RUnlock()
	if w != nil {
		w.Notify(online)
	}
}

// handleNetworkEvent 在防抖窗口结束后重校验系统代理、TUN 与服务健康。
func (a *App) handleNetworkEvent(ctx context.Context, online bool) {
	a.networkOnline.Store(online)
	if !online {
		// 离线不把「无法读取」当成「被改写」：只给一个非阻塞提示。
		a.publish(func(s *Snapshot) {
			s.System.Notes = appendNote(s.System.Notes, "网络离线，已暂停代理校验")
		})
		return
	}
	a.RevalidateNetworkState(ctx)
}

// RevalidateNetworkState 重新校验并恢复系统代理、TUN 与服务健康。
func (a *App) RevalidateNetworkState(ctx context.Context) {
	a.RefreshSysproxy()
	if !a.Snapshot().Sysproxy.Busy {
		a.queueSysproxy(true, true)
	}
	if a.Snapshot().System.Tun.Active {
		settings := a.Snapshot().System.Tun.Settings
		verifyCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
		_, err := a.verifyTun(verifyCtx, settings)
		cancel()
		if err != nil {
			a.AddFailure(PendingFailure{
				ID: failureTunVerify, Kind: "tun",
				Message: "网络变化后未核实到 TUN 接管",
				Detail:  logger.Sanitize(err.Error()), Action: "retryTun",
			})
		}
	}
	a.CheckServiceHealth(ctx)
}

// appendNote 追加一条非阻塞提示，并做去重与长度上限。
func appendNote(notes []string, note string) []string {
	for _, existing := range notes {
		if existing == note {
			return notes
		}
	}
	notes = append(notes, note)
	if len(notes) > 5 {
		notes = notes[len(notes)-5:]
	}
	return notes
}
