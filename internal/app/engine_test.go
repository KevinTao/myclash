package app

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/myclash/myclash/internal/config/profiles"
	"github.com/myclash/myclash/internal/errs"
	"github.com/myclash/myclash/internal/mihomo/client"
)

func sampleProxies() map[string]client.Proxy {
	return map[string]client.Proxy{
		"GLOBAL": {Type: "Selector", Now: "HK 01", All: []string{"HK 01", "JP 01", "DIRECT"}},
		"HK 01":  {Type: "Shadowsocks", History: []client.DelayHistory{{Delay: 120}}},
		"JP 01":  {Type: "Shadowsocks", Alive: true},
		"DIRECT": {Type: "Direct", Alive: true},
	}
}

func TestGroupViews_KeepsGroupsAndSkipsBuiltins(t *testing.T) {
	t.Parallel()

	groups, nodes := groupViews(sampleProxies())

	if len(groups) != 1 {
		t.Fatalf("策略组数 = %d, want 1：%+v", len(groups), groups)
	}
	g := groups[0]
	if g.Name != "GLOBAL" || g.Now != "HK 01" {
		t.Fatalf("组 = %+v", g)
	}
	if len(g.Nodes) != 2 {
		t.Fatalf("成员数 = %d, want 2（内置 DIRECT 应被跳过）：%+v", len(g.Nodes), g.Nodes)
	}
	if nodes != 2 {
		t.Fatalf("节点计数 = %d, want 2", nodes)
	}
	if g.Nodes[0].Delay != 120 {
		t.Fatalf("节点延迟 = %d, want 120", g.Nodes[0].Delay)
	}
}

func TestFlattenGroups_MarksSelectedNode(t *testing.T) {
	t.Parallel()

	groups, _ := groupViews(sampleProxies())
	rows := flattenGroups(groups)

	if len(rows) != 3 {
		t.Fatalf("行数 = %d, want 3（1 组头 + 2 节点）", len(rows))
	}
	if rows[0].Kind != RowGroup || rows[0].Name != "GLOBAL" {
		t.Fatalf("首行 = %+v", rows[0])
	}
	selected := 0
	for _, r := range rows {
		if r.Kind == RowNode && r.Selected {
			selected++
		}
	}
	if selected != 1 {
		t.Fatalf("被标记为当前选择的行数 = %d, want 1", selected)
	}
}

func TestPrepareRuntimeConfig_SetsMixedPort(t *testing.T) {
	t.Parallel()

	out, err := PrepareRuntimeConfig([]byte("proxies: []\n"), 7897)
	if err != nil {
		t.Fatalf("PrepareRuntimeConfig: %v", err)
	}
	text := string(out)
	for _, want := range []string{"mixed-port: 7897", "mode: rule", "allow-lan: false"} {
		if !strings.Contains(text, want) {
			t.Fatalf("运行配置缺少 %q：%s", want, text)
		}
	}
}

func TestPrepareRuntimeConfig_InvalidYAML_ReportsKind(t *testing.T) {
	t.Parallel()

	if _, err := PrepareRuntimeConfig([]byte("\tnot yaml"), 7897); err == nil {
		t.Fatal("非法 YAML 应当报错")
	}
}

// fakeEngine 记录启动调用并立即返回。
type fakeEngine struct {
	started bool
	err     error
	mode    string
}

// SetMode 实现内核能力。
func (f *fakeEngine) SetMode(mode string) error {
	if f.err != nil {
		return f.err
	}
	f.mode = mode
	return nil
}

// Mode 实现内核能力；未设置时返回 rule。
func (f *fakeEngine) Mode() string {
	if f.mode == "" {
		return "rule"
	}
	return f.mode
}

func (f *fakeEngine) Start(context.Context, []byte) error {
	f.started = true
	return f.err
}

func (f *fakeEngine) Stop(context.Context) error { return nil }

// fakeKernelClient 返回固定的代理表。
type fakeKernelClient struct {
	proxies map[string]client.Proxy
	selects []string
}

func (f *fakeKernelClient) Proxies(context.Context) (map[string]client.Proxy, error) {
	return f.proxies, nil
}

func (f *fakeKernelClient) Select(_ context.Context, group, node string) error {
	f.selects = append(f.selects, group+"/"+node)
	return nil
}

func (f *fakeKernelClient) Delay(context.Context, string, string, int) (int, error) {
	return 0, nil
}

func TestStartKernel_PublishesGroupsAndRows(t *testing.T) {
	t.Parallel()

	a := New()
	a.schedule = func(*App) {}
	eng := &fakeEngine{}
	cli := &fakeKernelClient{proxies: sampleProxies()}
	a.SetKernel(eng, cli, 7897)

	published := make(chan struct{}, 4)
	a.onPublish = func() { published <- struct{}{} }

	a.StartKernel([]byte("proxies: []\n"))
	<-published // 进行中
	a.flush()
	if got := a.Snapshot().Run.Phase; got != PhaseStarting {
		t.Fatalf("Phase = %q, want %q", got, PhaseStarting)
	}

	<-published // 就绪
	a.flush()

	snap := a.Snapshot()
	if snap.Run.Phase != PhaseReady {
		t.Fatalf("Phase = %q, want %q（%s）", snap.Run.Phase, PhaseReady, snap.Run.Failure)
	}
	if len(snap.Proxies.Groups) != 1 || len(snap.Proxies.Rows) != 3 {
		t.Fatalf("组 = %d, 行 = %d；want 1 组 3 行", len(snap.Proxies.Groups), len(snap.Proxies.Rows))
	}
	if !eng.started {
		t.Fatal("内核没有被启动")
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
	<-published // 进行中
	<-published // 就绪
	a.flush()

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

	published := make(chan struct{}, 8)
	a.onPublish = func() { published <- struct{}{} }

	a.StartKernel([]byte("proxies: []\n"))
	<-published // 进行中（含端口信息）
	a.flush()

	snap := a.Snapshot().Run
	if !snap.PortFallback || snap.MixedPort != 17897 || snap.PreferredPort != 7897 {
		t.Fatalf("端口信息 = %+v", snap)
	}

	<-published // 就绪
	a.flush()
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

	published := make(chan struct{}, 8)
	a.onPublish = func() { published <- struct{}{} }

	a.StartKernel([]byte("proxies: []\n"))
	<-published
	<-published
	a.flush()

	before := len(a.Snapshot().Proxies.Rows)
	if before == 0 {
		t.Fatal("前置条件：应已有列表行")
	}

	a.SetFilter("HK")
	<-published
	a.flush()

	after := a.Snapshot()
	if after.Proxies.Filter != "HK" {
		t.Fatalf("Filter = %q", after.Proxies.Filter)
	}
	if len(after.Proxies.Rows) >= before {
		t.Fatalf("过滤后行数应减少：%d → %d", before, len(after.Proxies.Rows))
	}

	a.SetFilter("")
	<-published
	a.flush()
	if got := len(a.Snapshot().Proxies.Rows); got != before {
		t.Fatalf("清空过滤后应恢复到 %d 行，实际 %d", before, got)
	}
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
