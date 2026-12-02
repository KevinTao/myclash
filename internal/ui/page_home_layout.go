package ui

import (
	mygoui "github.com/egoist/mygo/ui"

	"github.com/myclash/myclash/internal/app"
	"github.com/myclash/myclash/internal/ui/theme"
)

// 连接态首页仪表盘的固定布局尺寸。
const (
	homeDashboardTopHeight   float32 = 162
	homeDashboardInfoHeight  float32 = 150
	homeDashboardChartHeight float32 = 124
	homeDashboardTopPad      float32 = 10
	homeDashboardBottomPad   float32 = 8
	homeDashboardGap         float32 = 10
	homeStatusHeight         float32 = 40
	homeNarrowWidth          float32 = 820
)

// homePage 在代理接管时使用固定仪表盘，待机时展示快捷控制与订阅信息。
func (s *Shell) homePage(c *mygoui.Context, snap app.Snapshot, p theme.Palette) {
	if isProxyConnected(snap) && snap.Home.Profile.HasProfile {
		s.homeDashboard(c, snap, p)
		return
	}
	s.homeStandby(c, snap, p)
}

// homeDashboard 将上下两组组件放在同一可视区域，底部组件随窗口底边对齐。
func (s *Shell) homeDashboard(c *mygoui.Context, snap app.Snapshot, p theme.Palette) {
	width, _ := c.Size()
	contentWidth := width - 2*theme.PagePaddingX
	proxyWidth := min(430, max(370, contentWidth*0.43))
	trafficOpacity := lerp32(0.75, 1, s.homeConnectProgress)

	mygoui.Box(c).Fill().Children(func() {
		mygoui.Column(c).Fill().
			Padding(homeDashboardTopPad, theme.PagePaddingX, homeDashboardBottomPad, theme.PagePaddingX).
			Children(func() {
				mygoui.Row(c).Height(homeDashboardTopHeight).Shrink(0).Gap(homeDashboardGap).Children(func() {
					s.homeProxyControlCard(c, snap, p).Width(proxyWidth).FillHeight()
					mygoui.Spacer(c)
					s.homeSpeedometerCard(c, snap, p).Width(316).FillHeight().Opacity(trafficOpacity)
				})
				mygoui.Spacer(c)
				s.homeDashboardDetails(c, snap, p)
				mygoui.Box(c).Height(homeDashboardGap).Shrink(0)
				s.homeVolumeCard(c, snap, p).Height(homeDashboardChartHeight).Opacity(trafficOpacity)
			})
		if s.tunGuideOpen || snap.Run.Phase == app.PhaseFailed {
			s.homeDashboardNotice(c, snap, p)
		}
	})
}

// homeDashboardDetails 绘制等高、等宽的系统信息、订阅与网络诊断。
func (s *Shell) homeDashboardDetails(c *mygoui.Context, snap app.Snapshot, p theme.Palette) {
	mygoui.Row(c).Height(homeDashboardInfoHeight).Shrink(0).Gap(homeDashboardGap).Children(func() {
		s.homeSystemInfoCard(c, snap, p).Grow(1).Basis(0).FillHeight()
		s.homeSubscriptionCard(c, snap, p).Grow(1).Basis(0).FillHeight()
		s.homeNetDiagCard(c, snap, p).Grow(1).Basis(0).FillHeight()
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
func (s *Shell) homeStandby(c *mygoui.Context, snap app.Snapshot, p theme.Palette) {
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
			s.homeSystemInfoCard(c, snap, p)
			s.homeSubscriptionCard(c, snap, p)
			s.homeNetDiagCard(c, snap, p)
			return
		}
		mygoui.Row(c).AlignItems(mygoui.Start).Children(func() {
			mygoui.Column(c).Width(min(374, max(354, width*0.33))).Gap(theme.SpaceM).Children(func() {
				s.homeProxyControlCard(c, snap, p)
				s.homeSystemInfoCard(c, snap, p)
			})
			mygoui.Spacer(c)
			mygoui.Column(c).Width(min(352, max(280, width*0.31))).Gap(theme.SpaceM).Children(func() {
				s.homeSubscriptionCard(c, snap, p)
				s.homeNetDiagCard(c, snap, p)
			})
		})
	})
}
