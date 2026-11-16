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

// proxyNodeCard 绘制一个节点卡片：详细密度是两行（名称 + 协议/地区 chips），
// 紧凑密度只保留名称与延时。两种密度都常驻延时胶囊与选中态。
func (s *Shell) proxyNodeCard(
	c *mygoui.Context, g app.GroupView, n app.NodeView, p theme.Palette,
	height float32, detailed, showFlag bool,
) {
	selected := n.Name == g.Now
	card := mygoui.ButtonBase(c).
		Height(height).
		Grow(1).
		Basis(0).
		MinWidth(0).
		Radius(theme.RadiusBox).
		Padding(0, 10).
		Gap(theme.SpaceXS).
		AlignItems(mygoui.Center).
		Background(p.Card).
		Border(1, p.CardBorder).
		Tooltip(n.Name).
		Label(nodeCardLabel(n, selected))
	switch {
	case selected:
		card.Background(p.AccentSoft).Border(1, p.AccentBorder)
	case card.Hovered():
		card.Background(p.FillStrong)
	}
	if selected {
		card.Draw(func(pt *mygoui.Painter, r mygoui.Rect) {
			bar := mygoui.Rect{X: r.X, Y: r.Y + (r.H-22)/2, W: 3, H: 22}
			pt.Fill(bar, p.Accent, 1.5)
		})
	}
	card.Children(func() {
		if selected {
			mygoui.Icon(c, icons.Check).FontSize(12).TextColor(p.Accent)
		}
		if detailed {
			mygoui.Column(c).Grow(1).MinWidth(0).Gap(1).Children(func() {
				nodeCardName(c, n, selected, p)
				nodeChips(c, n, p, showFlag)
			})
		} else {
			nodeCardName(c, n, selected, p)
		}
		s.latencyPill(c, g.Name, n, p)
	})
	if card.Clicked() {
		s.cancelLocate()
		if g.Selectable {
			s.app.SelectProxy(g.Name, n.Name)
		}
	}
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
// 嵌套组成员没有地区时返回空串，由嵌套组卡片（US4）接管。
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

// nodeCardLabel 拼出卡片的读屏名：名称、协议、地区、延时与状态。
func nodeCardLabel(n app.NodeView, selected bool) string {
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

// proxiesEmpty 在没有可渲染组时区分几种状态：无配置、内核启动中、
// 内核失败、有配置但内核未运行，以及过滤无结果。
func (s *Shell) proxiesEmpty(c *mygoui.Context, snap app.Snapshot, p theme.Palette) {
	mygoui.Column(c).
		Grow(1).
		Center().
		Padding(24, 0, 48).
		Children(func() {
			switch {
			case snap.Run.Phase == app.PhaseStarting:
				s.messageBlock(c, p, icons.Refresh, locales.CoreStarting(), "", nil)
			case snap.Run.Phase == app.PhaseFailed:
				s.coreFailure(c, snap, p)
			case snap.Proxies.Prefs.Query != "":
				s.messageBlock(c, p, icons.Search,
					locales.ProxiesNoMatch(snap.Proxies.Prefs.Query), "", func() {
						if widget.SmallButton(c, p, nil, locales.ProxiesClearFilter(), false).
							Clicked() {
							s.filter = ""
							s.app.SetProxyQuery("")
						}
					})
			case !snap.Home.Profile.HasProfile:
				s.messageBlock(c, p, icons.Proxies, locales.ProxiesEmptyTitle(),
					locales.ProxiesEmptyBody(), s.importActions(c, p))
			default:
				s.messageBlock(c, p, icons.Refresh, locales.ProxiesPendingTitle(),
					locales.ProxiesPendingBody(), nil)
			}
		})
}

// coreFailure 显示内核失败原因与重试入口。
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
		if widget.SmallButton(c, p, icons.Refresh, locales.CoreRetry(), true).Clicked() {
			s.app.Restore()
		}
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
