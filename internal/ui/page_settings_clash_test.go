package ui

import (
	"testing"

	mygoui "github.com/egoist/mygo/ui"

	"github.com/myclash/myclash/internal/app"
	"github.com/myclash/myclash/locales"
)

func TestSettingsPage_ClashGroupRendersAndOpensDialogs(t *testing.T) {
	snap := app.DefaultSnapshot()
	snap.Settings.ActiveGroup = settingsGroupClash
	a := app.NewWithState(snap)
	sh := New(a)
	sh.Navigate("/settings")

	tt := mygoui.NewTester(sh.View, 1180, 760)
	tt.Frame()

	for _, want := range []string{
		locales.ClashAllowLAN(),
		locales.ClashPortsButton(),
		locales.ClashControllerButton(),
		locales.ClashWebUIButton(),
		locales.ClashTunnelsButton(),
		locales.ClashInterfacesButton(),
		locales.ClashDNSButton(),
		locales.ClashGeoUpdate(),
	} {
		if !tt.HasText(want) {
			t.Fatalf("Clash 内核分组缺少控件：%q", want)
		}
	}

	// 点击端口配置入口打开端口弹窗。
	if err := tt.Click(locales.ClashPortsButton()); err != nil {
		t.Fatalf("点击端口配置失败: %v", err)
	}
	tt.Frame()
	if !sh.clashDlgs.ports.Open || !tt.HasText(locales.ClashPortsTitle()) {
		t.Fatal("未打开端口配置对话框")
	}
}
