package ui

import (
	mygoui "github.com/egoist/mygo/ui"

	"github.com/myclash/myclash/internal/app"
	"github.com/myclash/myclash/internal/ui/icons"
	"github.com/myclash/myclash/internal/ui/theme"
	"github.com/myclash/myclash/internal/ui/widget"
	"github.com/myclash/myclash/locales"
)

// 首页快捷控制的版面常量。
const (
	// homeGroupMenuWidth 是策略组下拉浮层的宽度。
	homeGroupMenuWidth float32 = 300
	// homeNodeMenuWidth 是节点下拉浮层的宽度。
	homeNodeMenuWidth float32 = 320
	// homeNodeMenuItems 是节点下拉浮层直接列出的行数，其余收进「查看全部」。
	homeNodeMenuItems = 8
)

// homePage 在没有配置时给出导入引导，有配置时展示首屏、快捷控制与双图。
//
// 版式与设计稿的首页一致：首屏概览在上，快捷控制居中，实时网速与流量统计
// 并排在下，块与块之间留 16 DIP。
func (s *Shell) homePage(c *mygoui.Context, snap app.Snapshot, p theme.Palette) {
	s.pageShell(c, p, locales.NavHome(), nil, func() {
		if snap.Run.MixedPort > 0 {
			widget.Pill(c, p, locales.PortLabel(snap.Run.MixedPort),
				p.TextMuted, p.Fill, mygoui.Transparent)
		}
		if widget.SmallButton(c, p, icons.Link, locales.HomeImportAction(), false).Clicked() {
			s.importDlg.Open = true
		}
	}, func() {
		mygoui.Scroll(c).
			Grow(1).
			Padding(theme.PagePaddingY, theme.PagePaddingX, theme.PagePaddingBottom).
			Gap(theme.SpaceL).
			Children(func() {
				s.homeHero(c, snap, p)
				if snap.Run.Phase == app.PhaseFailed {
					s.coreBanner(c, snap, p)
				}
				if !snap.Home.Profile.HasProfile {
					s.homeEmpty(c, snap, p)
					return
				}
				if len(snap.Proxies.Groups) > 0 {
					s.homeQuick(c, snap, p)
				}
				s.homeCharts(c, snap, p)
			})
	})
}

// homeHero 是首页顶部的当前出口概览。
func (s *Shell) homeHero(c *mygoui.Context, snap app.Snapshot, p theme.Palette) {
	node, delay := s.homeExit(snap)

	hero := mygoui.Row(c).
		Padding(20, theme.SpaceXL).
		Gap(20).
		Radius(theme.RadiusHero).
		AlignItems(mygoui.Center).
		Border(1, p.CardBorder).
		InsetShadow(0, 1, 0, 0, p.HeroInsetTop).
		InsetShadow(0, 0, 0, 0.5, p.HeroInsetEdge).
		Shadow(0, 10, 40, 0, p.HeroShadow)
	hero.Draw(func(pt *mygoui.Painter, r mygoui.Rect) {
		paintHero(pt, r, p)
	})
	hero.Children(func() {
		widget.IconTile(c, 52, 15, p.Accent, p.Purple, p.AccentText, icons.Bolt, 26)
		s.heroBody(c, snap, p, node)
		widget.Ring(c, p, 78, delayFraction(delay), delayValue(delay),
			locales.HeroDelayUnit(), delayColor(delay, p))
	})
}

// homeExit 返回首页当前出口的节点名与延迟：优先取快捷控制里的策略组，
// 没有时退回代理页汇总出的当前选择。
func (s *Shell) homeExit(snap app.Snapshot) (string, int) {
	if g, ok := s.homeGroupView(snap); ok {
		if node := s.homeNodeName(g); node != "" {
			return node, nodeDelay(g, node)
		}
	}
	return snap.Proxies.ActiveNode, snap.Proxies.ActiveDelay
}

// paintHero 绘制首屏卡片的渐变与两处光斑：右上冷光、左下暖光。
func paintHero(pt *mygoui.Painter, r mygoui.Rect, p theme.Palette) {
	pt.FillGradient(r, mygoui.LinearGradient{
		Angle: 135,
		Stops: []mygoui.GradientStop{
			{Color: p.HeroFrom, At: 0},
			{Color: p.HeroMid, At: 0.55},
			{Color: p.HeroTo, At: 1},
		},
		Oklab: true,
	}, theme.RadiusHero)
	pt.FillRadialGradient(r, mygoui.RadialGradient{
		Center: mygoui.Point{X: 1.0, Y: 0},
		Radius: 420,
		Stops: []mygoui.GradientStop{
			{Color: p.CardHighlight.Alpha(0.30), At: 0},
			{Color: mygoui.Transparent, At: 1},
		},
	}, theme.RadiusHero)
	pt.FillRadialGradient(r, mygoui.RadialGradient{
		Center: mygoui.Point{X: 0, Y: 1.0},
		Radius: 380,
		Stops: []mygoui.GradientStop{
			{Color: p.HeroTo.Alpha(0.12), At: 0},
			{Color: mygoui.Transparent, At: 1},
		},
	}, theme.RadiusHero)
}

// heroBody 绘制眉标、标题与状态胶囊。
func (s *Shell) heroBody(c *mygoui.Context, snap app.Snapshot, p theme.Palette, node string) {
	mygoui.Column(c).Grow(1).AlignItems(mygoui.Start).Children(func() {
		mygoui.Text(c, locales.HeroEyebrow()).
			FontSize(theme.TextEyebrow).
			FontWeight(600).
			LetterSpacing(0.63).
			TextColor(p.TextMuted).
			SingleLine().
			Padding(0, 0, 3, 0)
		mygoui.Text(c, heroTitle(snap, node)).
			FontSize(theme.TextHero).
			FontWeight(600).
			LetterSpacing(-0.38).
			TextColor(p.Text).
			SingleLine().
			Padding(0, 0, 9, 0)
		heroPills(c, snap, p)
	})
}

// heroTitle 返回首屏标题：当前出口，无出口时说明原因。
func heroTitle(snap app.Snapshot, node string) string {
	switch {
	case node != "":
		return node
	case !snap.Home.Profile.HasProfile:
		return locales.HeroNoProfile()
	default:
		return locales.HomeNoNode()
	}
}

// heroPills 绘制 Hero 底部的状态与订阅。
func heroPills(c *mygoui.Context, snap app.Snapshot, p theme.Palette) {
	mygoui.Row(c).Gap(theme.SpaceXS).Wrap().Children(func() {
		text, fg, bg, dot := runStatus(snap, p)
		widget.Pill(c, p, text, fg, bg, dot)
		if snap.Home.Profile.HasProfile && snap.Home.Profile.Name != "" {
			widget.Pill(c, p, locales.HomeSubscription(snap.Home.Profile.Name),
				p.TextMuted, p.Fill, mygoui.Transparent).MaxWidth(320)
		}
		if snap.Home.RulesCount > 0 || snap.Run.Phase == app.PhaseReady {
			widget.Pill(c, p, locales.HomeRulesCount(snap.Home.RulesCount),
				p.TextMuted, p.Fill, mygoui.Transparent)
		}
	})
}

// homeGroupView 返回首页快捷控制正在操作的策略组。
//
// 选择按组名记在外壳里；组被新配置替换后自动回落到第一个有当前选择的组。
func (s *Shell) homeGroupView(snap app.Snapshot) (app.GroupView, bool) {
	groups := snap.Proxies.Groups
	if len(groups) == 0 {
		return app.GroupView{}, false
	}
	for _, g := range groups {
		if g.Name == s.homeGroup {
			return g, true
		}
	}
	chosen := groups[0]
	for _, g := range groups {
		if g.Now != "" {
			chosen = g
			break
		}
	}
	s.homeGroup = chosen.Name
	return chosen, true
}

// homeQuick 是快捷控制卡：模式、策略组与节点。
func (s *Shell) homeQuick(c *mygoui.Context, snap app.Snapshot, p theme.Palette) {
	group, ok := s.homeGroupView(snap)
	if !ok {
		return
	}

	card := widget.Card(c, p).
		Padding(12, theme.SpaceL, 12, theme.SpaceL).
		Gap(0)
	card.Children(func() {
		mygoui.Row(c).
			Gap(theme.SpaceL).
			AlignItems(mygoui.End).
			Children(func() {
				s.homeModeField(c, snap, p)
				quickDivider(c, p)
				s.homeGroupField(c, snap, p, group)
				quickDivider(c, p)
				s.homeNodeField(c, p, group)
			})
	})
}

// quickDivider 绘制快捷控制字段之间的竖分隔线。
func quickDivider(c *mygoui.Context, p theme.Palette) {
	mygoui.Box(c).
		Width(1).
		Background(p.Separator).
		AlignSelf(mygoui.Stretch).
		Margin(2, 0, 2, 0)
}

// quickField 返回一列带小标题的快捷控制字段。
func quickField(c *mygoui.Context, p theme.Palette, label string) mygoui.Element {
	return mygoui.Column(c).Gap(5).AlignItems(mygoui.Stretch).Children(func() {
		mygoui.Text(c, label).
			FontSize(theme.TextEyebrow).
			FontWeight(600).
			LetterSpacing(0.42).
			TextColor(p.TextMuted).
			SingleLine().
			Padding(0, 2, 0, 0)
	})
}

// homeModeField 绘制模式分段控件。
func (s *Shell) homeModeField(c *mygoui.Context, snap app.Snapshot, p theme.Palette) {
	if s.pendingMode != "" && s.pendingMode == snap.Run.Mode {
		s.pendingMode = ""
	}
	if s.pendingMode == "" {
		s.modeIndex = modeIndex(snap.Run.Mode)
	}

	field := quickField(c, p, locales.HomeQuickMode())
	field.Children(func() {
		track := widget.SegmentTrack(c, p)
		track.Label(locales.HomeQuickMode())
		track.Children(func() {
			for i, label := range []string{
				locales.TrayModeRule(), locales.TrayModeGlobal(), locales.TrayModeDirect(),
			} {
				seg := widget.SegmentSized(c, p, label, i == s.modeIndex,
					theme.SegmentHeightLarge)
				if seg.Clicked() && i != s.modeIndex {
					s.modeIndex = i
					s.pendingMode = modeAt(i)
					s.app.SetMode(s.pendingMode)
				}
			}
		})
	})
}

// homeGroupField 绘制策略组下拉字段。
func (s *Shell) homeGroupField(
	c *mygoui.Context, snap app.Snapshot, p theme.Palette, group app.GroupView,
) {
	quickField(c, p, locales.HomeQuickGroup()).
		Grow(1).
		Children(func() {
			sel := widget.FieldSelect(c, p, &s.homeGroup)
			sel.Trigger.FillWidth().Label(locales.HomeGroupSelect())
			sel.Trigger.Children(func() {
				groupGlyph(c, p, group.Name)
				mygoui.Text(c, group.Name).
					FontSize(theme.TextBody).
					FontWeight(500).
					TextColor(p.Text).
					SingleLine().
					Grow(1)
				kind, _ := groupKind(group.Type)
				text, fg, bg := groupBadge(kind, p)
				widget.TypeBadge(c, p, text, fg, bg)
				mygoui.Icon(c, icons.Chevron).FontSize(10).TextColor(p.TextFaint)
			})
			sel.Popup(func(panel mygoui.Element) {
				s.homeGroupMenu(c, snap, p, sel, panel)
			})
		})
}

// homeGroupMenu 填充策略组下拉：每组一行，显示当前节点与类型徽标。
func (s *Shell) homeGroupMenu(
	c *mygoui.Context, snap app.Snapshot, p theme.Palette,
	sel mygoui.SelectParts[string], panel mygoui.Element,
) {
	widget.SelectPanel(panel, p, homeGroupMenuWidth)
	widget.SelectHead(c, p, locales.HomeGroupMenuTitle())
	for _, g := range snap.Proxies.Groups {
		item := sel.Item(g.Name).
			Padding(7, 8).
			Radius(theme.RadiusButton).
			Gap(theme.SpaceS).
			AlignItems(mygoui.Center)
		if item.Highlighted() {
			item.Background(p.Fill)
		}
		if g.Name == s.homeGroup {
			item.Background(p.AccentSoft)
		}
		item.Children(func() {
			check := mygoui.Icon(c, icons.Check).
				FontSize(14).
				TextColor(p.Accent)
			if g.Name != s.homeGroup {
				check.Opacity(0)
			}
			groupGlyph(c, p, g.Name)
			mygoui.Column(c).Grow(1).Gap(1).Children(func() {
				mygoui.Text(c, g.Name).
					FontSize(theme.TextBody).
					FontWeight(500).
					TextColor(p.Text).
					SingleLine()
				if g.Now != "" {
					mygoui.Text(c, locales.ProxiesGroupNow(g.Now)).
						FontSize(theme.TextEyebrow).
						TextColor(p.TextMuted).
						SingleLine()
				}
			})
			kind, _ := groupKind(g.Type)
			text, fg, bg := groupBadge(kind, p)
			widget.TypeBadge(c, p, text, fg, bg)
		})
	}
	widget.SelectFoot(c, p, locales.HomeGroupMenuFoot())
}

// homeNodeField 绘制节点下拉字段与测速按钮。
func (s *Shell) homeNodeField(c *mygoui.Context, p theme.Palette, group app.GroupView) {
	kind, readonly := groupKind(group.Type)
	node := s.homeNodeName(group)

	quickField(c, p, locales.HomeQuickNode()).
		Grow(1.35).
		Children(func() {
			mygoui.Row(c).Gap(theme.SpaceTiny).AlignItems(mygoui.Center).Children(func() {
				sel := widget.FieldSelect(c, p, &node)
				s.homeNodeTrigger(c, p, group, kind, readonly, node, sel.Trigger)
				sel.Popup(func(panel mygoui.Element) {
					s.homeNodeMenu(c, p, group, kind, readonly, node, sel, panel)
				})
				s.homeNodeChoose(group, readonly, node)

				if widget.IconButton(c, p, icons.Refresh, locales.HomeTestGroup(), false).
					Clicked() {
					s.app.TestGroup(group.Name)
				}
			})
		})
}

// homeNodeTrigger 绘制节点字段的触发内容：状态点、节点名、延迟与箭头。
func (s *Shell) homeNodeTrigger(
	c *mygoui.Context, p theme.Palette, group app.GroupView,
	kind string, readonly bool, node string, trigger mygoui.Element,
) {
	trigger.Grow(1).Label(locales.HomeNodeSelect())
	if readonly {
		trigger.BorderStyle(mygoui.BorderDashed).Tooltip(readonlyNote(kind))
	} else {
		trigger.Tooltip(locales.HomeNodeSelect())
	}
	delay := nodeDelay(group, node)
	available := nodeAvailable(group, node)
	groupType := nodeGroupType(group, node)
	label := node
	if label == "" {
		label = "—"
	}
	trigger.Children(func() {
		dot := p.Green
		switch {
		case readonly:
			dot = p.Accent
		case delay <= 0 && !available && groupType == "":
			dot = p.Red
		case delay <= 0 && groupType != "":
			dot = p.TextFaint
		}
		mygoui.Box(c).Size(7, 7).Radius(4).Background(dot).
			Shadow(0, 0, 0, 3, dot.Alpha(0.12))
		mygoui.Text(c, label).
			FontSize(theme.TextBody).
			FontWeight(500).
			TextColor(p.Text).
			SingleLine().
			Grow(1)
		mygoui.Text(c, nodeDelayText(delay, available, groupType)).
			FontSize(theme.TextMicro).
			TextColor(p.TextMuted).
			SingleLine()
		mygoui.Icon(c, icons.Chevron).FontSize(10).TextColor(p.TextFaint)
	})
}

// homeNodeMenu 填充节点下拉：手动组只列前几个节点，自动组整组只读。
func (s *Shell) homeNodeMenu(
	c *mygoui.Context, p theme.Palette, group app.GroupView,
	kind string, readonly bool, node string, sel mygoui.SelectParts[string],
	panel mygoui.Element,
) {
	widget.SelectPanel(panel, p, homeNodeMenuWidth)
	widget.SelectHead(c, p, locales.HomeNodeMenuTitle(group.Name))
	nodes := group.Nodes
	showAll := false
	if !readonly && len(nodes) > homeNodeMenuItems {
		nodes = nodes[:homeNodeMenuItems]
		showAll = true
	}
	for _, n := range nodes {
		homeNodeItem(c, p, sel, n, node, readonly)
	}
	if showAll {
		if widget.MenuAction(c, p, locales.ProxiesShowAll(len(group.Nodes))).Clicked() {
			sel.SetOpen(false)
			s.Navigate("/proxies")
		}
	}
	if readonly {
		widget.SelectFoot(c, p, readonlyNote(kind))
		return
	}
	if widget.MenuAction(c, p, locales.HomeTestGroup()).Clicked() {
		sel.SetOpen(false)
		s.app.TestGroup(group.Name)
	}
}

// homeNodeItem 绘制节点下拉的一行：勾选、节点名与延迟。
func homeNodeItem(
	c *mygoui.Context, p theme.Palette, sel mygoui.SelectParts[string],
	n app.NodeView, node string, readonly bool,
) {
	item := sel.Item(n.Name).
		Padding(7, 8).
		Radius(theme.RadiusButton).
		Gap(theme.SpaceS).
		AlignItems(mygoui.Center)
	if readonly {
		item.Disabled(true)
	} else if item.Highlighted() {
		item.Background(p.Fill)
	}
	if n.Name == node {
		item.Background(p.AccentSoft)
	}
	item.Children(func() {
		check := mygoui.Icon(c, icons.Check).
			FontSize(14).
			TextColor(p.Accent)
		if n.Name != node {
			check.Opacity(0)
		}
		mygoui.Text(c, n.Name).
			FontSize(theme.TextBody).
			TextColor(p.Text).
			SingleLine().
			Grow(1)
		if n.GroupType != "" {
			kind, _ := groupKind(n.GroupType)
			text, fg, bg := groupBadge(kind, p)
			widget.TypeBadge(c, p, text, fg, bg)
		}
		mygoui.Text(c, nodeDelayText(n.Delay, n.Available, n.GroupType)).
			FontSize(theme.TextMicro).
			TextColor(p.TextMuted).
			SingleLine()
	})
}
