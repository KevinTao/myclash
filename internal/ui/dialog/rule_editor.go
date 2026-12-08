package dialog

import (
	"slices"
	"strings"

	mygoui "github.com/egoist/mygo/ui"
	ggbutton "github.com/kevintao/goglass/components/button"
	ggdropdown "github.com/kevintao/goglass/components/dropdown"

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
	ruleMatchDraft
	initialMatch ruleMatchDraft
	originalRule rules.Rule
	// Proxy 是选中的目标策略名。
	Proxy     string
	lastGroup string
	testInput string
	preview   ruleMatchPreview
	advanced  bool
	// PositionTab 是新增插入位置（0 前置，1 后置）。
	PositionTab int
	// TargetTab 是保存方式（0 自定义规则层，1 直接写入配置 YAML）。
	TargetTab int
	// Policies 是可选目标策略下拉列表。
	Policies []string
	// FollowProxy 是当前运行配置已绑定的出口。
	FollowProxy app.FollowProxyView
	// Error 是校验或保存失败的行内提示。
	Error string
}

// ruleMatchDraft 保存可视化匹配方式和原生表达式编辑所需的输入。
type ruleMatchDraft struct {
	// Type 是表单选项标识，或其他规则模式下的原生类型。
	Type string
	// Payload 是匹配输入，包括域名、片段和原生表达式。
	Payload string
	// Parent 是前缀规则可选的限定域名。
	Parent string
	// DirectChildren 限定仅子域名规则的深度。
	DirectChildren bool
	// RawMatch 开启直接编辑原生类型和表达式的模式。
	RawMatch bool
	// NoResolve 控制原生规则的 DNS 解析选项。
	NoResolve bool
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
		Open:           true,
		ProfileUID:     profileUID,
		ruleMatchDraft: ruleMatchDraft{Type: rules.DomainSuffix},
		Proxy:          defaultRulePolicy(opts),
		Policies:       opts,
	}
}

// NewRuleEditorEdit 构造编辑已有代理规则弹窗的初始状态。
func NewRuleEditorEdit(
	profileUID string, raw string, _ bool, policies []string,
) RuleEditor {
	parsed, err := rules.ParseRule(raw)
	draft := ruleMatchDraft{Type: parsed.Type, Payload: parsed.Payload, NoResolve: parsed.NoResolve, RawMatch: true}
	if condition, ok := rules.DomainConditionFromRule(parsed); ok {
		draft = ruleMatchDraft{
			Type: condition.Mode, Payload: condition.Value, Parent: condition.Parent,
			DirectChildren: condition.DirectChildren,
		}
	}
	opts := ensurePolicyOptions(policies, parsed.Proxy)
	d := RuleEditor{
		Open:           true,
		Editing:        true,
		ProfileUID:     profileUID,
		OldRaw:         rules.NormalizeRaw(raw),
		ruleMatchDraft: draft,
		initialMatch:   draft,
		originalRule:   parsed,
		Proxy:          parsed.Proxy,
		Policies:       opts,
	}
	if err != nil {
		d.Type = "DOMAIN-WILDCARD"
		d.Proxy = defaultRulePolicy(opts)
		d.Error = err.Error()
	}
	return d
}

// RuleEditorDialog 绘制新增/编辑代理规则弹窗。
func RuleEditorDialog(c *mygoui.Context, d *RuleEditor, act RuleEditorActions) {
	title := locales.RulesEditorAddTitle()
	if d.Editing {
		title = locales.RulesEditorEditTitle()
	}
	var draft rules.Rule
	var validation string
	renderSettingsModal(c, &d.Open, 620, title, d.Error,
		func(p theme.Palette) {
			_, height := c.Size()
			body := mygoui.Scroll(c).FillWidth().Gap(theme.SpaceM)
			if height > 0 {
				body.MaxHeight(max(148, height-156))
			}
			body.Children(func() {
				ruleEditorMatchFields(c, p, d)
				rule, err := d.currentRule()
				validation = ruleEditorValidation(d, rule, err)
				if validation != "" && strings.TrimSpace(d.Payload) != "" {
					ruleEditorText(c, validation, p.RedText)
				}
				ruleEditorPolicy(c, p, d)
				draft, err = d.currentRule()
				validation = ruleEditorValidation(d, draft, err)
				if !d.RawMatch || rules.IsDomainRule(d.Type) {
					ruleEditorMatchPreview(c, p, d, validation == "")
				}
				ruleEditorOptions(c, p, d, draft, validation == "")
			})
		},
		func(p theme.Palette) {
			ruleEditorFooter(c, p, d, act, draft, validation)
		},
	)
}

// ruleEditorPolicy 提供常用去向快捷选项，并支持搜索策略组和内置策略。
func ruleEditorPolicy(c *mygoui.Context, p theme.Palette, d *RuleEditor) {
	ruleFieldBlock(c, p, locales.RulesEditorPolicy(), func() {
		group := isEditorProxyGroup(d.Proxy)
		if group {
			d.lastGroup = d.Proxy
		}
		if d.lastGroup == "" {
			if first := defaultRulePolicy(d.Policies); isEditorProxyGroup(first) {
				d.lastGroup = first
			}
		}
		mygoui.Row(c).Gap(theme.SpaceXS).Wrap().Children(func() {
			for _, choice := range []struct{ label, policy string }{
				{locales.RulesFollowCurrentProxy(), rules.FollowCurrentPolicy},
				{locales.RulesEditorUseGroup(), d.lastGroup},
				{locales.RulesEditorDirect(), "DIRECT"},
				{locales.RulesEditorReject(), "REJECT"},
			} {
				active := choice.policy != "" && choice.policy == d.Proxy
				if ruleEditorChoiceButton(c, choice.label, active, choice.policy == "").Clicked() {
					d.Proxy = choice.policy
				}
			}
		})
		opts := make([]ggdropdown.Item, 0, len(d.Policies))
		for _, policy := range d.Policies {
			label := policy
			section := locales.RulesEditorPolicyGroups()
			if !isEditorProxyGroup(policy) {
				section = locales.RulesEditorBuiltinPolicies()
			}
			if policy == rules.FollowCurrentPolicy {
				label = locales.RulesFollowCurrentProxy()
			}
			opts = append(opts, ggdropdown.Item{Label: label, Group: section})
		}
		index := slices.Index(d.Policies, d.Proxy)
		ggdropdown.New(c, &index, opts, ggdropdown.MD, ggdropdown.Searchable(true),
			ggdropdown.Name(locales.RulesEditorPolicy())).FillWidth()
		if index >= 0 && index < len(d.Policies) {
			d.Proxy = d.Policies[index]
		}
		if d.Proxy == rules.FollowCurrentPolicy {
			d.TargetTab = 0
			if route, ok := d.followProxyRoute(); ok {
				ruleEditorText(c, locales.RulesFollowActualRoute(route), p.Text)
			} else {
				ruleEditorText(c, locales.RulesFollowWaiting(), p.OrangeText)
				ruleEditorText(c, locales.RulesFollowWaitingHint(), p.TextMuted)
			}
		}
	})
}

// isEditorProxyGroup 区分可指定的策略组与内置规则目标。
func isEditorProxyGroup(policy string) bool {
	return policy != "" && policy != rules.FollowCurrentPolicy && !slices.Contains(rules.BuiltinPolicies, policy)
}

// followProxyRoute 返回当前订阅的确认出口，未激活的订阅保持等待绑定。
func (d *RuleEditor) followProxyRoute() (string, bool) {
	follow := d.FollowProxy
	if follow.Node == "" || (d.ProfileUID != "" && d.ProfileUID != follow.ProfileUID) {
		return "", false
	}
	route := follow.Group + " → " + follow.Node
	if follow.Terminal != "" && follow.Terminal != follow.Node {
		route += " → " + follow.Terminal
	}
	return route, true
}

// ruleEditorOptions 把写入位置、原始规则预览与类型专属选项放在可展开区域。
func ruleEditorOptions(c *mygoui.Context, p theme.Palette, d *RuleEditor, draft rules.Rule, valid bool) {
	mygoui.Column(c).Gap(theme.SpaceXS).Children(func() {
		mygoui.Row(c).Gap(theme.SpaceS).AlignItems(mygoui.Center).Wrap().Children(func() {
			advanced := widget.CapsuleButton(c, locales.RulesEditorAdvanced(), ggbutton.Ghost, ggbutton.SM,
				ggbutton.Leading(icons.Sliders)).Expanded(d.advanced)
			if advanced.Clicked() {
				d.advanced = !d.advanced
				c.Invalidate()
			}
			if !d.advanced {
				ruleEditorText(c, ruleEditorSettingsSummary(d), p.TextMuted)
			}
		})
		if !d.advanced {
			return
		}
		if rules.SupportsNoResolve(d.Type) {
			glassCheckbox(c, &d.NoResolve, locales.RulesEditorNoResolve())
		}
		if !d.Editing {
			ruleFieldBlock(c, p, locales.RulesEditorPosition(), func() {
				glassTabs(c, &d.PositionTab, locales.RulesEditorPositionPrepend(), locales.RulesEditorPositionAppend())
			})
		}
		ruleFieldBlock(c, p, locales.RulesEditorSaveTarget(), func() {
			if d.Proxy == rules.FollowCurrentPolicy {
				ruleEditorText(c, locales.RulesEditorTargetCustom(), p.Text)
				ruleEditorText(c, locales.RulesEditorCustomTargetHint(), p.TextMuted)
				return
			}
			glassTabs(c, &d.TargetTab, locales.RulesEditorTargetCustom(), locales.RulesEditorTargetProfile())
			if d.TargetTab == 1 {
				ruleEditorText(c, locales.RulesEditorProfileTargetHint(), p.TextMuted)
			} else {
				ruleEditorText(c, locales.RulesEditorCustomTargetHint(), p.TextMuted)
			}
		})
		if valid {
			ruleEditorRawPreview(c, p, draft)
		}
	})
}

// ruleEditorSettingsSummary 用短标签展示当前保存方式和新增优先级。
func ruleEditorSettingsSummary(d *RuleEditor) string {
	target := locales.RulesEditorTargetCustom()
	if d.TargetTab == 1 && d.Proxy != rules.FollowCurrentPolicy {
		target = locales.RulesEditorTargetProfile()
	}
	if d.Editing {
		return target
	}
	if d.PositionTab == 1 {
		return target + " · " + locales.RulesEditorPositionAppend()
	}
	return target + " · " + locales.RulesEditorPositionPrepend()
}

// ruleEditorRawPreview 展示可核对的 mihomo 规则文本。
func ruleEditorRawPreview(c *mygoui.Context, p theme.Palette, draft rules.Rule) {
	ruleFieldBlock(c, p, locales.RulesEditorPreview(), func() {
		mygoui.Box(c).
			FillWidth().
			Padding(8, 10).
			Radius(theme.RadiusRow).
			Background(p.Fill).
			Children(func() {
				mygoui.Text(c, rules.FormatRule(draft)).
					FontSize(theme.TextSmall).
					TextColor(p.Text).
					Selectable().Wrap()
			})
	})
}

// ruleEditorFooter 绘制取消与保存按钮。
func ruleEditorFooter(
	c *mygoui.Context, p theme.Palette, d *RuleEditor, act RuleEditorActions, draft rules.Rule, validation string,
) {
	mygoui.Row(c).Gap(theme.SpaceS).Justify(mygoui.End).Children(func() {
		if widget.SmallButton(c, p, nil, locales.ActionCancel(), false).Clicked() {
			d.Open = false
		}
		if widget.CapsuleButton(c, locales.RulesEditorSave(), ggbutton.Primary, ggbutton.SM,
			ggbutton.Leading(icons.Check), ggbutton.Disabled(validation != "")).Clicked() {
			submitRuleEditor(d, act, draft)
		}
	})
}

// submitRuleEditor 提交已校验草稿；失败时保留弹窗和用户输入。
func submitRuleEditor(d *RuleEditor, act RuleEditorActions, draft rules.Rule) {
	d.Error = ""
	if act.Save != nil {
		err := act.Save(d.Editing, d.toInput(draft))
		if err != nil {
			d.Error = err.Error()
			return
		}
	}
	d.Open = false
}

// toInput 将表单状态转换为应用层 RuleEditInput。
func (d *RuleEditor) toInput(draft rules.Rule) app.RuleEditInput {
	pos := rules.PositionPrepend
	if d.PositionTab == 1 {
		pos = rules.PositionAppend
	}
	target := app.RuleSaveTargetCustom
	if d.TargetTab == 1 && draft.Proxy != rules.FollowCurrentPolicy {
		target = app.RuleSaveTargetProfile
	}
	return app.RuleEditInput{
		ProfileUID: d.ProfileUID,
		Target:     target,
		OldRaw:     d.OldRaw,
		Rule:       draft,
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
	if !slices.Contains(out, rules.FollowCurrentPolicy) {
		out = append(out, rules.FollowCurrentPolicy)
	}
	if cur := strings.TrimSpace(current); cur != "" && !slices.Contains(out, cur) {
		out = append([]string{cur}, out...)
	}
	return out
}

// defaultRulePolicy 返回新增规则时的默认策略（优先非内置策略组，否则 DIRECT）。
func defaultRulePolicy(opts []string) string {
	for _, p := range opts {
		if isEditorProxyGroup(p) {
			return p
		}
	}
	if len(opts) > 0 {
		return opts[0]
	}
	return "DIRECT"
}
