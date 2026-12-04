package app

import (
	"os"
	"strings"
	"testing"

	"github.com/myclash/myclash/internal/config/profiles"
	"github.com/myclash/myclash/internal/config/rules"
	"github.com/myclash/myclash/internal/errs"
)

func newRulesEditTestApp(t *testing.T) (*App, string, profiles.Item) {
	t.Helper()
	a, dir, _, _, item := newOverridesTestApp(t)
	body := []byte(`mixed-port: 7890
proxies: []
proxy-groups:
  - name: Proxy
    type: select
    proxies: [DIRECT]
rules:
  - DOMAIN-SUFFIX,example.com,DIRECT
  - MATCH,Proxy
`)
	if err := profiles.WriteItemBody(dir, item, body); err != nil {
		t.Fatalf("WriteItemBody: %v", err)
	}
	return a, dir, item
}

func TestRulesEdit_CustomLayerCRUD(t *testing.T) {
	a, dir, item := newRulesEditTestApp(t)

	err := a.AddRule(RuleEditInput{
		Target:   RuleSaveTargetCustom,
		Rule:     rules.Rule{Type: "DOMAIN", Payload: "added.example.com", Proxy: "Proxy"},
		Position: rules.PositionPrepend,
	})
	if err != nil {
		t.Fatalf("AddRule(custom): %v", err)
	}
	rawRuntime, err := os.ReadFile(RuntimeConfigPath(dir))
	if err != nil {
		t.Fatalf("ReadFile runtime: %v", err)
	}
	if !strings.Contains(string(rawRuntime), "DOMAIN,added.example.com,Proxy") {
		t.Fatalf("runtime config missing added rule:\n%s", string(rawRuntime))
	}

	err = a.UpdateRule(RuleEditInput{
		Target: RuleSaveTargetCustom,
		OldRaw: "DOMAIN-SUFFIX,example.com,DIRECT",
		Rule:   rules.Rule{Type: "DOMAIN-SUFFIX", Payload: "updated.example.com", Proxy: "REJECT"},
	})
	if err != nil {
		t.Fatalf("UpdateRule(custom): %v", err)
	}

	err = a.DeleteRule(RuleDeleteInput{
		Target: RuleSaveTargetCustom,
		Raw:    "DOMAIN,added.example.com,Proxy",
	})
	if err != nil {
		t.Fatalf("DeleteRule(custom): %v", err)
	}

	view, err := a.LoadProfileRules(item.UID)
	if err != nil {
		t.Fatalf("LoadProfileRules: %v", err)
	}
	if len(view.Rules) != 2 || view.Rules[0].Payload != "updated.example.com" || !view.Rules[0].Custom {
		t.Fatalf("unexpected view.Rules: %+v", view.Rules)
	}
}

func TestRulesEdit_ChangingPolicyPreservesDomainRegex(t *testing.T) {
	a, dir, item := newRulesEditTestApp(t)
	const expression = `^(?-i:api)[0-9]{1,3}\.example\.com$`
	original := rules.Rule{Type: "DOMAIN-REGEX", Payload: expression, Proxy: "DIRECT"}
	in := RuleEditInput{Target: RuleSaveTargetCustom, Rule: original, Position: rules.PositionPrepend}
	if err := a.AddRule(in); err != nil {
		t.Fatal(err)
	}
	view, err := a.LoadProfileRules(item.UID)
	if err != nil {
		t.Fatal(err)
	}
	row := view.Rules[0]
	if row.Payload != expression || row.Proxy != original.Proxy || !row.Custom {
		t.Fatalf("读取自定义规则时原表达式发生变化：%+v", row)
	}
	in.OldRaw = row.Raw
	in.Rule.Proxy = "REJECT"
	if err := a.UpdateRule(in); err != nil {
		t.Fatal(err)
	}
	body, err := os.ReadFile(RuntimeConfigPath(dir))
	if err != nil {
		t.Fatal(err)
	}
	got, err := rules.ExtractRulesFromYAML(body)
	if err != nil || len(got) != 3 || got[0] != rules.FormatRule(in.Rule) {
		t.Fatalf("运行时规则未保留原表达式与位置：%v，%v", got, err)
	}
}

func TestRulesEdit_ProfileYAMLCrud(t *testing.T) {
	a, dir, item := newRulesEditTestApp(t)

	err := a.AddRule(RuleEditInput{
		ProfileUID: item.UID,
		Target:     RuleSaveTargetProfile,
		Rule:       rules.Rule{Type: "DOMAIN-KEYWORD", Payload: "openai", Proxy: "Proxy"},
		Position:   rules.PositionAppend,
	})
	if err != nil {
		t.Fatalf("AddRule(profile): %v", err)
	}

	body, err := profiles.ReadItemBody(dir, item)
	if err != nil {
		t.Fatalf("ReadItemBody: %v", err)
	}
	got, err := rules.ExtractRulesFromYAML(body)
	if err != nil {
		t.Fatalf("ExtractRulesFromYAML: %v", err)
	}
	want := "DOMAIN-SUFFIX,example.com,DIRECT|DOMAIN-KEYWORD,openai,Proxy|MATCH,Proxy"
	if strings.Join(got, "|") != want {
		t.Fatalf("profile rules = %v, want %s", got, want)
	}

	err = a.UpdateRule(RuleEditInput{
		ProfileUID: item.UID,
		Target:     RuleSaveTargetProfile,
		OldRaw:     "DOMAIN-KEYWORD,openai,Proxy",
		Rule:       rules.Rule{Type: "DOMAIN-KEYWORD", Payload: "claude", Proxy: "DIRECT"},
	})
	if err != nil {
		t.Fatalf("UpdateRule(profile): %v", err)
	}

	err = a.DeleteRule(RuleDeleteInput{
		ProfileUID: item.UID,
		Target:     RuleSaveTargetProfile,
		Raw:        "DOMAIN-KEYWORD,claude,DIRECT",
	})
	if err != nil {
		t.Fatalf("DeleteRule(profile): %v", err)
	}

	bodyAfter, err := profiles.ReadItemBody(dir, item)
	if err != nil {
		t.Fatalf("ReadItemBody after delete: %v", err)
	}
	gotAfter, _ := rules.ExtractRulesFromYAML(bodyAfter)
	if len(gotAfter) != 2 {
		t.Fatalf("expected 2 rules after delete, got %v", gotAfter)
	}
}

func TestRulesEdit_InvalidRuleRejectedWithoutPersisting(t *testing.T) {
	a, dir, _ := newRulesEditTestApp(t)

	err := a.AddRule(RuleEditInput{
		Target:   RuleSaveTargetCustom,
		Rule:     rules.Rule{Type: "IP-CIDR", Payload: "bad-cidr", Proxy: "DIRECT"},
		Position: rules.PositionPrepend,
	})
	if err == nil {
		t.Fatal("expected error for invalid CIDR rule, got nil")
	}
	cfg, loadErr := rules.Load(rules.Path(dir))
	if loadErr != nil || !cfg.Empty() {
		t.Fatalf("invalid rule should not persist: cfg=%+v err=%v", cfg, loadErr)
	}
}

func TestRulesEdit_RemoteBodyFollowsEditorLock(t *testing.T) {
	a, dir, eng := newEditorTestApp(t)
	item := seedItem(t, dir, profiles.Item{UID: "remote", Type: profiles.SourceRemote,
		URL: "https://example.com/sub.yaml"}, overrideTestBody)
	input := RuleEditInput{ProfileUID: item.UID, Target: RuleSaveTargetProfile,
		Rule: rules.Rule{Type: "DOMAIN", Payload: "local.example", Proxy: "DIRECT"}}
	if err := a.AddRule(input); errs.KindOf(err) != errs.KindConflict {
		t.Fatalf("只读订阅应拒绝写正文，得到 %v", err)
	}
	body, err := profiles.ReadItemBody(dir, item)
	if err != nil || string(body) != overrideTestBody || eng.started() != 0 {
		t.Fatalf("被拒绝的修改影响了正文或内核，err=%v", err)
	}
	if err := a.SetProfileEditable(item.UID, true); err != nil {
		t.Fatal(err)
	}
	if err := a.AddRule(input); err != nil {
		t.Fatal(err)
	}
	saved, _ := loadTestIndex(t, dir).Find(item.UID)
	if saved.Editable || saved.Extra["local_modified"] != "1" {
		t.Fatalf("保存后应恢复订阅更新并标记本地修改：%+v", saved)
	}
}

func TestRulesEdit_DeletedTargetKeepsOverlay(t *testing.T) {
	a, dir, _ := newRulesEditTestApp(t)
	input := RuleEditInput{ProfileUID: "removed", Target: RuleSaveTargetCustom,
		Rule: rules.Rule{Type: "DOMAIN", Payload: "gone.example", Proxy: "DIRECT"}}
	if err := a.AddRule(input); err == nil {
		t.Fatal("已删除配置的表单不应能修改全局规则")
	}
	cfg, err := rules.Load(rules.Path(dir))
	if err != nil || !cfg.Empty() {
		t.Fatalf("规则层已改变：%+v, err=%v", cfg, err)
	}
}
