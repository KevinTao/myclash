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
	// References 是该跳点依赖的拨号代理或组成员，用于检查链路循环。
	References []string
}

// ExtractCandidatesFromYAML 从配置 YAML 中提取具体代理节点与策略组候选列表。
func ExtractCandidatesFromYAML(body []byte) (proxies []ProxyCandidate, groups []ProxyCandidate) {
	doc, err := parseMappingDoc(body)
	if err != nil {
		return nil, nil
	}
	return CandidatesFromDoc(doc)
}

// CandidatesFromDoc 提取链路注入前的具体节点和策略组。
func CandidatesFromDoc(doc *yaml.Node) (proxies []ProxyCandidate, groups []ProxyCandidate) {
	if seq := mappingValue(doc, "proxies"); seq != nil && seq.Kind == yaml.SequenceNode {
		seen := make(map[string]bool, len(seq.Content))
		for _, item := range seq.Content {
			name := scalarField(item, "name")
			if name == "" || seen[name] {
				continue
			}
			seen[name] = true
			proxies = append(proxies, ProxyCandidate{
				Name:       name,
				Type:       scalarField(item, "type"),
				References: chainReferences(item),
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
				Name:       name,
				Type:       scalarField(item, "type"),
				IsGroup:    true,
				References: chainReferences(item),
			})
		}
	}
	return proxies, groups
}

// ReachableFrom 返回入口及其依赖的节点，供检查注入该链是否会让入口绕回自身。
func ReachableFrom(entry string, references func(string) []string) map[string]bool {
	seen := make(map[string]bool)
	if entry == "" {
		return seen
	}
	pending := []string{entry}
	for len(pending) > 0 {
		name := pending[len(pending)-1]
		pending = pending[:len(pending)-1]
		if seen[name] {
			continue
		}
		seen[name] = true
		pending = append(pending, references(name)...)
	}
	return seen
}

// chainReferences 提取节点的拨号依赖及策略组声明的静态成员。
func chainReferences(node *yaml.Node) []string {
	var refs []string
	if dialer := scalarField(node, "dialer-proxy"); dialer != "" {
		refs = append(refs, dialer)
	}
	if members := mappingValue(node, "proxies"); members != nil && members.Kind == yaml.SequenceNode {
		for _, member := range members.Content {
			if member.Kind == yaml.ScalarNode && member.Value != "" {
				refs = append(refs, member.Value)
			}
		}
	}
	return refs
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
	return validateChainNodes(ch, proxyMap, groupMap, extraNames)
}

// validateChainNodes 根据注入位置已可见的节点和策略组校验链路引用。
func validateChainNodes(
	ch Chain, proxyMap, groupMap map[string]*yaml.Node, extraNames []string,
) error {
	if _, exists := proxyMap[ch.Name]; exists {
		return fmt.Errorf("名称 %q 已与配置中的代理节点重名，请更换名称", ch.Name)
	}
	if _, exists := groupMap[ch.Name]; exists {
		return fmt.Errorf("名称 %q 已与配置中的策略组重名，请更换名称", ch.Name)
	}
	// 第 0 跳可为任意代理节点、策略组或其他链式节点。
	entry := ch.Hops[0]
	if _, ok := proxyMap[entry]; !ok {
		if _, gOK := groupMap[entry]; !gOK && !slices.Contains(extraNames, entry) {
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
	if group := chainInjectionLoop(ch, proxyMap, groupMap); group != "" {
		return fmt.Errorf("入口 %q 依赖策略组 %q，将链路加入该组会产生循环", entry, group)
	}
	return nil
}

// chainInjectionLoop 查找无法安全加入链路的第一个目标组。
func chainInjectionLoop(ch Chain, proxies, groups map[string]*yaml.Node) string {
	if len(ch.Groups) == 0 {
		return ""
	}
	reachable := ReachableFrom(ch.Hops[0], func(name string) []string {
		if group := groups[name]; group != nil {
			return chainReferences(group)
		}
		return chainReferences(proxies[name])
	})
	for _, group := range ch.Groups {
		if reachable[group] {
			return group
		}
	}
	return ""
}

// ApplyConfigToDoc 将已启用的链式代理注入 yaml.Node 文档的 proxies 与 proxy-groups。
//
// 当某条链引用的跳点在当前配置中缺失（例如切换了不同订阅）时，静默跳过该链，
// 保存时 validateName 指向正在编辑的链，该链的缺失跳点、重名或缺失策略组会返回错误。
func ApplyConfigToDoc(doc *yaml.Node, cfg Config, validateName string) error {
	if doc == nil || doc.Kind != yaml.MappingNode || (!cfg.HasEnabled() && validateName == "") {
		return nil
	}
	proxiesSeq := mappingValue(doc, "proxies")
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

	for _, ch := range cfg.Normalize().Chains {
		apply, err := canApplyChain(ch, ch.Name == validateName, proxyMap, groupMap)
		if err != nil {
			return err
		}
		if apply {
			injectChain(ch, proxiesSeq, proxyMap, usedNames)
			for _, group := range ch.Groups {
				if node := groupMap[group]; node != nil {
					appendGroupProxy(node, ch.Name)
				}
			}
		}
	}
	return nil
}

// canApplyChain 在保存指定链时报告具体错误，普通订阅切换时跳过无法应用的链。
func canApplyChain(ch Chain, strict bool, proxies, groups map[string]*yaml.Node) (bool, error) {
	if strict {
		if err := ValidateChain(ch); err != nil {
			return false, err
		}
		if !ch.Enabled {
			return false, nil
		}
		return true, validateChainNodes(ch, proxies, groups, nil)
	}
	if !ch.Enabled || proxies[ch.Name] != nil || groups[ch.Name] != nil {
		return false, nil
	}
	return ValidateChain(ch) == nil && chainHopsAvailable(ch, proxies, groups) &&
		chainInjectionLoop(ch, proxies, groups) == "", nil
}

// injectChain 克隆每个出口并写入 dialer-proxy，将新节点登记到后续链可引用的节点表。
func injectChain(ch Chain, seq *yaml.Node, proxies map[string]*yaml.Node, used map[string]bool) []string {
	prev := ch.Hops[0]
	targets := []string{prev}
	for i := 1; i < len(ch.Hops); i++ {
		cloned := cloneYAMLNode(proxies[ch.Hops[i]])
		name := ch.Name
		if i < len(ch.Hops)-1 {
			name = uniqueIntermediateName(ch.Hops[i], ch.Name, i, used)
		}
		setScalarField(cloned, "name", name)
		setScalarField(cloned, "dialer-proxy", prev)
		seq.Content = append(seq.Content, cloned)
		proxies[name] = cloned
		used[name] = true
		prev = name
		targets = append(targets, name)
	}
	return targets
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

// appendGroupProxy 让链路成为组内可选节点，同时保留原有成员的顺序。
func appendGroupProxy(groupNode *yaml.Node, proxyName string) {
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
	seq.Content = append(seq.Content, node)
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
