package dialog

import (
	"errors"
	"testing"

	mygoui "github.com/egoist/mygo/ui"

	"github.com/myclash/myclash/internal/app"
	"github.com/myclash/myclash/internal/config/verge"
	"github.com/myclash/myclash/locales"
)

func TestSysproxyDetail_ClosedRendersNothing(t *testing.T) {
	d := SysproxyDetail{}
	tt := mygoui.NewTester(func(c *mygoui.Context) {
		SysproxyDetailDialog(c, &d, SysproxyDetailActions{})
	}, 900, 640)
	tt.Frame()
	if tt.HasText(locales.SysproxyDetailTitle()) {
		t.Fatal("关闭态不应渲染对话框")
	}
}

func TestSysproxyDetail_SaveSuccessAndErrorKeepOpen(t *testing.T) {
	view := app.SettingsView{
		Config: verge.Default(),
		PACURL: "http://127.0.0.1:17890/commands/pac",
	}
	d := NewSysproxyDetail(view)
	var saved app.SysproxyDetailInput
	fail := true

	tt := mygoui.NewTester(func(c *mygoui.Context) {
		SysproxyDetailDialog(c, &d, SysproxyDetailActions{
			Save: func(in app.SysproxyDetailInput) error {
				if fail {
					return errors.New("绕过项非法")
				}
				saved = in
				return nil
			},
		})
	}, 900, 640)
	tt.Frame()
	if !tt.HasText(locales.SysproxyDetailTitle()) {
		t.Fatal("未渲染对话框标题")
	}

	// 保存失败时保持打开并显示错误。
	if err := tt.Click(locales.SysproxyDetailSave()); err != nil {
		t.Fatalf("点击保存失败: %v", err)
	}
	tt.Frame()
	if !d.Open || !tt.HasText("绕过项非法") {
		t.Fatalf("失败后状态异常：open=%v err=%q", d.Open, d.Error)
	}

	// 保存成功后关闭并传递参数。
	fail = false
	d.EnablePAC = true
	if err := tt.Click(locales.SysproxyDetailSave()); err != nil {
		t.Fatalf("点击保存失败: %v", err)
	}
	tt.Frame()
	if d.Open || !saved.EnablePAC {
		t.Fatalf("成功后未关闭或参数未传出：open=%v saved=%+v", d.Open, saved)
	}
}
