package chains

import (
	"fmt"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"
)

// ProxyCandidate 是可参与链式代理编排的节点或策略组候选项。
type ProxyCandidate struct {
	// Name 是节点或策略组名称。
	Name string
	// Type 是协议类型（如 ss、vmess、vless、trojan）或策略组类型（select、url-test 等）。
	Type string
	// IsGroup 表示该候选项是策略组而非具体代理节点。
	IsGroup bool
}

// ExtractCandidatesFromYAML 从配置 YAML 中提取具体代理节点与策略组候选列表。
func ExtractCandidatesFromYAML(body []byte) (proxies []ProxyCandidate, groups []ProxyCandidate) {
	doc, err := parseMappingDoc(body)
	if err != nil {
		return nil, nil
	}
	if seq := mappingValue(doc, "proxies"); seq != nil && seq.Kind == yaml.SequenceNode {
		seen := make(map[string]bool, len(seq.Content))
		for _, item := range seq.Content {
			name := scalarField(item, "name")
			if name == "" || seen[name] {
				continue
			}
			seen[name] = true
			proxies = append(proxies, ProxyCandidate{
				Name: name,
				Type: scalarField(item, "type"),
			})
		}
	}
	if seq := mappingValue(doc, "proxy-groups"); seq != nil && seq.Kind == yaml.SequenceNode {
		seen := make(map[string]bool, len(seq.Content))
		for _, item := range seq.Content {
			name := scalarField(item, "name")
			if name == "" || seen[name] {
				continue
			}
			seen[name] = true
			groups = append(groups, ProxyCandidate{
				Name:    name,
				Type:    scalarField(item, "type"),
				IsGroup: true,
			})
		}
	}
	return proxies, groups
}

// ValidateChainForYAML 结合目标配置 YAML 校验单条链式代理是否可安全注入。
//
// extraNames 允许在校验前包含其他已启用链式节点的名称（支持链上叠链）。
func ValidateChainForYAML(body []byte, ch Chain, extraNames []string) error {
	ch = NormalizeChain(ch)
	if err := ValidateChain(ch); err != nil {
		return err
	}
	doc, err := parseMappingDoc(body)
	if err != nil {
		return fmt.Errorf("解析配置 YAML 失败: %w", err)
	}
	proxyMap := indexNamedMappings(mappingValue(doc, "proxies"))
	groupMap := indexNamedMappings(mappingValue(doc, "proxy-groups"))
	if _, exists := proxyMap[ch.Name]; exists {
		return fmt.Errorf("名称 %q 已与配置中的代理节点重名，请更换名称", ch.Name)
	}
	if _, exists := groupMap[ch.Name]; exists {
		return fmt.Errorf("名称 %q 已与配置中的策略组重名，请更换名称", ch.Name)
	}
	extraSet := make(map[string]bool, len(extraNames))
	for _, n := range extraNames {
		extraSet[n] = true
	}
	// 第 0 跳可为任意代理节点、策略组或其他链式节点。
	entry := ch.Hops[0]
	if _, ok := proxyMap[entry]; !ok {
		if _, gOK := groupMap[entry]; !gOK && !extraSet[entry] {
			return fmt.Errorf("入口跳点 %q 在当前配置中不存在", entry)
		}
	}
	// 后续每一跳必须对应具体代理节点定义，以便克隆并写入 dialer-proxy。
	for i := 1; i < len(ch.Hops); i++ {
		hop := ch.Hops[i]
		if _, ok := proxyMap[hop]; !ok {
			if _, gOK := groupMap[hop]; gOK {
				return fmt.Errorf("第 %d 跳 %q 是策略组，仅第 1 跳（入口）允许使用策略组", i+1, hop)
			}
			return fmt.Errorf("第 %d 跳 %q 在当前配置的代理节点中不存在", i+1, hop)
		}
	}
	for _, g := range ch.Groups {
		if _, ok := groupMap[g]; !ok {
			return fmt.Errorf("目标策略组 %q 在当前配置中不存在", g)
		}
	}
	return nil
}

// ApplyConfigToDoc 将已启用的链式代理注入 yaml.Node 文档的 proxies 与 proxy-groups。
//
// 当某条链引用的跳点在当前配置中缺失（例如切换了不同订阅）时，静默跳过该链，
// 确保不会阻断内核启动；保存链式配置前的严格校验由 ValidateChainForYAML 承担。
func ApplyConfigToDoc(doc *yaml.Node, cfg Config) {
	if doc == nil || doc.Kind != yaml.MappingNode || !cfg.HasEnabled() {
		return
	}
	proxiesSeq := ensureSequence(doc, "proxies")
	groupsSeq := mappingValue(doc, "proxy-groups")

	proxyMap := indexNamedMappings(proxiesSeq)
	groupMap := indexNamedMappings(groupsSeq)
	usedNames := make(map[string]bool, len(proxyMap)+len(groupMap))
	for k := range proxyMap {
		usedNames[k] = true
	}
	for k := range groupMap {
		usedNames[k] = true
	}

	for _, raw := range cfg.Normalize().Chains {
		if !raw.Enabled || ValidateChain(raw) != nil {
			continue
		}
		if usedNames[raw.Name] {
			continue
		}
		if !chainHopsAvailable(raw, proxyMap, groupMap) {
			continue
		}
		prev := raw.Hops[0]
		lastIdx := len(raw.Hops) - 1
		var exitNode *yaml.Node
		for i := 1; i <= lastIdx; i++ {
			src := proxyMap[raw.Hops[i]]
			cloned := cloneYAMLNode(src)
			hopName := raw.Name
			if i < lastIdx {
				hopName = uniqueIntermediateName(raw.Hops[i], raw.Name, i, usedNames)
			}
			setScalarField(cloned, "name", hopName)
			setScalarField(cloned, "dialer-proxy", prev)
			proxiesSeq.Content = append(proxiesSeq.Content, cloned)
			usedNames[hopName] = true
			proxyMap[hopName] = cloned
			prev = hopName
			if i == lastIdx {
				exitNode = cloned
			}
		}
		if exitNode == nil {
			continue
		}
		for _, gName := range raw.Groups {
			if gNode, ok := groupMap[gName]; ok {
				prependGroupProxy(gNode, raw.Name)
			}
		}
	}
}

// chainHopsAvailable 检查链式代理的所有跳点是否均在当前文档中可用。
func chainHopsAvailable(ch Chain, proxyMap, groupMap map[string]*yaml.Node) bool {
	if len(ch.Hops) < MinHops {
		return false
	}
	entry := ch.Hops[0]
	if _, ok := proxyMap[entry]; !ok {
		if _, gOK := groupMap[entry]; !gOK {
			return false
		}
	}
	for i := 1; i < len(ch.Hops); i++ {
		if _, ok := proxyMap[ch.Hops[i]]; !ok {
			return false
		}
	}
	return true
}

// uniqueIntermediateName 为多跳链的中间节点生成不冲突名称。
//
// 原节点名放在最前面，保证首页 3D 地球的地区解析能自动识别中间跳点的地理位置。
func uniqueIntermediateName(hopName, chainName string, step int, used map[string]bool) string {
	base := fmt.Sprintf("%s [%s #%d]", hopName, chainName, step)
	if !used[base] {
		return base
	}
	for n := 2; ; n++ {
		cand := fmt.Sprintf("%s-%d", base, n)
		if !used[cand] {
			return cand
		}
	}
}

// prependGroupProxy 将节点名插入策略组 proxies 列表头部（若尚未存在）。
func prependGroupProxy(groupNode *yaml.Node, proxyName string) {
	if groupNode == nil || groupNode.Kind != yaml.MappingNode {
		return
	}
	seq := mappingValue(groupNode, "proxies")
	if seq == nil || seq.ShortTag() == "!!null" {
		seq = ensureSequence(groupNode, "proxies")
	}
	if seq.Kind != yaml.SequenceNode {
		return
	}
	for _, item := range seq.Content {
		if item.Kind == yaml.ScalarNode && item.Value == proxyName {
			return
		}
	}
	node := &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: proxyName}
	seq.Content = slices.Insert(seq.Content, 0, node)
}

// parseMappingDoc 解析 YAML 正文并要求顶层节点为映射。
func parseMappingDoc(body []byte) (*yaml.Node, error) {
	var doc yaml.Node
	if err := yaml.Unmarshal(body, &doc); err != nil {
		return nil, err
	}
	if doc.Kind == yaml.DocumentNode && len(doc.Content) > 0 {
		doc = *doc.Content[0]
	}
	if doc.Kind != yaml.MappingNode {
		return nil, fmt.Errorf("顶层必须是映射")
	}
	return &doc, nil
}

// mappingIndex 返回映射节点中指定键的下标，不存在时返回 -1。
func mappingIndex(m *yaml.Node, key string) int {
	if m == nil || m.Kind != yaml.MappingNode {
		return -1
	}
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value == key {
			return i
		}
	}
	return -1
}

// mappingValue 返回映射节点中指定键对应的值节点，不存在时返回 nil。
func mappingValue(m *yaml.Node, key string) *yaml.Node {
	at := mappingIndex(m, key)
	if at < 0 {
		return nil
	}
	return m.Content[at+1]
}

// ensureSequence 确保映射节点中的 key 对应一个序列节点，缺失时自动创建。
func ensureSequence(m *yaml.Node, key string) *yaml.Node {
	at := mappingIndex(m, key)
	if at >= 0 && m.Content[at+1].Kind == yaml.SequenceNode {
		return m.Content[at+1]
	}
	seq := &yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq"}
	if at < 0 {
		m.Content = append(m.Content,
			&yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: key}, seq)
	} else {
		m.Content[at+1] = seq
	}
	return seq
}

// indexNamedMappings 按 name 字段为序列中的映射节点建立索引。
func indexNamedMappings(seq *yaml.Node) map[string]*yaml.Node {
	out := make(map[string]*yaml.Node)
	if seq == nil || seq.Kind != yaml.SequenceNode {
		return out
	}
	for _, item := range seq.Content {
		if item == nil || item.Kind != yaml.MappingNode {
			continue
		}
		if name := scalarField(item, "name"); name != "" {
			out[name] = item
		}
	}
	return out
}

// scalarField 读取映射节点中指定标量键的去空白文本值。
func scalarField(m *yaml.Node, key string) string {
	v := mappingValue(m, key)
	if v == nil || v.Kind != yaml.ScalarNode {
		return ""
	}
	return strings.TrimSpace(v.Value)
}

// setScalarField 写入或覆写映射节点中指定键的字符串标量值。
func setScalarField(m *yaml.Node, key, value string) {
	if m == nil || m.Kind != yaml.MappingNode {
		return
	}
	val := &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: value}
	at := mappingIndex(m, key)
	if at < 0 {
		m.Content = append(m.Content,
			&yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: key}, val)
		return
	}
	m.Content[at+1] = val
}

// cloneYAMLNode 递归深拷贝 yaml.Node 节点树，避免修改原节点。
func cloneYAMLNode(src *yaml.Node) *yaml.Node {
	if src == nil {
		return nil
	}
	cp := *src
	if len(src.Content) > 0 {
		cp.Content = make([]*yaml.Node, len(src.Content))
		for i, child := range src.Content {
			cp.Content[i] = cloneYAMLNode(child)
		}
	}
	return &cp
}
