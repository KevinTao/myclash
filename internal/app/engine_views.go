package app

import (
	"context"
	"strings"

	"github.com/myclash/myclash/internal/config/chains"
	"github.com/myclash/myclash/internal/config/rules"
	"github.com/myclash/myclash/internal/mihomo/client"
)

// 说明：内核代理表到界面策略组的投影与分类判断。

// groupViews 把内核返回的代理表转换成界面要画的策略组与节点。
//
// 内置出口（DIRECT、REJECT 等）不作为组展示；成员名在同一组内保持内核顺序。
func groupViews(proxies map[string]client.Proxy) ([]GroupView, int) {
	names := make([]string, 0, len(proxies))
	for name := range proxies {
		names = append(names, name)
	}
	sortStrings(names)

	var groups []GroupView
	nodes := 0
	for _, name := range names {
		p := proxies[name]
		if !groupTypes[toLower(p.Type)] || rules.IsFollowSelector(name) {
			continue
		}
		members := make([]NodeView, 0, len(p.All))
		for _, member := range p.All {
			if builtinOutbound(member) || rules.IsFollowSelector(member) {
				continue
			}
			delay := 0
			available := true
			groupType := ""
			protocol := ""
			if mp, ok := proxies[member]; ok {
				delay = mp.LastDelay()
				available = mp.Alive || delay > 0
				if groupTypes[toLower(mp.Type)] {
					groupType = mp.Type
				} else {
					protocol = protocolShort(mp.Type)
				}
			}
			members = append(members, NodeView{
				Name: member, Delay: delay, Available: available, GroupType: groupType,
				Protocol: protocol, Region: parseRegion(member),
			})
		}
		groups = append(groups, GroupView{
			Name: name, Type: p.Type, Now: p.Now, Nodes: members,
			Selectable: selectableGroupType(p.Type), Stats: summarizeGroup(members),
		})
		nodes += len(members)
	}
	return groups, nodes
}

// proxyRouteNodes 汇总独立和订阅节点的中转关系，供地球在代理页过滤后仍能解析航线。
func proxyRouteNodes(
	ctx context.Context, cli kernelClient, proxies map[string]client.Proxy, groups []GroupView,
) map[string]ProxyRouteNode {
	nodes := make(map[string]ProxyRouteNode, len(proxies))
	add := func(name string, proxy client.Proxy) {
		if name == "" || builtinOutbound(name) || groupTypes[toLower(proxy.Type)] {
			return
		}
		switch strings.ToLower(proxy.Type) {
		case "direct", "reject", "rejectdrop", "pass", "compatible":
			return
		}
		nodes[name] = ProxyRouteNode{Region: parseRegion(name), DialerProxy: proxy.DialerProxy}
	}
	for name, proxy := range proxies {
		add(name, proxy)
	}
	missing := make(map[string]struct{})
	for _, group := range groups {
		for _, member := range group.Nodes {
			if _, ok := proxies[member.Name]; !ok {
				missing[member.Name] = struct{}{}
			}
		}
	}
	if len(missing) == 0 {
		return nodes
	}
	var providerNodes map[string]client.Proxy
	if providers, ok := cli.(interface {
		ProxyProviderNodes(context.Context) (map[string]client.Proxy, error)
	}); ok {
		// 订阅端点不可用时仍保留已知的成员名称与地区。
		providerNodes, _ = providers.ProxyProviderNodes(ctx)
	}
	for name := range missing {
		add(name, providerNodes[name])
	}
	return nodes
}

// applyChainRouteRegions 为链式出口与全部中间跳点补充原跳点的名称与地区信息。
//
// 无论链式节点是自定义名（如「办公专线」）还是包含多个地区名（如「香港-洛杉矶」），
// 出口节点与带 `[链名 #i]` 后缀的中间节点都以原跳点名解析坐标，完整绘制多跳航线。
func applyChainRouteRegions(nodes map[string]ProxyRouteNode, cfg chains.Config) {
	if len(nodes) == 0 || !cfg.HasEnabled() {
		return
	}
	for _, ch := range cfg.Chains {
		if !ch.Enabled || len(ch.Hops) < chains.MinHops {
			continue
		}
		curName := ch.Name
		for i := len(ch.Hops) - 1; i >= 1 && curName != ""; i-- {
			rn, ok := nodes[curName]
			if !ok {
				break
			}
			hopName := ch.Hops[i]
			rn.GeoName = hopName
			rn.Region = parseRegion(hopName)
			nodes[curName] = rn
			curName = rn.DialerProxy
		}
	}
}

// sortStrings 排序字符串切片（就地）。

// sortStrings 排序字符串切片（就地）。
func sortStrings(list []string) {
	for i := 1; i < len(list); i++ {
		for j := i; j > 0 && list[j] < list[j-1]; j-- {
			list[j], list[j-1] = list[j-1], list[j]
		}
	}
}

// toLower 把 ASCII 大写转小写，够用于比较内核的类型名。

// toLower 把 ASCII 大写转小写，够用于比较内核的类型名。
func toLower(s string) string {
	out := []byte(s)
	for i, c := range out {
		if c >= 'A' && c <= 'Z' {
			out[i] = c + ('a' - 'A')
		}
	}
	return string(out)
}

// builtinOutbound 判断是否是内核内置出口，这类成员不作为可选节点。

// builtinOutbound 判断是否是内核内置出口，这类成员不作为可选节点。
func builtinOutbound(name string) bool {
	switch name {
	case "DIRECT", "REJECT", "REJECT-DROP", "PASS", "PASS-RULE", "COMPATIBLE":
		return true
	}
	return false
}

// selectableGroupType 报告该类型的策略组是否允许手动选择成员。
//
// 内核只有 Selector、Fallback、URLTest 实现 SelectAble；URLTest 属于自动
// 测速组，按规格 FR-013 必须只读，因此最终只有 Selector 与 Fallback 可选。

// selectableGroupType 报告该类型的策略组是否允许手动选择成员。
//
// 内核只有 Selector、Fallback、URLTest 实现 SelectAble；URLTest 属于自动
// 测速组，按规格 FR-013 必须只读，因此最终只有 Selector 与 Fallback 可选。
func selectableGroupType(typ string) bool {
	switch toLower(typ) {
	case "selector", "fallback":
		return true
	}
	return false
}

// findGroup 按名称查找策略组。

// findGroup 按名称查找策略组。
func findGroup(groups []GroupView, name string) (GroupView, bool) {
	for _, g := range groups {
		if g.Name == name {
			return g, true
		}
	}
	return GroupView{}, false
}
