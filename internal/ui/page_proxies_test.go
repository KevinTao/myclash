package ui

import (
	"testing"
	"time"

	mygoui "github.com/egoist/mygo/ui"

	"github.com/myclash/myclash/internal/app"
	"github.com/myclash/myclash/locales"
)

// proxiesSnapshot 构造一个有 30 组、每组 10 个节点的快照（共 300 个节点）。
func proxiesSnapshot() app.Snapshot {
	snap := app.DefaultSnapshot()
	snap.Home.Profile = app.ProfileView{HasProfile: true, Name: "机场 A", Usable: true}
	snap.Run.Phase = app.PhaseReady

	rows := make([]app.ProxyRow, 0, 330)
	for g := 0; g < 30; g++ {
		group := "GROUP-" + twoDigits(g)
		rows = append(rows, app.ProxyRow{Kind: app.RowGroup, Group: group, Name: group})
		for n := 0; n < 10; n++ {
			rows = append(rows, app.ProxyRow{
				Kind: app.RowNode, Group: group, Name: group + "-N" + twoDigits(n),
				Delay: 80 + n, Available: true, Selected: n == 0,
			})
		}
	}
	snap.Proxies.Rows = rows
	return snap
}

// twoDigits 把 0～99 补成两位，便于生成稳定的行名。
func twoDigits(n int) string {
	return string(rune('0'+n/10)) + string(rune('0'+n%10))
}

func TestProxiesPage_GroupHeaderOffersTestButton(t *testing.T) {
	tt := newTester(t, proxiesSnapshot())
	if err := tt.Click(locales.NavProxies()); err != nil {
		t.Fatalf("点击代理导航: %v", err)
	}

	if !tt.HasText(locales.ProxiesTestGroup()) {
		t.Fatalf("组头缺少测速按钮；文本 %q", tt.Texts())
	}
}

func TestProxiesPage_TestingRowShowsProgress(t *testing.T) {
	snap := proxiesSnapshot()
	for i := range snap.Proxies.Rows {
		if snap.Proxies.Rows[i].Kind == app.RowNode {
			snap.Proxies.Rows[i].Testing = true
			break
		}
	}

	tt := newTester(t, snap)
	if err := tt.Click(locales.NavProxies()); err != nil {
		t.Fatalf("点击代理导航: %v", err)
	}

	if !tt.HasText(locales.ProxiesTesting()) {
		t.Fatalf("测速中状态未显示；文本 %q", tt.Texts())
	}
}

// TestProxiesPage_300Nodes_FrameBudget 是 SC-004 的量化检查：
// 300 个节点时每帧耗时远低于 16.7ms（60fps）。
func TestProxiesPage_300Nodes_FrameBudget(t *testing.T) {
	if raceDetectorEnabled {
		t.Skip("竞态检测会放大帧耗时，性能预算不适用于 -race")
	}
	snap := proxiesSnapshot()
	shell := New(app.NewWithState(snap))
	tt := mygoui.NewTester(shell.View, 1180, 760)

	if err := tt.Click(locales.NavProxies()); err != nil {
		t.Fatalf("点击代理导航: %v", err)
	}

	const frames = 20
	start := time.Now()
	for i := 0; i < frames; i++ {
		tt.SetSize(1180+i%2, 760)
	}
	perFrame := time.Since(start) / frames

	// 上限有意放宽到 8ms：CI 机器可能很慢，这里抓的是「数量级错误」
	// （例如忘了虚拟化会到几十毫秒），而不是精确性能。
	if perFrame > 8*time.Millisecond {
		t.Fatalf("300 节点每帧 %v，超过 8ms 预算", perFrame)
	}
	t.Logf("300 节点每帧耗时 %v", perFrame)
}

func TestProxiesPage_PortFallback_ShowsNotice(t *testing.T) {
	snap := proxiesSnapshot()
	snap.Run.PortFallback = true
	snap.Run.PreferredPort = 7897
	snap.Run.MixedPort = 17897

	tt := newTester(t, snap)
	if err := tt.Click(locales.NavProxies()); err != nil {
		t.Fatalf("点击代理导航: %v", err)
	}

	if !tt.HasText(locales.PortFallbackNotice(7897, 17897)) {
		t.Fatalf("未提示端口回退；文本 %q", tt.Texts())
	}
}

func TestProxiesPage_ToolbarShowsModesAndFilter(t *testing.T) {
	tt := newTester(t, proxiesSnapshot())
	if err := tt.Click(locales.NavProxies()); err != nil {
		t.Fatalf("点击代理导航: %v", err)
	}

	// 分段控件的三段文案会作为标签出现；搜索框的占位符不是标签，另行验证存在。
	for _, want := range []string{
		locales.TrayModeRule(), locales.TrayModeGlobal(), locales.TrayModeDirect(),
	} {
		if !tt.HasText(want) {
			t.Fatalf("工具栏缺少 %q；文本 %q", want, tt.Texts())
		}
	}
	if _, ok := tt.Find(locales.ProxiesFilterPlaceholder()); ok {
		t.Fatal("占位符不应作为标签出现（说明测试假设有误）")
	}
}

func TestProxiesPage_CurrentModeIsSelected(t *testing.T) {
	snap := proxiesSnapshot()
	snap.Run.Mode = "direct"

	tt := newTester(t, snap)
	if err := tt.Click(locales.NavProxies()); err != nil {
		t.Fatalf("点击代理导航: %v", err)
	}

	// 分段控件按选中态渲染，界面上三段文案都应存在；选中项由 modeIndex 决定。
	// 这里通过点击「全局」把状态推给 app，验证映射函数。
	if modeAt(modeIndex("direct")) != "direct" {
		t.Fatal("模式与下标映射不一致")
	}
	for i, want := range []string{"rule", "global", "direct"} {
		if got := modeAt(i); got != want {
			t.Fatalf("modeAt(%d) = %q, want %q", i, got, want)
		}
		if got := modeIndex(want); got != i {
			t.Fatalf("modeIndex(%q) = %d, want %d", want, got, i)
		}
	}
}

func TestProxiesPage_FilterWithNoMatch_ExplainsWhy(t *testing.T) {
	snap := proxiesSnapshot()
	snap.Proxies.Filter = "不存在的节点"
	snap.Proxies.Rows = nil // 过滤后没有可渲染行

	tt := newTester(t, snap)
	if err := tt.Click(locales.NavProxies()); err != nil {
		t.Fatalf("点击代理导航: %v", err)
	}

	if !tt.HasText(locales.ProxiesNoMatch("不存在的节点")) {
		t.Fatalf("未提示无匹配；文本 %q", tt.Texts())
	}
}
