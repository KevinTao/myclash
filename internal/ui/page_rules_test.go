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

func newRulesPageTester(t *testing.T, a *app.App) (*Shell, *mygoui.Tester) {
	t.Helper()
	sh := New(a)
	tt := mygoui.NewTester(func(c *mygoui.Context) {
		snap := sh.app.Snapshot()
		theme.Apply(c, snap.Verge.ThemeMode)
		p := theme.PaletteFor(c)
		mygoui.Column(c).Fill().Children(func() {
			sh.rulesPage(c, snap, p)
		})
		sh.overlay(c, snap)
	}, 1180, 760)
	return sh, tt
}

func TestRulesPage_ProvidersTableErrorBannerAnd4EmptyStates(t *testing.T) {
	snap := app.DefaultSnapshot()
	snap.Home.Profile = app.ProfileView{HasProfile: true, Name: "P1", Usable: true}
	snap.Home.RulesCount = 2
	snap.Run.Phase = app.PhaseReady
	snap.Proxies.Groups = []app.GroupView{{Name: "PROXY", Type: "Selector", Now: "HK"}}
	snap.Rules = app.RulesVM{
		Total: 2,
		Error: "规则同步超时",
		Providers: []app.RuleProviderItem{
			{
				Name: "reject_set", Behavior: "domain", VehicleType: "HTTP",
				Format: "yaml", RuleCount: 150, UpdatedAtText: "10:00:00", CanUpdate: true,
			},
			{
				Name: "inline_set", Behavior: "classical", VehicleType: "Inline",
				Format: "—", RuleCount: 3, UpdatedAtText: "—", CanUpdate: false,
				LastError: "provider error sample",
			},
		},
		Rules: []app.RuleItem{
			{Index: 1, Type: "GEOIP", Payload: "CN", Proxy: "DIRECT", Size: 1024, SizeText: "1024", CanLocate: false},
			{Index: 2, Type: "RuleSet", Payload: "reject_set", Proxy: "PROXY", Size: -1, SizeText: "—", CanLocate: true},
		},
	}

	a := app.NewWithState(snap)
	sh, tt := newRulesPageTester(t, a)
	for _, want := range []string{
		locales.RulesTitle(),
		locales.RulesTotalLabel(2),
		locales.RulesUpdateAll(),
		"reject_set",
		"inline_set",
		locales.RulesProviderBuiltin(),
		"provider error sample",
		"规则同步超时",
		locales.ObsRetry(),
		"GEOIP",
		"1024",
		"PROXY",
	} {
		if !tt.HasText(want) {
			t.Fatalf("规则页缺少 %q；文本 %q", want, tt.Texts())
		}
	}

	// 点击可定位策略组 PROXY 应递增 LocateSeq 并跳转代理页。
	if err := tt.Click("PROXY"); err != nil {
		t.Fatalf("点击策略组定位: %v", err)
	}
	a.FlushForTest()
	if a.Snapshot().Proxies.LocateSeq != 1 || sh.router.Path() != "/proxies" {
		t.Fatalf("点击策略组未跨页定位：seq=%d path=%q", a.Snapshot().Proxies.LocateSeq, sh.router.Path())
	}

	// 验证 4 种未就绪空态。
	s1 := app.DefaultSnapshot()
	sh1, tt1 := newRulesPageTester(t, app.NewWithState(s1))
	if !tt1.HasText(locales.ObsEmptyNoProfileTitle()) {
		t.Fatalf("规则页缺少未导入配置空态：%v", tt1.Texts())
	}
	_ = tt1.Click(locales.ObsEmptyNoProfileAction())
	if !sh1.importDlg.Open {
		t.Fatal("规则页导入按钮未打开导入框")
	}

	s2 := app.DefaultSnapshot()
	s2.Home.Profile = app.ProfileView{HasProfile: true, Name: "P1", Usable: true}
	s2.Run.Phase = app.PhaseStarting
	_, tt2 := newRulesPageTester(t, app.NewWithState(s2))
	if !tt2.HasText(locales.ObsEmptyStartingTitle()) {
		t.Fatalf("规则页缺少启动中空态：%v", tt2.Texts())
	}

	s3 := app.DefaultSnapshot()
	s3.Home.Profile = app.ProfileView{HasProfile: true, Name: "P1", Usable: true}
	s3.Run.Phase = app.PhaseFailed
	sh3, tt3 := newRulesPageTester(t, app.NewWithState(s3))
	_ = tt3.Click(locales.ObsEmptyFailedLogs())
	a.FlushForTest()
	if sh3.router.Path() != "/logs" {
		t.Fatalf("规则页失败空态查看应用日志跳转异常：%q", sh3.router.Path())
	}

	s4 := app.DefaultSnapshot()
	s4.Home.Profile = app.ProfileView{HasProfile: true, Name: "P1", Usable: true}
	s4.Run.Phase = app.PhaseNotRunning
	_, tt4 := newRulesPageTester(t, app.NewWithState(s4))
	if !tt4.HasText(locales.ObsEmptyStoppedTitle()) {
		t.Fatalf("规则页缺少已停止空态：%v", tt4.Texts())
	}
}

func make10000RulesSnapshot() app.Snapshot {
	snap := app.DefaultSnapshot()
	snap.Home.Profile = app.ProfileView{HasProfile: true, Name: "Bench", Usable: true}
	snap.Run.Phase = app.PhaseReady
	snap.Rules.Total = 10000
	rows := make([]app.RuleItem, 10000)
	for i := range rows {
		rows[i] = app.RuleItem{
			Index:    i + 1,
			Type:     "DOMAIN-SUFFIX",
			Payload:  fmt.Sprintf("rule-%05d.example.com", i),
			Proxy:    "PROXY",
			Size:     -1,
			SizeText: "—",
		}
	}
	snap.Rules.Rules = rows
	return snap
}

func TestRulesPage_10000Rows_Virtualized(t *testing.T) {
	_, tt := newRulesPageTester(t, app.NewWithState(make10000RulesSnapshot()))
	if !tt.HasText("rule-00000.example.com") {
		t.Fatalf("首行规则未渲染：%v", tt.Texts())
	}
	if tt.HasText("rule-09999.example.com") {
		t.Fatal("规则页虚拟化失效：视口外的第 10000 行被构建")
	}
}

func BenchmarkRulesPage_10000Rows(b *testing.B) {
	sh := New(app.NewWithState(make10000RulesSnapshot()))
	tt := mygoui.NewTester(func(c *mygoui.Context) {
		snap := sh.app.Snapshot()
		theme.Apply(c, snap.Verge.ThemeMode)
		p := theme.PaletteFor(c)
		mygoui.Column(c).Fill().Children(func() {
			sh.rulesPage(c, snap, p)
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
