package ui

import (
	"testing"

	"github.com/myclash/myclash/internal/app"
	"github.com/myclash/myclash/locales"
)

func TestRulesPage_AddEditDeleteDialogsOpen(t *testing.T) {
	snap := app.DefaultSnapshot()
	snap.Home.Profile = app.ProfileView{HasProfile: true, Name: "P1", Usable: true}
	snap.Run.Phase = app.PhaseReady
	snap.Proxies.Groups = []app.GroupView{{Name: "PROXY", Type: "Selector", Now: "HK"}}
	snap.Rules = app.RulesVM{
		Total: 1,
		Rules: []app.RuleItem{
			{
				Index: 1, Type: "DOMAIN-SUFFIX", Payload: "example.com", Proxy: "PROXY",
				Size: -1, SizeText: "—", CanLocate: true,
				Raw: "DOMAIN-SUFFIX,example.com,PROXY", Custom: true,
			},
		},
	}

	a := app.NewWithState(snap)
	sh, tt := newRulesPageTester(t, a)

	if !tt.HasText(locales.RulesAdd()) {
		t.Fatalf("规则页缺少新增按钮：%v", tt.Texts())
	}
	if !tt.HasText(locales.RulesCustomTag()) {
		t.Fatalf("规则页缺少自定义规则标签：%v", tt.Texts())
	}

	if err := tt.Click(locales.RulesAdd()); err != nil {
		t.Fatalf("点击新增规则失败：%v", err)
	}
	if !sh.ruleEditorDlg.Open || sh.ruleEditorDlg.Editing {
		t.Fatalf("新增弹窗状态异常：%+v", sh.ruleEditorDlg)
	}
	if tt.HasText(locales.RulesEditorTargetProfile()) {
		t.Fatal("新增时高级设置应默认折叠")
	}
	if err := tt.Click(locales.RulesEditorAdvanced()); err != nil {
		t.Fatalf("展开高级设置失败：%v", err)
	}
	if !tt.HasText(locales.RulesEditorTargetCustom()) || !tt.HasText(locales.RulesEditorTargetProfile()) {
		t.Fatalf("新增弹窗缺少保存目标选项：%v", tt.Texts())
	}
	if err := tt.Click(locales.ActionCancel()); err != nil {
		t.Fatalf("关闭新增弹窗失败：%v", err)
	}
	if sh.ruleEditorDlg.Open {
		t.Fatal("点击取消后新增弹窗未关闭")
	}

	if err := tt.Click(locales.RulesEdit()); err != nil {
		t.Fatalf("点击编辑规则失败：%v", err)
	}
	if !sh.ruleEditorDlg.Open || !sh.ruleEditorDlg.Editing || sh.ruleEditorDlg.Payload != "example.com" {
		t.Fatalf("编辑弹窗状态异常：%+v", sh.ruleEditorDlg)
	}
	if err := tt.Click(locales.ActionCancel()); err != nil {
		t.Fatalf("关闭编辑弹窗失败：%v", err)
	}

	if err := tt.Click(locales.RulesDelete()); err != nil {
		t.Fatalf("点击删除规则失败：%v", err)
	}
	if !sh.ruleDeleteDlg.Open || sh.ruleDeleteDlg.Raw != "DOMAIN-SUFFIX,example.com,PROXY" {
		t.Fatalf("删除弹窗状态异常：%+v", sh.ruleDeleteDlg)
	}
	if !tt.HasText(locales.RulesDeleteTargetCustom()) || !tt.HasText(locales.RulesDeleteTargetProfile()) {
		t.Fatalf("删除弹窗缺少删除方式选项：%v", tt.Texts())
	}
}
