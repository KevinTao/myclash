package ui

import (
	"math"
	"strings"

	mygoui "github.com/egoist/mygo/ui"

	"github.com/myclash/myclash/internal/app"
	"github.com/myclash/myclash/internal/config/uistate"
	"github.com/myclash/myclash/internal/ui/icons"
	"github.com/myclash/myclash/internal/ui/theme"
	"github.com/myclash/myclash/internal/ui/widget"
	"github.com/myclash/myclash/locales"
)

// proxiesGridInset 是网格四周为卡片预留的内边距。
const proxiesGridInset float32 = 10

// proxiesGridFallbackWidth 是首帧尚未测到宽度时使用的网格可用宽度，
// 取 1180 窗口对应的双栏数值；下一帧会按真实宽度重算并请求重绘。
const proxiesGridFallbackWidth float32 = 852

// proxiesWorkbench 绘制右栏：工作台头部、偏好控件与单组节点网格。
func (s *Shell) proxiesWorkbench(c *mygoui.Context, snap app.Snapshot, p theme.Palette) {
	group, ok := activeGroup(snap.Proxies)
	mygoui.Column(c).Grow(1).MinHeight(0).Children(func() {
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

// proxiesWorkbenchHead 绘制 64 DIP 的工作台头部：组名、类型、成员数与当前成员。
// 窄窗下组名一栏换成组选择下拉（组栏已折叠），其余按钮与信息保持一致。
func (s *Shell) proxiesWorkbenchHead(
	c *mygoui.Context, snap app.Snapshot, g app.GroupView, p theme.Palette,
) {
	highlighted := s.isGroupHighlighted(g.Name, c.Now())
	head := mygoui.Row(c).
		Height(theme.ProxiesHeaderHeight).
		Padding(0, proxiesGridInset).
		Gap(theme.SpaceS).
		AlignItems(mygoui.Center)
	head.Draw(func(pt *mygoui.Painter, r mygoui.Rect) {
		pt.Line(r.X, r.Y+r.H-0.5, r.X+r.W, r.Y+r.H-0.5, 1, p.Separator)
	})
	head.Children(func() {
		if len(s.proxies.nav) > 0 {
			s.proxiesBackButton(c, p)
		}
		if s.proxies.narrow {
			s.proxiesHeadGroupSelect(c, snap, g, highlighted, p)
		} else {
			mygoui.Column(c).Grow(1).Gap(3).Children(func() {
				headTitle(c, g, s.proxies.nav, highlighted, p)
				headMeta(c, g, p)
			})
		}
		if widget.SmallButton(c, p, icons.Refresh, locales.ProxiesTestGroup(), false).
			Clicked() {
			s.cancelLocate()
			s.app.TestGroup(g.Name)
		}
	})
}

// proxiesBackButton 绘制嵌套组导航的返回按钮：逐级退回上一层组。
func (s *Shell) proxiesBackButton(c *mygoui.Context, p theme.Palette) {
	if widget.SmallButton(c, p, icons.ArrowLeft, locales.ProxiesBack(), false).Clicked() {
		s.cancelLocate()
		s.leaveNestedGroup()
	}
}

// headTitle 绘制标题、类型徽标与只读说明。进入嵌套子组后标题改为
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
	mygoui.Row(c).Gap(theme.SpaceS).AlignItems(mygoui.Center).Children(func() {
		mygoui.Text(c, title).
			FontSize(theme.TextValue).
			FontWeight(600).
			TextColor(titleColor).
			SingleLine().
			MaxWidth(420)
		if highlighted {
			widget.TypeBadge(c, p, locales.ProxiesLocated(), p.AccentInk, p.AccentSoft)
		}
		kind, _ := groupKind(g.Type)
		text, fg, bg := groupBadge(kind, p)
		widget.TypeBadge(c, p, text, fg, bg)
		if !g.Selectable {
			mygoui.Icon(c, icons.Lock).FontSize(11).TextColor(p.TextFaint)
			mygoui.Text(c, locales.ProxiesReadonlyNote()).
				FontSize(theme.TextMicro).
				TextColor(p.TextFaint).
				SingleLine()
		}
	})
}

// headMeta 绘制成员数、可用数与当前成员。过滤生效时同时给出显示数，
// 避免把「当前筛选后的可见数量」误读成组的总成员数。
func headMeta(c *mygoui.Context, g app.GroupView, p theme.Palette) {
	mygoui.Row(c).Gap(theme.SpaceS).AlignItems(mygoui.Center).Children(func() {
		members := locales.ProxiesGroupMembers(g.Stats.Total)
		if len(g.Nodes) != g.Stats.Total {
			members = locales.ProxiesGroupMembersShown(len(g.Nodes), g.Stats.Total)
		}
		mygoui.Text(c, members).
			FontSize(theme.TextSmall).
			TextColor(p.TextMuted).
			SingleLine()
		if g.Now == "" {
			mygoui.Text(c, locales.ProxiesGroupNone()).
				FontSize(theme.TextSmall).
				TextColor(p.TextFaint).
				SingleLine()
			return
		}
		mygoui.Text(c, locales.ProxiesGroupNow(g.Now)).
			FontSize(theme.TextSmall).
			TextColor(p.TextMuted).
			SingleLine().
			MaxWidth(320)
	})
}

// proxiesGrid 按可用宽度布置详细卡片或紧凑列表，只构建可视行。
func (s *Shell) proxiesGrid(
	c *mygoui.Context, snap app.Snapshot, g app.GroupView, p theme.Palette,
) {
	host := mygoui.Column(c).Grow(1).MinHeight(0).Padding(proxiesGridInset, proxiesGridInset)
	width := s.gridWidth(host)
	cols := proxiesColumns(width)
	compact := snap.Proxies.Prefs.Density == uistate.ProxyDensityCompact
	if compact {
		// 以这一帧的窗口尺寸计算列数，避免拖动后仍沿用上一帧的工作台宽度。
		if windowWidth, _ := c.Size(); windowWidth > 0 {
			width = windowWidth - 2*theme.PagePaddingX
			if !s.proxies.narrow {
				width -= theme.ProxiesRailWidth + theme.SpaceL
			}
		}
		cols = proxiesCompactColumns(width, s.proxies.narrow)
	}
	if cols != s.proxies.cols {
		s.proxies.cols = cols
		c.Invalidate()
	}
	s.proxies.gridWidth = width
	showFlag := s.proxiesCardWidth(cols) >= theme.ProxiesCardMinWidth
	if showFlag != s.proxies.showFlag {
		s.proxies.showFlag = showFlag
		c.Invalidate()
	}
	rows := (len(g.Nodes) + cols - 1) / cols
	state := s.gridState(g.Name)
	state.Key = func(i int) any { return gridRowKey(g.Nodes, i, cols, rows) }
	state.Label = func(i int) string { return gridRowLabel(g.Nodes, i, cols) }
	s.resetGridScrollOnFilter(snap.Proxies.Prefs, state)

	host.Children(func() {
		list := mygoui.List(c, state, rows, func(i int) {
			s.proxiesGridRow(c, snap, g, p, i, cols)
		}).MaxHeightPercent(100)
		if compact {
			list.Height(float32(rows) * theme.TableRowHeight).Shrink(1).
				Background(p.Card).Radius(theme.RadiusBox).Clip()
		} else {
			list.Grow(1)
		}
	})
}

// gridRowKey 返回一行的稳定标识：该行首个成员的名称。列数变化时，
// 滚动位置与行状态仍然跟着同一批成员走。
func gridRowKey(nodes []app.NodeView, row, cols, rows int) any {
	if row < 0 || row >= rows {
		return row
	}
	at := row * cols
	if at >= len(nodes) {
		return row
	}
	return nodes[at].Name
}

// gridRowLabel 返回一行的读屏名：该行卡片的名称列表，供屏幕阅读器朗读。
func gridRowLabel(nodes []app.NodeView, row, cols int) string {
	start := row * cols
	if start < 0 || start >= len(nodes) {
		return ""
	}
	end := min(start+cols, len(nodes))
	names := make([]string, 0, end-start)
	for _, n := range nodes[start:end] {
		names = append(names, n.Name)
	}
	return strings.Join(names, "，")
}

// resetGridScrollOnFilter 在筛选条件变化后把网格回到首行，
// 避免旧滚动位置落到新的结果集之外。
func (s *Shell) resetGridScrollOnFilter(prefs app.ProxiesPrefs, state *mygoui.ListState) {
	if s.proxies.lastQuery == prefs.Query && s.proxies.lastRegion == prefs.Region &&
		s.proxies.lastFilter == prefs.Filter {
		return
	}
	s.proxies.lastQuery = prefs.Query
	s.proxies.lastRegion = prefs.Region
	s.proxies.lastFilter = prefs.Filter
	state.ScrollTo(0, mygoui.Start)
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

// gridState 返回某个组专属的滚动状态，切组时保留各网格的位置。
func (s *Shell) gridState(group string) *mygoui.ListState {
	if s.proxies.grids == nil {
		s.proxies.grids = map[string]*mygoui.ListState{}
	}
	st, ok := s.proxies.grids[group]
	if !ok {
		st = &mygoui.ListState{}
		s.proxies.grids[group] = st
	}
	return st
}

// proxiesGridRow 绘制一行等宽节点；末行用空位补齐，保持各列对齐。
func (s *Shell) proxiesGridRow(
	c *mygoui.Context, snap app.Snapshot, g app.GroupView, p theme.Palette,
	row, cols int,
) {
	prefs := snap.Proxies.Prefs
	height := proxiesCardHeight(prefs)
	detailed := prefs.Density != uistate.ProxyDensityCompact
	showFlag := s.proxies.showFlag
	start := row * cols
	line := mygoui.Row(c)
	if detailed {
		line.Gap(theme.ProxiesCardGap).Padding(0, 0, theme.ProxiesCardGap, 0)
	} else {
		occupied := min(cols, len(g.Nodes)-start)
		line.DrawOver(func(pt *mygoui.Painter, r mygoui.Rect) {
			columnWidth := r.W / float32(cols)
			for col := 1; col < occupied; col++ {
				x := r.X + columnWidth*float32(col)
				pt.Line(x, r.Y, x, r.Y+r.H, 1, p.Separator)
			}
			if start+cols < len(g.Nodes) {
				y := r.Y + r.H - 0.5
				pt.Line(r.X, y, r.X+r.W, y, 1, p.Separator)
			}
		})
	}
	line.Children(func() {
		for i := start; i < start+cols; i++ {
			if i >= len(g.Nodes) {
				mygoui.Box(c).Grow(1).Basis(0).MinWidth(0).Height(height)
				continue
			}
			s.proxyNodeCard(c, snap, g, g.Nodes[i], p, height, detailed, showFlag, i)
		}
	})
}

// proxiesCardWidth 按列数与实测宽度换算单张卡片的宽度；宽度未知时按
// 首帧估计值计算，用于判断是否还放得下地区旗帜。
func (s *Shell) proxiesCardWidth(cols int) float32 {
	if s.proxies.gridWidth <= 0 || cols <= 0 {
		return 0
	}
	gaps := float32(cols-1) * theme.ProxiesCardGap
	return (s.proxies.gridWidth - 2*proxiesGridInset - gaps) / float32(cols)
}

// proxiesColumns 按布局契约把可用宽度换算成列数：1–4 列、卡片至少
// ProxiesCardNarrowMinWidth 宽、间距 ProxiesCardGap。
func proxiesColumns(hostWidth float32) int {
	inset := 2 * proxiesGridInset
	gap := theme.ProxiesCardGap
	cols := int(math.Floor(float64((hostWidth - inset + gap) /
		(theme.ProxiesCardNarrowMinWidth + gap))))
	return max(1, min(cols, 4))
}

// proxiesCompactColumns 给长节点名和延时预留宽度。组栏折叠时限制列数，避免窄窗反而增加列数。
func proxiesCompactColumns(hostWidth float32, narrow bool) int {
	maxCols := 4
	if narrow {
		maxCols = 2
	}
	return max(1, min(maxCols, int((hostWidth-2*proxiesGridInset)/theme.ProxiesCardNarrowMinWidth)))
}

// proxiesCardHeight 按密度偏好返回卡片高度。
func proxiesCardHeight(prefs app.ProxiesPrefs) float32 {
	if prefs.Density == uistate.ProxyDensityCompact {
		return theme.TableRowHeight
	}
	return theme.ProxiesCardDetailedHeight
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
