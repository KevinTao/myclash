package dialog

import (
	"testing"

	mygoui "github.com/egoist/mygo/ui"

	"github.com/myclash/myclash/internal/config/verge"
	"github.com/myclash/myclash/internal/ui/theme"
	"github.com/myclash/myclash/locales"
)

func TestThemeCustomDialog_ValidatesHexResetsAndSaves(t *testing.T) {
	d := NewThemeCustom(verge.DefaultThemeSetting())
	d.Primary = "not-hex"
	var saved verge.ThemeSetting

	tt := mygoui.NewTester(func(c *mygoui.Context) {
		ThemeCustomDialog(c, &d, ThemeCustomActions{
			Save: func(ts verge.ThemeSetting) error {
				saved = ts
				return nil
			},
		})
	}, 900, 640)
	tt.Frame()
	if err := tt.Click(locales.ThemeCustomSave()); err != nil {
		t.Fatalf("点击保存主题: %v", err)
	}
	tt.Frame()
	if !d.Open || d.Error == "" {
		t.Fatal("非法色值应阻止保存并提示错误")
	}

	if err := tt.Click(locales.ThemeCustomReset()); err != nil {
		t.Fatalf("点击恢复默认: %v", err)
	}
	tt.Frame()
	d.Preset = theme.PresetAurora
	if err := tt.Click(locales.ThemeCustomSave()); err != nil {
		t.Fatalf("点击保存主题: %v", err)
	}
	tt.Frame()
	if d.Open || saved.Preset != theme.PresetAurora {
		t.Fatalf("保存后状态异常：open=%v saved=%+v", d.Open, saved)
	}
}

func TestLayoutSettingsDialog_SavesValues(t *testing.T) {
	d := NewLayoutSettings(verge.DefaultLayoutSetting())
	d.TrafficGraph = false
	d.TrayShowSpeed = true
	var saved verge.LayoutSetting

	tt := mygoui.NewTester(func(c *mygoui.Context) {
		LayoutSettingsDialog(c, &d, LayoutSettingsActions{
			Save: func(ls verge.LayoutSetting) error {
				saved = ls
				return nil
			},
		})
	}, 900, 640)
	tt.Frame()
	if err := tt.Click(locales.LayoutSave()); err != nil {
		t.Fatalf("点击保存布局: %v", err)
	}
	tt.Frame()
	if d.Open || saved.ShowTrafficGraph() || !saved.TrayShowSpeed {
		t.Fatalf("布局未保存：open=%v saved=%+v", d.Open, saved)
	}
}
