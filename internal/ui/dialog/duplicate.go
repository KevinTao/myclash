package dialog

import (
	mygoui "github.com/egoist/mygo/ui"

	"github.com/myclash/myclash/internal/ui/theme"
	"github.com/myclash/myclash/locales"
)

// Duplicate 是「订阅已存在」对话框的状态。
type Duplicate struct {
	// Open 控制显示。
	Open bool
}

// DuplicateActions 是重复订阅的两个选择。
type DuplicateActions struct {
	// Update 更新已有项。
	Update func()
	// Create 另建新项。
	Create func()
}

// DuplicateDialog 让用户选择更新已有配置或另建一份。
func DuplicateDialog(c *mygoui.Context, st *Duplicate, act DuplicateActions) {
	if !st.Open {
		return
	}
	p := theme.PaletteFor(c)
	mygoui.Modal(c, &st.Open, func() {
		mygoui.Column(c).Width(420).Padding(4).Gap(12).Children(func() {
			mygoui.Text(c, locales.DuplicateTitle()).FontSize(16).FontWeight(600).TextColor(p.Text)
			mygoui.Text(c, locales.DuplicateBody()).FontSize(11.5).TextColor(p.TextMuted).Lines(0, 4)
			mygoui.Row(c).Gap(8).Justify(mygoui.End).Children(func() {
				if mygoui.Button(c, locales.ImportCancel()).Clicked() {
					st.Open = false
				}
				if mygoui.Button(c, locales.DuplicateCreate()).Clicked() {
					st.Open = false
					if act.Create != nil {
						act.Create()
					}
				}
				if mygoui.Button(c, locales.DuplicateUpdate()).Clicked() {
					st.Open = false
					if act.Update != nil {
						act.Update()
					}
				}
			})
		})
	})
}
