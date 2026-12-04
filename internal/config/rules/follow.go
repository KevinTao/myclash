package rules

import (
	"slices"
	"strings"
)

// FollowCurrentPolicy 是自定义规则保存的目标标记，与订阅和具体节点名无关。
const FollowCurrentPolicy = "MYCLASH-FOLLOW-CURRENT"

// FollowSelectorPrefix 区分运行配置里临时生成的内部选择器。
const FollowSelectorPrefix = "__myclash_follow_"

// IsFollowSelector 报告名称是否符合应用生成的内部选择器格式。
func IsFollowSelector(name string) bool {
	token, ok := strings.CutPrefix(name, FollowSelectorPrefix)
	return ok && len(token) == 26 && !strings.ContainsFunc(token, func(r rune) bool {
		return !(r >= 'A' && r <= 'Z' || r >= '2' && r <= '7')
	})
}

// UsesFollowCurrent 报告自定义规则中是否需要生成当前代理出口。
func (c Config) UsesFollowCurrent() bool {
	return slices.ContainsFunc(c.Prepend, followsCurrent) ||
		slices.ContainsFunc(c.Append, followsCurrent) ||
		slices.ContainsFunc(c.Replaced, func(rep Replacement) bool { return followsCurrent(rep.Rule) })
}

// WithFollowSelector 把规则目标投影到本次运行的选择器，保留持久化配置。
func (c Config) WithFollowSelector(selector string) Config {
	c.Prepend = slices.Clone(c.Prepend)
	c.Append = slices.Clone(c.Append)
	c.Replaced = slices.Clone(c.Replaced)
	for i := range c.Prepend {
		bindFollowRule(&c.Prepend[i], selector)
	}
	for i := range c.Append {
		bindFollowRule(&c.Append[i], selector)
	}
	for i := range c.Replaced {
		bindFollowRule(&c.Replaced[i].Rule, selector)
	}
	return c
}

// followsCurrent 报告规则是否使用当前代理目标。
func followsCurrent(r Rule) bool { return r.Proxy == FollowCurrentPolicy }

// bindFollowRule 为一条候选运行规则替换应用目标标记。
func bindFollowRule(r *Rule, selector string) {
	if followsCurrent(*r) {
		r.Proxy = selector
	}
}
