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
	if r, ok := tt.Find(locales.NavSettings()); !ok || r.X < 0 || r.X+r.W > 900 || r.W != r.H {
		t.Fatalf("设置按钮应为窗口内的圆形图标按钮: %+v (ok=%v)", r, ok)
	}
}

// TestNavTabs_ReturnFromSettingsByClickingOriginalTab 验证从任意模块进入「设置」后，
// 直接点击原模块标签即可返回，无需先切换到其他模块。
func TestNavTabs_ReturnFromSettingsByClickingOriginalTab(t *testing.T) {
	shell := New(app.NewWithState(app.DefaultSnapshot()))
	tt := mygoui.NewTester(shell.View, 1180, 760)

	// 先切到「代理」，再点「设置」。
	proxies := navTab(t, tt, locales.NavProxies())
	tt.ClickAt(proxies.Bounds.X+proxies.Bounds.W/2, proxies.Bounds.Y+proxies.Bounds.H/2)
	tt.Frame()
	if got := shell.router.Path(); got != "/proxies" {
		t.Fatalf("初始切换路由 = %q，想 /proxies", got)
	}

	if err := tt.Click(locales.NavSettings()); err != nil {
		t.Fatalf("点击设置按钮: %v", err)
	}
	tt.Frame()
	if got := shell.router.Path(); got != "/settings" {
		t.Fatalf("点击设置后路由 = %q，想 /settings", got)
	}

	// 直接点回原模块「代理」，应立即返回 /proxies。
	proxies = navTab(t, tt, locales.NavProxies())
	tt.ClickAt(proxies.Bounds.X+proxies.Bounds.W/2, proxies.Bounds.Y+proxies.Bounds.H/2)
	tt.Frame()
	if got := shell.router.Path(); got != "/proxies" {
		t.Fatalf("从设置点回原模块后路由 = %q，想 /proxies", got)
	}

	// 再验证首档「首页」（索引 0）：进设置后直接点回「首页」。
	home := navTab(t, tt, locales.NavHome())
	tt.ClickAt(home.Bounds.X+home.Bounds.W/2, home.Bounds.Y+home.Bounds.H/2)
	tt.Frame()
	if err := tt.Click(locales.NavSettings()); err != nil {
		t.Fatalf("再次点击设置按钮: %v", err)
	}
	tt.Frame()
	home = navTab(t, tt, locales.NavHome())
	tt.ClickAt(home.Bounds.X+home.Bounds.W/2, home.Bounds.Y+home.Bounds.H/2)
	tt.Frame()
	if got := shell.router.Path(); got != "/" {
		t.Fatalf("从设置点回首页后路由 = %q，想 /", got)
	}

	// 验证在设置页再次点击「设置」按钮也能返回原模块，且点击其他模块正常跳转。
	proxies = navTab(t, tt, locales.NavProxies())
	tt.ClickAt(proxies.Bounds.X+proxies.Bounds.W/2, proxies.Bounds.Y+proxies.Bounds.H/2)
	tt.Frame()
	if err := tt.Click(locales.NavSettings()); err != nil {
		t.Fatalf("进入设置: %v", err)
	}
	tt.Frame()
	if err := tt.Click(locales.NavSettings()); err != nil {
		t.Fatalf("再次点击设置返回: %v", err)
	}
	tt.Frame()
	if got := shell.router.Path(); got != "/proxies" {
		t.Fatalf("再次点击设置后路由 = %q，想 /proxies", got)
	}

	if err := tt.Click(locales.NavSettings()); err != nil {
		t.Fatalf("再次进入设置: %v", err)
	}
	tt.Frame()
	rules := navTab(t, tt, locales.NavRules())
	tt.ClickAt(rules.Bounds.X+rules.Bounds.W/2, rules.Bounds.Y+rules.Bounds.H/2)
	tt.Frame()
	if got := shell.router.Path(); got != "/rules" {
		t.Fatalf("从设置切到规则后路由 = %q，想 /rules", got)
	}
}
