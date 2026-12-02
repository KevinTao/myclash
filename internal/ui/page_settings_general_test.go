package ui

import (
	"testing"

	mygoui "github.com/egoist/mygo/ui"

	"github.com/myclash/myclash/internal/app"
	"github.com/myclash/myclash/internal/config/verge"
	"github.com/myclash/myclash/locales"
)

func TestSettingsGeneralGroup_TrayClickIncludesQuickPanel(t *testing.T) {
	a := app.New()
	dir := t.TempDir()
	a.SetDataDir(dir)

	s := New(a)
	s.Navigate("/settings")
	s.settings.group = settingsGroupGeneral

	tt := mygoui.NewTester(s.View, 1180, 760)
	tt.Frame()

	for _, tc := range []struct {
		label string
		want  string
	}{
		{locales.GeneralTrayShowWindow(), verge.TrayShowWindow},
		{locales.GeneralTrayMenu(), verge.TrayMenu},
		{locales.GeneralTrayNone(), verge.TrayNone},
		{locales.GeneralTrayPopover(), verge.TrayPopover},
	} {
		if err := tt.Click(tc.label); err != nil {
			t.Fatalf("点击 %q: %v", tc.label, err)
		}
		tt.Frame()
		cfg, err := verge.Load(verge.Path(dir))
		if err != nil {
			t.Fatalf("读取 verge.yaml: %v", err)
		}
		if cfg.TrayClick != tc.want {
			t.Fatalf("点击 %q 后 TrayClick = %q, want %q", tc.label, cfg.TrayClick, tc.want)
		}
	}
}

func TestSettingsGeneralGroup_TrayStartPageAndDialogs(t *testing.T) {
	a := app.New()
	dir := t.TempDir()
	a.SetDataDir(dir)

	s := New(a)
	s.Navigate("/settings")
	s.settings.group = settingsGroupGeneral

	tt := mygoui.NewTester(s.View, 1180, 760)
	tt.Frame()

	// 点击托盘行为「弹出托盘菜单」。
	if err := tt.Click(locales.GeneralTrayMenu()); err != nil {
		t.Fatalf("点击托盘菜单选项: %v", err)
	}
	tt.Frame()
	cfg, err := verge.Load(verge.Path(dir))
	if err != nil {
		t.Fatalf("读取 verge.yaml: %v", err)
	}
	if cfg.TrayClick != verge.TrayMenu {
		t.Fatalf("TrayClick = %q, want %q", cfg.TrayClick, verge.TrayMenu)
	}

	// 点击启动页「记住上次退出页面」。
	if err := tt.Click(locales.GeneralStartPageLast()); err != nil {
		t.Fatalf("点击启动页选项: %v", err)
	}
	tt.Frame()
	cfg, err = verge.Load(verge.Path(dir))
	if err != nil {
		t.Fatalf("读取 verge.yaml: %v", err)
	}
	if cfg.StartPage != app.StartPageLast {
		t.Fatalf("StartPage = %q, want %q", cfg.StartPage, app.StartPageLast)
	}

	// 打开全局热键弹窗并确认打开态。
	if err := tt.Click(locales.GeneralHotkeysButton()); err != nil {
		t.Fatalf("点击全局热键按钮: %v", err)
	}
	tt.Frame()
	if !s.generalDlgs.hotkeys.Open {
		t.Fatal("期望全局热键弹窗打开")
	}
	s.generalDlgs.hotkeys.Open = false
	tt.Frame()

	// 打开杂项弹窗并确认打开态。
	if err := tt.Click(locales.GeneralMiscButton()); err != nil {
		t.Fatalf("点击杂项设置按钮: %v", err)
	}
	tt.Frame()
	if !s.generalDlgs.misc.Open {
		t.Fatal("期望杂项设置弹窗打开")
	}
}
