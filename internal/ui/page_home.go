package ui

import (
	"strconv"

	mygoui "github.com/egoist/mygo/ui"

	"github.com/myclash/myclash/internal/app"
	"github.com/myclash/myclash/internal/ui/icons"
	"github.com/myclash/myclash/internal/ui/theme"
	"github.com/myclash/myclash/internal/ui/widget"
	"github.com/myclash/myclash/locales"
)

// homePage 在没有配置时给出导入引导，
// 有配置时展示状态、流量与当前配置。
func (s *Shell) homePage(c *mygoui.Context, snap app.Snapshot, p theme.Palette) {
	var right func()
	if snap.Run.MixedPort > 0 {
		right = func() {
			widget.Pill(c, p, locales.PortLabel(snap.Run.MixedPort), p.TextMuted, p.Fill, mygoui.Transparent)
		}
	}

	s.pageShell(c, p, locales.NavHome(), nil, right, func() {
		mygoui.Scroll(c).Grow(1).Padding(18, 22, 36).Gap(16).Children(func() {
			s.homeHero(c, snap, p)
			if snap.Run.Phase == app.PhaseFailed {
				s.coreBanner(c, snap, p)
			}
			if !snap.Home.Profile.HasProfile {
				s.homeEmpty(c, snap, p)
				return
			}
			s.homeStats(c, snap, p)
			s.homeTraffic(c, snap, p)
			s.profileCard(c, snap, p)
		})
	})
}

// homeHero 是首页顶部的当前配置概览。
func (s *Shell) homeHero(c *mygoui.Context, snap app.Snapshot, p theme.Palette) {
	hero := mygoui.Row(c).
		Padding(18, 20).
		Gap(18).
		Radius(18).
		AlignItems(mygoui.Center).
		Border(1, p.CardBorder).
		Shadow(0, 8, 28, 0, p.Shadow)
	hero.Draw(func(pt *mygoui.Painter, r mygoui.Rect) {
		paintHero(pt, r, p)
	})
	hero.Children(func() {
		widget.IconTile(c, 52, 15, p.Accent, p.Purple, p.AccentText, icons.Bolt, 26)
		s.heroBody(c, snap, p)
		widget.Ring(c, p, 76, heroFraction(snap), heroDelay(snap),
			locales.HeroDelayUnit(), heroDelayColor(snap, p))
	})
}

// paintHero 绘制 Hero 的渐变与右上角高光。
func paintHero(pt *mygoui.Painter, r mygoui.Rect, p theme.Palette) {
	pt.FillGradient(r, mygoui.LinearGradient{
		Angle: 135,
		Stops: []mygoui.GradientStop{
			{Color: p.HeroFrom, At: 0},
			{Color: p.HeroMid, At: 0.55},
			{Color: p.HeroTo, At: 1},
		},
		Oklab: true,
	}, 18)
	pt.FillRadialGradient(r, mygoui.RadialGradient{
		Center: mygoui.Point{X: 0.96, Y: -0.05},
		Radius: 360,
		Stops: []mygoui.GradientStop{
			{Color: p.CardHighlight.Alpha(0.30), At: 0},
			{Color: mygoui.Transparent, At: 1},
		},
	}, 18)
}

// heroBody 绘制 Hero 的标题、状态与标签。
func (s *Shell) heroBody(c *mygoui.Context, snap app.Snapshot, p theme.Palette) {
	mygoui.Column(c).Grow(1).Gap(3).Children(func() {
		mygoui.Text(c, locales.HeroEyebrow()).
			FontSize(10.5).
			FontWeight(600).
			LetterSpacing(0.8).
			TextColor(p.TextMuted).
			SingleLine()
		title := locales.HeroNoProfile()
		if snap.Home.Profile.HasProfile {
			title = snap.Home.Profile.Name
		}
		mygoui.Text(c, title).
			FontSize(19).
			FontWeight(600).
			LetterSpacing(-0.2).
			TextColor(p.Text).
			SingleLine()
		heroPills(c, snap, p)
	})
}

// heroPills 绘制 Hero 底部的运行状态、模式与节点数。
func heroPills(c *mygoui.Context, snap app.Snapshot, p theme.Palette) {
	mygoui.Row(c).Gap(6).Wrap().Children(func() {
		text, fg, bg, dot := runStatus(snap, p)
		widget.Pill(c, p, text, fg, bg, dot)
		if snap.Run.Phase != app.PhaseReady {
			return
		}
		widget.Pill(c, p, modeLabel(snap.Run.Mode), p.Accent, p.AccentSoft,
			mygoui.Transparent)
		if snap.Proxies.Total > 0 {
			widget.Pill(c, p, locales.HeroNodeCount(snap.Proxies.Total),
				p.TextMuted, p.Fill, mygoui.Transparent)
		}
	})
}

// homeStats 是代理模式、混合端口与节点数量三张概览卡。
func (s *Shell) homeStats(c *mygoui.Context, snap app.Snapshot, p theme.Palette) {
	port := "—"
	if snap.Run.MixedPort > 0 {
		port = strconv.Itoa(snap.Run.MixedPort)
	}
	mygoui.Grid(c).Columns(3).Gap(12).Children(func() {
		statCard(c, p, icons.Sliders, locales.TrayMode(), modeLabel(snap.Run.Mode), "")
		statCard(c, p, icons.Link, locales.HomeMixedPort(), port, "")
		statCard(c, p, icons.Shield, locales.HomeNodes(), strconv.Itoa(snap.Proxies.Total),
			locales.HomeNodesOnline(snap.Proxies.Online))
	})
}

// statCard 绘制一张概览卡。
func statCard(c *mygoui.Context, p theme.Palette, icon *mygoui.SVG, label, value, detail string) {
	widget.Card(c, p).Padding(14).Gap(9).Children(func() {
		mygoui.Row(c).Gap(8).AlignItems(mygoui.Center).Children(func() {
			mygoui.Box(c).Size(26, 26).Radius(8).Center().Background(p.AccentSoft).Children(func() {
				mygoui.Icon(c, icon).FontSize(14).TextColor(p.Accent)
			})
			mygoui.Text(c, label).FontSize(11.5).FontWeight(500).TextColor(p.TextMuted).SingleLine()
		})
		mygoui.Row(c).Gap(6).AlignItems(mygoui.Baseline).Children(func() {
			mygoui.Text(c, value).FontSize(19).FontWeight(600).TextColor(p.Text).SingleLine()
			if detail != "" {
				mygoui.Text(c, detail).FontSize(11).TextColor(p.TextMuted).SingleLine()
			}
		})
	})
}

// homeTraffic 是首页的实时流量卡。
func (s *Shell) homeTraffic(c *mygoui.Context, snap app.Snapshot, p theme.Palette) {
	tv := snap.Traffic
	downValue, downUnit := tv.DownValue, tv.DownUnit
	upValue, upUnit := tv.UpValue, tv.UpUnit
	if !tv.Ready {
		downValue, downUnit = "—", ""
		upValue, upUnit = "—", ""
	}
	card := widget.Card(c, p).Gap(8)
	card.Children(func() {
		mygoui.Row(c).Gap(12).AlignItems(mygoui.Start).Children(func() {
			mygoui.Column(c).Gap(1).Children(func() {
				mygoui.Text(c, locales.TrafficTitle()).FontSize(13.5).FontWeight(600).
					TextColor(p.Text).SingleLine()
				mygoui.Text(c, locales.TrafficSubtitle()).FontSize(11).TextColor(p.TextMuted).SingleLine()
			})
			mygoui.Spacer(c)
			trafficMetric(c, p, locales.TrafficDown(), downValue, downUnit, p.ChartDown)
			trafficMetric(c, p, locales.TrafficUp(), upValue, upUnit, p.ChartUp)
		})

		widget.TrafficChart(c, p, widget.TrafficData{
			Down:       tv.DownHistory[:],
			Up:         tv.UpHistory[:],
			Count:      tv.Count,
			YMax:       tv.YMax,
			YLabels:    tv.YLabels,
			AxisLabels: trafficAxisLabels(),
		}, 124, locales.TrafficWaiting())

		mygoui.Text(c, locales.TrafficSession(tv.TotalDownText, tv.TotalUpText)).
			FontSize(11.5).
			TextColor(p.TextMuted)
	})
}

// trafficMetric 绘制下载/上传的数值与单位。
func trafficMetric(
	c *mygoui.Context, p theme.Palette, label, value, unit string, color mygoui.Color,
) {
	mygoui.Column(c).Gap(1).AlignItems(mygoui.End).Children(func() {
		mygoui.Row(c).Gap(5).AlignItems(mygoui.Center).Children(func() {
			mygoui.Box(c).Size(7, 7).Radius(4).Background(color)
			mygoui.Text(c, label).FontSize(11).FontWeight(500).TextColor(p.TextMuted).SingleLine()
		})
		mygoui.Row(c).Gap(3).AlignItems(mygoui.Baseline).Children(func() {
			mygoui.Text(c, value).FontSize(20).FontWeight(600).TextColor(p.Text).SingleLine()
			mygoui.Text(c, unit).FontSize(11).FontWeight(500).TextColor(p.TextMuted).SingleLine()
		})
	})
}

// trafficAxisLabels 返回流量图底部的时间刻度。
func trafficAxisLabels() [5]string {
	return [5]string{
		locales.TrafficSecondsAgo(60),
		locales.TrafficSecondsAgo(45),
		locales.TrafficSecondsAgo(30),
		locales.TrafficSecondsAgo(15),
		locales.TrafficNow(),
	}
}

// profileCard 展示当前配置的名称、更新时间与可用性。
func (s *Shell) profileCard(c *mygoui.Context, snap app.Snapshot, p theme.Palette) {
	prof := snap.Home.Profile
	card := widget.Card(c, p).Padding(15)
	card.Children(func() {
		mygoui.Row(c).Gap(12).AlignItems(mygoui.Center).Children(func() {
			widget.IconTile(c, 38, 11, p.Accent, p.Blue, p.AccentText, icons.Profiles, 19)
			mygoui.Column(c).Grow(1).Gap(1).Children(func() {
				mygoui.Text(c, locales.HomeProfileTitle()).
					FontSize(10.5).
					FontWeight(600).
					LetterSpacing(0.5).
					TextColor(p.TextMuted).
					SingleLine()
				mygoui.Text(c, prof.Name).FontSize(15).FontWeight(600).TextColor(p.Text).SingleLine()
				meta := locales.HomeProfileNeverUpdated()
				if prof.UpdatedAt != "" {
					meta = locales.HomeProfileUpdatedAt(prof.UpdatedAt)
				}
				mygoui.Text(c, meta).FontSize(11.5).TextColor(p.TextMuted).SingleLine()
			})

			if !prof.Usable {
				widget.Pill(c, p, locales.HomeProfileUnusable(prof.Reason), p.RedText, p.RedSoft, p.Red)
			} else {
				widget.Pill(c, p, locales.HomeProfileUsable(), p.GreenText, p.GreenSoft, p.Green)
			}
			if widget.SmallButton(c, p, icons.Plus, locales.HomeImportUrl(), false).Clicked() {
				s.importDlg.Open = true
			}
		})
	})
}

// homeEmpty 是无配置时的导入引导。
func (s *Shell) homeEmpty(c *mygoui.Context, snap app.Snapshot, p theme.Palette) {
	mygoui.Column(c).AlignItems(mygoui.Center).Padding(8, 0).Children(func() {
		widget.EmptyState(c, p, icons.Sparkle, locales.HomeEmptyTitle(),
			locales.HomeEmptyBody(), 600, func() {
				if widget.SmallButton(c, p, icons.Link, locales.HomeImportUrl(), true).Clicked() {
					s.importDlg.Open = true
				}
				if widget.SmallButton(c, p, icons.File, locales.HomeImportFile(), false).Clicked() {
					s.pickAndImport()
				}
			})
	})
	if msg := statusText(snap.Home.Import); msg != "" {
		mygoui.Text(c, msg).FontSize(12).TextColor(p.RedText).AlignSelf(mygoui.Center)
	}
}

// coreBanner 在首页顶部提示内核失败，并给出重试入口。
func (s *Shell) coreBanner(c *mygoui.Context, snap app.Snapshot, p theme.Palette) {
	card := widget.Card(c, p).Padding(14).Background(p.RedSoft).Border(1, p.Red.Alpha(0.24))
	card.Children(func() {
		mygoui.Row(c).Gap(12).AlignItems(mygoui.Start).Children(func() {
			mygoui.Box(c).Size(30, 30).Radius(9).Center().Background(p.Red.Alpha(0.16)).Children(func() {
				mygoui.Icon(c, icons.Warning).FontSize(16).TextColor(p.RedText)
			})
			mygoui.Column(c).Grow(1).Gap(3).Children(func() {
				mygoui.Text(c, locales.CoreFailedTitle()).FontSize(13.5).FontWeight(600).TextColor(p.RedText)
				mygoui.Text(c, locales.CoreFailedHint()).FontSize(11.5).TextColor(p.TextMuted).Lines(0, 2)
				if snap.Run.FailureDetail != "" {
					mygoui.Text(c, snap.Run.FailureDetail).FontSize(11).TextColor(p.RedText).Lines(0, 2)
				}
			})
			if widget.SmallButton(c, p, icons.Refresh, locales.CoreRetry(), false).Clicked() {
				s.app.Restore()
			}
		})
	})
}

// heroDelay 返回 Hero 环形中央的延迟文本。
func heroDelay(snap app.Snapshot) string {
	if snap.Proxies.ActiveDelay > 0 {
		return strconv.Itoa(snap.Proxies.ActiveDelay)
	}
	if snap.Proxies.AverageDelay > 0 {
		return strconv.Itoa(snap.Proxies.AverageDelay)
	}
	return "—"
}

// heroFraction 把延迟换算成环形进度：越低越满。
func heroFraction(snap app.Snapshot) float32 {
	delay := snap.Proxies.ActiveDelay
	if delay <= 0 {
		delay = snap.Proxies.AverageDelay
	}
	if delay <= 0 {
		return 0
	}
	f := 1 - float32(delay)/400
	return max(0.06, min(1, f))
}

// heroDelayColor 按延迟等级返回环形颜色。
func heroDelayColor(snap app.Snapshot, p theme.Palette) mygoui.Color {
	delay := snap.Proxies.ActiveDelay
	if delay <= 0 {
		delay = snap.Proxies.AverageDelay
	}
	switch {
	case delay <= 0:
		return p.TextFaint
	case delay <= 150:
		return p.Green
	case delay <= 300:
		return p.Orange
	default:
		return p.Red
	}
}

// modeLabel 把模式名映射为当前语言的标签。
func modeLabel(mode string) string {
	switch mode {
	case "global":
		return locales.TrayModeGlobal()
	case "direct":
		return locales.TrayModeDirect()
	default:
		return locales.TrayModeRule()
	}
}
