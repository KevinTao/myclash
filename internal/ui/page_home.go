package ui

import (
	"fmt"
	"strings"

	mygoui "github.com/egoist/mygo/ui"
	ggalert "github.com/kevintao/goglass/alert"
	ggbadge "github.com/kevintao/goglass/badge"
	ggbutton "github.com/kevintao/goglass/button"
	ggcard "github.com/kevintao/goglass/card"
	ggempty "github.com/kevintao/goglass/empty"
	gginput "github.com/kevintao/goglass/input"
	ggpopover "github.com/kevintao/goglass/popover"
	ggsegmented "github.com/kevintao/goglass/segmented"
	ggseparator "github.com/kevintao/goglass/separator"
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

// 首页版面常量。
const (
	homeNarrowWidth      float32 = 820
	homeControlTabsWidth float32 = 228
	homeNodePopoverWidth float32 = 300
)

// homePage 绘制新版首页：围绕 3D 地球的双态动画布局。
//   - 未连接（t=0）：左上角代理控制，顶部中央留空展示自转 3D 地球，窗口靠下显示当前订阅与网络诊断；
//   - 已连接（t=1）：3D 地球前滚放大为赛博地平线，右上角滑入汽车码表网速仪表盘，
//     当前订阅与网络诊断平滑上移一排，底部最下方展开流量统计图表。
func (s *Shell) homePage(c *mygoui.Context, snap app.Snapshot, p theme.Palette) {
	w, h := c.Size()
	narrow := w > 0 && w < homeNarrowWidth
	t := clamp01(s.homeConnectProgress)

	scroll := mygoui.Scroll(c).Grow(1)
	if narrow || !snap.Home.Profile.HasProfile {
		scroll = scroll.Padding(theme.PagePaddingY, theme.PagePaddingX, theme.SpaceM).Gap(theme.SpaceM)
	}
	scroll.Children(func() {
		if snap.Run.Phase == app.PhaseFailed {
			if !narrow && snap.Home.Profile.HasProfile {
				mygoui.Column(c).Padding(theme.PagePaddingY, theme.PagePaddingX, 0, theme.PagePaddingX).Children(func() {
					s.coreBanner(c, snap, p)
				})
			} else {
				s.coreBanner(c, snap, p)
			}
		}
		if !snap.Home.Profile.HasProfile {
			s.homeEmpty(c, snap, p)
			return
		}
		if narrow {
			s.homeProxyControlCard(c, snap, p)
			if t > 0.01 {
				s.homeSpeedometerCard(c, snap, p).
					Opacity(t).
					Translate(0, (1-t)*14)
			}
			s.homeSystemInfoCard(c, snap, p)
			s.homeSubscriptionCard(c, snap, p)
			s.homeNetDiagCard(c, snap, p)
			if t > 0.01 {
				s.homeVolumeCard(c, snap, p).
					Opacity(t).
					Translate(0, (1-t)*24)
			}
			return
		}

		availW := max(float32(600), w-2*theme.PagePaddingX)
		contentH := max(float32(500), h-theme.TopbarHeight-32)
		padX := theme.PagePaddingX
		padY := theme.PagePaddingY
		gap := theme.SpaceM

		// 1. 代理控制（始终锚定左上角，连接时平滑微扩；374 DIP 恰好完整展示标签且不遮挡地球）。
		proxyStandbyW := min(float32(374), max(float32(336), availW*0.33))
		proxyConnW := min(float32(426), max(float32(374), availW*0.38))
		proxyW := lerp32(proxyStandbyW, proxyConnW, t)

		// 2. 汽车码表（连接后从右上角外侧滑入淡入）。
		speedW := float32(316)
		speedX := (w - padX - speedW) + (1-t)*36
		speedY := padY - (1-t)*8

		// 3. 中排三卡尺寸：待机态左右双列对称（左：代理控制+系统信息，右：当前订阅+网络诊断），
		// 连接开启后平滑重排为流量图表上方一排三卡 [系统信息 | 当前订阅 | 网络诊断]。
		subStandbyW := min(float32(352), max(float32(280), availW*0.31))
		diagStandbyW := min(float32(352), max(float32(280), availW*0.31))
		sysStandbyW := proxyStandbyW

		midRowTotal := availW - 2*gap
		sysConnW := midRowTotal * 0.285
		subConnW := midRowTotal * 0.345
		diagConnW := midRowTotal * 0.370

		midRowY := padY + 226 + 16
		sysStandbyY := padY + 226 + theme.SpaceM
		diagStandbyY := padY + 196 + theme.SpaceM
		volumeY := midRowY + 256 + theme.SpaceM

		sysX := padX
		sysY := lerp32(sysStandbyY, midRowY, t)
		sysW := lerp32(sysStandbyW, sysConnW, t)

		subX := lerp32(w-padX-subStandbyW, padX+sysConnW+gap, t)
		subY := lerp32(padY, midRowY, t)
		subW := lerp32(subStandbyW, subConnW, t)

		// 4. 网络诊断：待机时紧靠「当前订阅」正下方（右侧），连接后平滑过渡至中右。
		diagX := lerp32(w-padX-diagStandbyW, padX+sysConnW+gap+subConnW+gap, t)
		diagY := lerp32(diagStandbyY, midRowY, t)
		diagW := lerp32(diagStandbyW, diagConnW, t)

		// 5. 舞台高度随连接状态平滑伸展，底部预留安全边距避免被状态栏遮挡。
		stageH0 := max(contentH-padY, diagStandbyY+264+theme.SpaceM)
		stageH1 := max(contentH-padY, volumeY+224+theme.SpaceM)
		stageH := lerp32(stageH0, stageH1, t)

		mygoui.Box(c).Width(w).Height(stageH).Children(func() {
			// 左上角：代理控制。
			mygoui.Box(c).Absolute().Left(padX).Top(padY).Width(proxyW).Children(func() {
				s.homeProxyControlCard(c, snap, p)
			})

			// 右上角（连接开启后）：汽车码表。
			if t > 0.01 {
				mygoui.Box(c).Absolute().Left(speedX).Top(speedY).Width(speedW).Opacity(t).Children(func() {
					s.homeSpeedometerCard(c, snap, p)
				})
			}

			// 系统信息（待机左中 -> 连接后中左）。
			mygoui.Box(c).Absolute().Left(sysX).Top(sysY).Width(sysW).Children(func() {
				s.homeSystemInfoCard(c, snap, p)
			})

			// 当前订阅（待机右上角 -> 连接后居中）。
			mygoui.Box(c).Absolute().Left(subX).Top(subY).Width(subW).Children(func() {
				s.homeSubscriptionCard(c, snap, p)
			})

			// 网络诊断（待机「当前订阅」下方 -> 连接后中右）。
			mygoui.Box(c).Absolute().Left(diagX).Top(diagY).Width(diagW).Children(func() {
				s.homeNetDiagCard(c, snap, p)
			})

			// 底部最下方（连接开启后）：流量统计柱状图。
			if t > 0.01 {
				volY := volumeY + (1-t)*32
				mygoui.Box(c).Absolute().Left(padX).Top(volY).Width(availW).Opacity(t).Children(func() {
					s.homeVolumeCard(c, snap, p)
				})
			}
		})
	})
}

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
		thickness := float32(1)
		if p.Preset == theme.PresetNeon {
			thickness = 1.5
		} else if p.Preset == theme.PresetGraphite {
			thickness = 0.75
		}
		card.DrawOver(func(pt *mygoui.Painter, r mygoui.Rect) {
			if r.W <= 32 {
				return
			}
			bar := mygoui.Rect{X: r.X + 16, Y: r.Y + 0.5, W: r.W - 32, H: thickness}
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

// homeProxyControlCard 绘制左上「代理控制」卡片：接管方式、分流模式与当前节点选择。
func (s *Shell) homeProxyControlCard(c *mygoui.Context, snap app.Snapshot, p theme.Palette) ggcard.Card {
	gt := ggtheme.Resolve(c)
	return homeCard(c, p, p.Accent,
		ggcard.Title("代理控制"),
		ggcard.Content(func() {
			mygoui.Column(c).Gap(theme.SpaceS).Children(func() {
				s.homeTakeoverRow(c, snap, p, gt)
				s.homeRoutingModeRow(c, snap, p, gt)
				s.homeActiveNodeRow(c, snap, p, gt)
			})
		}),
	)
}

// homeControlRow 返回代理控制卡片内的统一分组条容器。
func homeControlRow(c *mygoui.Context, gt ggtheme.Theme, padY float32) mygoui.Element {
	return mygoui.Row(c).
		Padding(padY, 12).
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

	homeControlRow(c, gt, 8).Children(func() {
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

	homeControlRow(c, gt, 8).Children(func() {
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

	homeControlRow(c, gt, 10).Children(func() {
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

	mygoui.Column(c).Shrink(0).Children(func() {
		ggseparator.New(c)
		mygoui.Row(c).
			Padding(8, theme.PagePaddingX).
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
