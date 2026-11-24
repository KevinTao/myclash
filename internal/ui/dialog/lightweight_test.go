package dialog_test

import (
	"testing"

	mygoui "github.com/egoist/mygo/ui"

	"github.com/myclash/myclash/internal/config/verge"
	"github.com/myclash/myclash/internal/ui/dialog"
	"github.com/myclash/myclash/locales"
)

func TestLightweightDialog_ValidatesSavesAndEntersNow(t *testing.T) {
	var dlg dialog.Lightweight
	dlg.OpenFrom(verge.Default())
	dlg.AutoEnable = true
	dlg.AutoMinutes = "0"

	var savedAuto bool
	var savedMins int
	var enteredNow bool
	tt := mygoui.NewTester(func(c *mygoui.Context) {
		dialog.LightweightDialog(c, &dlg, dialog.LightweightActions{
			Save: func(auto bool, minutes int) error {
				savedAuto = auto
				savedMins = minutes
				return nil
			},
			EnterNow: func() { enteredNow = true },
		})
	}, 900, 640)

	// 非法分钟数应阻止保存并提示错误。
	tt.Frame()
	if err := tt.Click(locales.LightweightSave()); err != nil {
		t.Fatalf("click save (invalid): %v", err)
	}
	tt.Frame()
	if !dlg.Open || dlg.Err == "" {
		t.Fatalf("expected error on invalid minutes, open=%v err=%q", dlg.Open, dlg.Err)
	}

	// 合法分钟数保存成功并关闭弹窗。
	dlg.AutoMinutes = "15"
	tt.Frame()
	if err := tt.Click(locales.LightweightSave()); err != nil {
		t.Fatalf("click save (valid): %v", err)
	}
	tt.Frame()
	if dlg.Open || !savedAuto || savedMins != 15 {
		t.Fatalf("open=%v auto=%v mins=%d", dlg.Open, savedAuto, savedMins)
	}

	// 立即进入轻量模式应触发 EnterNow 回调。
	dlg.OpenFrom(verge.Default())
	tt.Frame()
	if err := tt.Click(locales.AdvancedLightweightNow()); err != nil {
		t.Fatalf("click enter now: %v", err)
	}
	tt.Frame()
	if dlg.Open || !enteredNow {
		t.Fatalf("expected EnterNow invoked, open=%v entered=%v", dlg.Open, enteredNow)
	}
}
