package ui

import (
	mygoui "github.com/egoist/mygo/ui"

	"github.com/myclash/myclash/internal/app"
	"github.com/myclash/myclash/internal/ui/icons"
	"github.com/myclash/myclash/internal/ui/theme"
	"github.com/myclash/myclash/internal/ui/widget"
	"github.com/myclash/myclash/locales"
)

// noticeToast 在窗口右下角渲染最新一条非阻塞通知，支持关闭与查看运行时配置。
func (s *Shell) noticeToast(c *mygoui.Context, snap app.Snapshot) {
	if len(snap.Notices) == 0 {
		return
	}
	n := snap.Notices[len(snap.Notices)-1]
	p := theme.PaletteFor(c)
	accent, soft, icon := noticeTone(p, n.Kind)

	mygoui.Overlay(c, func() {
		mygoui.Row(c).
			Absolute().Right(16).Bottom(16).
			Width(380).Padding(12).Gap(10).AlignItems(mygoui.Center).
			Background(p.CardSolid).Border(1, p.CardBorder).Radius(10).
			Shadow(0, 8, 24, 0, p.Shadow).
			Children(func() {
				widget.IconTile(c, 32, 8, soft, soft, accent, icon, 16)
				noticeBody(c, p, n)
				noticeActions(c, p, n, s)
			})
	})
}

// noticeBody 绘制通知标题与正文。
func noticeBody(c *mygoui.Context, p theme.Palette, n app.Notice) {
	mygoui.Column(c).Grow(1).Gap(2).Children(func() {
		mygoui.Text(c, n.Title).
			FontSize(theme.TextBody).FontWeight(600).TextColor(p.Text).SingleLine()
		if n.Body != "" {
			mygoui.Text(c, n.Body).
				FontSize(theme.TextMicro).TextColor(p.TextMuted).Lines(0, 3)
		}
	})
}

// noticeActions 绘制通知的可选操作按钮与关闭按钮。
func noticeActions(c *mygoui.Context, p theme.Palette, n app.Notice, s *Shell) {
	mygoui.Row(c).Gap(6).AlignItems(mygoui.Center).Children(func() {
		if n.Action == "open-runtime" {
			btn := widget.SmallButton(c, p, icons.File, locales.ProfilesRuntime(), false)
			if btn.Clicked() {
				s.openRuntime()
				s.app.DismissNotice(n.ID)
			}
		}
		if widget.SmallButton(c, p, nil, locales.OverridesClose(), false).Clicked() {
			s.app.DismissNotice(n.ID)
		}
	})
}

// noticeTone 返回通知级别对应的图标与配色。
func noticeTone(p theme.Palette, kind string) (fg, bg mygoui.Color, svg *mygoui.SVG) {
	switch kind {
	case "success":
		return p.GreenText, p.GreenSoft, icons.Check
	case "warning":
		return p.OrangeText, p.OrangeSoft, icons.Warning
	case "error":
		return p.RedText, p.RedSoft, icons.Warning
	default:
		return p.AccentInk, p.AccentSoft, icons.Info
	}
}
