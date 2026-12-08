package ui

import (
	"strconv"
	"strings"

	mygoui "github.com/egoist/mygo/ui"
	ggalert "github.com/kevintao/goglass/components/alert"
	ggbutton "github.com/kevintao/goglass/components/button"
	ggcard "github.com/kevintao/goglass/components/card"
	ggempty "github.com/kevintao/goglass/components/empty"
	gginput "github.com/kevintao/goglass/components/input"
	gglinechart "github.com/kevintao/goglass/components/linechart"
	ggsegmented "github.com/kevintao/goglass/components/segmented"
	ggtoggle "github.com/kevintao/goglass/components/toggle"

	"github.com/myclash/myclash/internal/app"
	"github.com/myclash/myclash/internal/errs"
	"github.com/myclash/myclash/internal/ui/icons"
	"github.com/myclash/myclash/internal/ui/theme"
	"github.com/myclash/myclash/internal/ui/widget"
	"github.com/myclash/myclash/locales"
)

// 托盘快捷面板的窗体与版面常量。
const (
	// QuickPanelWidth 是弹层宽度（DIP）；tray.go 的 Flyout 与视图测试共用。
	QuickPanelWidth = 360
	// QuickPanelHeight 是弹层高度（DIP）；节点区占满剩余高度并内部滚动。
	QuickPanelHeight = 520
	// quickPanelChartHeight 是迷你流量折线图的固定高度（DIP）。
	quickPanelChartHeight = 32
	// quickPanelModeWidth 是分流模式分段控件的宽度（DIP）。
	quickPanelModeWidth = 196
	// quickPanelSearchThreshold 是触发紧凑节点搜索框的节点数量阈值。
	quickPanelSearchThreshold = 8
	// globalGroupName 是全局模式下自动定位的策略组名。
	globalGroupName = "GLOBAL"
)

// popoverViewState 是托盘快捷面板的纯视图状态。
//
// 它只在弹层窗口的主线程读写，不持久化、不进入 ui.Local：面板每次打开都
// 沿用进程里的上一次策略组选择；业务操作进度由快照提供。
type popoverViewState struct {
	// selectedGroup 是当前查看的策略组名；空时回退到当前出口所在组。
	selectedGroup string
	// lastMode 是上一帧观察到的分流模式，用于检测切到 global 时只定位一次。
	lastMode string
	// nodeSearch 是节点数量较多时的紧凑过滤关键词。
	nodeSearch        string
	nodeFavoritesOnly bool
	nodeList          mygoui.ListState
	listQuery         string
	listFavoritesOnly bool
	// onDismiss 是关闭弹层的回调，由 tray.go 注入；点击「打开主窗口」前先收起。
	onDismiss func()
}

// SetPopoverDismiss 注入托盘快捷面板的关闭回调。
//
// 面板内的「打开主窗口」必须先收起弹层再唤起主窗口，而弹层生命周期由
// 根包 tray.go 持有，因此以回调方式注入。
func (s *Shell) SetPopoverDismiss(fn func()) { s.popover.onDismiss = fn }

// ResetPopoverTransient 在托盘快捷面板关闭时清理搜索词和节点滚动位置。
func (s *Shell) ResetPopoverTransient() {
	s.popover.nodeSearch = ""
	s.popover.listQuery = ""
	s.popover.listFavoritesOnly = s.popover.nodeFavoritesOnly
	s.popover.nodeList = mygoui.ListState{}
}

// QuickPanel 绘制托盘图标下方的深空主题快捷面板。
//
// 它是独立窗口的视图：只读 Snapshot，不持有业务状态；所有开关、模式与
// 节点动作都走 app 的单一通道。面板使用深空主题和静态背景。
func (s *Shell) QuickPanel(c *mygoui.Context) {
	snap := s.app.Snapshot()
	previousGroup := s.popover.selectedGroup
	group, hasGroup := s.resolvePopoverGroup(snap)
	if group.Name != previousGroup || snap.Run.Mode == "direct" {
		s.ResetPopoverTransient()
	}
	theme.Apply(c)
	base := theme.DarkPalette()
	base.GlassStyle = snap.Verge.GlassStyle
	// 底布用不透明深空色板绘制以维持对比度；组件色板
	// 则与主窗口一致地在系统材质上转为半透明，让「组件风格」真正生效。
	p := base
	if c.Vibrancy() {
		p = theme.GlassPalette(base)
	}

	c.Root().Background(mygoui.Transparent)
	root := mygoui.Column(c).Fill().Padding(theme.SpaceL).Gap(theme.SpaceS)
	root.ClipInset(0, 0, 0, 0, theme.RadiusCard)
	root.Draw(func(pt *mygoui.Painter, r mygoui.Rect) {
		paintPopoverBackdrop(pt, r, base)
	})
	root.Children(func() {
		s.quickHeader(c, snap, p)
		quickCoreNotice(c, snap, p)
		s.quickTraffic(c, snap, p)
		s.quickControls(c, snap, p)
		s.quickNodes(c, snap, group, hasGroup, p)
	})
}

// paintPopoverBackdrop 绘制深空底布：135° 线性渐变 + 三处柔和光晕 + 圆角描边。
//
// 与主窗口共用同一套深空色板，但不含任何地球着色器或底图，弹出开销远低于
// 主窗口首帧。
func paintPopoverBackdrop(pt *mygoui.Painter, r mygoui.Rect, p theme.Palette) {
	pt.FillGradient(r, mygoui.LinearGradient{
		Angle: 135,
		Stops: []mygoui.GradientStop{
			{Color: p.BgFrom, At: 0},
			{Color: p.BgMid, At: 0.52},
			{Color: p.BgTo, At: 1},
		},
	}, 0)

	span := max(r.W, r.H)
	if span <= 0 {
		span = QuickPanelHeight
	}
	type glowOrb struct {
		center mygoui.Point
		radius float32
		color  mygoui.Color
	}
	for _, orb := range []glowOrb{
		{mygoui.Point{X: 0.08, Y: 0.06}, span * 0.60, p.GlowPurple},
		{mygoui.Point{X: 0.92, Y: 0.10}, span * 0.62, p.GlowBlue},
		{mygoui.Point{X: 0.84, Y: 0.92}, span * 0.54, p.GlowTeal},
	} {
		pt.FillRadialGradient(r, mygoui.RadialGradient{
			Center: orb.center,
			Radius: orb.radius,
			Stops: []mygoui.GradientStop{
				{Color: orb.color, At: 0},
				{Color: mygoui.Transparent, At: 1},
			},
		}, 0)
	}
	pt.Stroke(r, p.CardBorder, theme.RadiusCard, 1)
}

// quickHeader 绘制固定头部：运行状态、当前出口摘要与「打开主窗口」入口。
func (s *Shell) quickHeader(c *mygoui.Context, snap app.Snapshot, p theme.Palette) {
	text, fg, bg, dot := runStatus(snap, p)
	mygoui.Column(c).Gap(theme.SpaceXS).Children(func() {
		mygoui.Row(c).Gap(theme.SpaceS).AlignItems(mygoui.Center).Children(func() {
			widget.Pill(c, p, text, fg, bg, dot)
			mygoui.Spacer(c)
			if widget.CapsuleButton(c, locales.QuickPanelOpenMain(), ggbutton.Outline, ggbutton.SM,
				buttonSkin(p), ggbutton.Leading(icons.Home), ggbutton.Name(locales.QuickPanelOpenMain()),
			).Clicked() {
				s.openMainFromPopover()
			}
		})
		if snap.Run.Phase != app.PhaseReady {
			return
		}
		mygoui.Row(c).Gap(theme.SpaceS).AlignItems(mygoui.Baseline).Children(func() {
			node, detail := quickOutbound(snap)
			mygoui.Text(c, node).
				FontSize(theme.TextRow).
				FontWeight(600).
				TextColor(p.Text).
				Grow(1).
				Shrink(1).
				SingleLine().
				Ellipsis("…")
			if detail != "" {
				mygoui.Text(c, detail).
					FontSize(theme.TextMicro).
					TextColor(p.TextMuted).
					Shrink(0).
					SingleLine()
			}
		})
	})
}

// quickOutbound 返回托盘快捷面板顶部展示的当前出口摘要与延时文本。
func quickOutbound(snap app.Snapshot) (string, string) {
	mode := popoverModeText(snap.Run.Mode)
	if snap.Run.Mode == "direct" {
		return mode, ""
	}
	node, delay := snap.Proxies.ActiveNode, snap.Proxies.ActiveDelay
	if snap.Run.Mode == "global" {
		if group, ok := popoverGlobalGroup(snap.Proxies.AllGroups); ok && group.Name != snap.Proxies.ActiveGroup {
			node, delay = group.Now, 0
			for _, member := range group.Nodes {
				if member.Name == node {
					delay = member.Delay
					break
				}
			}
		}
	}
	if node == "" {
		node = locales.HomeNoNode()
	}
	if delay > 0 {
		return node, locales.ProxiesDelay(delay)
	}
	return node, mode
}

// openMainFromPopover 先收起快捷面板，再唤起并聚焦主窗口。
func (s *Shell) openMainFromPopover() {
	if s.popover.onDismiss != nil {
		s.popover.onDismiss()
	}
	s.Show()
}

// quickCoreNotice 在内核未就绪时展示阶段说明或失败原因，并保留打开主窗口入口。
func quickCoreNotice(c *mygoui.Context, snap app.Snapshot, p theme.Palette) {
	if snap.Run.Phase == app.PhaseReady {
		return
	}
	title := locales.QuickPanelCoreNotReady()
	desc := locales.QuickPanelCoreRetry()
	fg, bg := p.OrangeText, p.OrangeSoft
	if snap.Run.Phase == app.PhaseFailed {
		title = locales.CoreFailedTitle()
		fg, bg = p.RedText, p.RedSoft
		if snap.Run.FailureDetail != "" {
			desc = snap.Run.FailureDetail
		} else if snap.Run.Failure != "" {
			desc = snap.Run.Failure
		}
	}
	mygoui.Column(c).Gap(theme.SpaceHair).Padding(theme.SpaceS, theme.SpaceS).
		Radius(theme.RadiusButton).Background(bg).Role(mygoui.RoleAlert).Children(func() {
		mygoui.Text(c, title).FontSize(theme.TextSmall).FontWeight(600).TextColor(fg).MaxLines(2)
		mygoui.Text(c, desc).FontSize(theme.TextMicro).TextColor(p.TextMuted).
			MaxLines(2).Tooltip(desc)
	})
}

// quickTraffic 绘制固定流量概览卡：实时速率、活跃连接数与迷你折线图。
func (s *Shell) quickTraffic(c *mygoui.Context, snap app.Snapshot, p theme.Palette) {
	tv := snap.Traffic
	if snap.Run.Phase != app.PhaseReady {
		tv.Ready = false
	}
	homeCard(c, p, p.ChartDown,
		ggcard.Small(true),
		ggcard.Content(func() {
			mygoui.Column(c).Gap(theme.SpaceXS).Children(func() {
				quickTrafficMetrics(c, tv, p)
				quickTrafficChart(c, tv, p)
			})
		}),
	)
}

// quickTrafficMetrics 绘制下载/上传速率与活跃连接数；未就绪时显示占位符。
func quickTrafficMetrics(c *mygoui.Context, tv app.TrafficView, p theme.Palette) {
	downValue, downUnit := tv.DownValue, tv.DownUnit
	upValue, upUnit := tv.UpValue, tv.UpUnit
	active := "—"
	if !tv.Ready {
		downValue, downUnit = "—", ""
		upValue, upUnit = "—", ""
	} else {
		active = strconv.Itoa(tv.Active)
	}
	mygoui.Row(c).Gap(theme.SpaceS).AlignItems(mygoui.Center).Children(func() {
		quickTrafficMetric(c, p, icons.ArrowDown, locales.TrafficDown(),
			trafficRateText(downValue, downUnit), p.ChartDown)
		quickTrafficMetric(c, p, icons.ArrowUp, locales.TrafficUp(),
			trafficRateText(upValue, upUnit), p.ChartUp)
		quickTrafficMetric(c, p, nil, locales.QuickPanelConnections(), active, p.TextMuted)
	})
}

// quickTrafficChart 绘制最近 60 秒的紧凑双曲线面积图；无样本时保留固定高度。
func quickTrafficChart(c *mygoui.Context, tv app.TrafficView, p theme.Palette) {
	var series []gglinechart.Series
	var labels []string
	if tv.Ready && tv.Count > 0 {
		n := min(tv.Count, len(tv.DownHistory))
		series = []gglinechart.Series{
			{Name: locales.TrafficDown(), Data: tv.DownHistory[:n], Color: p.ChartDown},
			{Name: locales.TrafficUp(), Data: tv.UpHistory[:n], Color: p.ChartUp},
		}
		labels = trafficChartLabels(n)
	}
	gglinechart.New(c, series,
		gglinechart.Frameless(true),
		gglinechart.Height(quickPanelChartHeight),
		gglinechart.Small(true),
		gglinechart.Smooth(true),
		gglinechart.AreaFill(true),
		gglinechart.AreaGradient(true),
		gglinechart.AreaOpacity(0.28),
		gglinechart.ShowPoints(false),
		gglinechart.ShowLegend(false),
		gglinechart.LineWidth(2),
		gglinechart.ShowXAxis(false),
		gglinechart.ShowYAxis(false),
		gglinechart.ShowGrid(false),
		gglinechart.YMin(0),
		gglinechart.YLabelFormatter(formatTrafficRateAxis),
		gglinechart.Labels(labels),
		gglinechart.Animated(false),
		gglinechart.EmptyText(locales.TrafficWaiting()),
		gglinechart.Name(locales.TrafficTitle()),
	)
}

// quickTrafficMetric 用等宽列展示速率和连接数。
func quickTrafficMetric(
	c *mygoui.Context, p theme.Palette, svg *mygoui.SVG, label, value string, accent mygoui.Color,
) {
	mygoui.Row(c).Width(0).Grow(1).Gap(theme.SpaceXS).AlignItems(mygoui.Center).Children(func() {
		if svg != nil {
			mygoui.Icon(c, svg).Size(12, 12).Shrink(0).TextColor(accent)
		}
		mygoui.Column(c).Grow(1).Shrink(1).Children(func() {
			mygoui.Text(c, label).
				FontSize(theme.TextEyebrow).
				TextColor(p.TextMuted).
				SingleLine()
			mygoui.Text(c, value).
				FontSize(theme.TextBody).
				FontWeight(600).
				TextColor(p.Text).
				SingleLine()
		})
	})
}

// quickControls 绘制固定快捷控制卡：系统代理、TUN 与分流模式。
func (s *Shell) quickControls(c *mygoui.Context, snap app.Snapshot, p theme.Palette) {
	ready := snap.Run.Phase == app.PhaseReady
	homeCard(c, p, p.Accent,
		ggcard.Small(true),
		ggcard.Content(func() {
			mygoui.Column(c).Gap(theme.SpaceS).Children(func() {
				s.quickSysproxyRow(c, snap, p, ready)
				s.quickTunRow(c, snap, p, ready)
				mygoui.Row(c).Children(func() {
					mygoui.Text(c, locales.TrayMode()).
						FontSize(theme.TextBody).
						TextColor(p.TextMuted).
						SingleLine()
					mygoui.Spacer(c)
					s.quickModeSegmented(c, snap, p, ready)
				})
				s.quickControlErrors(c, snap, p)
			})
		}),
	)
}

// quickSysproxyRow 绘制系统代理独立开关。
func (s *Shell) quickSysproxyRow(
	c *mygoui.Context, snap app.Snapshot, p theme.Palette, ready bool,
) {
	on := snap.Sysproxy.Enabled
	busy := snap.Sysproxy.Busy
	mygoui.Row(c).Gap(theme.SpaceS).AlignItems(mygoui.Center).Children(func() {
		mygoui.Text(c, locales.SysproxyLabel()).
			FontSize(theme.TextBody).
			TextColor(p.Text).
			SingleLine().
			Grow(1)
		if busy {
			mygoui.Spinner(c).FontSize(11)
		}
		ggtoggle.New(c, &on,
			ggtoggle.SM,
			toggleSkin(p),
			ggtoggle.Tint(p.Green),
			ggtoggle.Label(locales.SysproxyLabel()),
			ggtoggle.Disabled(busy || !ready),
			ggtoggle.OnChange(func(next bool) {
				s.app.ApplySysproxy(next)
			}),
		)
	})
}

// quickTunRow 绘制 TUN 接管状态；提权服务不可用时只允许关闭已运行的 TUN。
func (s *Shell) quickTunRow(
	c *mygoui.Context, snap app.Snapshot, p theme.Palette, ready bool,
) {
	tun := snap.System.Tun
	usable := snap.System.Service.Usable()
	on := tun.Active
	busy := tun.Starting || snap.System.Service.Busy
	mygoui.Row(c).Gap(theme.SpaceS).AlignItems(mygoui.Center).Children(func() {
		mygoui.Text(c, locales.TunLabel()).
			FontSize(theme.TextBody).
			TextColor(p.Text).
			SingleLine().
			Grow(1)
		if busy {
			mygoui.Spinner(c).FontSize(11)
		}
		ggtoggle.New(c, &on,
			ggtoggle.SM,
			toggleSkin(p),
			ggtoggle.Tint(p.Purple),
			ggtoggle.Label(locales.TunLabel()),
			ggtoggle.Disabled(busy || !ready || snap.Run.ModePending != "" ||
				snap.Proxies.Selection.Pending || (!on && !usable)),
			ggtoggle.OnChange(func(next bool) {
				if next {
					s.app.EnableTun()
					return
				}
				s.app.DisableTun()
			}),
		)
	})
}

// quickModeSegmented 绘制规则 / 全局 / 直连分流模式切换。
func (s *Shell) quickModeSegmented(
	c *mygoui.Context, snap app.Snapshot, p theme.Palette, ready bool,
) {
	current := modeIndex(snap.Run.Mode)
	pendingIdx := -1
	if ready && snap.Run.ModePending != "" {
		pendingIdx = modeIndex(snap.Run.ModePending)
	}
	ggsegmented.New(c, current, []ggsegmented.Item{
		{Label: locales.TrayModeRule(), Tint: p.Accent},
		{Label: locales.TrayModeGlobal(), Tint: p.Purple},
		{Label: locales.TrayModeDirect(), Tint: p.Green},
	},
		ggsegmented.SM,
		ggsegmented.Equal(true),
		ggsegmented.Pending(pendingIdx),
		ggsegmented.Rejected(snap.Run.ModeRejectSeq),
		ggsegmented.Disabled(!ready || pendingIdx >= 0 || snap.System.Tun.Starting || snap.Proxies.Selection.Pending),
		segmentedSkin(p),
		ggsegmented.Name(locales.TrayMode()),
		ggsegmented.OnSelect(func(i int) {
			s.app.SetMode(modeAt(i))
		}),
	).Width(quickPanelModeWidth)
}

// quickControlErrors 把局部拒绝与快照里的失败原因就地展示在控制卡内。
func (s *Shell) quickControlErrors(c *mygoui.Context, snap app.Snapshot, p theme.Palette) {
	var lines []string
	switch snap.Sysproxy.Kind {
	case "":
	case "noPrivilege":
		lines = append(lines, locales.SysproxyNoPrivilege())
	case "unsupported":
		lines = append(lines, locales.SysproxyUnsupported())
	default:
		lines = append(lines, locales.SysproxyFailed())
	}
	tun := snap.System.Tun
	switch {
	case tun.FailureKind != "":
		lines = append(lines, locales.TunFailed()+" · "+tunFailureLabel(tun.FailureKind))
	case tun.Failure != "":
		lines = append(lines, tun.Failure)
	case snap.Run.Phase == app.PhaseReady && !tun.Active && !tun.Starting &&
		!snap.System.Service.Busy && !snap.System.Service.Usable():
		quickPanelMessage(c, locales.QuickPanelTunUnavailable(), p.TextMuted)
	}
	if snap.Run.ModeError != "" {
		line := locales.QuickPanelModeFailed()
		if snap.Run.ModeError != string(errs.KindCoreNotReady) {
			line += " · " + snap.Run.ModeError
		}
		lines = append(lines, line)
	}
	if len(lines) == 0 {
		return
	}
	mygoui.Column(c).Gap(theme.SpaceHair).Children(func() {
		for _, line := range lines {
			quickPanelMessage(c, line, p.RedText)
		}
	})
}

// quickNodes 绘制弹性节点区：直连提示、空态或策略组 + 可滚动节点列表。
func (s *Shell) quickNodes(
	c *mygoui.Context, snap app.Snapshot, group app.GroupView, hasGroup bool, p theme.Palette,
) {
	if snap.Run.Mode == "direct" {
		ggalert.New(c, locales.QuickPanelDirectHint(), ggalert.Info, alertSkin(p))
		return
	}
	if !hasGroup {
		quickNodesEmpty(c, p)
		return
	}

	_, automatic := groupKind(group.Type)
	readonly := automatic || !group.Selectable
	ready := compactNodeControlsReady(snap)
	canTest := ready && !snap.Proxies.Testing.Testing
	chosen := s.compactNodeTools(c, p, snap.Proxies.AllGroups, group, QuickPanelWidth-2*theme.SpaceL, canTest,
		&s.popover.nodeFavoritesOnly)
	if chosen != group.Name {
		s.popover.selectedGroup = chosen
		s.ResetPopoverTransient()
	}
	if len(group.Nodes) == 0 {
		quickPanelMessage(c, locales.QuickPanelEmptyGroup(), p.TextMuted)
		return
	}
	if len(group.Nodes) > quickPanelSearchThreshold || s.popover.nodeFavoritesOnly {
		gginput.New(c, &s.popover.nodeSearch,
			gginput.SM,
			inputSkin(p),
			gginput.Placeholder(locales.QuickPanelSearchNodes()),
			gginput.Name(locales.QuickPanelSearchNodes()),
		).FillWidth()
	} else if s.popover.nodeSearch != "" {
		s.popover.nodeSearch = ""
	}
	if readonly {
		quickPanelMessage(c, locales.QuickPanelReadonlyGroup(), p.TextMuted)
	}
	status := snap.Proxies.Selection
	if status.Group == group.Name && status.Failed && snap.Run.Phase == app.PhaseReady {
		quickPanelMessage(c, locales.QuickPanelNodeFailed(), p.RedText)
	}
	s.quickNodeList(c, group, status, readonly || !ready || status.Pending, canTest, p)
}

// quickPanelMessage 渲染托盘快捷面板内的状态提示文案。
func quickPanelMessage(c *mygoui.Context, message string, color mygoui.Color) {
	mygoui.Text(c, message).FontSize(theme.TextMicro).TextColor(color).MaxLines(2)
}

// quickNodeList 在剩余高度内只构建可见和相邻的节点行。
func (s *Shell) quickNodeList(
	c *mygoui.Context, group app.GroupView, status app.ProxySelectionView, selectDisabled, canTest bool, p theme.Palette,
) {
	query := strings.TrimSpace(s.popover.nodeSearch)
	favoritesOnly := s.popover.nodeFavoritesOnly
	nodes := filterCompactNodes(group.Nodes, query, favoritesOnly)
	list := &s.popover.nodeList
	if query != s.popover.listQuery || favoritesOnly != s.popover.listFavoritesOnly {
		s.popover.listQuery = query
		s.popover.listFavoritesOnly = favoritesOnly
		*list = mygoui.ListState{}
	}
	if len(nodes) == 0 {
		quickPanelMessage(c, compactNodeEmptyText(query, favoritesOnly), p.TextMuted)
		return
	}
	list.RowHeight = compactNodeRowHeight
	list.Key = func(i int) any { return nodes[i].Name }
	mygoui.List(c, list, len(nodes), func(i int) {
		node := nodes[i]
		state := compactNodeState{
			selected:  node.Name == group.Now,
			selecting: status.Pending && status.Group == group.Name && status.Node == node.Name,
			canSelect: !selectDisabled,
			canTest:   canTest,
		}
		if s.compactNodeRow(c, p, group.Name, node, state) && !state.selected {
			s.app.SelectProxy(group.Name, node.Name)
		}
	}).Grow(1).Label(locales.QuickPanelNodesSummary(strconv.Itoa(len(nodes))))
}

// quickNodesEmpty 绘制无配置或无节点时的空态与打开主窗口引导。
func quickNodesEmpty(c *mygoui.Context, p theme.Palette) {
	ggempty.New(c, locales.QuickPanelNoNodes(),
		ggempty.Description(locales.QuickPanelNoNodesHint()),
		ggempty.Icon(icons.Sparkle),
		ggempty.Small(true),
		emptySkin(p),
	)
}

// resolvePopoverGroup 返回面板当前查看的策略组，并按模式联动与失效回退更新选择。
//
// 切换到 global 模式时，若存在不区分大小写匹配 GLOBAL 的组则定位过去，
// 否则保留原组；当前选择的组已不存在（如切换了订阅）时回退到当前出口组。
func (s *Shell) resolvePopoverGroup(snap app.Snapshot) (app.GroupView, bool) {
	groups := snap.Proxies.AllGroups
	mode := snap.Run.Mode
	if len(groups) == 0 {
		s.popover.selectedGroup = ""
		s.popover.lastMode = mode
		return app.GroupView{}, false
	}
	if mode == "global" && (s.popover.lastMode != "global" || s.popover.selectedGroup == "") {
		if g, ok := popoverGlobalGroup(groups); ok {
			s.popover.selectedGroup = g.Name
		}
	}
	s.popover.lastMode = mode

	if g, ok := findPopoverGroup(groups, s.popover.selectedGroup); ok {
		return g, true
	}
	group, ok := popoverActiveGroup(snap)
	if !ok {
		s.popover.selectedGroup = ""
		return app.GroupView{}, false
	}
	s.popover.selectedGroup = group.Name
	return group, true
}

// popoverActiveGroup 返回面板应默认展示的策略组：优先当前出口组，其次首个
// 已有选择的组，再次第一个组。
func popoverActiveGroup(snap app.Snapshot) (app.GroupView, bool) {
	groups := snap.Proxies.AllGroups
	if g, ok := findPopoverGroup(groups, snap.Proxies.ActiveGroup); ok && len(g.Nodes) > 0 {
		return g, true
	}
	for _, g := range groups {
		if g.Now != "" && len(g.Nodes) > 0 {
			return g, true
		}
	}
	for _, g := range groups {
		if len(g.Nodes) > 0 {
			return g, true
		}
	}
	if len(groups) > 0 {
		return groups[0], true
	}
	return app.GroupView{}, false
}

// findPopoverGroup 按名称查找策略组。
func findPopoverGroup(groups []app.GroupView, name string) (app.GroupView, bool) {
	if name == "" {
		return app.GroupView{}, false
	}
	for _, g := range groups {
		if g.Name == name {
			return g, true
		}
	}
	return app.GroupView{}, false
}

// popoverGlobalGroup 从策略组列表中查找全局模式对应的 GLOBAL 组。
func popoverGlobalGroup(groups []app.GroupView) (app.GroupView, bool) {
	for _, g := range groups {
		if strings.EqualFold(g.Name, globalGroupName) {
			return g, true
		}
	}
	return app.GroupView{}, false
}

// popoverModeText 返回分流模式的展示名。
func popoverModeText(mode string) string {
	switch mode {
	case "global":
		return locales.TrayModeGlobal()
	case "direct":
		return locales.TrayModeDirect()
	default:
		return locales.TrayModeRule()
	}
}
