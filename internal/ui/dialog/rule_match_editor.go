package dialog

import (
	"errors"
	"slices"
	"strings"

	mygoui "github.com/egoist/mygo/ui"
	ggbutton "github.com/kevintao/goglass/components/button"

	"github.com/myclash/myclash/internal/config/rules"
	"github.com/myclash/myclash/internal/ui/theme"
	"github.com/myclash/myclash/internal/ui/widget"
	"github.com/myclash/myclash/locales"
)

const ruleMatchRaw = "raw"

// ruleMatchPreview 缓存匹配器和结果，仅在规则或测试输入变化时重新计算。
type ruleMatchPreview struct {
	rule        rules.Rule
	match       func(string) (bool, error)
	compileErr  error
	input, host string
	matched     bool
	testErr     error
}

// ruleEditorMatchFields 显示可视化域名类型和该类型对应的输入。
func ruleEditorMatchFields(c *mygoui.Context, p theme.Palette, d *RuleEditor) {
	ruleFieldBlock(c, p, locales.RulesEditorMatchMode(), func() {
		ruleEditorMatchChoices(c, d)
	})
	if d.RawMatch {
		ruleEditorRawFields(c, p, d)
		return
	}
	switch d.Type {
	case rules.DomainPrefix:
		ruleFieldBlock(c, p, locales.RulesEditorPrefixValue(), func() {
			glassInput(c, &d.Payload, locales.RulesEditorPrefixValue(), "api")
		})
		ruleFieldBlock(c, p, locales.RulesEditorParentDomain(), func() {
			glassInput(c, &d.Parent, locales.RulesEditorParentDomain(), "example.com")
		})
	case rules.DomainKeyword:
		ruleFieldBlock(c, p, locales.RulesEditorKeywordValue(), func() {
			glassInput(c, &d.Payload, locales.RulesEditorKeywordValue(), "video")
		})
	default:
		ruleFieldBlock(c, p, locales.RulesEditorDomainValue(), func() {
			glassInput(c, &d.Payload, locales.RulesEditorDomainValue(), "example.com")
		})
	}
	if d.Type == rules.DomainSubdomains {
		ruleFieldBlock(c, p, locales.RulesEditorSubdomainDepth(), func() {
			mygoui.Row(c).Gap(theme.SpaceXS).Wrap().Children(func() {
				if ruleEditorChoiceButton(c, locales.RulesEditorAnyDepth(), !d.DirectChildren, false).Clicked() {
					d.DirectChildren = false
				}
				if ruleEditorChoiceButton(c, locales.RulesEditorOneLevel(), d.DirectChildren, false).Clicked() {
					d.DirectChildren = true
				}
			})
		})
	}
	ruleEditorText(c, ruleEditorMatchHint(d.Type), p.TextMuted)
}

// ruleEditorMatchChoices 展示常用域名选项及通用规则入口。
func ruleEditorMatchChoices(c *mygoui.Context, d *RuleEditor) {
	items := []struct{ mode, title string }{
		{rules.DomainExact, locales.RulesEditorMatchExact()},
		{rules.DomainPrefix, locales.RulesEditorMatchPrefix()},
		{rules.DomainSubdomains, locales.RulesEditorMatchSubdomains()},
		{rules.DomainSuffix, locales.RulesEditorMatchSuffix()},
		{rules.DomainKeyword, locales.RulesEditorMatchKeyword()},
		{ruleMatchRaw, locales.RulesEditorMatchOther()},
	}
	width, _ := c.Size()
	columns := 3
	if width > 0 && width < 525 {
		columns = 2
	}
	current := d.Type
	if d.RawMatch {
		current = ruleMatchRaw
	}
	for row := range slices.Chunk(items, columns) {
		mygoui.Row(c).Gap(theme.SpaceXS).Children(func() {
			for _, item := range row {
				btn := ruleEditorChoiceButton(c, item.title, current == item.mode, false).
					Grow(1).Shrink(1).Basis(0).MinWidth(0)
				if btn.Clicked() && current != item.mode {
					d.selectMatchType(item.mode)
					c.Invalidate()
				}
			}
		})
	}
}

// ruleEditorChoiceButton 绘制可报告选中状态的表单选项。
func ruleEditorChoiceButton(c *mygoui.Context, label string, selected, disabled bool) mygoui.Element {
	variant := ggbutton.Secondary
	if selected {
		variant = ggbutton.Primary
	}
	return widget.CapsuleButton(c, label, variant, ggbutton.SM, ggbutton.Disabled(disabled)).
		AccessSelected(selected)
}

// selectMatchType 在可视化表单和原生类型间切换，能表示的条件会随之带入。
func (d *RuleEditor) selectMatchType(mode string) {
	before, err := d.currentRule()
	d.Error = ""
	if mode == ruleMatchRaw {
		d.RawMatch = true
		if err == nil {
			d.Type, d.Payload = before.Type, before.Payload
		} else if !rules.IsDomainRule(d.Type) {
			d.Type, d.Payload = "DOMAIN-WILDCARD", ""
		}
		return
	}
	if d.RawMatch {
		d.Payload, d.Parent, d.DirectChildren = "", "", false
		if condition, ok := rules.DomainConditionFromRule(before); err == nil && ok {
			d.Payload, d.Parent, d.DirectChildren = condition.Value, condition.Parent, condition.DirectChildren
		}
	}
	d.Type, d.RawMatch, d.NoResolve = mode, false, false
}

// ruleEditorRawFields 保留所有原生类型以及导入的自定义表达式。
func ruleEditorRawFields(c *mygoui.Context, p theme.Palette, d *RuleEditor) {
	ruleFieldBlock(c, p, locales.RulesEditorType(), func() {
		options := rules.SupportedTypes
		if !slices.Contains(options, d.Type) {
			options = append([]string{d.Type}, options...)
		}
		ruleType := d.Type
		glassSelect(c, &d.Type, options, locales.RulesEditorType())
		if d.Type != ruleType {
			d.Payload = ""
			d.NoResolve = false
		}
	})
	if rules.RequiresPayload(d.Type) {
		ruleFieldBlock(c, p, locales.RulesEditorPayload(), func() {
			placeholder := ""
			switch d.Type {
			case "DOMAIN-WILDCARD":
				placeholder = "*.example.com"
			case "DOMAIN-REGEX":
				placeholder = `^api[^.]*\.example\.com$`
			case "IP-CIDR":
				placeholder = "192.168.0.0/16"
			}
			glassInput(c, &d.Payload, locales.RulesEditorPayload(), placeholder)
		})
	} else {
		ruleEditorText(c, locales.RulesEditorCatchAllHint(), p.OrangeText)
	}
}

// ruleEditorMatchHint 用实际匹配范围解释当前域名方式。
func ruleEditorMatchHint(mode string) string {
	switch mode {
	case rules.DomainExact:
		return locales.RulesEditorExactHint()
	case rules.DomainPrefix:
		return locales.RulesEditorPrefixHint()
	case rules.DomainSubdomains:
		return locales.RulesEditorSubdomainsHint()
	case rules.DomainSuffix:
		return locales.RulesEditorSuffixHint()
	case rules.DomainKeyword:
		return locales.RulesEditorKeywordHint()
	}
	return ""
}

// currentRule 在匹配字段未改变时沿用原规则，避免编辑策略时改写原表达式。
func (d *RuleEditor) currentRule() (rules.Rule, error) {
	if d.Editing && d.originalRule.Type != "" && d.ruleMatchDraft == d.initialMatch {
		r := d.originalRule
		r.Proxy = d.Proxy
		return r, nil
	}
	if d.RawMatch {
		return rules.NormalizeRuleStruct(rules.Rule{
			Type: d.Type, Payload: d.Payload, Proxy: d.Proxy, NoResolve: d.NoResolve,
		}), nil
	}
	return (rules.DomainCondition{
		Mode: d.Type, Value: d.Payload, Parent: d.Parent, DirectChildren: d.DirectChildren,
	}).Rule(d.Proxy)
}

// ruleEditorValidation 校验表单和原生域名表达式，并复用预览匹配器。
func ruleEditorValidation(d *RuleEditor, draft rules.Rule, matchErr error) string {
	switch {
	case errors.Is(matchErr, rules.ErrInvalidDomainParent):
		return locales.RulesEditorInvalidParentDomain()
	case errors.Is(matchErr, rules.ErrInvalidDomainFragment):
		return locales.RulesEditorInvalidFragment()
	case matchErr != nil:
		return locales.RulesEditorInvalidDomain()
	}
	if err := rules.ValidateRule(draft); err != nil {
		return err.Error()
	}
	if rules.IsDomainRule(draft.Type) {
		if d.preview.rule != draft {
			matcher, err := rules.CompileDomainMatcher(draft)
			d.preview = ruleMatchPreview{rule: draft, match: matcher, compileErr: err}
		}
		if d.preview.compileErr != nil {
			return locales.RulesEditorInvalidExpression() + " " + d.preview.compileErr.Error()
		}
	}
	return ""
}

// ruleEditorMatchPreview 测试当前草稿对指定域名或 URL 主机名的匹配结果。
func ruleEditorMatchPreview(c *mygoui.Context, p theme.Palette, d *RuleEditor, valid bool) {
	mygoui.Column(c).FillWidth().Padding(10).Gap(theme.SpaceXS).
		Radius(theme.RadiusBox).Background(p.CardSubtle).Children(func() {
		ruleEditorText(c, locales.RulesEditorLivePreview(), p.Text)
		glassInput(c, &d.testInput, locales.RulesEditorTestDomain(), locales.RulesEditorTestPlaceholder())
		switch {
		case !valid:
			ruleEditorText(c, locales.RulesEditorPreviewNeedsRule(), p.TextMuted)
		case strings.TrimSpace(d.testInput) == "":
			ruleEditorText(c, locales.RulesEditorPreviewHint(), p.TextMuted)
		default:
			preview := &d.preview
			if preview.input != d.testInput {
				preview.input = d.testInput
				preview.host, preview.testErr = rules.DomainTestHost(d.testInput)
				if preview.testErr == nil {
					preview.matched, preview.testErr = preview.match(preview.host)
				}
			}
			switch {
			case errors.Is(preview.testErr, rules.ErrInvalidDomain):
				ruleEditorText(c, locales.RulesEditorInvalidTestDomain(), p.OrangeText)
			case preview.testErr != nil:
				ruleEditorText(c, locales.RulesEditorPreviewFailed(), p.OrangeText)
			case preview.matched:
				policy, color := d.Proxy, p.GreenText
				if policy == rules.FollowCurrentPolicy {
					if route, ok := d.followProxyRoute(); ok {
						policy = route
					} else {
						policy, color = locales.RulesFollowWaiting(), p.OrangeText
					}
				}
				ruleEditorText(c, locales.RulesEditorPreviewHit(preview.host, policy), color)
			default:
				ruleEditorText(c, locales.RulesEditorPreviewMiss(preview.host), p.TextMuted)
			}
		}
	})
}

// ruleEditorText 绘制可以在窄窗换行的表单提示。
func ruleEditorText(c *mygoui.Context, text string, color mygoui.Color) {
	mygoui.Text(c, text).FontSize(theme.TextSmall).TextColor(color).MinWidth(0).Wrap()
}
