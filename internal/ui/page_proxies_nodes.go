package ui

import (
	"strings"

	mygoui "github.com/egoist/mygo/ui"
	ggbutton "github.com/kevintao/goglass/components/button"

	"github.com/myclash/myclash/internal/app"
	"github.com/myclash/myclash/internal/ui/icons"
	"github.com/myclash/myclash/internal/ui/theme"
	"github.com/myclash/myclash/internal/ui/widget"
	"github.com/myclash/myclash/locales"
)

// proxyNodeTrailing 绘制紧凑模式 goglass/listbox 单项右侧的延迟测速与收藏（或进入子组）按钮。
func (s *Shell) proxyNodeTrailing(
	c *mygoui.Context, g app.GroupView, n app.NodeView, p theme.Palette, nested, blocked bool,
) {
	s.proxyDelayButton(c, g, n, p, 0)
	if nested {
		s.nestedEnterAction(c, g.Name, n.Name, blocked)
		return
	}
	s.proxyFavoriteButton(c, p, n)
}

// proxyDetailedTableRow 绘制详细表格的单行五列内容：节点、协议、地区、延迟、收藏。
func (s *Shell) proxyDetailedTableRow(
	c *mygoui.Context, g app.GroupView, n app.NodeView, p theme.Palette,
	selected, nested bool, childNow string, hasChild, blocked bool,
) {
	mygoui.Row(c).FillWidth().MinWidth(0).Gap(theme.SpaceS).AlignItems(mygoui.Center).Children(func() {
		// 节点列：选中标记 + 组图标/地区旗帜 + 节点名称。
		mygoui.Row(c).Grow(1).MinWidth(0).Gap(6).AlignItems(mygoui.Center).Children(func() {
			mygoui.Box(c).Size(14, 14).Center().Shrink(0).Children(func() {
				if selected {
					mygoui.Icon(c, icons.Check).Size(12, 12).TextColor(p.Accent)
				}
			})
			if nested {
				kind, _ := groupKind(n.GroupType)
				mygoui.Icon(c, groupTypeIcon(kind)).Size(14, 14).
					TextColor(railIconColor(kind, selected, p)).Shrink(0)
			} else if n.Region.Flag != "" && !strings.HasPrefix(n.Name, n.Region.Flag) {
				mygoui.Text(c, n.Region.Flag).FontSize(theme.TextBody).SingleLine().Shrink(0)
			}
			mygoui.Text(c, n.Name).
				FontSize(theme.TextRow).
				FontWeight(b2i(selected, 600, 400)).
				TextColor(nodeNameColor(n, p)).
				SingleLine().
				Ellipsis("…").
				MinWidth(0).
				Grow(1)
		})

		// 协议列：浅底协议/组类型徽标。
		mygoui.Row(c).Width(proxyTableProtoWidth).Justify(mygoui.Center).Shrink(0).Children(func() {
			nodeChip(c, p, nodeProtocolText(n), proxyTableProtoWidth-8)
		})

		// 地区列：地区文案或嵌套子组当前成员。
		regionText, regionColor := proxyTableRegionCell(n, nested, childNow, hasChild, blocked, p)
		mygoui.Text(c, regionText).
			Width(proxyTableRegionWidth).
			Shrink(0).
			FontSize(theme.TextSmall).
			TextColor(regionColor).
			SingleLine().
			Ellipsis("…")

		// 延迟列：右对齐可点击延迟测速按钮。
		mygoui.Row(c).Width(proxyTableDelayWidth).Justify(mygoui.End).AlignItems(mygoui.Center).Shrink(0).Children(func() {
			s.proxyDelayButton(c, g, n, p, 0)
		})

		// 收藏列：星标收藏按钮（嵌套组显示「进入」按钮）。
		mygoui.Row(c).Width(proxyTableFavWidth).Justify(mygoui.Center).AlignItems(mygoui.Center).Shrink(0).Children(func() {
			if nested {
				s.nestedEnterAction(c, g.Name, n.Name, blocked)
				return
			}
			s.proxyFavoriteButton(c, p, n)
		})
	})
}

// proxyTableRegionCell 返回详细表格「地区」列的文本与颜色。
func proxyTableRegionCell(
	n app.NodeView, nested bool, childNow string, hasChild, blocked bool, p theme.Palette,
) (string, mygoui.Color) {
	if nested {
		switch {
		case blocked:
			return locales.ProxiesEnterLoop(), p.RedText
		case !hasChild || childNow == "":
			return locales.ProxiesNestedNow(locales.ProxiesGroupNone()), p.TextMuted
		default:
			return locales.ProxiesNestedNow(childNow), p.TextMuted
		}
	}
	return nodeRegionText(n, true), p.TextMuted
}

// proxyDelayButton 绘制可点击的延迟文字按钮；点击只测该节点，不改变当前选择。
func (s *Shell) proxyDelayButton(
	c *mygoui.Context, g app.GroupView, n app.NodeView, p theme.Palette, width float32,
) {
	delay := proxyDelayText(n)
	fg, _ := latencyLook(n, p)
	test := locales.ProxiesTestNode()
	btn := mygoui.ButtonBase(c).
		Height(22).
		Padding(0, 6).
		Radius(11).
		AlignItems(mygoui.Center).
		Justify(mygoui.Center).
		Cursor(mygoui.CursorPointer).
		Label(strings.Join([]string{test, n.Name, delay}, "，")).
		Tooltip(test).
		OnClick(func() {
			s.cancelLocate()
			s.app.TestNode(g.Name, n.Name)
		})
	if btn.Hovered() {
		btn.Background(p.Fill)
	}
	btn.Children(func() {
		mygoui.Text(c, delay).FontSize(theme.TextSmall).FontWeight(500).
			TextColor(fg).SingleLine()
	})
	if width > 0 {
		btn.Width(width)
	}
}

// nestedEnterAction 绘制嵌套组的「进入」图标按钮，循环引用时禁用。
func (s *Shell) nestedEnterAction(c *mygoui.Context, groupName, childName string, blocked bool) {
	tip := locales.ProxiesEnterGroup()
	if blocked {
		tip = locales.ProxiesEnterLoop()
	}
	widget.CapsuleButton(c, "", ggbutton.Ghost, ggbutton.IconXS,
		ggbutton.Leading(icons.ArrowRight), ggbutton.IconSize(11),
		ggbutton.Name(locales.ProxiesEnterGroup()), ggbutton.Tooltip(tip),
		ggbutton.Disabled(blocked), ggbutton.OnClick(func() {
			s.cancelLocate()
			s.enterNestedGroup(groupName, childName)
		}))
}

// nestedGroupNow 返回嵌套组成员指向的子组当前成员；子组不在快照里时报告 false。
func nestedGroupNow(snap app.Snapshot, name string) (string, bool) {
	for _, g := range snap.Proxies.Groups {
		if g.Name == name {
			return g.Now, true
		}
	}
	return "", false
}

// nodeChip 绘制一枚浅底协议/类型小徽标；maxWidth 为 0 时按内容取宽，
// 否则允许收缩并在内部截断。
func nodeChip(c *mygoui.Context, p theme.Palette, text string, maxWidth float32) {
	chip := mygoui.Row(c).
		Height(18).
		Padding(0, 7).
		Radius(5).
		Background(p.Fill).
		AlignItems(mygoui.Center).
		MinWidth(0)
	if maxWidth > 0 {
		chip.MaxWidth(maxWidth).Shrink(1)
	}
	chip.Children(func() {
		mygoui.Text(c, text).
			FontSize(theme.TextMicro).
			TextColor(p.TextMuted).
			SingleLine()
	})
}

// nodeProtocolText 返回协议短标签；具体节点缺协议时用占位文案，
// 成员是嵌套组时显示组类型，避免把组误标成未知协议。
func nodeProtocolText(n app.NodeView) string {
	if n.GroupType != "" {
		kind, _ := groupKind(n.GroupType)
		return groupKindText(kind)
	}
	if n.Protocol == "" {
		return locales.ProxiesProtocolUnknown()
	}
	return n.Protocol
}

// nodeRegionText 返回地区文案：旗帜 + 中文名；未识别时用占位文案。
// 嵌套组成员没有地区。
func nodeRegionText(n app.NodeView, showFlag bool) string {
	if n.Region.Code == "" && n.Region.Label == "" {
		if n.GroupType != "" {
			return ""
		}
		return locales.ProxiesRegionUnknown()
	}
	label := n.Region.Label
	if label == "" {
		label = n.Region.Code
	}
	if n.Region.Code == "" {
		return locales.ProxiesRegionUnknown()
	}
	if showFlag && n.Region.Flag != "" {
		return n.Region.Flag + " " + label
	}
	return label
}

// nodeCardLabel 拼出节点项的读屏名：具体节点是名称、协议、地区、延时与状态；
// 嵌套组成员则是子组名、组与子组当前成员，与交互契约一致。
func nodeCardLabel(
	n app.NodeView, selected, nested bool, childNow string, hasChild bool,
) string {
	if nested {
		now := childNow
		if !hasChild || now == "" {
			now = locales.ProxiesGroupNone()
		}
		return strings.Join([]string{n.Name, locales.ProxiesGroupNode(), now}, "，")
	}
	parts := []string{
		n.Name,
		nodeProtocolText(n),
		nodeRegionText(n, true),
		proxyDelayText(n),
		nodeStatusText(n, selected),
	}
	return strings.Join(parts, "，")
}

// nodeStatusText 返回节点状态：已选择、可用或不可用。颜色之外必须同时
// 有文字，颜色不是唯一信息载体。
func nodeStatusText(n app.NodeView, selected bool) string {
	switch {
	case selected:
		return locales.ProxiesSelected()
	case !n.Available:
		return locales.ProxiesUnavailable()
	default:
		return locales.ProxiesAvailable()
	}
}

// latencyLook 按可用性与延时档位返回前景与底色；测速中使用中性色。
func latencyLook(n app.NodeView, p theme.Palette) (fg, bg mygoui.Color) {
	switch {
	case n.Testing:
		return p.TextMuted, mygoui.Transparent
	case !n.Available:
		return p.RedText, p.Red.Alpha(0.10)
	case n.Delay > 0 && n.Delay <= 150:
		return p.GreenText, mygoui.Transparent
	case n.Delay > 0 && n.Delay <= 300:
		return p.OrangeText, p.Orange.Alpha(0.10)
	case n.Delay > 0:
		return p.OrangeText, p.Orange.Alpha(0.10)
	}
	return p.TextMuted, mygoui.Transparent
}

// nodeNameColor 在节点不可用时把名称一并弱化，颜色不是唯一信息载体。
func nodeNameColor(n app.NodeView, p theme.Palette) mygoui.Color {
	if !n.Available {
		return p.TextMuted
	}
	return p.Text
}

// proxyDelayText 把节点的测速状态写成一行文字；测速中优先显示进度提示。
func proxyDelayText(n app.NodeView) string {
	switch {
	case n.Testing:
		return locales.ProxiesTesting()
	case n.Delay > 0:
		return locales.ProxiesDelay(n.Delay)
	case n.Available:
		return locales.ProxiesUntested()
	default:
		return locales.ProxiesUnavailable()
	}
}
