package ui

import (
	mygoui "github.com/egoist/mygo/ui"

	"github.com/myclash/myclash/internal/app"
	"github.com/myclash/myclash/internal/ui/icons"
	"github.com/myclash/myclash/internal/ui/theme"
	"github.com/myclash/myclash/internal/ui/widget"
	"github.com/myclash/myclash/locales"
)

// 说明：代理页的空态、内核失败、导入引导与状态文案。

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

// openAppLogs 把日志来源切到应用日志并跳转日志页。
func (s *Shell) openAppLogs() {
	s.app.SetLogsSource(app.LogSourceApp)
	s.Navigate("/logs")
}

// coreFailure 显示内核失败原因与两个入口：重启内核、查看应用日志。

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

// messageBlock 渲染一段居中的空态卡片；actions 为 nil 时不显示按钮。
func (s *Shell) messageBlock(
	c *mygoui.Context, p theme.Palette, icon *mygoui.SVG,
	title, body string, actions func(),
) {
	widget.EmptyState(c, p, icon, title, body, 560, actions)
}

// importActions 返回空态里的两个导入入口。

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

// b2i 在条件为真时返回 a，否则返回 b。
func b2i(cond bool, a, b int) int {
	if cond {
		return a
	}
	return b
}

// statusText 把导入状态映射为当前语言的提示；无提示时返回空串。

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
