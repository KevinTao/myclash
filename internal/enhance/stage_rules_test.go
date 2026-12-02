package enhance

import (
	"context"
	"strings"
	"testing"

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
