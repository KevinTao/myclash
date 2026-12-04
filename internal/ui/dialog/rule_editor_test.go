package dialog

import (
	"testing"

	mygoui "github.com/egoist/mygo/ui"

	"github.com/myclash/myclash/internal/app"
	"github.com/myclash/myclash/internal/config/rules"
	"github.com/myclash/myclash/internal/ui/theme"
	"github.com/myclash/myclash/locales"
)

func TestRuleEditor_PrefixLivePreviewAndSave(t *testing.T) {
	editor := NewRuleEditorAdd("profile", []string{"PROXY"})
	tt, saved := ruleEditorTester(&editor)
	clickRuleEditor(t, tt, locales.RulesEditorMatchPrefix())
	enterRuleEditor(t, tt, locales.RulesEditorPrefixValue(), "api")
	enterRuleEditor(t, tt, locales.RulesEditorParentDomain(), "example.com")
	enterRuleEditor(t, tt, locales.RulesEditorTestDomain(), "https://api-v2.example.com/a")
	if !tt.HasText(locales.RulesEditorPreviewHit("api-v2.example.com", "PROXY")) {
		t.Fatalf("带限定域名的前缀应命中：%+v，测试 %q，文本 %q", editor.ruleMatchDraft, editor.testInput, tt.Texts())
	}
	enterRuleEditor(t, tt, locales.RulesEditorTestDomain(), "api-v2.other.net")
	if !tt.HasText(locales.RulesEditorPreviewMiss("api-v2.other.net")) {
		t.Fatalf("限定域名以外应未命中：%q", tt.Texts())
	}
	clickRuleEditor(t, tt, locales.RulesEditorSave())
	if editor.Open || saved.ProfileUID != "profile" || saved.Target != app.RuleSaveTargetCustom ||
		saved.Position != rules.PositionPrepend ||
		rules.FormatRule(saved.Rule) != "DOMAIN-WILDCARD,api*.example.com,PROXY" {
		t.Fatalf("表单未保存为预期规则：%+v", saved)
	}
}

func TestRuleEditor_SubdomainsRecomputeWhenDepthChanges(t *testing.T) {
	editor := NewRuleEditorEdit("", "DOMAIN-WILDCARD,*.example.com,PROXY", true, []string{"PROXY"})
	tt, saved := ruleEditorTester(&editor)
	if editor.Type != rules.DomainSubdomains || editor.Payload != "example.com" || editor.DirectChildren {
		t.Fatalf("多级子域名规则没有回填：%+v", editor.ruleMatchDraft)
	}
	enterRuleEditor(t, tt, locales.RulesEditorTestDomain(), "v2.api.example.com")
	if !tt.HasText(locales.RulesEditorPreviewHit("v2.api.example.com", "PROXY")) {
		t.Fatalf("多级子域名应命中：%q", tt.Texts())
	}
	clickRuleEditor(t, tt, locales.RulesEditorOneLevel())
	if !tt.HasText(locales.RulesEditorPreviewMiss("v2.api.example.com")) {
		t.Fatalf("切换层级后应立即更新预览：%q", tt.Texts())
	}
	enterRuleEditor(t, tt, locales.RulesEditorTestDomain(), "api.example.com")
	if !tt.HasText(locales.RulesEditorPreviewHit("api.example.com", "PROXY")) {
		t.Fatalf("一级子域名应命中：%q", tt.Texts())
	}
	clickRuleEditor(t, tt, locales.RulesEditorSave())
	if got := rules.FormatRule(saved.Rule); got != `DOMAIN-REGEX,^[^.]+\.example\.com$,PROXY` {
		t.Fatalf("一级子域名规则保存为 %q", got)
	}
}

func TestRuleEditor_ChangingPolicyPreservesOriginalDomainExpression(t *testing.T) {
	for _, raw := range []string{
		"DOMAIN,EXAMPLE.COM,DIRECT",
		"DOMAIN-SUFFIX,example.com,DIRECT",
		"DOMAIN-KEYWORD,api,DIRECT",
		"DOMAIN-WILDCARD,api*.example.com,DIRECT",
		"DOMAIN-WILDCARD,*-?.example.com,DIRECT",
		`DOMAIN-REGEX,^[^.]+\.example\.com$,DIRECT`,
		`DOMAIN-REGEX,^(?-i:api)[0-9]{1,3}\.example\.com$,DIRECT`,
	} {
		t.Run(raw, func(t *testing.T) {
			editor := NewRuleEditorEdit("", raw, true, nil)
			tt, saved := ruleEditorTester(&editor)
			clickRuleEditor(t, tt, locales.RulesEditorReject())
			clickRuleEditor(t, tt, locales.RulesEditorSave())
			if editor.Open || saved.OldRaw != raw || rules.FormatRule(saved.Rule) != raw[:len(raw)-len("DIRECT")]+"REJECT" {
				t.Fatalf("只修改目标策略却改变了原规则：%+v", saved)
			}
		})
	}
}

func TestRuleEditor_FollowCurrentShowsLiveRouteAndUsesCustomLayer(t *testing.T) {
	editor := NewRuleEditorAdd("profile-a", []string{"Group A"})
	editor.TargetTab = 1
	tt, saved := ruleEditorTester(&editor)
	clickRuleEditor(t, tt, locales.RulesFollowCurrentProxy())
	if editor.Proxy != rules.FollowCurrentPolicy || !tt.HasText(locales.RulesFollowWaiting()) {
		t.Fatalf("未显示当前策略的等待绑定状态：%q", tt.Texts())
	}
	editor.FollowProxy = app.FollowProxyView{ProfileUID: "profile-b", Group: "Group B", Node: "Node B"}
	tt.Frame()
	if !tt.HasText(locales.RulesFollowWaiting()) {
		t.Fatalf("其他订阅的绑定不应显示为当前出口：%q", tt.Texts())
	}
	editor.FollowProxy = app.FollowProxyView{ProfileUID: "profile-a", Group: "Group A", Node: "Group C", Terminal: "Node A"}
	tt.Frame()
	const route = "Group A → Group C → Node A"
	if !tt.HasText(locales.RulesFollowActualRoute(route)) {
		t.Fatalf("编辑器未刷新已确认的实际去向：%q", tt.Texts())
	}
	enterRuleEditor(t, tt, locales.RulesEditorDomainValue(), "example.com")
	enterRuleEditor(t, tt, locales.RulesEditorTestDomain(), "api.example.com")
	if !tt.HasText(locales.RulesEditorPreviewHit("api.example.com", route)) {
		t.Fatalf("命中预览未显示实际去向：%q", tt.Texts())
	}
	clickRuleEditor(t, tt, locales.RulesEditorSave())
	if editor.Open || saved.Target != app.RuleSaveTargetCustom || saved.Rule.Proxy != rules.FollowCurrentPolicy {
		t.Fatalf("跟随策略没有保存到自定义规则层：%+v", saved)
	}
}

// ruleEditorTester 渲染小窗口中的编辑器，并记录保存的结构化规则。
func ruleEditorTester(editor *RuleEditor) (*mygoui.Tester, *app.RuleEditInput) {
	saved := new(app.RuleEditInput)
	tt := mygoui.NewTester(func(c *mygoui.Context) {
		theme.Apply(c)
		RuleEditorDialog(c, editor, RuleEditorActions{
			Save: func(_ bool, in app.RuleEditInput) error {
				*saved = in
				return nil
			},
		})
	}, 760, 600)
	tt.SetPreferences(mygoui.Preferences{ReduceMotion: true})
	return tt, saved
}

// clickRuleEditor 按标签点击规则表单控件。
func clickRuleEditor(t *testing.T, tt *mygoui.Tester, label string) {
	t.Helper()
	if err := tt.Click(label); err != nil {
		t.Fatal(err)
	}
}

// enterRuleEditor 替换表单输入框的值。
func enterRuleEditor(t *testing.T, tt *mygoui.Tester, label, value string) {
	t.Helper()
	field, ok := tt.AccessByRole(mygoui.RoleTextField, label)
	if !ok || field.Offscreen {
		t.Fatalf("找不到输入框 %q：%+v", label, field)
	}
	b := field.Bounds
	tt.ClickAt(b.X+b.W/2, b.Y+b.H/2)
	tt.Key(mygoui.Cmd, mygoui.KeyA)
	tt.Type(value)
}
