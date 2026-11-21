package ui

import (
	"time"

	mygoui "github.com/egoist/mygo/ui"

	"github.com/myclash/myclash/internal/app"
	"github.com/myclash/myclash/internal/ui/dialog"
	"github.com/myclash/myclash/internal/ui/icons"
	"github.com/myclash/myclash/internal/ui/theme"
	"github.com/myclash/myclash/internal/ui/widget"
	"github.com/myclash/myclash/locales"
)

// topbar 绘制应用标识、代理方式、系统代理开关与设置入口。
//
// 版式对齐设计稿：标识与标题在左，代理方式分段控件、开关与齿轮靠右。
// TUN 模式当前版本不提供（需要 root 与独立内核），保留分段位置并置为
// 不可选，避免界面与服务能力对不上。
func (s *Shell) topbar(c *mygoui.Context, snap app.Snapshot, p theme.Palette) {
	bar := c.TitleBar()
	mygoui.Row(c).
		Height(max(theme.TopbarHeight, bar.Height)).
		Padding(0, theme.SpaceL+bar.Right, 0, theme.SpaceL+bar.Left).
		Gap(theme.SpaceM).
		AlignItems(mygoui.Center).
		Background(p.Topbar).
		DragWindow().
		Children(func() {
			if s.logo != nil {
				mygoui.Image(c, s.logo).Size(26, 26).Label("MyClash")
			} else {
				widget.IconTile(c, 26, 7, p.Accent, p.Purple, p.AccentText, icons.Bolt, 14)
			}
			mygoui.Text(c, "MyClash").
				FontSize(theme.TextRow).
				FontWeight(600).
				LetterSpacing(-0.13).
				TextColor(p.Text)
			statusPill(c, snap, p)
			mygoui.Spacer(c)
			s.proxyMode(c, snap, p)
			s.powerButton(c, snap, p)
			settings := widget.IconButton(c, p, icons.Settings, locales.NavSettings(),
				s.router.Path() == "/settings")
			if settings.Clicked() {
				s.router.Push("/settings")
			}
		})
}

// proxyMode 绘制代理方式分段控件：系统代理与 TUN 互斥，选中态以实际接管为准。
//
// 服务未就绪时 TUN 仍可点击，但只展示内联引导、不改变任何设置（FR-016）。
func (s *Shell) proxyMode(c *mygoui.Context, snap app.Snapshot, p theme.Palette) {
	tun := snap.System.Tun
	starting := tun.Starting
	usable := snap.System.Service.Usable()

	track := widget.SegmentTrack(c, p)
	track.Children(func() {
		system := widget.Segment(c, p, locales.SysproxyModeSystem(), !tun.Active && !starting)
		system.Disabled(starting)
		system.Label(locales.SysproxyModeSystem())
		if system.Clicked() && !starting && tun.Active {
			s.app.DisableTun()
		}
		seg := widget.Segment(c, p, locales.SysproxyModeTun(), tun.Active)
		seg.Disabled(starting)
		seg.Label(locales.TunLabel())
		if starting {
			seg.Tooltip(locales.TunStarting())
		}
		if seg.Clicked() && !starting {
			s.toggleTun(tun.Active, usable)
		}
	})
	track.Label(locales.SysproxyModeLabel())
}

// toggleTun 处理 TUN 分段点击：服务不可用时只打开引导，不改变设置。
func (s *Shell) toggleTun(active, usable bool) {
	if !usable && !active {
		s.tunGuideOpen = true
		s.tunGuideWhy = false
		return
	}
	if active {
		s.app.DisableTun()
		return
	}
	s.app.EnableTun()
}

// tunGuide 绘制「需要提权服务」的内联引导卡片。
func (s *Shell) tunGuide(c *mygoui.Context, p theme.Palette) {
	mygoui.Row(c).
		Padding(theme.SpaceS, theme.SpaceXL).
		Gap(theme.SpaceS).
		AlignItems(mygoui.Center).
		Background(p.OrangeSoft).
		Children(func() {
			mygoui.Icon(c, icons.Lock).FontSize(14).TextColor(p.OrangeText)
			mygoui.Column(c).Grow(1).Gap(2).Children(func() {
				mygoui.Text(c, locales.TunGuideTitle()).
					FontSize(theme.TextBody).
					FontWeight(600).
					TextColor(p.OrangeText).
					SingleLine()
				body := locales.TunGuideBody()
				if s.tunGuideWhy {
					body += " " + locales.TunGuideWhyBody()
				}
				mygoui.Text(c, body).
					FontSize(theme.TextMicro).
					TextColor(p.TextMuted).
					Lines(0, 3)
			})
			if widget.SmallButton(c, p, icons.Download, locales.TunGuideInstall(), false).
				Clicked() {
				s.tunGuideOpen = false
				s.Navigate("/settings")
			}
			if widget.SmallButton(c, p, icons.Info, locales.TunGuideWhy(), false).Clicked() {
				s.tunGuideWhy = !s.tunGuideWhy
			}
			if widget.IconButton(c, p, icons.Close, locales.TunGuideClose(), false).Clicked() {
				s.tunGuideOpen = false
			}
		})
}

// saveTunSettings 把 TUN 对话框草稿交给应用；重建内核放后台，避免卡住界面。
func (s *Shell) saveTunSettings(v dialog.TunSettingsValues) error {
	view := app.TunSettingsView{
		Stack:               v.Stack,
		MTU:                 v.MTU,
		AutoRoute:           v.AutoRoute,
		StrictRoute:         v.StrictRoute,
		AutoDetectInterface: v.AutoDetectInterface,
		AutoRedirect:        v.AutoRedirect,
		DNSHijack:           v.DNSHijack,
		RouteExcludeAddress: v.RouteExclude,
	}
	go func() {
		if err := s.app.SaveTunSettings(view); err != nil {
			s.app.ReportTunSettingsFailure(err)
		}
	}()
	return nil
}

// statusPill 概括内核当前阶段；降级时追加「已降级」，与设置页同源。
func statusPill(c *mygoui.Context, snap app.Snapshot, p theme.Palette) {
	text, fg, bg, dot := runStatus(snap, p)
	if snap.System.Mode.Degraded {
		text += locales.ModeDegradedBadge()
	}
	widget.Pill(c, p, text, fg, bg, dot)
}

// powerButton 绘制顶部的系统代理开关。
func (s *Shell) powerButton(c *mygoui.Context, snap app.Snapshot, p theme.Palette) {
	st := snap.Sysproxy
	if !st.Busy {
		s.proxyOn = st.Enabled
	}
	text, fg, bg, border := powerLook(st, s.proxyOn, p)

	b := mygoui.ButtonBase(c).
		Height(theme.TabHeight).
		Padding(0, 13, 0, 11).
		Radius(15).
		Gap(7).
		AlignItems(mygoui.Center).
		Background(bg).
		Border(1, border).
		Tooltip(locales.SysproxyLabel()).
		Disabled(st.Busy).
		Transition(mygoui.ElementTransition{Duration: 180 * time.Millisecond, Colors: true})
	if b.Hovered() && !st.Busy {
		b.Background(p.FillStrong)
	}
	if s.proxyOn && !st.Busy && st.Kind == "" {
		b.Shadow(0, 0, 0, 3, p.Green.Alpha(0.10)).
			Shadow(0, 2, 10, 0, p.Green.Alpha(0.22))
	}
	b.Children(func() {
		if st.Busy {
			mygoui.Spinner(c).FontSize(12)
			return
		}
		dot := p.TextFaint
		if s.proxyOn {
			dot = p.Green
		}
		mygoui.Box(c).Size(8, 8).Radius(4).Background(dot).
			Shadow(0, 0, 8, 0, dot.Alpha(0.55))
		mygoui.Text(c, text).FontSize(theme.TextBody).FontWeight(600).TextColor(fg).SingleLine()
	})
	if b.Clicked() && !st.Busy {
		s.proxyOn = !s.proxyOn
		s.app.ApplySysproxy(s.proxyOn)
	}
}

// powerLook 返回系统代理胶囊的文本与配色。
func powerLook(st app.SysproxyView, on bool, p theme.Palette) (
	text string, fg, bg, border mygoui.Color,
) {
	text, fg, bg, border = locales.SysproxyOff(), p.TextMuted, p.Fill, p.CardBorder
	if on {
		text, fg, bg, border = locales.SysproxyOn(), p.GreenText,
			p.Green.Alpha(0.12), p.Green.Alpha(0.30)
	}
	switch {
	case st.Busy:
		return locales.SysproxyBusy(), p.TextMuted, p.Fill, p.CardBorder
	case st.Kind == "noPrivilege":
		return locales.SysproxyNoPrivilege(), p.OrangeText,
			p.OrangeSoft, p.Orange.Alpha(0.30)
	case st.Kind == "unsupported":
		return locales.SysproxyUnsupported(), p.OrangeText,
			p.OrangeSoft, p.Orange.Alpha(0.30)
	case st.Kind != "":
		return locales.SysproxyFailed(), p.RedText, p.RedSoft, p.Red.Alpha(0.30)
	}
	return text, fg, bg, border
}

// runStatus 把运行阶段映射为状态胶囊的文本与配色。
func runStatus(snap app.Snapshot, p theme.Palette) (text string, fg, bg, dot mygoui.Color) {
	switch snap.Run.Phase {
	case app.PhaseReady:
		return locales.CoreReady(), p.GreenText, p.GreenSoft, p.Green
	case app.PhaseStarting:
		return locales.CoreStarting(), p.OrangeText, p.OrangeSoft, p.Orange
	case app.PhaseFailed:
		return locales.HeroFailed(), p.RedText, p.RedSoft, p.Red
	default:
		return locales.HeroStopped(), p.TextMuted, p.Fill, p.TextFaint
	}
}
