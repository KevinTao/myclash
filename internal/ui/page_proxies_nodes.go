package ui

import (
	mygoui "github.com/egoist/mygo/ui"

	"github.com/myclash/myclash/internal/app"
	"github.com/myclash/myclash/internal/ui/icons"
	"github.com/myclash/myclash/internal/ui/theme"
	"github.com/myclash/myclash/internal/ui/widget"
	"github.com/myclash/myclash/locales"
)

// nodeRow 绘制一个可选节点。
func (s *Shell) nodeRow(c *mygoui.Context, row proxyRowView, p theme.Palette) {
	el := mygoui.ButtonBase(c).
		Height(theme.NodeRowHeight).
		Padding(0, 10, 0, theme.SpaceM).
		Gap(9).
		AlignItems(mygoui.Center).
		OnClick(func() {
			s.cancelLocate()
			s.app.SelectProxy(row.group, row.name)
		})
	el.Draw(func(pt *mygoui.Painter, r mygoui.Rect) {
		// 节点行内缩 5 DIP，悬停与选中都画在这块内衬上。
		inner := mygoui.Rect{X: r.X + 5, Y: r.Y, W: r.W - 10, H: r.H}
		switch {
		case row.selected:
			pt.FillGradient(inner, mygoui.LinearGradient{
				Angle: 90,
				Stops: []mygoui.GradientStop{
					{Color: p.RowFrom, At: 0},
					{Color: p.RowTo, At: 0.6},
					{Color: mygoui.Transparent, At: 1},
				},
			}, theme.RadiusRow)
			bar := mygoui.Rect{X: r.X, Y: r.Y + (r.H-18)/2, W: 3, H: 18}
			pt.Fill(bar, p.Accent, 1.5)
		case el.Hovered():
			pt.FillRadii(inner, theme.Radii(theme.RadiusRow), p.Fill)
		}
		pt.Line(r.X+theme.SpaceM, r.Y+0.5, r.X+r.W-theme.SpaceM, r.Y+0.5, 1, p.Separator)
	})
	el.Children(func() {
		mygoui.Text(c, row.name).
			FontSize(theme.TextRow).
			FontWeight(b2i(row.selected, 500, 400)).
			TextColor(p.Text).
			SingleLine().
			Grow(1)
		s.latency(c, row, p)
		if row.selected {
			mygoui.Icon(c, icons.Check).FontSize(15).TextColor(p.Accent)
		} else {
			mygoui.Box(c).Size(15, 15)
		}
	})
}

// latency 绘制节点右侧的延迟；点它只测这一个节点，不改当前选择。
func (s *Shell) latency(c *mygoui.Context, row proxyRowView, p theme.Palette) {
	if row.testing {
		mygoui.Row(c).Gap(5).AlignItems(mygoui.Center).Children(func() {
			mygoui.Spinner(c).FontSize(11)
			mygoui.Text(c, locales.ProxiesTesting()).
				FontSize(theme.TextSmall).
				TextColor(p.TextMuted)
		})
		return
	}
	fg, bg := p.TextMuted, mygoui.Transparent
	switch {
	case !row.available:
		fg, bg = p.RedText, p.Red.Alpha(0.10)
	case row.delay > 0 && row.delay <= 150:
		fg, bg = p.TextMuted, mygoui.Transparent
	case row.delay > 0 && row.delay <= 300:
		fg, bg = p.OrangeText, p.Orange.Alpha(0.10)
	case row.delay > 0:
		fg, bg = p.RedText, p.Red.Alpha(0.10)
	}
	wrap := mygoui.Row(c).
		OnClick(func() {
			s.cancelLocate()
			s.app.TestNode(row.group, row.name)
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
				mygoui.Text(c, delayText(row)).
					FontSize(theme.TextBody).
					TextColor(fg).
					SingleLine()
			})
	})
}

// expandRow 绘制组尾的「显示全部 N 个节点 / 收起」按钮。
func (s *Shell) expandRow(c *mygoui.Context, row proxyRowView, p theme.Palette) {
	label := locales.ProxiesShowAll(row.hidden)
	if !row.collapsed {
		label = locales.ProxiesCollapse()
	}
	b := mygoui.ButtonBase(c).
		Height(36).
		Radius(theme.RadiusButton).
		Center().
		Gap(5).
		Padding(0, 8, 8, 8)
	b.Draw(func(pt *mygoui.Painter, r mygoui.Rect) {
		btn := mygoui.Rect{X: r.X + 8, Y: r.Y + 1, W: r.W - 16, H: r.H - 9}
		bg := p.Fill
		if b.Hovered() {
			bg = p.FillStrong
		}
		pt.FillRadii(btn, theme.Radii(theme.RadiusButton), bg)
		pt.Line(r.X+theme.SpaceM, r.Y+0.5, r.X+r.W-theme.SpaceM, r.Y+0.5, 1, p.Separator)
	})
	b.Children(func() {
		mygoui.Text(c, label).
			FontSize(theme.TextBody).
			FontWeight(500).
			TextColor(p.TextMuted).
			SingleLine()
		mygoui.Icon(c, icons.Chevron).
			FontSize(12).
			TextColor(p.TextMuted)
	})
	if b.Clicked() {
		s.cancelLocate()
		s.expanded[row.group] = row.collapsed
	}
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
				s.messageBlock(c, p, icons.Refresh, locales.CoreStarting(), "", nil)
			case snap.Run.Phase == app.PhaseFailed:
				s.coreFailure(c, snap, p)
			case snap.Proxies.Filter != "":
				s.messageBlock(c, p, icons.Search,
					locales.ProxiesNoMatch(snap.Proxies.Filter), "", func() {
						if widget.SmallButton(c, p, nil, locales.ProxiesClearFilter(), false).
							Clicked() {
							s.filter = ""
							s.app.SetFilter("")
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

// delayText 把节点的测速状态写成一行文字。
func delayText(row proxyRowView) string {
	switch {
	case row.testing:
		return locales.ProxiesTesting()
	case row.delay > 0:
		return locales.ProxiesDelay(row.delay)
	case row.available:
		return locales.ProxiesUntested()
	default:
		return locales.ProxiesUnavailable()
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
