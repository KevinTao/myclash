package dialog

import (
	mygoui "github.com/egoist/mygo/ui"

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

// ConfirmDialog 渲染确认框；确认后调用 onConfirm 并关闭。
//
// 危险动作（删除、清空）用危险色按钮，并且与「取消」并排放在右下角：
// 主按钮的位置固定，用户不必在每次确认时重新找它。
func ConfirmDialog(c *mygoui.Context, st *Confirm, onConfirm func()) {
	if !st.Open {
		return
	}
	p := theme.PaletteFor(c)
	mygoui.Modal(c, &st.Open, func() {
		mygoui.Column(c).Width(400).Gap(theme.SpaceM).Children(func() {
			mygoui.Text(c, st.Title).
				FontSize(theme.TextTitle).
				FontWeight(600).
				TextColor(p.Text)
			if st.Body != "" {
				mygoui.Text(c, st.Body).
					FontSize(theme.TextBody).
					TextColor(p.TextMuted).
					Lines(0, 4)
			}
			mygoui.Row(c).Gap(theme.SpaceS).Justify(mygoui.End).Children(func() {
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
			})
		})
	})
}
