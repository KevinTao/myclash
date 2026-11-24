package ui

import (
	"testing"

	mygoui "github.com/egoist/mygo/ui"

	"github.com/myclash/myclash/internal/app"
	"github.com/myclash/myclash/internal/config/verge"
	"github.com/myclash/myclash/locales"
)

func TestSettingsAdvancedAndAboutGroups_Interactions(t *testing.T) {
	a := app.New()
	dir := t.TempDir()
	a.SetDataDir(dir)

	var relaunched bool
	a.SetRelaunch(func() { relaunched = true })
	var lwDestroyed bool
	a.SetLightweightHooks(app.LightweightHooks{
		DestroyWindow: func() { lwDestroyed = true },
	})

	s := New(a)
	s.Navigate("/settings")
	s.settings.group = settingsGroupAdvanced

	tt := mygoui.NewTester(s.View, 1180, 760)
	tt.Frame()

	// 切换终端 shell 类型为 Fish。
	if err := tt.Click("Fish"); err != nil {
		t.Fatalf("点击 Fish: %v", err)
	}
	tt.Frame()
	cfg, err := verge.Load(verge.Path(dir))
	if err != nil {
		t.Fatalf("读取 verge.yaml: %v", err)
	}
	if cfg.EnvType != verge.EnvFish {
		t.Fatalf("EnvType = %q, want %q", cfg.EnvType, verge.EnvFish)
	}

	// 打开轻量模式弹窗。
	if err := tt.Click(locales.AdvancedLightweightButton()); err != nil {
		t.Fatalf("点击轻量模式弹窗按钮: %v", err)
	}
	tt.Frame()
	if !s.lwDlg.Open {
		t.Fatal("期望轻量模式弹窗打开")
	}
	s.lwDlg.Open = false
	tt.Frame()

	// 点击立即进入轻量模式。
	if err := tt.Click(locales.AdvancedLightweightNow()); err != nil {
		t.Fatalf("点击立即进入轻量模式: %v", err)
	}
	tt.Frame()
	if !lwDestroyed || !a.IsLightweightMode() {
		t.Fatalf("期望进入轻量模式，destroyed=%v active=%v", lwDestroyed, a.IsLightweightMode())
	}

	// 点击重启应用应走 Relaunch 回调（与重启内核区分）。
	if err := tt.Click(locales.AdvancedRelaunchApp()); err != nil {
		t.Fatalf("点击重启应用: %v", err)
	}
	tt.Frame()
	if !relaunched {
		t.Fatal("期望触发 RelaunchApp 回调")
	}

	// 切到关于分组并渲染无异常。
	s.settings.group = settingsGroupAbout
	tt.Frame()
}
