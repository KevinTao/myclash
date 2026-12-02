package ui

import (
	"github.com/myclash/myclash/internal/app"
	"github.com/myclash/myclash/internal/config/rules"
	"github.com/myclash/myclash/internal/ui/dialog"
)

// openRuleAdd 打开新增代理规则弹窗；uid 为空表示操作当前生效配置。
func (s *Shell) openRuleAdd(uid string, policies []string) {
	if len(policies) == 0 {
		policies = s.app.RulePolicyOptions(uid)
	}
	s.ruleEditorDlg = dialog.NewRuleEditorAdd(uid, policies)
}

// openRuleEdit 打开编辑代理规则弹窗并预填原规则字段。
func (s *Shell) openRuleEdit(uid, raw string, custom bool, policies []string) {
	if len(policies) == 0 {
		policies = s.app.RulePolicyOptions(uid)
	}
	s.ruleEditorDlg = dialog.NewRuleEditorEdit(uid, raw, custom, policies)
}

// openRuleDelete 打开删除代理规则确认弹窗。
func (s *Shell) openRuleDelete(uid, raw string) {
	s.ruleDeleteDlg = dialog.NewRuleDelete(uid, raw)
}

// openRulesManager 从配置页打开可视化规则管理弹窗。
func (s *Shell) openRulesManager(uid string) {
	view, err := s.app.LoadProfileRules(uid)
	if err != nil {
		s.rulesManagerDlg = dialog.RulesManager{
			Open:  true,
			UID:   uid,
			Error: err.Error(),
		}
		return
	}
	s.rulesManagerDlg = dialog.NewRulesManager(view)
}

// refreshRulesManagerIfOpen 在增删改成功后同步刷新已打开的规则管理弹窗。
func (s *Shell) refreshRulesManagerIfOpen() {
	if !s.rulesManagerDlg.Open {
		return
	}
	view, err := s.app.LoadProfileRules(s.rulesManagerDlg.UID)
	if err != nil {
		s.rulesManagerDlg.Error = err.Error()
		return
	}
	s.rulesManagerDlg.ApplyView(view)
}

// ruleEditorActions 返回新增/编辑规则弹窗的保存回调。
func (s *Shell) ruleEditorActions() dialog.RuleEditorActions {
	return dialog.RuleEditorActions{
		Save: func(editing bool, in app.RuleEditInput) error {
			var err error
			if editing {
				err = s.app.UpdateRule(in)
			} else {
				err = s.app.AddRule(in)
			}
			if err != nil {
				return err
			}
			s.refreshRulesManagerIfOpen()
			return nil
		},
	}
}

// ruleDeleteActions 返回删除规则弹窗的确认回调。
func (s *Shell) ruleDeleteActions() dialog.RuleDeleteActions {
	return dialog.RuleDeleteActions{
		Confirm: func(in app.RuleDeleteInput) error {
			if err := s.app.DeleteRule(in); err != nil {
				return err
			}
			s.refreshRulesManagerIfOpen()
			return nil
		},
	}
}

// rulesManagerActions 返回配置页可视化规则管理弹窗的新增、编辑与删除回调。
func (s *Shell) rulesManagerActions() dialog.RulesManagerActions {
	return dialog.RulesManagerActions{
		Add: func(uid string, policies []string) {
			s.openRuleAdd(uid, policies)
		},
		Edit: func(uid string, row app.ProfileRuleRow, policies []string) {
			s.openRuleEdit(uid, row.Raw, row.Custom, policies)
		},
		Delete: func(uid string, row app.ProfileRuleRow) {
			s.openRuleDelete(uid, row.Raw)
		},
	}
}

// ruleItemRaw 返回 RuleItem 的规范化原始规则文本，兼容未填充 Raw 的旧快照测试数据。
func ruleItemRaw(item app.RuleItem) string {
	if item.Raw != "" {
		return item.Raw
	}
	return rules.FormatRule(rules.Rule{
		Type:    item.Type,
		Payload: item.Payload,
		Proxy:   item.Proxy,
	})
}
