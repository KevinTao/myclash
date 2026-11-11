package ui

import (
	"strconv"

	mygoui "github.com/egoist/mygo/ui"

	"github.com/myclash/myclash/internal/app"
	"github.com/myclash/myclash/internal/ui/icons"
	"github.com/myclash/myclash/internal/ui/theme"
	"github.com/myclash/myclash/internal/ui/widget"
	"github.com/myclash/myclash/locales"
)

// proxiesPage 按状态给出空态、失败态，或用虚拟化列表渲染策略组与节点。
func (s *Shell) proxiesPage(c *mygoui.Context, snap app.Snapshot, p theme.Palette) {
	s.pageShell(c, p, locales.NavProxies(), func() {
		s.proxiesSearch(c)
	}, func() {
		s.proxiesActions(c, snap, p)
	}, func() {
		s.proxiesBody(c, snap, p)
	})
}

// proxiesSearch 绘制节点搜索框。
func (s *Shell) proxiesSearch(c *mygoui.Context) {
	field := mygoui.SearchField(c, &s.filter).
		Placeholder(locales.ProxiesFilterPlaceholder()).
		Width(240)
	if field.Changed() {
		s.app.SetFilter(s.filter)
	}
}

// proxiesActions 绘制模式切换、错误提示与全部测速。
func (s *Shell) proxiesActions(c *mygoui.Context, snap app.Snapshot, p theme.Palette) {
	if s.pendingMode != "" && s.pendingMode == snap.Run.Mode {
		s.pendingMode = ""
	}
	if s.pendingMode == "" {
		s.modeIndex = modeIndex(snap.Run.Mode)
	}

	if snap.Run.Failure != "" && snap.Run.Phase == app.PhaseReady {
		mygoui.Text(c, locales.ProxiesModeFailed()).FontSize(11.5).TextColor(p.RedText).SingleLine()
	}

	if mygoui.Segmented(c, &s.modeIndex,
		locales.TrayModeRule(), locales.TrayModeGlobal(), locales.TrayModeDirect(),
	).Changed() {
		s.pendingMode = modeAt(s.modeIndex)
		s.app.SetMode(s.pendingMode)
	}

	if len(snap.Proxies.Rows) > 0 {
		if widget.SmallButton(c, p, icons.Refresh, locales.ProxiesTestAll(), false).Clicked() {
			s.app.TestAll()
		}
	}
}

// proxiesBody 绘制提示、空态或代理列表。
func (s *Shell) proxiesBody(c *mygoui.Context, snap app.Snapshot, p theme.Palette) {
	if snap.Run.Phase == app.PhaseFailed {
		s.proxiesEmpty(c, snap, p)
		return
	}
	if len(snap.Proxies.Rows) == 0 {
		s.proxiesEmpty(c, snap, p)
		return
	}

	mygoui.Column(c).Fill().Children(func() {
		if snap.Run.PortFallback {
			mygoui.Row(c).
				Padding(9, 20).
				Gap(8).
				AlignItems(mygoui.Center).
				Background(p.OrangeSoft).
				Children(func() {
					mygoui.Icon(c, icons.Warning).FontSize(14).TextColor(p.OrangeText)
					mygoui.Text(c, locales.PortFallbackNotice(
						snap.Run.PreferredPort, snap.Run.MixedPort)).
						FontSize(11.5).
						TextColor(p.OrangeText).
						Grow(1).
						Wrap()
				})
		}
		s.proxiesList(c, snap, p)
	})
}

// proxiesList 用虚拟化列表绘制组头与节点，组头在滚动时吸附在顶部。
func (s *Shell) proxiesList(c *mygoui.Context, snap app.Snapshot, p theme.Palette) {
	rows := snap.Proxies.Rows
	s.proxyList.Key = func(i int) any {
		if i < 0 || i >= len(rows) {
			return i
		}
		r := rows[i]
		return r.Kind + "|" + r.Group + "|" + r.Name
	}
	s.proxyList.Label = func(i int) string {
		if i < 0 || i >= len(rows) {
			return ""
		}
		return rows[i].Name
	}
	s.proxyList.Header = func(i int) bool {
		return i >= 0 && i < len(rows) && rows[i].Kind == app.RowGroup
	}

	mygoui.List(c, &s.proxyList, len(rows), func(i int) {
		row := rows[i]
		if row.Kind == app.RowGroup {
			s.groupRow(c, row, p)
			return
		}
		s.nodeRow(c, row, p, isLastInGroup(rows, i))
	}).Grow(1).Padding(8, 20, 20)
}

// groupRow 绘制吸附在列表顶部的策略组头。
func (s *Shell) groupRow(c *mygoui.Context, row app.ProxyRow, p theme.Palette) {
	el := mygoui.Row(c).
		Height(52).
		Padding(0, 14).
		Gap(9).
		AlignItems(mygoui.Center).
		Radius(13, 13, 0, 0).
		Background(p.CardSolid).
		BorderWidth(1, 1, 1, 1).
		BorderColor(p.CardBorder)
	el.Children(func() {
		mygoui.Box(c).Size(4, 18).Radius(2).Background(p.Accent)
		mygoui.Text(c, row.Name).
			FontSize(13.5).
			FontWeight(600).
			TextColor(p.Text).
			SingleLine().
			Grow(1)
		widget.Pill(c, p, strconv.Itoa(row.Nodes), p.TextMuted, p.Fill, mygoui.Transparent)
		if row.Now != "" {
			mygoui.Text(c, locales.ProxiesGroupNow(row.Now)).
				FontSize(11).
				TextColor(p.TextMuted).
				SingleLine().
				MaxWidth(220)
		}
		if widget.SmallButton(c, p, icons.Refresh, locales.ProxiesTestGroup(), false).Clicked() {
			s.app.TestGroup(row.Group)
		}
	})
}

// nodeRow 绘制一个可选节点。
func (s *Shell) nodeRow(c *mygoui.Context, row app.ProxyRow, p theme.Palette, last bool) {
	radii := [4]float32{0, 0, 0, 0}
	margin := [4]float32{0, 0, 0, 0}
	if last {
		radii = [4]float32{0, 0, 13, 13}
		margin = [4]float32{0, 0, 12, 0}
	}

	el := mygoui.Row(c).
		Height(40).
		PaddingStart(20).
		PaddingEnd(14).
		Gap(10).
		AlignItems(mygoui.Center).
		Radius(radii[0], radii[1], radii[2], radii[3]).
		Margin(margin[0], margin[1], margin[2], margin[3]).
		Background(p.Card).
		BorderWidth(0, 1, borderBottom(last), 1).
		BorderColor(p.CardBorder).
		OnClick(func() { s.app.SelectProxy(row.Group, row.Name) })
	el.Draw(func(pt *mygoui.Painter, r mygoui.Rect) {
		bg := p.Card
		switch {
		case row.Selected:
			bg = p.AccentSoft
		case el.Hovered():
			bg = p.Fill
		}
		pt.FillRadii(r, radii, bg)
		if row.Selected {
			bar := mygoui.Rect{X: r.X, Y: r.Y + (r.H-18)/2, W: 3, H: 18}
			pt.Fill(bar, p.Accent, 1.5)
		}
		if !last {
			y := r.Y + r.H - 1
			pt.Line(r.X+20, y, r.X+r.W-14, y, 1, p.Separator)
		}
	})
	el.Children(func() {
		mygoui.Text(c, row.Name).
			FontSize(12.5).
			FontWeight(b2i(row.Selected, 600, 400)).
			TextColor(p.Text).
			SingleLine().
			Grow(1)
		s.latency(c, row, p)
		if row.Selected {
			mygoui.Icon(c, icons.Check).FontSize(14).TextColor(p.Accent)
		}
	})
}

// latency 绘制节点右侧的延迟胶囊。
func (s *Shell) latency(c *mygoui.Context, row app.ProxyRow, p theme.Palette) {
	if row.Testing {
		mygoui.Row(c).Gap(5).AlignItems(mygoui.Center).Children(func() {
			mygoui.Spinner(c).FontSize(11)
			mygoui.Text(c, locales.ProxiesTesting()).FontSize(11).TextColor(p.TextMuted)
		})
		return
	}
	fg, bg := p.TextMuted, p.Fill
	switch {
	case !row.Available:
		fg, bg = p.RedText, p.RedSoft
	case row.Delay > 0 && row.Delay <= 150:
		fg, bg = p.GreenText, p.GreenSoft
	case row.Delay > 0 && row.Delay <= 300:
		fg, bg = p.OrangeText, p.OrangeSoft
	case row.Delay > 0:
		fg, bg = p.RedText, p.RedSoft
	}
	// 点延迟胶囊只测这一个节点，不会改变当前选择。
	mygoui.Row(c).
		OnClick(func() { s.app.TestNode(row.Group, row.Name) }).
		Children(func() {
			widget.Pill(c, p, delayText(row), fg, bg, mygoui.Transparent)
		})
}

// proxiesEmpty 在没有可渲染行时区分几种状态：无配置、内核启动中、
// 内核失败、有配置但内核未运行，以及过滤无结果。
func (s *Shell) proxiesEmpty(c *mygoui.Context, snap app.Snapshot, p theme.Palette) {
	mygoui.Column(c).
		Grow(1).
		Center().
		Padding(24, 0, 48).
		Children(func() {
			switch {
			case snap.Run.Phase == app.PhaseStarting:
				s.messageBlock(c, p, icons.Refresh, locales.CoreStarting(), "", false)
			case snap.Run.Phase == app.PhaseFailed:
				s.coreFailure(c, snap, p)
			case snap.Proxies.Filter != "":
				s.messageBlock(c, p, icons.Search, locales.ProxiesNoMatch(snap.Proxies.Filter), "", false)
			case !snap.Home.Profile.HasProfile:
				s.messageBlock(c, p, icons.Proxies, locales.ProxiesEmptyTitle(),
					locales.ProxiesEmptyBody(), true)
			default:
				s.messageBlock(c, p, icons.Refresh, locales.ProxiesPendingTitle(),
					locales.ProxiesPendingBody(), false)
			}
		})
}

// coreFailure 显示内核失败原因与重试入口。
func (s *Shell) coreFailure(c *mygoui.Context, snap app.Snapshot, p theme.Palette) {
	card := widget.Card(c, p).Width(560).Padding(28).Gap(12).AlignItems(mygoui.Center)
	card.Children(func() {
		widget.IconTile(c, 52, 15, p.Red, p.Orange, p.AccentText, icons.Warning, 25)
		mygoui.Text(c, locales.CoreFailedTitle()).FontSize(17).FontWeight(600).TextColor(p.Text)
		mygoui.Text(c, locales.CoreFailedHint()).
			FontSize(12).
			TextColor(p.TextMuted).
			TextAlign(mygoui.Center).
			MaxWidth(460).
			Lines(0, 3)
		if snap.Run.FailureDetail != "" {
			mygoui.Text(c, snap.Run.FailureDetail).
				FontSize(11).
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

// messageBlock 渲染一段居中的空态卡片。
func (s *Shell) messageBlock(
	c *mygoui.Context, p theme.Palette, icon *mygoui.SVG,
	title, body string, importAction bool,
) {
	actions := func() {
		if !importAction {
			return
		}
		if widget.SmallButton(c, p, icons.Link, locales.HomeImportUrl(), true).Clicked() {
			s.importDlg.Open = true
		}
		if widget.SmallButton(c, p, icons.File, locales.HomeImportFile(), false).Clicked() {
			s.pickAndImport()
		}
	}
	widget.EmptyState(c, p, icon, title, body, 560, actions)
}

// delayText 把节点的测速状态写成一行文字。
func delayText(row app.ProxyRow) string {
	switch {
	case row.Testing:
		return locales.ProxiesTesting()
	case row.Delay > 0:
		return locales.ProxiesDelay(row.Delay)
	case row.Available:
		return locales.ProxiesUntested()
	default:
		return locales.ProxiesUnavailable()
	}
}

// isLastInGroup 判断节点行是否是所在策略组的最后一行。
func isLastInGroup(rows []app.ProxyRow, i int) bool {
	return i == len(rows)-1 || rows[i+1].Kind == app.RowGroup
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

// borderBottom 返回节点行底边的宽度：组内最后一行有底边，
// 其余由分隔线代替。
func borderBottom(last bool) float32 {
	if last {
		return 1
	}
	return 0
}
