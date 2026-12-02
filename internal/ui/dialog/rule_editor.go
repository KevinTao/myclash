package dialog

import (
	"slices"
	"strings"

	mygoui "github.com/egoist/mygo/ui"

	"github.com/myclash/myclash/internal/app"
	"github.com/myclash/myclash/internal/config/rules"
	"github.com/myclash/myclash/internal/ui/icons"
	"github.com/myclash/myclash/internal/ui/theme"
	"github.com/myclash/myclash/internal/ui/widget"
	"github.com/myclash/myclash/locales"
)

// RuleEditor 是新增/编辑单条代理规则弹窗的状态。
type RuleEditor struct {
	// Open 控制弹窗显隐。
	Open bool
	// Editing 为真表示编辑现有规则，为假表示新增规则。
	Editing bool
	// ProfileUID 是目标配置 UID；为空表示当前生效配置。
	ProfileUID string
	// OldRaw 是编辑前的原规则规范文本。
	OldRaw string
	// Type 是选中的规则类型（如 DOMAIN-SUFFIX、IP-CIDR、MATCH）。
	Type string
	// Payload 是匹配参数输入值。
	Payload string
	// Proxy 是选中的目标策略名。
	Proxy string
	// NoResolve 控制是否附加 no-resolve 标志。
	NoResolve bool
	// PositionTab 是新增插入位置（0 前置，1 后置）。
	PositionTab int
	// TargetTab 是保存方式（0 自定义规则层，1 直接写入配置 YAML）。
	TargetTab int
	// Policies 是可选目标策略下拉列表。
	Policies []string
	// Error 是校验或保存失败的行内提示。
	Error string
}

// RuleEditorActions 是代理规则编辑弹窗的回调。
type RuleEditorActions struct {
	// Save 提交新增或修改请求；返回错误时保持弹窗打开并显示原因。
	Save func(editing bool, in app.RuleEditInput) error
}

// NewRuleEditorAdd 构造新增代理规则弹窗的初始状态。
func NewRuleEditorAdd(profileUID string, policies []string) RuleEditor {
	opts := ensurePolicyOptions(policies, "")
	return RuleEditor{
		Open:       true,
		ProfileUID: profileUID,
		Type:       "DOMAIN-SUFFIX",
		Proxy:      defaultRulePolicy(opts),
		Policies:   opts,
	}
}

// NewRuleEditorEdit 构造编辑已有代理规则弹窗的初始状态。
func NewRuleEditorEdit(
	profileUID string, raw string, custom bool, policies []string,
) RuleEditor {
	parsed, err := rules.ParseRule(raw)
	if err != nil {
		parsed = rules.Rule{Type: "DOMAIN-SUFFIX", Payload: raw, Proxy: "DIRECT"}
	}
	opts := ensurePolicyOptions(policies, parsed.Proxy)
	targetTab := 0
	if !custom && profileUID != "" {
		targetTab = 0
	}
	return RuleEditor{
		Open:       true,
		Editing:    true,
		ProfileUID: profileUID,
		OldRaw:     rules.NormalizeRaw(raw),
		Type:       parsed.Type,
		Payload:    parsed.Payload,
		Proxy:      parsed.Proxy,
		NoResolve:  parsed.NoResolve,
		TargetTab:  targetTab,
		Policies:   opts,
	}
}

// RuleEditorDialog 绘制新增/编辑代理规则弹窗。
func RuleEditorDialog(c *mygoui.Context, d *RuleEditor, act RuleEditorActions) {
	title := locales.RulesEditorAddTitle()
	if d.Editing {
		title = locales.RulesEditorEditTitle()
	}
	renderSettingsModal(c, &d.Open, 540, title, d.Error,
		func(p theme.Palette) {
			ruleEditorFields(c, p, d)
			ruleEditorOptions(c, p, d)
			ruleEditorPreview(c, p, d)
		},
		func(p theme.Palette) {
			ruleEditorFooter(c, p, d, act)
		},
	)
}

// ruleEditorFields 绘制规则类型、匹配内容与目标策略输入区。
func ruleEditorFields(c *mygoui.Context, p theme.Palette, d *RuleEditor) {
	d.Policies = ensurePolicyOptions(d.Policies, d.Proxy)
	if d.Type == "" {
		d.Type = "DOMAIN-SUFFIX"
	}
	if d.Proxy == "" {
		d.Proxy = defaultRulePolicy(d.Policies)
	}
	ruleFieldBlock(c, p, locales.RulesEditorType(), func() {
		glassSelect(c, &d.Type, rules.SupportedTypes, locales.RulesEditorType())
	})
	if rules.RequiresPayload(d.Type) {
		ruleFieldBlock(c, p, locales.RulesEditorPayload(), func() {
			glassInput(c, &d.Payload, locales.RulesEditorPayload(),
				locales.RulesEditorPayloadPlaceholder())
		})
	}
	ruleFieldBlock(c, p, locales.RulesEditorPolicy(), func() {
		glassSelect(c, &d.Proxy, d.Policies, locales.RulesEditorPolicy())
	})
}

// ruleEditorOptions 绘制 no-resolve 开关、插入位置与保存目标选择区。
func ruleEditorOptions(c *mygoui.Context, p theme.Palette, d *RuleEditor) {
	if rules.SupportsNoResolve(d.Type) {
		glassCheckbox(c, &d.NoResolve, locales.RulesEditorNoResolve())
	}
	if !d.Editing {
		ruleFieldBlock(c, p, locales.RulesEditorPosition(), func() {
			glassTabs(c, &d.PositionTab,
				locales.RulesEditorPositionPrepend(),
				locales.RulesEditorPositionAppend(),
			)
		})
	}
	ruleFieldBlock(c, p, locales.RulesEditorSaveTarget(), func() {
		glassTabs(c, &d.TargetTab,
			locales.RulesEditorTargetCustom(),
			locales.RulesEditorTargetProfile(),
		)
	})
}

// ruleEditorPreview 实时展示当前表单生成的 Clash 规则文本。
func ruleEditorPreview(c *mygoui.Context, p theme.Palette, d *RuleEditor) {
	preview := rules.FormatRule(d.currentRule())
	ruleFieldBlock(c, p, locales.RulesEditorPreview(), func() {
		mygoui.Box(c).
			FillWidth().
			Padding(8, 10).
			Radius(theme.RadiusRow).
			Background(p.Fill).
			Children(func() {
				mygoui.Text(c, preview).
					FontSize(theme.TextSmall).
					TextColor(p.Text).
					SingleLine()
			})
	})
}

// ruleEditorFooter 绘制取消与保存按钮。
func ruleEditorFooter(
	c *mygoui.Context, p theme.Palette, d *RuleEditor, act RuleEditorActions,
) {
	mygoui.Row(c).Gap(theme.SpaceS).Justify(mygoui.End).Children(func() {
		if widget.SmallButton(c, p, nil, locales.ActionCancel(), false).Clicked() {
			d.Open = false
		}
		if widget.SmallButton(c, p, icons.Check, locales.RulesEditorSave(), true).Clicked() {
			submitRuleEditor(d, act)
		}
	})
}

// submitRuleEditor 校验草稿并调用保存回调；失败时保留弹窗显示行内错误。
func submitRuleEditor(d *RuleEditor, act RuleEditorActions) {
	d.Error = ""
	r := d.currentRule()
	if err := rules.ValidateRule(r); err != nil {
		d.Error = err.Error()
		return
	}
	if act.Save != nil {
		err := act.Save(d.Editing, d.toInput())
		if err != nil {
			d.Error = err.Error()
			return
		}
	}
	d.Open = false
}

// currentRule 将表单字段汇总为结构化 rules.Rule。
func (d *RuleEditor) currentRule() rules.Rule {
	return rules.NormalizeRuleStruct(rules.Rule{
		Type:      d.Type,
		Payload:   d.Payload,
		Proxy:     d.Proxy,
		NoResolve: d.NoResolve,
	})
}

// toInput 将表单状态转换为应用层 RuleEditInput。
func (d *RuleEditor) toInput() app.RuleEditInput {
	pos := rules.PositionPrepend
	if d.PositionTab == 1 {
		pos = rules.PositionAppend
	}
	target := app.RuleSaveTargetCustom
	if d.TargetTab == 1 {
		target = app.RuleSaveTargetProfile
	}
	return app.RuleEditInput{
		ProfileUID: d.ProfileUID,
		Target:     target,
		OldRaw:     d.OldRaw,
		Rule:       d.currentRule(),
		Position:   pos,
	}
}

// RuleDelete 是删除代理规则确认弹窗的状态。
type RuleDelete struct {
	// Open 控制弹窗显隐。
	Open bool
	// ProfileUID 是目标配置 UID；为空表示当前生效配置。
	ProfileUID string
	// Raw 是待删除的规范化规则文本。
	Raw string
	// TargetTab 是删除方式（0 自定义规则层，1 直接从配置 YAML 删除）。
	TargetTab int
	// Error 是删除失败的行内提示。
	Error string
}

// RuleDeleteActions 是删除代理规则弹窗的回调。
type RuleDeleteActions struct {
	// Confirm 提交删除请求；返回错误时保持弹窗打开并显示原因。
	Confirm func(app.RuleDeleteInput) error
}

// NewRuleDelete 构造删除代理规则确认弹窗状态。
func NewRuleDelete(profileUID, raw string) RuleDelete {
	return RuleDelete{
		Open:       true,
		ProfileUID: profileUID,
		Raw:        rules.NormalizeRaw(raw),
	}
}

// RuleDeleteDialog 绘制删除代理规则确认与保存目标选择弹窗。
func RuleDeleteDialog(c *mygoui.Context, d *RuleDelete, act RuleDeleteActions) {
	renderSettingsModal(c, &d.Open, 520, locales.RulesDeleteTitle(), d.Error,
		func(p theme.Palette) {
			mygoui.Box(c).FillWidth().Padding(8, 10).Radius(theme.RadiusRow).
				Background(p.Fill).Children(func() {
				mygoui.Text(c, d.Raw).FontSize(theme.TextSmall).TextColor(p.Text).Lines(0, 2)
			})
			ruleFieldBlock(c, p, locales.RulesEditorSaveTarget(), func() {
				glassTabs(c, &d.TargetTab,
					locales.RulesDeleteTargetCustom(),
					locales.RulesDeleteTargetProfile(),
				)
			})
		},
		func(p theme.Palette) {
			mygoui.Row(c).Gap(theme.SpaceS).Justify(mygoui.End).Children(func() {
				if widget.SmallButton(c, p, nil, locales.ActionCancel(), false).Clicked() {
					d.Open = false
				}
				if widget.DangerButton(c, p, icons.Trash, locales.RulesDeleteConfirm()).Clicked() {
					submitRuleDelete(d, act)
				}
			})
		},
	)
}

// submitRuleDelete 执行规则删除回调并在失败时保留弹窗。
func submitRuleDelete(d *RuleDelete, act RuleDeleteActions) {
	d.Error = ""
	target := app.RuleSaveTargetCustom
	if d.TargetTab == 1 {
		target = app.RuleSaveTargetProfile
	}
	if act.Confirm != nil {
		err := act.Confirm(app.RuleDeleteInput{
			ProfileUID: d.ProfileUID,
			Target:     target,
			Raw:        d.Raw,
		})
		if err != nil {
			d.Error = err.Error()
			return
		}
	}
	d.Open = false
}

// ruleFieldBlock 渲染带微字号标签的垂直表单项。
func ruleFieldBlock(c *mygoui.Context, p theme.Palette, label string, body func()) {
	mygoui.Column(c).FillWidth().Gap(4).Children(func() {
		mygoui.Text(c, label).FontSize(theme.TextMicro).TextColor(p.TextMuted).SingleLine()
		body()
	})
}

// ensurePolicyOptions 确保策略下拉选项非空且包含当前选中值。
func ensurePolicyOptions(policies []string, current string) []string {
	out := make([]string, 0, len(policies)+len(rules.BuiltinPolicies)+1)
	for _, p := range policies {
		if t := strings.TrimSpace(p); t != "" && !slices.Contains(out, t) {
			out = append(out, t)
		}
	}
	for _, b := range rules.BuiltinPolicies {
		if !slices.Contains(out, b) {
			out = append(out, b)
		}
	}
	if cur := strings.TrimSpace(current); cur != "" && !slices.Contains(out, cur) {
		out = append([]string{cur}, out...)
	}
	return out
}

// defaultRulePolicy 返回新增规则时的默认策略（优先非内置策略组，否则 DIRECT）。
func defaultRulePolicy(opts []string) string {
	for _, p := range opts {
		if !slices.Contains(rules.BuiltinPolicies, p) {
			return p
		}
	}
	if len(opts) > 0 {
		return opts[0]
	}
	return "DIRECT"
}
