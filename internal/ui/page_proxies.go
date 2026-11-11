package ui

import (
	mygoui "github.com/egoist/mygo/ui"

	"github.com/myclash/myclash/internal/app"
	"github.com/myclash/myclash/locales"
)

// proxiesPage 按状态给出空态，或用虚拟化列表渲染策略组与节点。
func (s *Shell) proxiesPage(c *mygoui.Context, snap app.Snapshot) {
	if len(snap.Proxies.Rows) == 0 {
		empty := emptyProxiesHint(snap)
		mygoui.Column(c).Fill().Center().Gap(8).Children(func() {
			mygoui.Text(c, empty.title()).FontSize(16).Bold()
			mygoui.Text(c, empty.body()).TextColor(c.Theme().TextMuted)
		})
		return
	}

	rows := snap.Proxies.Rows
	mygoui.List(c, &s.proxyList, len(rows), func(i int) {
		row := rows[i]
		if row.Kind == app.RowGroup {
			mygoui.Row(c).Padding(8).Children(func() {
				mygoui.Text(c, rows[i].Name).Bold()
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
				mygoui.Text(c, delayText(row)).TextColor(c.Theme().TextMuted)
			})
	})
}

// delayText 把节点的延迟与可用性写成一行文字。
func delayText(row app.ProxyRow) string {
	switch {
	case row.Delay > 0:
		return locales.ProxiesDelay(row.Delay)
	case row.Available:
		return locales.ProxiesUntested()
	default:
		return locales.ProxiesUnavailable()
	}
}

// proxiesHint 是一段空态文案。
type proxiesHint struct {
	title func() string
	body  func() string
}

// emptyProxiesHint 按当前状态选择空态文案：
// 没有配置时提示导入，已导入但没节点时说明内核尚未接入。
func emptyProxiesHint(snap app.Snapshot) proxiesHint {
	if snap.Home.Profile.HasProfile {
		return proxiesHint{title: locales.ProxiesPendingTitle, body: locales.ProxiesPendingBody}
	}
	return proxiesHint{title: locales.ProxiesEmptyTitle, body: locales.ProxiesEmptyBody}
}
