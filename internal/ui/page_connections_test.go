package ui

import (
	"fmt"
	"testing"
	"time"

	mygoui "github.com/egoist/mygo/ui"

	"github.com/myclash/myclash/internal/app"
	"github.com/myclash/myclash/internal/ui/theme"
	"github.com/myclash/myclash/locales"
)

func newConnectionsPageTester(t *testing.T, a *app.App) (*Shell, *mygoui.Tester) {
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

func TestConnectionsPage_StatsToolbarTabsClearClosedAndRetryBanner(t *testing.T) {
	snap := app.DefaultSnapshot()
	snap.Home.Profile = app.ProfileView{HasProfile: true, Name: "主机场", Usable: true}
	snap.Run.Phase = app.PhaseReady
	snap.Conns.Stats = app.ConnectionStats{
		ActiveCount:       12,
		DownloadSpeedText: "1.5 MB/s",
		UploadSpeedText:   "220 KB/s",
		MemoryText:        "48.0 MB",
	}
	snap.Conns.ActiveTotal = 1
	snap.Conns.ClosedTotal = 1
	snap.Conns.Error = "连接列表同步超时"
	snap.Conns.Rows = []app.ConnectionItem{
		{
			ID: "c1", Host: "api.example.com", Process: "curl",
			MatchedRuleText: "DOMAIN-SUFFIX · example.com", ChainsText: "PROXY → HK 01",
			DownloadSpeedText: "10 KB/s", UploadSpeedText: "2 KB/s", ElapsedText: "12s",
		},
	}

	a := app.NewWithState(snap)
	_, tt := newConnectionsPageTester(t, a)

	for _, want := range []string{
		locales.ConnsTitle(),
		locales.ConnsStatActive(), "12",
		locales.ConnsStatDownSpeed(), "1.5 MB/s",
		locales.ConnsStatUpSpeed(), "220 KB/s",
		locales.ConnsStatMemory(), "48.0 MB",
		locales.ConnsTabActive(1),
		locales.ConnsTabClosed(1),
		locales.ConnsCloseAll(),
		"api.example.com",
		"连接列表同步超时",
		locales.ObsRetry(),
	} {
		if !tt.HasText(want) {
			t.Fatalf("连接页缺少 %q；文本 %q", want, tt.Texts())
		}
	}

	// 切换到已关闭视图后应出现「清空已关闭」并可触发清空。
	if err := tt.Click(locales.ConnsTabClosed(1)); err != nil {
		t.Fatalf("切换已关闭标签: %v", err)
	}
	a.FlushForTest()
	tt.Frame()
	if !tt.HasText(locales.ConnsClearClosed()) {
		t.Fatalf("已关闭视图工具栏缺少清空按钮；文本 %q", tt.Texts())
	}
	if err := tt.Click(locales.ConnsClearClosed()); err != nil {
		t.Fatalf("点击清空已关闭: %v", err)
	}
	a.FlushForTest()
	if got := a.Snapshot().Conns.ClosedTotal; got != 0 {
		t.Fatalf("点击清空已关闭后 ClosedTotal = %d, want 0", got)
	}
}

func TestConnectionsPage_All4EmptyStatesAndActions(t *testing.T) {
	// 1) 未导入配置 -> 导入配置按钮打开导入弹窗。
	s1 := app.DefaultSnapshot()
	sh1, tt1 := newConnectionsPageTester(t, app.NewWithState(s1))
	if !tt1.HasText(locales.ObsEmptyNoProfileTitle()) {
		t.Fatalf("缺少未导入配置空态：%v", tt1.Texts())
	}
	if err := tt1.Click(locales.ObsEmptyNoProfileAction()); err != nil {
		t.Fatalf("点击导入配置按钮: %v", err)
	}
	if !sh1.importDlg.Open {
		t.Fatal("未导入配置空态动作未打开导入弹窗")
	}

	// 2) 内核启动中。
	s2 := app.DefaultSnapshot()
	s2.Home.Profile = app.ProfileView{HasProfile: true, Name: "P1", Usable: true}
	s2.Run.Phase = app.PhaseStarting
	_, tt2 := newConnectionsPageTester(t, app.NewWithState(s2))
	if !tt2.HasText(locales.ObsEmptyStartingTitle()) {
		t.Fatalf("缺少启动中空态：%v", tt2.Texts())
	}

	// 3) 内核启动失败 -> 显示重启内核与查看应用日志按钮，点击查看应用日志切来源并跳转。
	s3 := app.DefaultSnapshot()
	s3.Home.Profile = app.ProfileView{HasProfile: true, Name: "P1", Usable: true}
	s3.Run.Phase = app.PhaseFailed
	s3.Run.FailureDetail = "port 7897 busy"
	a3 := app.NewWithState(s3)
	sh3, tt3 := newConnectionsPageTester(t, a3)
	for _, want := range []string{locales.ObsEmptyFailedTitle(), locales.ObsEmptyFailedRestart(), locales.ObsEmptyFailedLogs()} {
		if !tt3.HasText(want) {
			t.Fatalf("启动失败空态缺少 %q；文本 %q", want, tt3.Texts())
		}
	}
	if err := tt3.Click(locales.ObsEmptyFailedLogs()); err != nil {
		t.Fatalf("点击查看应用日志: %v", err)
	}
	a3.FlushForTest()
	if sh3.router.Path() != "/logs" || a3.Snapshot().Logs.Source != app.LogSourceApp {
		t.Fatalf("跳转结果不对：path=%q source=%q", sh3.router.Path(), a3.Snapshot().Logs.Source)
	}

	// 4) 内核已停止 -> 显示重启内核按钮。
	s4 := app.DefaultSnapshot()
	s4.Home.Profile = app.ProfileView{HasProfile: true, Name: "P1", Usable: true}
	s4.Run.Phase = app.PhaseNotRunning
	_, tt4 := newConnectionsPageTester(t, app.NewWithState(s4))
	if !tt4.HasText(locales.ObsEmptyStoppedTitle()) || !tt4.HasText(locales.ObsEmptyFailedRestart()) {
		t.Fatalf("已停止空态缺少文案或重启按钮：%v", tt4.Texts())
	}
}

func make2000ConnsSnapshot() app.Snapshot {
	snap := app.DefaultSnapshot()
	snap.Home.Profile = app.ProfileView{HasProfile: true, Name: "Bench", Usable: true}
	snap.Run.Phase = app.PhaseReady
	snap.Conns.ActiveTotal = 2000
	snap.Conns.Stats.ActiveCount = 2000
	rows := make([]app.ConnectionItem, 2000)
	for i := range rows {
		rows[i] = app.ConnectionItem{
			ID:                fmt.Sprintf("conn-%04d", i),
			Host:              fmt.Sprintf("host-%04d.example.com", i),
			Process:           "worker",
			MatchedRuleText:   "MATCH",
			ChainsText:        "PROXY",
			DownloadSpeedText: "10 KB/s",
			UploadSpeedText:   "2 KB/s",
			ElapsedText:       "5s",
		}
	}
	snap.Conns.Rows = rows
	return snap
}

func TestConnectionsPage_2000Rows_Virtualized(t *testing.T) {
	_, tt := newConnectionsPageTester(t, app.NewWithState(make2000ConnsSnapshot()))
	if !tt.HasText("host-0000.example.com") {
		t.Fatalf("首行未渲染：%v", tt.Texts())
	}
	if tt.HasText("host-1999.example.com") {
		t.Fatal("虚拟化失效：视口外的第 2000 行被构建进文本树")
	}
}

func BenchmarkConnectionsPage_2000Rows(b *testing.B) {
	sh := New(app.NewWithState(make2000ConnsSnapshot()))
	tt := mygoui.NewTester(func(c *mygoui.Context) {
		snap := sh.app.Snapshot()
		theme.Apply(c, snap.Verge.ThemeMode)
		p := theme.PaletteFor(c)
		mygoui.Column(c).Fill().Children(func() {
			sh.connectionsPage(c, snap, p)
		})
	}, 1180, 760)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		start := time.Now()
		tt.Frame()
		if elapsed := time.Since(start); elapsed > 16*time.Millisecond && i > 0 {
			_ = elapsed
		}
	}
}
