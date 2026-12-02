package rules

import (
	"path/filepath"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

func TestParseAndFormatRule(t *testing.T) {
	cases := []struct {
		raw  string
		want string
	}{
		{"DOMAIN-SUFFIX,google.com,Proxy", "DOMAIN-SUFFIX,google.com,Proxy"},
		{"DomainSuffix, example.com , DIRECT", "DOMAIN-SUFFIX,example.com,DIRECT"},
		{"IP-CIDR,192.168.0.0/16,DIRECT,no-resolve", "IP-CIDR,192.168.0.0/16,DIRECT,no-resolve"},
		{"Match,Proxy", "MATCH,Proxy"},
		{"AND,((DOMAIN,a.com),(DST-PORT,443)),Proxy", "AND,((DOMAIN,a.com),(DST-PORT,443)),Proxy"},
	}
	for _, tc := range cases {
		r, err := ParseRule(tc.raw)
		if err != nil {
			t.Fatalf("ParseRule(%q) err=%v", tc.raw, err)
		}
		if got := FormatRule(r); got != tc.want {
			t.Errorf("FormatRule(%q) = %q, want %q", tc.raw, got, tc.want)
		}
	}
}

func TestConfigMutationsAndApply(t *testing.T) {
	baseYAML := `mixed-port: 7890
rules:
  - DOMAIN-SUFFIX,old.com,DIRECT
  - DOMAIN-SUFFIX,drop.com,REJECT
  - MATCH,Proxy
`
	cfg := Default().
		Add(Rule{Type: "DOMAIN", Payload: "top.com", Proxy: "Proxy"}, PositionPrepend).
		Add(Rule{Type: "IP-CIDR", Payload: "10.0.0.0/8", Proxy: "DIRECT", NoResolve: true}, PositionAppend).
		Update("DOMAIN-SUFFIX,old.com,DIRECT", Rule{Type: "DOMAIN-SUFFIX", Payload: "new.com", Proxy: "Proxy"}).
		Delete("DOMAIN-SUFFIX,drop.com,REJECT")

	var root yaml.Node
	if err := yaml.Unmarshal([]byte(baseYAML), &root); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	ApplyConfigToDoc(root.Content[0], cfg)
	out, err := yaml.Marshal(&root)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	got, err := ExtractRulesFromYAML(out)
	if err != nil {
		t.Fatalf("extract: %v", err)
	}
	want := []string{
		"DOMAIN,top.com,Proxy",
		"DOMAIN-SUFFIX,new.com,Proxy",
		"IP-CIDR,10.0.0.0/8,DIRECT,no-resolve",
		"MATCH,Proxy",
	}
	if len(got) != len(want) {
		t.Fatalf("rules=%v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("rule[%d]=%q, want %q", i, got[i], want[i])
		}
	}
}

func TestDirectYAMLOpsPreserveComments(t *testing.T) {
	src := []byte("# keep comment\nproxy-groups:\n  - name: Proxy\n    type: select\nrules:\n  - DOMAIN,a.com,DIRECT\n  - MATCH,Proxy\n")
	added, err := AddToYAML(src, Rule{Type: "DOMAIN", Payload: "b.com", Proxy: "Proxy"}, PositionAppend)
	if err != nil {
		t.Fatalf("AddToYAML: %v", err)
	}
	if !strings.Contains(string(added), "# keep comment") {
		t.Fatalf("comment lost:\n%s", string(added))
	}
	updated, err := UpdateInYAML(added, "DOMAIN,a.com,DIRECT", Rule{Type: "DOMAIN", Payload: "a2.com", Proxy: "REJECT"})
	if err != nil {
		t.Fatalf("UpdateInYAML: %v", err)
	}
	deleted, err := DeleteFromYAML(updated, "DOMAIN,b.com,Proxy")
	if err != nil {
		t.Fatalf("DeleteFromYAML: %v", err)
	}
	got, err := ExtractRulesFromYAML(deleted)
	if err != nil {
		t.Fatalf("extract: %v", err)
	}
	if len(got) != 2 || got[0] != "DOMAIN,a2.com,REJECT" || got[1] != "MATCH,Proxy" {
		t.Fatalf("unexpected rules: %v", got)
	}
	policies := ExtractPoliciesFromYAML(src)
	if len(policies) != 1 || policies[0] != "Proxy" {
		t.Fatalf("unexpected policies: %v", policies)
	}
}

func TestStoreRoundTrip(t *testing.T) {
	dir := t.TempDir()
	path := Path(dir)
	if filepath.Base(path) != "rules_config.yaml" {
		t.Fatalf("unexpected path: %s", path)
	}
	empty, err := Load(path)
	if err != nil || !empty.Empty() {
		t.Fatalf("Load missing: cfg=%+v err=%v", empty, err)
	}
	cfg := Default().Add(Rule{Type: "DOMAIN", Payload: "x.com", Proxy: "DIRECT"}, PositionPrepend)
	if err := Save(path, cfg); err != nil {
		t.Fatalf("Save: %v", err)
	}
	loaded, err := Load(path)
	if err != nil || len(loaded.Prepend) != 1 || loaded.Prepend[0].Payload != "x.com" {
		t.Fatalf("Load roundtrip: cfg=%+v err=%v", loaded, err)
	}
}
