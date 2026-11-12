// Package ui 是应用的全部界面。
//
// 视图只读取 app.Snapshot，不做 I/O、排序或格式化；所有变更由 app 的
// Publisher 提交后触发重绘。
package ui

import (
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/transfer"
	mygoui "github.com/egoist/mygo/ui"

	"github.com/myclash/myclash/internal/app"
	"github.com/myclash/myclash/internal/config/profiles"
	"github.com/myclash/myclash/internal/ui/dialog"
	"github.com/myclash/myclash/internal/ui/icons"
	"github.com/myclash/myclash/internal/ui/theme"
	"github.com/myclash/myclash/internal/ui/widget"
	"github.com/myclash/myclash/locales"
)

// Shell 是主窗口的骨架：顶部工具栏 + 标签导航 + 内容区。
type Shell struct {
	app    *app.App
	router *mygoui.Router

	// importDlg 是订阅导入对话框的界面状态，只在主线程读写。
	importDlg dialog.Import
	// proxyOn 是系统代理开关的编辑值，非应用期间由快照同步。
	proxyOn bool
	// proxyList 是代理页列表的滚动与选择状态。
	proxyList mygoui.ListState
	// profileList 是配置页列表的滚动与选择状态。
	profileList mygoui.ListState
	// profileSel 是配置页多选的稳定键（uid）；批量删除后清空。
	profileSel mygoui.Selection[string]
	// profileIcons 按 uid+hash 缓存配置页图标，避免每帧解码。
	profileIcons profileIconCache
	// confirm 是当前确认框状态。
	confirm dialog.Confirm
	// pendingDelete 是等待确认删除的配置。
	pendingDelete []string
	// profileForm 是订阅字段表单的界面状态。
	profileForm dialog.ProfileForm
	// profileFormOption 保存表单打开时的完整订阅字段，避免覆盖未展示的开关。
	profileFormOption profiles.Option
	// editor 是 YAML 编辑器会话；正文缓冲只在这里持有。
	editor dialog.ProfileEditor
	// overrides 是全局/配置级覆写对话框的编辑状态。
	overrides dialog.Overrides
	// runtimeDlg 是运行时配置查看对话框的状态。
	runtimeDlg dialog.RuntimeConfig
	// unsaved 是未保存修改的保存/放弃/取消提示。
	unsaved dialog.Unsaved
	// pendingAction 是处理完未保存修改后要继续执行的动作。
	pendingAction func()
	// duplicate 是重复 URL 对话框状态。
	duplicate dialog.Duplicate
	// pendingImport 是等待重复确认的导入地址。
	pendingImport string
	// win 是主窗口，供托盘与单实例唤醒使用。
	win *mygo.Window
	// logo 是顶栏显示的品牌标志；未设置时退回内置闪电图标。
	logo *mygoui.SVG
	// modeIndex 是模式分段控件的编辑值。
	modeIndex int
	// pendingMode 是已发出但尚未被快照确认的模式；非空时不从快照覆盖控件。
	pendingMode string
	// filter 是搜索框的编辑值。
	filter string
}

// New 创建外壳。
func New(a *app.App) *Shell {
	return &Shell{app: a, router: mygoui.NewRouter("/")}
}

// Attach 绑定主窗口，供「显示窗口」等动作使用。
func (s *Shell) Attach(win *mygo.Window) { s.win = win }

// SetLogo 设置顶栏显示的品牌标志。
func (s *Shell) SetLogo(logo *mygoui.SVG) { s.logo = logo }

// Show 把主窗口带到前台；窗口尚未创建时什么也不做。
func (s *Shell) Show() {
	if s.win == nil {
		return
	}
	s.win.Show()
	s.win.Focus()
}

// View 绘制整窗。它每帧被调用，因此只允许读取快照与调用控件。
func (s *Shell) View(c *mygoui.Context) {
	snap := s.app.Snapshot()
	theme.Apply(c, snap.Verge.ThemeMode)
	p := theme.PaletteFor(c)

	root := mygoui.Column(c).Fill()
	if c.Vibrancy() {
		// 让系统材质透出来，再覆盖一层低透明度底色。
		c.Root().Background(mygoui.Transparent)
		root.Draw(func(pt *mygoui.Painter, r mygoui.Rect) {
			pt.Fill(r, p.Window, 0)
		})
	}
	root.Children(func() {
		s.topbar(c, snap, p)
		mygoui.Box(c).Height(1).Background(p.Separator)
		s.tabbar(c, p)
		mygoui.Box(c).Height(1).Background(p.Separator)
		s.content(c, snap, p)
	})
	s.overlay(c, snap)
}

// topbar 绘制应用标识、系统代理开关与设置入口。
func (s *Shell) topbar(c *mygoui.Context, snap app.Snapshot, p theme.Palette) {
	bar := c.TitleBar()
	mygoui.Row(c).
		Height(max(54, bar.Height)).
		Padding(0, 18+bar.Right, 0, 18+bar.Left).
		Gap(11).
		AlignItems(mygoui.Center).
		Background(p.Topbar).
		DragWindow().
		Children(func() {
			if s.logo != nil {
				mygoui.Image(c, s.logo).Size(30, 30).Label("MyClash")
			} else {
				widget.IconTile(c, 28, 8, p.Accent, p.Purple, p.AccentText, icons.Bolt, 15)
			}
			mygoui.Text(c, "MyClash").FontSize(13.5).FontWeight(600).TextColor(p.Text)
			statusPill(c, snap, p)
			mygoui.Spacer(c)
			mygoui.Text(c, locales.SysproxyLabel()).
				FontSize(11).
				FontWeight(500).
				TextColor(p.TextMuted).
				SingleLine()
			s.powerButton(c, snap, p)
			settings := widget.IconButton(c, p, icons.Settings, locales.NavSettings(),
				s.router.Path() == "/settings")
			if settings.Clicked() {
				s.router.Push("/settings")
			}
		})
}

// statusPill 概括内核当前阶段。
func statusPill(c *mygoui.Context, snap app.Snapshot, p theme.Palette) {
	text, fg, bg, dot := runStatus(snap, p)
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
		Height(30).
		Padding(0, 13, 0, 11).
		Radius(15).
		Gap(7).
		AlignItems(mygoui.Center).
		Background(bg).
		Border(1, border).
		Tooltip(locales.SysproxyLabel()).
		Disabled(st.Busy)
	if b.Hovered() && !st.Busy {
		b.Background(p.FillStrong)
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
		mygoui.Box(c).Size(7, 7).Radius(4).Background(dot)
		mygoui.Text(c, text).FontSize(12).FontWeight(600).TextColor(fg).SingleLine()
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
			p.GreenSoft, p.Green.Alpha(0.30)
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

// tabbar 绘制页面标签；设置项靠右，与其他标签分开。
func (s *Shell) tabbar(c *mygoui.Context, p theme.Palette) {
	current := routeFor(s.router.Path()).Path
	mygoui.Row(c).
		Height(46).
		Padding(0, 14).
		Gap(3).
		AlignItems(mygoui.Center).
		Background(p.Tabbar).
		Children(func() {
			for _, r := range Routes {
				if r.Path == "/settings" {
					continue
				}
				s.tab(c, p, r, r.Path == current)
			}
			mygoui.Spacer(c)
			for _, r := range Routes {
				if r.Path != "/settings" {
					continue
				}
				s.tab(c, p, r, r.Path == current)
			}
		})
}

// tab 绘制一个导航标签。
func (s *Shell) tab(c *mygoui.Context, p theme.Palette, r Route, active bool) {
	b := mygoui.ButtonBase(c).
		Height(30).
		Padding(0, 11).
		Radius(8).
		Gap(6).
		AlignItems(mygoui.Center).
		Tooltip(r.Label())
	bg := mygoui.Transparent
	fg, icon := p.TextMuted, p.TextMuted
	if active {
		bg, fg, icon = p.Card, p.Text, p.Accent
		b.Shadow(0, 1, 3, 0, p.Shadow).Border(1, p.CardBorder)
	} else if b.Hovered() {
		bg, fg = p.Fill, p.Text
	}
	b.Background(bg).TextColor(fg)
	b.Children(func() {
		mygoui.Icon(c, r.Icon).FontSize(14).TextColor(icon)
		mygoui.Text(c, r.Label()).FontSize(12.5).FontWeight(weight(active)).TextColor(fg).SingleLine()
	})
	if b.Clicked() {
		s.Navigate(r.Path)
	}
}

// content 绘制带柔和氛围光的页面区域。
func (s *Shell) content(c *mygoui.Context, snap app.Snapshot, p theme.Palette) {
	area := mygoui.Column(c).Grow(1).AlignItems(mygoui.Stretch)
	area.Draw(func(pt *mygoui.Painter, r mygoui.Rect) {
		pt.Fill(r, p.Content, 0)
		pt.FillRadialGradient(r, mygoui.RadialGradient{
			Center: mygoui.Point{X: 1.02, Y: -0.15},
			Radius: 820,
			Stops:  []mygoui.GradientStop{{Color: p.GlowBlue, At: 0}, {Color: mygoui.Transparent, At: 1}},
		}, 0)
		pt.FillRadialGradient(r, mygoui.RadialGradient{
			Center: mygoui.Point{X: -0.05, Y: 1.10},
			Radius: 760,
			Stops:  []mygoui.GradientStop{{Color: p.GlowWarm, At: 0}, {Color: mygoui.Transparent, At: 1}},
		}, 0)
	})
	area.Children(func() {
		s.page(c, snap, p)
	})
}

// pageToolbar 绘制页面标题栏：标题、左侧动作、弹性空隙、右侧动作。
func (s *Shell) pageToolbar(c *mygoui.Context, p theme.Palette, title string, left, right func()) {
	mygoui.Row(c).
		Height(52).
		Padding(0, 20).
		Gap(12).
		AlignItems(mygoui.Center).
		Background(p.Content).
		Children(func() {
			mygoui.Text(c, title).FontSize(13).FontWeight(600).TextColor(p.TextMuted).SingleLine()
			if left != nil {
				left()
			}
			mygoui.Spacer(c)
			if right != nil {
				right()
			}
		})
}

// pageShell 把标题栏、分隔线与页面主体组合起来。
func (s *Shell) pageShell(
	c *mygoui.Context, p theme.Palette, title string,
	left, right, body func(),
) {
	mygoui.Column(c).Fill().Children(func() {
		s.pageToolbar(c, p, title, left, right)
		mygoui.Box(c).Height(1).Background(p.Separator)
		body()
	})
}

// page 按当前路由绘制页面。已实现的页面走各自函数，其余走统一占位。
func (s *Shell) page(c *mygoui.Context, snap app.Snapshot, p theme.Palette) {
	r := routeFor(s.router.Path())
	switch r.Path {
	case "/":
		s.homePage(c, snap, p)
	case "/proxies":
		s.proxiesPage(c, snap, p)
	case "/profiles":
		s.profilesPage(c, snap, p)
	default:
		s.placeholderPage(c, p, r)
	}
}

// overlay 绘制对话框等覆盖层。
// 它必须在页面之后绘制，才能盖在内容之上。
func (s *Shell) overlay(c *mygoui.Context, snap app.Snapshot) {
	dialog.ConfirmDialog(c, &s.confirm, func() {
		if len(s.pendingDelete) > 0 {
			uids := s.pendingDelete
			s.pendingDelete = nil
			if err := s.app.DeleteProfiles(uids); err == nil {
				for _, uid := range uids {
					s.profileSel.Remove(uid)
				}
			}
		}
	})
	dialog.DuplicateDialog(c, &s.duplicate, dialog.DuplicateActions{
		Update: func() { s.app.ImportURL(s.pendingImport) },
		Create: func() { s.app.ImportURLNew(s.pendingImport) },
	})
	dialog.ProfileFormDialog(c, &s.profileForm, dialog.ProfileFormActions{
		Save: s.saveProfileForm,
	})
	dialog.ProfileEditorDialog(c, &s.editor, s.profileEditorActions())
	dialog.OverridesDialog(c, &s.overrides, s.overridesActions())
	dialog.RuntimeConfigDialog(c, &s.runtimeDlg, snap.Runtime, s.runtimeActions())
	dialog.UnsavedDialog(c, &s.unsaved, dialog.UnsavedActions{
		Save: func() error {
			if err := s.saveEditor(); err != nil {
				return err
			}
			s.runPendingAction()
			return nil
		},
		Discard: s.runPendingAction,
		Cancel:  func() { s.pendingAction = nil },
	})
	dialog.ImportDialog(c, &s.importDlg, snap.Home.Import, dialog.ImportActions{
		Submit: func(raw string) {
			s.importDlg.Open = false
			if _, ok := s.app.FindProfileByURL(raw); ok {
				s.pendingImport = raw
				s.duplicate.Open = true
				return
			}
			s.app.ImportURLWith(raw, s.importDlg.AddOnly)
		},
		PickFile: s.pickAndImport,
		Paste: func() {
			data, err := mygo.Clipboard.ReadFormat(transfer.Text)
			if err == nil {
				s.importDlg.URL = strings.TrimSpace(string(data))
			}
		},
	})
}

// pickAndImport 在后台打开系统文件选择器，并把所选文件交给导入用例。
func (s *Shell) pickAndImport() {
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Title: locales.HomeImportFile(),
			Filters: []mygo.FileFilter{
				{Name: "YAML", Extensions: []string{"yaml", "yml"}},
			},
		})
		if err != nil || len(paths) == 0 {
			return
		}
		s.app.ImportFile(paths[0])
	}()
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

// weight 返回选中标签的字重。
func weight(active bool) int {
	if active {
		return 600
	}
	return 500
}
