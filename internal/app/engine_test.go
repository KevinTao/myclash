package app

import (
	"context"
	"strings"
	"testing"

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
