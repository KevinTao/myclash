package dialog

import (
	"errors"
	"testing"

	mygoui "github.com/egoist/mygo/ui"

	"github.com/myclash/myclash/internal/app"
	"github.com/myclash/myclash/internal/config/dns"
	"github.com/myclash/myclash/internal/config/verge"
	"github.com/myclash/myclash/locales"
)

func TestPortsDialog_ValidatesAndSaves(t *testing.T) {
	d := NewPorts(verge.Default())
	d.Mixed = "bad"
	var saved app.PortsInput
	tt := mygoui.NewTester(func(c *mygoui.Context) {
		PortsDialog(c, &d, PortsActions{
			Save: func(in app.PortsInput) error {
				saved = in
				return nil
			},
		})
	}, 900, 640)
	tt.Frame()
	if err := tt.Click(locales.ClashPortsSave()); err != nil {
		t.Fatalf("点击保存: %v", err)
	}
	tt.Frame()
	if !d.Open || d.Error == "" {
		t.Fatal("非法端口应阻止关闭并显示错误")
	}

	d.Mixed = "7899"
	d.Socks = "7898"
	if err := tt.Click(locales.ClashPortsSave()); err != nil {
		t.Fatalf("点击保存: %v", err)
	}
	tt.Frame()
	if d.Open || saved.MixedPort != 7899 || saved.SocksPort != 7898 {
		t.Fatalf("合法端口未保存：open=%v saved=%+v", d.Open, saved)
	}
}

func TestControllerAndWebUIDialogs(t *testing.T) {
	cd := NewController(verge.Default())
	cd.Enable = true
	var gotCtrl app.ControllerInput
	tt := mygoui.NewTester(func(c *mygoui.Context) {
		ControllerDialog(c, &cd, ControllerActions{
			Save: func(in app.ControllerInput) error {
				gotCtrl = in
				return nil
			},
		})
	}, 900, 640)
	tt.Frame()
	if err := tt.Click(locales.ClashControllerGenSecret()); err != nil {
		t.Fatalf("点击生成密钥: %v", err)
	}
	tt.Frame()
	if len(cd.Secret) != 32 {
		t.Fatalf("生成密钥长度 = %d, want 32", len(cd.Secret))
	}
	if err := tt.Click(locales.ClashControllerSave()); err != nil {
		t.Fatalf("点击保存控制器: %v", err)
	}
	tt.Frame()
	if cd.Open || !gotCtrl.Enable || len(gotCtrl.Secret) != 32 {
		t.Fatalf("控制器未保存：open=%v got=%+v", cd.Open, gotCtrl)
	}

	wd := NewWebUI(verge.DefaultWebUIList())
	var opened string
	tt2 := mygoui.NewTester(func(c *mygoui.Context) {
		WebUIDialog(c, &wd, WebUIActions{
			Open: func(u string) error {
				opened = u
				return nil
			},
			Save: func([]string) error { return nil },
		})
	}, 900, 640)
	tt2.Frame()
	if err := tt2.Click(locales.ClashWebUIOpen()); err != nil {
		t.Fatalf("点击打开 WebUI: %v", err)
	}
	if opened == "" {
		t.Fatal("未触发 WebUI 打开回调")
	}
}

func TestTunnelsInterfacesAndDNSDialogs(t *testing.T) {
	td := NewTunnels(nil)
	td.Text = "bad-line"
	tt := mygoui.NewTester(func(c *mygoui.Context) {
		TunnelsDialog(c, &td, TunnelsActions{Save: func([]verge.TunnelRule) error { return nil }})
	}, 900, 640)
	tt.Frame()
	if err := tt.Click(locales.ClashTunnelsSave()); err != nil {
		t.Fatalf("点击保存隧道: %v", err)
	}
	tt.Frame()
	if !td.Open || td.Error == "" {
		t.Fatal("非法隧道行应保持打开")
	}

	id := Interfaces{
		Open:  true,
		Items: []app.NetworkInterfaceInfo{{Name: "en0", MAC: "aa:bb", IPv4: []string{"192.168.1.2"}}},
	}
	tt2 := mygoui.NewTester(func(c *mygoui.Context) {
		InterfacesDialog(c, &id, InterfacesActions{
			Refresh: func() ([]app.NetworkInterfaceInfo, error) { return nil, errors.New("boom") },
		})
	}, 900, 640)
	tt2.Frame()
	if !tt2.HasText("en0") || !tt2.HasText("192.168.1.2") {
		t.Fatal("网卡信息未渲染")
	}

	dd := NewDNSOverride(dns.Default())
	dd.Enable = true
	var gotDNS dns.Config
	tt3 := mygoui.NewTester(func(c *mygoui.Context) {
		DNSOverrideDialog(c, &dd, DNSOverrideActions{
			Save: func(cfg dns.Config) error {
				gotDNS = cfg
				return nil
			},
		})
	}, 900, 640)
	tt3.Frame()
	if err := tt3.Click(locales.ClashDNSSave()); err != nil {
		t.Fatalf("点击保存 DNS: %v", err)
	}
	tt3.Frame()
	if dd.Open || !gotDNS.Enable {
		t.Fatalf("DNS 覆写未保存：open=%v enable=%v", dd.Open, gotDNS.Enable)
	}
}
