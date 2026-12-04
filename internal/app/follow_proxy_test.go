package app

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"sync"
	"testing"
	"time"

	"gopkg.in/yaml.v3"

	"github.com/myclash/myclash/internal/config/profiles"
	"github.com/myclash/myclash/internal/config/rules"
	"github.com/myclash/myclash/internal/mihomo/client"
)

func TestFollowCurrentProxyUsesOnlyConfirmedSelectionPerProfile(t *testing.T) {
	dir := t.TempDir()
	idx := profiles.Index{Current: "a", Items: []profiles.Item{
		{UID: "a", Name: "Subscription A", Type: profiles.SourceLocal},
		{UID: "b", Name: "Subscription B", Type: profiles.SourceLocal},
	}}
	path := profiles.IndexPath(dir)
	if err := profiles.SaveIndex(path, idx); err != nil {
		t.Fatal(err)
	}
	a := New()
	a.schedule = func(*App) {}
	a.pickPort = func(int) (int, error) { return 7897, nil }
	a.SetDataDir(dir)
	core := &followProxyTestKernel{}
	a.SetKernel(core, core, 7897)

	for _, item := range idx.Items {
		if err := profiles.WriteBody(dir, item.UID, followProfileBody(item.UID)); err != nil {
			t.Fatal(err)
		}
	}
	a.runKernel(core, core, followProfileBody("a"), 7897, idx.Items[0])
	a.flush()
	selectFollowTestNode(t, a, "a-group", "a-two")

	if err := a.AddRule(RuleEditInput{Target: RuleSaveTargetCustom, Rule: rules.Rule{
		Type: "DOMAIN", Payload: "follow.example.com", Proxy: rules.FollowCurrentPolicy,
	}}); err != nil {
		t.Fatal(err)
	}
	a.flush()
	first := a.currentProxyRuntime().followSelector
	assertFollowTestRoute(t, a, core, FollowProxyView{ProfileUID: "a", Group: "a-group", Node: "a-two"}, "a-two")
	list := mapRawRules([]client.RuleRaw{{Type: "DOMAIN", Payload: "follow.example.com", Proxy: first}},
		a.Snapshot().Proxies.Groups, a.rulesPipelineInput())
	if len(list) != 1 || !list[0].Custom || list[0].CanLocate ||
		list[0].Raw != "DOMAIN,follow.example.com,"+rules.FollowCurrentPolicy {
		t.Fatalf("运行规则必须以原持久化标记进行后续编辑：%+v", list)
	}
	for _, g := range a.Snapshot().Proxies.Groups {
		if rules.IsFollowSelector(g.Name) {
			t.Fatalf("内部选择器出现在策略组列表：%q", g.Name)
		}
	}

	a.SetProxyActiveGroup("a-browse")
	a.flush()
	assertFollowTestRoute(t, a, core, FollowProxyView{ProfileUID: "a", Group: "a-group", Node: "a-two"}, "a-two")
	selectFollowTestNode(t, a, "a-group", "missing-node")
	if !a.Snapshot().Proxies.Selection.Failed {
		t.Fatal("模拟失败的节点切换应报告失败")
	}
	assertFollowTestRoute(t, a, core, FollowProxyView{ProfileUID: "a", Group: "a-group", Node: "a-two"}, "a-two")
	selectFollowTestNode(t, a, "a-group", "a-one")
	assertFollowTestRoute(t, a, core, FollowProxyView{ProfileUID: "a", Group: "a-group", Node: "a-one"}, "a-one")

	activateFollowTestProfile(t, a, path, "b")
	assertFollowTestRoute(t, a, core, FollowProxyView{ProfileUID: "b"}, "REJECT")
	if a.currentProxyRuntime().followSelector == first {
		t.Fatal("切换订阅后应使用新的选择器")
	}
	selectFollowTestNode(t, a, "b-group", "b-two")
	assertFollowTestRoute(t, a, core, FollowProxyView{ProfileUID: "b", Group: "b-group", Node: "b-two"}, "b-two")

	activateFollowTestProfile(t, a, path, "a")
	assertFollowTestRoute(t, a, core, FollowProxyView{ProfileUID: "a", Group: "a-group", Node: "a-one"}, "a-one")
	activateFollowTestProfile(t, a, path, "b")
	assertFollowTestRoute(t, a, core, FollowProxyView{ProfileUID: "b", Group: "b-group", Node: "b-two"}, "b-two")

	item, err := a.profileItem("b")
	if err != nil {
		t.Fatal(err)
	}
	item.FollowProxy = profiles.ProxySelection{Group: "b-removed", Node: "b-two"}
	a.runKernel(core, core, followProfileBody("b"), 7897, item)
	a.flush()
	// 从索引读取到的已确认记录优先于过时的启动参数。
	assertFollowTestRoute(t, a, core, FollowProxyView{ProfileUID: "b", Group: "b-group", Node: "b-two"}, "b-two")

	if err := profiles.WriteBody(dir, "b", []byte("rules:\n  - MATCH,DIRECT\n")); err != nil {
		t.Fatal(err)
	}
	activateFollowTestProfile(t, a, path, "b")
	assertFollowTestRoute(t, a, core, FollowProxyView{ProfileUID: "b"}, "REJECT")
}

// followProfileBody 生成策略组与节点命名均不同的订阅。
func followProfileBody(prefix string) []byte {
	return []byte(fmt.Sprintf(`proxies:
  - {name: %[1]s-one, type: http, server: 127.0.0.1, port: 18401}
  - {name: %[1]s-two, type: http, server: 127.0.0.1, port: 18402}
proxy-groups:
  - {name: %[1]s-group, type: select, proxies: [%[1]s-one, %[1]s-two]}
  - {name: %[1]s-browse, type: select, proxies: [%[1]s-two]}
rules:
  - MATCH,DIRECT
`, prefix))
}

// selectFollowTestNode 等待本次节点选择完成并提交快照。
func selectFollowTestNode(t *testing.T, a *App, group, node string) {
	t.Helper()
	a.SelectProxy(group, node)
	a.mu.RLock()
	done := a.proxySelectionTail
	a.mu.RUnlock()
	select {
	case <-done:
		a.flush()
	case <-time.After(3 * time.Second):
		t.Fatal("等待内核选择确认超时")
	}
}

// activateFollowTestProfile 通过实际切订阅入口启动该订阅。
func activateFollowTestProfile(t *testing.T, a *App, path, uid string) {
	t.Helper()
	previous := a.currentProxyRuntime().generation
	a.ActivateProfile(uid)
	deadline := time.Now().Add(4 * time.Second)
	for time.Now().Before(deadline) {
		a.flush()
		runtime := a.currentProxyRuntime()
		if runtime.uid == uid && runtime.generation > previous && a.Snapshot().Run.Phase == PhaseReady {
			idx, err := profiles.LoadIndex(path)
			if err != nil || idx.Current != uid {
				t.Fatalf("订阅未激活：%q，%v", idx.Current, err)
			}
			return
		}
		time.Sleep(2 * time.Millisecond)
	}
	t.Fatalf("切换订阅 %q 超时：%+v", uid, a.Snapshot().Run)
}

// assertFollowTestRoute 同时检查界面状态和实际内核选择器。
func assertFollowTestRoute(t *testing.T, a *App, core *followProxyTestKernel, view FollowProxyView, node string) {
	t.Helper()
	if got := a.Snapshot().FollowProxy; got != view {
		t.Fatalf("出口状态 = %+v，want %+v", got, view)
	}
	proxies, _ := core.Proxies(context.Background())
	if got := proxies[a.currentProxyRuntime().followSelector].Now; got != node {
		t.Fatalf("实际选择器出口 = %q，want %q", got, node)
	}
}

// followProxyTestKernel 模拟内核重载和选择确认，保留实际编译出的选择器名称。
type followProxyTestKernel struct {
	fakeEngine
	fakeKernelClient
	mu    sync.Mutex
	items map[string]client.Proxy
}

// Start 从运行 YAML 初始化各组与当前代理选择器。
func (k *followProxyTestKernel) Start(_ context.Context, body []byte) error {
	var cfg struct {
		Proxies []struct{ Name string }
		Groups  []struct {
			Name    string
			Proxies []string
		} `yaml:"proxy-groups"`
	}
	if err := yaml.Unmarshal(body, &cfg); err != nil {
		return err
	}
	items := make(map[string]client.Proxy)
	nodes := make([]string, 0, len(cfg.Proxies))
	for _, node := range cfg.Proxies {
		nodes = append(nodes, node.Name)
		items[node.Name] = client.Proxy{Type: "Http", Alive: true}
	}
	for _, group := range cfg.Groups {
		members := slices.Clone(group.Proxies)
		if rules.IsFollowSelector(group.Name) {
			members = append(members, nodes...)
		}
		if len(members) > 0 {
			items[group.Name] = client.Proxy{Type: "Selector", Now: members[0], All: members}
		}
	}
	k.mu.Lock()
	k.items = items
	k.mu.Unlock()
	return nil
}

// Proxies 返回测试内核当前出口的副本。
func (k *followProxyTestKernel) Proxies(context.Context) (map[string]client.Proxy, error) {
	k.mu.Lock()
	defer k.mu.Unlock()
	return maps.Clone(k.items), nil
}

// Select 只确认当前组中存在的成员。
func (k *followProxyTestKernel) Select(_ context.Context, group, node string) error {
	k.mu.Lock()
	defer k.mu.Unlock()
	g := k.items[group]
	if !slices.Contains(g.All, node) {
		return fmt.Errorf("group %q has no member %q", group, node)
	}
	g.Now = node
	k.items[group] = g
	return nil
}
