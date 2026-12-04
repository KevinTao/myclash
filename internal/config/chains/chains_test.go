package chains

import (
	"path/filepath"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

const sampleProfileYAML = `
proxies:
  - name: HK-01
    type: ss
    server: hk.example.com
    port: 443
    cipher: aes-128-gcm
    password: secret
  - name: SG-01
    type: socks5
    server: sg.example.com
    port: 1080
  - name: JP-Exit
    type: socks5
    server: jp.example.com
    port: 1080
proxy-groups:
  - name: PROXY
    type: select
    proxies:
      - HK-01
      - SG-01
      - JP-Exit
  - name: AutoHK
    type: url-test
    proxies:
      - HK-01
    url: http://www.gstatic.com/generate_204
    interval: 300
rules:
  - MATCH,PROXY
`

func TestValidateChain(t *testing.T) {
	valid := Chain{Name: "JP-Chain", Enabled: true, Hops: []string{"HK-01", "JP-Exit"}, Groups: []string{"PROXY"}}
	if err := ValidateChain(valid); err != nil {
		t.Fatalf("expected valid chain, got %v", err)
	}
	if err := ValidateChain(Chain{Name: "", Hops: []string{"HK-01", "JP-Exit"}}); err == nil {
		t.Fatal("expected error for empty name")
	}
	if err := ValidateChain(Chain{Name: "Single", Hops: []string{"HK-01"}}); err == nil {
		t.Fatal("expected error for <2 hops")
	}
	if err := ValidateChain(Chain{Name: "Dup", Hops: []string{"HK-01", "HK-01"}}); err == nil {
		t.Fatal("expected error for duplicate hops")
	}
	if err := ValidateChain(Chain{Name: "Loop", Hops: []string{"PROXY", "JP-Exit"}, Groups: []string{"PROXY"}}); err == nil {
		t.Fatal("expected error for entry group also in target groups")
	}
}

func TestValidateChainForYAML(t *testing.T) {
	body := []byte(sampleProfileYAML)
	// Valid 3-hop chain starting from a proxy group.
	ch := Chain{Name: "Multi-Hop", Enabled: true, Hops: []string{"AutoHK", "SG-01", "JP-Exit"}, Groups: []string{"PROXY"}}
	if err := ValidateChainForYAML(body, ch, nil); err != nil {
		t.Fatalf("expected valid 3-hop chain, got %v", err)
	}
	// Reject group in non-entry position.
	badGroup := Chain{Name: "Bad-Group", Enabled: true, Hops: []string{"HK-01", "AutoHK"}}
	if err := ValidateChainForYAML(body, badGroup, nil); err == nil || !strings.Contains(err.Error(), "策略组") {
		t.Fatalf("expected group-in-middle error, got %v", err)
	}
	// Reject name collision with existing proxy.
	dupName := Chain{Name: "HK-01", Enabled: true, Hops: []string{"SG-01", "JP-Exit"}}
	if err := ValidateChainForYAML(body, dupName, nil); err == nil {
		t.Fatal("expected collision error")
	}
}

func TestApplyConfigToDocThreeHops(t *testing.T) {
	doc, err := parseMappingDoc([]byte(sampleProfileYAML))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	cfg := Config{
		Chains: []Chain{
			{
				Name:    "JP-Residential",
				Enabled: true,
				Hops:    []string{"AutoHK", "SG-01", "JP-Exit"},
				Groups:  []string{"PROXY"},
			},
			{
				Name:    "Disabled-Chain",
				Enabled: false,
				Hops:    []string{"HK-01", "JP-Exit"},
				Groups:  []string{"PROXY"},
			},
			{
				Name:    "Missing-Hop-Chain",
				Enabled: true,
				Hops:    []string{"HK-01", "NOT-EXIST"},
				Groups:  []string{"PROXY"},
			},
		},
	}
	if err := ApplyConfigToDoc(doc, cfg, ""); err != nil {
		t.Fatal(err)
	}

	proxies := indexNamedMappings(mappingValue(doc, "proxies"))
	if _, ok := proxies["Disabled-Chain"]; ok {
		t.Fatal("disabled chain should not be injected")
	}
	if _, ok := proxies["Missing-Hop-Chain"]; ok {
		t.Fatal("chain with missing hop should be skipped")
	}
	exitNode := proxies["JP-Residential"]
	if exitNode == nil {
		t.Fatal("expected JP-Residential exit node")
	}
	midName := scalarField(exitNode, "dialer-proxy")
	if !strings.HasPrefix(midName, "SG-01 [JP-Residential #1]") {
		t.Fatalf("unexpected intermediate dialer-proxy %q", midName)
	}
	midNode := proxies[midName]
	if midNode == nil {
		t.Fatalf("missing intermediate node %q", midName)
	}
	if got := scalarField(midNode, "dialer-proxy"); got != "AutoHK" {
		t.Fatalf("intermediate dialer-proxy = %q, want AutoHK", got)
	}
	// Original SG-01 must remain untouched.
	if got := scalarField(proxies["SG-01"], "dialer-proxy"); got != "" {
		t.Fatalf("original SG-01 should not be mutated, got dialer-proxy=%q", got)
	}

	// Keep the existing default member when adding a chain to the group.
	groups := indexNamedMappings(mappingValue(doc, "proxy-groups"))
	proxyGroupSeq := mappingValue(groups["PROXY"], "proxies")
	if proxyGroupSeq == nil || len(proxyGroupSeq.Content) != 4 || proxyGroupSeq.Content[0].Value != "HK-01" ||
		proxyGroupSeq.Content[3].Value != "JP-Residential" {
		t.Fatalf("expected original members followed by JP-Residential, got %+v", proxyGroupSeq)
	}

	// Ensure marshaled YAML is valid.
	if _, err := yaml.Marshal(doc); err != nil {
		t.Fatalf("marshal: %v", err)
	}
}

func TestChainRejectsIndirectGroupLoop(t *testing.T) {
	body := strings.Replace(sampleProfileYAML, "type: url-test\n    proxies:\n      - HK-01", "type: url-test\n    proxies:\n      - PROXY", 1)
	doc, err := parseMappingDoc([]byte(body))
	if err != nil {
		t.Fatal(err)
	}
	cfg := Config{Chains: []Chain{{Name: "Loop", Enabled: true, Hops: []string{"AutoHK", "JP-Exit"}, Groups: []string{"PROXY"}}}}
	if err := ApplyConfigToDoc(doc, cfg, "Loop"); err == nil || !strings.Contains(err.Error(), "循环") {
		t.Fatalf("expected indirect loop diagnostic, got %v", err)
	}
	if err := ApplyConfigToDoc(doc, cfg, ""); err != nil || indexNamedMappings(mappingValue(doc, "proxies"))["Loop"] != nil {
		t.Fatalf("subscription reload should skip the cyclic chain, err=%v", err)
	}
}

func TestStoreSaveAndLoad(t *testing.T) {
	p := Path(t.TempDir())
	if filepath.Base(p) != "chains_config.yaml" {
		t.Fatalf("unexpected filename: %s", p)
	}
	empty, err := Load(p)
	if err != nil || !empty.Empty() {
		t.Fatalf("Load missing file: cfg=%+v err=%v", empty, err)
	}
	cfg := Config{
		Chains: []Chain{
			{Name: "C1", Enabled: true, Hops: []string{"HK-01", "JP-Exit"}, Groups: []string{"PROXY"}},
		},
	}
	if err := Save(p, cfg); err != nil {
		t.Fatalf("Save: %v", err)
	}
	got, err := Load(p)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if len(got.Chains) != 1 || got.Chains[0].Name != "C1" || len(got.Chains[0].Hops) != 2 {
		t.Fatalf("unexpected loaded config: %+v", got)
	}
}

func TestApplyConfigToDoc_ProviderGroupKeepsProviderAndAddsChain(t *testing.T) {
	doc, err := parseMappingDoc([]byte(sampleProfileYAML))
	if err != nil {
		t.Fatal(err)
	}
	group := indexNamedMappings(mappingValue(doc, "proxy-groups"))["PROXY"]
	group.Content[mappingIndex(group, "proxies")].Value = "use"
	use := mappingValue(group, "use")
	use.Content = []*yaml.Node{{Kind: yaml.ScalarNode, Value: "subscription"}}
	if err := ApplyConfigToDoc(doc, Config{Chains: []Chain{{
		Name: "chain", Enabled: true, Hops: []string{"HK-01", "JP-Exit"}, Groups: []string{"PROXY"},
	}}}, "chain"); err != nil {
		t.Fatal(err)
	}
	proxies := mappingValue(group, "proxies")
	if proxies == nil || len(proxies.Content) != 1 || proxies.Content[0].Value != "chain" {
		t.Fatal("仅通过 use 引用提供者的组应包含指定的链式节点")
	}
	if got := mappingValue(group, "use"); len(got.Content) != 1 || got.Content[0].Value != "subscription" {
		t.Fatal("策略组原有的提供者应保留")
	}
}
