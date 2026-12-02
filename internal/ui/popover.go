package ui

import (
	"strconv"
	"strings"
	"time"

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
	quickPanelChartHeight = 72
	// quickPanelModeWidth 是分流模式分段控件的宽度（DIP）。
	quickPanelModeWidth = 196
	// quickPanelGroupScrollHeight 是策略组选择条的固定高度（DIP）。
	quickPanelGroupScrollHeight = 26
	// quickPanelRateMinWidth 是单个速率列的最小宽度（DIP），防止数值变化导致横向抖动。
	quickPanelRateMinWidth = 86
	// quickPanelSearchThreshold 是触发紧凑节点搜索框的节点数量阈值。
	quickPanelSearchThreshold = 8
	// popoverPendingTimeout 是节点切换待确认高亮的超时上限，防止失败时永久卡住。
	popoverPendingTimeout = 3 * time.Second
	// globalGroupName 是全局模式下自动定位的策略组名。
	globalGroupName = "GLOBAL"
)

// popoverViewState 是托盘快捷面板的纯视图状态。
//
// 它只在弹层窗口的主线程读写，不持久化、不进入 ui.Local：面板每次打开都
// 沿用主窗口进程里的上一次选择，但绝不持有业务状态，也不与主窗口共享
// 模式切换待确认状态。
type popoverViewState struct {
	// selectedGroup 是当前查看的策略组名；空时回退到当前出口所在组。
	selectedGroup string
	// lastMode 是上一帧观察到的分流模式，用于检测切到 global 时只定位一次。
	lastMode string
	// pendingMode 是托盘面板发起但尚未被快照确认的分流模式。
	pendingMode string
	// modeRejectSeen 是托盘面板已消费的模式切换拒绝序号。
	modeRejectSeen int
	// pendingGroup 是已发出 SelectProxy 但尚未被快照确认的组名。
	pendingGroup string
	// pendingNode 是已发出 SelectProxy 但尚未被快照确认的节点名。
	pendingNode string
	// pendingAt 是发出 SelectProxy 的时间戳，用于超时自动回退。
	pendingAt time.Time
	// nodeSearch 是节点数量较多时的紧凑过滤关键词。
	nodeSearch string
	// inlineError 是面板内的局部拒绝原因，收起面板或下次点击时自动清空。
	inlineError string
	// onDismiss 是关闭弹层的回调，由 tray.go 注入；点击「打开主窗口」前先收起。
	onDismiss func()
}

// SetPopoverDismiss 注入托盘快捷面板的关闭回调。
//
// 面板内的「打开主窗口」必须先收起弹层再唤起主窗口，而弹层生命周期由
// 根包 tray.go 持有，因此以回调方式注入。
func (s *Shell) SetPopoverDismiss(fn func()) { s.popover.onDismiss = fn }

// ResetPopoverTransient 在托盘快捷面板关闭时清理瞬态错误、悬空待确认与搜索词。
func (s *Shell) ResetPopoverTransient() {
	s.popover.inlineError = ""
	s.popover.pendingGroup = ""
	s.popover.pendingNode = ""
	s.popover.pendingAt = time.Time{}
	s.popover.pendingMode = ""
	s.popover.nodeSearch = ""
}

// QuickPanel 绘制托盘图标下方的深空主题快捷面板。
//
// 它是独立窗口的视图：只读 Snapshot，不持有业务状态；所有开关、模式与
// 节点动作都走 app 的单一通道。面板使用深空主题和静态背景。
func (s *Shell) QuickPanel(c *mygoui.Context) {
	snap := s.app.Snapshot()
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
		s.quickCoreNotice(c, snap, p)
		s.quickTraffic(c, snap, p)
		s.quickControls(c, snap, p)
		s.quickNodes(c, snap, p)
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
	mygoui.Row(c).Gap(theme.SpaceS).AlignItems(mygoui.Center).Children(func() {
		widget.Pill(c, p, text, fg, bg, dot)
		mygoui.Spacer(c)
		mygoui.Column(c).Grow(1).Shrink(1).Clip().AlignItems(mygoui.End).Gap(theme.SpaceHair).Children(func() {
			node := snap.Proxies.ActiveNode
			if node == "" {
				node = locales.HomeNoNode()
			}
			mygoui.Text(c, node).
				FontSize(theme.TextRow).
				FontWeight(600).
				TextColor(p.Text).
				SingleLine().
				Ellipsis("…")
			detail := popoverModeText(snap.Run.Mode)
			if snap.Proxies.ActiveDelay > 0 {
				detail = locales.ProxiesDelay(snap.Proxies.ActiveDelay)
			}
			mygoui.Text(c, detail).
				FontSize(theme.TextMicro).
				TextColor(p.TextMuted).
				SingleLine().
				Ellipsis("…")
		})
		open := ggbutton.New(c, locales.QuickPanelOpenMain(), ggbutton.Outline, ggbutton.SM,
			buttonSkin(p),
			ggbutton.Leading(icons.Home),
			ggbutton.Name(locales.QuickPanelOpenMain()),
		)
		if open.Clicked() {
			s.openMainFromPopover()
		}
	})
}

// openMainFromPopover 先收起快捷面板，再唤起并聚焦主窗口。
func (s *Shell) openMainFromPopover() {
	if s.popover.onDismiss != nil {
		s.popover.onDismiss()
	}
	s.Show()
}

// quickCoreNotice 在内核未就绪时展示阶段说明或失败原因，并保留打开主窗口入口。
func (s *Shell) quickCoreNotice(c *mygoui.Context, snap app.Snapshot, p theme.Palette) {
	if snap.Run.Phase == app.PhaseReady {
		return
	}
	title := locales.QuickPanelCoreNotReady()
	desc := locales.QuickPanelCoreRetry()
	variant := ggalert.Warning
	if snap.Run.Phase == app.PhaseFailed {
		title = locales.CoreFailedTitle()
		variant = ggalert.Destructive
		if snap.Run.FailureDetail != "" {
			desc = snap.Run.FailureDetail
		} else if snap.Run.Failure != "" {
			desc = snap.Run.Failure
		}
	}
	ggalert.New(c, title, variant,
		alertSkin(p),
		ggalert.Description(desc),
		ggalert.Action(locales.QuickPanelOpenMain(), s.openMainFromPopover),
	)
}

// quickTraffic 绘制固定流量概览卡：实时速率、活跃连接数与迷你折线图。
func (s *Shell) quickTraffic(c *mygoui.Context, snap app.Snapshot, p theme.Palette) {
	tv := snap.Traffic
	homeCard(c, p, p.ChartDown,
		ggcard.Small(true),
		ggcard.Content(func() {
			mygoui.Column(c).Gap(theme.SpaceS).Children(func() {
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
	mygoui.Row(c).Gap(theme.SpaceL).AlignItems(mygoui.Baseline).Children(func() {
		quickRate(c, p, icons.ArrowDown, locales.TrafficDown(),
			trafficRateText(downValue, downUnit), p.ChartDown)
		quickRate(c, p, icons.ArrowUp, locales.TrafficUp(),
			trafficRateText(upValue, upUnit), p.ChartUp)
		mygoui.Spacer(c)
		mygoui.Row(c).Gap(theme.SpaceXS).AlignItems(mygoui.Baseline).Children(func() {
			mygoui.Text(c, active).
				FontSize(theme.TextBody).
				FontWeight(600).
				TextColor(p.Text).
				SingleLine()
			mygoui.Text(c, locales.HomeActiveConnectionsSuffix()).
				FontSize(theme.TextMicro).
				TextColor(p.TextMuted).
				SingleLine()
		})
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
		gglinechart.YTicks(2),
		gglinechart.YMin(0),
		gglinechart.YLabelFormatter(formatTrafficRateAxis),
		gglinechart.Labels(labels),
		gglinechart.Animated(false),
		gglinechart.EmptyText(locales.TrafficWaiting()),
		gglinechart.Name(locales.TrafficTitle()),
	)
}

// quickRate 绘制一个方向的实时速率：图标、标题与固定最小宽度的数值，防止横向抖动。
func quickRate(
	c *mygoui.Context, p theme.Palette, svg *mygoui.SVG, label, rate string, accent mygoui.Color,
) {
	mygoui.Row(c).MinWidth(quickPanelRateMinWidth).Gap(theme.SpaceXS).AlignItems(mygoui.Center).Children(func() {
		mygoui.Icon(c, svg).Size(12, 12).TextColor(accent)
		mygoui.Column(c).Gap(0).Children(func() {
			mygoui.Text(c, label).
				FontSize(theme.TextEyebrow).
				TextColor(p.TextMuted).
				SingleLine()
			mygoui.Text(c, rate).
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
				s.popover.inlineError = ""
				s.app.ApplySysproxy(next)
			}),
		)
	})
}

// quickTunRow 绘制 TUN 模式独立开关：提权服务不可用时就地拒绝并说明原因。
func (s *Shell) quickTunRow(
	c *mygoui.Context, snap app.Snapshot, p theme.Palette, ready bool,
) {
	tun := snap.System.Tun
	usable := snap.System.Service.Usable()
	on := tun.Enabled || tun.Active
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
			ggtoggle.Disabled(busy || !ready),
			ggtoggle.OnChange(func(next bool) {
				if next && !usable {
					s.popover.inlineError = locales.QuickPanelTunUnavailable()
					return
				}
				s.popover.inlineError = ""
				if next {
					s.app.EnableTun()
					return
				}
				s.app.DisableTun()
			}),
		)
	})
}

// quickModeSegmented 绘制规则 / 全局 / 直连分流模式切换（与主窗口状态隔离）。
func (s *Shell) quickModeSegmented(
	c *mygoui.Context, snap app.Snapshot, p theme.Palette, ready bool,
) {
	if snap.Run.ModeRejectSeq != s.popover.modeRejectSeen {
		s.popover.modeRejectSeen = snap.Run.ModeRejectSeq
		s.popover.pendingMode = ""
	}
	if s.popover.pendingMode != "" && s.popover.pendingMode == snap.Run.Mode {
		s.popover.pendingMode = ""
	}
	current := modeIndex(snap.Run.Mode)
	pendingIdx := -1
	if s.popover.pendingMode != "" {
		pendingIdx = modeIndex(s.popover.pendingMode)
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
		ggsegmented.Disabled(!ready),
		segmentedSkin(p),
		ggsegmented.Name(locales.TrayMode()),
		ggsegmented.OnSelect(func(i int) {
			if !ready {
				return
			}
			next := modeAt(i)
			if next == snap.Run.Mode && s.popover.pendingMode == "" {
				return
			}
			s.popover.inlineError = ""
			s.popover.pendingMode = next
			s.app.SetMode(next)
		}),
	).Width(quickPanelModeWidth)
}

// quickControlErrors 把局部拒绝与快照里的失败原因就地展示在控制卡内。
func (s *Shell) quickControlErrors(c *mygoui.Context, snap app.Snapshot, p theme.Palette) {
	var lines []string
	if s.popover.inlineError != "" {
		lines = append(lines, s.popover.inlineError)
	}
	switch snap.Sysproxy.Kind {
	case "":
	case "noPrivilege":
		lines = append(lines, locales.SysproxyNoPrivilege())
	case "unsupported":
		lines = append(lines, locales.SysproxyUnsupported())
	default:
		lines = append(lines, locales.SysproxyFailed())
	}
	if snap.System.Tun.Failure != "" {
		lines = append(lines, snap.System.Tun.Failure)
	}
	if snap.Run.ModeError != "" {
		lines = append(lines, locales.QuickPanelModeFailed()+"："+snap.Run.ModeError)
	}
	if len(lines) == 0 {
		return
	}
	mygoui.Column(c).Gap(theme.SpaceHair).Children(func() {
		for _, line := range lines {
			mygoui.Text(c, line).
				FontSize(theme.TextMicro).
				TextColor(p.RedText).
				Lines(0, 2)
		}
	})
}

// quickNodes 绘制弹性节点区：直连提示、空态或策略组 + 可滚动节点列表。
func (s *Shell) quickNodes(c *mygoui.Context, snap app.Snapshot, p theme.Palette) {
	if snap.Run.Mode == "direct" {
		ggalert.New(c, locales.QuickPanelDirectHint(), ggalert.Info,
			alertSkin(p),
			ggalert.Action(locales.QuickPanelOpenMain(), s.openMainFromPopover),
		)
		return
	}
	group, ok := s.resolvePopoverGroup(snap)
	if !ok || len(group.Nodes) == 0 {
		s.quickNodesEmpty(c, p)
		return
	}

	kind, readonly := groupKind(group.Type)
	badgeText, badgeFg, badgeBg := groupBadge(kind, p)
	mygoui.Row(c).Gap(theme.SpaceXS).AlignItems(mygoui.Center).Children(func() {
		mygoui.Text(c, locales.QuickPanelGroupLabel()).
			FontSize(theme.TextMicro).
			FontWeight(600).
			LetterSpacing(0.42).
			TextColor(p.TextMuted)
		widget.TypeBadge(c, p, badgeText, badgeFg, badgeBg)
		mygoui.Spacer(c)
		mygoui.Text(c, locales.QuickPanelNodesSummary(strconv.Itoa(len(group.Nodes)))).
			FontSize(theme.TextMicro).
			TextColor(p.TextFaint).
			SingleLine()
	})
	s.quickGroupSelector(c, snap, p)
	if len(group.Nodes) > quickPanelSearchThreshold {
		gginput.New(c, &s.popover.nodeSearch,
			gginput.SM,
			inputSkin(p),
			gginput.Placeholder(locales.ProxiesSearchLabel()),
			gginput.Name(locales.ProxiesSearchLabel()),
		).FillWidth()
	} else if s.popover.nodeSearch != "" {
		s.popover.nodeSearch = ""
	}
	if readonly {
		mygoui.Text(c, locales.QuickPanelReadonlyGroup()).
			FontSize(theme.TextMicro).
			TextColor(p.TextMuted).
			SingleLine()
	}
	s.quickNodeList(c, group, readonly, p)
}

// quickGroupSelector 绘制横向滚动的策略组选择条。
func (s *Shell) quickGroupSelector(c *mygoui.Context, snap app.Snapshot, p theme.Palette) {
	mygoui.ScrollHorizontal(c).
		Height(quickPanelGroupScrollHeight).
		Shrink(0).
		Children(func() {
			mygoui.Row(c).Gap(theme.SpaceXS).AlignItems(mygoui.Center).Children(func() {
				for _, g := range snap.Proxies.Groups {
					s.quickGroupChip(c, p, g.Name, g.Name == s.popover.selectedGroup)
				}
			})
		})
}

// quickGroupChip 绘制一个策略组胶囊；点击只切换查看的组，不改动代理状态。
func (s *Shell) quickGroupChip(c *mygoui.Context, p theme.Palette, name string, active bool) {
	chip := mygoui.ButtonBase(c).
		Height(quickPanelGroupScrollHeight).
		Padding(0, 10).
		Radius(theme.RadiusPill).
		AlignItems(mygoui.Center)
	switch {
	case active:
		chip.Background(p.AccentSoft).Border(1, p.AccentBorder)
	case chip.Hovered():
		chip.Background(p.Fill).Border(1, p.CardBorder)
	default:
		chip.Background(mygoui.Transparent).Border(1, p.CardBorder)
	}
	chip.Children(func() {
		color := p.TextMuted
		if active {
			color = p.AccentInk
		}
		mygoui.Text(c, name).
			FontSize(theme.TextSmall).
			FontWeight(500).
			TextColor(color).
			SingleLine()
	})
	if chip.Clicked() && !active {
		s.popover.selectedGroup = name
		s.popover.nodeSearch = ""
	}
}

// filterPopoverNodes 按搜索词过滤节点（不区分大小写，匹配节点名或地区名）。
func filterPopoverNodes(nodes []app.NodeView, query string) []app.NodeView {
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		return nodes
	}
	out := make([]app.NodeView, 0, len(nodes))
	for _, n := range nodes {
		if strings.Contains(strings.ToLower(n.Name), q) ||
			strings.Contains(strings.ToLower(n.Region.Label), q) {
			out = append(out, n)
		}
	}
	return out
}

// quickNodeList 绘制占满剩余高度的可滚动节点列表。
func (s *Shell) quickNodeList(c *mygoui.Context, group app.GroupView, readonly bool, p theme.Palette) {
	nodes := filterPopoverNodes(group.Nodes, s.popover.nodeSearch)
	mygoui.Scroll(c).Grow(1).Gap(1).Children(func() {
		for _, node := range nodes {
			s.quickNodeRow(c, p, group, node, readonly)
		}
	})
}

// quickNodeRow 绘制单个节点行：选中标记、名称、地区标签与延迟。
func (s *Shell) quickNodeRow(
	c *mygoui.Context, p theme.Palette, group app.GroupView,
	node app.NodeView, readonly bool,
) {
	displayed := s.popoverNodeName(c, group)
	selected := node.Name == displayed
	row := mygoui.ButtonBase(c).
		Height(30).
		Shrink(0).
		Padding(0, theme.SpaceS).
		Radius(theme.RadiusButton).
		Gap(theme.SpaceS).
		AlignItems(mygoui.Center)
	switch {
	case selected:
		row.Background(p.AccentSoft)
	case row.Hovered() && !readonly:
		row.Background(p.Fill)
	}
	row.Disabled(readonly)
	row.Children(func() {
		check := mygoui.Icon(c, icons.Check).Size(13, 13).TextColor(p.Accent)
		if !selected {
			check.Opacity(0)
		}
		mygoui.Text(c, node.Name).
			FontSize(theme.TextBody).
			TextColor(p.Text).
			SingleLine().
			Ellipsis("…").
			Grow(1).
			Shrink(1)
		if node.Region.Label != "" && node.Region.Label != "未标注" {
			mygoui.Text(c, node.Region.Label).
				FontSize(theme.TextEyebrow).
				TextColor(p.TextFaint).
				SingleLine()
		}
		mygoui.Text(c, nodeDelayText(node.Delay, node.Available, node.GroupType)).
			FontSize(theme.TextMicro).
			TextColor(delayColor(node.Delay, p)).
			SingleLine()
	})
	if row.Clicked() && !readonly && node.Name != displayed {
		s.popover.pendingGroup = group.Name
		s.popover.pendingNode = node.Name
		s.popover.pendingAt = c.Now()
		s.app.SelectProxy(group.Name, node.Name)
	}
}

// quickNodesEmpty 绘制无配置或无节点时的空态与打开主窗口引导。
func (s *Shell) quickNodesEmpty(c *mygoui.Context, p theme.Palette) {
	ggempty.New(c, locales.QuickPanelNoNodes(),
		ggempty.Description(locales.QuickPanelNoNodesHint()),
		ggempty.Icon(icons.Sparkle),
		ggempty.Small(true),
		emptySkin(p),
		ggempty.Action(func() {
			if ggbutton.New(c, locales.QuickPanelOpenMain(), ggbutton.Outline, ggbutton.SM,
				buttonSkin(p), ggbutton.Leading(icons.Home),
			).Clicked() {
				s.openMainFromPopover()
			}
		}),
	)
}

// resolvePopoverGroup 返回面板当前查看的策略组，并按模式联动与失效回退更新选择。
//
// 切换到 global 模式时，若存在不区分大小写匹配 GLOBAL 的组则定位过去，
// 否则保留原组；当前选择的组已不存在（如切换了订阅）时回退到当前出口组。
func (s *Shell) resolvePopoverGroup(snap app.Snapshot) (app.GroupView, bool) {
	groups := snap.Proxies.Groups
	mode := snap.Run.Mode
	if len(groups) == 0 {
		s.popover.selectedGroup = ""
		s.popover.lastMode = mode
		return app.GroupView{}, false
	}
	if mode == "global" && s.popover.lastMode != "global" {
		for _, g := range groups {
			if strings.EqualFold(g.Name, globalGroupName) {
				s.popover.selectedGroup = g.Name
				break
			}
		}
	}
	s.popover.lastMode = mode

	for _, g := range groups {
		if g.Name == s.popover.selectedGroup {
			return g, true
		}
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
	if g, ok := findPopoverGroup(snap.Proxies.Groups, snap.Proxies.ActiveGroup); ok {
		return g, true
	}
	for _, g := range snap.Proxies.Groups {
		if g.Now != "" {
			return g, true
		}
	}
	if len(snap.Proxies.Groups) > 0 {
		return snap.Proxies.Groups[0], true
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

// popoverNodeName 返回节点行应显示的节点：优先用等待内核确认的选择。
//
// 一旦快照确认了这次选择，或超过 popoverPendingTimeout 仍未确认（如切换失败），
// 就清空待确认状态并回退到真实生效节点，避免虚假高亮永久卡住。
func (s *Shell) popoverNodeName(c *mygoui.Context, group app.GroupView) string {
	if s.popover.pendingGroup == group.Name && s.popover.pendingNode != "" {
		if group.Now == s.popover.pendingNode {
			s.popover.pendingGroup, s.popover.pendingNode = "", ""
			s.popover.pendingAt = time.Time{}
			return group.Now
		}
		if !s.popover.pendingAt.IsZero() && c.Now().Sub(s.popover.pendingAt) > popoverPendingTimeout {
			s.popover.pendingGroup, s.popover.pendingNode = "", ""
			s.popover.pendingAt = time.Time{}
			return group.Now
		}
		return s.popover.pendingNode
	}
	return group.Now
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
