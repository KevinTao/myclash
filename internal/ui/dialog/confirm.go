package dialog

import (
	mygoui "github.com/egoist/mygo/ui"

	"github.com/myclash/myclash/internal/ui/theme"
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

// ConfirmDialog 渲染确认框；确认后调用 onConfirm 并关闭。
func ConfirmDialog(c *mygoui.Context, st *Confirm, onConfirm func()) {
	if !st.Open {
		return
	}
	p := theme.PaletteFor(c)
	mygoui.Modal(c, &st.Open, func() {
		mygoui.Column(c).Width(400).Padding(4).Gap(12).Children(func() {
			mygoui.Text(c, st.Title).FontSize(16).FontWeight(600).TextColor(p.Text)
			if st.Body != "" {
				mygoui.Text(c, st.Body).FontSize(11.5).TextColor(p.TextMuted).Lines(0, 4)
			}
			mygoui.Row(c).Gap(8).Justify(mygoui.End).Children(func() {
				if mygoui.Button(c, "Cancel").Clicked() {
					st.Open = false
				}
				label := st.ConfirmLabel
				if label == "" {
					label = "Confirm"
				}
				if mygoui.Button(c, label).Clicked() {
					st.Open = false
					if onConfirm != nil {
						onConfirm()
					}
				}
			})
		})
	})
}
