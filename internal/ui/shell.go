// Package ui 是应用的全部界面。
//
// 视图只读取 app.Snapshot，不做 I/O、排序或格式化；所有变更由 app 的
// Publisher 提交后触发重绘。
package ui

import (
	mygoui "github.com/egoist/mygo/ui"

	"github.com/myclash/myclash/internal/app"
	"github.com/myclash/myclash/internal/ui/theme"
)

// Shell 是主窗口的骨架：左侧导航 + 右侧页面。
type Shell struct {
	app    *app.App
	router *mygoui.Router
}

// New 创建外壳。
func New(a *app.App) *Shell {
	return &Shell{app: a, router: mygoui.NewRouter("/")}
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
		homePage(c, snap)
	case "/proxies":
		proxiesPage(c, snap)
	default:
		placeholderPage(c, r.Planned)
	}
}
