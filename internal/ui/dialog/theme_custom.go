package dialog

import (
	"errors"
	"strings"

	mygoui "github.com/egoist/mygo/ui"

	"github.com/myclash/myclash/internal/config/verge"
	"github.com/myclash/myclash/internal/ui/theme"
	"github.com/myclash/myclash/internal/ui/widget"
	"github.com/myclash/myclash/locales"
)

// 主题定制的圆角与密度下拉选项。
var (
	themeRadiusOptions  = []string{verge.ScaleCompact, verge.ScaleDefault, verge.ScaleLarge}
	themeDensityOptions = []string{verge.ScaleCompact, verge.ScaleDefault, verge.DensityComfy}
)

// ThemeCustom 是主题定制对话框的草稿状态（ST-22）。
type ThemeCustom struct {
	// Open 控制对话框显隐。
	Open bool
	// Preset 是内置主题预设名。
	Preset string
	// Primary 是主强调色输入值（#RRGGBB）。
	Primary string
	// Secondary 是辅强调色输入值。
	Secondary string
	// Info 是信息语义色输入值。
	Info string
	// Warning 是警告语义色输入值。
	Warning string
	// ErrorColor 是错误语义色输入值。
	ErrorColor string
	// Success 是成功语义色输入值。
	Success string
	// RadiusScale 是圆角档位。
	RadiusScale string
	// Density 是间距密度档位。
	Density string
	// Error 是校验或保存失败的行内提示。
	Error string
}

// ThemeCustomActions 是主题定制对话框的保存回调。
type ThemeCustomActions struct {
	// Save 保存主题定制配置。
	Save func(verge.ThemeSetting) error
}

// NewThemeCustom 从 verge.ThemeSetting 初始化对话框草稿。
func NewThemeCustom(ts verge.ThemeSetting) ThemeCustom {
	return ThemeCustom{
		Open:        true,
		Preset:      ts.Preset,
		Primary:     ts.PrimaryColor,
		Secondary:   ts.SecondaryColor,
		Info:        ts.InfoColor,
		Warning:     ts.WarningColor,
		ErrorColor:  ts.ErrorColor,
		Success:     ts.SuccessColor,
		RadiusScale: ts.RadiusScale,
		Density:     ts.Density,
	}
}

// ThemeCustomDialog 绘制主题定制对话框。
func ThemeCustomDialog(c *mygoui.Context, d *ThemeCustom, act ThemeCustomActions) {
	renderSettingsModal(c, &d.Open, 500, locales.ThemeCustomTitle(), d.Error,
		func(p theme.Palette) {
			themePresetAndScale(c, p, d)
			themeColorFields(c, p, d)
		},
		func(p theme.Palette) {
			themeCustomFooter(c, p, d, act)
		},
	)
}

// themePresetAndScale 绘制预设、圆角与密度下拉框。
func themePresetAndScale(c *mygoui.Context, p theme.Palette, d *ThemeCustom) {
	mygoui.Row(c).Gap(theme.SpaceS).Children(func() {
		mygoui.Column(c).Grow(1).Gap(4).Children(func() {
			mygoui.Text(c, locales.ThemeCustomPreset()).FontSize(theme.TextMicro).TextColor(p.TextMuted)
			mygoui.Select(c, &d.Preset, theme.PresetNames()).Label(locales.ThemeCustomPreset())
		})
		mygoui.Column(c).Grow(1).Gap(4).Children(func() {
			mygoui.Text(c, locales.ThemeCustomRadius()).FontSize(theme.TextMicro).TextColor(p.TextMuted)
			mygoui.Select(c, &d.RadiusScale, themeRadiusOptions).Label(locales.ThemeCustomRadius())
		})
		mygoui.Column(c).Grow(1).Gap(4).Children(func() {
			mygoui.Text(c, locales.ThemeCustomDensity()).FontSize(theme.TextMicro).TextColor(p.TextMuted)
			mygoui.Select(c, &d.Density, themeDensityOptions).Label(locales.ThemeCustomDensity())
		})
	})
}

// themeColorFields 绘制主色、辅色与语义色十六进制输入框。
func themeColorFields(c *mygoui.Context, p theme.Palette, d *ThemeCustom) {
	colorPairRow(c, p, locales.ThemeCustomPrimary(), &d.Primary,
		locales.ThemeCustomSecondary(), &d.Secondary)
	colorPairRow(c, p, locales.ThemeCustomInfo(), &d.Info,
		locales.ThemeCustomWarning(), &d.Warning)
	colorPairRow(c, p, locales.ThemeCustomError(), &d.ErrorColor,
		locales.ThemeCustomSuccess(), &d.Success)
}

// colorPairRow 绘制一行两个十六进制颜色输入框。
func colorPairRow(
	c *mygoui.Context, p theme.Palette, l1 string, v1 *string, l2 string, v2 *string,
) {
	mygoui.Row(c).Gap(theme.SpaceM).Children(func() {
		mygoui.Column(c).Grow(1).Gap(4).Children(func() {
			mygoui.Text(c, l1).FontSize(theme.TextMicro).TextColor(p.TextMuted).SingleLine()
			mygoui.TextInput(c, v1).FillWidth().Label(l1).Placeholder("#0EA5E9")
		})
		mygoui.Column(c).Grow(1).Gap(4).Children(func() {
			mygoui.Text(c, l2).FontSize(theme.TextMicro).TextColor(p.TextMuted).SingleLine()
			mygoui.TextInput(c, v2).FillWidth().Label(l2).Placeholder("#14B8A6")
		})
	})
}

// themeCustomFooter 绘制恢复默认、取消与保存按钮。
func themeCustomFooter(c *mygoui.Context, p theme.Palette, d *ThemeCustom, act ThemeCustomActions) {
	mygoui.Row(c).Gap(theme.SpaceS).AlignItems(mygoui.Center).Children(func() {
		if widget.SmallButton(c, p, nil, locales.ThemeCustomReset(), false).Clicked() {
			*d = NewThemeCustom(verge.DefaultThemeSetting())
		}
		mygoui.Spacer(c)
		if widget.SmallButton(c, p, nil, locales.ActionCancel(), false).Clicked() {
			d.Open = false
		}
		if widget.SmallButton(c, p, nil, locales.ThemeCustomSave(), true).Clicked() {
			submitThemeCustom(d, act)
		}
	})
}

// submitThemeCustom 校验所有非空颜色格式并触发保存回调。
func submitThemeCustom(d *ThemeCustom, act ThemeCustomActions) {
	d.Error = ""
	ts := verge.ThemeSetting{
		Preset:         d.Preset,
		PrimaryColor:   strings.TrimSpace(d.Primary),
		SecondaryColor: strings.TrimSpace(d.Secondary),
		InfoColor:      strings.TrimSpace(d.Info),
		WarningColor:   strings.TrimSpace(d.Warning),
		ErrorColor:     strings.TrimSpace(d.ErrorColor),
		SuccessColor:   strings.TrimSpace(d.Success),
		RadiusScale:    d.RadiusScale,
		Density:        d.Density,
	}
	if err := validateThemeHexes(ts); err != nil {
		d.Error = err.Error()
		return
	}
	if act.Save != nil {
		if err := act.Save(ts); err != nil {
			d.Error = err.Error()
			return
		}
	}
	d.Open = false
}

// validateThemeHexes 校验六个色板字段是否为空或合法 #RRGGBB。
func validateThemeHexes(ts verge.ThemeSetting) error {
	for _, hex := range []string{
		ts.PrimaryColor, ts.SecondaryColor, ts.InfoColor,
		ts.WarningColor, ts.ErrorColor, ts.SuccessColor,
	} {
		if !verge.ValidHexColor(hex) {
			return errors.New("颜色值必须为空或标准 #RRGGBB 格式")
		}
	}
	return nil
}
