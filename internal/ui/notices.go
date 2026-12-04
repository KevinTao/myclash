package ui

import (
	"time"

	mygoui "github.com/egoist/mygo/ui"
	ggtoast "github.com/kevintao/goglass/components/toast"

	"github.com/myclash/myclash/internal/app"
	"github.com/myclash/myclash/locales"
)

const (
	// toastDefaultDuration 是普通应用内提示的自动消失时长。
	toastDefaultDuration = 4 * time.Second
	// toastAlertDuration 是错误与警告提示的自动消失时长。
	toastAlertDuration = 5 * time.Second
	// toastActionDuration 是带快捷动作按钮提示的自动消失时长。
	toastActionDuration = 6 * time.Second
)

// noticeToast 将快照中的通知同步到堆叠队列，并在窗口右下角自动消失渲染。
//
// 新到达的提示排在底部，早到的提示顺次向上移动让出位置，互不覆盖。
func (s *Shell) noticeToast(c *mygoui.Context, snap app.Snapshot) {
	s.syncNoticeToasts(snap.Notices)
	ggtoast.Show(c, &s.toasts, ggtoast.BottomRight, ggtoast.Width(380))
}

// syncNoticeToasts 把 app.Snapshot.Notices 增量同步到 ggtoast.Stack：
// 新通知入栈，已从快照移除的通知出栈；已自动消失或手动关闭的通知不会重新弹出。
func (s *Shell) syncNoticeToasts(notices []app.Notice) {
	if s.toastIDs == nil {
		s.toastIDs = make(map[string]int)
	}
	present := make(map[string]struct{}, len(notices))
	for _, n := range notices {
		present[n.ID] = struct{}{}
	}
	for id, stackID := range s.toastIDs {
		if _, ok := present[id]; !ok {
			s.toasts.Dismiss(stackID)
			delete(s.toastIDs, id)
		}
	}
	for _, n := range notices {
		if _, seen := s.toastIDs[n.ID]; seen {
			continue
		}
		item := ggtoast.Item{
			Title:       n.Title,
			Description: n.Body,
			Variant:     noticeVariant(n.Kind),
			Duration:    noticeDuration(n.Kind, n.Action),
		}
		if n.Action == "open-runtime" {
			noticeID := n.ID
			item.ActionLabel = locales.ProfilesRuntime()
			item.OnAction = func() {
				s.openRuntime()
				s.app.DismissNotice(noticeID)
			}
		}
		s.toastIDs[n.ID] = s.toasts.Push(item)
	}
}

// noticeDuration 根据通知级别与是否含操作按钮返回自动消失时长。
func noticeDuration(kind, action string) time.Duration {
	if action != "" {
		return toastActionDuration
	}
	if kind == "error" || kind == "warning" {
		return toastAlertDuration
	}
	return toastDefaultDuration
}

// noticeVariant 将通知级别映射到 goglass/toast 的语义变体。
func noticeVariant(kind string) ggtoast.Variant {
	switch kind {
	case "success":
		return ggtoast.Success
	case "warning":
		return ggtoast.Warning
	case "error":
		return ggtoast.Destructive
	default:
		return ggtoast.Info
	}
}
