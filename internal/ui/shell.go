// Package ui 是应用的全部界面。
//
// 视图只读取 app.Snapshot，不做 I/O、排序或格式化；所有变更由 app 的
// Publisher 提交后触发重绘。
package ui

import (
	"strings"
	"time"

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
	// locate 记录跨页定位到指定策略组时的高亮截止时间。
	locate proxyLocateState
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
	// connColsDlg 是连接表列显隐与排序管理弹窗状态。
	connColsDlg dialog.ConnColumns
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
	// homeGroup 是首页快捷控制正在操作的策略组名。
	homeGroup string
	// homePendingGroup 与 homePendingNode 是已提交但尚未被快照确认的节点选择。
	homePendingGroup string
	homePendingNode  string
	// expanded 记录代理页里哪些策略组已展开；缺省收起，只显示前几个节点。
	expanded map[string]bool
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
			s.proxyMode(c, p)
			s.powerButton(c, snap, p)
			settings := widget.IconButton(c, p, icons.Settings, locales.NavSettings(),
				s.router.Path() == "/settings")
			if settings.Clicked() {
				s.router.Push("/settings")
			}
		})
}

// proxyMode 绘制代理方式分段控件。系统代理是唯一可用的方式，TUN 保留位置
// 并置为禁用；选中态只反映当前事实，不提供切换。
func (s *Shell) proxyMode(c *mygoui.Context, p theme.Palette) {
	track := widget.SegmentTrack(c, p)
	track.Children(func() {
		widget.Segment(c, p, locales.SysproxyModeSystem(), true)
		tun := widget.Segment(c, p, locales.SysproxyModeTun(), false)
		tun.Disabled(true)
		tun.Tooltip(locales.SysproxyModeTunUnavailable())
	})
	track.Label(locales.SysproxyModeLabel())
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

// tabbar 绘制页面标签；设置项靠右，与其他标签分开。
func (s *Shell) tabbar(c *mygoui.Context, p theme.Palette) {
	current := routeFor(s.router.Path()).Path
	mygoui.Row(c).
		Height(theme.TabbarHeight).
		Padding(0, theme.SpaceL).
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
		Height(theme.TabHeight).
		Padding(0, 12).
		Radius(theme.RadiusRow).
		Gap(theme.SpaceXS).
		AlignItems(mygoui.Center).
		Tooltip(r.Label()).
		Transition(mygoui.ElementTransition{Duration: widget.ColorFade, Colors: true})
	bg := mygoui.Transparent
	fg, icon := p.TextMuted, p.TextMuted
	if active {
		fg, icon = p.Text, p.Accent
		b.LinearGradient(mygoui.LinearGradient{From: p.TabFrom, To: p.TabTo, Angle: 180}).
			InsetShadow(0, 1, 0, 0, p.CardHighlight).
			Shadow(0, 1, 3, 0, p.Shadow).
			Border(1, p.CardBorder.Alpha(0.5))
	} else if b.Hovered() {
		bg, fg = p.Fill, p.Text
	}
	if !active {
		b.Background(bg)
	}
	b.TextColor(fg)
	b.Children(func() {
		mygoui.Icon(c, r.Icon).FontSize(15).TextColor(icon)
		mygoui.Text(c, r.Label()).
			FontSize(theme.TextBody).
			FontWeight(weight(active)).
			TextColor(fg).
			SingleLine()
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
			Stops:  []mygoui.GradientStop{{Color: p.GlowPurple, At: 0}, {Color: mygoui.Transparent, At: 1}},
		}, 0)
	})
	area.Children(func() {
		s.page(c, snap, p)
	})
}

// pageToolbar 绘制页面标题栏：标题、左侧动作、弹性空隙、右侧动作。
func (s *Shell) pageToolbar(c *mygoui.Context, p theme.Palette, title string, left, right func()) {
	mygoui.Row(c).
		Height(theme.ToolbarHeight).
		Padding(0, theme.SpaceXL).
		Gap(theme.SpaceM).
		AlignItems(mygoui.Center).
		Background(p.Toolbar).
		Children(func() {
			mygoui.Text(c, title).
				FontSize(theme.TextRow).
				FontWeight(600).
				LetterSpacing(-0.065).
				TextColor(p.TextMuted).
				SingleLine()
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
		s.obsOrPlaceholderPage(c, p, snap, r)
	}
}

// overlay 绘制对话框等覆盖层。
// 它必须在页面之后绘制，才能盖在内容之上。
func (s *Shell) overlay(c *mygoui.Context, snap app.Snapshot) {
	s.obsOverlay(c)
	dialog.ConfirmDialog(c, &s.confirm, s.runPendingDelete)
	dialog.DuplicateDialog(c, &s.duplicate, dialog.DuplicateActions{
		Update: func() { s.app.ImportURLWith(s.pendingImport, s.importDlg.AddOnly) },
		Create: func() { s.app.ImportURLNewWith(s.pendingImport, s.importDlg.AddOnly) },
	})
	dialog.ProfileFormDialog(c, &s.profileForm, dialog.ProfileFormActions{
		Save: s.saveProfileForm,
	})
	dialog.ProfileEditorDialog(c, &s.editor, s.profileEditorActions())
	dialog.OverridesDialog(c, &s.overrides, s.overridesActions())
	dialog.RuntimeConfigDialog(c, &s.runtimeDlg, snap.Runtime, s.runtimeActions())
	dialog.UnsavedDialog(c, &s.unsaved, dialog.UnsavedActions{
		Save:    s.saveAndContinue,
		Discard: s.runPendingAction,
		Cancel:  func() { s.pendingAction = nil },
	})
	dialog.ImportDialog(c, &s.importDlg, snap.Home.Import, s.importDialogActions())
	s.noticeToast(c, snap)
}

// runPendingDelete 在用户确认后执行待删除列表，并清理选择状态。
func (s *Shell) runPendingDelete() {
	if len(s.pendingDelete) == 0 {
		return
	}
	uids := s.pendingDelete
	s.pendingDelete = nil
	if err := s.app.DeleteProfiles(uids); err == nil {
		for _, uid := range uids {
			s.profileSel.Remove(uid)
		}
	}
}

// saveAndContinue 保存当前打开的未保存编辑，并在成功后执行挂起动作。
func (s *Shell) saveAndContinue() error {
	if err := s.saveUnsavedDialogs(); err != nil {
		return err
	}
	s.runPendingAction()
	return nil
}

// importDialogActions 组装导入对话框的提交、选文件与粘贴回调。
func (s *Shell) importDialogActions() dialog.ImportActions {
	return dialog.ImportActions{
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
	}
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
