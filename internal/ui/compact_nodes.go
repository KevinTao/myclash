package ui

import (
	"slices"
	"strings"

	mygoui "github.com/egoist/mygo/ui"
	ggbutton "github.com/kevintao/goglass/components/button"

	"github.com/myclash/myclash/internal/app"
	"github.com/myclash/myclash/internal/ui/icons"
	"github.com/myclash/myclash/internal/ui/theme"
	"github.com/myclash/myclash/internal/ui/widget"
	"github.com/myclash/myclash/locales"
)

const (
	compactNodeRowHeight  = 28
	compactNodeDelayWidth = 88
)

// compactNodeState 描述紧凑节点行的选中与交互可用状态。
type compactNodeState struct {
	selected, selecting bool
	canSelect, canTest  bool
}

// compactNodeControlsReady 判断内核与模式是否处于可操作紧凑节点列表的就绪态。
func compactNodeControlsReady(snap app.Snapshot) bool {
	return snap.Run.Phase == app.PhaseReady && snap.Run.ModePending == "" && !snap.System.Tun.Starting
}

// compactNodeTools 将组下拉、收藏筛选和整组测速放在同一行，返回当前组名。
func (s *Shell) compactNodeTools(
	c *mygoui.Context, p theme.Palette, groups []app.GroupView, group app.GroupView, width float32, canTest bool,
	favoritesOnly *bool,
) string {
	selected := group.Name
	mygoui.Row(c).Gap(theme.SpaceXS).AlignItems(mygoui.Center).Shrink(0).Children(func() {
		if len(groups) > 1 {
			mygoui.Box(c).Grow(1).Basis(0).MinWidth(0).Children(func() {
				compactNodeGroupSelect(c, p, groups, &selected, width)
			})
		} else {
			mygoui.Text(c, group.Name).FontSize(theme.TextBody).TextColor(p.Text).
				SingleLine().Ellipsis("…").MinWidth(0).Grow(1).Shrink(1).
				Tooltip(group.Name)
		}
		if len(group.Nodes) > 0 {
			compactFavoritesToggle(c, p, favoritesOnly)
			testing := slices.ContainsFunc(group.Nodes, func(n app.NodeView) bool { return n.Testing })
			label := locales.HomeTestGroup()
			if widget.CapsuleButton(c, "", ggbutton.Outline, ggbutton.IconSM,
				buttonSkin(p), ggbutton.Leading(icons.GroupAuto),
				ggbutton.Name(label), ggbutton.Tooltip(label),
				ggbutton.Disabled(!canTest), ggbutton.Loading(testing),
			).Clicked() {
				s.app.TestGroup(group.Name)
			}
		}
	})
	return selected
}

// compactFavoritesToggle 切换此节点列表的收藏筛选。
func compactFavoritesToggle(c *mygoui.Context, p theme.Palette, favoritesOnly *bool) {
	variant, icon := ggbutton.Outline, icons.Star
	if *favoritesOnly {
		variant, icon = ggbutton.Primary, icons.StarFill
	}
	label := locales.ProxiesFilterFavorite()
	button := widget.CapsuleButton(c, "", variant, ggbutton.IconSM,
		buttonSkin(p), ggbutton.Leading(icon), ggbutton.Name(label), ggbutton.Tooltip(label)).
		AccessSelected(*favoritesOnly)
	if button.Clicked() {
		*favoritesOnly = !*favoritesOnly
		c.Invalidate()
	}
}

// proxyFavoriteButton 添加或取消收藏，点击动作独立于选节点和测速。
func (s *Shell) proxyFavoriteButton(c *mygoui.Context, p theme.Palette, node app.NodeView) mygoui.Element {
	label, icon, fg := locales.ProxiesAddFavorite(node.Name), icons.Star, p.TextMuted
	if node.Favorite {
		label, icon, fg = locales.ProxiesRemoveFavorite(node.Name), icons.StarFill, p.OrangeText
	}
	btn := mygoui.ButtonBase(c).
		Size(24, 24).
		Radius(12).
		Center().
		Shrink(0).
		Cursor(mygoui.CursorPointer).
		Label(label).
		Tooltip(label).
		AccessSelected(node.Favorite).
		OnClick(func() {
			logUIFailure("保存节点收藏失败", s.app.SetProxyFavorite(node.Name, !node.Favorite))
		})
	if btn.Hovered() {
		btn.Background(p.Fill)
	}
	btn.Children(func() {
		mygoui.Icon(c, icon).Size(14, 14).TextColor(fg)
	})
	return btn
}

// compactNodeGroupSelect 渲染紧凑节点工具栏中的策略组下拉选择器。
func compactNodeGroupSelect(
	c *mygoui.Context, p theme.Palette, groups []app.GroupView, selected *string, width float32,
) {
	sel := widget.FieldSelect(c, p, selected)
	sel.Trigger.Label(locales.HomeGroupSelect()).Tooltip(*selected).FocusRing(true).Children(func() {
		mygoui.Text(c, *selected).FontSize(theme.TextBody).TextColor(p.Text).
			SingleLine().Ellipsis("…").MinWidth(0).Grow(1).Shrink(1)
		mygoui.Icon(c, icons.Chevron).Size(12, 12).TextColor(p.TextMuted).Shrink(0)
	})
	sel.Popup(func(panel mygoui.Element) {
		widget.SelectPanel(panel, p, width)
		mygoui.Scroll(c).MaxHeight(200).Children(func() {
			for _, group := range groups {
				item := sel.Item(group.Name).Label(group.Name).Padding(6, 8).
					Radius(theme.RadiusButton).Gap(theme.SpaceS).AlignItems(mygoui.Center)
				if item.Highlighted() {
					item.Background(p.Fill)
				}
				item.Children(func() {
					mygoui.Text(c, group.Name).FontSize(theme.TextBody).TextColor(p.Text).
						SingleLine().Ellipsis("…").MinWidth(0).Grow(1).Shrink(1)
					kind, _ := groupKind(group.Type)
					label, fg, bg := groupBadge(kind, p)
					widget.TypeBadge(c, p, label, fg, bg)
				})
			}
		})
	})
}

// filterCompactNodes 按收藏状态、名称或地区过滤节点。
func filterCompactNodes(nodes []app.NodeView, query string, favoritesOnly bool) []app.NodeView {
	query = strings.ToLower(strings.TrimSpace(query))
	if query == "" && !favoritesOnly {
		return nodes
	}
	var matches []app.NodeView
	for _, node := range nodes {
		if favoritesOnly && !node.Favorite {
			continue
		}
		if strings.Contains(strings.ToLower(node.Name), query) ||
			strings.Contains(strings.ToLower(node.Region.Label), query) {
			matches = append(matches, node)
		}
	}
	return matches
}

// compactNodeEmptyText 区分当前组没有收藏与搜索没有命中。
func compactNodeEmptyText(query string, favoritesOnly bool) string {
	if favoritesOnly && query == "" {
		return locales.ProxiesNoFavorites()
	}
	return locales.ProxiesFilterNoMatch()
}

// compactNodeRow 在左侧选择节点，右侧独立显示延时并发起测速。
func (s *Shell) compactNodeRow(
	c *mygoui.Context, p theme.Palette, group string, node app.NodeView, state compactNodeState,
) bool {
	row := mygoui.Row(c).Height(compactNodeRowHeight).Shrink(0).
		Radius(theme.RadiusButton).AlignItems(mygoui.Center)
	if state.selected {
		row.Background(p.AccentSoft)
	}
	tooltip := node.Name
	if node.Region.Label != "" && node.Region.Label != "未标注" {
		tooltip += " · " + node.Region.Label
	}
	clicked := false
	row.Children(func() {
		choose := ggbutton.New(c, "", ggbutton.Ghost, ggbutton.IconSM,
			ggbutton.Name(node.Name), ggbutton.Tooltip(tooltip), ggbutton.Disabled(!state.canSelect),
			ggbutton.Content(func() {
				mygoui.Row(c).FillWidth().MinWidth(0).Padding(0, theme.SpaceXS).
					Gap(theme.SpaceXS).AlignItems(mygoui.Center).Children(func() {
					if state.selecting {
						mygoui.Spinner(c).Size(12, 12).Shrink(0)
					} else {
						check := mygoui.Icon(c, icons.Check).Size(12, 12).Shrink(0).TextColor(p.Accent)
						if !state.selected {
							check.Opacity(0)
						}
					}
					mygoui.Text(c, node.Name).FontSize(theme.TextBody).TextColor(p.Text).
						SingleLine().Ellipsis("…").MinWidth(0).Grow(1).Shrink(1)
				})
			})).Basis(0).Grow(1).Shrink(1).MinWidth(0).Justify(mygoui.Start).
			AccessSelected(state.selected).Busy(state.selecting)
		clicked = state.canSelect && choose.Clicked()
		if node.GroupType == "" {
			s.proxyFavoriteButton(c, p, node)
		}
		s.compactNodeDelay(c, p, group, node, state.canTest)
	})
	return clicked
}

// compactNodeDelay 渲染紧凑节点行右侧的延时文本或单节点测速按钮。
func (s *Shell) compactNodeDelay(c *mygoui.Context, p theme.Palette, group string, node app.NodeView, enabled bool) {
	label := nodeDelayText(node.Delay, node.Available, node.GroupType)
	color := delayColor(node.Delay, p)
	switch {
	case node.Testing:
		label, color = locales.ProxiesTesting(), p.TextMuted
	case node.Delay <= 0 && node.GroupType == "" && node.Available:
		label = locales.ProxiesUntested()
	}
	if node.GroupType != "" {
		mygoui.Row(c).Width(compactNodeDelayWidth).Shrink(0).Padding(0, theme.SpaceXS).
			Justify(mygoui.End).Children(func() {
			mygoui.Text(c, label).FontSize(theme.TextMicro).TextColor(color).SingleLine()
		})
		return
	}

	name := locales.ProxiesTestNode() + " · " + node.Name
	button := widget.CapsuleButton(c, "", ggbutton.Ghost, ggbutton.IconSM,
		ggbutton.Name(name), ggbutton.Tooltip(name), ggbutton.Disabled(!enabled || node.Testing),
		ggbutton.Content(func() {
			mygoui.Row(c).FillWidth().MinWidth(0).Padding(0, theme.SpaceXS).
				Gap(theme.SpaceXS).Justify(mygoui.End).AlignItems(mygoui.Center).Children(func() {
				if node.Testing {
					mygoui.Spinner(c).Size(11, 11).Shrink(0)
				} else {
					mygoui.Icon(c, icons.GroupAuto).Size(11, 11).Shrink(0).TextColor(p.TextMuted)
				}
				mygoui.Text(c, label).FontSize(theme.TextMicro).TextColor(color).SingleLine().Ellipsis("…")
			})
		})).Width(compactNodeDelayWidth).Justify(mygoui.End).Value(label).Busy(node.Testing)
	if button.Clicked() && enabled && !node.Testing {
		s.app.TestNode(group, node.Name)
	}
}
