package dialog

import (
	mygoui "github.com/egoist/mygo/ui"
	ggdialog "github.com/kevintao/goglass/components/dialog"

	"github.com/myclash/myclash/internal/ui/theme"
	"github.com/myclash/myclash/internal/ui/widget"
	"github.com/myclash/myclash/locales"
)

// Confirm 是通用确认框的界面状态。
type Confirm struct {
	// Open 控制是否显示。
	Open bool
	// Title 与 Body 是标题与说明。
	Title, Body string
	// ConfirmLabel 是确认按钮文案。
	ConfirmLabel string
	// Danger 为 true 时确认按钮使用危险色。
	Danger bool
}

// ConfirmDialog 使用 Solid Glass dialog 渲染确认框；确认后调用 onConfirm 并关闭。
func ConfirmDialog(c *mygoui.Context, st *Confirm, onConfirm func()) {
	if !st.Open {
		return
	}
	p := theme.PaletteFor(c)
	opts := []ggdialog.Option{
		ggdialog.Title(st.Title),
		ggdialog.Width(400),
		ggdialog.Alert(st.Danger),
	}
	if st.Body != "" {
		opts = append(opts, ggdialog.Description(st.Body))
	}
	opts = append(opts, ggdialog.Footer(func() {
		if widget.SmallButton(c, p, nil, locales.ActionCancel(), false).Clicked() {
			st.Open = false
		}
		label := st.ConfirmLabel
		if label == "" {
			label = locales.ActionConfirm()
		}
		var confirm mygoui.Element
		if st.Danger {
			confirm = widget.DangerButton(c, p, nil, label)
		} else {
			confirm = widget.SmallButton(c, p, nil, label, true)
		}
		if confirm.Clicked() {
			st.Open = false
			if onConfirm != nil {
				onConfirm()
			}
		}
	}))
	ggdialog.New(c, &st.Open, opts...)
}
