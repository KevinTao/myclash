package app

import (
	"sync"
	"time"
)

// notificationDedupWindow 是同一事件键的静默窗口。
const notificationDedupWindow = 10 * time.Minute

// notifyEvent 发送一条系统通知，并按事件键在 10 分钟内去重。
//
// 通知只用于「需要用户知晓」的事件（TUN 被自动关闭、守卫停止、服务异常、
// 内核崩溃）；重复触发不会轰炸系统通知中心。
func (a *App) notifyEvent(key, title, body string) {
	if key == "" {
		return
	}
	now := a.nowTime().Unix()
	a.notifyMu.Lock()
	if a.notified == nil {
		a.notified = map[string]int64{}
	}
	if last, ok := a.notified[key]; ok && now-last < int64(notificationDedupWindow/time.Second) {
		a.notifyMu.Unlock()
		return
	}
	a.notified[key] = now
	a.notifyMu.Unlock()

	a.sendSystemNotification(title, body)
}

// sendSystemNotification 直接发送一条系统通知，不做事件去重；
// 仅用于用户显式触发的关键状态切换（如系统代理、TUN 开启/关闭）。
func (a *App) sendSystemNotification(title, body string) {
	a.mu.RLock()
	send := a.sysNotify
	a.mu.RUnlock()
	if send != nil {
		send(title, body)
	}
}

// resetNotification 清除某个事件键的去重记录，供条件真正变化后再次通知。
func (a *App) resetNotification(key string) {
	a.notifyMu.Lock()
	defer a.notifyMu.Unlock()
	delete(a.notified, key)
}

// notificationRecorder 是测试用的通知记录器。
type notificationRecorder struct {
	mu    sync.Mutex
	calls []string
}

// record 记录一条通知。
func (r *notificationRecorder) record(title, body string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.calls = append(r.calls, title+"|"+body)
}

// list 返回已记录的通知。
func (r *notificationRecorder) list() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]string(nil), r.calls...)
}
