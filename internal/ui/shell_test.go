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
