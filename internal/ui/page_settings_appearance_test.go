package ui

import (
	"testing"

	mygoui "github.com/egoist/mygo/ui"

	"github.com/myclash/myclash/internal/app"
	"github.com/myclash/myclash/locales"
)

func TestSettingsPage_AppearanceGroupAndDialogs(t *testing.T) {
	snap := app.DefaultSnapshot()
	snap.Settings.ActiveGroup = settingsGroupAppearance
	a := app.NewWithState(snap)
	sh := New(a)
	sh.Navigate("/settings")

	tt := mygoui.NewTester(sh.View, 1180, 760)
	tt.Frame()

	for _, want := range []string{
		locales.AppearanceLanguage(),
		locales.AppearanceThemeMode(),
		locales.AppearanceThemePreset(),
		locales.AppearanceCustomizeButton(),
		locales.AppearanceLayoutButton(),
	} {
		if !tt.HasText(want) {
			t.Fatalf("外观分组缺少控件：%q", want)
		}
	}

	if err := tt.Click(locales.AppearanceCustomizeButton()); err != nil {
		t.Fatalf("点击主题定制失败: %v", err)
	}
	tt.Frame()
	if !sh.appearanceDlgs.themeCustom.Open || !tt.HasText(locales.ThemeCustomTitle()) {
		t.Fatal("未打开主题定制对话框")
	}

	// 测试窗口失焦暂停流量渲染标志。
	a.SetWindowFocused(false)
	if !a.IsTrafficRenderPaused() {
		t.Fatal("默认开启失焦暂停流量渲染时应返回 true")
	}
	a.SetWindowFocused(true)
	if a.IsTrafficRenderPaused() {
		t.Fatal("恢复聚焦后应返回 false")
	}
}
