package ui

import (
	mygoui "github.com/egoist/mygo/ui"

	"github.com/myclash/myclash/internal/app"
	"github.com/myclash/myclash/internal/ui/dialog"
	"github.com/myclash/myclash/internal/ui/icons"
	"github.com/myclash/myclash/internal/ui/theme"
	"github.com/myclash/myclash/internal/ui/widget"
	"github.com/myclash/myclash/locales"
)

// obsNotReadyEmpty 统一渲染连接、规则与内核日志页面的 4 种未就绪空态及可执行动作。
func (s *Shell) obsNotReadyEmpty(
	c *mygoui.Context, snap app.Snapshot, p theme.Palette,
	pageIcon *mygoui.SVG, onViewLogs func(),
) {
	mygoui.Column(c).Fill().Center().Padding(theme.SpaceXL).Translate(s.pageMotion.list(c), 0).Children(func() {
		switch {
		case !snap.Home.Profile.HasProfile:
			widget.EmptyState(c, p, pageIcon,
				locales.ObsEmptyNoProfileTitle(),
				locales.ObsEmptyNoProfileBody(),
				480, func() {
					if widget.SmallButton(c, p, icons.Link, locales.ObsEmptyNoProfileAction(), true).Clicked() {
						s.importDlg.Open = true
					}
				})
		case snap.Run.Phase == app.PhaseStarting:
			widget.EmptyState(c, p, icons.Refresh,
				locales.ObsEmptyStartingTitle(),
				locales.ObsEmptyStartingBody(),
				480, nil)
		case snap.Run.Phase == app.PhaseFailed:
			body := snap.Run.FailureDetail
			if body == "" {
				body = locales.ObsEmptyStoppedBody()
			}
			widget.EmptyState(c, p, icons.Warning,
				locales.ObsEmptyFailedTitle(),
				body,
				480, func() {
					s.obsFailedActions(c, p, onViewLogs)
				})
		default:
			widget.EmptyState(c, p, icons.Power,
				locales.ObsEmptyStoppedTitle(),
				locales.ObsEmptyStoppedBody(),
				480, func() {
					if widget.SmallButton(c, p, icons.Refresh, locales.ObsEmptyFailedRestart(), true).Clicked() {
						s.app.RestartKernel()
					}
				})
		}
	})
}

// obsFailedActions 渲染内核启动失败后的重启内核与查看应用日志双操作按钮。
func (s *Shell) obsFailedActions(c *mygoui.Context, p theme.Palette, onViewLogs func()) {
	if widget.SmallButton(c, p, icons.Refresh, locales.ObsEmptyFailedRestart(), true).Clicked() {
		s.app.RestartKernel()
	}
	if onViewLogs != nil {
		if widget.SmallButton(c, p, icons.Logs, locales.ObsEmptyFailedLogs(), false).Clicked() {
			onViewLogs()
		}
	}
}

// obsOverlay 绘制运行态观测页面关联的独立浮层（连接列管理、规则管理与规则增删改弹窗）。
func (s *Shell) obsOverlay(c *mygoui.Context, snap app.Snapshot) {
	dialog.ConnColumnsDialog(c, &s.connColsDlg, s.connColumnsActions())
	dialog.RulesManagerDialog(c, &s.rulesManagerDlg, s.rulesManagerActions())
	if s.ruleEditorDlg.Open {
		s.ruleEditorDlg.FollowProxy = app.FollowProxyView{}
		if snap.Run.Phase == app.PhaseReady {
			s.ruleEditorDlg.FollowProxy = snap.FollowProxy
		}
	}
	dialog.RuleEditorDialog(c, &s.ruleEditorDlg, s.ruleEditorActions())
	dialog.RuleDeleteDialog(c, &s.ruleDeleteDlg, s.ruleDeleteActions())
}

// obsOrPlaceholderPage 按路由渲染连接、规则、日志观测页，未知或未完成路由回落占位页。
func (s *Shell) obsOrPlaceholderPage(
	c *mygoui.Context, p theme.Palette, snap app.Snapshot, r Route,
) {
	switch r.Path {
	case "/connections":
		s.connectionsPage(c, snap, p)
	case "/rules":
		s.rulesPage(c, snap, p)
	case "/logs":
		s.logsPage(c, snap, p)
	default:
		s.placeholderPage(c, p, r)
	}
}
