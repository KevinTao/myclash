package dialog

import (
	mygoui "github.com/egoist/mygo/ui"

	"github.com/myclash/myclash/internal/ui/theme"
	"github.com/myclash/myclash/internal/ui/widget"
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
//
// 更新是推荐动作，放在最右、用强调色；另建与取消依次靠左，三个按钮等宽，
// 视线沿着一条基线读完即可决定。
func DuplicateDialog(c *mygoui.Context, st *Duplicate, act DuplicateActions) {
	if !st.Open {
		return
	}
	p := theme.PaletteFor(c)
	mygoui.Modal(c, &st.Open, func() {
		mygoui.Column(c).Width(420).Gap(theme.SpaceM).Children(func() {
			mygoui.Text(c, locales.DuplicateTitle()).
				FontSize(theme.TextTitle).
				FontWeight(600).
				TextColor(p.Text)
			mygoui.Text(c, locales.DuplicateBody()).
				FontSize(theme.TextBody).
				TextColor(p.TextMuted).
				Lines(0, 4)
			mygoui.Row(c).Gap(theme.SpaceS).Justify(mygoui.End).Children(func() {
				if widget.SmallButton(c, p, nil, locales.ImportCancel(), false).Clicked() {
					st.Open = false
				}
				if widget.SmallButton(c, p, nil, locales.DuplicateCreate(), false).Clicked() {
					st.Open = false
					if act.Create != nil {
						act.Create()
					}
				}
				if widget.SmallButton(c, p, nil, locales.DuplicateUpdate(), true).Clicked() {
					st.Open = false
					if act.Update != nil {
						act.Update()
					}
				}
			})
		})
	})
}
