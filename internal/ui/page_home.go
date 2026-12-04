package ui

import (
	"fmt"
	"strings"

	mygoui "github.com/egoist/mygo/ui"
	ggalert "github.com/kevintao/goglass/components/alert"
	ggbadge "github.com/kevintao/goglass/components/badge"
	ggbutton "github.com/kevintao/goglass/components/button"
	ggcard "github.com/kevintao/goglass/components/card"
	ggempty "github.com/kevintao/goglass/components/empty"
	gginput "github.com/kevintao/goglass/components/input"
	ggpopup "github.com/kevintao/goglass/components/popup"
	ggsegmented "github.com/kevintao/goglass/components/segmented"
	ggseparator "github.com/kevintao/goglass/components/separator"
	ggtheme "github.com/kevintao/goglass/theme"

	"github.com/myclash/myclash/internal/app"
	"github.com/myclash/myclash/internal/ui/icons"
	"github.com/myclash/myclash/internal/ui/theme"
	"github.com/myclash/myclash/locales"
)

// 首页「接管方式」分段控件的三档索引。
const (
	homeTakeoverOff = iota
	homeTakeoverSystem
	homeTakeoverTun
)

// 首页代理控制使用的分段控件与节点浮层宽度。
const (
	homeControlTabsWidth float32 = 228
	homeNodePopoverWidth float32 = 300
)

// homeCard 构造首页使用的 goglass 卡片，跟随当前组件风格设置并叠加顶部微光描边。
func homeCard(c *mygoui.Context, p theme.Palette, accent mygoui.Color, opts ...ggcard.Option) ggcard.Card {
	all := make([]ggcard.Option, 0, len(opts)+1)
	all = append(all, cardSkin(p))
	all = append(all, opts...)
	card := ggcard.New(c, all...)
	if p.Card != p.CardSolid && accent.A > 0 {
		alpha := p.RimAlpha
		if alpha <= 0 {
			alpha = 0.36
		}
		card.DrawOver(func(pt *mygoui.Painter, r mygoui.Rect) {
			if r.W <= 32 {
				return
			}
			bar := mygoui.Rect{X: r.X + 16, Y: r.Y + 0.5, W: r.W - 32, H: 1}
			pt.FillGradient(bar, mygoui.LinearGradient{
				Angle: 90,
				Stops: []mygoui.GradientStop{
					{Color: mygoui.Transparent, At: 0},
					{Color: accent.Alpha(alpha), At: 0.5},
					{Color: mygoui.Transparent, At: 1},
				},
			}, 0)
		})
	}
	return card
}

// homeInfoHeading 统一三张信息卡的标题基线与操作区高度。
func homeInfoHeading(c *mygoui.Context, title string, gt ggtheme.Theme, action func()) {
	mygoui.Row(c).Height(24).AlignItems(mygoui.Center).Gap(6).Children(func() {
		mygoui.Text(c, title).FontSize(theme.TextRow).FontWeight(600).
			TextColor(gt.Foreground).SingleLine()
		if action != nil {
			mygoui.Spacer(c)
			action()
		}
	})
}

// homeProxyControlCard 绘制左上「代理控制」卡片：接管方式与分流模式。
func (s *Shell) homeProxyControlCard(c *mygoui.Context, snap app.Snapshot, p theme.Palette) ggcard.Card {
	gt := ggtheme.Resolve(c)
	return homeCard(c, p, p.Accent,
		ggcard.Small(true),
		ggcard.Content(func() {
			mygoui.Column(c).Gap(4).Children(func() {
				mygoui.Row(c).Gap(6).AlignItems(mygoui.Center).Children(func() {
					mygoui.Text(c, "代理控制").
						FontSize(theme.TextRow).FontWeight(500).TextColor(gt.Foreground).SingleLine().Shrink(0)
					mygoui.Spacer(c)
					s.homeProxyHealthRow(c, snap, p, gt)
				})
				s.homeTakeoverRow(c, snap, p, gt)
				s.homeRoutingModeRow(c, snap, p, gt)
			})
		}),
	)
}

// homeControlRow 返回代理控制卡片内的统一分组条容器。
func homeControlRow(c *mygoui.Context, gt ggtheme.Theme) mygoui.Element {
	return mygoui.Row(c).
		Padding(2, 9).
		Radius(10).
		Background(gt.Muted).
		Border(gt.Hairline, gt.Border).
		AlignItems(mygoui.Center).
		Gap(theme.SpaceM)
}

// homeTakeoverRow 使用 goglass/segmented 绘制「接管方式」行：关闭 / 系统代理 / TUN。
func (s *Shell) homeTakeoverRow(c *mygoui.Context, snap app.Snapshot, p theme.Palette, gt ggtheme.Theme) {
	tun := snap.System.Tun
	sys := snap.Sysproxy
	busy := sys.Busy || tun.Starting
	usable := snap.System.Service.Usable()

	current := homeTakeoverOff
	switch {
	case tun.Enabled || tun.Active:
		current = homeTakeoverTun
	case sys.Enabled:
		current = homeTakeoverSystem
	}
	s.homeTakeoverTab = current

	if !busy {
		if s.homeTakeoverPending >= 0 && (s.homeTakeoverPending == current || sys.Kind != "" || tun.FailureKind != "") {
			if s.homeTakeoverPending != current && (sys.Kind != "" || tun.FailureKind != "") {
				s.homeTakeoverRejectSeq++
			}
			s.homeTakeoverPending = -1
		}
	}

	homeControlRow(c, gt).Children(func() {
		mygoui.Row(c).Gap(8).AlignItems(mygoui.Center).Children(func() {
			mygoui.Text(c, "接管方式").
				FontSize(theme.TextBody).
				FontWeight(500).
				TextColor(gt.MutedText).
				SingleLine()
			switch sys.Kind {
			case "noPrivilege":
				ggbadge.New(c, locales.SysproxyNoPrivilege(), ggbadge.Warning, ggbadge.SM, badgeSkin(p))
			case "unsupported":
				ggbadge.New(c, locales.SysproxyUnsupported(), ggbadge.Warning, ggbadge.SM, badgeSkin(p))
			case "":
			default:
				ggbadge.New(c, locales.SysproxyFailed(), ggbadge.Destructive, ggbadge.SM, badgeSkin(p))
			}
		})
		mygoui.Spacer(c)
		ggsegmented.New(c, current, []ggsegmented.Item{
			{Label: "关闭"},
			{Label: locales.SysproxyModeSystem(), Tint: p.Green},
			{Label: locales.TunLabel(), Tint: p.Purple},
		},
			ggsegmented.SM,
			ggsegmented.Equal(true),
			ggsegmented.Pending(s.homeTakeoverPending),
			ggsegmented.Rejected(s.homeTakeoverRejectSeq),
			ggsegmented.Disabled(busy),
			segmentedSkin(p),
			ggsegmented.Name("接管方式"),
			ggsegmented.OnSelect(func(i int) {
				if busy || i == current {
					return
				}
				switch i {
				case homeTakeoverOff:
					s.homeTakeoverPending = homeTakeoverOff
					if tun.Enabled || tun.Active {
						s.app.DisableTun()
					}
					if sys.Enabled {
						s.app.ApplySysproxy(false)
					}
				case homeTakeoverSystem:
					s.homeTakeoverPending = homeTakeoverSystem
					if tun.Enabled || tun.Active {
						s.app.DisableTun()
					}
					if !sys.Enabled {
						s.app.ApplySysproxy(true)
					}
				case homeTakeoverTun:
					if !usable && !tun.Active {
						s.homeTakeoverRejectSeq++
						s.toggleTun(tun.Active, usable)
						return
					}
					s.homeTakeoverPending = homeTakeoverTun
					if sys.Enabled {
						s.app.ApplySysproxy(false)
					}
					if !tun.Enabled {
						s.toggleTun(tun.Active, usable)
					}
				}
			}),
		).Width(homeControlTabsWidth)
	})
}

// homeRoutingModeRow 使用 goglass/segmented 绘制「分流模式」行：规则 / 全局 / 直连。
func (s *Shell) homeRoutingModeRow(c *mygoui.Context, snap app.Snapshot, p theme.Palette, gt ggtheme.Theme) {
	if snap.Run.ModeRejectSeq != s.modeRejectSeen {
		s.modeRejectSeen = snap.Run.ModeRejectSeq
		s.pendingMode = ""
	}
	if s.pendingMode != "" && s.pendingMode == snap.Run.Mode {
		s.pendingMode = ""
	}
	current := modeIndex(snap.Run.Mode)
	s.modeIndex = current
	pendingIdx := -1
	if s.pendingMode != "" {
		pendingIdx = modeIndex(s.pendingMode)
	}

	homeControlRow(c, gt).Children(func() {
		mygoui.Row(c).Gap(8).AlignItems(mygoui.Center).Children(func() {
			mygoui.Text(c, "分流模式").
				FontSize(theme.TextBody).
				FontWeight(500).
				TextColor(gt.MutedText).
				SingleLine()
			if snap.Run.ModeError != "" {
				ggbadge.New(c, "切换失败", ggbadge.Destructive, ggbadge.SM, badgeSkin(p)).
					Tooltip(snap.Run.ModeError)
			}
		})
		mygoui.Spacer(c)
		ggsegmented.New(c, current, []ggsegmented.Item{
			{Label: locales.TrayModeRule(), Tint: p.Accent},
			{Label: locales.TrayModeGlobal(), Tint: p.Purple},
			{Label: locales.TrayModeDirect(), Tint: p.Green},
		},
			ggsegmented.SM,
			ggsegmented.Equal(true),
			ggsegmented.Pending(pendingIdx),
			ggsegmented.Rejected(snap.Run.ModeRejectSeq),
			segmentedSkin(p),
			ggsegmented.Name("分流模式"),
			ggsegmented.OnSelect(func(i int) {
				next := modeAt(i)
				if next == snap.Run.Mode && s.pendingMode == "" {
					return
				}
				s.pendingMode = next
				s.app.SetMode(next)
			}),
		).Width(homeControlTabsWidth)
	})
}

// homeNodePopup 在液态浮层中选择策略组并查看该组节点。
func (s *Shell) homeNodePopup(
	c *mygoui.Context, trigger ggbutton.Button, snap app.Snapshot, group app.GroupView,
	currentNode string, readonly bool, p theme.Palette,
) {
	ready := compactNodeControlsReady(snap)
	canTest := ready && !snap.Proxies.Testing.Testing
	ggpopup.New(c, trigger, &s.homeNodePopoverOpen, func() {
		chosen := s.compactNodeTools(c, p, homeProxyGroups(snap), group, homeNodePopoverWidth-24, canTest,
			&s.homeNodeFavoritesOnly)
		s.setHomeGroup(chosen)
		if len(group.Nodes) == 0 {
			mygoui.Text(c, locales.ProxiesGroupEmpty()).FontSize(theme.TextSmall).TextColor(p.TextMuted)
			return
		}
		if readonly {
			note := locales.HomeAutoGroupPolicyNote()
			if strings.EqualFold(group.Type, "URLTest") {
				note = locales.HomeAutoGroupNote()
			}
			mygoui.Text(c, note).FontSize(theme.TextSmall).TextColor(p.TextMuted).MaxLines(2)
		}

		gginput.New(c, &s.homeNodeSearch,
			gginput.SM,
			inputSkin(p),
			gginput.Leading(icons.Search),
			gginput.Placeholder(locales.QuickPanelSearchNodes()),
			gginput.Clearable(true),
			gginput.Name(locales.QuickPanelSearchNodes()),
		).FillWidth()

		query := strings.TrimSpace(s.homeNodeSearch)
		nodes := filterCompactNodes(group.Nodes, query, s.homeNodeFavoritesOnly)
		if len(nodes) == 0 {
			mygoui.Text(c, compactNodeEmptyText(query, s.homeNodeFavoritesOnly)).
				FontSize(theme.TextSmall).TextColor(p.TextMuted)
			return
		}
		c.Key(struct {
			group, query  string
			favoritesOnly bool
		}{group.Name, query, s.homeNodeFavoritesOnly})
		host := mygoui.Column(c).Height(float32(min(len(nodes), 8) * compactNodeRowHeight))
		list := mygoui.Local(host, "nodes", func() mygoui.ListState {
			return mygoui.ListState{RowHeight: compactNodeRowHeight}
		})
		list.Key = func(i int) any { return nodes[i].Name }
		selection := snap.Proxies.Selection
		host.Children(func() {
			mygoui.List(c, list, len(nodes), func(i int) {
				node := nodes[i]
				state := compactNodeState{
					selected:  node.Name == currentNode,
					selecting: selection.Pending && selection.Group == group.Name && selection.Node == node.Name,
					canSelect: ready && !readonly && !selection.Pending,
					canTest:   canTest,
				}
				if s.compactNodeRow(c, p, group.Name, node, state) {
					s.homeNodeChoose(group, readonly, node.Name)
					s.homeNodePopoverOpen = false
					c.Invalidate()
				}
			}).Grow(1).Label(locales.HomeNodeMenuTitle(group.Name))
		})
	},
		ggpopup.BottomEnd,
		popupSkin(p),
		ggpopup.Title("选择节点"),
		ggpopup.Width(homeNodePopoverWidth),
		ggpopup.Padding(12),
	)
}

// setHomeGroup 切换首页节点浮层选中的策略组，并清空搜索词与待确认状态。
func (s *Shell) setHomeGroup(name string) {
	if s.homeGroup == name {
		return
	}
	s.homeGroup = name
	s.homeNodeSearch = ""
	s.homePendingGroup, s.homePendingNode = "", ""
}

// homeProxyGroups 使用完整成员，独立于代理页的搜索和筛选。
func homeProxyGroups(snap app.Snapshot) []app.GroupView {
	if snap.Proxies.AllGroups != nil {
		return snap.Proxies.AllGroups
	}
	return snap.Proxies.Groups
}

// homeStatusBar 绘制底部内核状态与混合端口条。
func (s *Shell) homeStatusBar(c *mygoui.Context, snap app.Snapshot, p theme.Palette) {
	gt := ggtheme.Resolve(c)
	statusLabel, _, _, dot := runStatus(snap, p)
	if snap.System.Mode.Degraded {
		statusLabel += locales.ModeDegradedBadge()
	}
	coreText := statusLabel + " · Mihomo"

	mygoui.Column(c).Height(homeStatusHeight).Shrink(0).Children(func() {
		ggseparator.New(c)
		mygoui.Row(c).Grow(1).
			Padding(0, theme.PagePaddingX).
			Gap(12).
			AlignItems(mygoui.Center).
			Children(func() {
				mygoui.Row(c).Gap(8).AlignItems(mygoui.Center).Children(func() {
					mygoui.Box(c).Size(8, 8).Radius(4).Background(dot).
						Shadow(0, 0, 6, 0, dot.Alpha(0.5))
					mygoui.Text(c, coreText).
						FontSize(theme.TextSmall).
						FontWeight(500).
						TextColor(gt.MutedText).
						SingleLine()
				})
				if snap.Run.MixedPort > 0 {
					ggseparator.New(c, ggseparator.Vertical(true), ggseparator.Length(14))
					portText := fmt.Sprintf("混合端口 %d", snap.Run.MixedPort)
					mygoui.Row(c).Gap(6).AlignItems(mygoui.Center).Children(func() {
						mygoui.Text(c, portText).
							FontSize(theme.TextSmall).
							FontWeight(500).
							TextColor(gt.MutedText).
							SingleLine()
						if ggbutton.New(c, "", ggbutton.Ghost, ggbutton.IconXS,
							ggbutton.Leading(icons.Clipboard),
							ggbutton.Name("复制混合端口"),
							ggbutton.Tooltip("复制代理地址"),
						).Clicked() {
							addr := fmt.Sprintf("127.0.0.1:%d", snap.Run.MixedPort)
							logUIFailure("复制混合端口失败", s.app.CopyText(addr))
						}
					})
				}
			})
	})
}

// homeGroupView 返回首页快捷控制正在操作的策略组。
//
// 选择按组名记在外壳里；新启动或组被新配置替换后优先沿用持久化的活动组，
// 再回落到第一个有当前选择的组。
func (s *Shell) homeGroupView(snap app.Snapshot) (app.GroupView, bool) {
	groups := homeProxyGroups(snap)
	if len(groups) == 0 {
		s.setHomeGroup("")
		s.homeNodePopoverOpen = false
		return app.GroupView{}, false
	}
	for _, g := range groups {
		if g.Name == s.homeGroup {
			return g, true
		}
	}
	if active := snap.Proxies.ActiveGroup; active != "" {
		for _, g := range groups {
			if g.Name == active && g.Now != "" {
				s.setHomeGroup(g.Name)
				return g, true
			}
		}
	}
	chosen := groups[0]
	for _, g := range groups {
		if g.Now != "" {
			chosen = g
			break
		}
	}
	s.setHomeGroup(chosen.Name)
	return chosen, true
}

// homeEmpty 使用 goglass Empty + Button 绘制无配置时的导入引导。
func (s *Shell) homeEmpty(c *mygoui.Context, snap app.Snapshot, p theme.Palette) {
	mygoui.Column(c).AlignItems(mygoui.Center).Padding(theme.SpaceS, 0).Gap(theme.SpaceS).Children(func() {
		ggempty.New(c, locales.HomeEmptyTitle(),
			ggempty.Description(locales.HomeEmptyBody()),
			ggempty.Icon(icons.Sparkle),
			emptySkin(p),
			ggempty.Action(func() {
				if ggbutton.New(c, locales.HomeImportUrl(), ggbutton.Primary, ggbutton.SM,
					buttonSkin(p), ggbutton.Leading(icons.Link),
				).Clicked() {
					s.importDlg.Open = true
				}
				if ggbutton.New(c, locales.HomeImportFile(), ggbutton.Outline, ggbutton.SM,
					buttonSkin(p), ggbutton.Leading(icons.File),
				).Clicked() {
					s.pickAndImport()
				}
			}),
		).MaxWidth(600)
		if msg := statusText(snap.Home.Import); msg != "" {
			mygoui.Text(c, msg).FontSize(theme.TextBody).TextColor(p.RedText).AlignSelf(mygoui.Center)
		}
	})
}

// coreBanner 使用 goglass Alert 在首页顶部提示内核失败，并给出重试入口。
func (s *Shell) coreBanner(c *mygoui.Context, snap app.Snapshot, p theme.Palette) {
	desc := locales.CoreFailedHint()
	if snap.Run.FailureDetail != "" {
		desc += "\n" + snap.Run.FailureDetail
	}
	ggalert.New(c, locales.CoreFailedTitle(),
		ggalert.Destructive,
		ggalert.Description(desc),
		ggalert.Action(locales.CoreRetry(), func() {
			s.app.Restore()
		}),
		alertSkin(p),
	)
}
