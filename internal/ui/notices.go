package ui

import (
	mygoui "github.com/egoist/mygo/ui"
	ggtoast "github.com/kevintao/goglass/components/toast"

	"github.com/myclash/myclash/internal/app"
	"github.com/myclash/myclash/locales"
)

// noticeToast 使用 Solid Glass toast 在窗口右下角渲染最新一条非阻塞通知。
func (s *Shell) noticeToast(c *mygoui.Context, snap app.Snapshot) {
	if len(snap.Notices) == 0 {
		return
	}
	n := snap.Notices[len(snap.Notices)-1]
	opts := []ggtoast.Option{
		noticeVariant(n.Kind),
		ggtoast.Width(380),
		ggtoast.OnDismiss(func() { s.app.DismissNotice(n.ID) }),
	}
	if n.Body != "" {
		opts = append(opts, ggtoast.Description(n.Body))
	}
	if n.Action == "open-runtime" {
		opts = append(opts, ggtoast.Action(locales.ProfilesRuntime(), func() {
			s.openRuntime()
			s.app.DismissNotice(n.ID)
		}))
	}
	mygoui.Overlay(c, func() {
		mygoui.Box(c).Absolute().Right(16).Bottom(16).Children(func() {
			ggtoast.New(c, n.Title, opts...)
		})
	})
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
