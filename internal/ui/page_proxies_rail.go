package ui

import (
	"strconv"
	"strings"

	mygoui "github.com/egoist/mygo/ui"

	"github.com/myclash/myclash/internal/app"
	"github.com/myclash/myclash/internal/config/uistate"
	"github.com/myclash/myclash/internal/ui/icons"
	"github.com/myclash/myclash/internal/ui/theme"
	"github.com/myclash/myclash/internal/ui/widget"
	"github.com/myclash/myclash/locales"
)

// proxiesRail 绘制左侧组总览：固定宽度的玻璃列表，只构建可视行。
func (s *Shell) proxiesRail(c *mygoui.Context, snap app.Snapshot, p theme.Palette) {
	groups := snap.Proxies.Groups
	mygoui.Column(c).Width(theme.ProxiesRailWidth).Children(func() {
		widget.List(c, p, &s.proxies.rail, widget.ListOptions{
			Rows:        len(groups),
			AccessLabel: locales.TrayGroups(),
			Key: func(i int) any {
				if i < 0 || i >= len(groups) {
					return i
				}
				return groups[i].Name
			},
			Label: func(i int) string {
				if i < 0 || i >= len(groups) {
					return ""
				}
				return railLabel(groups[i], snap.Proxies.Prefs)
			},
			Row: func(i int) { s.proxiesRailRow(c, snap, groups[i], p) },
		})
	})
}

// proxiesRailRow 绘制一行组概览：类型图标、组名、当前成员、成员数与健康条。
func (s *Shell) proxiesRailRow(
	c *mygoui.Context, snap app.Snapshot, g app.GroupView, p theme.Palette,
) {
	active := g.Name == snap.Proxies.ActiveGroup
	row := mygoui.ButtonBase(c).
		Height(theme.ProxiesGroupRowHeight).
		Padding(0, 10).
		Gap(theme.SpaceS).
		AlignItems(mygoui.Center).
		OnClick(func() {
			s.cancelLocate()
			// 从组栏选择即为新的导航入口，清空嵌套组路径。
			s.proxies.nav = nil
			s.app.SetProxyActiveGroup(g.Name)
		})
	row.Draw(func(pt *mygoui.Painter, r mygoui.Rect) {
		drawRailRow(pt, r, row.Hovered(), active,
			s.isGroupHighlighted(g.Name, c.Now()), p)
	})
	row.Children(func() {
		kind, _ := groupKind(g.Type)
		mygoui.Icon(c, groupTypeIcon(kind)).FontSize(15).
			TextColor(railIconColor(kind, active, p))
		railNames(c, g, snap.Proxies.Prefs, active, p)
		s.railMeta(c, g, snap.Proxies.Prefs, p)
	})
}

// railNames 绘制组名与当前成员两行；全部作用域搜索时在组名后标出命中数。
func railNames(
	c *mygoui.Context, g app.GroupView, prefs app.ProxiesPrefs, active bool, p theme.Palette,
) {
	mygoui.Column(c).Grow(1).Gap(1).Children(func() {
		mygoui.Row(c).Gap(theme.SpaceTiny).AlignItems(mygoui.Center).Children(func() {
			mygoui.Text(c, g.Name).
				FontSize(theme.TextBody).
				FontWeight(b2i(active, 600, 500)).
				TextColor(p.Text).
				SingleLine().
				Grow(1)
			if hit, ok := railHitCount(g, prefs); ok {
				railHitBadge(c, p, hit)
			}
		})
		mygoui.Text(c, railNow(g)).
			FontSize(theme.TextMicro).
			TextColor(p.TextMuted).
			SingleLine()
	})
}

// railHitCount 返回「全部」作用域搜索下该组的命中成员数；其他模式不显示。
func railHitCount(g app.GroupView, prefs app.ProxiesPrefs) (int, bool) {
	if prefs.Scope != uistate.ProxyScopeAll || strings.TrimSpace(prefs.Query) == "" {
		return 0, false
	}
	return g.MatchCount, true
}

// railHitBadge 在组名后绘制命中数徽标：有命中用强调浅底，零命中保持弱化，
// 让「组里没有命中」与「还没搜索」在视觉上可区分。
func railHitBadge(c *mygoui.Context, p theme.Palette, hits int) {
	fg, bg := p.TextFaint, p.Fill
	if hits > 0 {
		fg, bg = p.AccentInk, p.AccentSoft
	}
	mygoui.Row(c).
		Height(17).
		Padding(0, 5).
		Radius(4).
		Center().
		Background(bg).
		Children(func() {
			mygoui.Text(c, locales.ProxiesRailMatches(hits)).
				FontSize(theme.TextEyebrow).
				FontWeight(600).
				TextColor(fg).
				SingleLine()
		})
}

// railCountText 返回组行右侧的计数：筛选生效时显示「可见/总数」，
// 避免把过滤后的数量误读成组的全部成员数。
func railCountText(g app.GroupView, prefs app.ProxiesPrefs) string {
	if hasActiveProxyFilters(prefs) && len(g.Nodes) != g.Stats.Total {
		return strconv.Itoa(len(g.Nodes)) + "/" + strconv.Itoa(g.Stats.Total)
	}
	return strconv.Itoa(g.Stats.Total)
}

// railMeta 绘制右侧的成员数、只读标识与健康条。
func (s *Shell) railMeta(
	c *mygoui.Context, g app.GroupView, prefs app.ProxiesPrefs, p theme.Palette,
) {
	mygoui.Column(c).Width(54).Gap(3).AlignItems(mygoui.End).Children(func() {
		mygoui.Row(c).Gap(4).AlignItems(mygoui.Center).Children(func() {
			if !g.Selectable {
				mygoui.Icon(c, icons.Lock).FontSize(11).
					TextColor(p.TextFaint).
					Label(locales.ProxiesReadonly()).
					Tooltip(locales.ProxiesReadonlyNote())
			}
			widget.Badge(c, p, railCountText(g, prefs))
		})
		healthBar(c, g.Stats, p)
	})
}

// healthBar 用一条 3 DIP 的细条表示可用成员占全部成员的比例。
func healthBar(c *mygoui.Context, st app.GroupStats, p theme.Palette) {
	bar := mygoui.Box(c).Size(44, 3).Radius(2)
	bar.Draw(func(pt *mygoui.Painter, r mygoui.Rect) {
		pt.FillRadii(r, theme.Radii(1.5), p.Separator)
		if st.Total <= 0 || st.Available <= 0 {
			return
		}
		ratio := float32(st.Available) / float32(st.Total)
		fill := mygoui.Rect{X: r.X, Y: r.Y, W: r.W * ratio, H: r.H}
		pt.FillRadii(fill, theme.Radii(1.5), healthColor(ratio, p))
	})
}

// healthColor 按可用比例返回健康条颜色。
func healthColor(ratio float32, p theme.Palette) mygoui.Color {
	switch {
	case ratio >= 0.66:
		return p.Green
	case ratio >= 0.2:
		return p.Orange
	default:
		return p.Red
	}
}

// drawRailRow 绘制组行的选中、定位高亮、悬停底色与分隔线。
//
// 定位会同时把目标组设为活动组，所以高亮通常落在 active 行上：选中态是
// 浅底 + 左侧竖条，定位再叠一圈强调描边，两者同时可见。
func drawRailRow(
	pt *mygoui.Painter, r mygoui.Rect, hovered, active, highlighted bool, p theme.Palette,
) {
	inner := mygoui.Rect{X: r.X + 6, Y: r.Y + 2, W: r.W - 12, H: r.H - 4}
	switch {
	case active:
		pt.FillRadii(inner, theme.Radii(theme.RadiusRow), p.AccentSoft)
		bar := mygoui.Rect{X: r.X + 6, Y: r.Y + 12, W: 3, H: r.H - 24}
		pt.Fill(bar, p.Accent, 1.5)
	case highlighted:
		pt.FillRadii(inner, theme.Radii(theme.RadiusRow), p.Accent.Alpha(0.16))
	case hovered:
		pt.FillRadii(inner, theme.Radii(theme.RadiusRow), p.Fill)
	}
	if highlighted {
		pt.Stroke(inner, p.AccentBorder, theme.RadiusRow, 1.5)
	}
	pt.Line(r.X+10, r.Y+r.H-0.5, r.X+r.W-10, r.Y+r.H-0.5, 1, p.Separator)
}

// railIconColor 按组类型与选中态返回类型图标的颜色。
func railIconColor(kind string, active bool, p theme.Palette) mygoui.Color {
	if active {
		return p.Accent
	}
	switch kind {
	case "auto":
		return p.Accent
	case "fallback":
		return p.OrangeText
	case "balance":
		return p.PurpleText
	default:
		return p.TextMuted
	}
}

// groupTypeIcon 把组类型分类映射到对应的 16×16 图标。
func groupTypeIcon(kind string) *mygoui.SVG {
	switch kind {
	case "auto":
		return icons.GroupAuto
	case "fallback":
		return icons.GroupFallback
	case "balance":
		return icons.GroupBalance
	case "relay":
		return icons.GroupRelay
	default:
		return icons.GroupSelect
	}
}

// railNow 返回组行第二行的当前成员文本。
func railNow(g app.GroupView) string {
	if g.Now == "" {
		return locales.ProxiesGroupNone()
	}
	return g.Now
}

// railLabel 拼出组行的读屏名：组名、类型、当前成员、可用数/总数、成员数；
// 全部作用域搜索追加命中数，筛选生效时追加可见/总数，只读组追加只读。
func railLabel(g app.GroupView, prefs app.ProxiesPrefs) string {
	kind, _ := groupKind(g.Type)
	parts := []string{
		g.Name,
		groupKindText(kind),
		railNow(g),
		strconv.Itoa(g.Stats.Available) + "/" + strconv.Itoa(g.Stats.Total),
		locales.ProxiesGroupMembers(g.Stats.Total),
	}
	if hit, ok := railHitCount(g, prefs); ok {
		parts = append(parts, locales.ProxiesRailMatches(hit))
	}
	if hasActiveProxyFilters(prefs) && len(g.Nodes) != g.Stats.Total {
		parts = append(parts, locales.ProxiesGroupMembersShown(len(g.Nodes), g.Stats.Total))
	}
	if !g.Selectable {
		parts = append(parts, locales.ProxiesReadonly())
	}
	return strings.Join(parts, "，")
}
