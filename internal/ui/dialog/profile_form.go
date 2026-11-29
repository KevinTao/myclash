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
	// Local 表示是否为本地配置；本地配置隐藏并跳过远程订阅字段校验。
	Local bool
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
		panel := mygoui.Column(c).Width(500).Gap(theme.SpaceM)
		panel.Children(func() {
			profileFormHeader(c, p)
			profileFormFields(c, st)
			if !st.Local {
				profileFormSwitches(c, st)
			}
			if st.Error != "" {
				mygoui.Text(c, st.Error).FontSize(theme.TextBody).TextColor(p.RedText).Lines(0, 3)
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
			mygoui.Text(c, locales.ProfileFormTitle()).
				FontSize(theme.TextTitle).
				FontWeight(600).
				TextColor(p.Text)
			mygoui.Text(c, locales.ProfilesEditFields()).FontSize(theme.TextBody).TextColor(p.TextMuted)
		})
	})
}

// profileFormFields 绘制文本字段。
func profileFormFields(c *mygoui.Context, st *ProfileForm) {
	formLabel(c, locales.ProfileFormName(), func() {
		glassInput(c, &st.Name, locales.ProfileFormName(), "").AutoFocus()
	})
	formLabel(c, locales.ProfileFormDesc(), func() {
		glassInput(c, &st.Desc, locales.ProfileFormDesc(), "")
	})
	if !st.Local {
		formLabel(c, locales.ProfileFormURL(), func() {
			glassInput(c, &st.URL, locales.ProfileFormURL(), "")
		})
		formLabel(c, locales.ProfileFormUserAgent(), func() {
			glassInput(c, &st.UserAgent, locales.ProfileFormUserAgent(), "")
		})
		mygoui.Row(c).Gap(10).Children(func() {
			mygoui.Column(c).Grow(1).Gap(4).Children(func() {
				mygoui.Text(c, locales.ProfileFormTimeout()).
					FontSize(11).TextColor(theme.PaletteFor(c).TextMuted)
				glassInput(c, &st.Timeout, locales.ProfileFormTimeout(), "")
			})
			mygoui.Column(c).Grow(1).Gap(4).Children(func() {
				mygoui.Text(c, locales.ProfileFormInterval()).
					FontSize(11).TextColor(theme.PaletteFor(c).TextMuted)
				glassInput(c, &st.Interval, locales.ProfileFormInterval(), "")
			})
		})
	}
	formLabel(c, locales.ProfileFormIcon(), func() {
		glassInput(c, &st.Icon, locales.ProfileFormIcon(), "")
	})
}

// profileFormSwitches 绘制代理、证书与自动更新开关。
func profileFormSwitches(c *mygoui.Context, st *ProfileForm) {
	mygoui.Column(c).Gap(6).Children(func() {
		glassCheckbox(c, &st.WithProxy, locales.ProfileFormWithProxy())
		glassCheckbox(c, &st.SelfProxy, locales.ProfileFormSelfProxy())
		glassCheckbox(c, &st.IgnoreCert, locales.ProfileFormIgnoreCert())
		glassCheckbox(c, &st.AutoUpdate, locales.ProfileFormAutoUpdate())
	})
}

// formLabel 绘制一个带标题的字段。
func formLabel(c *mygoui.Context, label string, field func()) {
	mygoui.Column(c).Gap(4).Children(func() {
		mygoui.Text(c, label).FontSize(theme.TextMicro).TextColor(theme.PaletteFor(c).TextMuted)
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
	timeout, interval, ok := parseFormNumbers(st)
	if !ok {
		return
	}
	values := buildProfileFormValues(st, timeout, interval)
	if act.Save != nil {
		if err := act.Save(values); err != nil {
			st.Error = err.Error()
			return
		}
	}
	st.Open = false
}

// parseFormNumbers 校验并解析超时与更新间隔；本地配置跳过远程限制。
func parseFormNumbers(st *ProfileForm) (timeout, interval int, ok bool) {
	if st.Local {
		return profiles.DefaultTimeout, profiles.DefaultInterval, true
	}
	t, err := strconv.Atoi(strings.TrimSpace(st.Timeout))
	if err != nil || t < profiles.MinTimeout || t > profiles.MaxTimeout {
		st.Error = locales.ProfileFormInvalidTimeout()
		return 0, 0, false
	}
	iv, err := strconv.Atoi(strings.TrimSpace(st.Interval))
	if err != nil || iv < profiles.MinUpdateInterval || iv > profiles.MaxUpdateInterval {
		st.Error = locales.ProfileFormInvalidInterval()
		return 0, 0, false
	}
	return t, iv, true
}

// buildProfileFormValues 把表单状态整理成提交给应用层的字段结构。
func buildProfileFormValues(st *ProfileForm, timeout, interval int) ProfileFormValues {
	return ProfileFormValues{
		Name: strings.TrimSpace(st.Name), Desc: strings.TrimSpace(st.Desc),
		URL: strings.TrimSpace(st.URL), UserAgent: strings.TrimSpace(st.UserAgent),
		Icon:    strings.TrimSpace(st.Icon),
		Timeout: timeout, Interval: interval,
		WithProxy: st.WithProxy, SelfProxy: st.SelfProxy,
		IgnoreCert: st.IgnoreCert, AutoUpdate: st.AutoUpdate,
	}
}
