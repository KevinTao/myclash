package dialog

import (
	"strings"

	mygoui "github.com/egoist/mygo/ui"

	"github.com/myclash/myclash/internal/app"
	"github.com/myclash/myclash/internal/config/verge"
	"github.com/myclash/myclash/internal/ui/theme"
	"github.com/myclash/myclash/internal/ui/widget"
	"github.com/myclash/myclash/locales"
)

// hotkeyActionItem 描述单条可配置的全局热键动作。
type hotkeyActionItem struct {
	action string
	label  func() string
}

// hotkeyActionItems 列出全部 6 类内置全局热键动作。
var hotkeyActionItems = []hotkeyActionItem{
	{action: app.HotkeyToggleWindow, label: locales.HotkeysToggleWindow},
	{action: app.HotkeyModeRule, label: locales.HotkeysModeRule},
	{action: app.HotkeyModeGlobal, label: locales.HotkeysModeGlobal},
	{action: app.HotkeyModeDirect, label: locales.HotkeysModeDirect},
	{action: app.HotkeyToggleSysproxy, label: locales.HotkeysToggleSysproxy},
	{action: app.HotkeyToggleTun, label: locales.HotkeysToggleTun},
}

// Hotkeys 保存全局热键设置弹窗的编辑态。
type Hotkeys struct {
	// Open 控制弹窗是否可见。
	Open bool
	// Enabled 是全局热键总开关。
	Enabled bool
	// Bindings 按固定顺序保存 6 类热键动作的快捷键字符串。
	Bindings [6]string
	// Err 保存校验冲突或系统注册失败的错误提示。
	Err string
}

// HotkeysActions 是全局热键弹窗的保存回调。
type HotkeysActions struct {
	// Save 校验并保存全局热键配置；失败时返回错误文本展示在弹窗内。
	Save func(enabled bool, bindings []string) error
}

// OpenFrom 从 verge.Config 填充全局热键弹窗并打开。
func (d *Hotkeys) OpenFrom(cfg verge.Config) {
	d.Open = true
	d.Enabled = cfg.EnableGlobalHotkey
	d.Bindings = [6]string{}
	d.Err = ""
	for _, entry := range cfg.Hotkeys {
		action, accel, ok := strings.Cut(strings.TrimSpace(entry), ",")
		if !ok {
			continue
		}
		for i, item := range hotkeyActionItems {
			if item.action == strings.TrimSpace(action) {
				d.Bindings[i] = strings.TrimSpace(accel)
				break
			}
		}
	}
}

// HotkeysDialog 绘制全局热键设置弹窗。
func HotkeysDialog(c *mygoui.Context, d *Hotkeys, act HotkeysActions) {
	renderSettingsModal(c, &d.Open, 540, locales.HotkeysTitle(), d.Err,
		func(p theme.Palette) {
			mygoui.Checkbox(c, &d.Enabled, locales.HotkeysEnable())
			for i, item := range hotkeyActionItems {
				idx := i
				hotkeyBindingRow(c, p, item.label(), &d.Bindings[idx])
			}
		},
		func(p theme.Palette) {
			hotkeysFooter(c, p, d, act)
		},
	)
}

// hotkeyBindingRow 绘制单条热键输入行与一键清除按钮。
func hotkeyBindingRow(c *mygoui.Context, p theme.Palette, label string, value *string) {
	mygoui.Row(c).Gap(theme.SpaceS).AlignItems(mygoui.Center).Children(func() {
		mygoui.TextInput(c, value).
			FillWidth().
			Label(label).
			Placeholder(locales.HotkeysPlaceholder())
		if widget.SmallButton(c, p, nil, locales.HotkeysClear(), false).Clicked() {
			*value = ""
		}
	})
}

// hotkeysFooter 绘制全局热键弹窗底部取消与保存按钮。
func hotkeysFooter(c *mygoui.Context, p theme.Palette, d *Hotkeys, act HotkeysActions) {
	mygoui.Row(c).Gap(theme.SpaceS).Children(func() {
		mygoui.Spacer(c)
		if widget.SmallButton(c, p, nil, locales.ActionCancel(), false).Clicked() {
			d.Open = false
		}
		if widget.SmallButton(c, p, nil, locales.HotkeysSave(), true).Clicked() {
			submitHotkeys(d, act)
		}
	})
}

// submitHotkeys 序列化 6 项绑定并提交给应用层校验与注册。
func submitHotkeys(d *Hotkeys, act HotkeysActions) {
	if act.Save == nil {
		d.Open = false
		return
	}
	list := make([]string, 0, len(hotkeyActionItems))
	for i, item := range hotkeyActionItems {
		if acc := strings.TrimSpace(d.Bindings[i]); acc != "" {
			list = append(list, item.action+","+acc)
		}
	}
	if err := act.Save(d.Enabled, list); err != nil {
		d.Err = err.Error()
		return
	}
	d.Err = ""
	d.Open = false
}
