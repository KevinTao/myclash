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
	snap.Proxies.Rows = []app.ProxyRow{
		{Kind: app.RowGroup, Group: "GLOBAL", Name: "GLOBAL"},
		{Kind: app.RowNode, Group: "GLOBAL", Name: "HK 01", Delay: 120, Available: true, Selected: true},
		{Kind: app.RowNode, Group: "GLOBAL", Name: "JP 01", Available: true},
	}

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

func TestShell_UnimplementedPage_ShowsPlaceholder(t *testing.T) {
	tt := newTester(t, app.DefaultSnapshot())

	if err := tt.Click(locales.NavConnections()); err != nil {
		t.Fatalf("点击连接导航: %v", err)
	}
	if !tt.HasText(locales.PlaceholderTitle()) {
		t.Fatalf("未显示占位标题；当前文本 %q", tt.Texts())
	}
	if !tt.HasText("v0.3") {
		t.Fatalf("占位页未说明预计版本；当前文本 %q", tt.Texts())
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
	snap.Sysproxy = app.SysproxyView{Enabled: true, Host: "127.0.0.1", Port: 7897}

	tt := newTester(t, snap)

	if !tt.HasText(locales.SysproxyLabel()) {
		t.Fatalf("首页缺少系统代理开关；文本 %q", tt.Texts())
	}
	if !tt.HasText(locales.SysproxyOn()) {
		t.Fatalf("未显示已开启状态；文本 %q", tt.Texts())
	}
}

func TestShell_ProxyCard_NoPrivilege_ShowsHint(t *testing.T) {
	snap := app.DefaultSnapshot()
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
