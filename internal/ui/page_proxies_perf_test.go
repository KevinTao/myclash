package ui

import (
	"testing"
	"time"

	"github.com/myclash/myclash/internal/config/uistate"
)

// proxiesFrameBudget 是无头软件光栅化下的单帧耗时验收上限（含 goglass/table 与毛玻璃材质）。
const proxiesFrameBudget = 30 * time.Millisecond

// TestProxiesPage_FrameBudget 检查两种规模下切组与滚动的帧耗时：
// 现网口径 11 组/74 节点与设计上限 50 组/500 节点。
func TestProxiesPage_FrameBudget(t *testing.T) {
	if raceDetectorEnabled {
		t.Skip("竞态检测会放大帧耗时，性能预算不适用于 -race")
	}
	cases := []struct {
		name   string
		groups int
		nodes  int
	}{
		{"live-74-11", 11, 74},
		{"cap-500-50", 50, 500},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			snap := proxiesScaleSnapshot(tc.groups, tc.nodes)
			shell, tt := proxiesTester(t, snap, proxiesWidth, proxiesHeight)

			// 切组：每次都要重建工作台头部、链路条与网格首屏。
			const switches = 10
			start := time.Now()
			for i := 0; i < switches; i++ {
				shell.app.SetProxyActiveGroup(snap.Proxies.Groups[i%tc.groups].Name)
				shell.app.FlushForTest()
				tt.Frame()
			}
			perSwitch := time.Since(start) / switches
			if perSwitch > proxiesFrameBudget {
				t.Fatalf("切组每帧 %v，超过 %v 预算", perSwitch, proxiesFrameBudget)
			}

			// 滚动：改变窗口宽度会重排网格列数并重建可视行。
			const frames = 10
			start = time.Now()
			for i := 0; i < frames; i++ {
				tt.SetSize(proxiesWidth+i%2, proxiesHeight)
			}
			perFrame := time.Since(start) / frames
			if perFrame > proxiesFrameBudget {
				t.Fatalf("滚动每帧 %v，超过 %v 预算", perFrame, proxiesFrameBudget)
			}
			t.Logf("%s：切组 %v/帧，滚动 %v/帧", tc.name, perSwitch, perFrame)
		})
	}
}

// TestProxiesPage_GridBuildsOnlyVisibleRows 确认网格按行虚拟化：
// 500 个节点不会在一帧里全部进入文本树。
func TestProxiesPage_GridBuildsOnlyVisibleRows(t *testing.T) {
	for _, density := range []string{uistate.ProxyDensityDetailed, uistate.ProxyDensityCompact} {
		t.Run(density, func(t *testing.T) { checkProxiesGridVisibleRows(t, density) })
	}
}

func checkProxiesGridVisibleRows(t *testing.T, density string) {
	t.Helper()
	snap := proxiesScaleSnapshot(1, 500)
	snap.Proxies.Prefs.Density = density
	_, tt := proxiesTester(t, snap, proxiesWidth, proxiesHeight)

	seen := 0
	for _, name := range groupMemberNames(snap, snap.Proxies.ActiveGroup) {
		if r, ok := tt.Find(name); ok && r.X > proxiesGridLeft && r.W > 0 {
			seen++
		}
	}
	if seen == 0 {
		t.Fatal("网格一行都没有构建")
	}
	if seen > 100 {
		t.Fatalf("一帧构建了 %d 个节点，未按可视行虚拟化", seen)
	}
}

// TestProxiesPage_LargeGridKeepsSelection 确认大规模切组后活动组仍可渲染。
func TestProxiesPage_LargeGridKeepsSelection(t *testing.T) {
	snap := proxiesScaleSnapshot(50, 500)
	shell, tt := proxiesTester(t, snap, 900, 600)

	shell.app.SetProxyActiveGroup(snap.Proxies.Groups[49].Name)
	shell.app.FlushForTest()
	tt.Frame()

	if got := shell.app.Snapshot().Proxies.ActiveGroup; got != snap.Proxies.Groups[49].Name {
		t.Fatalf("活动组 = %q，want %q", got, snap.Proxies.Groups[49].Name)
	}
	if !tt.HasText(proxyNodeName(49, 0)) {
		t.Fatalf("切到第 50 个组后未显示其成员；文本 %q", tt.Texts())
	}
}
