package enhance

import (
	"context"
	"strings"
	"testing"

	"github.com/myclash/myclash/internal/config/chains"
)

func TestStageChainsPassesMihomoValidate(t *testing.T) {
	body := []byte(`
proxies:
  - name: HK-01
    type: socks5
    server: 127.0.0.1
    port: 1081
  - name: SG-01
    type: socks5
    server: 127.0.0.1
    port: 1082
  - name: JP-Exit
    type: socks5
    server: 127.0.0.1
    port: 1083
proxy-groups:
  - name: PROXY
    type: select
    proxies:
      - HK-01
      - SG-01
      - JP-Exit
rules:
  - MATCH,PROXY
`)
	out, err := Run(context.Background(), Input{
		ProfileName: "test",
		Body:        body,
		MixedPort:   7890,
		Chains: chains.Config{
			Chains: []chains.Chain{
				{
					Name:    "HK-SG-JP",
					Enabled: true,
					Hops:    []string{"HK-01", "SG-01", "JP-Exit"},
					Groups:  []string{"PROXY"},
				},
			},
		},
	})
	if err != nil {
		t.Fatalf("pipeline with 3-hop chain failed: %v", err)
	}
	yamlText := string(out.YAML)
	if !strings.Contains(yamlText, "name: HK-SG-JP") {
		t.Fatalf("expected injected chain node in output YAML:\n%s", yamlText)
	}
	if !strings.Contains(yamlText, "dialer-proxy: HK-01") {
		t.Fatalf("expected dialer-proxy: HK-01 in output YAML:\n%s", yamlText)
	}
	if !strings.Contains(yamlText, "SG-01 [HK-SG-JP #1]") {
		t.Fatalf("expected chained intermediate dialer-proxy in output YAML:\n%s", yamlText)
	}
}
