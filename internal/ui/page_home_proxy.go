package ui

import (
	"fmt"
	"slices"
	"strings"

	mygoui "github.com/egoist/mygo/ui"
	ggbutton "github.com/kevintao/goglass/components/button"
	ggcard "github.com/kevintao/goglass/components/card"
	ggroute "github.com/kevintao/goglass/components/route"
	ggtheme "github.com/kevintao/goglass/theme"

	"github.com/myclash/myclash/internal/app"
	"github.com/myclash/myclash/internal/ui/icons"
	"github.com/myclash/myclash/internal/ui/theme"
	"github.com/myclash/myclash/internal/ui/widget"
	"github.com/myclash/myclash/locales"
)

// homeActiveRoute 描述首页当前策略组所选成员解析后的真实出口信息。
type homeActiveRoute struct {
	// Terminal 是沿嵌套策略组下钻后的末端具体节点。
	Terminal app.NodeView
	// HasTerminal 表示已解析到具体落地节点。
	HasTerminal bool
	// NestedGroups 记录起始策略组之后经过的嵌套策略组名。
	NestedGroups []string
	// RelayHops 记录链式代理（dialer-proxy）按流量流向排列的跳点：入口 -> ... -> 落地。
	// 长度 >= 2 时表示多跳链式出口。
	RelayHops []string
	// RelayHopViews 是与 RelayHops 一一对应的具体节点视图，用于展示各跳协议与延迟。
	RelayHopViews []app.NodeView
	// Loop 表示解析过程中检测到循环引用。
	Loop bool
}

// homeProxyHealthRow 在「代理控制」标题右侧展示全局节点可用率、平均延迟或测速进度；
// 点击可直达代理页。无节点数据时省略。
func (s *Shell) homeProxyHealthRow(c *mygoui.Context, snap app.Snapshot, p theme.Palette, gt ggtheme.Theme) {
	px := snap.Proxies
	if px.Testing.Testing && px.Testing.Total > 0 {
		text := fmt.Sprintf("测速 %d/%d", px.Testing.Done, px.Testing.Total)
		tip := fmt.Sprintf("正在测试全部节点延迟（%d / %d）", px.Testing.Done, px.Testing.Total)
		homeProxyHealthPill(c, text, tip, p.Accent, gt.MutedText, func() {
			s.Navigate("/proxies")
		})
		return
	}
	if px.Total <= 0 {
		return
	}
	text := fmt.Sprintf("可用 %d/%d", px.Online, px.Total)
	tip := fmt.Sprintf("全局节点可用 %d / %d（点击前往代理页）", px.Online, px.Total)
	if px.AverageDelay > 0 {
		text += fmt.Sprintf(" · %d ms", px.AverageDelay)
		tip = fmt.Sprintf("全局节点可用 %d / %d，平均延迟 %d ms（点击前往代理页）",
			px.Online, px.Total, px.AverageDelay)
	}
	dotColor, textColor := homeProxyHealthColors(px.Online, px.Total, px.AverageDelay, p, gt)
	homeProxyHealthPill(c, text, tip, dotColor, textColor, func() {
		s.Navigate("/proxies")
	})
}

// homeProxyHealthPill 绘制代理控制卡片标题右侧的可点击健康度摘要。
func homeProxyHealthPill(
	c *mygoui.Context, text, tooltip string, dotColor, textColor mygoui.Color, onClick func(),
) {
	el := mygoui.Row(c).
		Gap(5).
		Padding(1, 5).
		Radius(6).
		AlignItems(mygoui.Center).
		Shrink(1).
		MinWidth(0).
		Cursor(mygoui.CursorPointer).
		Tooltip(tooltip).
		Label(text).
		Role(mygoui.RoleButton).
		Children(func() {
			mygoui.Box(c).Size(6, 6).Radius(3).Shrink(0).Background(dotColor)
			mygoui.Text(c, text).
				FontSize(theme.TextMicro).
				FontWeight(500).
				TextColor(textColor).
				SingleLine().
				Shrink(1).
				MinWidth(0).
				Ellipsis("…")
		})
	if el.Clicked() && onClick != nil {
		onClick()
	}
}

// homeProxyHealthColors 按全局可用比例与平均延迟返回健康状态点与文字颜色。
func homeProxyHealthColors(
	online, total, avgDelay int, p theme.Palette, gt ggtheme.Theme,
) (dot, text mygoui.Color) {
	switch {
	case online <= 0:
		return p.Red, p.RedText
	case online*2 < total || avgDelay > 300:
		return p.Orange, p.OrangeText
	default:
		return p.Green, gt.MutedText
	}
}

// homeNodeMicroBadge 绘制节点信息旁的紧凑微标签（如协议名、链式跳数）。
func homeNodeMicroBadge(
	c *mygoui.Context, text, tooltip string, fg, bg mygoui.Color,
) {
	el := mygoui.Row(c).
		Padding(1, 5).
		Radius(4).
		Shrink(0).
		Background(bg).
		AlignItems(mygoui.Center).
		Children(func() {
			mygoui.Text(c, text).
				FontSize(9.5).
				FontWeight(600).
				TextColor(fg).
				SingleLine()
		})
	if tooltip != "" {
		el.Tooltip(tooltip)
	}
}

// resolveHomeActiveRoute 从首页当前策略组与选中成员出发，下钻嵌套策略组并追踪
// dialer-proxy 链式代理跳点，得到真实落地节点与完整路径。
func resolveHomeActiveRoute(snap app.Snapshot, group app.GroupView, selected string) homeActiveRoute {
	var route homeActiveRoute
	if selected == "" {
		return route
	}
	groups := homeProxyGroups(snap)
	groupByName := make(map[string]app.GroupView, len(groups))
	for _, g := range groups {
		groupByName[g.Name] = g
	}

	const maxHops = 8
	visitedGroups := map[string]bool{group.Name: true}
	curGroup := group
	curName := selected

	for step := 0; step < maxHops; step++ {
		member, ok := findGroupNode(curGroup, curName)
		if !ok {
			break
		}
		if member.GroupType == "" {
			route.Terminal = member
			route.HasTerminal = true
			break
		}
		route.NestedGroups = append(route.NestedGroups, member.Name)
		if visitedGroups[member.Name] {
			route.Loop = true
			break
		}
		visitedGroups[member.Name] = true
		nextGroup, ok := groupByName[member.Name]
		if !ok || nextGroup.Now == "" {
			break
		}
		curGroup = nextGroup
		curName = nextGroup.Now
	}

	if route.HasTerminal && len(snap.Proxies.RouteNodes) > 0 {
		rawHops := resolveRelayHops(route.Terminal.Name, snap.Proxies.RouteNodes, groupByName, maxHops)
		if len(rawHops) >= 2 {
			route.RelayHops = make([]string, len(rawHops))
			for i, raw := range rawHops {
				route.RelayHops[i] = relayHopDisplayName(raw, snap.Proxies.RouteNodes)
			}
			route.RelayHopViews = resolveRelayHopViews(rawHops, snap.Proxies.RouteNodes, groups, route.Terminal)
		}
	}
	return route
}

// relayHopDisplayName 返回跳点用于展示的真实节点名；自定义链式出口与中间克隆节点优先使用 GeoName。
func relayHopDisplayName(raw string, routeNodes map[string]app.ProxyRouteNode) string {
	if rn, ok := routeNodes[raw]; ok && rn.GeoName != "" {
		return rn.GeoName
	}
	return raw
}

// resolveRelayHopViews 将链式跳点名映射为完整的 NodeView（保留协议、延迟与可用性），
// 并把自定义链式节点与中间克隆节点的展示名还原为原跳点名。
func resolveRelayHopViews(
	rawHops []string, routeNodes map[string]app.ProxyRouteNode, groups []app.GroupView, terminal app.NodeView,
) []app.NodeView {
	nodeByName := make(map[string]app.NodeView, len(rawHops)*2)
	for _, g := range groups {
		for _, n := range g.Nodes {
			if n.GroupType != "" {
				continue
			}
			if _, exists := nodeByName[n.Name]; !exists {
				nodeByName[n.Name] = n
			}
		}
	}
	if terminal.Name != "" {
		nodeByName[terminal.Name] = terminal
	}
	views := make([]app.NodeView, len(rawHops))
	for i, raw := range rawHops {
		display := relayHopDisplayName(raw, routeNodes)
		var nv app.NodeView
		switch {
		case i == len(rawHops)-1 && terminal.Name == raw:
			nv = terminal
		case nodeByName[raw].Name != "":
			nv = nodeByName[raw]
		case nodeByName[display].Name != "":
			nv = nodeByName[display]
		default:
			nv = app.NodeView{Name: display, Available: true}
		}
		nv.Name = display
		views[i] = nv
	}
	return views
}

// resolveRelayHops 沿 RouteNodes.DialerProxy 回溯链式代理跳点，返回按流量流向排列的节点列表。
func resolveRelayHops(
	terminal string, routeNodes map[string]app.ProxyRouteNode, groupByName map[string]app.GroupView, maxHops int,
) []string {
	hops := []string{terminal}
	visited := map[string]bool{terminal: true}
	cur := terminal
	for step := 0; step < maxHops; step++ {
		rn, ok := routeNodes[cur]
		if !ok || rn.DialerProxy == "" {
			break
		}
		next := resolveHopTarget(rn.DialerProxy, groupByName, maxHops)
		if next == "" || next == "DIRECT" || next == "COMPATIBLE" || visited[next] {
			break
		}
		visited[next] = true
		hops = append(hops, next)
		cur = next
	}
	if len(hops) < 2 {
		return nil
	}
	slices.Reverse(hops)
	return hops
}

// resolveHopTarget 若 dialer-proxy 指向策略组，则沿 Now 下钻到具体节点名。
func resolveHopTarget(name string, groupByName map[string]app.GroupView, maxHops int) string {
	visited := make(map[string]bool, 4)
	cur := name
	for step := 0; step < maxHops; step++ {
		g, ok := groupByName[cur]
		if !ok {
			return cur
		}
		if visited[cur] || g.Now == "" {
			return ""
		}
		visited[cur] = true
		cur = g.Now
	}
	return ""
}

// findGroupNode 在策略组内按名称查找成员。
func findGroupNode(group app.GroupView, name string) (app.NodeView, bool) {
	for _, n := range group.Nodes {
		if n.Name == name {
			return n, true
		}
	}
	return app.NodeView{}, false
}

// homeActiveRouteTooltip 构造当前出口节点的悬停路径说明。
func homeActiveRouteTooltip(groupName, selected string, route homeActiveRoute) string {
	var parts []string
	if len(route.NestedGroups) > 0 {
		chain := make([]string, 0, len(route.NestedGroups)+2)
		chain = append(chain, groupName)
		chain = append(chain, route.NestedGroups...)
		if route.HasTerminal {
			chain = append(chain, route.Terminal.Name)
		}
		parts = append(parts, "策略链路："+strings.Join(chain, " › "))
	} else if selected != "" {
		parts = append(parts, "当前节点："+selected)
	}
	if len(route.RelayHops) >= 2 {
		parts = append(parts, "链式路径："+strings.Join(route.RelayHops, " → "))
	}
	if route.HasTerminal && route.Terminal.Protocol != "" {
		parts = append(parts, "协议："+route.Terminal.Protocol)
	}
	return strings.Join(parts, "\n")
}

// homeRouteCard 绘制独立的「代理链路」卡片：标题栏展示当前策略组、链式跳数、测速与切换节点入口，
// 正文使用 goglass/route 展示从本地所在地一步步连接至代理节点的完整路径。
func (s *Shell) homeRouteCard(
	c *mygoui.Context, snap app.Snapshot, p theme.Palette, dir ggroute.Orientation,
) ggcard.Card {
	gt := ggtheme.Resolve(c)
	group, hasGroup := s.homeGroupView(snap)
	node := ""
	readonly := false
	groupLabel := "代理组：—"
	var route homeActiveRoute
	if hasGroup {
		_, readonly = groupKind(group.Type)
		node = s.homeNodeName(group)
		groupLabel = fmt.Sprintf("代理组：%s", group.Name)
		route = resolveHomeActiveRoute(snap, group, node)
	}

	nodes, edges := buildHomeRouteNodes(snap, group, hasGroup, node, route, p)
	// 链路卡的流光会请求整窗以显示器刷新率连续绘制，只在接管过渡期间启用。
	animateRoute := s.homeConnectProgress > 0 && s.homeConnectProgress < 1 && !s.pageMotion.leaving && c.WindowActive() && !s.reduceMotion(c, snap)
	accent := p.Accent
	if strings.EqualFold(snap.Run.Mode, "direct") {
		accent = p.Green
	} else if len(route.RelayHops) >= 2 {
		accent = p.Purple
	}

	return homeCard(c, p, accent,
		ggcard.Small(true),
		ggcard.Content(func() {
			mygoui.Column(c).Gap(6).Children(func() {
				mygoui.Row(c).Height(24).Gap(6).AlignItems(mygoui.Center).MinWidth(0).Children(func() {
					mygoui.Text(c, "代理链路").
						FontSize(theme.TextRow).
						FontWeight(600).
						TextColor(gt.Foreground).
						SingleLine().
						Shrink(0)
					mygoui.Text(c, groupLabel).
						FontSize(theme.TextMicro).
						TextColor(gt.MutedText).
						SingleLine().
						Shrink(1).
						MinWidth(0).
						Ellipsis("…")
					if len(route.NestedGroups) > 0 {
						nested := "› " + strings.Join(route.NestedGroups, " › ")
						mygoui.Text(c, nested).
							FontSize(theme.TextMicro).
							TextColor(gt.MutedText).
							SingleLine().
							Shrink(1).
							MinWidth(0).
							Ellipsis("…")
					}
					if len(route.RelayHops) >= 2 {
						hopLabel := fmt.Sprintf("链·%d跳", len(route.RelayHops))
						hopTip := "链式路径：" + strings.Join(route.RelayHops, " → ")
						homeNodeMicroBadge(c, hopLabel, hopTip, p.PurpleText, p.PurpleSoft)
					}
					mygoui.Spacer(c)
					if hasGroup {
						if widget.CapsuleButton(c, "", ggbutton.Outline, ggbutton.IconXS,
							buttonSkin(p), ggbutton.Leading(icons.GroupAuto),
							ggbutton.Name(locales.ProxiesTestGroup()), ggbutton.Tooltip(locales.HomeTestGroup()),
						).Clicked() {
							s.app.TestGroup(group.Name)
						}
						switchBtn := widget.CapsuleButton(c, "切换节点", ggbutton.Secondary, ggbutton.XS,
							buttonSkin(p),
							ggbutton.Trailing(icons.Chevron),
							ggbutton.Name(locales.HomeNodeSelect()),
						)
						if switchBtn.Clicked() {
							s.homeNodePopoverOpen = !s.homeNodePopoverOpen
						}
						s.homeNodePopup(c, switchBtn, snap, group, node, readonly, p)
						switchBtn.HasPopup(mygoui.PopupDialog).Expanded(s.homeNodePopoverOpen)
					}
				})

				routeOpts := []ggroute.Option{
					ggroute.SM,
					ggroute.Direction(dir),
					ggroute.AutoVerticalBelow(440),
					ggroute.Animated(animateRoute),
					ggroute.Accent(accent),
					ggroute.ShowIndex(len(route.RelayHops) >= 2),
					ggroute.Name("代理链路"),
					routeSkin(p),
				}
				if len(edges) > 0 {
					routeOpts = append(routeOpts, ggroute.Edges(edges))
				}
				if hasGroup {
					routeOpts = append(routeOpts, ggroute.OnSelect(func(i int) {
						if i == 0 {
							if !snap.NetDiag.Running {
								s.app.StartNetDiag()
							}
							return
						}
						s.homeNodePopoverOpen = !s.homeNodePopoverOpen
						c.Invalidate()
					}))
				}
				ggroute.New(c, nodes, routeOpts...).FillWidth()
			})
		}),
	)
}

// buildHomeRouteNodes 构造「本地所在地 -> 各跳节点 -> 落地出口」的链路节点与连线配置。
func buildHomeRouteNodes(
	snap app.Snapshot, group app.GroupView, hasGroup bool, selected string, route homeActiveRoute, p theme.Palette,
) ([]ggroute.Node, []ggroute.Edge) {
	connected := isProxyConnected(snap)
	originLoc := strings.TrimSpace(snap.NetDiag.LocalLocation)
	if originLoc == "" {
		originLoc = "本机"
	}
	originStatus := ggroute.StatusIdle
	if connected {
		originStatus = ggroute.StatusActive
	}
	nodes := []ggroute.Node{
		{
			ID:       "origin",
			Title:    "本地",
			Subtitle: originLoc,
			Kind:     ggroute.KindOrigin,
			Status:   originStatus,
			Tooltip:  "本机起点：" + originLoc,
		},
	}

	if strings.EqualFold(snap.Run.Mode, "direct") {
		nodes = append(nodes, ggroute.Node{
			ID:        "direct",
			Title:     "直连",
			Subtitle:  "DIRECT",
			Badge:     "直连",
			BadgeTint: p.Green,
			Kind:      ggroute.KindTerminal,
			Status:    originStatus,
			Tooltip:   "当前分流模式为直连（DIRECT）",
		})
		return nodes, []ggroute.Edge{{Dashed: true, Status: originStatus}}
	}

	if route.Loop {
		loopName := selected
		if loopName == "" {
			loopName = "链路循环"
		}
		nodes = append(nodes, ggroute.Node{
			ID:        "loop",
			Title:     loopName,
			Subtitle:  "策略组循环引用",
			Badge:     "循环",
			BadgeTint: p.Red,
			Kind:      ggroute.KindTerminal,
			Status:    ggroute.StatusError,
			Tooltip:   homeActiveRouteTooltip(group.Name, selected, route),
		})
		return nodes, []ggroute.Edge{{Dashed: true, Status: ggroute.StatusError}}
	}

	if len(route.RelayHops) >= 2 {
		hopViews := route.RelayHopViews
		if len(hopViews) != len(route.RelayHops) {
			hopViews = make([]app.NodeView, len(route.RelayHops))
			for i, name := range route.RelayHops {
				hopViews[i] = app.NodeView{Name: name, Available: true}
			}
		}
		for i, nv := range hopViews {
			kind := ggroute.KindHop
			role := "中转"
			switch {
			case i == 0:
				role = "入口"
			case i == len(hopViews)-1:
				kind = ggroute.KindTerminal
				role = "落地"
			}
			subtitle := role
			if nv.Protocol != "" {
				subtitle = role + " · " + nv.Protocol
			}
			badge, badgeTint := homeRouteHopBadge(nv, kind == ggroute.KindTerminal, p)
			tip := fmt.Sprintf("%s：%s", role, nv.Name)
			if nv.Protocol != "" {
				tip += "\n协议：" + nv.Protocol
			}
			if badge != "" && badge != "—" {
				tip += "\n延迟：" + badge
			}
			nodes = append(nodes, ggroute.Node{
				ID:        fmt.Sprintf("hop-%d-%s", i, nv.Name),
				Title:     nv.Name,
				Subtitle:  subtitle,
				Badge:     badge,
				BadgeTint: badgeTint,
				Kind:      kind,
				Status:    homeRouteNodeStatus(connected, nv),
				Tooltip:   tip,
			})
		}
		return nodes, nil
	}

	if !hasGroup || (selected == "" && !route.HasTerminal) {
		nodes = append(nodes, ggroute.Node{
			ID:       "empty",
			Title:    locales.HomeNoNode(),
			Subtitle: "未选择节点",
			Kind:     ggroute.KindTerminal,
			Status:   ggroute.StatusIdle,
		})
		return nodes, []ggroute.Edge{{Dashed: true, Status: ggroute.StatusIdle}}
	}

	terminal := route.Terminal
	if !route.HasTerminal {
		terminal = app.NodeView{
			Name:      selected,
			Delay:     nodeDelay(group, selected),
			Available: nodeAvailable(group, selected),
			GroupType: nodeGroupType(group, selected),
		}
	}
	subtitle := terminal.Protocol
	if subtitle == "" {
		subtitle = "代理节点"
	}
	badge, badgeTint := homeRouteHopBadge(terminal, true, p)
	nodes = append(nodes, ggroute.Node{
		ID:        "terminal-" + terminal.Name,
		Title:     terminal.Name,
		Subtitle:  subtitle,
		Badge:     badge,
		BadgeTint: badgeTint,
		Kind:      ggroute.KindTerminal,
		Status:    homeRouteNodeStatus(connected, terminal),
		Tooltip:   homeActiveRouteTooltip(group.Name, selected, route),
	})
	return nodes, nil
}

// homeRouteHopBadge 返回单个跳点的延迟徽标与语义色。
func homeRouteHopBadge(nv app.NodeView, isTerminal bool, p theme.Palette) (string, mygoui.Color) {
	if nv.Delay > 0 {
		return nodeDelayText(nv.Delay, nv.Available, nv.GroupType), delayColor(nv.Delay, p)
	}
	if !nv.Available && nv.GroupType == "" {
		return nodeDelayText(nv.Delay, nv.Available, nv.GroupType), p.Red
	}
	if isTerminal {
		return nodeDelayText(nv.Delay, nv.Available, nv.GroupType), mygoui.Color{}
	}
	return "", mygoui.Color{}
}

// homeRouteNodeStatus 根据连接态、节点可用性与延迟计算链路节点状态。
func homeRouteNodeStatus(connected bool, nv app.NodeView) ggroute.Status {
	if !nv.Available && nv.GroupType == "" {
		return ggroute.StatusError
	}
	if !connected {
		return ggroute.StatusIdle
	}
	if nv.Delay > 300 {
		return ggroute.StatusWarning
	}
	return ggroute.StatusActive
}
