// Package ui 是应用的全部界面。
//
// 视图只读取 app.Snapshot，不做 I/O、排序或格式化；所有变更由 app 的
// Publisher 提交后触发重绘。
package ui

import (
	"github.com/egoist/mygo"
	mygoui "github.com/egoist/mygo/ui"

	"github.com/myclash/myclash/internal/app"
	"github.com/myclash/myclash/internal/ui/dialog"
	"github.com/myclash/myclash/internal/ui/theme"
	"github.com/myclash/myclash/locales"
)

// Shell 是主窗口的骨架：左侧导航 + 右侧页面。
type Shell struct {
	app    *app.App
	router *mygoui.Router

	// importDlg 是订阅导入对话框的界面状态，只在主线程读写。
	importDlg dialog.Import
	// proxyOn 是系统代理开关的编辑值，非应用期间由快照同步。
	proxyOn bool
	// proxyList 是代理页列表的滚动与选择状态。
	proxyList mygoui.ListState
	// win 是主窗口，供托盘与单实例唤醒使用。
	win *mygo.Window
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

	mygoui.Row(c).Fill().AlignItems(mygoui.Stretch).Children(func() {
		s.sidebar(c)
		mygoui.Column(c).Grow(1).AlignItems(mygoui.Stretch).Children(func() {
			s.header(c)
			s.page(c, snap)
		})
	})
}

// sidebar 绘制左侧导航；点击某项即把路由切到对应路径。
func (s *Shell) sidebar(c *mygoui.Context) {
	current := routeFor(s.router.Path()).Path
	mygoui.Sidebar(c, &current, func() {
		for _, r := range Routes {
			if mygoui.SidebarItem(c, r.Path, nil, r.Label()).Clicked() {
				s.router.Push(r.Path)
			}
		}
	})
}

// header 绘制当前页面的标题。
func (s *Shell) header(c *mygoui.Context) {
	mygoui.Row(c).Padding(16).Children(func() {
		mygoui.Text(c, routeFor(s.router.Path()).Label()).FontSize(20).Bold()
	})
}

// page 按当前路由绘制页面。已实现的页面走各自函数，其余走统一占位。
func (s *Shell) page(c *mygoui.Context, snap app.Snapshot) {
	r := routeFor(s.router.Path())
	switch r.Path {
	case "/":
		s.homePage(c, snap)
	case "/proxies":
		s.proxiesPage(c, snap)
	default:
		placeholderPage(c, r.Planned)
	}
	s.overlay(c, snap)
}

// overlay 绘制对话框等覆盖层。它必须在页面之后绘制，才能盖在内容之上。
func (s *Shell) overlay(c *mygoui.Context, snap app.Snapshot) {
	dialog.ImportDialog(c, &s.importDlg, snap.Home.Import, dialog.ImportActions{
		Submit: func(raw string) {
			s.importDlg.Open = false
			s.app.ImportURL(raw)
		},
		PickFile: s.pickAndImport,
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
