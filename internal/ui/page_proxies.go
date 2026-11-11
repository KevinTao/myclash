package ui

import (
	mygoui "github.com/egoist/mygo/ui"

	"github.com/myclash/myclash/internal/app"
	"github.com/myclash/myclash/locales"
)

// proxiesPage 按状态给出空态、失败态，或用虚拟化列表渲染策略组与节点。
func (s *Shell) proxiesPage(c *mygoui.Context, snap app.Snapshot) {
	s.proxiesToolbar(c, snap)

	if len(snap.Proxies.Rows) == 0 {
		s.proxiesEmpty(c, snap)
		return
	}

	if snap.Run.PortFallback {
		mygoui.Row(c).Padding(8).Children(func() {
			mygoui.Text(c, locales.PortFallbackNotice(snap.Run.PreferredPort, snap.Run.MixedPort)).
				TextColor(c.Theme().Warning)
		})
	}

	rows := snap.Proxies.Rows
	mygoui.List(c, &s.proxyList, len(rows), func(i int) {
		row := rows[i]
		if row.Kind == app.RowGroup {
			mygoui.Row(c).Padding(8).Gap(8).AlignItems(mygoui.Center).Children(func() {
				mygoui.Text(c, row.Name).Bold().Grow(1)
				if mygoui.Button(c, locales.ProxiesTestGroup()).Clicked() {
					s.app.TestGroup(row.Group)
				}
			})
			return
		}

		mygoui.Row(c).Gap(8).AlignItems(mygoui.Center).Padding(6).
			OnClick(func() { s.app.SelectProxy(row.Group, row.Name) }).
			Children(func() {
				mark := "  "
				if row.Selected {
					mark = "✓ "
				}
				mygoui.Text(c, mark+row.Name).Grow(1)
				mygoui.Text(c, delayText(row)).TextColor(delayColor(c, row))
			})
	})
}

// proxiesToolbar 绘制模式切换与搜索框。
func (s *Shell) proxiesToolbar(c *mygoui.Context, snap app.Snapshot) {
	// 切换是异步的：快照确认前面板保持用户的选择，避免控件回弹。
	if s.pendingMode != "" && s.pendingMode == snap.Run.Mode {
		s.pendingMode = ""
	}
	if s.pendingMode == "" {
		s.modeIndex = modeIndex(snap.Run.Mode)
	}

	mygoui.Row(c).Padding(8).Gap(12).AlignItems(mygoui.Center).Children(func() {
		if mygoui.Segmented(c, &s.modeIndex,
			locales.TrayModeRule(), locales.TrayModeGlobal(), locales.TrayModeDirect(),
		).Changed() {
			s.pendingMode = modeAt(s.modeIndex)
			s.app.SetMode(s.pendingMode)
		}

		if snap.Run.Failure != "" && snap.Run.Phase == app.PhaseReady {
			mygoui.Text(c, locales.ProxiesModeFailed()).TextColor(c.Theme().Danger)
		}

		if mygoui.SearchField(c, &s.filter).
			Placeholder(locales.ProxiesFilterPlaceholder()).
			Changed() {
			s.app.SetFilter(s.filter)
		}
	})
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

// proxiesEmpty 在没有可渲染行时区分四种状态：无配置、内核启动中、内核失败、
// 有配置但内核未运行。失败时把原因显示出来，避免「什么也没有」。
func (s *Shell) proxiesEmpty(c *mygoui.Context, snap app.Snapshot) {
	switch {
	case snap.Run.Phase == app.PhaseStarting:
		s.messageBlock(c, locales.CoreStarting(), "")
	case snap.Run.Phase == app.PhaseFailed:
		s.coreFailure(c, snap)
	case snap.Proxies.Filter != "":
		s.messageBlock(c, locales.ProxiesNoMatch(snap.Proxies.Filter), "")
	case !snap.Home.Profile.HasProfile:
		s.messageBlock(c, locales.ProxiesEmptyTitle(), locales.ProxiesEmptyBody())
	default:
		s.messageBlock(c, locales.ProxiesPendingTitle(), locales.ProxiesPendingBody())
	}
}

// coreFailure 显示内核失败原因与重试入口。
func (s *Shell) coreFailure(c *mygoui.Context, snap app.Snapshot) {
	mygoui.Column(c).Fill().Center().Gap(10).Padding(24).Children(func() {
		mygoui.Text(c, locales.CoreFailedTitle()).FontSize(16).Bold()
		mygoui.Text(c, locales.CoreFailedHint()).TextColor(c.Theme().TextMuted)
		if snap.Run.FailureDetail != "" {
			mygoui.Text(c, snap.Run.FailureDetail).TextColor(c.Theme().Danger)
		}
		if mygoui.PrimaryButton(c, locales.CoreRetry()).Clicked() {
			s.app.Restore()
		}
	})
}

// messageBlock 渲染一段居中的标题与说明。
func (s *Shell) messageBlock(c *mygoui.Context, title, body string) {
	mygoui.Column(c).Fill().Center().Gap(8).Children(func() {
		mygoui.Text(c, title).FontSize(16).Bold()
		if body == "" {
			return
		}
		mygoui.Text(c, body).TextColor(c.Theme().TextMuted)
	})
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

// delayColor 按延迟分级着色：良好、一般、较差、不可用。
func delayColor(c *mygoui.Context, row app.ProxyRow) mygoui.Color {
	t := c.Theme()
	switch {
	case row.Testing:
		return t.TextMuted
	case row.Delay > 0 && row.Delay <= 150:
		return t.Success
	case row.Delay > 0 && row.Delay <= 300:
		return t.Warning
	case row.Delay > 0:
		return t.Danger
	default:
		return t.TextMuted
	}
}
