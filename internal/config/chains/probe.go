package chains

import (
	"errors"
	"fmt"
	"strings"

	"gopkg.in/yaml.v3"
)

// ProbePlan 包含代理配置、独立编译的草稿节点和按流向排列的探测目标。
type ProbePlan struct {
	// Base 是订阅的代理、策略组和 provider 定义。
	Base []byte
	// Nodes 是草稿生成的中转和出口定义，单独解析以避免被入口组隐式收录。
	Nodes []byte
	// Targets 指向各段的实际拨号节点，包括未克隆的入口。
	Targets []string
}

// ValidateProbeHops 检查不依赖名称、启用状态和策略组的草稿跳点。
func ValidateProbeHops(hops []string) error {
	if len(hops) < MinHops || len(hops) > MaxHops {
		return fmt.Errorf("测速需要 %d 至 %d 个跳点", MinHops, MaxHops)
	}
	seen := make(map[string]bool, len(hops))
	for _, hop := range hops {
		name := strings.TrimSpace(hop)
		if name == "" {
			return errors.New("请选择所有跳点")
		}
		if seen[name] {
			return fmt.Errorf("链路中存在重复跳点 %q", name)
		}
		seen[name] = true
	}
	return nil
}

// BuildProbePlan 用与保存相同的拨号链生成逻辑编译独立草稿。
func BuildProbePlan(doc *yaml.Node, saved Config, oldName string, hops []string) (ProbePlan, error) {
	if err := ValidateProbeHops(hops); err != nil {
		return ProbePlan{}, err
	}
	// 移除正在编辑的旧定义，避免测速时误走旧链或经入口绕回旧链。
	base, _ := saved.Delete(oldName)
	if err := ApplyConfigToDoc(doc, base, ""); err != nil {
		return ProbePlan{}, err
	}

	proxies := indexNamedMappings(mappingValue(doc, "proxies"))
	groups := indexNamedMappings(mappingValue(doc, "proxy-groups"))
	used := make(map[string]bool, len(proxies)+len(groups))
	for name := range proxies {
		used[name] = true
	}
	for name := range groups {
		used[name] = true
	}
	name := "__myclash_probe"
	for i := 2; used[name]; i++ {
		name = fmt.Sprintf("__myclash_probe_%d", i)
	}
	ch := NormalizeChain(Chain{Name: name, Enabled: true, Hops: hops})
	if err := validateChainNodes(ch, proxies, groups, nil); err != nil {
		return ProbePlan{}, err
	}
	draft := &yaml.Node{Kind: yaml.SequenceNode}
	targets := injectChain(ch, draft, proxies, used)
	var resolved []map[string]any
	if err := draft.Decode(&resolved); err != nil {
		return ProbePlan{}, err
	}
	nodes, err := yaml.Marshal(resolved)
	if err != nil {
		return ProbePlan{}, err
	}

	root := make(map[string]any)
	for _, key := range []string{"proxies", "proxy-groups", "proxy-providers", "hosts", "ipv6"} {
		if value := mappingValue(doc, key); value != nil {
			var decoded any
			if err := value.Decode(&decoded); err != nil {
				return ProbePlan{}, err
			}
			root[key] = decoded
		}
	}
	data, err := yaml.Marshal(root)
	return ProbePlan{Base: data, Nodes: nodes, Targets: targets}, err
}
