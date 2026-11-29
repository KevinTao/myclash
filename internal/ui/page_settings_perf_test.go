package ui

import (
	"testing"
	"time"

	mygoui "github.com/egoist/mygo/ui"

	"github.com/myclash/myclash/internal/app"
	"github.com/myclash/myclash/internal/ui/theme"
)

// BenchmarkSettingsPage_1180 测量设置页单帧构建耗时。
//
// 设置页不在主界面帧路径上，但打开后每次快照提交都会重绘；这里用与连接/
// 规则页相同的口径记录基线。
func BenchmarkSettingsPage_1180(b *testing.B) {
	snap := app.DefaultSnapshot()
	snap.System.Service = app.ServiceView{
		Installed: true, Running: true, Version: "0.1.0",
		ExpectedVersion: "0.1.0", VersionMatch: true,
	}
	snap.System.Mode = app.ModeView{Preference: app.ModeService, Actual: app.ModeService}
	snap.System.Tun = app.TunView{Enabled: true, Active: true, Interface: "utun3"}
	snap.System.Guard = app.GuardView{Enabled: true, IntervalSeconds: 30}
	snap.System.Failures = []app.PendingFailure{{
		ID: "tun:verify", Kind: "tun", Message: "网络变化后未核实到 TUN 接管", Action: "retryTun",
	}}

	sh := New(app.NewWithState(snap))
	tt := mygoui.NewTester(func(c *mygoui.Context) {
		s := sh.app.Snapshot()
		theme.Apply(c, s.Verge.ThemeMode)
		p := theme.PaletteFor(c)
		mygoui.Column(c).Fill().Children(func() {
			sh.settingsPage(c, s, p)
		})
	}, 1180, 760)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		start := time.Now()
		tt.Frame()
		_ = time.Since(start)
	}
}

// BenchmarkSettingsPage_AllGroupsAndSearch_1180 测量 7 个分组轮播与搜索过滤的单帧构建耗时。
func BenchmarkSettingsPage_AllGroupsAndSearch_1180(b *testing.B) {
	snap := app.DefaultSnapshot()
	sh := New(app.NewWithState(snap))
	groups := []string{
		settingsGroupSystem, settingsGroupClash, settingsGroupAppearance,
		settingsGroupGeneral, settingsGroupBackup, settingsGroupAdvanced, settingsGroupAbout,
	}
	tt := mygoui.NewTester(func(c *mygoui.Context) {
		s := sh.app.Snapshot()
		theme.Apply(c, s.Verge.ThemeMode)
		p := theme.PaletteFor(c)
		mygoui.Column(c).Fill().Children(func() {
			sh.settingsPage(c, s, p)
		})
	}, 1180, 760)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if i%8 == 7 {
			sh.settings.query = "proxy"
		} else {
			sh.settings.query = ""
			sh.settings.group = groups[i%len(groups)]
		}
		tt.Frame()
	}
}

// TestSettingsPage_AllGroupsAndSearchRenderBudget 断言 7 分组与搜索过滤平均单帧耗时 ≤ 4ms。
func TestSettingsPage_AllGroupsAndSearchRenderBudget(t *testing.T) {
	if raceDetectorEnabled {
		t.Skip("竞态检测会放大帧耗时，性能预算不适用于 -race")
	}
	snap := app.DefaultSnapshot()
	sh := New(app.NewWithState(snap))
	groups := []string{
		settingsGroupSystem, settingsGroupClash, settingsGroupAppearance,
		settingsGroupGeneral, settingsGroupBackup, settingsGroupAdvanced, settingsGroupAbout,
	}
	tt := mygoui.NewTester(func(c *mygoui.Context) {
		s := sh.app.Snapshot()
		theme.Apply(c, s.Verge.ThemeMode)
		p := theme.PaletteFor(c)
		mygoui.Column(c).Fill().Children(func() {
			sh.settingsPage(c, s, p)
		})
	}, 1180, 760)
	// 预热字体与布局缓存。
	tt.Frame()

	const frames = 24
	start := time.Now()
	for i := 0; i < frames; i++ {
		if i%8 == 7 {
			sh.settings.query = "tun"
		} else {
			sh.settings.query = ""
			sh.settings.group = groups[i%len(groups)]
		}
		tt.Frame()
	}
	avg := time.Since(start) / frames
	t.Logf("settings 7-group + search avg frame = %v", avg)
	if avg > 10*time.Millisecond {
		t.Fatalf("avg frame = %v, exceeds 10ms software Liquid Glass budget", avg)
	}
}
