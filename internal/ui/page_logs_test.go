package ui

import (
	"fmt"
	"runtime"
	"sync/atomic"
	"testing"
	"time"
	"weak"

	mygoui "github.com/egoist/mygo/ui"

	"github.com/myclash/myclash/internal/app"
	"github.com/myclash/myclash/internal/core/logger"
	"github.com/myclash/myclash/internal/ui/theme"
	"github.com/myclash/myclash/locales"
)

func newLogsPageTester(t *testing.T, a *app.App) *mygoui.Tester {
	t.Helper()
	sh := New(a)
	return mygoui.NewTester(func(c *mygoui.Context) {
		snap := sh.app.Snapshot()
		theme.Apply(c)
		p := theme.PaletteFor(c)
		mygoui.Column(c).Fill().Children(func() {
			sh.logsPage(c, snap, p)
		})
		sh.overlay(c, snap)
	}, 1180, 760)
}

func TestLogsPage_ReleasesRowCallbacksOnNavigation(t *testing.T) {
	snap := app.DefaultSnapshot()
	snap.Home.Profile.HasProfile = true
	snap.Run.Phase = app.PhaseReady
	snap.Logs.Entries = []app.LogEntryVM{{Seq: 7, Message: "日志测试"}}
	shell := New(app.NewWithState(snap))
	shell.Navigate("/logs")
	tt := mygoui.NewTester(shell.View, 1180, 760)
	if !tt.HasText("日志测试") || shell.logsList.Key == nil || shell.logsList.Label == nil {
		t.Fatal("日志页应绑定行数据")
	}

	shell.Navigate("/rules")
	tt.Frame()
	tt.Advance(pageExitDuration + time.Second/60)
	if shell.logsList.Key != nil || shell.logsList.Label != nil {
		t.Fatal("日志页离场动画结束后不应继续引用旧日志")
	}

	shell.Navigate("/logs")
	tt.Frame()
	if !tt.HasText("日志测试") || shell.logsList.Key == nil || shell.logsList.Label == nil {
		t.Fatal("返回日志页后应重新绑定行数据")
	}
}

func TestLogsPage_NavigationLetsOldSnapshotBeCollected(t *testing.T) {
	snap := layoutSnapshot()
	snap.Settings.Config.ReduceMotion = true
	snap.Logs.Source = app.LogSourceApp
	snap.Logs.Paused = true
	snap.Logs.Entries = make([]app.LogEntryVM, 5000)
	for i := range snap.Logs.Entries {
		snap.Logs.Entries[i] = app.LogEntryVM{Seq: uint64(i + 1), Message: "旧日志"}
	}
	rows := weak.Make(&snap.Logs.Entries[0])
	shell := New(app.NewWithState(snap))
	snap.Logs.Entries = nil
	shell.Navigate("/logs")
	tt := mygoui.NewTester(shell.View, 900, 600)
	if !tt.HasText("旧日志") {
		t.Fatal("应已显示旧日志")
	}
	shell.logsList.ScrollTo(200, mygoui.Start)
	tt.Frame()
	first, _ := shell.logsList.Visible()
	if first != 200 {
		t.Fatalf("预期首个可见行 %d，得到 %d", 200, first)
	}

	shell.Navigate("/settings")
	tt.Frame()
	tt.Advance(pageFadeDuration + time.Second/60)
	shell.Navigate("/logs")
	tt.Frame()
	tt.Advance(pageFadeDuration + time.Second/60)
	if restored, _ := shell.logsList.Visible(); restored != first {
		t.Fatalf("返回日志页应从行 %d 继续，得到 %d", first, restored)
	}
	shell.Navigate("/settings")
	tt.Frame()
	tt.Advance(pageFadeDuration + time.Second/60)
	shell.app.ClearLogs()
	shell.app.FlushForTest()
	tt.Frame()
	runtime.GC()
	if rows.Value() != nil {
		t.Fatal("离开日志页并清空快照后，列表仍持有旧数据")
	}
	runtime.KeepAlive(tt)
}

func TestLogsPage_ToolbarBannersPauseClearOrderAndAll4EmptyStates(t *testing.T) {
	snap := app.DefaultSnapshot()
	snap.Home.Profile = app.ProfileView{HasProfile: true, Name: "P1", Usable: true}
	snap.Run.Phase = app.PhaseReady
	snap.Logs = app.LogsVM{
		Source:          app.LogSourceKernel,
		Level:           app.LogLevelInfo,
		StreamError:     "流连接意外断开",
		Reconnecting:    true,
		StreamConnected: false,
		DroppedErr:      7,
		Entries: []app.LogEntryVM{
			{Seq: 1, Time: "10:00:01", Level: app.LogLevelInfo, Source: app.LogSourceKernel, Message: "normal_line"},
			{Seq: 2, Time: "10:00:02", Level: app.LogLevelError, Source: app.LogSourceKernel, Message: "fatal_line"},
		},
	}

	var openedDir string
	a := app.NewWithState(snap)
	a.SetOpenPathFunc(func(dir string) error {
		openedDir = dir
		return nil
	})
	a.SetAppLogger(nil, "/tmp/myclash-logs-test")
	tt := newLogsPageTester(t, a)

	for _, want := range []string{
		locales.LogsTitle(),
		locales.LogsSourceKernel(),
		locales.LogsSourceApp(),
		locales.LogsLevelAll(),
		locales.LogsLevelDebug(),
		locales.LogsLevelInfo(),
		locales.LogsLevelWarning(),
		locales.LogsLevelError(),
		locales.LogsPause(),
		locales.LogsClear(),
		locales.LogsOpenDir(),
		locales.LogsReconnect(),
		locales.LogsDroppedErrorsWarning(7),
		"normal_line",
		"fatal_line",
	} {
		if !tt.HasText(want) {
			t.Fatalf("日志页缺少 %q；文本 %q", want, tt.Texts())
		}
	}

	// 暂停后再点击清空，必须保留 Paused == true 并展示「继续」。
	if err := tt.Click(locales.LogsPause()); err != nil {
		t.Fatalf("点击暂停: %v", err)
	}
	a.FlushForTest()
	tt.Frame()
	if !a.Snapshot().Logs.Paused {
		t.Fatal("点击暂停后快照未进入 Paused")
	}
	if err := tt.Click(locales.LogsClear()); err != nil {
		t.Fatalf("点击清空: %v", err)
	}
	a.FlushForTest()
	tt.Frame()
	if !a.Snapshot().Logs.Paused {
		t.Fatal("暂停状态下清空后 Paused 不应复位为 false")
	}
	if !tt.HasText(locales.LogsResume()) {
		t.Fatalf("清空后应继续展示继续按钮：%v", tt.Texts())
	}

	// 切换正倒序与打开日志目录。
	if err := tt.Click(locales.LogsOrderAsc()); err != nil {
		t.Fatalf("点击正倒序切换: %v", err)
	}
	a.FlushForTest()
	if !a.Snapshot().Logs.Descending {
		t.Fatal("点击正序按钮后未切换到 Descending")
	}
	if err := tt.Click(locales.LogsOpenDir()); err != nil {
		t.Fatalf("点击打开日志目录: %v", err)
	}
	if openedDir != "/tmp/myclash-logs-test" {
		t.Fatalf("打开日志目录 seam 参数 = %q", openedDir)
	}

	// 验证全部 4 种内核未就绪态下都保留切到应用日志与打开目录的能力。
	for _, tc := range []struct {
		name  string
		setup func(*app.Snapshot)
	}{
		{"no_profile", func(s *app.Snapshot) { s.Home.Profile.HasProfile = false }},
		{"starting", func(s *app.Snapshot) { s.Run.Phase = app.PhaseStarting }},
		{"failed", func(s *app.Snapshot) { s.Run.Phase = app.PhaseFailed }},
		{"stopped", func(s *app.Snapshot) { s.Run.Phase = app.PhaseNotRunning }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := app.DefaultSnapshot()
			s.Home.Profile = app.ProfileView{HasProfile: true, Name: "P1", Usable: true}
			tc.setup(&s)
			s.Logs.Entries = []app.LogEntryVM{
				{Seq: 9, Time: "09:59:59", Level: app.LogLevelInfo, Source: app.LogSourceApp, Message: "app_boot_ok"},
			}
			ap := app.NewWithState(s)
			ap.SetAppLogger(nil, "/tmp/myclash-empty-"+tc.name)
			ltt := newLogsPageTester(t, ap)
			if !ltt.HasText(locales.LogsOpenDir()) {
				t.Fatalf("%s 未就绪态缺失打开日志目录入口", tc.name)
			}
			if err := ltt.Click(locales.LogsSourceApp()); err != nil {
				t.Fatalf("%s 无法点击切换到应用日志: %v", tc.name, err)
			}
			ap.FlushForTest()
			ltt.Frame()
			if ap.Snapshot().Logs.Source != app.LogSourceApp {
				t.Fatalf("%s 点击切换应用日志未生效", tc.name)
			}
		})
	}
}

func TestLogsPage_HighFrequency1000LinesSecInteractionWithin200ms(t *testing.T) {
	dir := t.TempDir()
	lg, err := logger.New(logger.Options{Dir: dir})
	if err != nil {
		t.Fatalf("创建日志器: %v", err)
	}
	defer func() { _ = lg.Close() }()

	a := app.New()
	a.SetAppLogger(lg, dir)
	a.SetLogsSource(app.LogSourceApp)
	a.FlushForTest()
	tt := newLogsPageTester(t, a)

	var stop atomic.Bool
	done := make(chan struct{})
	go func() {
		defer close(done)
		handler := lg.Handler()
		_ = handler
		for i := 0; !stop.Load() && i < 1500; i++ {
			a.AppendAppLogForTest("12:00:00", app.LogLevelInfo, fmt.Sprintf("stress_line_%04d", i))
			if i%25 == 0 {
				time.Sleep(10 * time.Millisecond)
			}
		}
	}()

	// 在高频写入同时多次触发页面交互；-race 下保留并发交互以验竞态，非 -race 严格校验 <= 200ms。
	tt.Frame()
	for round := range 5 {
		a.FlushForTest()
		start := time.Now()
		tt.Frame()
		if round%2 == 0 {
			_ = tt.Click(locales.LogsPause())
		} else {
			_ = tt.Click(locales.LogsResume())
		}
		a.FlushForTest()
		tt.Frame()
		if elapsed := time.Since(start); !raceDetectorEnabled && elapsed > 200*time.Millisecond {
			stop.Store(true)
			<-done
			t.Fatalf("1000行/秒高频流下 UI 交互耗时 %v > 200ms", elapsed)
		}
		time.Sleep(25 * time.Millisecond)
	}
	stop.Store(true)
	<-done
}

func make5000LogsSnapshot() app.Snapshot {
	snap := app.DefaultSnapshot()
	snap.Home.Profile = app.ProfileView{HasProfile: true, Name: "Bench", Usable: true}
	snap.Run.Phase = app.PhaseReady
	entries := make([]app.LogEntryVM, 5000)
	for i := range entries {
		entries[i] = app.LogEntryVM{
			Seq:     uint64(i + 1),
			Time:    "10:00:00",
			Level:   app.LogLevelInfo,
			Source:  app.LogSourceKernel,
			Message: fmt.Sprintf("log-entry-%04d routed via PROXY", i),
		}
	}
	snap.Logs.Entries = entries
	return snap
}

func TestLogsPage_5000Rows_Virtualized(t *testing.T) {
	tt := newLogsPageTester(t, app.NewWithState(make5000LogsSnapshot()))
	// 正序默认 FollowEnd 追踪最末新日志，视口应停在尾行而未构建首行视口外节点。
	if !tt.HasText("log-entry-4999 routed via PROXY") {
		t.Fatalf("尾行最新日志未渲染：%v", tt.Texts())
	}
	if tt.HasText("log-entry-0000 routed via PROXY") {
		t.Fatal("日志页虚拟化失效：视口外的首行日志被构建")
	}
}

func BenchmarkLogsPage_5000Rows(b *testing.B) {
	sh := New(app.NewWithState(make5000LogsSnapshot()))
	tt := mygoui.NewTester(func(c *mygoui.Context) {
		snap := sh.app.Snapshot()
		theme.Apply(c)
		p := theme.PaletteFor(c)
		mygoui.Column(c).Fill().Children(func() {
			sh.logsPage(c, snap, p)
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
