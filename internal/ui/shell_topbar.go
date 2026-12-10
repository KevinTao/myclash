package ui

import (
	mygoui "github.com/egoist/mygo/ui"
	ggalert "github.com/kevintao/goglass/components/alert"
	ggbutton "github.com/kevintao/goglass/components/button"

	"github.com/myclash/myclash/internal/app"
	"github.com/myclash/myclash/internal/ui/dialog"
	"github.com/myclash/myclash/internal/ui/icons"
	"github.com/myclash/myclash/internal/ui/theme"
	"github.com/myclash/myclash/internal/ui/widget"
	"github.com/myclash/myclash/locales"
)

// topbar 绘制单行顶部工具栏：左侧品牌标识与标题，居中模块导航栏，右侧独立「设置」按钮。
func (s *Shell) topbar(c *mygoui.Context, _ app.Snapshot, p theme.Palette) {
	bar := c.TitleBar()
	inSettings := s.router.Path() == "/settings"
	settingsVariant := ggbutton.Outline
	if inSettings {
		settingsVariant = ggbutton.Secondary
	}

	barH := max(theme.TopbarHeight, bar.Height)
	mygoui.Box(c).Height(barH).DragWindow().Children(func() {
		// 贴顶边停靠的导航栏按自身内容宽度绝对居中（不受左侧红绿灯与右侧
		// 按钮宽度差影响），命中区域也只覆盖标签栏本身，不遮挡「设置」按钮。
		mygoui.Row(c).
			Absolute().
			Top(0).
			LeftPercent(50).
			TranslatePercent(-50, 0).
			AlignItems(mygoui.Start).
			Children(func() {
				s.navTabs(c, p)
			})

		// 左右工具区：左侧品牌标识与标题，右侧独立「设置」按钮。
		mygoui.Row(c).
			Fill().
			Padding(0, theme.SpaceL+bar.Right, 0, theme.SpaceL+bar.Left).
			Gap(theme.SpaceM).
			AlignItems(mygoui.Center).
			Children(func() {
				mygoui.Row(c).Gap(theme.SpaceS).AlignItems(mygoui.Center).Children(func() {
					if s.logo != nil {
						mygoui.Image(c, s.logo).Size(24, 24).Label("MyClash")
					} else {
						widget.IconTile(c, 24, 7, p.Accent, p.Purple, p.AccentText, icons.Bolt, 13)
					}
					mygoui.Text(c, "MyClash").
						FontSize(theme.TextRow).
						FontWeight(600).
						LetterSpacing(-0.13).
						TextColor(p.Text).
						SingleLine()
				})
				mygoui.Spacer(c)
				if widget.CapsuleButton(c, "", settingsVariant, ggbutton.Icon,
					buttonSkin(p),
					ggbutton.Name(locales.NavSettings()),
					ggbutton.Leading(icons.Settings),
				).Tooltip(locales.NavSettings()).Clicked() {
					if inSettings {
						s.returnFromSettings()
					} else {
						s.Navigate("/settings")
					}
				}
			})
	})
}

// toggleTun 处理 TUN 档点击：服务不可用时只打开引导，不改变设置。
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

// tunGuide 使用 goglass/alert 绘制「需要提权服务」的内联引导卡片。
func (s *Shell) tunGuide(c *mygoui.Context, p theme.Palette) {
	body := locales.TunGuideBody()
	if s.tunGuideWhy {
		body += " " + locales.TunGuideWhyBody()
	}
	mygoui.Column(c).Padding(theme.SpaceS, theme.PagePaddingX, 0, theme.PagePaddingX).Gap(theme.SpaceXS).Children(func() {
		ggalert.New(c, locales.TunGuideTitle(),
			ggalert.Warning,
			alertSkin(p),
			ggalert.Icon(icons.Lock),
			ggalert.Description(body),
			ggalert.Action(locales.TunGuideInstall(), func() {
				s.tunGuideOpen = false
				s.Navigate("/settings")
			}),
			ggalert.OnDismiss(func() {
				s.tunGuideOpen = false
			}),
		)
		mygoui.Row(c).Padding(0, 4).Children(func() {
			if widget.CapsuleButton(c, locales.TunGuideWhy(), ggbutton.Ghost, ggbutton.XS,
				buttonSkin(p),
				ggbutton.Leading(icons.Info),
			).Clicked() {
				s.tunGuideWhy = !s.tunGuideWhy
			}
		})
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

// runStatus 把运行阶段映射为状态文本与配色。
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
