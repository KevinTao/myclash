package enhance

import (
	"context"
	"sort"

	"gopkg.in/yaml.v3"

	"github.com/myclash/myclash/internal/errs"
)

// defaultDeleteKeys 是订阅里会与已安装客户端抢端口/控制器的键。
var defaultDeleteKeys = []string{
	"port", "socks-port", "redir-port", "tproxy-port",
	"external-controller", "external-controller-unix", "external-controller-pipe",
	"external-ui", "external-ui-url", "secret",
}

// authoritativeKeys 是界面拥有最终决定权的顶层字段。
var authoritativeKeys = []string{
	"mixed-port", "socks-port", "external-controller", "external-controller-unix",
	"external-controller-pipe", "external-ui", "external-ui-url", "secret",
	"allow-lan", "mode", "log-level", "geox-url",
}

// geoxMirror 是地理数据镜像，避免 GitHub 直连超时。
const geoxMirror = "https://cdn.jsdelivr.net/gh/MetaCubeX/meta-rules-dat@release"

// stageDefaults 覆盖端口、控制器与缺失的默认值，并关闭 TUN。
func stageDefaults(_ context.Context, in *Input) error {
	m := in.doc
	deleteKeys(m, defaultDeleteKeys)
	setValue(m, "mixed-port", in.MixedPort)

	if mappingIndex(m, "mode") < 0 {
		setValue(m, "mode", "rule")
	}
	if mappingIndex(m, "log-level") < 0 {
		setValue(m, "log-level", "info")
	}
	if mappingIndex(m, "allow-lan") < 0 {
		setValue(m, "allow-lan", false)
	}
	if mappingIndex(m, "geox-url") < 0 {
		setValue(m, "geox-url", map[string]any{
			"mmdb":    geoxMirror + "/geoip.metadb",
			"geoip":   geoxMirror + "/geoip.dat",
			"geosite": geoxMirror + "/geosite.dat",
			"asn":     geoxMirror + "/GeoLite2-ASN.mmdb",
		})
	}
	if tun := mappingValue(m, "tun"); tun != nil && tun.Kind == yaml.MappingNode {
		setNested(tun, "enable", false)
	}
	return nil
}

// stageTun 按开关强制 TUN 状态；本切片始终关闭。
func stageTun(_ context.Context, in *Input) error {
	tun := mappingValue(in.doc, "tun")
	if tun == nil || tun.Kind != yaml.MappingNode {
		return nil
	}
	setNested(tun, "enable", in.TUNEnabled)
	return nil
}

// stageDNS 预留给后续 DNS 覆写；当前不修改文档。
func stageDNS(context.Context, *Input) error { return nil }

// stageCaptureAuthoritative 记录界面字段在覆写前的值。
func stageCaptureAuthoritative(_ context.Context, in *Input) error {
	in.authoritative = make(map[string]*yaml.Node, len(authoritativeKeys)+1)
	for _, key := range authoritativeKeys {
		if v := mappingValue(in.doc, key); v != nil {
			in.authoritative[key] = copyNode(v)
		}
	}
	if tun := mappingValue(in.doc, "tun"); tun != nil {
		if v := mappingValue(tun, "enable"); v != nil {
			in.authoritative["tun.enable"] = copyNode(v)
		}
	}
	return nil
}

// stageGlobalMerge 应用全局 Merge。
func stageGlobalMerge(_ context.Context, in *Input) error {
	if len(in.GlobalMerge) == 0 {
		return nil
	}
	return applyMerge(in, in.GlobalMerge)
}

// stageProfileMerge 应用配置级 Merge。
func stageProfileMerge(_ context.Context, in *Input) error {
	if len(in.ProfileMerge) == 0 {
		return nil
	}
	return applyMerge(in, in.ProfileMerge)
}

// applyMerge 解析并合并一段 Merge 正文。
func applyMerge(in *Input, body []byte) error {
	doc, err := parseDocument(body)
	if err != nil {
		return errs.Wrap(errs.KindInvalidConfig, "解析 Merge", err)
	}
	mergeInto(in.doc, doc)
	return nil
}

// stageGlobalScript 执行全局 Script。
func stageGlobalScript(ctx context.Context, in *Input) error {
	return applyScript(ctx, in, in.GlobalScript, "global-script")
}

// stageProfileScript 执行配置级 Script。
func stageProfileScript(ctx context.Context, in *Input) error {
	return applyScript(ctx, in, in.ProfileScript, "profile-script")
}

// applyScript 调用脚本并把返回值写回文档。
func applyScript(ctx context.Context, in *Input, script []byte, stage string) error {
	if len(script) == 0 {
		return nil
	}
	node, err := runScript(ctx, script, in.doc, in.ProfileName, stage)
	if err != nil {
		return err
	}
	in.doc = node
	return nil
}

// stageEnforceAuthoritative 回填界面字段，并记录被覆盖的路径。
func stageEnforceAuthoritative(_ context.Context, in *Input) error {
	for _, key := range authoritativeKeys {
		want := in.authoritative[key]
		if want == nil {
			continue
		}
		cur := mappingValue(in.doc, key)
		if nodeText(cur) != nodeText(want) {
			in.discarded = append(in.discarded, key)
		}
		setValueNode(in.doc, key, copyNode(want))
	}
	if want := in.authoritative["tun.enable"]; want != nil {
		tun := mappingValue(in.doc, "tun")
		if tun == nil || tun.Kind != yaml.MappingNode {
			// 脚本删掉了整个 tun 块：重建后再回填。
			setValue(in.doc, "tun", map[string]any{"enable": false})
			tun = mappingValue(in.doc, "tun")
		}
		cur := mappingValue(tun, "enable")
		if nodeText(cur) != nodeText(want) {
			in.discarded = append(in.discarded, "tun.enable")
		}
		setNestedNode(tun, "enable", copyNode(want))
	}
	sort.Strings(in.discarded)
	in.discarded = uniqueStrings(in.discarded)
	return nil
}

// stageNormalize 规范化 bind-address 与节点兼容字段（如 Hysteria 的标量 alpn）。
func stageNormalize(_ context.Context, in *Input) error {
	if allow := mappingValue(in.doc, "allow-lan"); allow != nil && allow.Value == "true" {
		if mappingIndex(in.doc, "bind-address") < 0 {
			setValue(in.doc, "bind-address", "*")
		}
	}
	normalizeProxiesCompat(in.doc)
	return nil
}

// normalizeProxiesCompat 把部分客户端/旧订阅里写成标量字符串的 alpn 转为单元素序列。
func normalizeProxiesCompat(doc *yaml.Node) {
	proxies := mappingValue(doc, "proxies")
	if proxies == nil || proxies.Kind != yaml.SequenceNode {
		return
	}
	for _, p := range proxies.Content {
		if p == nil || p.Kind != yaml.MappingNode {
			continue
		}
		alpn := mappingValue(p, "alpn")
		if alpn == nil || alpn.Kind != yaml.ScalarNode || alpn.Value == "" {
			continue
		}
		setNestedNode(p, "alpn", &yaml.Node{
			Kind:    yaml.SequenceNode,
			Content: []*yaml.Node{{Kind: yaml.ScalarNode, Tag: "!!str", Value: alpn.Value}},
		})
	}
}

// stageCleanup 移除没有成员的策略组，并级联清理其它组中指向它们的失效引用。
func stageCleanup(_ context.Context, in *Input) error {
	groups := mappingValue(in.doc, "proxy-groups")
	if groups == nil || groups.Kind != yaml.SequenceNode {
		return nil
	}
	for {
		removed := collectEmptyGroups(groups)
		if len(removed) == 0 {
			return nil
		}
		filterGroupsAndRefs(groups, removed)
	}
}

// collectEmptyGroups 收集所有既无 proxies 又无 use 的策略组名称。
func collectEmptyGroups(groups *yaml.Node) map[string]bool {
	var removed map[string]bool
	for _, g := range groups.Content {
		if !emptyGroup(g) {
			continue
		}
		if removed == nil {
			removed = map[string]bool{}
		}
		if name := mappingValue(g, "name"); name != nil && name.Value != "" {
			removed[name.Value] = true
		} else {
			// 无名空组也标记存在以触发剔除，但不写入空键引用。
			removed[""] = true
		}
	}
	return removed
}

// filterGroupsAndRefs 剔除空策略组，并移除剩余组里对已删组名的引用。
func filterGroupsAndRefs(groups *yaml.Node, removed map[string]bool) {
	kept := groups.Content[:0]
	for _, g := range groups.Content {
		if emptyGroup(g) {
			continue
		}
		pruneGroupRefs(g, removed)
		kept = append(kept, g)
	}
	groups.Content = kept
}

// pruneGroupRefs 从策略组的 proxies 列表里剔除已删除组的名称。
func pruneGroupRefs(g *yaml.Node, removed map[string]bool) {
	proxies := mappingValue(g, "proxies")
	if proxies == nil || proxies.Kind != yaml.SequenceNode {
		return
	}
	kept := proxies.Content[:0]
	for _, p := range proxies.Content {
		if p != nil && p.Kind == yaml.ScalarNode && p.Value != "" && removed[p.Value] {
			continue
		}
		kept = append(kept, p)
	}
	proxies.Content = kept
}

// emptyGroup 判断策略组是否既没有 proxies 也没有 use。
func emptyGroup(g *yaml.Node) bool {
	if g == nil || g.Kind != yaml.MappingNode {
		return false
	}
	proxies := mappingValue(g, "proxies")
	use := mappingValue(g, "use")
	return (proxies == nil || len(proxies.Content) == 0) && (use == nil || len(use.Content) == 0)
}

// mappingValue 返回映射中 key 的值；不存在为 nil。
func mappingValue(m *yaml.Node, key string) *yaml.Node {
	if m == nil || m.Kind != yaml.MappingNode {
		return nil
	}
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value == key {
			return m.Content[i+1]
		}
	}
	return nil
}

// setValueNode 设置顶层 key 的节点值。
func setValueNode(m *yaml.Node, key string, val *yaml.Node) {
	if val == nil {
		return
	}
	at := mappingIndex(m, key)
	if at < 0 {
		m.Content = append(m.Content, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: key}, val)
		return
	}
	m.Content[at+1] = val
}

// setNested 设置映射中 key 的标量值。
func setNested(m *yaml.Node, key string, v any) {
	node := &yaml.Node{}
	if err := node.Encode(v); err != nil {
		return
	}
	if node.Kind == yaml.DocumentNode && len(node.Content) > 0 {
		node = node.Content[0]
	}
	setNestedNode(m, key, node)
}

// setNestedNode 设置映射中 key 的节点值。
func setNestedNode(m *yaml.Node, key string, val *yaml.Node) {
	if val == nil {
		return
	}
	at := mappingIndex(m, key)
	if at < 0 {
		m.Content = append(m.Content, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: key}, val)
		return
	}
	m.Content[at+1] = val
}

// uniqueStrings 去重并保持有序。
func uniqueStrings(in []string) []string {
	out := in[:0]
	for i, s := range in {
		if i == 0 || s != in[i-1] {
			out = append(out, s)
		}
	}
	return out
}
