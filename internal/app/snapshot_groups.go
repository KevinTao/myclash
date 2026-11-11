package app

import "strings"

// flattenGroups 把策略组展开成列表行：每个组一行组头，随后是它的成员。
func flattenGroups(groups []GroupView) []ProxyRow {
	total := 0
	for _, g := range groups {
		total += 1 + len(g.Nodes)
	}
	rows := make([]ProxyRow, 0, total)
	for _, g := range groups {
		rows = append(rows, ProxyRow{
			Kind: RowGroup, Group: g.Name, Name: g.Name,
			Nodes: len(g.Nodes), Now: g.Now,
		})
		for _, n := range g.Nodes {
			rows = append(rows, ProxyRow{
				Kind: RowNode, Group: g.Name, Name: n.Name,
				Delay: n.Delay, Available: n.Available, Selected: n.Name == g.Now,
			})
		}
	}
	return rows
}

// 组名命中时保留整组；否则只保留名字命中的节点，且丢弃没有命中的组。
func filterGroups(groups []GroupView, filter string) []GroupView {
	needle := strings.ToLower(strings.TrimSpace(filter))
	if needle == "" {
		return groups
	}

	out := make([]GroupView, 0, len(groups))
	for _, g := range groups {
		if strings.Contains(strings.ToLower(g.Name), needle) {
			out = append(out, g)
			continue
		}
		nodes := make([]NodeView, 0, len(g.Nodes))
		for _, n := range g.Nodes {
			if strings.Contains(strings.ToLower(n.Name), needle) {
				nodes = append(nodes, n)
			}
		}
		if len(nodes) == 0 {
			continue
		}
		g.Nodes = nodes
		out = append(out, g)
	}
	return out
}

// summarizeGroups 计算首页与代理页需要的汇总值。
func summarizeGroups(v *ProxiesView) {
	v.ActiveGroup, v.ActiveNode, v.ActiveDelay = "", "", 0
	v.ActiveAvailable = false
	v.AverageDelay = 0
	v.Online = 0
	v.Total = 0

	delaySum, delayCount := 0, 0
	for _, g := range v.Groups {
		for _, n := range g.Nodes {
			v.Total++
			if n.Available {
				v.Online++
			}
			if n.Delay > 0 {
				delaySum += n.Delay
				delayCount++
			}
		}
		if v.ActiveNode == "" && g.Now != "" {
			v.ActiveGroup, v.ActiveNode = g.Name, g.Now
			for _, n := range g.Nodes {
				if n.Name == g.Now {
					v.ActiveDelay = n.Delay
					v.ActiveAvailable = n.Available
					break
				}
			}
		}
	}
	if delayCount > 0 {
		v.AverageDelay = delaySum / delayCount
	}
}
