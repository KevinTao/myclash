package ui

import (
	mygoui "github.com/egoist/mygo/ui"
	ggbutton "github.com/kevintao/goglass/components/button"
	ggtoggle "github.com/kevintao/goglass/components/toggle"

	"github.com/myclash/myclash/internal/app"
	"github.com/myclash/myclash/internal/config/verge"
	"github.com/myclash/myclash/internal/ui/dialog"
	"github.com/myclash/myclash/internal/ui/icons"
	"github.com/myclash/myclash/internal/ui/theme"
	"github.com/myclash/myclash/internal/ui/widget"
	"github.com/myclash/myclash/locales"
)

// appearanceDialogs 归组外观与布局分组的 2 个设置对话框状态。
type appearanceDialogs struct {
	themeCustom dialog.ThemeCustom
	layout      dialog.LayoutSettings
}

// settingsAppearanceGroup 绘制「外观与布局」分组卡片（ST-20～ST-23）。
func (s *Shell) settingsAppearanceGroup(c *mygoui.Context, snap app.Snapshot, p theme.Palette) {
	cfg := snap.Settings.Config
	widget.CardTitled(c, p, locales.SettingsGroupAppearance(), func() {
		mygoui.Text(c, locales.AppearanceBody()).
			FontSize(theme.TextSmall).TextColor(p.TextMuted).Lines(0, 2)
		s.appearanceLanguageRow(c, cfg, p)
		widget.Divider(c, p)
		s.appearanceGlassStyleRow(c, cfg, p)
		widget.Divider(c, p)
		s.appearanceReduceMotionRow(c, cfg, p)
		widget.Divider(c, p)
		s.appearancePresetAndDialogs(c, cfg, p)
	})
}

// appearanceLanguageRow 绘制语言切换按钮组（ST-20）。
func (s *Shell) appearanceLanguageRow(c *mygoui.Context, cfg verge.Config, p theme.Palette) {
	settingsChoiceRow(c, p, locales.AppearanceLanguage(), cfg.Language, []settingChoice{
		{"", locales.AppearanceLangSystem()},
		{"zh-Hans", "简体中文"},
		{"en", "English"},
	}, func(code string) {
		logUIFailure("切换界面语言失败", s.app.SetLanguage(code))
	})
}

// appearanceGlassStyleRow 绘制 goglass 组件风格切换行（Solid / Liquid / Lens）。
func (s *Shell) appearanceGlassStyleRow(c *mygoui.Context, cfg verge.Config, p theme.Palette) {
	settingsChoiceRow(c, p, "组件风格", cfg.GlassStyle, []settingChoice{
		{verge.GlassStyleSolid, "Solid 烟熏玻璃"},
		{verge.GlassStyleLiquid, "Liquid 液态玻璃"},
		{verge.GlassStyleLens, "Lens 光学折射"},
	}, func(style string) {
		logUIFailure("切换组件风格失败", s.app.SetGlassStyle(style))
	})
}

// appearanceReduceMotionRow 绘制「减少动态效果」开关。
func (s *Shell) appearanceReduceMotionRow(c *mygoui.Context, cfg verge.Config, p theme.Palette) {
	s.reduceMotionOn = cfg.ReduceMotion
	want := s.reduceMotionOn
	mygoui.Row(c).Gap(theme.SpaceS).AlignItems(mygoui.Center).Children(func() {
		ggtoggle.New(c, &s.reduceMotionOn,
			ggtoggle.SM,
			toggleSkin(p),
			ggtoggle.Label("减少动态效果"),
		)
		if s.reduceMotionOn != want {
			logUIFailure("切换减少动态效果失败", s.app.SetReduceMotion(s.reduceMotionOn))
		}
		mygoui.Column(c).Children(func() {
			mygoui.Text(c, "减少动态效果").
				FontSize(theme.TextBody).TextColor(p.Text).SingleLine()
			mygoui.Text(c, "关闭切页过渡、仪表盘补间、地球聚焦与光色渐变等动画，进一步降低 GPU 占用").
				FontSize(theme.TextMicro).TextColor(p.TextFaint).SingleLine()
		})
	})
}

// appearancePresetAndDialogs 绘制地球光照预设与定制/布局弹窗入口（ST-22、ST-23）。
func (s *Shell) appearancePresetAndDialogs(c *mygoui.Context, cfg verge.Config, p theme.Palette) {
	mygoui.Column(c).Gap(theme.SpaceS).Children(func() {
		mygoui.Row(c).Gap(theme.SpaceS).AlignItems(mygoui.Center).Wrap().Children(func() {
			mygoui.Text(c, locales.AppearanceThemePreset()).
				FontSize(theme.TextBody).TextColor(p.Text).SingleLine()
			mygoui.Spacer(c)
			for _, preset := range theme.PresetNames() {
				active := cfg.ThemeSetting.Preset == preset
				variant := ggbutton.Outline
				if active {
					variant = ggbutton.Primary
				}
				swatch := theme.PresetLightColor(preset)
				label := theme.PresetLabel(preset)
				btn := widget.CapsuleButton(c, label, variant, ggbutton.SM,
					buttonSkin(p),
					ggbutton.Name(label),
					ggbutton.Content(func() {
						mygoui.Box(c).Size(8, 8).Radius(4).Background(swatch).
							Shadow(0, 0, 6, 0, swatch.Alpha(0.55))
						mygoui.Text(c, label).FontSize(12.8).FontWeight(500).SingleLine()
					}),
				)
				if btn.Clicked() && !active {
					ts := cfg.ThemeSetting
					ts.Preset = preset
					logUIFailure("切换地球光照失败", s.app.SaveThemeSetting(ts))
				}
			}
		})
		mygoui.Row(c).Gap(theme.SpaceS).Wrap().Children(func() {
			if widget.SmallButton(c, p, icons.Settings,
				locales.AppearanceCustomizeButton(), false).Clicked() {
				s.appearanceDlgs.themeCustom = dialog.NewThemeCustom(cfg.ThemeSetting)
			}
			if widget.SmallButton(c, p, icons.Settings,
				locales.AppearanceLayoutButton(), false).Clicked() {
				s.appearanceDlgs.layout = dialog.NewLayoutSettings(cfg.Layout)
			}
		})
	})
}

// appearanceOverlay 渲染主题定制与布局细节对话框。
func (s *Shell) appearanceOverlay(c *mygoui.Context) {
	dialog.ThemeCustomDialog(c, &s.appearanceDlgs.themeCustom, dialog.ThemeCustomActions{
		Save: s.app.SaveThemeSetting,
	})
	dialog.LayoutSettingsDialog(c, &s.appearanceDlgs.layout, dialog.LayoutSettingsActions{
		Save: s.app.SaveLayoutSetting,
	})
}
