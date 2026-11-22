package ui

import (
	"testing"
	"time"

	mygoui "github.com/egoist/mygo/ui"

	"github.com/myclash/myclash/internal/app"
	"github.com/myclash/myclash/internal/ui/dialog"
	"github.com/myclash/myclash/locales"
)

func TestSettingsPage_SevenGroupsAndSearchJump(t *testing.T) {
	snap := app.DefaultSnapshot()
	snap.Settings.SysproxyDetail = app.SysproxyDetailView{
		Enabled:       true,
		Host:          "127.0.0.1",
		Port:          7897,
		BypassSummary: "localhost, 127.*",
	}
	a := app.NewWithState(snap)
	sh := New(a)
	sh.Navigate("/settings")

	tt := mygoui.NewTester(sh.View, 1180, 760)
	tt.Frame()

	// 7 个分组均展示在左侧栏，且只读系统代理状态可见。
	for _, g := range settingsGroups {
		if !tt.HasText(g.label()) {
			t.Fatalf("缺少设置分组：%q", g.label())
		}
	}
	if !tt.HasText(locales.SettingsSysproxyCurrentTitle()) || !tt.HasText("127.0.0.1:7897") {
		t.Fatal("未展示只读系统代理详情")
	}

	// 点击备份分组切换视图。
	if err := tt.Click(locales.SettingsGroupBackup()); err != nil {
		t.Fatalf("点击备份分组失败: %v", err)
	}
	tt.Frame()
	if !tt.HasText(locales.SettingsBackupPlaceholderTitle()) {
		t.Fatal("切换到备份分组后未展示 M6 占位说明")
	}

	// 搜索「PAC」命中并跳转回系统分组且激活 2 秒高亮。
	sh.settings.query = "PAC"
	tt.Frame()
	hitLabel := locales.SettingsSysproxyDetailButton() + " · " + locales.SettingsGroupSystem()
	if !tt.HasText(locales.SettingsSysproxyDetailButton()) {
		t.Fatal("搜索 PAC 未命中系统代理细节项")
	}
	if err := tt.Click(hitLabel); err != nil {
		t.Fatalf("点击搜索结果失败: %v", err)
	}
	tt.Frame()
	if sh.settings.group != settingsGroupSystem || sh.settings.query != "" {
		t.Fatalf("点击搜索结果未跳转：group=%q query=%q", sh.settings.group, sh.settings.query)
	}
	if sh.settings.highlightID != "system.sysproxy" {
		t.Fatalf("高亮 ID = %q, want system.sysproxy", sh.settings.highlightID)
	}
	tt.Advance(2100 * time.Millisecond)
	tt.Frame()
	if sh.settings.highlightID != "" {
		t.Fatalf("2 秒后高亮未熄灭：%q", sh.settings.highlightID)
	}
}

func TestSettingsPage_SearchEmptyStateAndOpenSysproxyDialog(t *testing.T) {
	snap := app.DefaultSnapshot()
	snap.Settings.PACURL = "http://127.0.0.1:17890/commands/pac"
	a := app.NewWithState(snap)
	sh := New(a)
	sh.Navigate("/settings")

	tt := mygoui.NewTester(sh.View, 1180, 760)
	sh.settings.query = "zzznomatch999"
	tt.Frame()
	if !tt.HasText(locales.SettingsSearchEmptyTitle()) {
		t.Fatal("无匹配时未显示搜索空态")
	}
	if err := tt.Click(locales.SettingsSearchClear()); err != nil {
		t.Fatalf("点击清除搜索失败: %v", err)
	}
	tt.Frame()
	if sh.settings.query != "" {
		t.Fatalf("点击清除搜索后 query 未清空：%q", sh.settings.query)
	}

	// 打开系统代理细节与 PAC 对话框并验证渲染。
	sh.sysproxyDlg = dialog.NewSysproxyDetail(snap.Settings)
	tt.Frame()
	if !sh.sysproxyDlg.Open || !tt.HasText(locales.SysproxyDetailTitle()) {
		t.Fatal("未打开系统代理细节与 PAC 对话框")
	}
}

func TestSettingsPage_NarrowWindowRendersCleanly(t *testing.T) {
	snap := app.DefaultSnapshot()
	a := app.NewWithState(snap)
	sh := New(a)
	sh.Navigate("/settings")

	tt := mygoui.NewTester(sh.View, 760, 600)
	tt.Frame()
	if !tt.HasText(locales.SettingsGroupSystem()) || !tt.HasText(locales.SettingsGroupClash()) {
		t.Fatal("窄窗未渲染顶部横向分组切换按钮")
	}
}
