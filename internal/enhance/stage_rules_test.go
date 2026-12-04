package enhance

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/metacubex/mihomo/adapter/outboundgroup"
	"github.com/metacubex/mihomo/hub/executor"

	"github.com/myclash/myclash/internal/config/rules"
)

func TestPipelineRulesStage(t *testing.T) {
	body := []byte(`mixed-port: 7890
proxies: []
proxy-groups:
  - name: Proxy
    type: select
    proxies: [DIRECT]
rules:
  - DOMAIN-SUFFIX,old.example.com,DIRECT
  - DOMAIN-SUFFIX,drop.example.com,REJECT
  - MATCH,Proxy
`)
	cfg := rules.Default().
		Add(rules.Rule{Type: "DOMAIN", Payload: "first.example.com", Proxy: "Proxy"}, rules.PositionPrepend).
		Add(rules.Rule{Type: "IP-CIDR", Payload: "192.168.1.0/24", Proxy: "DIRECT", NoResolve: true}, rules.PositionAppend).
		Update("DOMAIN-SUFFIX,old.example.com,DIRECT", rules.Rule{Type: "DOMAIN-SUFFIX", Payload: "new.example.com", Proxy: "Proxy"}).
		Delete("DOMAIN-SUFFIX,drop.example.com,REJECT")

	out, err := Run(context.Background(), Input{
		ProfileName: "test",
		Body:        body,
		MixedPort:   7890,
		Rules:       cfg,
	})
	if err != nil {
		t.Fatalf("Run failed: %v", err)
	}
	got, err := rules.ExtractRulesFromYAML(out.YAML)
	if err != nil {
		t.Fatalf("ExtractRulesFromYAML: %v", err)
	}
	want := []string{
		"DOMAIN,first.example.com,Proxy",
		"DOMAIN-SUFFIX,new.example.com,Proxy",
		"IP-CIDR,192.168.1.0/24,DIRECT,no-resolve",
		"MATCH,Proxy",
	}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("rules mismatch:\ngot:  %v\nwant: %v", got, want)
	}
}

func TestPipelineRulesStageRejectsInvalidRule(t *testing.T) {
	body := []byte(`mixed-port: 7890
rules:
  - MATCH,DIRECT
`)
	cfg := rules.Default().
		Add(rules.Rule{Type: "IP-CIDR", Payload: "not-a-cidr", Proxy: "DIRECT"}, rules.PositionPrepend)

	_, err := Run(context.Background(), Input{
		ProfileName: "test",
		Body:        body,
		MixedPort:   7890,
		Rules:       cfg,
	})
	if err == nil {
		t.Fatal("expected validation error for invalid CIDR rule, got nil")
	}
}

func TestFollowCurrentRuleUsesFreshHiddenSelector(t *testing.T) {
	body := []byte(`mixed-port: 7890
proxies:
  - {name: Local-Node, type: http, server: 127.0.0.1, port: 18080}
proxy-providers:
  demo:
    type: inline
    payload:
      - {name: Provider-Node, type: http, server: 127.0.0.1, port: 18081}
proxy-groups:
  - {name: Provider-Group, type: select, use: [demo]}
rules:
  - MATCH,DIRECT
`)
	rule := rules.Rule{Type: "DOMAIN", Payload: "follow.example.com", Proxy: rules.FollowCurrentPolicy}
	in := Input{ProfileName: "test", Body: body, MixedPort: 7890, HomeDir: t.TempDir(),
		Rules: rules.Config{Prepend: []rules.Rule{rule}}}
	out, err := Run(context.Background(), in)
	if err != nil {
		t.Fatal(err)
	}
	got, err := rules.ExtractRulesFromYAML(out.YAML)
	if err != nil || len(got) != 2 || got[0] != "DOMAIN,follow.example.com,"+out.FollowSelector ||
		!rules.IsFollowSelector(out.FollowSelector) || in.Rules.Prepend[0] != rule {
		t.Fatalf("运行规则未解析独立目标或改写了持久化规则：%v，%v", got, err)
	}
	next, err := Run(context.Background(), in)
	if err != nil || out.FollowSelector == next.FollowSelector {
		t.Fatalf("重建配置时复用了旧选择器，%v", err)
	}
	if err := WithValidateLock(func() error {
		cfg, err := executor.ParseWithBytes(out.YAML)
		if err != nil {
			return err
		}
		proxy := cfg.Proxies[out.FollowSelector]
		selector, ok := proxy.Adapter().(*outboundgroup.Selector)
		if !ok || selector.Now() != "REJECT" || !selector.Hidden() {
			t.Fatalf("等待绑定状态应使用隐藏的 REJECT 选择器：%v", proxy)
		}
		if err := cfg.Providers["demo"].Initial(); err != nil {
			return err
		}
		if err := selector.Set("Provider-Node"); err != nil {
			return fmt.Errorf("选中 provider 节点：%w", err)
		}
		if selector.Now() != "Provider-Node" || cfg.Rules[0].Adapter() != selector.Name() {
			t.Fatal("分流规则没有使用绑定后的 provider 节点")
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}
