package dialog

import (
	"strconv"
	"strings"

	mygoui "github.com/egoist/mygo/ui"

	"github.com/myclash/myclash/internal/config/profiles"
	"github.com/myclash/myclash/internal/ui/icons"
	"github.com/myclash/myclash/internal/ui/theme"
	"github.com/myclash/myclash/internal/ui/widget"
	"github.com/myclash/myclash/locales"
)

// ProfileForm 是订阅字段编辑表单的界面状态。
type ProfileForm struct {
	// Open 控制显示。
	Open bool
	// UID 是正在编辑的配置。
	UID string
	// Name、Desc、URL、UserAgent、Icon 是文本字段。
	Name, Desc, URL, UserAgent, Icon string
	// Timeout 与 Interval 是数字字段的文本形式，保存时再解析。
	Timeout, Interval string
	// WithProxy、SelfProxy、IgnoreCert、AutoUpdate 是布尔开关。
	WithProxy, SelfProxy, IgnoreCert, AutoUpdate bool
	// Error 是保存失败或校验失败的原因。
	Error string
}

// ProfileFormValues 是表单提交时的已解析字段。
type ProfileFormValues struct {
	// Name、Desc、URL、UserAgent、Icon 是文本字段。
	Name, Desc, URL, UserAgent, Icon string
	// Timeout 是秒，Interval 是分钟。
	Timeout, Interval int
	// 布尔开关含义同 ProfileForm。
	WithProxy, SelfProxy, IgnoreCert, AutoUpdate bool
}

// ProfileFormActions 是表单触发的动作。
type ProfileFormActions struct {
	// Save 保存字段；返回错误时表单保持打开并显示原因。
	Save func(ProfileFormValues) error
}

// ProfileFormDialog 渲染订阅字段编辑表单。
func ProfileFormDialog(c *mygoui.Context, st *ProfileForm, act ProfileFormActions) {
	if !st.Open {
		return
	}
	p := theme.PaletteFor(c)

	mygoui.Modal(c, &st.Open, func() {
		panel := mygoui.Column(c).Width(500).Padding(4).Gap(12)
		panel.Children(func() {
			profileFormHeader(c, p)
			profileFormFields(c, st)
			profileFormSwitches(c, st)
			if st.Error != "" {
				mygoui.Text(c, st.Error).FontSize(11.5).TextColor(p.RedText).Lines(0, 3)
			}
			mygoui.Box(c).Height(1).Background(p.Separator)
			profileFormButtons(c, p, st, act)
		})
	})
}

// profileFormHeader 绘制标题与说明。
func profileFormHeader(c *mygoui.Context, p theme.Palette) {
	mygoui.Row(c).Gap(12).AlignItems(mygoui.Center).Children(func() {
		widget.IconTile(c, 40, 12, p.Accent, p.Purple, p.AccentText, icons.Profiles, 20)
		mygoui.Column(c).Grow(1).Gap(2).Children(func() {
			mygoui.Text(c, locales.ProfileFormTitle()).FontSize(16).FontWeight(600).TextColor(p.Text)
			mygoui.Text(c, locales.ProfilesEditFields()).FontSize(11.5).TextColor(p.TextMuted)
		})
	})
}

// profileFormFields 绘制文本字段。
func profileFormFields(c *mygoui.Context, st *ProfileForm) {
	formLabel(c, locales.ProfileFormName(), func() {
		mygoui.TextInput(c, &st.Name).FillWidth().AutoFocus()
	})
	formLabel(c, locales.ProfileFormDesc(), func() {
		mygoui.TextInput(c, &st.Desc).FillWidth()
	})
	formLabel(c, locales.ProfileFormURL(), func() {
		mygoui.TextInput(c, &st.URL).FillWidth()
	})
	formLabel(c, locales.ProfileFormUserAgent(), func() {
		mygoui.TextInput(c, &st.UserAgent).FillWidth()
	})
	mygoui.Row(c).Gap(10).Children(func() {
		mygoui.Column(c).Grow(1).Gap(4).Children(func() {
			mygoui.Text(c, locales.ProfileFormTimeout()).
				FontSize(11).TextColor(theme.PaletteFor(c).TextMuted)
			mygoui.TextInput(c, &st.Timeout).FillWidth()
		})
		mygoui.Column(c).Grow(1).Gap(4).Children(func() {
			mygoui.Text(c, locales.ProfileFormInterval()).
				FontSize(11).TextColor(theme.PaletteFor(c).TextMuted)
			mygoui.TextInput(c, &st.Interval).FillWidth()
		})
	})
	formLabel(c, locales.ProfileFormIcon(), func() {
		mygoui.TextInput(c, &st.Icon).FillWidth()
	})
}

// profileFormSwitches 绘制代理、证书与自动更新开关。
func profileFormSwitches(c *mygoui.Context, st *ProfileForm) {
	mygoui.Column(c).Gap(6).Children(func() {
		mygoui.Checkbox(c, &st.WithProxy, locales.ProfileFormWithProxy())
		mygoui.Checkbox(c, &st.SelfProxy, locales.ProfileFormSelfProxy())
		mygoui.Checkbox(c, &st.IgnoreCert, locales.ProfileFormIgnoreCert())
		mygoui.Checkbox(c, &st.AutoUpdate, locales.ProfileFormAutoUpdate())
	})
}

// formLabel 绘制一个带标题的字段。
func formLabel(c *mygoui.Context, label string, field func()) {
	mygoui.Column(c).Gap(4).Children(func() {
		mygoui.Text(c, label).FontSize(11).TextColor(theme.PaletteFor(c).TextMuted)
		field()
	})
}

// profileFormButtons 绘制取消与保存。
func profileFormButtons(
	c *mygoui.Context, p theme.Palette, st *ProfileForm, act ProfileFormActions,
) {
	mygoui.Row(c).Gap(8).Justify(mygoui.End).Children(func() {
		if widget.SmallButton(c, p, nil, locales.ProfileFormCancel(), false).Clicked() {
			st.Open = false
		}
		if widget.SmallButton(c, p, nil, locales.ProfileFormSave(), true).Clicked() {
			submitProfileForm(st, act)
		}
	})
}

// submitProfileForm 解析数字字段并调用保存；失败留在表单内展示原因。
func submitProfileForm(st *ProfileForm, act ProfileFormActions) {
	st.Error = ""
	timeout, err := strconv.Atoi(strings.TrimSpace(st.Timeout))
	if err != nil || timeout < profiles.MinTimeout || timeout > profiles.MaxTimeout {
		st.Error = locales.ProfileFormInvalidTimeout()
		return
	}
	interval, err := strconv.Atoi(strings.TrimSpace(st.Interval))
	if err != nil || interval < profiles.MinUpdateInterval || interval > profiles.MaxUpdateInterval {
		st.Error = locales.ProfileFormInvalidInterval()
		return
	}

	values := ProfileFormValues{
		Name: strings.TrimSpace(st.Name), Desc: strings.TrimSpace(st.Desc),
		URL: strings.TrimSpace(st.URL), UserAgent: strings.TrimSpace(st.UserAgent),
		Icon:    strings.TrimSpace(st.Icon),
		Timeout: timeout, Interval: interval,
		WithProxy: st.WithProxy, SelfProxy: st.SelfProxy,
		IgnoreCert: st.IgnoreCert, AutoUpdate: st.AutoUpdate,
	}
	if act.Save != nil {
		if err := act.Save(values); err != nil {
			st.Error = err.Error()
			return
		}
	}
	st.Open = false
}
