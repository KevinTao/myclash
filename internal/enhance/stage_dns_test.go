package enhance_test

import (
	"context"
	"strings"
	"testing"

	"github.com/myclash/myclash/internal/enhance"
)

const minimalValidBody = `
proxies:
  - name: node-a
    type: socks5
    server: 127.0.0.1
    port: 1080
proxy-groups:
  - name: Proxy
    type: select
    proxies:
      - node-a
rules:
  - MATCH,Proxy
`

func TestStageDNS_ToggleOnAndOff(t *testing.T) {
	// 关闭时不写入 dns 覆写。
	outOff, err := enhance.Run(context.Background(), enhance.Input{
		Body:       []byte(minimalValidBody),
		MixedPort:  7897,
		DNSEnabled: false,
		DNS: enhance.DNSSettings{
			EnhancedMode: "fake-ip",
			Nameserver:   []string{"223.5.5.5"},
		},
	})
	if err != nil {
		t.Fatalf("关闭 DNS 覆写失败: %v", err)
	}
	if strings.Contains(string(outOff.YAML), "223.5.5.5") {
		t.Fatalf("关闭时不应注入 DNS 覆写：\n%s", outOff.YAML)
	}

	// 开启时写入 dns 与 hosts（使用纯 IP 避免单测内触发外部 DoH 域名解析）。
	outOn, err := enhance.Run(context.Background(), enhance.Input{
		Body:       []byte(minimalValidBody),
		MixedPort:  7897,
		DNSEnabled: true,
		DNS: enhance.DNSSettings{
			Listen:       "127.0.0.1:1053",
			EnhancedMode: "fake-ip",
			FakeIPRange:  "198.18.0.1/16",
			Nameserver:   []string{"223.5.5.5"},
			Fallback:     []string{"1.1.1.1"},
			Hosts:        map[string]string{"my.local": "127.0.0.1"},
			FallbackFilter: enhance.DNSFallbackFilter{
				GeoIP:  false,
				IPCIDR: []string{"240.0.0.0/4"},
			},
		},
	})
	if err != nil {
		t.Fatalf("开启 DNS 覆写失败: %v", err)
	}
	text := string(outOn.YAML)
	for _, want := range []string{"223.5.5.5", "fake-ip", "198.18.0.1/16", "my.local"} {
		if !strings.Contains(text, want) {
			t.Fatalf("输出缺少 %q：\n%s", want, text)
		}
	}
}

func TestCoreSettings_ExternalControllerPortsTunnelsAndBuiltinEnhanced(t *testing.T) {
	t.Parallel()

	allowLAN := true
	ipv6 := true
	unified := true
	disabled := false

	out, err := enhance.Run(context.Background(), enhance.Input{
		Body:      []byte(minimalValidBody),
		MixedPort: 7899,
		Core: enhance.CoreSettings{
			AllowLAN:                 &allowLAN,
			BindAddress:              "*",
			IPv6:                     &ipv6,
			UnifiedDelay:             &unified,
			LogLevel:                 "warning",
			SocksPort:                7898,
			EnableExternalController: true,
			ExternalController:       "127.0.0.1:9097",
			ExternalSecret:           "top-secret",
			ExternalCORS: enhance.CORSConfig{
				AllowOrigins:        []string{"https://yacd.metacubex.one"},
				AllowPrivateNetwork: true,
			},
			Tunnels: []enhance.TunnelRule{{
				Network: "tcp/udp", Address: "127.0.0.1:6553", Target: "1.1.1.1:53", Proxy: "Proxy",
			}},
			BuiltinEnhanced: &disabled,
		},
	})
	if err != nil {
		t.Fatalf("管道执行失败: %v", err)
	}
	text := string(out.YAML)
	for _, want := range []string{
		"allow-lan: true",
		"ipv6: true",
		"unified-delay: true",
		"log-level: warning",
		"socks-port: 7898",
		"external-controller: 127.0.0.1:9097",
		"secret: top-secret",
		"allow-private-network: true",
		"127.0.0.1:6553",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("输出缺少 %q：\n%s", want, text)
		}
	}
}

func TestCoreSettings_ExternalControllerDisabledOmitsListener(t *testing.T) {
	t.Parallel()

	out, err := enhance.Run(context.Background(), enhance.Input{
		Body:      []byte("external-controller: 0.0.0.0:9090\n" + minimalValidBody),
		MixedPort: 7897,
		Core: enhance.CoreSettings{
			EnableExternalController: false,
			ExternalController:       "127.0.0.1:9097",
		},
	})
	if err != nil {
		t.Fatalf("管道执行失败: %v", err)
	}
	if strings.Contains(string(out.YAML), "external-controller:") {
		t.Fatalf("关闭外部控制器时不应输出 external-controller：\n%s", out.YAML)
	}
}
