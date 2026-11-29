package ui

import (
	"testing"

	mygoui "github.com/egoist/mygo/ui"

	"github.com/myclash/myclash/internal/app"
	"github.com/myclash/myclash/locales"
)

// navTab finds the module tab named label in the last frame.
func navTab(t *testing.T, tt *mygoui.Tester, label string) mygoui.AccessInfo {
	t.Helper()
	info, ok := tt.AccessByRole(mygoui.RoleTab, label)
	if !ok {
		t.Fatalf("缺少模块标签 %q", label)
	}
	return info
}

// TestNavTabs_RouteDrivesSelection 验证模块标签栏是路由的纯视图：
// 每个模块都有一档，当前路由那一档被选中，外部 Push 后下一帧跟上。
func TestNavTabs_RouteDrivesSelection(t *testing.T) {
	shell := New(app.NewWithState(app.DefaultSnapshot()))
	tt := mygoui.NewTester(shell.View, 1180, 760)

	list, ok := tt.AccessByRole(mygoui.RoleTabList, locales.NavSections())
	if !ok {
		t.Fatalf("缺少可访问的模块标签栏 %q", locales.NavSections())
	}
	if list.Bounds.H != 36 {
		t.Fatalf("标签栏高 = %v，想 36（LG）", list.Bounds.H)
	}
	if list.Bounds.Y != 0 {
		t.Fatalf("贴顶边标签栏 Y = %v，想 0", list.Bounds.Y)
	}
	center := list.Bounds.X + list.Bounds.W/2
	if center < 588 || center > 592 {
		t.Fatalf("标签栏水平中心 = %v，想居中在 590", center)
	}

	for _, r := range navRoutes() {
		info := navTab(t, tt, r.Label())
		if want := r.Path == "/"; info.Selected != want {
			t.Fatalf("%q 选中态 = %v，想 %v", r.Label(), info.Selected, want)
		}
	}

	shell.router.Push("/rules")
	tt.Frame()

	for _, r := range navRoutes() {
		info := navTab(t, tt, r.Label())
		if want := r.Path == "/rules"; info.Selected != want {
			t.Fatalf("Push 后 %q 选中态 = %v，想 %v", r.Label(), info.Selected, want)
		}
	}
}

// TestNavTabs_ClickNavigates 验证点击标签仍走 Shell.Navigate 的路由与守卫。
func TestNavTabs_ClickNavigates(t *testing.T) {
	shell := New(app.NewWithState(app.DefaultSnapshot()))
	tt := mygoui.NewTester(shell.View, 1180, 760)

	info := navTab(t, tt, locales.NavConnections())
	tt.ClickAt(info.Bounds.X+info.Bounds.W/2, info.Bounds.Y+info.Bounds.H/2)
	tt.Frame()
	if got := shell.router.Path(); got != "/connections" {
		t.Fatalf("路由 = %q，想 /connections", got)
	}
}

// TestNavTabs_KeyboardMoves 验证方向键切档并立即导航，沿用 TabsBase 的键盘。
func TestNavTabs_KeyboardMoves(t *testing.T) {
	shell := New(app.NewWithState(app.DefaultSnapshot()))
	tt := mygoui.NewTester(shell.View, 1180, 760)

	home := navTab(t, tt, locales.NavHome())
	tt.ClickAt(home.Bounds.X+home.Bounds.W/2, home.Bounds.Y+home.Bounds.H/2)
	tt.Frame()
	tt.Key(0, mygoui.KeyRight)
	tt.Frame()
	if got := shell.router.Path(); got != "/proxies" {
		t.Fatalf("→ 后路由 = %q，想 /proxies", got)
	}
	tt.Key(0, mygoui.KeyRight)
	tt.Frame()
	if got := shell.router.Path(); got != "/profiles" {
		t.Fatalf("→→ 后路由 = %q，想 /profiles", got)
	}
}

// TestNavTabs_FitsNarrowWindow 验证 900 宽下 8 档都落在窗口内，
// 模块标签栏不横向溢出。
func TestNavTabs_FitsNarrowWindow(t *testing.T) {
	shell := New(app.NewWithState(app.DefaultSnapshot()))
	tt := mygoui.NewTester(shell.View, 900, 600)

	list, ok := tt.AccessByRole(mygoui.RoleTabList, locales.NavSections())
	if !ok {
		t.Fatalf("缺少模块标签栏")
	}
	if list.Bounds.X < 0 || list.Bounds.X+list.Bounds.W > 900 {
		t.Fatalf("标签栏超出窗口: %+v", list.Bounds)
	}
	for _, r := range navRoutes() {
		info := navTab(t, tt, r.Label())
		if info.Bounds.X < 0 || info.Bounds.X+info.Bounds.W > 900 {
			t.Fatalf("%q 超出窗口: %+v", r.Label(), info.Bounds)
		}
	}
	if r, ok := tt.Find(locales.NavSettings()); !ok || r.X < 0 || r.X+r.W > 900 {
		t.Fatalf("设置按钮缺失或超出窗口: %+v (ok=%v)", r, ok)
	}
}
