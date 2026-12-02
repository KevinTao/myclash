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
	ggpopover "github.com/kevintao/goglass/components/popover"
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

// homeProxyControlCard 绘制左上「代理控制」卡片：接管方式、分流模式与当前节点选择。
func (s *Shell) homeProxyControlCard(c *mygoui.Context, snap app.Snapshot, p theme.Palette) ggcard.Card {
	gt := ggtheme.Resolve(c)
	return homeCard(c, p, p.Accent,
		ggcard.Small(true),
		ggcard.Content(func() {
			mygoui.Column(c).Gap(4).Children(func() {
				mygoui.Text(c, "代理控制").
					FontSize(theme.TextRow).FontWeight(500).TextColor(gt.Foreground).SingleLine()
				s.homeTakeoverRow(c, snap, p, gt)
				s.homeRoutingModeRow(c, snap, p, gt)
				s.homeActiveNodeRow(c, snap, p, gt)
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

// homeActiveNodeRow 绘制当前代理组、节点名、延迟、测速按钮与「切换节点」弹出层。
func (s *Shell) homeActiveNodeRow(
	c *mygoui.Context, snap app.Snapshot, p theme.Palette, gt ggtheme.Theme,
) {
	group, hasGroup := s.homeGroupView(snap)
	node := ""
	delay := 0
	available := false
	groupType := ""
	readonly := false
	groupLabel := "代理组：—"
	if hasGroup {
		_, readonly = groupKind(group.Type)
		node = s.homeNodeName(group)
		delay = nodeDelay(group, node)
		available = nodeAvailable(group, node)
		groupType = nodeGroupType(group, node)
		groupLabel = fmt.Sprintf("代理组：%s", group.Name)
	}
	nodeDisplay := node
	if nodeDisplay == "" {
		nodeDisplay = locales.HomeNoNode()
	}

	homeControlRow(c, gt).Children(func() {
		mygoui.Column(c).Grow(1).Shrink(1).Gap(2).Children(func() {
			mygoui.Text(c, groupLabel).
				FontSize(theme.TextMicro).
				TextColor(gt.MutedText).
				SingleLine()
			mygoui.Text(c, nodeDisplay).
				FontSize(theme.TextRow).
				FontWeight(600).
				TextColor(gt.Foreground).
				SingleLine()
		})
		if hasGroup {
			delayStr := nodeDelayText(delay, available, groupType)
			mygoui.Text(c, delayStr).
				FontSize(theme.TextBody).
				FontWeight(600).
				TextColor(delayColor(delay, p)).
				SingleLine()

			if ggbutton.New(c, "测速", ggbutton.Outline, ggbutton.SM,
				buttonSkin(p),
				ggbutton.Tooltip(locales.HomeTestGroup()),
			).Clicked() {
				s.app.TestGroup(group.Name)
			}

			switchBtn := ggbutton.New(c, "切换节点", ggbutton.Secondary, ggbutton.SM,
				buttonSkin(p),
				ggbutton.Trailing(icons.Chevron),
				ggbutton.Name(locales.HomeNodeSelect()),
			)
			if switchBtn.Clicked() {
				s.homeNodePopoverOpen = !s.homeNodePopoverOpen
			}
			s.homeNodePopover(c, switchBtn.Element, group, node, readonly, p, gt)
		}
	})
}

// homeNodePopover 使用 goglass Popover + Input + Button 绘制节点选择浮层。
func (s *Shell) homeNodePopover(
	c *mygoui.Context, anchor mygoui.Element, group app.GroupView,
	currentNode string, readonly bool, p theme.Palette, gt ggtheme.Theme,
) {
	ggpopover.New(c, anchor, &s.homeNodePopoverOpen, func() {
		mygoui.Row(c).AlignItems(mygoui.Center).Gap(8).Children(func() {
			mygoui.Text(c, "选择节点").
				FontSize(theme.TextRow).
				FontWeight(600).
				TextColor(gt.Foreground).
				SingleLine()
			mygoui.Spacer(c)
			mygoui.Text(c, group.Name).
				FontSize(theme.TextMicro).
				TextColor(gt.MutedText).
				SingleLine()
		})

		gginput.New(c, &s.homeNodeSearch,
			gginput.SM,
			inputSkin(p),
			gginput.Leading(icons.Search),
			gginput.Placeholder("搜索节点"),
			gginput.Clearable(true),
			gginput.Name("搜索节点"),
		).FillWidth()

		query := strings.ToLower(strings.TrimSpace(s.homeNodeSearch))
		mygoui.Scroll(c).MaxHeight(220).Gap(2).Children(func() {
			matched := 0
			for _, n := range group.Nodes {
				if query != "" && !strings.Contains(strings.ToLower(n.Name), query) {
					continue
				}
				matched++
				selected := n.Name == currentNode
				variant := ggbutton.Ghost
				if selected {
					variant = ggbutton.Secondary
				}
				btn := ggbutton.New(c, "", variant, ggbutton.MD,
					ggbutton.Name(n.Name),
					ggbutton.Disabled(readonly),
					ggbutton.Content(func() {
						mygoui.Row(c).FillWidth().AlignItems(mygoui.Center).Gap(8).Children(func() {
							mygoui.Text(c, n.Name).
								FontSize(theme.TextBody).
								FontWeight(500).
								TextColor(gt.Foreground).
								SingleLine().
								Grow(1)
							mygoui.Text(c, nodeDelayText(n.Delay, n.Available, n.GroupType)).
								FontSize(theme.TextMicro).
								FontWeight(500).
								TextColor(delayColor(n.Delay, p)).
								SingleLine()
							check := mygoui.Icon(c, icons.Check).Size(14, 14).TextColor(p.Green)
							if !selected {
								check.Opacity(0)
							}
						})
					}),
				).FillWidth()
				if btn.Clicked() && !readonly {
					s.homeNodeChoose(group, readonly, n.Name)
					s.homeNodePopoverOpen = false
				}
			}
			if matched == 0 {
				mygoui.Text(c, "未找到匹配节点").
					FontSize(theme.TextSmall).
					TextColor(gt.MutedText).
					Padding(12, 8)
			}
		})
	},
		ggpopover.BottomEnd,
		popoverSkin(p),
		ggpopover.Width(homeNodePopoverWidth),
		ggpopover.Padding(12),
	)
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
