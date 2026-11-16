package ui

import (
	"testing"

	mygoui "github.com/egoist/mygo/ui"

	"github.com/myclash/myclash/internal/app"
	"github.com/myclash/myclash/internal/config/uistate"
	"github.com/myclash/myclash/internal/ui/theme"
	"github.com/myclash/myclash/locales"
)

func newConnsActionsTester(t *testing.T, a *app.App) (*Shell, *mygoui.Tester) {
	t.Helper()
	sh := New(a)
	tt := mygoui.NewTester(func(c *mygoui.Context) {
		snap := sh.app.Snapshot()
		theme.Apply(c, snap.Verge.ThemeMode)
		p := theme.PaletteFor(c)
		mygoui.Column(c).Fill().Children(func() {
			sh.connectionsPage(c, snap, p)
		})
		sh.overlay(c, snap)
	}, 1180, 760)
	return sh, tt
}

func TestConnectionsPage_ColumnsDialogPersistsAcrossRestart(t *testing.T) {
	dir := t.TempDir()
	snap := app.DefaultSnapshot()
	snap.Home.Profile = app.ProfileView{HasProfile: true, Name: "P1", Usable: true}
	snap.Run.Phase = app.PhaseReady
	a := app.NewWithState(snap)
	a.SetDataDir(dir)

	_, tt := newConnsActionsTester(t, a)
	if err := tt.Click(locales.ConnsColumns()); err != nil {
		t.Fatalf("点击列管理按钮: %v", err)
	}
	if !tt.HasText(locales.ConnColsDialogTitle()) {
		t.Fatalf("未打开列管理弹窗；文本 %q", tt.Texts())
	}

	// 将隐藏列 Src 打开并上移 Process 到首位后保存。
	if err := tt.Click(locales.ColSrc()); err != nil {
		t.Fatalf("勾选源地址列: %v", err)
	}
	if err := tt.Click(locales.ConnColsMoveUp() + " " + locales.ColProcess()); err != nil {
		t.Fatalf("上移 Process 列: %v", err)
	}
	if err := tt.Click(locales.ConnColsSave()); err != nil {
		t.Fatalf("保存列配置: %v", err)
	}
	a.FlushForTest()
	tt.Frame()

	// 重新创建 App 从同数据目录加载，验证列顺序与显隐从 ui_state.json 还原。
	reloaded := app.New()
	reloaded.SetDataDir(dir)
	cols := reloaded.Snapshot().Conns.Columns
	if len(cols) != 13 || cols[0].ID != uistate.ColProcess {
		t.Fatalf("重启加载后首位列应为 process，实际 = %+v", cols)
	}
	var srcVisible bool
	for _, col := range cols {
		if col.ID == uistate.ColSrc {
			srcVisible = col.Visible
		}
	}
	if !srcVisible {
		t.Fatal("重启加载后新开启的 src 列未能从 ui_state.json 保留")
	}
}

func TestConnectionsPage_ContextMenu4CopiesSanitizeAndLocateGroup(t *testing.T) {
	var copied []string
	snap := app.DefaultSnapshot()
	snap.Home.Profile = app.ProfileView{HasProfile: true, Name: "P1", Usable: true}
	snap.Run.Phase = app.PhaseReady
	snap.Conns.Rows = []app.ConnectionItem{
		{
			ID:                "domain-secret",
			Host:              "api.example.com?token=secret_query_tok",
			Target:            "api.example.com:443",
			Process:           "curl",
			Rule:              "DOMAIN-SUFFIX",
			RulePayload:       "example.com",
			MatchedRuleText:   "DOMAIN-SUFFIX · example.com",
			Chains:            []string{"ProxyGroup", "HK-01"},
			ChainsText:        "ProxyGroup → HK-01",
			LocateGroup:       "ProxyGroup",
			DownloadSpeedText: "1 KB/s",
			UploadSpeedText:   "0 B/s",
			ElapsedText:       "5s",
		},
		{
			ID:                "ipv4-row",
			Host:              "1.1.1.1",
			DestinationIP:     "1.1.1.1",
			Target:            "1.1.1.1:443",
			Chains:            []string{"Manual"},
			ChainsText:        "Manual",
			DownloadSpeedText: "0 B/s",
			UploadSpeedText:   "0 B/s",
			ElapsedText:       "2s",
		},
		{
			ID:                "ipv6-row",
			Host:              "2001:db8::1",
			DestinationIP:     "2001:db8::1",
			Target:            "[2001:db8::1]:443",
			Chains:            []string{"DIRECT"},
			ChainsText:        "DIRECT",
			DownloadSpeedText: "0 B/s",
			UploadSpeedText:   "0 B/s",
			ElapsedText:       "1s",
		},
	}

	a := app.NewWithState(snap)
	a.SetClipboardFunc(func(s string) error {
		copied = append(copied, s)
		return nil
	})
	sh, tt := newConnsActionsTester(t, a)

	// 1. 域名连接右键：复制主机（必须经过 Sanitize 脱敏）、复制规则片段、定位策略组。
	if err := tt.RightClick("api.example.com?token=secret_query_tok"); err != nil {
		t.Fatalf("右键域名连接行: %v", err)
	}
	tt.Frame()
	if err := tt.ChooseMenuItem(locales.ConnCtxCopyHost()); err != nil {
		t.Fatalf("选择复制主机 (menu=%v): %v", tt.Menu(), err)
	}
	a.FlushForTest()
	if len(copied) == 0 || copied[0] != "api.example.com?token=***" {
		t.Fatalf("复制主机未经过隐私脱敏: got=%q", copied)
	}

	if err := tt.RightClick("api.example.com?token=secret_query_tok"); err != nil {
		t.Fatalf("右键准备复制规则片段: %v", err)
	}
	tt.Frame()
	if err := tt.ChooseMenuItem(locales.ConnCtxCopyRuleSnippet()); err != nil {
		t.Fatalf("选择复制规则片段 (menu=%v): %v", tt.Menu(), err)
	}
	a.FlushForTest()
	if got := copied[len(copied)-1]; got != "DOMAIN-SUFFIX,api.example.com?token=***,ProxyGroup" {
		t.Fatalf("域名规则片段不正确: got=%q", got)
	}

	// 2. IPv4 右键复制 IP-CIDR /32 规则片段。
	if err := tt.RightClick("1.1.1.1"); err != nil {
		t.Fatalf("右键 IPv4 行: %v", err)
	}
	tt.Frame()
	if err := tt.ChooseMenuItem(locales.ConnCtxCopyIPRule()); err != nil {
		t.Fatalf("选择复制 IPv4 规则片段 (menu=%v): %v", tt.Menu(), err)
	}
	if got := copied[len(copied)-1]; got != "IP-CIDR,1.1.1.1/32,Manual,no-resolve" {
		t.Fatalf("IPv4 规则片段 = %q", got)
	}

	// 3. IPv6 右键复制 IP-CIDR6 /128 规则片段。
	if err := tt.RightClick("2001:db8::1"); err != nil {
		t.Fatalf("右键 IPv6 行: %v", err)
	}
	tt.Frame()
	if err := tt.ChooseMenuItem(locales.ConnCtxCopyIPRule()); err != nil {
		t.Fatalf("选择复制 IPv6 规则片段 (menu=%v): %v", tt.Menu(), err)
	}
	if got := copied[len(copied)-1]; got != "IP-CIDR6,2001:db8::1/128,DIRECT,no-resolve" {
		t.Fatalf("IPv6 规则片段 = %q", got)
	}

	// 4. 复制进程规则 + 定位策略组触发 LocateProxyGroup 与跳转 /proxies。
	if err := tt.RightClick("api.example.com?token=secret_query_tok"); err != nil {
		t.Fatalf("再次右键域名行: %v", err)
	}
	tt.Frame()
	if err := tt.ChooseMenuItem(locales.ConnCtxCopyProcessRule()); err != nil {
		t.Fatalf("选择复制进程规则 (menu=%v): %v", tt.Menu(), err)
	}
	if got := copied[len(copied)-1]; got != "PROCESS-NAME,curl,ProxyGroup" {
		t.Fatalf("进程规则片段 = %q", got)
	}

	// 定位前把代理页置于与目标冲突的搜索/筛选状态：连接页的定位同样要
	// 放宽这些条件（FR-016），并激活目标组。
	a.SetProxyQuery("nonexistent")
	a.SetProxyRegion("香港")
	a.SetProxyFilter(uistate.ProxyFilterAvailable)
	a.FlushForTest()

	if err := tt.RightClick("api.example.com?token=secret_query_tok"); err != nil {
		t.Fatalf("右键准备定位策略组: %v", err)
	}
	tt.Frame()
	if err := tt.ChooseMenuItem(locales.ConnCtxLocateGroup()); err != nil {
		t.Fatalf("选择定位策略组 (menu=%v): %v", tt.Menu(), err)
	}
	a.FlushForTest()
	loc := a.Snapshot().Proxies
	if loc.LocatedGroup != "ProxyGroup" {
		t.Fatalf("LocatedGroup = %q, want ProxyGroup", loc.LocatedGroup)
	}
	if loc.LocateSeq == 0 {
		t.Fatal("定位未推进 LocateSeq")
	}
	if loc.Prefs.Query != "" || loc.Prefs.Region != "" ||
		loc.Prefs.Filter != uistate.ProxyFilterAll || loc.Prefs.ActiveGroup != "ProxyGroup" {
		t.Fatalf("连接页定位未放宽筛选或未激活目标组：%+v", loc.Prefs)
	}
	if sh.router.Path() != "/proxies" {
		t.Fatalf("触发定位策略组后路由 = %q, want /proxies", sh.router.Path())
	}
}
