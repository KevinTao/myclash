package ui

import (
	"fmt"
	"slices"

	mygoui "github.com/egoist/mygo/ui"
	ggbutton "github.com/kevintao/goglass/components/button"
	ggcard "github.com/kevintao/goglass/components/card"
	ggseparator "github.com/kevintao/goglass/components/separator"
	ggsitecheck "github.com/kevintao/goglass/components/sitecheck"
	ggtheme "github.com/kevintao/goglass/theme"

	"github.com/myclash/myclash/internal/app"
	"github.com/myclash/myclash/internal/ui/icons"
	"github.com/myclash/myclash/internal/ui/theme"
	"github.com/myclash/myclash/internal/ui/widget"
)

const (
	homeNetDiagSlowMs         = 1000
	homeNetDiagSitesPerRow    = 4
	homeNetDiagFourColumnMinW = 300
	homeNetDiagSiteRowHeight  = 32
	homeNetDiagSiteRowGap     = 4
)

// homeNetDiagCard 在同一卡片中显示出口 IP、归属地和基于 goglass/sitecheck 的站点检测结果。
// visibleRows 为 0 时由外层首页滚动容纳全部站点。
func (s *Shell) homeNetDiagCard(c *mygoui.Context, snap app.Snapshot, p theme.Palette, columns, visibleRows int) ggcard.Card {
	gt := ggtheme.Resolve(c)
	diag := snap.NetDiag
	return homeCard(c, p, p.Green, ggcard.Small(true), ggcard.Content(func() {
		mygoui.Column(c).Gap(5).Children(func() {
			homeInfoHeading(c, "网络诊断", gt, func() {
				if widget.CapsuleButton(c, "", ggbutton.Outline, ggbutton.IconXS,
					buttonSkin(p), ggbutton.Leading(icons.Refresh), ggbutton.Loading(diag.Running),
					ggbutton.Name("重新检测"), ggbutton.Tooltip("重新检测"),
				).Clicked() {
					s.app.StartNetDiag()
				}
			})
			s.homeNetDiagAddress(c, diag, gt)
			ggseparator.New(c)
			homeNetDiagSites(c, diag, p, gt, columns, visibleRows)
		})
	}))
}

// homeNetDiagAddress 并排显示出口 IP 与归属地，长文本可悬停查看，IP 支持复制。
func (s *Shell) homeNetDiagAddress(c *mygoui.Context, diag app.NetDiagView, gt ggtheme.Theme) {
	mygoui.Row(c).Gap(8).AlignItems(mygoui.Center).Children(func() {
		homeInfoField(c, "公网出口 IP", diag.PublicIP, gt, func() {
			if diag.PublicIP != "" && widget.CapsuleButton(c, "", ggbutton.Ghost, ggbutton.IconXS,
				ggbutton.Leading(icons.Clipboard),
				ggbutton.Name("复制公网 IP"), ggbutton.Tooltip("复制公网 IP"),
			).Clicked() {
				logUIFailure("复制公网 IP 失败", s.app.CopyText(diag.PublicIP))
			}
		}).Grow(3)
		ggseparator.New(c, ggseparator.Vertical(true), ggseparator.Length(26))
		homeInfoField(c, "归属地", diag.Location, gt, nil).Grow(2)
	})
}

// homeNetDiagSites 绘制站点标题、最近检测时间与 goglass/sitecheck 站点检测网格。
func homeNetDiagSites(c *mygoui.Context, diag app.NetDiagView, p theme.Palette, gt ggtheme.Theme, columns, visibleRows int) {
	checked := "未检测"
	switch {
	case diag.Running:
		checked = "检测中…"
	case diag.CheckedAt != "":
		checked = diag.CheckedAt + " 检测"
	}
	mygoui.Column(c).Gap(4).Children(func() {
		mygoui.Row(c).AlignItems(mygoui.Center).Justify(mygoui.SpaceBetween).Gap(8).Children(func() {
			homeInfoCaption(c, "站点连通性", gt)
			homeInfoCaption(c, checked, gt).Key("checked-at").Role(mygoui.RoleStatus)
		})
		if len(diag.Sites) == 0 {
			return
		}
		face := siteCheckSkin(p)
		rows := func() {
			for chunk := range slices.Chunk(diag.Sites, columns) {
				mygoui.Row(c).Height(homeNetDiagSiteRowHeight).Shrink(0).
					AlignItems(mygoui.Stretch).Gap(homeNetDiagSiteRowGap).Children(func() {
					for _, site := range chunk {
						homeNetDiagSiteTile(c, site, face, p, gt)
					}
				})
			}
		}
		if visibleRows > 0 && len(diag.Sites) > visibleRows*columns {
			height := float32(visibleRows*homeNetDiagSiteRowHeight + (visibleRows-1)*homeNetDiagSiteRowGap)
			mygoui.Scroll(c).Key("netdiag-sites").Height(height).Shrink(0).
				KeepScrollbars(true).Padding(0, 8, 0, 0).Gap(homeNetDiagSiteRowGap).Children(rows)
			return
		}
		mygoui.Column(c).Gap(homeNetDiagSiteRowGap).Children(rows)
	})
}

// homeNetDiagSiteTile 使用 goglass/sitecheck 的液态玻璃表面与状态圆点显示单个站点检测结果。
func homeNetDiagSiteTile(
	c *mygoui.Context, site app.NetDiagSite, face ggsitecheck.Option, p theme.Palette, gt ggtheme.Theme,
) {
	status, value, hint, tone := netDiagSitePresentation(site, p, gt)
	homeInfoTile(c, hint, status, face).Children(func() {
		homeInfoTileText(c, site.Name, 600, gt.Foreground)
		mygoui.Row(c).Shrink(1).MinWidth(0).Gap(3).AlignItems(mygoui.Center).Children(func() {
			ggsitecheck.Dot(c, status)
			homeInfoTileText(c, value, 500, tone)
		})
	})
}

// netDiagSitePresentation 将站点检测视图映射为 goglass/sitecheck 状态与中文文案。
func netDiagSitePresentation(
	site app.NetDiagSite, p theme.Palette, gt ggtheme.Theme,
) (status ggsitecheck.Status, value, hint string, tone mygoui.Color) {
	status = homeInfoNeutralStatus
	state := "未检测"
	tone = gt.MutedText
	switch site.Status {
	case app.NetDiagReachable:
		if site.DelayMs >= homeNetDiagSlowMs {
			status = ggsitecheck.Slow
			state = "较慢"
			tone = p.OrangeText
		} else {
			status = ggsitecheck.Normal
			state = "可达"
			tone = p.GreenText
		}
	case app.NetDiagTimeout:
		status = ggsitecheck.Timeout
		state = "超时"
		tone = p.OrangeText
	case app.NetDiagChecking:
		state = "检测中"
		tone = p.ChartDown
	}
	value = state
	hint = site.Name + " · " + state
	if site.Status == app.NetDiagReachable && site.DelayMs > 0 {
		value = fmt.Sprintf("%d ms", site.DelayMs)
		hint += " · " + value
	}
	return status, value, hint, tone
}
