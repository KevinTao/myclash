package app

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/myclash/myclash/internal/config/dns"
	"github.com/myclash/myclash/internal/config/verge"
)

// fakeGeoClient 扩展假内核客户端以测试 UpdateGeo。
type fakeGeoClient struct {
	kernelClient
	geoErr   error
	geoCalls int
}

func (f *fakeGeoClient) UpdateGeo(context.Context) error {
	f.geoCalls++
	return f.geoErr
}

func TestSavePorts_ConflictSuggestsFreePortAndSavesValid(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	a := newTestApp()
	a.SetDataDir(dir)
	a.pickPort = func(preferred int) (int, error) {
		if preferred == 8000 {
			return 8001, nil
		}
		return preferred, nil
	}

	// 冲突端口应被拦截并携带建议端口。
	err := a.SavePorts(PortsInput{MixedPort: 8000})
	var conflict *PortConflictError
	if !errors.As(err, &conflict) || conflict.Port != 8000 || conflict.Suggested != 8001 {
		t.Fatalf("期望端口冲突错误，实际 = %v", err)
	}

	// 重复端口应被拦截。
	if err := a.SavePorts(PortsInput{MixedPort: 7899, SocksPort: 7899}); err == nil {
		t.Fatal("重复端口应校验失败")
	}

	// 合法端口保存成功并同步 PAC。
	if err := a.SavePorts(PortsInput{
		MixedPort: 7899, SocksPort: 7898, HTTPPort: 7896, RandomPort: true,
	}); err != nil {
		t.Fatalf("SavePorts: %v", err)
	}
	a.flush()
	if got := a.Snapshot().Settings; got.Config.MixedPort != 7899 || got.EffectivePort != 7899 {
		t.Fatalf("端口未同步：%+v", got)
	}
}

func TestSaveExternalController_AutoSecretAndWebUI(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	a := newTestApp()
	a.SetDataDir(dir)
	var openedURL string
	a.openExternal = func(u string) error {
		openedURL = u
		return nil
	}

	// 外部控制器关闭时不能打开 Web UI。
	if err := a.OpenWebUI("https://yacd.metacubex.one/?hostname=%host&port=%port&secret=%secret"); err == nil {
		t.Fatal("未开启外部控制器时打开 Web UI 应报错")
	}

	// 首次开启且未填 secret 时自动生成 32 字符随机值。
	if err := a.SaveExternalController(ControllerInput{
		Enable:              true,
		Addr:                "127.0.0.1:9097",
		AllowOrigins:        []string{"https://yacd.metacubex.one"},
		AllowPrivateNetwork: true,
	}); err != nil {
		t.Fatalf("SaveExternalController: %v", err)
	}
	a.flush()
	secret := a.Snapshot().Settings.Config.ExternalSecret
	if len(secret) != 32 {
		t.Fatalf("自动生成密钥长度 = %d, want 32", len(secret))
	}

	// Web UI 占位符正确替换并打开。
	if err := a.OpenWebUI("https://yacd.metacubex.one/?hostname=%host&port=%port&secret=%secret"); err != nil {
		t.Fatalf("OpenWebUI: %v", err)
	}
	if !strings.Contains(openedURL, "hostname=127.0.0.1") ||
		!strings.Contains(openedURL, "port=9097") ||
		!strings.Contains(openedURL, "secret="+secret) {
		t.Fatalf("Web UI 渲染异常：%q", openedURL)
	}
}

func TestClashSettings_BasicTunnelsGeoInterfacesAndDNS(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	a := newTestApp()
	a.SetDataDir(dir)

	if err := a.UpdateClashBasic(true, "*", true, false, "warning"); err != nil {
		t.Fatalf("UpdateClashBasic: %v", err)
	}
	if err := a.SaveTunnels([]verge.TunnelRule{{
		Network: "tcp/udp", Address: "127.0.0.1:6553", Target: "1.1.1.1:53", Proxy: "DIRECT",
	}}); err != nil {
		t.Fatalf("SaveTunnels: %v", err)
	}
	if err := a.SaveTunnels([]verge.TunnelRule{{Address: "bad", Target: "1.1.1.1:53"}}); err == nil {
		t.Fatal("非法隧道地址应校验失败")
	}

	geoCli := &fakeGeoClient{}
	a.kernelClient = geoCli
	if err := a.UpdateGeoData(context.Background()); err != nil {
		t.Fatalf("UpdateGeoData: %v", err)
	}
	if geoCli.geoCalls != 1 {
		t.Fatalf("geoCalls = %d, want 1", geoCli.geoCalls)
	}

	ifaces, err := a.ListNetworkInterfaces()
	if err != nil || len(ifaces) == 0 {
		t.Fatalf("ListNetworkInterfaces 异常：len=%d err=%v", len(ifaces), err)
	}

	dnsCfg := dns.Default()
	dnsCfg.Enable = true
	dnsCfg.Nameserver = []string{"223.5.5.5"}
	if err := a.SaveDNSOverride(dnsCfg); err != nil {
		t.Fatalf("SaveDNSOverride: %v", err)
	}
	a.flush()
	if !a.Snapshot().Settings.DNSEnabled {
		t.Fatal("DNS 启用态未同步到快照")
	}
	loadedDNS, err := a.LoadDNSOverride()
	if err != nil || !loadedDNS.Enable {
		t.Fatalf("LoadDNSOverride 异常：%+v err=%v", loadedDNS, err)
	}
}
