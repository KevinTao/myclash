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

	var dark bool
	tt := mygoui.NewTester(func(c *mygoui.Context) {
		sh.View(c)
		dark = c.Theme().Dark
	}, 1180, 760)
	tt.SetDark(false)
	tt.Frame()
	if !dark {
		t.Fatal("系统使用浅色外观时，主窗口仍应使用深色")
	}
	for _, removed := range []string{"Theme mode", "主题模式", "Light", "浅色", "背景地球自转"} {
		if tt.HasText(removed) {
			t.Fatalf("外观分组仍存在主题模式控件：%q", removed)
		}
	}

	for _, want := range []string{
		locales.AppearanceLanguage(),
		"组件风格",
		"Solid 烟熏玻璃",
		"Liquid 液态玻璃",
		"Lens 光学折射",
		"减少动态效果",
		locales.AppearanceThemePreset(),
		"流光壁纸",
		"赛博霓虹",
		"极地极光",
		"落日琥珀",
		"液态石墨",
		locales.AppearanceCustomizeButton(),
		locales.AppearanceLayoutButton(),
	} {
		if !tt.HasText(want) {
			t.Fatalf("外观分组缺少控件：%q", want)
		}
	}

	if err := tt.Click("赛博霓虹"); err != nil {
		t.Fatalf("点击赛博霓虹预设失败: %v", err)
	}
	a.FlushForTest()
	tt.Frame()
	if got := a.Snapshot().Settings.Config.ThemeSetting.Preset; got != "neon" {
		t.Fatalf("切换主题预设后 Preset = %q, want neon", got)
	}

	if err := tt.Click("Lens 光学折射"); err != nil {
		t.Fatalf("点击 Lens 组件风格失败: %v", err)
	}
	a.FlushForTest()
	tt.Frame()
	if got := a.Snapshot().Verge.GlassStyle; got != "lens" {
		t.Fatalf("切换组件风格后 Verge.GlassStyle = %q, want lens", got)
	}
	if err := tt.Click("Solid 烟熏玻璃"); err != nil {
		t.Fatalf("点击 Solid 组件风格失败: %v", err)
	}
	a.FlushForTest()
	tt.Frame()
	if got := a.Snapshot().Verge.GlassStyle; got != "solid" {
		t.Fatalf("切换组件风格后 Verge.GlassStyle = %q, want solid", got)
	}

	if a.Snapshot().Settings.Config.ReduceMotion {
		t.Fatal("默认应关闭减少动态效果")
	}
	if err := tt.Click("减少动态效果"); err != nil {
		t.Fatalf("点击减少动态效果开关失败: %v", err)
	}
	a.FlushForTest()
	tt.Frame()
	if !a.Snapshot().Settings.Config.ReduceMotion {
		t.Fatal("点击开关后应开启减少动态效果")
	}
	if err := tt.Click("减少动态效果"); err != nil {
		t.Fatalf("再次点击减少动态效果开关失败: %v", err)
	}
	a.FlushForTest()
	tt.Frame()
	if a.Snapshot().Settings.Config.ReduceMotion {
		t.Fatal("再次点击开关后应关闭减少动态效果")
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
