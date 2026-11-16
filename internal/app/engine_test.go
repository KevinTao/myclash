package app

import (
	"context"
	"errors"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/myclash/myclash/internal/config/profiles"
	"github.com/myclash/myclash/internal/errs"
	"github.com/myclash/myclash/internal/mihomo/client"
)

func TestStartKernel_PublishesGroupsAndRows(t *testing.T) {
	t.Parallel()

	a := New()
	a.schedule = func(*App) {}
	eng := &fakeEngine{}
	cli := &fakeKernelClient{proxies: sampleProxies()}
	a.SetKernel(eng, cli, 7897)

	published := make(chan struct{}, 16)
	a.onPublish = func() {
		select {
		case published <- struct{}{}:
		default:
		}
	}

	a.StartKernel([]byte("proxies: []\n"))
	<-published // 进行中
	a.flush()
	if got := a.Snapshot().Run.Phase; got != PhaseStarting {
		t.Fatalf("Phase = %q, want %q", got, PhaseStarting)
	}

	snap := waitKernelReady(t, a, published)
	if snap.Run.Phase != PhaseReady {
		t.Fatalf("Phase = %q, want %q（%s）", snap.Run.Phase, PhaseReady, snap.Run.Failure)
	}
	if len(snap.Proxies.Groups) != 1 || len(snap.Proxies.Rows) != 3 {
		t.Fatalf("组 = %d, 行 = %d；want 1 组 3 行", len(snap.Proxies.Groups), len(snap.Proxies.Rows))
	}
	if !eng.started {
		t.Fatal("内核没有被启动")
	}
	if string(eng.config) != snap.Runtime.Text {
		t.Fatalf("内核收到的配置与运行时快照不一致：\n%s\n---\n%s", eng.config, snap.Runtime.Text)
	}
}

func TestStartKernel_WithoutKernel_ReportsUnsupported(t *testing.T) {
	t.Parallel()

	a := New()
	a.schedule = func(*App) {}
	a.StartKernel([]byte("proxies: []\n"))
	a.flush()

	if got := a.Snapshot().Run.Phase; got != PhaseFailed {
		t.Fatalf("Phase = %q, want %q", got, PhaseFailed)
	}
}

// delayKernelClient 记录测速调用并返回固定延迟。
type delayKernelClient struct {
	fakeKernelClient
	delays   map[string]int
	delayErr error
}

func (d *delayKernelClient) Delay(_ context.Context, name, _ string, _ int) (int, error) {
	if d.delayErr != nil {
		return 0, d.delayErr
	}
	return d.delays[name], nil
}

func TestTestGroup_MarksTestingThenRecordsDelays(t *testing.T) {
	t.Parallel()

	a := New()
	a.schedule = func(*App) {}
	cli := &delayKernelClient{
		fakeKernelClient: fakeKernelClient{proxies: sampleProxies()},
		delays:           map[string]int{"HK 01": 88, "JP 01": 240},
	}
	a.SetKernel(&fakeEngine{}, cli, 7897)

	published := make(chan struct{}, 64)
	a.onPublish = func() { published <- struct{}{} }

	a.StartKernel([]byte("proxies: []\n"))
	waitReadyPhase(t, a, 10*time.Second)

	a.TestGroup("GLOBAL")

	// 测速是并发的，完成顺序不确定：这里轮询「整组不再有 Testing 且结果到齐」，
	// 而不是假设固定会发布几次。上限只用于把卡住变成失败。
	deadline := time.Now().Add(10 * time.Second)
	for {
		a.flush()
		snap := a.Snapshot()
		testing, done := 0, map[string]int{}
		for _, row := range snap.Proxies.Rows {
			if row.Kind != RowNode {
				continue
			}
			if row.Testing {
				testing++
			}
			if row.Delay > 0 {
				done[row.Name] = row.Delay
			}
		}
		if testing == 0 && len(done) == 2 {
			if done["HK 01"] != 88 || done["JP 01"] != 240 {
				t.Fatalf("延迟结果 = %v", done)
			}
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("测速未在 10s 内完成：%+v", snap.Proxies.Rows)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func TestRememberSelection_PersistsToIndex(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	a := New()
	a.schedule = func(*App) {}
	a.SetDataDir(dir)

	idx := profiles.Index{Current: "u1", Items: []profiles.Item{{UID: "u1", Name: "机场 A"}}}
	if err := profiles.SaveIndex(filepath.Join(dir, "profiles.yaml"), idx); err != nil {
		t.Fatalf("准备索引: %v", err)
	}

	a.rememberSelection("GLOBAL", "HK 01")

	back, err := profiles.LoadIndex(filepath.Join(dir, "profiles.yaml"))
	if err != nil {
		t.Fatalf("读取索引: %v", err)
	}
	item, at := back.Find("u1")
	if at < 0 {
		t.Fatal("找不到配置项")
	}
	if item.Selected["GLOBAL"] != "HK 01" {
		t.Fatalf("记住的选择 = %v", item.Selected)
	}
}

func TestEffectivePort_FallsBackAndMovesSystemProxy(t *testing.T) {
	t.Parallel()

	a := New()
	a.schedule = func(*App) {}
	a.SetSysproxy(&fakeProxy{done: make(chan struct{})}, "127.0.0.1", 7897)
	a.pickPort = func(int) (int, error) { return 17897, nil }

	port, fallback, err := a.effectivePort()
	if err != nil {
		t.Fatalf("effectivePort: %v", err)
	}
	if port != 17897 || !fallback {
		t.Fatalf("端口 = %d, 回退 = %v；want 17897, true", port, fallback)
	}

	a.mu.RLock()
	sysPort := a.proxyPort
	a.mu.RUnlock()
	if sysPort != 17897 {
		t.Fatalf("系统代理端口 = %d, want 17897（必须跟着回退）", sysPort)
	}
}

func TestStartKernel_ReportsPortFallback(t *testing.T) {
	t.Parallel()

	a := New()
	a.schedule = func(*App) {}
	a.SetKernel(&fakeEngine{}, &fakeKernelClient{proxies: sampleProxies()}, 7897)
	a.pickPort = func(int) (int, error) { return 17897, nil }

	published := make(chan struct{}, 16)
	a.onPublish = func() {
		select {
		case published <- struct{}{}:
		default:
		}
	}

	a.StartKernel([]byte("proxies: []\n"))
	<-published // 进行中（含端口信息）
	a.flush()

	snap := a.Snapshot().Run
	if !snap.PortFallback || snap.MixedPort != 17897 || snap.PreferredPort != 7897 {
		t.Fatalf("端口信息 = %+v", snap)
	}

	_ = waitKernelReady(t, a, published)
}

func waitKernelReady(t *testing.T, a *App, published <-chan struct{}) Snapshot {
	t.Helper()
	deadline := time.After(2 * time.Second)
	for {
		a.flush()
		if snap := a.Snapshot(); snap.Run.Phase != PhaseStarting {
			return snap
		}
		select {
		case <-published:
		case <-deadline:
			t.Fatalf("等待内核脱离 starting 超时，当前阶段 = %q", a.Snapshot().Run.Phase)
		}
	}
}

func TestStartKernel_PortPickFailure_ReportsPortInUse(t *testing.T) {
	t.Parallel()

	a := New()
	a.schedule = func(*App) {}
	a.SetKernel(&fakeEngine{}, &fakeKernelClient{}, 7897)
	a.pickPort = func(int) (int, error) {
		return 0, errs.Wrap(errs.KindPortInUse, "选择端口", errors.New("all busy"))
	}

	published := make(chan struct{}, 4)
	a.onPublish = func() { published <- struct{}{} }

	a.StartKernel([]byte("proxies: []\n"))
	<-published
	a.flush()

	snap := a.Snapshot().Run
	if snap.Phase != PhaseFailed || snap.Failure != string(errs.KindPortInUse) {
		t.Fatalf("状态 = %+v, want 失败且 portInUse", snap)
	}
}

func TestFilterGroups_MatchesGroupThenNodes(t *testing.T) {
	t.Parallel()

	groups := []GroupView{
		{Name: "GLOBAL", Now: "HK 01", Nodes: []NodeView{{Name: "HK 01"}, {Name: "JP 01"}}},
		{Name: "AUTO", Now: "US 01", Nodes: []NodeView{{Name: "US 01"}, {Name: "JP 02"}}},
	}

	// 组名命中：保留整组。
	got := filterGroups(groups, "global")
	if len(got) != 1 || len(got[0].Nodes) != 2 {
		t.Fatalf("按组名过滤结果 = %+v", got)
	}

	// 节点名命中：只保留命中的节点，并丢弃没有命中的组。
	got = filterGroups(groups, "jp")
	if len(got) != 2 {
		t.Fatalf("按节点名过滤应保留两个组，得到 %d 个", len(got))
	}
	for _, g := range got {
		if len(g.Nodes) != 1 {
			t.Fatalf("组 %q 成员数 = %d, want 1", g.Name, len(g.Nodes))
		}
	}

	// 空串不过滤。
	if got := filterGroups(groups, "  "); len(got) != 2 {
		t.Fatalf("空过滤词应返回全部，得到 %d 个组", len(got))
	}
}

func TestSetFilter_UpdatesVisibleRows(t *testing.T) {
	t.Parallel()

	a := New()
	a.schedule = func(*App) {}
	a.SetKernel(&fakeEngine{}, &fakeKernelClient{proxies: sampleProxies()}, 7897)

	a.StartKernel([]byte("proxies: []\n"))
	waitReadyPhase(t, a, 10*time.Second)

	before := len(a.Snapshot().Proxies.Rows)
	if before == 0 {
		t.Fatal("前置条件：应已有列表行")
	}

	a.SetFilter("HK")
	waitSnapshot(t, a, func(s Snapshot) bool {
		return s.Proxies.Filter == "HK" && len(s.Proxies.Rows) < before
	})
	if got := len(a.Snapshot().Proxies.Rows); got >= before {
		t.Fatalf("过滤后行数应减少：%d → %d", before, got)
	}

	a.SetFilter("")
	waitSnapshot(t, a, func(s Snapshot) bool { return len(s.Proxies.Rows) == before })
}

func TestSummarizeGroups_PicksFirstSelectionAndAveragesDelays(t *testing.T) {
	t.Parallel()

	v := ProxiesView{Groups: []GroupView{
		{Name: "G1", Now: "A", Nodes: []NodeView{{Name: "A", Delay: 100, Available: true}, {Name: "B", Delay: 300, Available: false}}},
		{Name: "G2", Now: "C", Nodes: []NodeView{{Name: "C", Delay: 200, Available: true}}},
	}}
	summarizeGroups(&v)

	if v.ActiveGroup != "G1" || v.ActiveNode != "A" || v.ActiveDelay != 100 || !v.ActiveAvailable {
		t.Fatalf("当前选择 = %+v", v)
	}
	if v.Total != 3 || v.Online != 2 {
		t.Fatalf("节点统计 = %d/%d", v.Online, v.Total)
	}
	if v.AverageDelay != 200 {
		t.Fatalf("平均延迟 = %d, want 200", v.AverageDelay)
	}
}

func TestGroupViews_MarksNestedGroupMembers(t *testing.T) {
	t.Parallel()
	proxies := map[string]client.Proxy{
		"G":   {Type: "Selector", Now: "SUB", All: []string{"SUB", "HK"}},
		"SUB": {Type: "URLTest", Now: "HK", All: []string{"HK"}},
		"HK":  {Type: "Shadowsocks", History: []client.DelayHistory{{Delay: 42}}},
	}
	groups, _ := groupViews(proxies)
	if len(groups) != 2 {
		t.Fatalf("组 = %d, want 2", len(groups))
	}
	var outer GroupView
	for _, g := range groups {
		if g.Name == "G" {
			outer = g
		}
	}
	if outer.Name == "" || len(outer.Nodes) != 2 {
		t.Fatalf("外层组 = %+v", outer)
	}
	if outer.Nodes[0].Name != "SUB" || outer.Nodes[0].GroupType != "URLTest" {
		t.Fatalf("嵌套组标记 = %+v", outer.Nodes[0])
	}
	if outer.Nodes[1].Name != "HK" || outer.Nodes[1].GroupType != "" {
		t.Fatalf("普通节点标记 = %+v", outer.Nodes[1])
	}
}

func TestGroupViews_FillsProtocolRegionStatsAndSelectable(t *testing.T) {
	t.Parallel()

	proxies := map[string]client.Proxy{
		"SEL":      {Type: "Selector", Now: "🇭🇰 香港 01", All: []string{"🇭🇰 香港 01", "🇯🇵 日本 01", "♻️ 自动选择"}},
		"FB":       {Type: "Fallback", Now: "🇭🇰 香港 01", All: []string{"🇭🇰 香港 01"}},
		"LB":       {Type: "LoadBalance", Now: "🇭🇰 香港 01", All: []string{"🇭🇰 香港 01"}},
		"RL":       {Type: "Relay", Now: "🇭🇰 香港 01", All: []string{"🇭🇰 香港 01"}},
		"♻️ 自动选择":  {Type: "URLTest", Now: "🇭🇰 香港 01", All: []string{"🇭🇰 香港 01"}, Alive: true},
		"🇭🇰 香港 01": {Type: "Hysteria2", Alive: true, History: []client.DelayHistory{{Delay: 42}}},
		"🇯🇵 日本 01": {Type: "Trojan", Alive: true},
	}
	groups, _ := groupViews(proxies)
	if len(groups) != 5 {
		t.Fatalf("组数 = %d, want 5", len(groups))
	}

	wantSelectable := map[string]bool{
		"SEL": true, "FB": true, "LB": false, "RL": false, "♻️ 自动选择": false,
	}
	for _, g := range groups {
		if g.Selectable != wantSelectable[g.Name] {
			t.Errorf("组 %q Selectable = %v, want %v", g.Name, g.Selectable, wantSelectable[g.Name])
		}
	}

	sel := groupByName(groups, "SEL")
	if sel == nil {
		t.Fatal("缺少 SEL 组")
	}
	if sel.Stats.Total != 3 || sel.Stats.Available != 3 ||
		sel.Stats.Untested != 2 || sel.Stats.Attention != 0 ||
		sel.Stats.AverageDelay != 42 {
		t.Fatalf("SEL 统计 = %+v", sel.Stats)
	}

	hk := nodeByName(sel.Nodes, "🇭🇰 香港 01")
	if hk == nil || hk.Protocol != "hy2" || hk.Region.Code != "HK" || hk.Region.Label != "香港" {
		t.Fatalf("HK 节点元数据 = %+v", hk)
	}
	jp := nodeByName(sel.Nodes, "🇯🇵 日本 01")
	if jp == nil || jp.Protocol != "trojan" || jp.Region.Code != "JP" {
		t.Fatalf("JP 节点元数据 = %+v", jp)
	}
	auto := nodeByName(sel.Nodes, "♻️ 自动选择")
	if auto == nil || auto.GroupType != "URLTest" || auto.Protocol != "" {
		t.Fatalf("嵌套组成员元数据 = %+v", auto)
	}
}

func TestSelectProxy_ReadonlyGroupSkipsKernelRequest(t *testing.T) {
	t.Parallel()

	cli := &countingKernelClient{fakeKernelClient: fakeKernelClient{proxies: prefsFixtureProxies()}}
	a := New()
	a.schedule = func(*App) {}
	a.pickPort = func(int) (int, error) { return 17898, nil }
	a.SetKernel(&fakeEngine{}, cli, 7897)
	a.StartKernel([]byte("proxies: []\n"))
	waitReadyPhase(t, a, 10*time.Second)

	a.SelectProxy("♻️ 自动选择", "🇭🇰 香港 01")
	a.flush()

	if got := cli.calls(); got != 0 {
		t.Fatalf("只读组发起了 %d 次内核选择请求，want 0", got)
	}
	notices := a.Snapshot().Notices
	if len(notices) == 0 || notices[len(notices)-1].Kind != "info" {
		t.Fatalf("只读组未给出说明：%+v", notices)
	}

	a.SelectProxy("🔰 节点选择", "🇯🇵 日本 01")
	deadline := time.Now().Add(2 * time.Second)
	for cli.calls() == 0 && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	if got := cli.calls(); got != 1 {
		t.Fatalf("可选组选择请求数 = %d, want 1", got)
	}
}

// countingKernelClient 记录选择调用，供只读组用例并发读取。
type countingKernelClient struct {
	fakeKernelClient
	mu      sync.Mutex
	selects int
}

// Select 记录选择次数；不修改状态。
func (c *countingKernelClient) Select(context.Context, string, string) error {
	c.mu.Lock()
	c.selects++
	c.mu.Unlock()
	return nil
}

// calls 返回已记录的选择次数。
func (c *countingKernelClient) calls() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.selects
}

// nodeByName 按名称查找组成员。
func nodeByName(nodes []NodeView, name string) *NodeView {
	for i := range nodes {
		if nodes[i].Name == name {
			return &nodes[i]
		}
	}
	return nil
}
