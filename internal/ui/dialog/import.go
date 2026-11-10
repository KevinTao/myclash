// Package dialog 提供覆盖在窗口上的对话框。
//
// 对话框只负责渲染与收集输入，具体动作由调用方以回调传入，便于在视图测试
// 中替换成假实现。
package dialog

import (
	mygoui "github.com/egoist/mygo/ui"

	"github.com/myclash/myclash/internal/app"
	"github.com/myclash/myclash/internal/errs"
	"github.com/myclash/myclash/locales"
)

// Import 是订阅导入对话框的界面状态。
type Import struct {
	// Open 控制对话框是否显示；用户按 Esc 或点击外部时由框架置为 false。
	Open bool
	// URL 是输入框绑定的地址。
	URL string
	// URLMissing 表示用户在没有填写地址时点了导入。
	URLMissing bool
}

// ImportActions 是导入对话框触发的动作。
type ImportActions struct {
	// Submit 以地址发起导入；raw 为空时调用方应忽略。
	Submit func(raw string)
	// PickFile 打开系统文件选择器并导入所选文件。
	PickFile func()
}

// ImportDialog 渲染导入对话框，并回显进行中与失败状态。
func ImportDialog(c *mygoui.Context, st *Import, status app.ImportState, act ImportActions) {
	if !st.Open {
		return
	}

	mygoui.Modal(c, &st.Open, func() {
		mygoui.Column(c).Gap(10).Width(420).Children(func() {
			mygoui.Text(c, locales.ImportDialogTitle()).FontSize(16).Bold()

			mygoui.TextInput(c, &st.URL).
				Placeholder(locales.ImportUrlPlaceholder()).
				AutoFocus()

			if st.URLMissing {
				mygoui.Text(c, locales.ImportUrlRequired()).TextColor(c.Theme().Danger)
			}
			if msg := statusText(status); msg != "" {
				mygoui.Text(c, msg).TextColor(c.Theme().Danger)
			}
			if status.Busy {
				mygoui.Row(c).Gap(6).AlignItems(mygoui.Center).Children(func() {
					mygoui.Spinner(c)
					mygoui.Text(c, locales.ImportBusy()).TextColor(c.Theme().TextMuted)
				})
			}

			mygoui.Row(c).Gap(8).Justify(mygoui.End).Children(func() {
				if mygoui.Button(c, locales.ImportCancel()).Clicked() {
					st.Open = false
				}
				if mygoui.Button(c, locales.HomeImportFile()).Clicked() {
					if act.PickFile != nil {
						act.PickFile()
					}
				}
				if mygoui.PrimaryButton(c, locales.ImportConfirm()).Clicked() {
					if st.URL == "" {
						st.URLMissing = true
						return
					}
					st.URLMissing = false
					if act.Submit != nil {
						act.Submit(st.URL)
					}
				}
			})
		})
	})
}

// statusText 把导入状态映射为当前语言的提示；无提示时返回空串。
func statusText(status app.ImportState) string {
	if status.Busy || status.Done || status.Kind == "" {
		return ""
	}
	switch errs.Kind(status.Kind) {
	case errs.KindNetwork:
		return locales.ImportErrorNetwork()
	case errs.KindTimeout:
		return locales.ImportErrorTimeout()
	case errs.KindInvalidConfig:
		return locales.ImportErrorInvalidConfig()
	default:
		return locales.ImportErrorUnknown()
	}
}
