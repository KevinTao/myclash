package rules

import (
	"errors"
	"fmt"
	"strings"

	"gopkg.in/yaml.v3"
)

// Add 向自定义规则配置添加一条前置或后置规则，返回新副本。
func (c Config) Add(r Rule, pos Position) Config {
	out := c.clone()
	nr := NormalizeRuleStruct(r)
	raw := FormatRule(nr)
	out.removeDisabled(raw)
	if pos == PositionAppend {
		out.Append = append(out.Append, nr)
	} else {
		out.Prepend = append([]Rule{nr}, out.Prepend...)
	}
	return out.Normalize()
}

// Update 在自定义规则层中更新指定规则：若原规则属于自定义前置/后置/替换项则直接更新，
// 否则记录一条原位替换（Replaced）以覆盖基础配置中的规则。
func (c Config) Update(oldRaw string, next Rule) Config {
	out := c.clone()
	nr := NormalizeRuleStruct(next)
	if replaceInRuleSlice(out.Prepend, oldRaw, nr) {
		return out.Normalize()
	}
	if replaceInRuleSlice(out.Append, oldRaw, nr) {
		return out.Normalize()
	}
	for i := range out.Replaced {
		if SameRule(FormatRule(out.Replaced[i].Rule), oldRaw) ||
			SameRule(out.Replaced[i].Match, oldRaw) {
			out.Replaced[i].Rule = nr
			return out.Normalize()
		}
	}
	out.removeDisabled(oldRaw)
	out.Replaced = append(out.Replaced, Replacement{
		Match: NormalizeRaw(oldRaw),
		Rule:  nr,
	})
	return out.Normalize()
}

// Delete 在自定义规则层中删除指定规则：若原规则来自自定义前置/后置项则直接移除，
// 若来自原位替换则撤销替换并屏蔽原规则，否则将原规则加入 Disabled 列表。
func (c Config) Delete(targetRaw string) Config {
	out := c.clone()
	if removed, next := removeFromRuleSlice(out.Prepend, targetRaw); removed {
		out.Prepend = next
		return out.Normalize()
	}
	if removed, next := removeFromRuleSlice(out.Append, targetRaw); removed {
		out.Append = next
		return out.Normalize()
	}
	for i, rep := range out.Replaced {
		if SameRule(FormatRule(rep.Rule), targetRaw) || SameRule(rep.Match, targetRaw) {
			orig := rep.Match
			out.Replaced = append(out.Replaced[:i], out.Replaced[i+1:]...)
			out.Disabled = append(out.Disabled, orig)
			return out.Normalize()
		}
	}
	out.Disabled = append(out.Disabled, NormalizeRaw(targetRaw))
	return out.Normalize()
}

// IsCustomRule 报告给定规范化规则文本是否由自定义规则层新增或替换产生。
func (c Config) IsCustomRule(raw string) bool {
	for _, r := range c.Prepend {
		if SameRule(FormatRule(r), raw) {
			return true
		}
	}
	for _, r := range c.Append {
		if SameRule(FormatRule(r), raw) {
			return true
		}
	}
	for _, rep := range c.Replaced {
		if SameRule(FormatRule(rep.Rule), raw) {
			return true
		}
	}
	return false
}

// ApplyConfigToDoc 将自定义规则覆写层应用到 YAML 映射文档的 rules 节点。
func ApplyConfigToDoc(doc *yaml.Node, cfg Config) {
	if doc == nil || doc.Kind != yaml.MappingNode || cfg.Empty() {
		return
	}
	seq := ensureRulesSeq(doc)
	nodes := filterAndReplaceNodes(seq.Content, cfg.Disabled, cfg.Replaced)
	if len(cfg.Prepend) > 0 {
		prefix := makeScalarNodes(cfg.Prepend)
		nodes = append(prefix, nodes...)
	}
	if len(cfg.Append) > 0 {
		suffix := makeScalarNodes(cfg.Append)
		nodes = insertBeforeMatch(nodes, suffix)
	}
	seq.Content = nodes
}

// AddToYAML 直接向配置文件 YAML 的 rules 序列插入一条规则，保留其余字段与注释。
func AddToYAML(body []byte, r Rule, pos Position) ([]byte, error) {
	root, doc, err := parseRootMapping(body)
	if err != nil {
		return nil, err
	}
	seq := ensureRulesSeq(doc)
	node := newRuleScalar(FormatRule(r))
	if pos == PositionAppend {
		seq.Content = insertBeforeMatch(seq.Content, []*yaml.Node{node})
	} else {
		seq.Content = append([]*yaml.Node{node}, seq.Content...)
	}
	return yaml.Marshal(root)
}

// UpdateInYAML 直接在配置文件 YAML 的 rules 序列中替换指定规则文本。
func UpdateInYAML(body []byte, oldRaw string, next Rule) ([]byte, error) {
	root, doc, err := parseRootMapping(body)
	if err != nil {
		return nil, err
	}
	seq := findRulesSeq(doc)
	if seq == nil {
		return nil, errors.New("当前配置中没有 rules 列表，无法直接修改")
	}
	formatted := FormatRule(next)
	for _, item := range seq.Content {
		if item.Kind == yaml.ScalarNode && SameRule(item.Value, oldRaw) {
			item.Value = formatted
			return yaml.Marshal(root)
		}
	}
	return nil, fmt.Errorf("未在当前配置 YAML 中找到规则：%s", oldRaw)
}

// DeleteFromYAML 直接从配置文件 YAML 的 rules 序列中删除匹配规则。
func DeleteFromYAML(body []byte, targetRaw string) ([]byte, error) {
	root, doc, err := parseRootMapping(body)
	if err != nil {
		return nil, err
	}
	seq := findRulesSeq(doc)
	if seq == nil {
		return nil, errors.New("当前配置中没有 rules 列表，无法直接删除")
	}
	for i, item := range seq.Content {
		if item.Kind == yaml.ScalarNode && SameRule(item.Value, targetRaw) {
			seq.Content = append(seq.Content[:i], seq.Content[i+1:]...)
			return yaml.Marshal(root)
		}
	}
	return nil, fmt.Errorf("未在当前配置 YAML 中找到规则：%s", targetRaw)
}

// ExtractRulesFromYAML 从 YAML 正文中按顺序提取 rules 字符串列表。
func ExtractRulesFromYAML(body []byte) ([]string, error) {
	_, doc, err := parseRootMapping(body)
	if err != nil {
		return nil, err
	}
	seq := findRulesSeq(doc)
	if seq == nil {
		return nil, nil
	}
	out := make([]string, 0, len(seq.Content))
	for _, item := range seq.Content {
		if item.Kind == yaml.ScalarNode && strings.TrimSpace(item.Value) != "" {
			out = append(out, strings.TrimSpace(item.Value))
		}
	}
	return out, nil
}

// ExtractPoliciesFromYAML 从 YAML 正文中提取 proxy-groups 名称列表（按原顺序去重）。
func ExtractPoliciesFromYAML(body []byte) []string {
	_, doc, err := parseRootMapping(body)
	if err != nil {
		return nil
	}
	seq := findMappingSeq(doc, "proxy-groups")
	if seq == nil {
		return nil
	}
	seen := make(map[string]bool, len(seq.Content))
	out := make([]string, 0, len(seq.Content))
	for _, item := range seq.Content {
		name := mappingScalar(item, "name")
		if name != "" && !seen[name] {
			seen[name] = true
			out = append(out, name)
		}
	}
	return out
}

// clone 返回 Config 的深拷贝。
func (c Config) clone() Config {
	return Config{
		Prepend:  append([]Rule(nil), c.Prepend...),
		Append:   append([]Rule(nil), c.Append...),
		Replaced: append([]Replacement(nil), c.Replaced...),
		Disabled: append([]string(nil), c.Disabled...),
	}
}

// removeDisabled 从 Disabled 列表中移除与 raw 匹配的条目。
func (c *Config) removeDisabled(raw string) {
	if len(c.Disabled) == 0 {
		return
	}
	keep := c.Disabled[:0]
	for _, d := range c.Disabled {
		if !SameRule(d, raw) {
			keep = append(keep, d)
		}
	}
	c.Disabled = keep
}

// replaceInRuleSlice 在切片中就地替换第一条匹配 oldRaw 的规则。
func replaceInRuleSlice(list []Rule, oldRaw string, next Rule) bool {
	for i := range list {
		if SameRule(FormatRule(list[i]), oldRaw) {
			list[i] = next
			return true
		}
	}
	return false
}

// removeFromRuleSlice 从切片中删除第一条匹配 targetRaw 的规则。
func removeFromRuleSlice(list []Rule, targetRaw string) (bool, []Rule) {
	for i := range list {
		if SameRule(FormatRule(list[i]), targetRaw) {
			next := append([]Rule(nil), list[:i]...)
			next = append(next, list[i+1:]...)
			return true, next
		}
	}
	return false, list
}

// parseRootMapping 解析 YAML 文档并返回根节点与顶层映射节点。
func parseRootMapping(body []byte) (*yaml.Node, *yaml.Node, error) {
	var root yaml.Node
	if err := yaml.Unmarshal(body, &root); err != nil {
		return nil, nil, err
	}
	if root.Kind == yaml.DocumentNode && len(root.Content) > 0 {
		doc := root.Content[0]
		if doc.Kind == yaml.MappingNode {
			return &root, doc, nil
		}
	}
	if root.Kind == yaml.MappingNode {
		return &root, &root, nil
	}
	return nil, nil, errors.New("配置顶层必须是 YAML 映射")
}

// findRulesSeq 查找顶层映射中的 rules 序列节点。
func findRulesSeq(doc *yaml.Node) *yaml.Node {
	return findMappingSeq(doc, "rules")
}

// findMappingSeq 查找顶层映射中指定键的序列节点。
func findMappingSeq(doc *yaml.Node, key string) *yaml.Node {
	for i := 0; i+1 < len(doc.Content); i += 2 {
		if doc.Content[i].Value == key && doc.Content[i+1].Kind == yaml.SequenceNode {
			return doc.Content[i+1]
		}
	}
	return nil
}

// ensureRulesSeq 查找或创建顶层 rules 序列节点。
func ensureRulesSeq(doc *yaml.Node) *yaml.Node {
	if seq := findRulesSeq(doc); seq != nil {
		return seq
	}
	key := &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: "rules"}
	seq := &yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq"}
	doc.Content = append(doc.Content, key, seq)
	return seq
}

// filterAndReplaceNodes 按 Disabled 删除并按 Replaced 原位替换已有规则节点。
func filterAndReplaceNodes(
	src []*yaml.Node, disabled []string, replaced []Replacement,
) []*yaml.Node {
	usedRep := make([]bool, len(replaced))
	out := make([]*yaml.Node, 0, len(src))
	for _, item := range src {
		if item.Kind != yaml.ScalarNode {
			out = append(out, item)
			continue
		}
		if isDisabled(item.Value, disabled) {
			continue
		}
		if repRule, ok := matchReplacement(item.Value, replaced, usedRep); ok {
			out = append(out, newRuleScalar(FormatRule(repRule)))
			continue
		}
		out = append(out, item)
	}
	return out
}

// isDisabled 判断给定规则文本是否在屏蔽列表中。
func isDisabled(raw string, disabled []string) bool {
	for _, d := range disabled {
		if SameRule(raw, d) {
			return true
		}
	}
	return false
}

// matchReplacement 查找并消费第一条匹配 raw 的原位替换规则。
func matchReplacement(raw string, replaced []Replacement, used []bool) (Rule, bool) {
	for i, rep := range replaced {
		if !used[i] && SameRule(raw, rep.Match) {
			used[i] = true
			return rep.Rule, true
		}
	}
	return Rule{}, false
}

// insertBeforeMatch 将额外规则插入到首个 MATCH 规则之前；若无 MATCH 则追加到末尾。
func insertBeforeMatch(base, extra []*yaml.Node) []*yaml.Node {
	matchIdx := -1
	for i, item := range base {
		if item.Kind == yaml.ScalarNode && isMatchRule(item.Value) {
			matchIdx = i
			break
		}
	}
	if matchIdx < 0 {
		return append(base, extra...)
	}
	out := make([]*yaml.Node, 0, len(base)+len(extra))
	out = append(out, base[:matchIdx]...)
	out = append(out, extra...)
	out = append(out, base[matchIdx:]...)
	return out
}

// isMatchRule 判断单行规则文本是否为兜底 MATCH 规则。
func isMatchRule(raw string) bool {
	p, err := ParseRule(raw)
	return err == nil && p.Type == "MATCH"
}

// makeScalarNodes 将规则切片转为 YAML 标量节点切片。
func makeScalarNodes(list []Rule) []*yaml.Node {
	out := make([]*yaml.Node, 0, len(list))
	for _, r := range list {
		out = append(out, newRuleScalar(FormatRule(r)))
	}
	return out
}

// newRuleScalar 构造表示一条规则文本的 YAML 字符串节点。
func newRuleScalar(val string) *yaml.Node {
	return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: val}
}

// mappingScalar 读取映射节点下指定字符串键的值。
func mappingScalar(m *yaml.Node, key string) string {
	if m == nil || m.Kind != yaml.MappingNode {
		return ""
	}
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value == key && m.Content[i+1].Kind == yaml.ScalarNode {
			return strings.TrimSpace(m.Content[i+1].Value)
		}
	}
	return ""
}
