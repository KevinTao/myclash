package ui

import (
	mygoui "github.com/egoist/mygo/ui"

	"github.com/myclash/myclash/internal/app"
	"github.com/myclash/myclash/locales"
)

// proxiesPage 按状态给出空态、失败态，或用虚拟化列表渲染策略组与节点。
func (s *Shell) proxiesPage(c *mygoui.Context, snap app.Snapshot) {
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

// proxiesEmpty 在没有可渲染行时区分四种状态：无配置、内核启动中、内核失败、
// 有配置但内核未运行。失败时把原因显示出来，避免「什么也没有」。
func (s *Shell) proxiesEmpty(c *mygoui.Context, snap app.Snapshot) {
	switch {
	case snap.Run.Phase == app.PhaseStarting:
		s.messageBlock(c, locales.CoreStarting(), "", false)
	case snap.Run.Phase == app.PhaseFailed:
		s.coreFailure(c, snap)
	case !snap.Home.Profile.HasProfile:
		s.messageBlock(c, locales.ProxiesEmptyTitle(), locales.ProxiesEmptyBody(), false)
	default:
		s.messageBlock(c, locales.ProxiesPendingTitle(), locales.ProxiesPendingBody(), false)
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
func (s *Shell) messageBlock(c *mygoui.Context, title, body string, danger bool) {
	mygoui.Column(c).Fill().Center().Gap(8).Children(func() {
		mygoui.Text(c, title).FontSize(16).Bold()
		if body == "" {
			return
		}
		t := c.Theme().TextMuted
		if danger {
			t = c.Theme().Danger
		}
		mygoui.Text(c, body).TextColor(t)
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
