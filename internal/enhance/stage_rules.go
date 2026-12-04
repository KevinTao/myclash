package enhance

import (
	"context"
	"crypto/rand"
	"fmt"

	"gopkg.in/yaml.v3"

	"github.com/myclash/myclash/internal/config/rules"
)

// stageRules 将独立自定义规则覆写层（rules_config.yaml）应用到文档的 rules 节点。
//
// 执行时机位于全部 Merge/Script 之后、最终校验之前，确保前置/后置规则、
// 原位替换与屏蔽记录既能覆盖订阅自带规则，也能覆盖脚本生成的规则。
func stageRules(_ context.Context, in *Input) error {
	if in.Rules.Empty() {
		return nil
	}
	config := in.Rules
	if config.UsesFollowCurrent() {
		selector, err := appendFollowSelector(in.doc)
		if err != nil {
			return err
		}
		in.followSelector = selector
		config = config.WithFollowSelector(selector)
	}
	rules.ApplyConfigToDoc(in.doc, config)
	return nil
}

// appendFollowSelector 注入一次性隐藏选择器，避免内核缓存恢复旧订阅出口。
func appendFollowSelector(doc *yaml.Node) (string, error) {
	groups := mappingValue(doc, "proxy-groups")
	if groups == nil || groups.Tag == "!!null" {
		groups = &yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq"}
		setValueNode(doc, "proxy-groups", groups)
	}
	if groups.Kind != yaml.SequenceNode {
		return "", fmt.Errorf("proxy-groups 必须是列表")
	}
	names := []string{"REJECT"}
	used := map[string]bool{"REJECT": true}
	for _, group := range groups.Content {
		name := nodeText(mappingValue(group, "name"))
		if name == "" || name == "GLOBAL" || rules.IsFollowSelector(name) || used[name] {
			continue
		}
		names = append(names, name)
		used[name] = true
	}
	// 未绑定时保持 REJECT 为首项。订阅提供的具体节点通过 include-all 加入。
	selector := rules.FollowSelectorPrefix + rand.Text()
	entry := &yaml.Node{}
	if err := entry.Encode(map[string]any{
		"name": selector, "type": "select", "hidden": true, "proxies": names,
		"include-all": true, "default-selected": "REJECT", "empty-fallback": "REJECT",
	}); err != nil {
		return "", err
	}
	groups.Content = append(groups.Content, entry)
	return selector, nil
}
