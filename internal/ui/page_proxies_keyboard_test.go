package ui

import (
	"context"
	"sync"
	"testing"
	"time"

	mygoui "github.com/egoist/mygo/ui"

	"github.com/myclash/myclash/internal/app"
	"github.com/myclash/myclash/internal/config/uistate"
	"github.com/myclash/myclash/internal/mihomo/client"
	"github.com/myclash/myclash/locales"
)

// uiKeyClient 是键盘用例的内核客户端：记录选择与测速请求，并在选择后返回
// 一份仍然有效的代理表，让页面在 Enter 之后继续渲染同一组数据。
type uiKeyClient struct {
	mu      sync.Mutex
	groups  map[string]client.Proxy
	selects map[string]int
	delays  map[string]int
}

// Proxies 返回注入时给定的代理表。
func (c *uiKeyClient) Proxies(context.Context) (map[string]client.Proxy, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := make(map[string]client.Proxy, len(c.groups))
	for name, p := range c.groups {
		out[name] = p
	}
	return out, nil
}

// Select 记录一次节点选择，并把组的当前成员改成它。
func (c *uiKeyClient) Select(_ context.Context, group, node string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.selects[node]++
	p := c.groups[group]
	p.Now = node
	c.groups[group] = p
	return nil
}

// Delay 记录一次测速请求。
func (c *uiKeyClient) Delay(_ context.Context, name, _ string, _ int) (int, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.delays[name]++
	return 40, nil
}

// selectCount 返回某个节点被选择的总次数。
func (c *uiKeyClient) selectCount(name string) int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.selects[name]
}

// delayCount 返回某个节点被测速的总次数。
func (c *uiKeyClient) delayCount(name string) int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.delays[name]
}

// newUIKeyClient 用夹具里的组构造代理表，使选择后的回填仍保持同一组。
func newUIKeyClient(g app.GroupView) *uiKeyClient {
	proxies := make(map[string]client.Proxy, len(g.Nodes)+1)
	all := make([]string, 0, len(g.Nodes))
	for _, n := range g.Nodes {
		proxies[n.Name] = client.Proxy{Type: n.Protocol, Alive: n.Available}
		all = append(all, n.Name)
	}
	proxies[g.Name] = client.Proxy{Type: g.Type, Now: g.Now, All: all}
	return &uiKeyClient{
		groups:  proxies,
		selects: map[string]int{},
		delays:  map[string]int{},
	}
}

// proxiesKeyboardTester 打开代理页并注入记录型内核客户端。
func proxiesKeyboardTester(
	t *testing.T, snap app.Snapshot, width, height int,
) (*Shell, *mygoui.Tester, *uiKeyClient) {
	t.Helper()
	cli := newUIKeyClient(snap.Proxies.Groups[0])
	shell := New(app.NewWithState(snap))
	shell.Navigate("/proxies")
	shell.app.SetKernel(nil, cli, 0)
	return shell, mygoui.NewTester(shell.View, width, height), cli
}

// waitProxiesSnapshot 轮询快照直到条件成立；用于等待异步选择回填。
func waitProxiesSnapshot(
	t *testing.T, shell *Shell, tt *mygoui.Tester, cond func(app.Snapshot) bool,
) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for {
		shell.app.FlushForTest()
		tt.Frame()
		if cond(shell.app.Snapshot()) {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("等待代理页状态超时：%+v", shell.app.Snapshot().Proxies.Prefs)
		}
		time.Sleep(2 * time.Millisecond)
	}
}

// proxyCardA11y 返回夹具里某个节点的卡片读屏名，用于断言键盘焦点。
func proxyCardA11y(snap app.Snapshot, group, node string) string {
	for _, g := range snap.Proxies.Groups {
		if g.Name != group {
			continue
		}
		for _, n := range g.Nodes {
			if n.Name != node {
				continue
			}
			childNow, hasChild := "", false
			if n.GroupType != "" {
				childNow, hasChild = nestedGroupNow(snap, n.Name)
			}
			return nodeCardLabel(n, n.Name == g.Now, n.GroupType != "", childNow, hasChild)
		}
	}
	return ""
}

// TestProxiesPage_RailArrowKeysSwitchGroup 覆盖 FR-020 的组栏部分：焦点进入
// 组栏后，上下键切换活动组，工作台随之换成员。
func TestProxiesPage_RailArrowKeysSwitchGroup(t *testing.T) {
	snap := proxiesSnapshot()
	shell, tt := proxiesTester(t, snap, proxiesWidth, proxiesHeight)
	first := snap.Proxies.Groups[0].Name
	second := snap.Proxies.Groups[1].Name

	// 先点组栏第一行：指针按下把焦点放进组栏，同时保持活动组不变。
	if err := tt.Click(first); err != nil {
		t.Fatalf("聚焦组栏 %q: %v", first, err)
	}
	settleProxies(shell, tt)

	tt.Key(0, mygoui.KeyDown)
	settleProxies(shell, tt)
	if got := shell.app.Snapshot().Proxies.ActiveGroup; got != second {
		t.Fatalf("按下键后活动组 = %q，want %q", got, second)
	}
	if !tt.HasText(proxyNodeName(1, 0)) {
		t.Fatalf("按下键后未显示第二组成员；文本 %q", tt.Texts())
	}

	tt.Key(0, mygoui.KeyUp)
	settleProxies(shell, tt)
	if got := shell.app.Snapshot().Proxies.ActiveGroup; got != first {
		t.Fatalf("按上键后活动组 = %q，want %q", got, first)
	}
}

// TestProxiesPage_CmdFFocusesSearch 覆盖 Cmd/Ctrl+F：从页面任意位置聚焦搜索框，
// 之后的输入直接改变搜索词。
func TestProxiesPage_CmdFFocusesSearch(t *testing.T) {
	snap := proxiesSnapshot()
	shell, tt := proxiesTester(t, snap, proxiesWidth, proxiesHeight)

	tt.Key(mygoui.Cmd, mygoui.KeyF)
	if active, _ := tt.TextInputActive(); !active {
		t.Fatalf("Cmd/Ctrl+F 未把焦点交给搜索框；文本 %q", tt.Texts())
	}
	tt.Type("N01")
	settleProxies(shell, tt)
	if got := shell.app.Snapshot().Proxies.Prefs.Query; got != "N01" {
		t.Fatalf("搜索词 = %q，want N01", got)
	}
	if !tt.HasText(proxyNodeName(0, 1)) {
		t.Fatalf("搜索后缺少命中节点；文本 %q", tt.Texts())
	}
}

// TestProxiesPage_EscapeClearsSearchThenLeavesFocus 覆盖 Esc：搜索框非空时先
// 清空，再按一次把焦点交回组栏，随后方向键仍能切组。
func TestProxiesPage_EscapeClearsSearchThenLeavesFocus(t *testing.T) {
	snap := proxiesSnapshot()
	shell, tt := proxiesTester(t, snap, proxiesWidth, proxiesHeight)
	second := snap.Proxies.Groups[1].Name

	tt.Key(mygoui.Cmd, mygoui.KeyF)
	tt.Type("N01")
	settleProxies(shell, tt)

	tt.Key(0, mygoui.KeyEscape)
	settleProxies(shell, tt)
	if got := shell.app.Snapshot().Proxies.Prefs.Query; got != "" {
		t.Fatalf("Esc 后搜索词 = %q，want 空", got)
	}
	if active, _ := tt.TextInputActive(); !active {
		t.Fatal("第一次 Esc 只应清空搜索，不应把焦点移走")
	}

	tt.Key(0, mygoui.KeyEscape)
	settleProxies(shell, tt)
	if active, _ := tt.TextInputActive(); active {
		t.Fatalf("第二次 Esc 未退出搜索框焦点；文本 %q", tt.Texts())
	}

	// 焦点回到组栏后，方向键继续有效。
	tt.Key(0, mygoui.KeyDown)
	settleProxies(shell, tt)
	if got := shell.app.Snapshot().Proxies.ActiveGroup; got != second {
		t.Fatalf("退出搜索后按下键，活动组 = %q，want %q", got, second)
	}
}

// TestProxiesPage_GridArrowKeysMoveFocus 覆盖 FR-020 的网格部分：方向键按
// 列数在卡片之间移动焦点，越界时停在原地。
func TestProxiesPage_GridArrowKeysMoveFocus(t *testing.T) {
	snap := proxiesSnapshot()
	shell, tt := proxiesTester(t, snap, proxiesWidth, proxiesHeight)
	group := snap.Proxies.ActiveGroup
	nodes := groupMemberNames(snap, group)
	// 1180 宽为 4 列：下移一行正好跳过 4 张卡片。
	const cols = 4

	if err := tt.Click(nodes[0]); err != nil {
		t.Fatalf("聚焦第一张卡片: %v", err)
	}
	settleProxies(shell, tt)
	if !tt.Focused(proxyCardA11y(snap, group, nodes[0])) {
		t.Fatalf("点击后焦点不在首张卡片；文本 %q", tt.Texts())
	}

	tt.Key(0, mygoui.KeyRight)
	settleProxies(shell, tt)
	if !tt.Focused(proxyCardA11y(snap, group, nodes[1])) {
		t.Fatalf("右移后焦点未到第二张卡片；文本 %q", tt.Texts())
	}

	tt.Key(0, mygoui.KeyDown)
	settleProxies(shell, tt)
	if !tt.Focused(proxyCardA11y(snap, group, nodes[1+cols])) {
		t.Fatalf("下移后焦点未到 index %d；文本 %q", 1+cols, tt.Texts())
	}

	// 首列左移与首行上移都应停在原地，焦点不会跑到组栏。
	tt.Key(0, mygoui.KeyLeft)
	settleProxies(shell, tt)
	if !tt.Focused(proxyCardA11y(snap, group, nodes[cols])) {
		t.Fatalf("越界左移改变了焦点；文本 %q", tt.Texts())
	}
}

// TestProxiesPage_EnterSelectsSpaceTests 覆盖卡片键盘语义：Enter 走选择，
// Space 只对具体节点发起测速、不改变当前成员。
func TestProxiesPage_EnterSelectsSpaceTests(t *testing.T) {
	for _, density := range []string{uistate.ProxyDensityDetailed, uistate.ProxyDensityCompact} {
		t.Run(density, func(t *testing.T) { checkProxyKeyboardActions(t, density) })
	}
}

func checkProxyKeyboardActions(t *testing.T, density string) {
	t.Helper()
	snap := proxiesSnapshot()
	snap.Proxies.Prefs.Density = density
	shell, tt, cli := proxiesKeyboardTester(t, snap, proxiesWidth, proxiesHeight)
	group := snap.Proxies.Groups[0]
	picked := group.Nodes[1].Name
	target := group.Nodes[2].Name

	if err := tt.Click(group.Nodes[0].Name); err != nil {
		t.Fatalf("聚焦第一张卡片: %v", err)
	}
	settleProxies(shell, tt)

	tt.Key(0, mygoui.KeyRight)
	settleProxies(shell, tt)
	tt.Key(0, mygoui.KeyEnter)
	waitProxiesSnapshot(t, shell, tt, func(s app.Snapshot) bool {
		return s.Proxies.ActiveGroup == group.Name && activeNow(s, group.Name) == picked
	})
	if cli.selectCount(picked) != 1 {
		t.Fatalf("Enter 未对 %q 发起一次选择：%+v", picked, cli.selects)
	}

	// Space 只测速：选中成员保持 Enter 选中的节点。
	tt.Key(0, mygoui.KeyRight)
	settleProxies(shell, tt)
	tt.Key(0, mygoui.KeySpace)
	waitProxiesSnapshot(t, shell, tt, func(app.Snapshot) bool {
		return cli.delayCount(target) > 0
	})
	if cli.selectCount(target) != 0 {
		t.Fatalf("Space 意外选择了节点 %q：%+v", target, cli.selects)
	}
	if got := activeNow(shell.app.Snapshot(), group.Name); got != picked {
		t.Fatalf("Space 后当前成员 = %q，want %q", got, picked)
	}
}

// activeNow 返回指定组在快照里的当前成员。
func activeNow(snap app.Snapshot, group string) string {
	for _, g := range snap.Proxies.Groups {
		if g.Name == group {
			return g.Now
		}
	}
	return ""
}

// TestProxiesPage_NarrowHeadSelectKeyboardOpensAndCloses 覆盖窄窗头部组下拉的
// 键盘操作：Enter 展开、Esc 收起，焦点始终留在触发器上。
func TestProxiesPage_NarrowHeadSelectKeyboardOpensAndCloses(t *testing.T) {
	snap := proxiesSnapshot()
	shell, tt := proxiesTester(t, snap, narrowProxyWidth, 600)
	first := snap.Proxies.Groups[0].Name

	if err := tt.Click(first); err != nil {
		t.Fatalf("聚焦窄窗组下拉: %v", err)
	}
	settleProxies(shell, tt)
	if !tt.HasText(locales.ProxiesGroupMenuTitle()) {
		t.Fatalf("点击未展开组下拉；文本 %q", tt.Texts())
	}

	tt.Key(0, mygoui.KeyEscape)
	settleProxies(shell, tt)
	if tt.HasText(locales.ProxiesGroupMenuTitle()) {
		t.Fatalf("Esc 未收起组下拉；文本 %q", tt.Texts())
	}

	tt.Key(0, mygoui.KeyEnter)
	settleProxies(shell, tt)
	if !tt.HasText(locales.ProxiesGroupMenuTitle()) {
		t.Fatalf("Enter 未重新展开组下拉；文本 %q", tt.Texts())
	}
}

// Configs 实现内核客户端；UI 用例不关心 TUN 状态。
func (c *uiKeyClient) Configs(context.Context) (client.Configs, error) {
	return client.Configs{}, nil
}
