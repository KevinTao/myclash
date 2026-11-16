package app

import (
	"sort"
	"strings"

	"github.com/myclash/myclash/internal/config/uistate"
)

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

// summarizeGroup 由完整成员列表计算组行概览，不受搜索与筛选影响。
func summarizeGroup(nodes []NodeView) GroupStats {
	stats := GroupStats{Total: len(nodes)}
	delaySum, delayCount := 0, 0
	for _, n := range nodes {
		if n.Available {
			stats.Available++
		}
		if n.Available && n.Delay == 0 {
			stats.Untested++
		}
		if !n.Available || n.Delay > attentionDelayMS {
			stats.Attention++
		}
		if n.Available && n.Delay > 0 {
			delaySum += n.Delay
			delayCount++
		}
	}
	if delayCount > 0 {
		stats.AverageDelay = delaySum / delayCount
	}
	return stats
}

// activeGroupName 返回实际生效的活动组：偏好指向的组存在时用它，
// 否则回退第一个组；没有组时返回空串。
func activeGroupName(groups []GroupView, want string) string {
	if want != "" {
		for _, g := range groups {
			if g.Name == want {
				return want
			}
		}
	}
	if len(groups) > 0 {
		return groups[0].Name
	}
	return ""
}

// buildProxiesView 把未过滤的策略组与视图偏好转换成代理页需要的完整快照。
//
// 组成员先按状态、地区与搜索词过滤，再排序；组统计与地区统计始终基于
// 未过滤成员，因此组行概览不会因为搜索而失真。当前选择所在的组永远不会
// 被删除。
func buildProxiesView(groups []GroupView, prefs ProxiesPrefs) ProxiesView {
	return buildProxiesViewWith(groups, prefs, nil)
}

// buildProxiesViewWith 与 buildProxiesView 相同，但允许传入冻结顺序：
// 排序为延时时，测速进行中各组成员沿用测速开始前的顺序，避免卡片跳动。
func buildProxiesViewWith(
	groups []GroupView, prefs ProxiesPrefs, frozen map[string][]string,
) ProxiesView {
	prefs = normalizeProxiesPrefs(prefs)
	active := activeGroupName(groups, prefs.ActiveGroup)
	view := ProxiesView{
		Prefs:       prefs,
		Filter:      prefs.Query,
		ActiveGroup: active,
	}
	view.Regions, view.ActiveNode, view.ActiveDelay, view.ActiveAvailable =
		activeViewDetails(groups, active)
	if active != "" {
		view.Chain = buildChain(groups, active)
		if view.Chain.Terminal.Name != "" {
			view.ActiveDelay = view.Chain.Terminal.Delay
			view.ActiveAvailable = view.Chain.Terminal.Available
		}
	}
	view.Groups = filterGroupViews(groups, active, prefs, frozen)
	view.Total, view.Online, view.AverageDelay = summarizeUniqueNodes(groups)
	return view
}

// activeViewDetails 返回活动组的地区统计与当前成员信息。链路末端会在
// buildProxiesView 中覆盖延时与可用状态。
func activeViewDetails(groups []GroupView, active string) (
	regions []RegionFacet, now string, delay int, available bool,
) {
	regions = []RegionFacet{}
	if active == "" {
		return regions, "", 0, false
	}
	for _, g := range groups {
		if g.Name != active {
			continue
		}
		regions = regionFacets(g.Nodes)
		now = g.Now
		if member, ok := chainMember(&g, g.Now); ok {
			delay, available = member.Delay, member.Available
		}
		break
	}
	return regions, now, delay, available
}

// filterGroupViews 深拷贝组与成员，重算统计，并按作用域过滤排序成员。
// frozen 非空时，出现在冻结表里的组按冻结顺序排列。
func filterGroupViews(
	groups []GroupView, active string, prefs ProxiesPrefs, frozen map[string][]string,
) []GroupView {
	out := make([]GroupView, len(groups))
	for i, g := range groups {
		g.Nodes = append([]NodeView(nil), g.Nodes...)
		g.Stats = summarizeGroup(g.Nodes)
		g.MatchCount = 0
		out[i] = g
	}
	allScope := prefs.Scope == uistate.ProxyScopeAll
	hasQuery := strings.TrimSpace(prefs.Query) != ""
	for i := range out {
		g := &out[i]
		nodes := filterGroupNodes(g.Nodes, g.Name == active, allScope, prefs, g.Name)
		if order, ok := frozen[g.Name]; ok {
			g.Nodes = freezeNodeOrder(nodes, order)
		} else {
			g.Nodes = sortNodes(nodes, prefs.Sort)
		}
		if allScope && hasQuery {
			g.MatchCount = len(g.Nodes)
		}
	}
	return out
}

// captureNodeOrder 记录各组成员在当前排序下的顺序，供测速期间冻结显示。
func captureNodeOrder(groups []GroupView, mode string) map[string][]string {
	out := make(map[string][]string, len(groups))
	for _, g := range groups {
		ordered := sortNodes(g.Nodes, mode)
		names := make([]string, 0, len(ordered))
		for _, n := range ordered {
			names = append(names, n.Name)
		}
		out[g.Name] = names
	}
	return out
}

// freezeNodeOrder 按冻结顺序重排成员；冻结表里没有的成员（测速期间新增）
// 排在末尾，并保持过滤后的原有相对顺序。
func freezeNodeOrder(nodes []NodeView, order []string) []NodeView {
	if len(nodes) < 2 {
		return nodes
	}
	rank := make(map[string]int, len(order))
	for i, name := range order {
		rank[name] = i
	}
	out := append([]NodeView(nil), nodes...)
	sort.SliceStable(out, func(i, j int) bool {
		ri, iok := rank[out[i].Name]
		rj, jok := rank[out[j].Name]
		switch {
		case iok && jok:
			return ri < rj
		case iok:
			return true
		case jok:
			return false
		}
		return false
	})
	return out
}

// filterGroupNodes 按作用域选择过滤规则：本组作用域只过滤活动组，
// 全部作用域过滤所有组；地区筛选只作用于活动组。
func filterGroupNodes(
	nodes []NodeView, active, allScope bool, prefs ProxiesPrefs, group string,
) []NodeView {
	groupMatched := queryMatchesGroup(group, prefs.Query)
	switch {
	case active:
		return filterNodes(nodes, prefs, groupMatched, true)
	case allScope:
		scoped := prefs
		scoped.Region = ""
		return filterNodes(nodes, scoped, groupMatched, false)
	default:
		return nodes
	}
}

// queryMatchesGroup 报告策略组名是否命中搜索词。
func queryMatchesGroup(name, query string) bool {
	needle := strings.ToLower(strings.TrimSpace(query))
	return needle != "" && strings.Contains(strings.ToLower(name), needle)
}

// summarizeUniqueNodes 统计全局唯一节点的总数、可用数与平均延时。
// 同一节点复制进多个组时只计一次，与「全部测速」的去重口径一致。
func summarizeUniqueNodes(groups []GroupView) (total, online, average int) {
	type nodeState struct {
		available bool
		delay     int
	}
	seen := make(map[string]nodeState)
	for _, g := range groups {
		for _, n := range g.Nodes {
			// 嵌套组是选择入口，不是具体出口，不计入唯一节点数。
			if n.GroupType != "" {
				continue
			}
			state, ok := seen[n.Name]
			if !ok {
				seen[n.Name] = nodeState{available: n.Available, delay: n.Delay}
				continue
			}
			state.available = state.available || n.Available
			if state.delay == 0 {
				state.delay = n.Delay
			}
			seen[n.Name] = state
		}
	}
	delaySum, delayCount := 0, 0
	for _, state := range seen {
		if state.available {
			online++
		}
		if state.delay > 0 {
			delaySum += state.delay
			delayCount++
		}
	}
	if delayCount > 0 {
		average = delaySum / delayCount
	}
	return len(seen), online, average
}

// compatRows 把快照重新扁平化为旧列表需要的行；双栏工作台完成后删除。
// testing 为 nil 时不标记测速中的节点。
func compatRows(view ProxiesView, testing func(group, node string) bool) []ProxyRow {
	var rows []ProxyRow
	for _, g := range view.Groups {
		rows = append(rows, ProxyRow{
			Kind: RowGroup, Group: g.Name, Name: g.Name,
			Nodes: g.Stats.Total, Now: g.Now,
		})
		for _, n := range g.Nodes {
			rows = append(rows, ProxyRow{
				Kind: RowNode, Group: g.Name, Name: n.Name,
				Delay: n.Delay, Available: n.Available, Selected: n.Name == g.Now,
				Testing: testing != nil && testing(g.Name, n.Name),
			})
		}
	}
	return rows
}
