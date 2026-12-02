package ui

import (
	"fmt"

	mygoui "github.com/egoist/mygo/ui"
	ggbutton "github.com/kevintao/goglass/components/button"
	ggcard "github.com/kevintao/goglass/components/card"
	ggtheme "github.com/kevintao/goglass/theme"

	"github.com/myclash/myclash/internal/app"
	"github.com/myclash/myclash/internal/ui/icons"
	"github.com/myclash/myclash/internal/ui/theme"
)

// homeNetDiagCard 在同一卡片中显示出口 IP、归属地和一排站点检测结果。
func (s *Shell) homeNetDiagCard(c *mygoui.Context, snap app.Snapshot, p theme.Palette) ggcard.Card {
	gt := ggtheme.Resolve(c)
	diag := snap.NetDiag
	return homeCard(c, p, p.Green, ggcard.Small(true), ggcard.Content(func() {
		mygoui.Column(c).Gap(6).Children(func() {
			homeInfoHeading(c, "网络诊断", gt, func() {
				if ggbutton.New(c, "重新检测", ggbutton.Outline, ggbutton.XS,
					buttonSkin(p), ggbutton.Leading(icons.Refresh), ggbutton.Loading(diag.Running),
				).Clicked() {
					s.app.StartNetDiag()
				}
			})
			s.homeNetDiagAddress(c, diag, gt)
			homeNetDiagSites(c, diag, p, gt)
		})
	}))
}

// homeNetDiagAddress 并排显示出口 IP 与归属地，长文本可悬停查看，IP 支持复制。
func (s *Shell) homeNetDiagAddress(c *mygoui.Context, diag app.NetDiagView, gt ggtheme.Theme) {
	mygoui.Row(c).Gap(8).AlignItems(mygoui.Start).Children(func() {
		mygoui.Column(c).Grow(3).Basis(0).Shrink(1).MinWidth(0).Children(func() {
			homeNetDiagCaption(c, "公网出口 IP", gt)
			mygoui.Row(c).Height(24).Gap(2).AlignItems(mygoui.Center).Children(func() {
				homeNetDiagValue(c, diag.PublicIP, gt).Grow(1)
				if diag.PublicIP != "" && ggbutton.New(c, "", ggbutton.Ghost, ggbutton.IconXS,
					ggbutton.Leading(icons.Clipboard),
					ggbutton.Name("复制公网 IP"), ggbutton.Tooltip("复制公网 IP"),
				).Clicked() {
					logUIFailure("复制公网 IP 失败", s.app.CopyText(diag.PublicIP))
				}
			})
		})
		mygoui.Column(c).Grow(2).Basis(0).Shrink(1).MinWidth(0).Children(func() {
			homeNetDiagCaption(c, "归属地", gt)
			mygoui.Row(c).Height(24).AlignItems(mygoui.Center).Children(func() {
				homeNetDiagValue(c, diag.Location, gt).Grow(1)
			})
		})
	})
}

// homeNetDiagCaption 绘制网络诊断的次级标签。
func homeNetDiagCaption(c *mygoui.Context, text string, gt ggtheme.Theme) {
	mygoui.Text(c, text).FontSize(theme.TextMicro).TextColor(gt.MutedText).SingleLine()
}

// homeNetDiagValue 绘制单行 IP 或地区值。
func homeNetDiagValue(c *mygoui.Context, value string, gt ggtheme.Theme) mygoui.Element {
	if value == "" {
		value = "—"
	}
	return mygoui.Text(c, value).FontSize(theme.TextSmall).FontWeight(600).
		TextColor(gt.Foreground).SingleLine().Shrink(1).MinWidth(0).Tooltip(value)
}

// homeNetDiagSites 绘制站点标题、最近检测时间与紧凑站点卡片。
func homeNetDiagSites(c *mygoui.Context, diag app.NetDiagView, p theme.Palette, gt ggtheme.Theme) {
	checked := "未检测"
	switch {
	case diag.Running:
		checked = "检测中…"
	case diag.CheckedAt != "":
		checked = diag.CheckedAt + " 检测"
	}
	mygoui.Row(c).AlignItems(mygoui.Center).Children(func() {
		homeNetDiagCaption(c, "站点连通性", gt)
		mygoui.Spacer(c)
		homeNetDiagCaption(c, checked, gt)
	})
	if len(diag.Sites) > 0 {
		mygoui.Row(c).Gap(4).Children(func() {
			for _, site := range diag.Sites {
				homeNetDiagSiteTile(c, site, p, gt)
			}
		})
	}
}

// homeNetDiagSiteTile 以站点名、语义图标和时延显示单个检测结果。
func homeNetDiagSiteTile(
	c *mygoui.Context, site app.NetDiagSite, p theme.Palette, gt ggtheme.Theme,
) {
	state, tone, svg := "未检测", gt.MutedText, icons.Info
	switch site.Status {
	case app.NetDiagReachable:
		state, tone, svg = "可达", p.GreenText, icons.Check
	case app.NetDiagTimeout:
		state, tone, svg = "超时", p.OrangeText, icons.Warning
	case app.NetDiagChecking:
		state, tone = "检测中", p.ChartDown
	}
	value := state
	hint := site.Name + " · " + state
	if site.Status == app.NetDiagReachable && site.DelayMs > 0 {
		value = fmt.Sprintf("%d ms", site.DelayMs)
		hint += " · " + value
		if width, _ := c.Size(); width < homeNarrowWidth {
			svg = nil
		}
	}

	mygoui.Column(c).Grow(1).Basis(0).Shrink(1).MinWidth(0).Padding(3, 2).Gap(1).
		Radius(6).Background(tone.Alpha(0.10)).Border(gt.Hairline, tone.Alpha(0.23)).
		AlignItems(mygoui.Center).Tooltip(hint).Label(hint).Children(func() {
		mygoui.Text(c, site.Name).FontSize(10.5).FontWeight(500).
			TextColor(gt.Foreground).SingleLine()
		mygoui.Row(c).Gap(1).AlignItems(mygoui.Center).Children(func() {
			if svg != nil {
				mygoui.Icon(c, svg).Size(8, 8).TextColor(tone)
			}
			mygoui.Text(c, value).FontSize(10.5).FontWeight(500).
				TextColor(tone).SingleLine()
		})
	})
}
