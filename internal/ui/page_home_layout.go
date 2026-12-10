package ui

import (
	mygoui "github.com/egoist/mygo/ui"
	ggroute "github.com/kevintao/goglass/components/route"

	"github.com/myclash/myclash/internal/app"
	"github.com/myclash/myclash/internal/ui/theme"
)

// 连接态首页仪表盘的固定布局尺寸。
const (
	homeDashboardTopHeight        float32 = 162
	homeDashboardTopCompactHeight float32 = 124
	homeDashboardRouteHeight      float32 = 96
	homeDashboardRouteCompactH    float32 = 88
	homeDashboardInfoHeight       float32 = 154
	homeDashboardChartHeight      float32 = 124
	homeDashboardChartCompactH    float32 = 104
	homeDashboardTopPad           float32 = 10
	homeDashboardBottomPad        float32 = 8
	homeDashboardGap              float32 = 10
	homeDashboardCompactGap       float32 = 6
	homeDashboardCompactThreshold float32 = 680
	homeStatusHeight              float32 = 40
	homeNarrowWidth               float32 = 820
)

// homePage 在代理接管时使用固定仪表盘，待机时展示快捷控制与订阅信息。
func (s *Shell) homePage(c *mygoui.Context, snap app.Snapshot, p theme.Palette, spread float32) {
	if isProxyTakeoverConfirmed(snap) && snap.Home.Profile.HasProfile {
		s.homeDashboard(c, snap, p, spread)
		return
	}
	s.homeStandby(c, snap, p, spread)
}

// homeDashboard 将上下两组组件放在同一可视区域，底部组件随窗口底边对齐。
func (s *Shell) homeDashboard(c *mygoui.Context, snap app.Snapshot, p theme.Palette, spread float32) {
	width, height := c.Size()
	contentWidth := width - 2*theme.PagePaddingX
	proxyWidth := min(430, max(370, contentWidth*0.43))
	trafficOpacity := lerp32(0.75, 1, s.homeConnectProgress)

	compact := height < homeDashboardCompactThreshold
	topH := homeDashboardTopHeight
	routeH := homeDashboardRouteHeight
	siteRows := 2
	chartH := homeDashboardChartHeight
	gap := homeDashboardGap
	if compact {
		topH = homeDashboardTopCompactHeight
		routeH = homeDashboardRouteCompactH
		siteRows = 1
		chartH = homeDashboardChartCompactH
		gap = homeDashboardCompactGap
	}
	siteColumns := homeNetDiagSitesPerRow
	if (contentWidth-2*gap)/3 < homeNetDiagFourColumnMinW {
		siteColumns = 3
	}
	infoH := homeDashboardInfoHeight
	if siteRows == 2 && len(snap.NetDiag.Sites) > siteColumns {
		infoH += homeNetDiagSiteRowHeight + homeNetDiagSiteRowGap
	}

	mygoui.Box(c).Fill().Children(func() {
		mygoui.Column(c).Fill().
			Padding(homeDashboardTopPad, theme.PagePaddingX, homeDashboardBottomPad, theme.PagePaddingX).
			Children(func() {
				mygoui.Row(c).Height(topH).Shrink(0).Gap(gap).AlignItems(mygoui.Start).Children(func() {
					s.homeProxyControlCard(c, snap, p).Width(proxyWidth).Translate(-spread, 0)
					mygoui.Spacer(c)
					s.homeSpeedometerCard(c, snap, p).Width(316).FillHeight().Opacity(trafficOpacity).Translate(spread, 0)
				})
				mygoui.Spacer(c)
				s.homeRouteCard(c, snap, p, ggroute.Horizontal).Height(routeH).Shrink(0)
				mygoui.Box(c).Height(gap).Shrink(0)
				s.homeDashboardDetails(c, snap, p, infoH, gap, spread, siteColumns, siteRows)
				mygoui.Box(c).Height(gap).Shrink(0)
				s.homeVolumeCard(c, snap, p).Height(chartH).Opacity(trafficOpacity)
			})
		if s.tunGuideOpen || snap.Run.Phase == app.PhaseFailed {
			s.homeDashboardNotice(c, snap, p)
		}
	})
}

// homeDashboardDetails 绘制等高、等宽的系统信息、订阅与网络诊断。
func (s *Shell) homeDashboardDetails(
	c *mygoui.Context, snap app.Snapshot, p theme.Palette, height, gap, spread float32, siteColumns, siteRows int,
) {
	mygoui.Row(c).Height(height).Shrink(0).Gap(gap).Children(func() {
		s.homeSystemInfoCard(c, snap, p).Grow(1).Basis(0).FillHeight().Translate(-spread, 0)
		s.homeSubscriptionCard(c, snap, p).Grow(1).Basis(0).FillHeight()
		s.homeNetDiagCard(c, snap, p, siteColumns, siteRows).Grow(1).Basis(0).FillHeight().Translate(spread, 0)
	})
}

// homeDashboardNotice 把临时引导和内核异常留在顶部区域，避免挤动底部图表。
func (s *Shell) homeDashboardNotice(c *mygoui.Context, snap app.Snapshot, p theme.Palette) {
	mygoui.Box(c).Absolute().Top(0).Left(0).Right(0).Height(homeDashboardTopHeight).
		Clip().ZIndex(1).Children(func() {
		if s.tunGuideOpen {
			s.tunGuide(c, p)
			return
		}
		mygoui.Column(c).Padding(homeDashboardTopPad, theme.PagePaddingX).Children(func() {
			s.coreBanner(c, snap, p)
		})
	})
}

// homeStandby 将待机卡片分布在地球两侧，窄窗口里顺序展示。
func (s *Shell) homeStandby(c *mygoui.Context, snap app.Snapshot, p theme.Palette, spread float32) {
	width, _ := c.Size()
	scroll := mygoui.Scroll(c).Fill().Padding(theme.PagePaddingY, theme.PagePaddingX).Gap(theme.SpaceM)
	scroll.Children(func() {
		if snap.Run.Phase == app.PhaseFailed {
			s.coreBanner(c, snap, p)
		}
		if !snap.Home.Profile.HasProfile {
			s.homeEmpty(c, snap, p)
			return
		}
		if width < homeNarrowWidth {
			s.homeProxyControlCard(c, snap, p)
			s.homeRouteCard(c, snap, p, ggroute.Auto)
			s.homeSystemInfoCard(c, snap, p)
			s.homeSubscriptionCard(c, snap, p)
			s.homeNetDiagCard(c, snap, p, homeNetDiagSitesPerRow, 0)
			return
		}
		mygoui.Row(c).AlignItems(mygoui.Start).Children(func() {
			mygoui.Column(c).Width(min(374, max(354, width*0.33))).Gap(theme.SpaceM).Translate(-spread, 0).Children(func() {
				s.homeProxyControlCard(c, snap, p)
				s.homeRouteCard(c, snap, p, ggroute.Auto)
				s.homeSystemInfoCard(c, snap, p)
			})
			mygoui.Spacer(c)
			mygoui.Column(c).Width(min(352, max(280, width*0.31))).Gap(theme.SpaceM).Translate(spread, 0).Children(func() {
				s.homeSubscriptionCard(c, snap, p)
				s.homeNetDiagCard(c, snap, p, homeNetDiagSitesPerRow, 0)
			})
		})
	})
}
