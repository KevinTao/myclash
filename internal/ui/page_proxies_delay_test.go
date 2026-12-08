package ui

import (
	"context"
	"sync"
	"testing"
	"time"

	mygoui "github.com/egoist/mygo/ui"

	"github.com/myclash/myclash/internal/app"
	"github.com/myclash/myclash/internal/mihomo/client"
	"github.com/myclash/myclash/locales"
)

// uiDelayClient 是 UI 测试用的测速客户端：记录请求，并允许指定名字在返回前
// 等待 gate 关闭，用来观察测速进行中的界面。
type uiDelayClient struct {
	mu       sync.Mutex
	delays   map[string]int
	calls    map[string]int
	gate     chan struct{}
	holdName string
}

// Proxies 实现内核客户端；UI 测速用例不使用代理表。
func (c *uiDelayClient) Proxies(context.Context) (map[string]client.Proxy, error) {
	return map[string]client.Proxy{}, nil
}

// Select 实现内核客户端；UI 测速用例不切换节点。
func (c *uiDelayClient) Select(context.Context, string, string) error { return nil }

// Delay 记录请求并在需要时等待 gate。
func (c *uiDelayClient) Delay(_ context.Context, name, _ string, _ int) (int, error) {
	c.mu.Lock()
	c.calls[name]++
	gate, hold := c.gate, c.holdName
	delay := c.delays[name]
	c.mu.Unlock()
	if gate != nil && hold == name {
		<-gate
	}
	return delay, nil
}

// hold 让指定名字的测速请求在返回前等待返回的 channel 关闭。
func (c *uiDelayClient) hold(name string) chan struct{} {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.gate = make(chan struct{})
	c.holdName = name
	return c.gate
}

// proxiesDelaySnapshot 构造「按延时」排序的单组快照：节点初始顺序已是
// 排序结果，便于断言测速期间界面不会自行重排。
func proxiesDelaySnapshot() app.Snapshot {
	snap := app.DefaultSnapshot()
	snap.Run.Phase = app.PhaseReady
	snap.Run.Mode = "rule"
	snap.Home.Profile = app.ProfileView{HasProfile: true, Name: "机场 A", Usable: true}
	snap.Proxies.Groups = []app.GroupView{{
		Name: "G", Type: "Selector", Now: "", Selectable: true,
		Nodes: []app.NodeView{
			{Name: "B", Delay: 50, Available: true, Protocol: "trojan"},
			{Name: "A", Delay: 100, Available: true, Protocol: "trojan"},
		},
		Stats: app.GroupStats{Total: 2, Available: 2, AverageDelay: 75},
	}}
	snap.Proxies.ActiveGroup = "G"
	snap.Proxies.Prefs = app.ProxiesPrefs{
		ActiveGroup: "G", Sort: "delay", Density: "detailed",
		Filter: "all", Scope: "group",
	}
	return snap
}

// assertGridOrder 断言这些节点名在网格/表格中按给定顺序排列（先上后下、同行先左后右）。
func assertGridOrder(t *testing.T, tt *mygoui.Tester, want ...string) {
	t.Helper()
	rects := make(map[string]mygoui.Rect, len(want))
	for _, name := range want {
		r, ok := tt.Find(name)
		if !ok || r.X <= proxiesGridLeft {
			t.Fatalf("网格缺少节点 %q；文本 %q", name, tt.Texts())
		}
		rects[name] = r
	}
	for i := 1; i < len(want); i++ {
		prev, cur := rects[want[i-1]], rects[want[i]]
		if prev.Y > cur.Y || (prev.Y == cur.Y && prev.X >= cur.X) {
			t.Fatalf("网格顺序不是 %v：%q (%0.1f,%0.1f)，%q (%0.1f,%0.1f)",
				want, want[i-1], prev.X, prev.Y, want[i], cur.X, cur.Y)
		}
	}
}

// waitProxiesProgress 驱动提交与绘制，直到测速进度满足条件。
func waitProxiesProgress(
	t *testing.T, shell *Shell, tt *mygoui.Tester, cond func(app.TestProgress) bool,
) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for {
		shell.app.FlushForTest()
		tt.Frame()
		if cond(shell.app.Snapshot().Proxies.Testing) {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("等待测速进度超时：%+v", shell.app.Snapshot().Proxies.Testing)
		}
		time.Sleep(2 * time.Millisecond)
	}
}

// TestProxiesPage_TestingStateShowsProgressAndMarksNodes 断言进行中的全部测速
// 在圆形按钮旁显示完成数与总数，同时禁用按钮并标记正在测速的节点。
func TestProxiesPage_TestingStateShowsProgressAndMarksNodes(t *testing.T) {
	snap := proxiesRichSnapshot()
	snap.Proxies.Testing = app.TestProgress{Testing: true, Done: 3, Total: 74}
	snap.Proxies.Groups[0].Nodes[1].Testing = true

	_, tt := proxiesTester(t, snap, proxiesWidth, proxiesHeight)

	label := locales.ProxiesTestAllProgress(3, 74)
	if !tt.HasText(label) {
		t.Fatalf("缺少测速进度 %q；文本 %q", label, tt.Texts())
	}
	info, ok := tt.AccessByRole(mygoui.RoleButton, label)
	if !ok {
		t.Fatalf("测速进度按钮不可达；文本 %q", tt.Texts())
	}
	if !info.Disabled || !info.Busy || info.Bounds.W <= 0 || info.Bounds.H <= 0 {
		t.Fatalf("测速进行中按钮应保持忙碌并禁用：%+v", info)
	}
	if !findInGrid(t, tt, locales.ProxiesTesting()) {
		t.Fatalf("测速中的节点没有测速状态；文本 %q", tt.Texts())
	}
}

// TestProxiesPage_TestAllProgressDisablesAndFreezesDelayOrder 驱动真实的全部
// 测速：进行中显示进度并禁用按钮，按延时排序的顺序在结果陆续返回时保持不变，
// 完成后才按新延时重排一次。
func TestProxiesPage_TestAllProgressDisablesAndFreezesDelayOrder(t *testing.T) {
	cli := &uiDelayClient{
		delays: map[string]int{"A": 10, "B": 60},
		calls:  map[string]int{},
	}
	gate := cli.hold("A")

	shell := New(app.NewWithState(proxiesDelaySnapshot()))
	shell.Navigate("/proxies")
	shell.app.SetKernel(nil, cli, 0)
	tt := mygoui.NewTester(shell.View, proxiesWidth, proxiesHeight)

	// 测速前顺序按旧延时：B(50) 在前。
	assertGridOrder(t, tt, "B", "A")

	if err := tt.Click(locales.ProxiesTestAll()); err != nil {
		t.Fatalf("点击全部测速: %v", err)
	}
	settleProxies(shell, tt)

	// A 的结果被挡住，只有 B 完成（50 → 60）：进度应为 1/2。
	waitProxiesProgress(t, shell, tt, func(p app.TestProgress) bool {
		return p.Testing && p.Done == 1 && p.Total == 2
	})
	label := locales.ProxiesTestAllProgress(1, 2)
	if !tt.HasText(label) {
		t.Fatalf("缺少测速进度 %q；文本 %q", label, tt.Texts())
	}
	if info, ok := tt.Access(label); !ok || !info.Disabled {
		t.Fatalf("测速进行中按钮未禁用：%+v", info)
	}
	// 若界面按新结果实时重排，A(10) 会跳到 B(60) 前面；这里必须保持冻结顺序。
	assertGridOrder(t, tt, "B", "A")
	if !findInGrid(t, tt, locales.ProxiesTesting()) {
		t.Fatalf("测速中的节点没有测速状态；文本 %q", tt.Texts())
	}

	close(gate)
	waitProxiesProgress(t, shell, tt, func(p app.TestProgress) bool {
		return !p.Testing && p.Done == 2 && p.Total == 2
	})
	settleProxies(shell, tt)

	// 结束后按新延时重排一次：A(10) 在前，按钮恢复可用。
	assertGridOrder(t, tt, "A", "B")
	info, ok := tt.Access(locales.ProxiesTestAll())
	if !ok {
		t.Fatalf("测速完成后找不到全部测速按钮；文本 %q", tt.Texts())
	}
	if info.Disabled {
		t.Fatalf("测速完成后按钮仍禁用：%+v", info)
	}
}

// Configs 实现内核客户端；UI 用例不关心 TUN 状态。
func (c *uiDelayClient) Configs(context.Context) (client.Configs, error) {
	return client.Configs{}, nil
}
