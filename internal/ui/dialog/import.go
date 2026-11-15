// Package dialog 提供覆盖在窗口上的对话框。
//
// 对话框只负责渲染与收集输入，具体动作由调用方以回调传入，便于在视图测试
// 中替换成假实现。
package dialog

import (
	mygoui "github.com/egoist/mygo/ui"

	"github.com/myclash/myclash/internal/app"
	"github.com/myclash/myclash/internal/errs"
	"github.com/myclash/myclash/internal/ui/icons"
	"github.com/myclash/myclash/internal/ui/theme"
	"github.com/myclash/myclash/internal/ui/widget"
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
	// AddOnly 表示只加入列表，不切换当前配置。
	AddOnly bool
}

// ImportActions 是导入对话框触发的动作。
type ImportActions struct {
	// Submit 以地址发起导入；raw 为空时调用方应忽略。
	Submit func(raw string)
	// PickFile 打开系统文件选择器并导入所选文件。
	PickFile func()
	// Paste 从剪贴板读取地址填入输入框。
	Paste func()
}

// ImportDialog 渲染导入对话框，并回显进行中与失败状态。
func ImportDialog(c *mygoui.Context, st *Import, status app.ImportState, act ImportActions) {
	if !st.Open {
		return
	}
	p := theme.PaletteFor(c)

	mygoui.Modal(c, &st.Open, func() {
		panel := mygoui.Column(c).Width(440).Gap(theme.SpaceM)
		panel.Children(func() {
			importHeader(c, p)
			importForm(c, st, status, p)
			mygoui.Box(c).Height(1).Background(p.Separator)
			importButtons(c, p, st, act)
		})
	})
}

// importHeader 绘制对话框的图标、标题与说明。
func importHeader(c *mygoui.Context, p theme.Palette) {
	mygoui.Row(c).Gap(12).AlignItems(mygoui.Center).Children(func() {
		widget.IconTile(c, 40, 12, p.Accent, p.Purple, p.AccentText, icons.Link, 20)
		mygoui.Column(c).Grow(1).Gap(2).Children(func() {
			mygoui.Text(c, locales.ImportDialogTitle()).
				FontSize(16).
				FontWeight(600).
				TextColor(p.Text)
			mygoui.Text(c, locales.ImportDialogBody()).
				FontSize(11.5).
				TextColor(p.TextMuted).
				Lines(0, 2)
		})
	})
}

// importForm 绘制地址输入与进行中、失败提示。
func importForm(c *mygoui.Context, st *Import, status app.ImportState, p theme.Palette) {
	mygoui.TextInput(c, &st.URL).
		Placeholder(locales.ImportUrlPlaceholder()).
		FillWidth().
		AutoFocus()

	mygoui.Checkbox(c, &st.AddOnly, locales.ImportAddOnly())
	if st.URLMissing {
		mygoui.Text(c, locales.ImportUrlRequired()).FontSize(theme.TextBody).TextColor(p.RedText)
	}
	if msg := statusText(status); msg != "" {
		mygoui.Text(c, msg).FontSize(theme.TextBody).TextColor(p.RedText)
	}
	if status.Busy {
		mygoui.Row(c).Gap(7).AlignItems(mygoui.Center).Children(func() {
			mygoui.Spinner(c).FontSize(theme.TextBody)
			mygoui.Text(c, locales.ImportBusy()).FontSize(theme.TextBody).TextColor(p.TextMuted)
		})
	}
}

// importButtons 绘制文件选择、取消与确认。
func importButtons(c *mygoui.Context, p theme.Palette, st *Import, act ImportActions) {
	mygoui.Row(c).Gap(8).AlignItems(mygoui.Center).Children(func() {
		if widget.SmallButton(c, p, icons.Clipboard, locales.ImportPaste(), false).Clicked() {
			if act.Paste != nil {
				act.Paste()
			}
		}
		if widget.SmallButton(c, p, icons.File, locales.HomeImportFile(), false).Clicked() {
			if act.PickFile != nil {
				act.PickFile()
			}
		}
		mygoui.Spacer(c)
		if widget.SmallButton(c, p, nil, locales.ImportCancel(), false).Clicked() {
			st.Open = false
		}
		if widget.SmallButton(c, p, nil, locales.ImportConfirm(), true).Clicked() {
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
