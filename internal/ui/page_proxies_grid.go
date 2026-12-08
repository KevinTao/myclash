package ui

import (
	"strings"

	mygoui "github.com/egoist/mygo/ui"
	ggbutton "github.com/kevintao/goglass/components/button"
	ggcard "github.com/kevintao/goglass/components/card"
	gglistbox "github.com/kevintao/goglass/components/listbox"
	ggseparator "github.com/kevintao/goglass/components/separator"
	ggtheme "github.com/kevintao/goglass/theme"

	"github.com/myclash/myclash/internal/app"
	"github.com/myclash/myclash/internal/config/uistate"
	"github.com/myclash/myclash/internal/ui/icons"
	"github.com/myclash/myclash/internal/ui/theme"
	"github.com/myclash/myclash/internal/ui/widget"
	"github.com/myclash/myclash/locales"
)

// proxiesGridInset 是工作台内部与卡片内容区的水平对齐边距（卡片自身已有 12 DIP 内边距）。
const proxiesGridInset float32 = 2

// proxiesGridFallbackWidth 是首帧尚未测到宽度时使用的网格可用宽度，
// 取 1180 窗口对应的双栏数值；下一帧会按真实宽度重算并请求重绘。
const proxiesGridFallbackWidth float32 = 852

// proxiesGridFallbackHeight 是首帧尚未测到高度时使用的虚拟滚动视口高度。
const proxiesGridFallbackHeight float32 = 460

// 详细表格各固定列宽（DIP）。
const (
	proxyTableProtoWidth  float32 = 84
	proxyTableRegionWidth float32 = 96
	proxyTableDelayWidth  float32 = 88
	proxyTableFavWidth    float32 = 52
	proxyTableHeaderH     float32 = 34
)

// proxiesWorkbench 使用 goglass/card 绘制右栏玻璃卡片：工作台头部、筛选条与单组节点列表/网格。
func (s *Shell) proxiesWorkbench(c *mygoui.Context, snap app.Snapshot, p theme.Palette) {
	group, ok := activeGroup(snap.Proxies)
	card := ggcard.New(c, cardSkin(p), ggcard.Small(true))
	card.Translate(s.pageMotion.side(c), 0)
	card.Grow(1).Shrink(1).MinWidth(0).MinHeight(0).Padding(8, 12, 10, 12).Gap(6).Clip().Children(func() {
		if !ok {
			return
		}
		s.proxiesWorkbenchHead(c, snap, group, p)
		s.proxiesControls(c, snap, p)
		if len(group.Nodes) == 0 {
			s.proxiesGridEmpty(c, snap, p)
			return
		}
		s.proxiesGrid(c, snap, group, p)
	})
}

// proxiesWorkbenchHead 绘制紧凑的单行工作台头部：组名、类型徽标、成员数，以及右侧「当前节点」胶囊与整组测速按钮。
func (s *Shell) proxiesWorkbenchHead(
	c *mygoui.Context, snap app.Snapshot, g app.GroupView, p theme.Palette,
) {
	highlighted := s.isGroupHighlighted(g.Name, c.Now())
	head := mygoui.Row(c).
		Height(34).
		Padding(0, proxiesGridInset).
		Gap(theme.SpaceS).
		AlignItems(mygoui.Center)
	head.Children(func() {
		if len(s.proxies.nav) > 0 {
			s.proxiesBackButton(c, p)
		}
		if s.proxies.narrow {
			s.proxiesHeadGroupSelect(c, snap, g, highlighted, p)
		} else {
			headTitle(c, g, s.proxies.nav, highlighted, p)
		}
		if snap.Proxies.Chain.Loop || snap.Proxies.Chain.Truncated {
			chainError(c, p)
		}
		if !s.proxies.narrow && g.Now != "" {
			s.proxiesCurrentNodePill(c, snap, g, p)
		}
		label := locales.ProxiesTestGroup()
		if widget.CapsuleButton(c, "", ggbutton.Outline, ggbutton.IconSM,
			buttonSkin(p), ggbutton.Leading(icons.GroupAuto),
			ggbutton.Name(label), ggbutton.Tooltip(label),
		).Clicked() {
			s.cancelLocate()
			s.app.TestGroup(g.Name)
		}
	})
}

// proxiesCurrentNodePill 在工作台头部右侧绘制「当前节点 | 节点名 | 延迟」蓝色边框胶囊。
func (s *Shell) proxiesCurrentNodePill(
	c *mygoui.Context, snap app.Snapshot, g app.GroupView, p theme.Palette,
) {
	nowNode, hasNode := findProxyGroupNode(snap, g, g.Now)
	delay := ""
	delayColor := p.TextMuted
	if hasNode {
		delay = proxyDelayText(nowNode)
		delayColor, _ = latencyLook(nowNode, p)
	}
	mygoui.Row(c).
		Height(32).
		Padding(0, 12).
		Gap(8).
		Radius(999).
		Background(p.AccentSoft).
		Border(1, p.AccentBorder).
		AlignItems(mygoui.Center).
		Shrink(1).
		MinWidth(0).
		MaxWidth(340).
		Children(func() {
			mygoui.Text(c, "当前节点").
				FontSize(theme.TextSmall).
				FontWeight(500).
				TextColor(p.AccentInk).
				SingleLine().
				Shrink(0)
			ggseparator.New(c, ggseparator.Vertical(true), ggseparator.Length(14))
			if hasNode && nowNode.Region.Flag != "" && !strings.HasPrefix(g.Now, nowNode.Region.Flag) {
				mygoui.Text(c, nowNode.Region.Flag).
					FontSize(theme.TextBody).
					SingleLine().
					Shrink(0)
			}
			mygoui.Text(c, g.Now).
				FontSize(theme.TextBody).
				FontWeight(500).
				TextColor(p.Text).
				SingleLine().
				Ellipsis("…").
				Shrink(1).
				MinWidth(0).
				Tooltip(g.Now)
			if delay != "" {
				mygoui.Text(c, delay).
					FontSize(theme.TextSmall).
					FontWeight(500).
					TextColor(delayColor).
					SingleLine().
					Shrink(0)
			}
		})
}

// findProxyGroupNode 查找当前组（或完整未筛选组）中名称匹配的成员节点。
func findProxyGroupNode(snap app.Snapshot, g app.GroupView, name string) (app.NodeView, bool) {
	for _, n := range g.Nodes {
		if n.Name == name {
			return n, true
		}
	}
	for _, all := range snap.Proxies.AllGroups {
		if all.Name != g.Name {
			continue
		}
		for _, n := range all.Nodes {
			if n.Name == name {
				return n, true
			}
		}
	}
	return app.NodeView{}, false
}

// proxiesBackButton 绘制嵌套组导航的返回按钮：逐级退回上一层组。
func (s *Shell) proxiesBackButton(c *mygoui.Context, p theme.Palette) {
	if widget.SmallButton(c, p, icons.ArrowLeft, locales.ProxiesBack(), false).Clicked() {
		s.cancelLocate()
		s.leaveNestedGroup()
	}
}

// headTitle 在单行内绘制标题、类型徽标、成员数与只读说明。进入嵌套子组后标题改为
// 「父组 › 子组」的面包屑路径。跨页定位的 2 秒窗口内标题改用强调色，
// 并额外显示「已定位」徽标：颜色不是唯一的定位线索，读屏器也能读到。
func headTitle(
	c *mygoui.Context, g app.GroupView, nav []string, highlighted bool, p theme.Palette,
) {
	title := g.Name
	if len(nav) > 0 {
		title = strings.Join(append(append([]string(nil), nav...), g.Name), proxiesBreadcrumbSep)
	}
	titleColor := p.Text
	if highlighted {
		titleColor = p.AccentInk
	}
	members := locales.ProxiesGroupMembers(g.Stats.Total)
	if len(g.Nodes) != g.Stats.Total {
		members = locales.ProxiesGroupMembersShown(len(g.Nodes), g.Stats.Total)
	}
	mygoui.Row(c).Grow(1).MinWidth(0).Gap(theme.SpaceS).AlignItems(mygoui.Center).Children(func() {
		mygoui.Text(c, title).
			FontSize(theme.TextValue).
			FontWeight(600).
			TextColor(titleColor).
			SingleLine().
			Ellipsis("…").
			Shrink(1).
			MinWidth(0)
		if highlighted {
			widget.TypeBadge(c, p, locales.ProxiesLocated(), p.AccentInk, p.AccentSoft)
		}
		kind, _ := groupKind(g.Type)
		text, fg, bg := groupBadge(kind, p)
		widget.TypeBadge(c, p, text, fg, bg)
		mygoui.Text(c, members).
			FontSize(theme.TextSmall).
			TextColor(p.TextMuted).
			SingleLine().
			Shrink(0)
		if g.Now == "" {
			mygoui.Text(c, locales.ProxiesGroupNone()).
				FontSize(theme.TextSmall).
				TextColor(p.TextFaint).
				SingleLine().
				Shrink(0)
		}
		if !g.Selectable {
			mygoui.Icon(c, icons.Lock).FontSize(11).TextColor(p.TextFaint).Shrink(0)
			mygoui.Text(c, locales.ProxiesReadonlyNote()).
				FontSize(theme.TextMicro).
				TextColor(p.TextFaint).
				SingleLine().
				Shrink(0)
		}
	})
}

// proxiesGrid 按密度偏好绘制详细表格（详细）或 goglass/listbox 多列网格（紧凑），只构建可视行。
func (s *Shell) proxiesGrid(
	c *mygoui.Context, snap app.Snapshot, g app.GroupView, p theme.Palette,
) {
	host := mygoui.Column(c).Grow(1).MinWidth(0).MinHeight(0).Padding(0, proxiesGridInset, proxiesGridInset, proxiesGridInset)
	width := s.gridWidth(host)
	height := s.gridHeight(host)
	compact := snap.Proxies.Prefs.Density == uistate.ProxyDensityCompact
	if windowWidth, _ := c.Size(); windowWidth > 0 {
		avail := windowWidth - 2*theme.PagePaddingX
		if !s.proxies.narrow {
			avail -= theme.ProxiesRailWidth + theme.SpaceL
		}
		if avail > 0 {
			width = avail
		}
	}
	cols := 1
	if compact {
		cols = proxiesCompactColumns(width, s.proxies.narrow)
	}
	if cols != s.proxies.cols {
		s.proxies.cols = cols
		c.Invalidate()
	}
	s.proxies.gridWidth = width
	s.proxies.gridHeight = height
	s.proxies.showFlag = true

	scrollState := s.gridScroll(g.Name)
	s.resetGridScrollOnFilter(snap.Proxies.Prefs, scrollState)

	selectedIdx := -1
	for i, n := range g.Nodes {
		if n.Name == g.Now {
			selectedIdx = i
			break
		}
	}

	host.Children(func() {
		if compact {
			s.proxiesCompactListbox(c, snap, g, p, cols, height, scrollState, selectedIdx)
			return
		}
		s.proxiesDetailedTable(c, snap, g, p, height, scrollState, selectedIdx)
	})
}

// proxiesCompactListbox 使用 goglass/listbox 绘制高密度多列节点网格，并在每项右侧补上收藏按钮。
func (s *Shell) proxiesCompactListbox(
	c *mygoui.Context, snap app.Snapshot, g app.GroupView, p theme.Palette,
	cols int, maxH float32, scrollState *mygoui.ScrollState, selectedIdx int,
) {
	items := make([]gglistbox.Item, len(g.Nodes))
	for i, n := range g.Nodes {
		node := n
		nested := node.GroupType != ""
		selected := i == selectedIdx
		childNow, hasChild := "", false
		blocked := false
		if nested {
			childNow, hasChild = nestedGroupNow(snap, node.Name)
			blocked = s.proxyNavBlocks(g, node.Name)
		}
		item := gglistbox.Item{
			ID:      node.Name,
			Label:   node.Name,
			Tooltip: nodeCardLabel(node, selected, nested, childNow, hasChild),
			Trailing: func(c *mygoui.Context) {
				s.proxyNodeTrailing(c, g, node, p, nested, blocked)
			},
		}
		if nested {
			kind, _ := groupKind(node.GroupType)
			item.Icon = groupTypeIcon(kind)
			item.IconColor = railIconColor(kind, selected, p)
		} else if node.Region.Flag != "" && !strings.HasPrefix(node.Name, node.Region.Flag) {
			item.Badge = node.Region.Flag
		}
		items[i] = item
	}

	sel := selectedIdx
	gglistbox.New(c, &sel, items,
		listboxSkin(p),
		gglistbox.MD,
		gglistbox.Frameless(true),
		gglistbox.Columns(cols),
		gglistbox.Checkmark(true),
		gglistbox.Tint(p.Accent),
		gglistbox.MaxHeight(maxH),
		gglistbox.Scroll(scrollState),
		gglistbox.Name(g.Name),
		gglistbox.OnSelect(func(i int) {
			s.selectProxyAt(g, i)
		}),
	)
}

// proxiesDetailedTable 绘制带固定表头（节点/协议/地区/延迟/收藏）与虚拟化列表体的详细表格。
func (s *Shell) proxiesDetailedTable(
	c *mygoui.Context, snap app.Snapshot, g app.GroupView, p theme.Palette,
	maxH float32, scrollState *mygoui.ScrollState, selectedIdx int,
) {
	bodyH := max(120, maxH-proxyTableHeaderH-2)
	items := make([]gglistbox.Item, len(g.Nodes))
	for i, n := range g.Nodes {
		node := n
		nested := node.GroupType != ""
		selected := i == selectedIdx
		childNow, hasChild := "", false
		blocked := false
		if nested {
			childNow, hasChild = nestedGroupNow(snap, node.Name)
			blocked = s.proxyNavBlocks(g, node.Name)
		}
		items[i] = gglistbox.Item{
			ID:      node.Name,
			Label:   nodeCardLabel(node, selected, nested, childNow, hasChild),
			Tooltip: node.Name,
			Render: func(c *mygoui.Context, isSelected bool) {
				s.proxyDetailedTableRow(c, g, node, p, isSelected, nested, childNow, hasChild, blocked)
			},
		}
	}

	gt := ggtheme.Resolve(c)
	sel := selectedIdx
	mygoui.Column(c).
		Grow(1).
		MinWidth(0).
		MinHeight(0).
		Radius(gt.Radius*1.2).
		Border(gt.Hairline, gt.Border).
		Clip().
		Children(func() {
			s.proxiesDetailedTableHeader(c, snap, p, gt)
			ggseparator.New(c)
			gglistbox.New(c, &sel, items,
				listboxSkin(p),
				gglistbox.MD,
				gglistbox.Frameless(true),
				gglistbox.Columns(1),
				gglistbox.Checkmark(false),
				gglistbox.Tint(p.Accent),
				gglistbox.MaxHeight(bodyH),
				gglistbox.Scroll(scrollState),
				gglistbox.Name(g.Name),
				gglistbox.OnSelect(func(i int) {
					s.selectProxyAt(g, i)
				}),
			)
		})
}

// proxiesDetailedTableHeader 绘制详细模式的固定表头，点击「延迟」可切换按延时排序。
func (s *Shell) proxiesDetailedTableHeader(c *mygoui.Context, snap app.Snapshot, p theme.Palette, gt ggtheme.Theme) {
	delaySorted := snap.Proxies.Prefs.Sort == uistate.ProxySortDelay
	delayTitle := "延迟"
	if delaySorted {
		delayTitle = "延迟 ▼"
	}
	mygoui.Row(c).
		Height(proxyTableHeaderH).
		Padding(0, 12).
		Gap(theme.SpaceS).
		AlignItems(mygoui.Center).
		Background(gt.Muted.Alpha(0.45)).
		Children(func() {
			mygoui.Text(c, "节点").
				FontSize(theme.TextSmall).FontWeight(500).TextColor(p.TextMuted).
				SingleLine().Grow(1).MinWidth(0)
			mygoui.Row(c).Width(proxyTableProtoWidth).Justify(mygoui.Center).Shrink(0).Children(func() {
				mygoui.Text(c, "协议").
					FontSize(theme.TextSmall).FontWeight(500).TextColor(p.TextMuted).SingleLine()
			})
			mygoui.Row(c).Width(proxyTableRegionWidth).Shrink(0).Children(func() {
				mygoui.Text(c, "地区").
					FontSize(theme.TextSmall).FontWeight(500).TextColor(p.TextMuted).SingleLine()
			})
			delayCol := mygoui.ButtonBase(c).
				Width(proxyTableDelayWidth).
				Height(24).
				Justify(mygoui.End).
				AlignItems(mygoui.Center).
				Cursor(mygoui.CursorPointer).
				Shrink(0).
				Label(locales.ProxiesSortDelay()).
				Children(func() {
					color := p.TextMuted
					if delaySorted {
						color = p.Text
					}
					mygoui.Text(c, delayTitle).
						FontSize(theme.TextSmall).FontWeight(500).TextColor(color).SingleLine()
				})
			if delayCol.Clicked() {
				s.cancelLocate()
				next := uistate.ProxySortDelay
				if delaySorted {
					next = uistate.ProxySortDefault
				}
				s.app.SetProxySort(next)
			}
			mygoui.Row(c).Width(proxyTableFavWidth).Justify(mygoui.Center).Shrink(0).Children(func() {
				mygoui.Text(c, "收藏").
					FontSize(theme.TextSmall).FontWeight(500).TextColor(p.TextMuted).SingleLine()
			})
		})
}

// selectProxyAt 提交节点切换；只读策略组忽略点击。
func (s *Shell) selectProxyAt(g app.GroupView, i int) {
	s.cancelLocate()
	if !g.Selectable || i < 0 || i >= len(g.Nodes) {
		return
	}
	s.homeGroup = g.Name
	s.app.SelectProxy(g.Name, g.Nodes[i].Name)
}

// resetGridScrollOnFilter 在筛选条件变化后把滚动位置回到顶部，
// 避免旧滚动位置落到新的结果集之外。
func (s *Shell) resetGridScrollOnFilter(prefs app.ProxiesPrefs, state *mygoui.ScrollState) {
	if s.proxies.lastQuery == prefs.Query && s.proxies.lastRegion == prefs.Region &&
		s.proxies.lastFilter == prefs.Filter {
		return
	}
	s.proxies.lastQuery = prefs.Query
	s.proxies.lastRegion = prefs.Region
	s.proxies.lastFilter = prefs.Filter
	if state != nil {
		state.Y = 0
	}
}

// gridWidth 返回工作台的可用宽度：优先用上一帧实测值，首帧用估计值。
func (s *Shell) gridWidth(host mygoui.Element) float32 {
	if w := host.Bounds().W; w > 0 {
		return w
	}
	if s.proxies.gridWidth > 0 {
		return s.proxies.gridWidth
	}
	return proxiesGridFallbackWidth
}

// gridHeight 返回工作台列表区的可用高度：优先用上一帧实测值，首帧按默认高度估算。
func (s *Shell) gridHeight(host mygoui.Element) float32 {
	if h := host.Bounds().H; h > 0 {
		return max(180, h-proxiesGridInset)
	}
	if s.proxies.gridHeight > 0 {
		return s.proxies.gridHeight
	}
	return proxiesGridFallbackHeight
}

// gridScroll 返回某个组专属的滚动状态，切组时保留各自滚动位置。
func (s *Shell) gridScroll(group string) *mygoui.ScrollState {
	if s.proxies.gridScrolls == nil {
		s.proxies.gridScrolls = map[string]*mygoui.ScrollState{}
	}
	st, ok := s.proxies.gridScrolls[group]
	if !ok {
		st = &mygoui.ScrollState{}
		s.proxies.gridScrolls[group] = st
	}
	return st
}

// proxiesCompactColumns 按可用宽度返回紧凑模式的列数：桌面 3 列、中等/窄窗 2 列、极窄 1 列，
// 给节点名、延迟与收藏按钮留足水平空间。
func proxiesCompactColumns(hostWidth float32, narrow bool) int {
	inner := hostWidth - 2*(12+proxiesGridInset)
	if inner >= 680 && !narrow {
		return 3
	}
	if inner >= 440 {
		return 2
	}
	return 1
}

// proxiesGridEmpty 在活动组没有可显示成员时说明原因。
func (s *Shell) proxiesGridEmpty(c *mygoui.Context, snap app.Snapshot, p theme.Palette) {
	prefs := snap.Proxies.Prefs
	mygoui.Column(c).Grow(1).Center().Children(func() {
		clear := func() {
			if widget.SmallButton(c, p, nil, locales.ProxiesClearFilter(), false).
				Clicked() {
				s.clearProxyFilters()
			}
		}
		switch {
		case prefs.Query != "":
			s.messageBlock(c, p, icons.Search,
				locales.ProxiesNoMatch(prefs.Query), "", clear)
		case prefs.Filter == uistate.ProxyFilterFavorite && prefs.Region == "":
			s.messageBlock(c, p, icons.Star, locales.ProxiesNoFavorites(), "", clear)
		case prefs.Region != "" || prefs.Filter != uistate.ProxyFilterAll:
			s.messageBlock(c, p, icons.Search,
				locales.ProxiesFilterNoMatch(), "", clear)
		default:
			s.messageBlock(c, p, icons.Proxies, locales.ProxiesGroupEmpty(),
				locales.ProxiesGroupEmptyBody(), func() {
					s.proxiesGroupPickAction(c, snap, p)
				})
		}
	})
}
