package ui

import (
	"strings"
	"testing"

	"github.com/myclash/myclash/internal/app"
)

func TestHomeProxyControl_ShowsHealthAndNavigatesToProxies(t *testing.T) {
	snap := layoutSnapshot()
	snap.Proxies.Online = 10
	snap.Proxies.Total = 12
	snap.Proxies.AverageDelay = 68

	shell := New(app.NewWithState(snap))
	tt := newTesterFor(t, shell, 1180, 760)

	want := "可用 10/12 · 68 ms"
	if !tt.HasText(want) {
		t.Fatalf("代理控制卡片缺少全局健康度 %q；当前文本 %q", want, tt.Texts())
	}
	if err := tt.Click(want); err != nil {
		t.Fatalf("点击节点健康度摘要失败: %v", err)
	}
	if got := shell.router.Path(); got != "/proxies" {
		t.Fatalf("点击健康度摘要应跳转到 /proxies，得到 %q", got)
	}
}

func TestHomeProxyControl_ShowsTestingProgress(t *testing.T) {
	snap := layoutSnapshot()
	snap.Proxies.Online = 10
	snap.Proxies.Total = 12
	snap.Proxies.Testing = app.TestProgress{Testing: true, Done: 4, Total: 12}

	tt := newTester(t, snap)
	if !tt.HasText("测速 4/12") {
		t.Fatalf("测速进行中应展示进度；当前文本 %q", tt.Texts())
	}
}

func TestHomeProxyControl_ShowsProtocolNestedTerminalAndChainBadge(t *testing.T) {
	snap := layoutSnapshot()
	snap.Proxies.Online = 10
	snap.Proxies.Total = 12
	snap.Proxies.AverageDelay = 68
	snap.NetDiag.LocalLocation = "上海"

	// 构造嵌套策略组 -> 链式落地节点（带协议标签与中转跳点）。
	groups := []app.GroupView{
		{
			Name: "🌍 国外流量", Type: "Selector", Selectable: true, Now: "♻️ 自动选择",
			Nodes: []app.NodeView{
				{Name: "♻️ 自动选择", Available: true, GroupType: "URLTest"},
			},
		},
		{
			Name: "♻️ 自动选择", Type: "URLTest", Now: "🇺🇸 洛杉矶落地",
			Nodes: []app.NodeView{
				{Name: "🇭🇰 香港中转", Delay: 24, Available: true, Protocol: "ss"},
				{Name: "🇺🇸 洛杉矶落地", Delay: 128, Available: true, Protocol: "hy2"},
			},
		},
	}
	snap.Proxies.Groups = groups
	snap.Proxies.AllGroups = groups
	snap.Proxies.ActiveGroup = "🌍 国外流量"
	snap.Proxies.RouteNodes = map[string]app.ProxyRouteNode{
		"🇺🇸 洛杉矶落地": {DialerProxy: "🇭🇰 香港中转"},
		"🇭🇰 香港中转":  {},
	}

	for _, size := range [][2]int{{1180, 760}, {900, 600}, {760, 640}} {
		shell := New(app.NewWithState(snap))
		tt := newTesterFor(t, shell, size[0], size[1])
		checkLayout(t, tt, float32(size[0]), float32(size[1]), []string{
			"代理控制",
			"可用 10/12 · 68 ms",
			"代理链路",
			"代理组：🌍 国外流量",
			"› ♻️ 自动选择",
			"链·2跳",
			"本地",
			"上海",
			"🇭🇰 香港中转",
			"入口 · ss",
			"24 ms",
			"🇺🇸 洛杉矶落地",
			"落地 · hy2",
			"128 ms",
		})
	}
}

func TestHomeRouteCard_DirectModeAndHopClickOpensPopover(t *testing.T) {
	// 直连模式应显示 本地 -> 直连。
	directSnap := layoutSnapshot()
	directSnap.Run.Mode = "direct"
	directSnap.NetDiag.LocalLocation = "北京"
	ttDirect := newTester(t, directSnap)
	for _, want := range []string{"代理链路", "本地", "北京", "DIRECT"} {
		if !ttDirect.HasText(want) {
			t.Fatalf("直连模式代理链路缺少 %q；当前文本 %q", want, ttDirect.Texts())
		}
	}

	// 点击链路中的代理节点应展开「切换节点」浮层。
	snap := layoutSnapshot()
	shell := New(app.NewWithState(snap))
	tt := newTesterFor(t, shell, 1180, 760)
	if err := tt.Click("🇭🇰 香港 01 · IPLC"); err != nil {
		t.Fatalf("点击链路节点失败: %v", err)
	}
	if !shell.homeNodePopoverOpen {
		t.Fatal("点击代理链路中的代理节点应打开节点选择浮层")
	}
}

func TestHomeRouteCard_CustomChainUsesRealHopNamesInsteadOfChainName(t *testing.T) {
	snap := layoutSnapshot()
	snap.NetDiag.LocalLocation = "深圳"
	groups := []app.GroupView{
		{
			Name: "🚀 节点选择", Type: "Selector", Selectable: true, Now: "办公专线",
			Nodes: []app.NodeView{
				{Name: "🇭🇰 香港入口", Delay: 18, Available: true, Protocol: "ss"},
				{Name: "🇯🇵 东京中转", Delay: 56, Available: true, Protocol: "vless"},
				{Name: "🇺🇸 洛杉矶出口", Delay: 160, Available: true, Protocol: "hy2"},
				{Name: "办公专线", Delay: 132, Available: true, Protocol: "hy2"},
			},
		},
	}
	snap.Proxies.Groups = groups
	snap.Proxies.AllGroups = groups
	snap.Proxies.ActiveGroup = "🚀 节点选择"
	snap.Proxies.RouteNodes = map[string]app.ProxyRouteNode{
		"办公专线": {DialerProxy: "🇯🇵 东京中转 [办公专线 #1]", GeoName: "🇺🇸 洛杉矶出口"},
		"🇯🇵 东京中转 [办公专线 #1]": {DialerProxy: "🇭🇰 香港入口", GeoName: "🇯🇵 东京中转"},
		"🇭🇰 香港入口":           {},
	}

	tt := newTester(t, snap)
	for _, want := range []string{
		"代理链路",
		"链·3跳",
		"本地",
		"深圳",
		"🇭🇰 香港入口",
		"入口 · ss",
		"18 ms",
		"🇯🇵 东京中转",
		"中转 · vless",
		"56 ms",
		"🇺🇸 洛杉矶出口",
		"落地 · hy2",
		"132 ms",
	} {
		if !tt.HasText(want) {
			t.Fatalf("自定义链式节点应展示真实跳点 %q；当前文本 %q", want, tt.Texts())
		}
	}
	if tt.HasText("办公专线") {
		t.Fatalf("链路出口不应显示自定义链名 %q；当前文本 %q", "办公专线", tt.Texts())
	}
	if tt.HasText("🇯🇵 东京中转 [办公专线 #1]") {
		t.Fatalf("中间跳点不应显示内部克隆名；当前文本 %q", tt.Texts())
	}
}

func TestResolveHomeActiveRoute_HandlesCyclesAndMultiHop(t *testing.T) {
	snap := app.DefaultSnapshot()
	groups := []app.GroupView{
		{
			Name: "组A", Type: "Selector", Now: "组B",
			Nodes: []app.NodeView{{Name: "组B", GroupType: "Selector"}},
		},
		{
			Name: "组B", Type: "Selector", Now: "组A",
			Nodes: []app.NodeView{{Name: "组A", GroupType: "Selector"}},
		},
	}
	snap.Proxies.AllGroups = groups

	cycle := resolveHomeActiveRoute(snap, groups[0], "组B")
	if !cycle.Loop || cycle.HasTerminal {
		t.Fatalf("循环策略组应终止并标记 Loop，得到 %+v", cycle)
	}

	// 三跳链式（含 dialer-proxy 指向策略组）。
	chainGroups := []app.GroupView{
		{
			Name: "入口组", Type: "Selector", Now: "🇭🇰 香港接入",
			Nodes: []app.NodeView{{Name: "🇭🇰 香港接入", Available: true, Delay: 20, Protocol: "ss"}},
		},
		{
			Name: "主出口", Type: "Selector", Now: "🇺🇸 洛杉矶落地",
			Nodes: []app.NodeView{{Name: "🇺🇸 洛杉矶落地", Available: true, Delay: 150, Protocol: "vless"}},
		},
	}
	snap.Proxies.AllGroups = chainGroups
	snap.Proxies.RouteNodes = map[string]app.ProxyRouteNode{
		"🇺🇸 洛杉矶落地": {DialerProxy: "🇯🇵 东京中转"},
		"🇯🇵 东京中转":  {DialerProxy: "入口组"},
		"🇭🇰 香港接入":  {},
	}

	route := resolveHomeActiveRoute(snap, chainGroups[1], "🇺🇸 洛杉矶落地")
	if !route.HasTerminal || route.Terminal.Protocol != "vless" {
		t.Fatalf("应解析到终端节点及协议，得到 %+v", route)
	}
	gotPath := strings.Join(route.RelayHops, " → ")
	wantPath := "🇭🇰 香港接入 → 🇯🇵 东京中转 → 🇺🇸 洛杉矶落地"
	if gotPath != wantPath {
		t.Fatalf("链式跳点顺序不符：want %q, got %q", wantPath, gotPath)
	}
	tip := homeActiveRouteTooltip("主出口", "🇺🇸 洛杉矶落地", route)
	if !strings.Contains(tip, wantPath) || !strings.Contains(tip, "vless") {
		t.Fatalf("提示文案缺少完整路径或协议：%q", tip)
	}
}
