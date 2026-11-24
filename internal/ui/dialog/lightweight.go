package dialog

import (
	"strconv"
	"strings"

	mygoui "github.com/egoist/mygo/ui"

	"github.com/myclash/myclash/internal/config/verge"
	"github.com/myclash/myclash/internal/ui/theme"
	"github.com/myclash/myclash/internal/ui/widget"
	"github.com/myclash/myclash/locales"
)

// Lightweight 保存轻量模式设置弹窗的编辑态（ST-38）。
type Lightweight struct {
	// Open 控制弹窗是否可见。
	Open bool
	// AutoEnable 控制关闭/隐藏窗口后是否自动进入轻量模式。
	AutoEnable bool
	// AutoMinutes 是自动进入轻量模式的延时分钟数文本草稿。
	AutoMinutes string
	// Err 保存分钟数校验或保存失败时的错误提示。
	Err string
}

// LightweightActions 是轻量模式弹窗的保存与立即进入回调。
type LightweightActions struct {
	// Save 保存自动进入开关与延时分钟数。
	Save func(auto bool, minutes int) error
	// EnterNow 立即销毁窗口进入轻量模式。
	EnterNow func()
}

// OpenFrom 从 verge.Config 填充轻量模式弹窗并打开。
func (d *Lightweight) OpenFrom(cfg verge.Config) {
	d.Open = true
	d.AutoEnable = cfg.EnableAutoLightWeightMode
	d.AutoMinutes = strconv.Itoa(cfg.AutoLightWeightMinutes)
	d.Err = ""
}

// LightweightDialog 绘制轻量模式设置弹窗。
func LightweightDialog(c *mygoui.Context, d *Lightweight, act LightweightActions) {
	renderSettingsModal(c, &d.Open, 480, locales.LightweightTitle(), d.Err,
		func(p theme.Palette) {
			mygoui.Text(c, locales.LightweightHint()).
				FontSize(theme.TextSmall).TextColor(p.TextMuted).Lines(0, 3)
			mygoui.Checkbox(c, &d.AutoEnable, locales.LightweightAutoEnable())
			mygoui.TextInput(c, &d.AutoMinutes).
				FillWidth().
				Label(locales.LightweightAutoMinutes())
		},
		func(p theme.Palette) {
			lightweightFooter(c, p, d, act)
		},
	)
}

// lightweightFooter 绘制立即进入、取消与保存按钮。
func lightweightFooter(
	c *mygoui.Context, p theme.Palette, d *Lightweight, act LightweightActions,
) {
	mygoui.Row(c).Gap(theme.SpaceS).Children(func() {
		if widget.SmallButton(c, p, nil, locales.AdvancedLightweightNow(), false).Clicked() {
			d.Open = false
			if act.EnterNow != nil {
				act.EnterNow()
			}
		}
		mygoui.Spacer(c)
		if widget.SmallButton(c, p, nil, locales.ActionCancel(), false).Clicked() {
			d.Open = false
		}
		if widget.SmallButton(c, p, nil, locales.LightweightSave(), true).Clicked() {
			submitLightweight(d, act)
		}
	})
}

// submitLightweight 校验延时分钟数并提交保存。
func submitLightweight(d *Lightweight, act LightweightActions) {
	mins, err := strconv.Atoi(strings.TrimSpace(d.AutoMinutes))
	if err != nil || mins < 1 || mins > 1440 {
		d.Err = "延时分钟数需在 1–1440 之间"
		return
	}
	if act.Save != nil {
		if err := act.Save(d.AutoEnable, mins); err != nil {
			d.Err = err.Error()
			return
		}
	}
	d.Err = ""
	d.Open = false
}
