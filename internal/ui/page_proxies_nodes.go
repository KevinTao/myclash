package ui

import (
	"strings"

	mygoui "github.com/egoist/mygo/ui"

	"github.com/myclash/myclash/internal/app"
	"github.com/myclash/myclash/internal/ui/icons"
	"github.com/myclash/myclash/internal/ui/theme"
	"github.com/myclash/myclash/internal/ui/widget"
	"github.com/myclash/myclash/locales"
)

// proxiesNestedEnterRight 是嵌套组卡片「进入」按钮距卡片右缘的距离：
// 让开右侧 10 DIP 内边距与 58 DIP 的延时胶囊。
const proxiesNestedEnterRight float32 = 74

// proxyCardInput 是一张节点卡片的绘制输入。字段较多，集中成结构避免
// 逐层传参时错位。
type proxyCardInput struct {
	group         app.GroupView
	node          app.NodeView
	palette       theme.Palette
	detailed      bool
	showFlag      bool
	childNow      string
	hasChild      bool
	nestedBlocked bool
}

// proxyNodeCard 绘制一个节点卡片：详细密度是两行（名称 + 协议/地区 chips），
// 紧凑密度只保留名称与延时。只读组不呈现可选语义（无勾选、无选中竖条、
// 悬停不提示、主体点击不发选择）；嵌套组成员额外提供「进入」入口。
func (s *Shell) proxyNodeCard(
	c *mygoui.Context, snap app.Snapshot, g app.GroupView, n app.NodeView, p theme.Palette,
	height float32, detailed, showFlag bool,
) {
	nested := n.GroupType != ""
	in := proxyCardInput{
		group: g, node: n, palette: p,
		detailed: detailed, showFlag: showFlag,
	}
	if nested {
		in.childNow, in.hasChild = nestedGroupNow(snap, n.Name)
		in.nestedBlocked = s.proxyNavBlocks(g, n.Name)
	}
	// 卡片与「进入」按钮做成兄弟节点：按钮绝对定位浮在卡片右侧。
	// 若把按钮嵌进卡片里，卡片作为按钮在可达性树中是叶子，读屏器就
	// 无法单独聚焦「进入」。
	cell := mygoui.Box(c).Height(height).Grow(1).Basis(0).MinWidth(0)
	cell.Children(func() {
		s.proxyCard(c, in)
		if nested {
			s.nestedEnterButton(c, in).
				Absolute().
				Right(proxiesNestedEnterRight).
				Top((height - 20) / 2)
		}
	})
}

// proxyCard 绘制卡片本体：选中/只读外观、卡片内容与主体点击语义。
func (s *Shell) proxyCard(c *mygoui.Context, in proxyCardInput) {
	n, p := in.node, in.palette
	selected := n.Name == in.group.Now
	readonly := !in.group.Selectable
	nested := n.GroupType != ""
	card := mygoui.ButtonBase(c).
		Fill().
		Radius(theme.RadiusBox).
		Padding(0, 10).
		Gap(theme.SpaceXS).
		AlignItems(mygoui.Center).
		Background(p.Card).
		Border(1, p.CardBorder).
		Tooltip(n.Name).
		Label(nodeCardLabel(n, selected, nested, in.childNow, in.hasChild))
	switch {
	case selected:
		card.Background(p.AccentSoft).Border(1, p.AccentBorder)
	case card.Hovered() && !readonly:
		card.Background(p.FillStrong)
	}
	if selected && !readonly {
		card.Draw(func(pt *mygoui.Painter, r mygoui.Rect) {
			bar := mygoui.Rect{X: r.X, Y: r.Y + (r.H-22)/2, W: 3, H: 22}
			pt.Fill(bar, p.Accent, 1.5)
		})
	}
	card.Children(func() { s.proxyCardContent(c, in, selected) })
	if card.Clicked() {
		s.cancelLocate()
		if !readonly {
			s.app.SelectProxy(in.group.Name, n.Name)
		}
	}
}

// proxyCardContent 绘制卡片内容行：选中勾、组类型图标、名称列与延时胶囊。
// 只读组不画选中勾，避免呈现「可手动选择」的暗示。
func (s *Shell) proxyCardContent(c *mygoui.Context, in proxyCardInput, selected bool) {
	n, p := in.node, in.palette
	readonly := !in.group.Selectable
	nested := n.GroupType != ""
	if selected && !readonly {
		mygoui.Icon(c, icons.Check).FontSize(12).TextColor(p.Accent)
	}
	if nested {
		kind, _ := groupKind(n.GroupType)
		mygoui.Icon(c, groupTypeIcon(kind)).FontSize(14).
			TextColor(railIconColor(kind, selected, p))
	}
	column := mygoui.Column(c).Grow(1).MinWidth(0).Gap(1)
	if nested {
		// 给右侧浮层按钮让出位置，长名字不会穿到按钮底下。
		column.Padding(0, 24, 0, 0)
	}
	column.Children(func() {
		nodeCardName(c, n, selected, p)
		if !in.detailed {
			return
		}
		if nested {
			nodeNestedChips(c, n, in.childNow, in.hasChild, in.nestedBlocked, p)
			return
		}
		nodeChips(c, n, p, in.showFlag)
	})
	s.latencyPill(c, in.group.Name, n, p)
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

// nodeNestedChips 绘制嵌套组成员卡片的第二行：组类型 chip 与子组当前成员。
// 循环引用时改显示原因，避免用户对着不能用的入口猜。
func nodeNestedChips(
	c *mygoui.Context, n app.NodeView, childNow string, hasChild, blocked bool, p theme.Palette,
) {
	kind, _ := groupKind(n.GroupType)
	mygoui.Row(c).Gap(theme.SpaceTiny).MinWidth(0).Children(func() {
		nodeChip(c, p, groupKindText(kind), 0)
		switch {
		case blocked:
			mygoui.Text(c, locales.ProxiesEnterLoop()).
				FontSize(theme.TextEyebrow).
				TextColor(p.RedText).
				SingleLine()
		case !hasChild || childNow == "":
			mygoui.Text(c, locales.ProxiesNestedNow(locales.ProxiesGroupNone())).
				FontSize(theme.TextEyebrow).
				TextColor(p.TextMuted).
				SingleLine()
		default:
			mygoui.Text(c, locales.ProxiesNestedNow(childNow)).
				FontSize(theme.TextEyebrow).
				TextColor(p.TextMuted).
				SingleLine()
		}
	})
}

// nestedEnterButton 绘制嵌套组卡片上的「进入」按钮：切换工作台到子组，
// 不改变父组的当前成员。循环引用时禁用并用提示说明原因。
func (s *Shell) nestedEnterButton(c *mygoui.Context, in proxyCardInput) mygoui.Element {
	p := in.palette
	blocked := in.nestedBlocked
	btn := mygoui.ButtonBase(c).
		Width(20).
		Height(20).
		Radius(5).
		Center().
		Label(locales.ProxiesEnterGroup()).
		Tooltip(locales.ProxiesEnterGroup()).
		Disabled(blocked)
	fg, bg := p.TextMuted, p.Fill
	switch {
	case blocked:
		fg, bg = p.TextFaint, mygoui.Transparent
		btn.Tooltip(locales.ProxiesEnterLoop())
	case btn.Hovered():
		fg, bg = p.Text, p.FillStrong
	}
	btn.Background(bg)
	btn.Children(func() {
		mygoui.Icon(c, icons.ArrowRight).FontSize(11).TextColor(fg)
	})
	if btn.Clicked() && !blocked {
		s.cancelLocate()
		s.enterNestedGroup(in.group.Name, in.node.Name)
	}
	return btn
}

// nodeCardName 绘制节点名；不可用时一并弱化颜色。
func nodeCardName(c *mygoui.Context, n app.NodeView, selected bool, p theme.Palette) {
	mygoui.Text(c, n.Name).
		FontSize(theme.TextRow).
		FontWeight(b2i(selected, 500, 400)).
		TextColor(nodeNameColor(n, p)).
		SingleLine().
		Grow(1)
}

// nodeChips 绘制详细密度卡片第二行：协议 chip 与地区 chip。卡片较窄时
// 省略旗帜 emoji，优先保证协议与地区名完整可读。
func nodeChips(c *mygoui.Context, n app.NodeView, p theme.Palette, showFlag bool) {
	mygoui.Row(c).Gap(theme.SpaceTiny).MinWidth(0).Children(func() {
		nodeChip(c, p, nodeProtocolText(n), 0)
		if region := nodeRegionText(n, showFlag); region != "" {
			nodeChip(c, p, region, 120)
		}
	})
}

// nodeChip 绘制一枚 16 DIP 高的浅底小标签；maxWidth 为 0 时按内容取宽，
// 否则允许收缩并在内部截断。
func nodeChip(c *mygoui.Context, p theme.Palette, text string, maxWidth float32) {
	chip := mygoui.Row(c).
		Height(16).
		Padding(0, 5).
		Radius(4).
		Background(p.Fill).
		AlignItems(mygoui.Center).
		MinWidth(0)
	if maxWidth > 0 {
		chip.MaxWidth(maxWidth).Shrink(1)
	}
	chip.Children(func() {
		mygoui.Text(c, text).
			FontSize(theme.TextEyebrow).
			TextColor(p.TextMuted).
			SingleLine()
	})
}

// nodeProtocolText 返回卡片上的协议短标签；具体节点缺协议时用占位文案，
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

// nodeRegionText 返回卡片上的地区文案：旗帜 + 中文名；未识别时用占位文案。
// 嵌套组成员没有地区，第二行由 nodeNestedChips 显示子组当前成员。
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

// nodeCardLabel 拼出卡片的读屏名：具体节点是名称、协议、地区、延时与状态；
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

// nodeStatusText 返回卡片状态：已选择、可用或不可用。颜色之外必须同时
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

// latencyPill 绘制延时胶囊；点它只测这一个节点，不改当前选择。
func (s *Shell) latencyPill(
	c *mygoui.Context, group string, n app.NodeView, p theme.Palette,
) {
	fg, bg := latencyLook(n, p)
	wrap := mygoui.Row(c).
		OnClick(func() {
			s.cancelLocate()
			s.app.TestNode(group, n.Name)
		}).
		Tooltip(locales.ProxiesTestNode())
	if wrap.Hovered() && bg == mygoui.Transparent {
		bg = p.Fill
	}
	wrap.Children(func() {
		mygoui.Row(c).
			Height(22).
			MinWidth(58).
			Padding(0, 7).
			Radius(6).
			Justify(mygoui.End).
			AlignItems(mygoui.Center).
			Background(bg).
			Children(func() {
				mygoui.Text(c, proxyDelayText(n)).
					FontSize(theme.TextBody).
					TextColor(fg).
					SingleLine()
			})
	})
}

// latencyLook 按可用性与延时档位返回胶囊前景与底色；测速中使用中性色。
func latencyLook(n app.NodeView, p theme.Palette) (fg, bg mygoui.Color) {
	switch {
	case n.Testing:
		return p.TextMuted, mygoui.Transparent
	case !n.Available:
		return p.RedText, p.Red.Alpha(0.10)
	case n.Delay > 0 && n.Delay <= 150:
		return p.TextMuted, mygoui.Transparent
	case n.Delay > 0 && n.Delay <= 300:
		return p.OrangeText, p.Orange.Alpha(0.10)
	case n.Delay > 0:
		return p.RedText, p.Red.Alpha(0.10)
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

// proxiesEmpty 在没有可渲染组时区分状态：内核启动中、内核失败、无订阅、
// 有配置但内核未运行、有配置却没有代理节点，以及搜索无结果。每种状态都给
// 出说明与可执行入口，避免用户停在一句「暂无节点」上。
func (s *Shell) proxiesEmpty(c *mygoui.Context, snap app.Snapshot, p theme.Palette) {
	mygoui.Column(c).
		Grow(1).
		Center().
		Padding(24, theme.PagePaddingX, 48).
		Children(func() {
			switch {
			case snap.Run.Phase == app.PhaseStarting:
				s.messageBlock(c, p, icons.Refresh, locales.CoreStarting(), "", nil)
			case snap.Run.Phase == app.PhaseFailed:
				s.coreFailure(c, snap, p)
			case !snap.Home.Profile.HasProfile:
				s.messageBlock(c, p, icons.Proxies, locales.ProxiesEmptyTitle(),
					locales.ProxiesEmptyBody(), s.importActions(c, p))
			case snap.Proxies.Prefs.Query != "":
				s.messageBlock(c, p, icons.Search,
					locales.ProxiesNoMatch(snap.Proxies.Prefs.Query), "", func() {
						if widget.SmallButton(c, p, nil, locales.ProxiesClearFilter(), false).
							Clicked() {
							s.filter = ""
							s.app.SetProxyQuery("")
						}
					})
			case snap.Run.Phase == app.PhaseReady:
				// 内核已运行仍没有组：配置里确实没有代理节点，与「未运行」分开说。
				s.messageBlock(c, p, icons.Proxies, locales.ProxiesNoNodesTitle(),
					locales.ProxiesNoNodesBody(), s.viewLogsAction(c, p))
			default:
				s.messageBlock(c, p, icons.Power, locales.ProxiesPendingTitle(),
					locales.ProxiesPendingBody(), s.viewLogsAction(c, p))
			}
		})
}

// viewLogsAction 返回「查看日志」入口：切到应用日志并跳到日志页，用于内核
// 未运行或配置里没有节点时排查原因。
func (s *Shell) viewLogsAction(c *mygoui.Context, p theme.Palette) func() {
	return func() {
		if widget.SmallButton(c, p, icons.Logs, locales.ObsEmptyFailedLogs(), false).Clicked() {
			s.openAppLogs()
		}
	}
}

// openAppLogs 把日志来源切到应用日志并跳转日志页。
func (s *Shell) openAppLogs() {
	s.app.SetLogsSource(app.LogSourceApp)
	s.Navigate("/logs")
}

// coreFailure 显示内核失败原因与两个入口：重启内核、查看应用日志。
func (s *Shell) coreFailure(c *mygoui.Context, snap app.Snapshot, p theme.Palette) {
	card := widget.Card(c, p).
		Width(560).
		Padding(theme.Space2XL).
		Gap(theme.SpaceM).
		AlignItems(mygoui.Center)
	card.Children(func() {
		widget.IconTile(c, 52, 15, p.Red, p.Orange, p.AccentText, icons.Warning, 25)
		mygoui.Text(c, locales.CoreFailedTitle()).
			FontSize(theme.TextTitle).
			FontWeight(600).
			TextColor(p.Text)
		mygoui.Text(c, locales.CoreFailedHint()).
			FontSize(theme.TextBody).
			TextColor(p.TextMuted).
			TextAlign(mygoui.Center).
			MaxWidth(460).
			Lines(0, 3)
		if snap.Run.FailureDetail != "" {
			mygoui.Text(c, snap.Run.FailureDetail).
				FontSize(theme.TextMicro).
				TextColor(p.RedText).
				TextAlign(mygoui.Center).
				MaxWidth(460).
				Lines(0, 3)
		}
		mygoui.Row(c).Gap(theme.SpaceS).AlignItems(mygoui.Center).Children(func() {
			if widget.SmallButton(c, p, icons.Refresh, locales.CoreRetry(), true).
				Clicked() {
				s.app.Restore()
			}
			if widget.SmallButton(c, p, icons.Logs,
				locales.ObsEmptyFailedLogs(), false).Clicked() {
				s.openAppLogs()
			}
		})
	})
}

// messageBlock 渲染一段居中的空态卡片；actions 为 nil 时不显示按钮。
func (s *Shell) messageBlock(
	c *mygoui.Context, p theme.Palette, icon *mygoui.SVG,
	title, body string, actions func(),
) {
	widget.EmptyState(c, p, icon, title, body, 560, actions)
}

// importActions 返回空态里的两个导入入口。
func (s *Shell) importActions(c *mygoui.Context, p theme.Palette) func() {
	return func() {
		if widget.SmallButton(c, p, icons.Link, locales.HomeImportUrl(), true).Clicked() {
			s.importDlg.Open = true
		}
		if widget.SmallButton(c, p, icons.File, locales.HomeImportFile(), false).Clicked() {
			s.pickAndImport()
		}
	}
}

// b2i 在条件为真时返回 a，否则返回 b。
func b2i(cond bool, a, b int) int {
	if cond {
		return a
	}
	return b
}

// statusText 把导入状态映射为当前语言的提示；无提示时返回空串。
func statusText(status app.ImportState) string {
	if status.Busy || status.Done || status.Kind == "" {
		return ""
	}
	switch status.Kind {
	case "network":
		return locales.ImportErrorNetwork()
	case "timeout":
		return locales.ImportErrorTimeout()
	case "invalidConfig":
		return locales.ImportErrorInvalidConfig()
	default:
		return locales.ImportErrorUnknown()
	}
}

// modeAt 把分段控件的下标映射为模式名。
func modeAt(index int) string {
	switch index {
	case 1:
		return "global"
	case 2:
		return "direct"
	default:
		return "rule"
	}
}

// modeIndex 把模式名映射为分段控件的下标。
func modeIndex(mode string) int {
	switch mode {
	case "global":
		return 1
	case "direct":
		return 2
	default:
		return 0
	}
}
