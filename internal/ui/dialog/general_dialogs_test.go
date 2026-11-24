package dialog_test

import (
	"errors"
	"testing"

	mygoui "github.com/egoist/mygo/ui"

	"github.com/myclash/myclash/internal/app"
	"github.com/myclash/myclash/internal/config/verge"
	"github.com/myclash/myclash/internal/ui/dialog"
	"github.com/myclash/myclash/locales"
)

func TestHotkeysDialog_SavesAndDisplaysError(t *testing.T) {
	var dlg dialog.Hotkeys
	cfg := verge.Default()
	cfg.EnableGlobalHotkey = true
	cfg.Hotkeys = []string{app.HotkeyModeRule + ",CmdOrCtrl+Shift+R"}
	dlg.OpenFrom(cfg)

	var savedEnabled bool
	var savedList []string
	var fail bool
	tester := mygoui.NewTester(func(c *mygoui.Context) {
		dialog.HotkeysDialog(c, &dlg, dialog.HotkeysActions{
			Save: func(enabled bool, bindings []string) error {
				if fail {
					return errors.New("快捷键冲突")
				}
				savedEnabled = enabled
				savedList = bindings
				return nil
			},
		})
	}, 900, 720)

	// 先测试错误展示。
	fail = true
	tester.Frame()
	if err := tester.Click(locales.HotkeysSave()); err != nil {
		t.Fatalf("click save (fail): %v", err)
	}
	tester.Frame()
	if !dlg.Open || dlg.Err == "" {
		t.Fatalf("expected open dialog with error, open=%v err=%q", dlg.Open, dlg.Err)
	}

	// 再测试保存成功。
	fail = false
	tester.Frame()
	if err := tester.Click(locales.HotkeysSave()); err != nil {
		t.Fatalf("click save (ok): %v", err)
	}
	tester.Frame()
	if dlg.Open || !savedEnabled || len(savedList) != 1 {
		t.Fatalf("open=%v enabled=%v list=%v", dlg.Open, savedEnabled, savedList)
	}
}

func TestMiscSettingsDialog_SavesAndValidatesNumbers(t *testing.T) {
	var dlg dialog.MiscSettings
	dlg.OpenFrom(verge.Default())
	dlg.BuiltinEnhanced = false
	dlg.AppLogMaxSizeMB = "20"

	var got app.MiscSettingsInput
	var called bool
	tester := mygoui.NewTester(func(c *mygoui.Context) {
		dialog.MiscSettingsDialog(c, &dlg, dialog.MiscSettingsActions{
			Save: func(in app.MiscSettingsInput) error {
				called = true
				got = in
				return nil
			},
		})
	}, 900, 720)

	tester.Frame()
	if err := tester.Click(locales.MiscSave()); err != nil {
		t.Fatalf("click save: %v", err)
	}
	tester.Frame()
	if !called || dlg.Open || got.AppLogMaxSizeMB != 20 || got.EnableBuiltinEnhanced {
		t.Fatalf("called=%v open=%v got=%+v", called, dlg.Open, got)
	}

	// 非法数字输入应拦截并显示行内错误。
	dlg.OpenFrom(verge.Default())
	dlg.DefaultLatencyTO = "abc"
	called = false
	tester.Frame()
	if err := tester.Click(locales.MiscSave()); err != nil {
		t.Fatalf("click save (invalid): %v", err)
	}
	tester.Frame()
	if called || !dlg.Open || dlg.Err == "" {
		t.Fatalf("expected validation block: called=%v open=%v err=%q", called, dlg.Open, dlg.Err)
	}
}
