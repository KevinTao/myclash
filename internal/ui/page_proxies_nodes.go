package ui

import (
	"strings"

	mygoui "github.com/egoist/mygo/ui"
	ggbutton "github.com/kevintao/goglass/components/button"
	ggcard "github.com/kevintao/goglass/components/card"
	ggtheme "github.com/kevintao/goglass/theme"

	"github.com/myclash/myclash/internal/app"
	"github.com/myclash/myclash/internal/ui/icons"
	"github.com/myclash/myclash/internal/ui/theme"
	"github.com/myclash/myclash/locales"
)

const (
	proxyNodeInset      float32 = 10
	proxyNodeActionSize float32 = 24
	proxyNodeActionGap  float32 = 4
	proxyNodeDelayMin   float32 = 56
)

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
	delay         string
	delayWidth    float32
	// index 是成员在组内的显示下标，方向键据此换算相邻卡片。
	index int
}

// proxyNodeCard 绘制详细卡片或紧凑列表单元；嵌套组成员额外提供「进入」入口。
func (s *Shell) proxyNodeCard(
	c *mygoui.Context, snap app.Snapshot, g app.GroupView, n app.NodeView, p theme.Palette,
	height float32, detailed, showFlag bool, index int,
) {
	nested := n.GroupType != ""
	delay := proxyDelayText(n)
	delayTextWidth, _ := c.MeasureText(0, mygoui.Span{Text: delay, Size: theme.TextBody})
	in := proxyCardInput{
		group: g, node: n, palette: p,
		detailed: detailed, showFlag: showFlag, index: index,
		delay: delay, delayWidth: max(proxyNodeDelayMin, delayTextWidth+8),
	}
	if nested {
		in.childNow, in.hasChild = nestedGroupNow(snap, n.Name)
		in.nestedBlocked = s.proxyNavBlocks(g, n.Name)
	}
	// 测速、收藏和「进入」作为独立按钮在卡片右侧接收点击和焦点。
	cell := mygoui.Box(c).Height(height).Grow(1).Basis(0).MinWidth(0)
	cell.Children(func() {
		s.proxyCard(c, in)
		mygoui.Row(c).Absolute().Right(proxyNodeInset).Top((height - proxyNodeActionSize) / 2).
			Gap(proxyNodeActionGap).Children(func() {
			if nested {
				s.nestedEnterButton(c, in)
			} else {
				s.proxyFavoriteButton(c, p, n).Background(p.Fill)
			}
			s.latencyPill(c, in)
		})
	})
}

// proxyCard 绘制卡片本体：选中/只读外观、卡片内容与主体点击语义。
//
// 键盘：卡片可获得焦点（Tab 与方向键），Enter 选择、Space 只测速；方向键
// 在网格内移动焦点。内描边也覆盖方向键设置的程序化焦点。
func (s *Shell) proxyCard(c *mygoui.Context, in proxyCardInput) {
	n, p := in.node, in.palette
	selected := n.Name == in.group.Now
	readonly := !in.group.Selectable
	nested := n.GroupType != ""
	radius := float32(0)
	content := func() { s.proxyCardContent(c, in, selected) }
	var card mygoui.Element
	if in.detailed {
		radius = ggtheme.Resolve(c).Radius * 1.4
		card = ggcard.New(c, cardSkin(p), ggcard.Interactive(true)).Element.
			Padding(0, proxyNodeInset).Justify(mygoui.Center).Children(content)
	} else {
		card = ggbutton.New(c, "", ggbutton.Ghost, ggbutton.MD, ggbutton.Content(content)).Element.
			Radius(0)
		if selected {
			card.Background(p.AccentSoft)
		}
	}
	card.Fill().
		Tooltip(n.Name).
		Label(nodeCardLabel(n, selected, nested, in.childNow, in.hasChild)).
		Bind(s.proxyCardHandle(in.group.Name, n.Name))
	if !readonly {
		card.AccessSelected(selected)
	}
	s.proxyCardKeys(c, card, in)
	focused := card.Focused()
	if focused || (in.detailed && selected) {
		card.DrawOver(func(pt *mygoui.Painter, r mygoui.Rect) {
			if in.detailed && selected {
				pt.Stroke(r, p.AccentBorder, radius, 1)
				if !readonly {
					bar := mygoui.Rect{X: r.X, Y: r.Y + (r.H-22)/2, W: 3, H: 22}
					pt.Fill(bar, p.Accent, 1.5)
				}
			}
			if focused {
				ring := mygoui.Rect{X: r.X + 1, Y: r.Y + 1, W: r.W - 2, H: r.H - 2}
				pt.Stroke(ring, p.Accent, radius, 2)
			}
		})
	}
	if card.Clicked() {
		s.cancelLocate()
		if !readonly {
			s.homeGroup = in.group.Name
			s.app.SelectProxy(in.group.Name, n.Name)
		}
	}
}

// proxyCardKeys 给卡片挂上方向键与 Space：方向键把焦点移向相邻卡片，Space
// 为具体节点测速，或按默认按钮行为选择嵌套组。
func (s *Shell) proxyCardKeys(c *mygoui.Context, card mygoui.Element, in proxyCardInput) {
	card.OnShortcut(0, mygoui.KeyLeft, func() { s.focusProxyCard(c, in, -1) })
	card.OnShortcut(0, mygoui.KeyRight, func() { s.focusProxyCard(c, in, 1) })
	card.OnShortcut(0, mygoui.KeyUp, func() { s.focusProxyCard(c, in, -s.proxies.cols) })
	card.OnShortcut(0, mygoui.KeyDown, func() { s.focusProxyCard(c, in, s.proxies.cols) })
	if in.node.GroupType != "" {
		return
	}
	card.OnShortcut(0, mygoui.KeySpace, func() {
		s.cancelLocate()
		s.app.TestNode(in.group.Name, in.node.Name)
	})
}

// proxyCardContent 绘制选中勾、组类型图标和名称列，并为右侧按钮留出位置。
func (s *Shell) proxyCardContent(c *mygoui.Context, in proxyCardInput, selected bool) {
	n, p := in.node, in.palette
	nested := n.GroupType != ""
	actionWidth := in.delayWidth + theme.SpaceXS + proxyNodeActionSize + proxyNodeActionGap
	mygoui.Row(c).FillWidth().MinWidth(0).Padding(0, actionWidth, 0, 0).
		Gap(theme.SpaceXS).AlignItems(mygoui.Center).Children(func() {
		if selected && in.group.Selectable {
			mygoui.Icon(c, icons.Check).FontSize(12).TextColor(p.Accent)
		}
		if nested {
			kind, _ := groupKind(n.GroupType)
			mygoui.Icon(c, groupTypeIcon(kind)).FontSize(14).
				TextColor(railIconColor(kind, selected, p))
		}
		mygoui.Column(c).Grow(1).MinWidth(0).Gap(1).Children(func() {
			nodeCardName(c, n, selected, in.detailed, p)
			if !in.detailed {
				return
			}
			if nested {
				nodeNestedChips(c, n, in.childNow, in.hasChild, in.nestedBlocked, p)
				return
			}
			nodeChips(c, n, p, in.showFlag)
		})
	})
}

// nestedGroupNow 返回嵌套组成员指向的子组当前成员；子组不在快照里时报告 false。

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
func (s *Shell) nestedEnterButton(c *mygoui.Context, in proxyCardInput) {
	tip := locales.ProxiesEnterGroup()
	if in.nestedBlocked {
		tip = locales.ProxiesEnterLoop()
	}
	ggbutton.New(c, "", ggbutton.Ghost, ggbutton.IconXS,
		ggbutton.Leading(icons.ArrowRight), ggbutton.IconSize(11),
		ggbutton.Name(locales.ProxiesEnterGroup()), ggbutton.Tooltip(tip),
		ggbutton.Disabled(in.nestedBlocked), ggbutton.OnClick(func() {
			s.cancelLocate()
			s.enterNestedGroup(in.group.Name, in.node.Name)
		}))
}

// nodeCardName 绘制节点名；紧凑模式优先保留名称两端的地区和编号。
func nodeCardName(c *mygoui.Context, n app.NodeView, selected, detailed bool, p theme.Palette) {
	name := mygoui.Text(c, n.Name).
		FontSize(theme.TextRow).
		FontWeight(b2i(selected, 500, 400)).
		TextColor(nodeNameColor(n, p)).
		SingleLine().
		Ellipsis("…").
		MinWidth(0).
		Grow(1)
	if !detailed {
		name.TruncateMiddle()
	}
}

// nodeChips 绘制详细密度卡片第二行：协议 chip 与地区 chip。卡片较窄时
// 省略旗帜 emoji，优先保证协议与地区名完整可读。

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
func (s *Shell) latencyPill(c *mygoui.Context, in proxyCardInput) {
	fg, bg := latencyLook(in.node, in.palette)
	test := locales.ProxiesTestNode()
	ggbutton.New(c, "", ggbutton.Ghost, ggbutton.IconXS,
		ggbutton.Name(strings.Join([]string{test, in.node.Name, in.delay}, "，")), ggbutton.Tooltip(test),
		ggbutton.Content(func() {
			mygoui.Text(c, in.delay).FontSize(theme.TextBody).
				TextColor(fg).SingleLine()
		}), ggbutton.OnClick(func() {
			s.cancelLocate()
			s.app.TestNode(in.group.Name, in.node.Name)
		})).Width(in.delayWidth).Background(bg)
}

// latencyLook 按可用性与延时档位返回胶囊前景与底色；测速中使用中性色。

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

// nodeNameColor 在节点不可用时把名称一并弱化，颜色不是唯一信息载体。
func nodeNameColor(n app.NodeView, p theme.Palette) mygoui.Color {
	if !n.Available {
		return p.TextMuted
	}
	return p.Text
}

// proxyDelayText 把节点的测速状态写成一行文字；测速中优先显示进度提示。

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
