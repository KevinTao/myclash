package ui

import (
	"testing"

	"github.com/egoist/mygo/i18n"
	mygoui "github.com/egoist/mygo/ui"

	"github.com/myclash/myclash/internal/app"
	"github.com/myclash/myclash/locales"
)

func newTester(t *testing.T, snap app.Snapshot) *mygoui.Tester {
	t.Helper()
	shell := New(app.NewWithState(snap))
	return mygoui.NewTester(shell.View, 1180, 760)
}

func TestShell_Sidebar_ListsEveryRoute(t *testing.T) {
	tt := newTester(t, app.DefaultSnapshot())

	for _, r := range Routes {
		if !tt.HasText(r.Label()) {
			t.Fatalf("侧栏缺少导航项 %q；当前文本 %q", r.Label(), tt.Texts())
		}
	}
}

func TestShell_ClickNav_SwitchesPage(t *testing.T) {
	tt := newTester(t, app.DefaultSnapshot())

	if err := tt.Click(locales.NavProxies()); err != nil {
		t.Fatalf("点击代理导航: %v", err)
	}
	if !tt.HasText(locales.ProxiesEmptyTitle()) {
		t.Fatalf("代理页未显示空态；当前文本 %q", tt.Texts())
	}
}

func TestShell_ProxiesWithConfigButNoCore_ExplainsWhy(t *testing.T) {
	snap := app.DefaultSnapshot()
	snap.Home.Profile = app.ProfileView{HasProfile: true, Name: "机场 A", Usable: true}

	tt := newTester(t, snap)
	if err := tt.Click(locales.NavProxies()); err != nil {
		t.Fatalf("点击代理导航: %v", err)
	}

	if !tt.HasText(locales.ProxiesPendingTitle()) {
		t.Fatalf("已导入配置时不应再提示「先导入」；文本 %q", tt.Texts())
	}
	if tt.HasText(locales.ProxiesEmptyBody()) {
		t.Fatalf("出现了误导性的空态文案：%q", tt.Texts())
	}
}

func TestShell_ProxiesWithGroups_RendersNodes(t *testing.T) {
	snap := app.DefaultSnapshot()
	snap.Home.Profile = app.ProfileView{HasProfile: true, Name: "机场 A", Usable: true}
	groups := []app.GroupView{{
		Name:  "GLOBAL",
		Now:   "HK 01",
		Nodes: []app.NodeView{{Name: "HK 01", Delay: 120, Available: true}, {Name: "JP 01", Available: true}},
	}}
	snap.Proxies.Groups = groups

	tt := newTester(t, snap)
	if err := tt.Click(locales.NavProxies()); err != nil {
		t.Fatalf("点击代理导航: %v", err)
	}

	for _, want := range []string{"GLOBAL", "HK 01", "JP 01", locales.ProxiesDelay(120)} {
		if !tt.HasText(want) {
			t.Fatalf("缺少 %q；文本 %q", want, tt.Texts())
		}
	}
	if !tt.HasText("HK 01") {
		t.Fatalf("未显示当前选择；文本 %q", tt.Texts())
	}
}

func TestShell_CoreFailed_ShowsReasonAndRetry(t *testing.T) {
	snap := app.DefaultSnapshot()
	snap.Home.Profile = app.ProfileView{HasProfile: true, Name: "机场 A", Usable: true}
	snap.Run.Phase = app.PhaseFailed
	snap.Run.Failure = "invalidConfig"
	snap.Run.FailureDetail = "rules[138] [GEOIP,CN,DIRECT] error: can't download MMDB"

	tt := newTester(t, snap)
	if err := tt.Click(locales.NavProxies()); err != nil {
		t.Fatalf("点击代理导航: %v", err)
	}

	if !tt.HasText(locales.CoreFailedTitle()) {
		t.Fatalf("未显示内核失败标题；文本 %q", tt.Texts())
	}
	if !tt.HasText("GEOIP") {
		t.Fatalf("未显示失败原因；文本 %q", tt.Texts())
	}
	if !tt.HasText(locales.CoreRetry()) {
		t.Fatalf("缺少重试入口；文本 %q", tt.Texts())
	}
}

func TestShell_UnlockPage_RendersServices(t *testing.T) {
	tt := newTester(t, app.DefaultSnapshot())

	if err := tt.Click(locales.NavUnlock()); err != nil {
		t.Fatalf("点击媒体解锁导航: %v", err)
	}
	if !tt.HasText(locales.UnlockTitle()) {
		t.Fatalf("未显示解锁页标题；当前文本 %q", tt.Texts())
	}
	if !tt.HasText("Netflix") {
		t.Fatalf("解锁页未展示服务列表；当前文本 %q", tt.Texts())
	}
}

func TestShell_HomeWithoutProfile_ShowsImportGuidance(t *testing.T) {
	tt := newTester(t, app.DefaultSnapshot())

	if !tt.HasText(locales.HomeEmptyTitle()) {
		t.Fatalf("首页未显示导入引导；当前文本 %q", tt.Texts())
	}
	if !tt.HasText(locales.HomeImportUrl()) {
		t.Fatalf("首页缺少导入入口；当前文本 %q", tt.Texts())
	}
}

func TestShell_ProxyCard_ShowsSystemState(t *testing.T) {
	snap := app.DefaultSnapshot()
	snap.Home.Profile = app.ProfileView{HasProfile: true, Name: "测试订阅", Usable: true}
	snap.Sysproxy = app.SysproxyView{Enabled: true, Host: "127.0.0.1", Port: 7897}

	shell := New(app.NewWithState(snap))
	tt := mygoui.NewTester(shell.View, 1180, 760)

	if !tt.HasText("接管方式") {
		t.Fatalf("首页缺少接管方式控件；文本 %q", tt.Texts())
	}
	if shell.homeTakeoverTab != homeTakeoverSystem {
		t.Fatalf("系统代理开启时接管方式 = %d，期望 %d", shell.homeTakeoverTab, homeTakeoverSystem)
	}
}

func TestShell_ProxyCard_NoPrivilege_ShowsHint(t *testing.T) {
	snap := app.DefaultSnapshot()
	snap.Home.Profile = app.ProfileView{HasProfile: true, Name: "测试订阅", Usable: true}
	snap.Sysproxy = app.SysproxyView{Kind: "noPrivilege"}

	tt := newTester(t, snap)

	if !tt.HasText(locales.SysproxyNoPrivilege()) {
		t.Fatalf("未提示需要管理员权限；文本 %q", tt.Texts())
	}
}

func TestShell_ClickImport_OpensDialog(t *testing.T) {
	tt := newTester(t, app.DefaultSnapshot())

	if err := tt.Click(locales.HomeImportUrl()); err != nil {
		t.Fatalf("点击导入入口: %v", err)
	}
	if !tt.HasText(locales.ImportDialogTitle()) {
		t.Fatalf("未打开导入对话框；文本 %q", tt.Texts())
	}
}

func TestShell_HomeWithProfile_ShowsProfileName(t *testing.T) {
	snap := app.DefaultSnapshot()
	snap.Home.Profile = app.ProfileView{HasProfile: true, Name: "测试订阅", Usable: true}

	tt := newTester(t, snap)

	if !tt.HasText("测试订阅") {
		t.Fatalf("首页未显示配置名；当前文本 %q", tt.Texts())
	}
}

func TestShell_LanguageSwitch_ChangesTexts(t *testing.T) {
	i18n.SetLocaleFunc(func() string { return "zh-Hans" })
	t.Cleanup(func() { i18n.SetLocaleFunc(nil) })

	tt := newTester(t, app.DefaultSnapshot())

	if !tt.HasText("首页") {
		t.Fatalf("切换到中文后未显示「首页」；当前文本 %q", tt.Texts())
	}
	if err := tt.Click("代理"); err != nil {
		t.Fatalf("点击中文导航「代理」: %v", err)
	}
	if !tt.HasText("暂无可选节点") {
		t.Fatalf("中文空态未生效；当前文本 %q", tt.Texts())
	}
}

func TestShell_CustomLogoReplacesBuiltInMark(t *testing.T) {
	shell := New(app.NewWithState(app.DefaultSnapshot()))
	logo := mygoui.MustParseSVG([]byte(
		`<svg xmlns="http://www.w3.org/2000/svg" width="32" height="32" viewBox="0 0 32 32">` +
			`<rect width="32" height="32" rx="8" fill="#0071e3"/></svg>`))
	shell.SetLogo(logo)

	tt := mygoui.NewTester(shell.View, 900, 600)
	if !tt.HasText("MyClash") {
		t.Fatalf("设置品牌标志后顶栏缺少应用名")
	}
}

func TestShell_ObservabilityRoutes_RenderAndToggleConnectionsPolling(t *testing.T) {
	for _, path := range []string{"/connections", "/rules", "/logs"} {
		if r := routeFor(path); r.Planned != "" {
			t.Fatalf("观测路由 %s 仍被标记为未实现 Planned=%q", path, r.Planned)
		}
	}

	snap := app.DefaultSnapshot()
	snap.Home.Profile = app.ProfileView{HasProfile: true, Name: "TestProfile", Usable: true}
	snap.Run.Phase = app.PhaseReady
	a := app.NewWithState(snap)
	sh := New(a)
	tt := mygoui.NewTester(sh.View, 1180, 760)

	if err := tt.Click(locales.NavConnections()); err != nil {
		t.Fatalf("点击连接导航: %v", err)
	}
	if tt.HasText(locales.PlaceholderTitle()) || !tt.HasText(locales.ConnsTitle()) {
		t.Fatalf("连接页未正式渲染；文本 %q", tt.Texts())
	}
	if !a.ConnectionsPollingActiveForTest() {
		t.Fatal("进入 /connections 后应激活连接后台采样")
	}
	tt.SetWindowHidden(true)
	if a.ConnectionsPollingActiveForTest() {
		t.Fatal("隐藏窗口后应停止连接后台采样")
	}
	tt.SetWindowHidden(false)
	if !a.ConnectionsPollingActiveForTest() {
		t.Fatal("恢复窗口后应重新启动连接后台采样")
	}

	if err := tt.Click(locales.NavRules()); err != nil {
		t.Fatalf("点击规则导航: %v", err)
	}
	if tt.HasText(locales.PlaceholderTitle()) || !tt.HasText(locales.RulesTitle()) {
		t.Fatalf("规则页未正式渲染；文本 %q", tt.Texts())
	}
	if a.ConnectionsPollingActiveForTest() {
		t.Fatal("离开 /connections 进入 /rules 后应停止连接后台采样")
	}

	if err := tt.Click(locales.NavLogs()); err != nil {
		t.Fatalf("点击日志导航: %v", err)
	}
	if tt.HasText(locales.PlaceholderTitle()) || !tt.HasText(locales.LogsTitle()) {
		t.Fatalf("日志页未正式渲染；文本 %q", tt.Texts())
	}
}

func TestShell_CrossPageLocateAndManualActionCancelsHighlight(t *testing.T) {
	snap := app.DefaultSnapshot()
	snap.Home.Profile = app.ProfileView{HasProfile: true, Name: "TestProfile", Usable: true}
	snap.Run.Phase = app.PhaseReady
	snap.Run.Mode = "rule"
	snap.Proxies.Groups = []app.GroupView{{
		Name: "PROXY",
		Now:  "HK 01",
		Nodes: []app.NodeView{
			{Name: "HK 01", Delay: 60, Available: true},
			{Name: "JP 01", Delay: 90, Available: true},
		},
	}}

	a := app.NewWithState(snap)
	sh := New(a)
	tt := mygoui.NewTester(sh.View, 1180, 760)

	a.LocateProxyGroup("PROXY")
	a.FlushForTest()
	sh.Navigate("/proxies")
	tt.Frame()

	if sh.locate.group != "PROXY" {
		t.Fatalf("跨页定位进入代理页后未激活高亮：got %q, want PROXY", sh.locate.group)
	}

	// 在代理页主动点击节点，应立即熄灭跨页定位高亮。
	if err := tt.Click("JP 01"); err != nil {
		t.Fatalf("点击代理节点 JP 01: %v", err)
	}
	if sh.locate.group != "" {
		t.Fatalf("手动选择节点后应立即取消跨页高亮：got %q", sh.locate.group)
	}
}

func TestIsProxyConnected(t *testing.T) {
	base := app.DefaultSnapshot()
	if isProxyConnected(base) {
		t.Fatal("默认未开启接管时应返回 false")
	}

	sys := base
	sys.Sysproxy.Enabled = true
	if !isProxyConnected(sys) {
		t.Fatal("开启系统代理时应返回 true")
	}

	tunEnabled := base
	tunEnabled.System.Tun.Enabled = true
	if !isProxyConnected(tunEnabled) {
		t.Fatal("开启 TUN 时应返回 true")
	}

	tunActive := base
	tunActive.System.Tun.Active = true
	if !isProxyConnected(tunActive) {
		t.Fatal("TUN 生效时应返回 true")
	}
}

func TestHorizonUsesConfirmedProxyTakeover(t *testing.T) {
	for _, tc := range []struct {
		name                                    string
		system, enabled, active, starting, want bool
	}{
		{name: "system confirmed", system: true, want: true},
		{name: "TUN enable pending", enabled: true, starting: true},
		{name: "TUN preference after failed enable", enabled: true},
		{name: "TUN confirmed", enabled: true, active: true, want: true},
		{name: "TUN disable pending", active: true, starting: true, want: true},
		{name: "system still active after TUN closes", system: true, want: true},
		{name: "last takeover closed"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			snap := app.DefaultSnapshot()
			snap.Sysproxy.Enabled = tc.system
			snap.System.Tun.Enabled = tc.enabled
			snap.System.Tun.Active = tc.active
			snap.System.Tun.Starting = tc.starting
			if got := isProxyTakeoverConfirmed(snap); got != tc.want {
				t.Fatalf("地平线接管状态为 %t，预期 %t", got, tc.want)
			}
		})
	}
}
