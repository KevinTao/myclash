package ui

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	mygoui "github.com/egoist/mygo/ui"

	"github.com/myclash/myclash/internal/app"
	"github.com/myclash/myclash/internal/mihomo/client"
	"github.com/myclash/myclash/locales"
)

// uiSelectClient 记录内核选择请求。Proxies 故意返回错误，让选择后的回写
// 提前结束：用例只关心「界面是否发起了选择」。
type uiSelectClient struct {
	mu    sync.Mutex
	calls [][2]string
}

// Proxies 实现内核客户端；选择后的回写被错误终止。
func (c *uiSelectClient) Proxies(context.Context) (map[string]client.Proxy, error) {
	return nil, errors.New("ui test: no proxy table")
}

// Select 记录一次选择请求的组名与成员名。
func (c *uiSelectClient) Select(_ context.Context, group, node string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.calls = append(c.calls, [2]string{group, node})
	return nil
}

// Delay 实现内核客户端；选择用例不测速。
func (c *uiSelectClient) Delay(context.Context, string, string, int) (int, error) {
	return 0, nil
}

// selected 返回已记录的选择请求副本。
func (c *uiSelectClient) selected() [][2]string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([][2]string(nil), c.calls...)
}

// waitSelectCalls 等待至少 n 次选择请求，超时即失败。
func waitSelectCalls(t *testing.T, cli *uiSelectClient, n int) [][2]string {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for {
		calls := cli.selected()
		if len(calls) >= n {
			return calls
		}
		if time.Now().After(deadline) {
			t.Fatalf("等待选择请求超时：%+v", calls)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// nestedCardA11y 拼出嵌套组卡片的读屏名：子组名、组、子组当前成员。
func nestedCardA11y(name, now string) string {
	return strings.Join([]string{name, locales.ProxiesGroupNode(), now}, "，")
}

// showNestedCard 把父组网格滚到嵌套组成员所在的第 15 行，模拟用户滚动
// 到它；返回该组的网格状态，便于随后断言滚动位置。
func showNestedCard(t *testing.T, shell *Shell, tt *mygoui.Tester, parent string) *mygoui.ListState {
	t.Helper()
	state := shell.proxies.grids[parent]
	if state == nil {
		t.Fatalf("父组网格状态缺失；文本 %q", tt.Texts())
	}
	state.ScrollTo(10, mygoui.Start)
	tt.Frame()
	if first, last := state.Visible(); first != 10 {
		t.Fatalf("父组网格未滚到第 10 行：可见 %d..%d", first, last)
	}
	return state
}

// proxiesReadonlyChildGroup 是自动测速组：由内核选择成员，不可手动选择。
func proxiesReadonlyChildGroup() app.GroupView {
	nodes := []app.NodeView{
		{
			Name: "🇭🇰 香港 01", Delay: 40, Available: true, Protocol: "hy2",
			Region: app.RegionRef{Code: "HK", Label: "香港", Flag: "🇭🇰"},
		},
		{
			Name: "🇯🇵 日本 01", Delay: 60, Available: true, Protocol: "trojan",
			Region: app.RegionRef{Code: "JP", Label: "日本", Flag: "🇯🇵"},
		},
	}
	return app.GroupView{
		Name: "♻️ 自动选择", Type: "URLTest", Now: nodes[0].Name, Selectable: false,
		Nodes: nodes, Stats: app.GroupStats{Total: len(nodes), Available: len(nodes)},
	}
}

// proxiesReadonlySnapshot 只有一个自动组，用来验证只读语义。
func proxiesReadonlySnapshot() app.Snapshot {
	snap := app.DefaultSnapshot()
	snap.Home.Profile = app.ProfileView{HasProfile: true, Name: "机场 A", Usable: true}
	snap.Run.Phase = app.PhaseReady
	snap.Run.Mode = "rule"
	g := proxiesReadonlyChildGroup()
	snap.Proxies.Groups = []app.GroupView{g}
	snap.Proxies.ActiveGroup = g.Name
	snap.Proxies.ActiveNode = g.Now
	snap.Proxies.Prefs = app.ProxiesPrefs{
		ActiveGroup: g.Name, Sort: "default", Density: "detailed",
		Filter: "all", Scope: "group",
	}
	return snap
}

// proxiesNestedSnapshot 构造父组包含嵌套子组的快照。嵌套成员放在第 61 位
// （4 列时第 15 行），便于验证进入子组再返回后父组滚动位置不变。
func proxiesNestedSnapshot() app.Snapshot {
	snap := app.DefaultSnapshot()
	snap.Home.Profile = app.ProfileView{HasProfile: true, Name: "机场 A", Usable: true}
	snap.Run.Phase = app.PhaseReady
	snap.Run.Mode = "rule"
	child := proxiesReadonlyChildGroup()
	const total = 80
	nodes := make([]app.NodeView, 0, total)
	for i := 0; i < total; i++ {
		if i == 60 {
			nodes = append(nodes, app.NodeView{
				Name: child.Name, Delay: 30, Available: true, GroupType: child.Type,
			})
			continue
		}
		nodes = append(nodes, app.NodeView{
			Name: "N-" + proxyOrdinal(i), Delay: 40 + i%9*10, Available: true,
			Protocol: "trojan",
			Region:   app.RegionRef{Code: "HK", Label: "香港", Flag: "🇭🇰"},
		})
	}
	parent := app.GroupView{
		Name: "🔰 节点选择", Type: "Selector", Now: "", Selectable: true,
		Nodes: nodes,
		Stats: app.GroupStats{Total: len(nodes), Available: len(nodes)},
	}
	snap.Proxies.Groups = []app.GroupView{parent, child}
	snap.Proxies.ActiveGroup = parent.Name
	snap.Proxies.Prefs = app.ProxiesPrefs{
		ActiveGroup: parent.Name, Sort: "default", Density: "detailed",
		Filter: "all", Scope: "group",
	}
	return snap
}

// proxiesCycleSnapshot 构造 A → B → A 的循环引用，用来验证进入入口被禁用。
func proxiesCycleSnapshot() app.Snapshot {
	snap := app.DefaultSnapshot()
	snap.Home.Profile = app.ProfileView{HasProfile: true, Name: "机场 A", Usable: true}
	snap.Run.Phase = app.PhaseReady
	snap.Run.Mode = "rule"
	a := app.GroupView{
		Name: "A-组", Type: "Selector", Selectable: true,
		Nodes: []app.NodeView{{Name: "B-组", Available: true, GroupType: "URLTest"}},
		Stats: app.GroupStats{Total: 1, Available: 1},
	}
	b := app.GroupView{
		Name: "B-组", Type: "URLTest", Selectable: false,
		Nodes: []app.NodeView{{Name: "A-组", Available: true, GroupType: "Selector"}},
		Stats: app.GroupStats{Total: 1, Available: 1},
	}
	snap.Proxies.Groups = []app.GroupView{a, b}
	snap.Proxies.ActiveGroup = a.Name
	snap.Proxies.Prefs = app.ProxiesPrefs{
		ActiveGroup: a.Name, Sort: "default", Density: "detailed",
		Filter: "all", Scope: "group",
	}
	return snap
}

// TestProxiesPage_ReadonlyGroupExplainsAndIgnoresClicks 断言只读组在头部说明
// 「由内核自动选择」，点击成员既不改当前成员，也不发起选择或提示。
func TestProxiesPage_ReadonlyGroupExplainsAndIgnoresClicks(t *testing.T) {
	snap := proxiesReadonlySnapshot()
	cli := &uiSelectClient{}
	shell := New(app.NewWithState(snap))
	shell.Navigate("/proxies")
	shell.app.SetKernel(nil, cli, 0)
	tt := mygoui.NewTester(shell.View, proxiesWidth, proxiesHeight)

	if !tt.HasText(locales.ProxiesReadonlyNote()) {
		t.Fatalf("只读组缺少「由内核自动选择」说明；文本 %q", tt.Texts())
	}
	before := shell.app.Snapshot().Proxies.Groups[0].Now
	if err := tt.Click("🇯🇵 日本 01"); err != nil {
		t.Fatalf("点击只读组成员: %v", err)
	}
	settleProxies(shell, tt)

	if got := shell.app.Snapshot().Proxies.Groups[0].Now; got != before {
		t.Fatalf("只读组点击改变了当前成员：%q → %q", before, got)
	}
	if calls := cli.selected(); len(calls) != 0 {
		t.Fatalf("只读组发起了选择请求：%+v", calls)
	}
	if notices := shell.app.Snapshot().Notices; len(notices) != 0 {
		t.Fatalf("只读组点击产生了提示：%+v", notices)
	}
}

// TestProxiesPage_NestedCardBodySelectsChildGroup 断言点击嵌套组卡片主体是
// 「把子组设为父组当前成员」，不切换工作台。
func TestProxiesPage_NestedCardBodySelectsChildGroup(t *testing.T) {
	snap := proxiesNestedSnapshot()
	child := snap.Proxies.Groups[1]
	parent := snap.Proxies.Groups[0]
	cli := &uiSelectClient{}
	shell := New(app.NewWithState(snap))
	shell.Navigate("/proxies")
	shell.app.SetKernel(nil, cli, 0)
	tt := mygoui.NewTester(shell.View, proxiesWidth, proxiesHeight)

	showNestedCard(t, shell, tt, parent.Name)
	if !findInGrid(t, tt, locales.ProxiesNestedNow(child.Now)) {
		t.Fatalf("嵌套组卡片缺少当前成员；文本 %q", tt.Texts())
	}
	enter, ok := tt.Access(locales.ProxiesEnterGroup())
	if !ok || enter.Disabled || !enter.Focusable {
		t.Fatalf("进入入口不可用或不可聚焦：%+v", enter)
	}
	label := nestedCardA11y(child.Name, child.Now)
	r, ok := tt.Find(label)
	if !ok {
		t.Fatalf("找不到嵌套组卡片 %q；文本 %q", label, tt.Texts())
	}
	// 「进入」按钮浮在卡片内、延时胶囊左侧，不能溢出卡片。
	btn, ok := tt.Find(locales.ProxiesEnterGroup())
	if !ok {
		t.Fatalf("找不到进入按钮；文本 %q", tt.Texts())
	}
	if btn.X <= r.X || btn.X+btn.W > r.X+r.W || btn.Y < r.Y || btn.Y+btn.H > r.Y+r.H {
		t.Fatalf("进入按钮 %+v 超出卡片 %+v", btn, r)
	}
	// 点卡片主体左侧，避开右侧的「进入」按钮与延时胶囊。
	tt.ClickAt(r.X+r.W*0.3, r.Y+r.H/2)

	calls := waitSelectCalls(t, cli, 1)
	if calls[0] != [2]string{parent.Name, child.Name} {
		t.Fatalf("卡片主体选择 = %+v，want %q→%q", calls[0], parent.Name, child.Name)
	}
	if got := shell.app.Snapshot().Proxies.ActiveGroup; got != parent.Name {
		t.Fatalf("卡片主体不应切换工作台：活动组 %q", got)
	}
}

// TestProxiesPage_EnterNestedGroupShowsBreadcrumbAndReturns 断言「进入」切换
// 工作台并显示面包屑，返回后回到父组且保留父组滚动位置。
func TestProxiesPage_EnterNestedGroupShowsBreadcrumbAndReturns(t *testing.T) {
	snap := proxiesNestedSnapshot()
	parent := snap.Proxies.Groups[0].Name
	child := snap.Proxies.Groups[1].Name
	shell, tt := proxiesTester(t, snap, proxiesWidth, proxiesHeight)

	state := showNestedCard(t, shell, tt, parent)
	before, _ := state.Visible()

	enter := locales.ProxiesEnterGroup()
	if info, ok := tt.Access(enter); !ok || info.Disabled {
		t.Fatalf("进入入口未启用：%+v", info)
	}
	if err := tt.Click(enter); err != nil {
		t.Fatalf("点击进入: %v", err)
	}
	settleProxies(shell, tt)

	if got := shell.app.Snapshot().Proxies.ActiveGroup; got != child {
		t.Fatalf("进入后活动组 = %q，want %q", got, child)
	}
	breadcrumb := parent + proxiesBreadcrumbSep + child
	if !tt.HasText(breadcrumb) {
		t.Fatalf("缺少面包屑 %q；文本 %q", breadcrumb, tt.Texts())
	}
	if err := tt.Click(locales.ProxiesBack()); err != nil {
		t.Fatalf("点击返回: %v", err)
	}
	settleProxies(shell, tt)

	if got := shell.app.Snapshot().Proxies.ActiveGroup; got != parent {
		t.Fatalf("返回后活动组 = %q，want %q", got, parent)
	}
	if len(shell.proxies.nav) != 0 {
		t.Fatalf("返回后导航栈未清空：%v", shell.proxies.nav)
	}
	if after, _ := state.Visible(); after != before {
		t.Fatalf("返回后父组滚动位置 %d → %d", before, after)
	}

	// 再次进入后从组栏直接选父组：面包屑与会话内导航一起复位。
	if err := tt.Click(enter); err != nil {
		t.Fatalf("再次进入: %v", err)
	}
	settleProxies(shell, tt)
	if err := tt.Click(parent); err != nil {
		t.Fatalf("点击组栏 %q: %v", parent, err)
	}
	settleProxies(shell, tt)
	if got := shell.app.Snapshot().Proxies.ActiveGroup; got != parent {
		t.Fatalf("组栏切组后活动组 = %q", got)
	}
	if len(shell.proxies.nav) != 0 {
		t.Fatalf("组栏切组后导航栈未清空：%v", shell.proxies.nav)
	}
	if tt.HasText(breadcrumb) {
		t.Fatalf("组栏切组后仍显示面包屑；文本 %q", tt.Texts())
	}
}

// TestProxiesPage_EnterNestedGroupBlocksCycle 断言进入路径上的组不能再次
// 进入，界面给出循环引用提示且工作台保持原状。
func TestProxiesPage_EnterNestedGroupBlocksCycle(t *testing.T) {
	snap := proxiesCycleSnapshot()
	a := snap.Proxies.Groups[0].Name
	b := snap.Proxies.Groups[1].Name
	shell, tt := proxiesTester(t, snap, proxiesWidth, proxiesHeight)

	enter := locales.ProxiesEnterGroup()
	if err := tt.Click(enter); err != nil {
		t.Fatalf("点击进入: %v", err)
	}
	settleProxies(shell, tt)
	if got := shell.app.Snapshot().Proxies.ActiveGroup; got != b {
		t.Fatalf("进入后活动组 = %q，want %q", got, b)
	}

	if !findInGrid(t, tt, locales.ProxiesEnterLoop()) {
		t.Fatalf("循环引用缺少提示；文本 %q", tt.Texts())
	}
	info, ok := tt.Access(enter)
	if !ok || !info.Disabled {
		t.Fatalf("循环引用时进入入口未禁用：%+v", info)
	}
	if err := tt.Click(enter); err == nil {
		settleProxies(shell, tt)
	}
	if got := shell.app.Snapshot().Proxies.ActiveGroup; got != b {
		t.Fatalf("循环引用仍然进入了子组：活动组 %q", got)
	}
	if len(shell.proxies.nav) != 1 {
		t.Fatalf("循环引用改变了导航栈：%v", shell.proxies.nav)
	}

	if err := tt.Click(locales.ProxiesBack()); err != nil {
		t.Fatalf("点击返回: %v", err)
	}
	settleProxies(shell, tt)
	if got := shell.app.Snapshot().Proxies.ActiveGroup; got != a {
		t.Fatalf("返回后活动组 = %q，want %q", got, a)
	}
}

// Configs 实现内核客户端；UI 用例不关心 TUN 状态。
func (c *uiSelectClient) Configs(context.Context) (client.Configs, error) {
	return client.Configs{}, nil
}
