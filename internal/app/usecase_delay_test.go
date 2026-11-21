package app

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/myclash/myclash/internal/config/uistate"
	"github.com/myclash/myclash/internal/mihomo/client"
)

func TestTestNode_UpdatesOnlyThatRow(t *testing.T) {
	t.Parallel()

	a := New()
	a.schedule = func(*App) {}
	cli := &delayKernelClient{
		fakeKernelClient: fakeKernelClient{proxies: sampleProxies()},
		delays:           map[string]int{"HK 01": 55},
	}
	a.SetKernel(&fakeEngine{}, cli, 7897)

	published := make(chan struct{}, 32)
	a.onPublish = func() { published <- struct{}{} }

	a.StartKernel([]byte("proxies: []\n"))
	<-published
	<-published
	a.flush()

	a.TestNode("GLOBAL", "HK 01")

	// 并行跑全套时应给足等待时间；这里等的是条件而不是墙钟行为。
	deadline := time.Now().Add(15 * time.Second)
	for {
		a.flush()
		got := map[string]int{}
		for _, g := range a.Snapshot().Proxies.Groups {
			for _, n := range g.Nodes {
				if n.Delay > 0 {
					got[n.Name] = n.Delay
				}
			}
		}
		if got["HK 01"] == 55 {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("单节点测速未生效：%v", got)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// gatedDelayClient 是可控制返回时机的测速客户端：记录每个名字的请求次数与
// 并发峰值，可让全部请求或指定名字在返回前等待 gate 关闭。
type gatedDelayClient struct {
	fakeKernelClient

	mu       sync.Mutex
	requests map[string]int
	active   int
	peak     int
	gate     chan struct{}
	holdName string
	delays   map[string]int
	fail     map[string]bool
}

// newGatedDelayClient 用给定代理表构造测速客户端。
func newGatedDelayClient(proxies map[string]client.Proxy) *gatedDelayClient {
	return &gatedDelayClient{
		fakeKernelClient: fakeKernelClient{proxies: proxies},
		requests:         map[string]int{},
		delays:           map[string]int{},
		fail:             map[string]bool{},
	}
}

// Delay 记录请求并按 gate 与失败表返回结果。
func (g *gatedDelayClient) Delay(_ context.Context, name, _ string, _ int) (int, error) {
	g.mu.Lock()
	g.requests[name]++
	g.active++
	g.peak = max(g.peak, g.active)
	gate := g.gate
	wait := gate != nil && (g.holdName == "" || g.holdName == name)
	delay, fail := g.delays[name], g.fail[name]
	g.mu.Unlock()

	if wait {
		<-gate
	}

	g.mu.Lock()
	g.active--
	g.mu.Unlock()

	if fail {
		return 0, errors.New("timeout")
	}
	return delay, nil
}

// requestTotal 返回已发起的测速请求总数。
func (g *gatedDelayClient) requestTotal() int {
	g.mu.Lock()
	defer g.mu.Unlock()
	total := 0
	for _, n := range g.requests {
		total += n
	}
	return total
}

// requestsByName 返回按名字统计的请求次数。
func (g *gatedDelayClient) requestsByName() map[string]int {
	g.mu.Lock()
	defer g.mu.Unlock()
	out := make(map[string]int, len(g.requests))
	for name, n := range g.requests {
		out[name] = n
	}
	return out
}

// peakConcurrency 返回观察到的并发峰值。
func (g *gatedDelayClient) peakConcurrency() int {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.peak
}

// hold 让全部请求（name 为空）或指定名字的请求在返回前等待同一个 gate。
func (g *gatedDelayClient) hold(name string) chan struct{} {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.gate = make(chan struct{})
	g.holdName = name
	return g.gate
}

// delaySnapshotOf 把策略组包成就绪快照，供视图命令使用。
func delaySnapshotOf(groups []GroupView, prefs ProxiesPrefs) Snapshot {
	snap := DefaultSnapshot()
	snap.Run.Phase = PhaseReady
	snap.Proxies.Groups = groups
	snap.Proxies.Prefs = prefs
	if len(groups) > 0 {
		snap.Proxies.ActiveGroup = groups[0].Name
		snap.Proxies.Prefs.ActiveGroup = groups[0].Name
	}
	return snap
}

// testDelayFor 返回与名字绑定的固定延时，便于断言结果扇出。
func testDelayFor(name string) int { return 40 + len(name)%60 }

// newDelayTestApp 建一个带快照与假测速客户端的应用，不启动内核。
func newDelayTestApp(snap Snapshot, cli *gatedDelayClient) *App {
	a := NewWithState(snap)
	a.schedule = func(*App) {}
	a.SetKernel(nil, cli, 0)
	return a
}

// waitFor 轮询条件，直到成立或超时。
func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for {
		if cond() {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("等待超时：%s", what)
		}
		time.Sleep(2 * time.Millisecond)
	}
}

func TestTestAll_DedupesUniqueNodesAndDrivesProgress(t *testing.T) {
	t.Parallel()

	f := loadLargeFixture(t)
	proxies := fixtureProxies(f)
	const infoNode = "剩余流量：100 GB"
	proxies[infoNode] = client.Proxy{Type: "Shadowsocks"}
	for _, group := range []string{"🚀 代理", "🤖 AI 服务"} {
		p := proxies[group]
		p.All = append(p.All, infoNode)
		proxies[group] = p
	}
	groups, _ := groupViews(proxies)

	cli := newGatedDelayClient(proxies)
	for _, g := range groups {
		for _, n := range g.Nodes {
			cli.delays[n.Name] = testDelayFor(n.Name)
		}
	}
	const heldNode = "🇭🇰 香港 01"
	gate := cli.hold(heldNode)

	a := newDelayTestApp(delaySnapshotOf(groups, defaultProxiesPrefs()), cli)
	a.TestAll()

	// 除被挡住的那个节点外其余都已完成：进度应停在 Total-1 且仍在进行中。
	waitSnapshot(t, a, func(s Snapshot) bool {
		p := s.Proxies.Testing
		return p.Testing && p.Done == p.Total-1
	})
	mid := a.Snapshot()
	if mid.Proxies.Testing.Total != 75 {
		t.Fatalf("唯一节点总数 = %d，want 75（74 个节点 + 订阅信息节点）",
			mid.Proxies.Testing.Total)
	}
	if !groupNodeTesting(mid.Proxies.Groups, heldNode) {
		t.Fatalf("测速中的节点未在所有组标记：%q", heldNode)
	}
	if got := countGroupNode(mid.Proxies.Groups, heldNode); got < 2 {
		t.Fatalf("夹具中 %q 应出现在多个组，实际 %d 个", heldNode, got)
	}

	close(gate)
	waitSnapshot(t, a, func(s Snapshot) bool {
		p := s.Proxies.Testing
		return !p.Testing && p.Done == 75 && p.Total == 75
	})
	final := a.Snapshot()

	// 请求数等于唯一节点数，且每个名字只请求一次；组名不参与测速。
	byName := cli.requestsByName()
	if got := cli.requestTotal(); got != 75 {
		t.Fatalf("测速请求数 = %d，want 75；按名字 %v", got, byName)
	}
	for name := range byName {
		if groupNamed(final.Proxies.Groups, name) {
			t.Fatalf("组名 %q 被当作节点测速", name)
		}
	}
	if got := byName[infoNode]; got != 1 {
		t.Fatalf("订阅信息节点测速次数 = %d，want 1", got)
	}

	// 跨组一致性：同名节点的延时与可用状态在每组都相同。
	seen := map[string]struct {
		delay     int
		available bool
	}{}
	for _, g := range final.Proxies.Groups {
		for _, n := range g.Nodes {
			if n.GroupType != "" {
				continue
			}
			wantDelay := testDelayFor(n.Name)
			if n.Delay != wantDelay || !n.Available || n.Testing {
				t.Fatalf("组 %q 节点 %q = (%d, %v, testing=%v)，want (%d, true, false)",
					g.Name, n.Name, n.Delay, n.Available, n.Testing, wantDelay)
			}
			if prev, ok := seen[n.Name]; ok && (prev.delay != n.Delay ||
				prev.available != n.Available) {
				t.Fatalf("节点 %q 跨组结果不一致：%+v vs (%d,%v)",
					n.Name, prev, n.Delay, n.Available)
			}
			seen[n.Name] = struct {
				delay     int
				available bool
			}{n.Delay, n.Available}
		}
	}
}

func TestTestAll_FailureDoesNotAbortAndFansOut(t *testing.T) {
	t.Parallel()

	const shared = "共享节点"
	groups := []GroupView{
		{Name: "A", Type: "Selector", Now: shared, Nodes: []NodeView{
			{Name: shared, Available: true},
			{Name: "B", Available: true},
		}, Selectable: true},
		{Name: "B 组", Type: "Selector", Now: shared, Nodes: []NodeView{
			{Name: shared, Available: true},
			{Name: "C", Available: true},
		}, Selectable: true},
	}
	cli := newGatedDelayClient(map[string]client.Proxy{})
	cli.fail[shared] = true
	cli.delays["B"] = 60
	cli.delays["C"] = 90

	a := newDelayTestApp(delaySnapshotOf(groups, defaultProxiesPrefs()), cli)
	a.TestAll()

	waitSnapshot(t, a, func(s Snapshot) bool {
		p := s.Proxies.Testing
		return !p.Testing && p.Done == 3 && p.Total == 3
	})
	snap := a.Snapshot()

	// 失败节点按不可用记录，且在两个组里一致；其余节点照常写回。
	sharedSeen := 0
	for _, g := range snap.Proxies.Groups {
		for _, n := range g.Nodes {
			switch n.Name {
			case shared:
				sharedSeen++
				if n.Delay != 0 || n.Available || n.Testing {
					t.Fatalf("失败节点 %q 状态 = (%d, %v, testing=%v)",
						n.Name, n.Delay, n.Available, n.Testing)
				}
			case "B":
				if n.Delay != 60 || !n.Available {
					t.Fatalf("节点 B = (%d, %v)，want (60, true)", n.Delay, n.Available)
				}
			case "C":
				if n.Delay != 90 || !n.Available {
					t.Fatalf("节点 C = (%d, %v)，want (90, true)", n.Delay, n.Available)
				}
			}
		}
	}
	if sharedSeen != 2 {
		t.Fatalf("共享节点出现 %d 次，want 2", sharedSeen)
	}
	if got := cli.requestTotal(); got != 3 {
		t.Fatalf("测速请求数 = %d，want 3（共享节点只测一次）", got)
	}
}

func TestTestAll_CapsGlobalConcurrencyAtEight(t *testing.T) {
	t.Parallel()

	nodes := make([]NodeView, 0, 20)
	for i := range 20 {
		nodes = append(nodes, NodeView{Name: "N" + string(rune('A'+i)), Available: true})
	}
	groups := []GroupView{{Name: "G", Type: "Selector", Now: nodes[0].Name,
		Nodes: nodes, Selectable: true}}
	cli := newGatedDelayClient(map[string]client.Proxy{})
	gate := cli.hold("")

	a := newDelayTestApp(delaySnapshotOf(groups, defaultProxiesPrefs()), cli)
	a.TestAll()

	// 全部请求都被挡住时，只有并发上限个请求能启动。
	waitFor(t, "并发达到上限", func() bool {
		return cli.peakConcurrency() == delayConcurrency &&
			cli.requestTotal() == delayConcurrency
	})
	time.Sleep(20 * time.Millisecond)
	peak := cli.peakConcurrency()
	if peak != delayConcurrency {
		t.Fatalf("并发峰值 = %d，want %d", peak, delayConcurrency)
	}
	if got := cli.requestTotal(); got != delayConcurrency {
		t.Fatalf("阻塞期间请求数 = %d，want %d", got, delayConcurrency)
	}

	close(gate)
	waitSnapshot(t, a, func(s Snapshot) bool {
		p := s.Proxies.Testing
		return !p.Testing && p.Done == 20
	})
	if got := cli.requestTotal(); got != 20 {
		t.Fatalf("总请求数 = %d，want 20", got)
	}
	if peak := cli.peakConcurrency(); peak != delayConcurrency {
		t.Fatalf("结束后并发峰值 = %d，want %d", peak, delayConcurrency)
	}
}

func TestTestAll_FreezesDelayOrderWhileTesting(t *testing.T) {
	t.Parallel()

	groups := []GroupView{{Name: "G", Type: "Selector", Now: "A", Nodes: []NodeView{
		{Name: "A", Delay: 100, Available: true},
		{Name: "B", Delay: 50, Available: true},
	}, Selectable: true}}
	prefs := defaultProxiesPrefs()
	prefs.Sort = uistate.ProxySortDelay

	cli := newGatedDelayClient(map[string]client.Proxy{})
	cli.delays["A"] = 10
	cli.delays["B"] = 60
	gate := cli.hold("A")

	a := newDelayTestApp(delaySnapshotOf(groups, prefs), cli)
	a.TestAll()

	// B 的新结果先到（50 → 60）；若实时重排，A（10）会先返回结果跳到第一。
	waitSnapshot(t, a, func(s Snapshot) bool {
		p := s.Proxies.Testing
		return p.Testing && p.Done == 1
	})
	mid := a.Snapshot().Proxies.Groups[0]
	if got := nodeNames(mid.Nodes); len(got) != 2 || got[0] != "B" || got[1] != "A" {
		t.Fatalf("测速中顺序 = %v，want [B A]（冻结测速前顺序）", got)
	}

	close(gate)
	waitSnapshot(t, a, func(s Snapshot) bool {
		p := s.Proxies.Testing
		return !p.Testing && p.Done == 2
	})
	final := a.Snapshot().Proxies.Groups[0]
	if got := nodeNames(final.Nodes); len(got) != 2 || got[0] != "A" || got[1] != "B" {
		t.Fatalf("测速结束后顺序 = %v，want [A B]（按新延时重排一次）", got)
	}
}

// nodeNames 返回成员名，便于断言顺序。
func nodeNames(nodes []NodeView) []string {
	out := make([]string, 0, len(nodes))
	for _, n := range nodes {
		out = append(out, n.Name)
	}
	return out
}

// groupNodeTesting 报告名字为 name 的成员是否在所有出现它的组里都标记为测速中。
func groupNodeTesting(groups []GroupView, name string) bool {
	found := false
	for _, g := range groups {
		for _, n := range g.Nodes {
			if n.Name != name {
				continue
			}
			found = true
			if !n.Testing {
				return false
			}
		}
	}
	return found
}

// countGroupNode 统计某个名字在全部组中出现的次数。
func countGroupNode(groups []GroupView, name string) int {
	count := 0
	for _, g := range groups {
		for _, n := range g.Nodes {
			if n.Name == name {
				count++
			}
		}
	}
	return count
}
