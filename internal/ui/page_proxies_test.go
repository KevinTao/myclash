package ui

import (
	"image"
	"image/draw"
	"math"
	"slices"
	"strings"
	"testing"
	"time"

	mygoui "github.com/egoist/mygo/ui"

	"github.com/myclash/myclash/internal/app"
	"github.com/myclash/myclash/internal/config/uistate"
	"github.com/myclash/myclash/internal/config/verge"
	"github.com/myclash/myclash/internal/ui/theme"
	"github.com/myclash/myclash/locales"
)

// proxiesScreen 是代理页的 1180×760 默认测试窗口。
const (
	proxiesWidth  = 1180
	proxiesHeight = 760
)

func TestProxiesView_PrunesRemovedNodesAndGroups(t *testing.T) {
	s := New(app.New())
	s.proxies.prune([]app.GroupView{
		{Name: "保留组", Nodes: []app.NodeView{{Name: "保留节点"}, {Name: "旧节点"}}},
		{Name: "旧组"},
	})
	keep := s.proxyCardHandle("保留组", "保留节点")
	s.proxyCardHandle("保留组", "旧节点")
	s.proxyCardHandle("旧组", "旧节点")
	s.gridState("旧组")
	grid := s.gridState("保留组")
	grid.Key = func(row int) any { return row }

	s.proxies.prune([]app.GroupView{{Name: "保留组", Nodes: []app.NodeView{{Name: "保留节点"}}}})

	if len(s.proxies.cards) != 1 || s.proxyCardHandle("保留组", "保留节点") != keep {
		t.Fatal("应释放旧节点的焦点句柄，并保留有效节点的句柄")
	}
	if len(s.proxies.grids) != 1 || s.gridState("保留组") != grid || grid.Key != nil {
		t.Fatal("应释放旧组和旧成员回调，并保留有效组的滚动状态")
	}
}

// proxiesSnapshot 构造 11 个组、74 个节点的快照：首个组 7 个成员，
// 其余组 6 或 7 个，总数与现网夹具口径一致。
func proxiesSnapshot() app.Snapshot { return proxiesScaleSnapshot(11, 74) }

// proxiesScaleSnapshot 按组数与唯一节点数生成夹具。首组带有 3 层链路，
// 其余组的当前成员就是自己组里的第一个节点。
func proxiesScaleSnapshot(groups, nodes int) app.Snapshot {
	snap := app.DefaultSnapshot()
	snap.Home.Profile = app.ProfileView{HasProfile: true, Name: "机场 A", Usable: true}
	snap.Run.Phase = app.PhaseReady
	snap.Run.Mode = "rule"

	views := make([]app.GroupView, 0, groups)
	for gi := 0; gi < groups; gi++ {
		count := nodes / groups
		if gi < nodes%groups {
			count++
		}
		members := make([]app.NodeView, 0, count)
		for ni := 0; ni < count; ni++ {
			members = append(members, app.NodeView{
				Name:      proxyNodeName(gi, ni),
				Delay:     40 + (ni%9)*17,
				Available: true,
				Protocol:  "trojan",
				Region:    app.RegionRef{Code: "HK", Label: "香港", Flag: "🇭🇰"},
			})
		}
		views = append(views, app.GroupView{
			Name:       proxyGroupName(gi),
			Type:       "Selector",
			Now:        members[len(members)-1].Name,
			Nodes:      members,
			Selectable: true,
			Stats: app.GroupStats{
				Total: len(members), Available: len(members),
				AverageDelay: members[0].Delay,
			},
		})
	}
	snap.Proxies.Groups = views
	snap.Proxies.ActiveGroup = views[0].Name
	snap.Proxies.ActiveNode = views[0].Now
	snap.Proxies.Prefs = app.ProxiesPrefs{
		ActiveGroup: views[0].Name,
		Sort:        "default",
		Density:     "detailed",
		Filter:      "all",
		Scope:       "group",
	}
	return snap
}

// proxyGroupName 生成稳定的组名，便于断言与断言失败时定位。
func proxyGroupName(i int) string { return "GROUP-" + proxyOrdinal(i) }

// proxyNodeName 生成稳定的节点名；组内唯一，跨组可重名。
func proxyNodeName(gi, ni int) string {
	return proxyGroupName(gi) + "-N" + proxyOrdinal(ni)
}

// proxyOrdinal 把 0～99 补成两位数字。
func proxyOrdinal(n int) string {
	return string(rune('0'+n/10)) + string(rune('0'+n%10))
}

// proxiesTester 打开代理页并返回外壳与测试器。
func proxiesTester(t *testing.T, snap app.Snapshot, width, height int) (*Shell, *mygoui.Tester) {
	t.Helper()
	shell := New(app.NewWithState(snap))
	shell.Navigate("/proxies")
	return shell, mygoui.NewTester(shell.View, width, height)
}

// settleProxies 让 app 队列提交后再画一帧，模拟真实事件循环的先后顺序。
func settleProxies(shell *Shell, tt *mygoui.Tester) {
	shell.app.FlushForTest()
	tt.Frame()
}

// firstRowColumns 数出首个网格行里的卡片数：这些文本的纵坐标相同。
func firstRowColumns(t *testing.T, tt *mygoui.Tester, names []string) int {
	t.Helper()
	minY := float32(math.MaxFloat32)
	for _, name := range names {
		r, ok := tt.Find(name)
		if !ok || r.X <= proxiesGridLeft {
			continue
		}
		if r.Y < minY {
			minY = r.Y
		}
	}
	if minY == float32(math.MaxFloat32) {
		t.Fatalf("网格里没有任何节点；文本 %q", tt.Texts())
	}
	cols := 0
	for _, name := range names {
		r, ok := tt.Find(name)
		if ok && r.X > proxiesGridLeft && math.Abs(float64(r.Y-minY)) < 1 {
			cols++
		}
	}
	return cols
}

// groupMemberNames 返回某个组在夹具里的全部节点名。
func groupMemberNames(snap app.Snapshot, group string) []string {
	for _, g := range snap.Proxies.Groups {
		if g.Name != group {
			continue
		}
		names := make([]string, 0, len(g.Nodes))
		for _, n := range g.Nodes {
			names = append(names, n.Name)
		}
		return names
	}
	return nil
}

func TestProxiesPage_RailListsEveryGroupAtDefaultSize(t *testing.T) {
	snap := proxiesSnapshot()
	_, tt := proxiesTester(t, snap, proxiesWidth, proxiesHeight)

	for _, g := range snap.Proxies.Groups {
		if !tt.HasText(g.Name) {
			t.Fatalf("组栏缺少 %q；文本 %q", g.Name, tt.Texts())
		}
	}
}

func TestProxiesPage_GridShowsFourColumnsAt1180(t *testing.T) {
	snap := proxiesSnapshot()
	_, tt := proxiesTester(t, snap, proxiesWidth, proxiesHeight)

	names := groupMemberNames(snap, snap.Proxies.ActiveGroup)
	if got := firstRowColumns(t, tt, names); got != 4 {
		t.Fatalf("1180 宽首行 %d 列，want 4；文本 %q", got, tt.Texts())
	}
}

func TestProxiesPage_GridShowsThreeColumnsAt900(t *testing.T) {
	snap := proxiesSnapshot()
	_, tt := proxiesTester(t, snap, 900, 600)

	names := groupMemberNames(snap, snap.Proxies.ActiveGroup)
	if got := firstRowColumns(t, tt, names); got != 3 {
		t.Fatalf("900 宽首行 %d 列，want 3；文本 %q", got, tt.Texts())
	}
}

func TestProxiesPage_CompactListReflowsOnResize(t *testing.T) {
	snap := proxiesScaleSnapshot(2, 40)
	snap.Proxies.Prefs.Density = uistate.ProxyDensityCompact
	group := snap.Proxies.Groups[0]
	shell, tt := proxiesTester(t, snap, proxiesWidth, 600)
	for _, size := range []struct{ width, columns int }{
		{1180, 4}, {1040, 3}, {900, 3}, {830, 2}, {narrowProxyWidth, 2}, {1180, 4},
	} {
		tt.SetSize(size.width, 600)
		if got := shell.proxies.cols; got != size.columns {
			t.Fatalf("窗口宽 %d 时列数 = %d，want %d", size.width, got, size.columns)
		}
		first, firstOK := tt.AccessByRole(mygoui.RoleButton, proxyCardA11y(snap, group.Name, group.Nodes[0].Name))
		last, lastOK := tt.AccessByRole(mygoui.RoleButton, proxyCardA11y(snap, group.Name, group.Nodes[size.columns-1].Name))
		next, nextOK := tt.AccessByRole(mygoui.RoleButton, proxyCardA11y(snap, group.Name, group.Nodes[size.columns].Name))
		if !firstOK || !lastOK || !nextOK || first.Bounds.H != theme.TableRowHeight ||
			first.Bounds.Y != last.Bounds.Y || next.Bounds.Y != first.Bounds.Y+first.Bounds.H ||
			last.Bounds.X+last.Bounds.W > float32(size.width) {
			t.Fatalf("窗口宽 %d 时紧凑行应等高、连续且不溢出，首项 %+v，末项 %+v，下一行 %+v",
				size.width, first.Bounds, last.Bounds, next.Bounds)
		}
	}
}

func TestProxiesPage_NodeModesKeepGroupSwitchAndLatencyActions(t *testing.T) {
	for _, density := range []string{uistate.ProxyDensityDetailed, uistate.ProxyDensityCompact} {
		t.Run(density, func(t *testing.T) { checkGroupSwitchAndLatencyActions(t, density) })
	}
}

func checkGroupSwitchAndLatencyActions(t *testing.T, density string) {
	t.Helper()
	snap := proxiesScaleSnapshot(2, 16)
	snap.Proxies.Prefs.Density = density
	shell, tt := proxiesTester(t, snap, narrowProxyWidth, 600)
	group := snap.Proxies.Groups[1]
	first, second := group.Nodes[0], group.Nodes[1]
	cli := &uiDelayClient{calls: make(map[string]int), delays: map[string]int{first.Name: 33, second.Name: 64}}
	shell.app.SetKernel(&uiFakeEngine{}, cli, 7897)
	if err := tt.Click(railLabel(snap.Proxies.Groups[0], snap.Proxies.Prefs)); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click(proxyGroupMenuLabel(group, snap.Proxies.Prefs)); err != nil {
		t.Fatal(err)
	}
	settleProxies(shell, tt)
	if got := shell.app.Snapshot().Proxies.ActiveGroup; got != group.Name || !tt.HasText(second.Name) {
		t.Fatalf("窄窗切组后应显示目标组节点，当前组 %q，文本 %q", got, tt.Texts())
	}
	if err := tt.Click(locales.ProxiesDelay(second.Delay)); err != nil {
		t.Fatalf("点击延时测速: %v", err)
	}
	waitForApp(t, shell.app, func(s app.Snapshot) bool { return s.Proxies.AllGroups[1].Nodes[1].Delay == 64 })
	tt.Frame()
	if !tt.HasText(locales.ProxiesDelay(64)) {
		t.Fatalf("节点列表应更新测速结果，文本 %q", tt.Texts())
	}
	if err := tt.Click(locales.ProxiesTestGroup()); err != nil {
		t.Fatalf("点击整组测速: %v", err)
	}
	waitForApp(t, shell.app, func(s app.Snapshot) bool { return s.Proxies.AllGroups[1].Nodes[0].Delay == 33 })
	if got := shell.app.Snapshot().Proxies.AllGroups[1].Now; got != group.Now {
		t.Fatalf("测速改变了所选节点，得到 %q，原节点 %q", got, group.Now)
	}
}

func TestProxiesPage_SwitchGroupShowsOnlyItsMembers(t *testing.T) {
	snap := proxiesSnapshot()
	shell, tt := proxiesTester(t, snap, proxiesWidth, proxiesHeight)
	target := snap.Proxies.Groups[1].Name

	if err := tt.Click(target); err != nil {
		t.Fatalf("点击组 %q: %v", target, err)
	}
	settleProxies(shell, tt)

	if got := shell.app.Snapshot().Proxies.ActiveGroup; got != target {
		t.Fatalf("活动组 = %q，want %q", got, target)
	}
	if !tt.HasText(proxyNodeName(1, 0)) {
		t.Fatalf("切组后未显示该组成员；文本 %q", tt.Texts())
	}
	if r, ok := tt.Find(proxyNodeName(0, 1)); ok && r.X > proxiesGridLeft {
		t.Fatalf("切组后仍显示旧组成员；文本 %q", tt.Texts())
	}
}

func TestProxiesPage_CardClickDoesNotFailOnSelectableGroup(t *testing.T) {
	snap := proxiesSnapshot()
	shell, tt := proxiesTester(t, snap, proxiesWidth, proxiesHeight)
	node := proxyNodeName(0, 1)

	if err := tt.Click(node); err != nil {
		t.Fatalf("点击节点 %q: %v", node, err)
	}
	settleProxies(shell, tt)

	// 没有内核客户端时选择不会写回，页面必须保持可交互且不产生错误通知。
	if len(shell.app.Snapshot().Notices) != 0 {
		t.Fatalf("选择节点产生了通知：%+v", shell.app.Snapshot().Notices)
	}
	if !tt.HasText(node) {
		t.Fatalf("点击后节点消失；文本 %q", tt.Texts())
	}
}

func TestProxiesPage_PathBarShowsChainAndUpdatesOnSwitch(t *testing.T) {
	snap := proxiesSnapshot()
	active := snap.Proxies.Groups[0]
	snap.Proxies.Chain = app.ChainView{
		Steps: []app.ChainStep{
			{Name: "CHAIN-ROOT", Kind: app.ChainStepGroup, Available: true},
			{Name: "CHAIN-LEAF", Kind: app.ChainStepNode, Delay: 42, Available: true},
		},
		Terminal: app.NodeView{Name: "CHAIN-LEAF", Delay: 42, Available: true},
		Depth:    1,
	}
	snap.Proxies.ActiveNode = active.Now
	snap.Proxies.ActiveDelay = 42
	snap.Proxies.ActiveAvailable = true

	shell, tt := proxiesTester(t, snap, proxiesWidth, proxiesHeight)
	for _, want := range []string{"CHAIN-ROOT", "CHAIN-LEAF", proxiesChainSep} {
		if !tt.HasText(want) {
			t.Fatalf("链路条缺少 %q；文本 %q", want, tt.Texts())
		}
	}

	target := snap.Proxies.Groups[2].Name
	if err := tt.Click(target); err != nil {
		t.Fatalf("点击组 %q: %v", target, err)
	}
	settleProxies(shell, tt)

	if tt.HasText("CHAIN-ROOT") || tt.HasText("CHAIN-LEAF") {
		t.Fatalf("切组后链路条仍是旧链路；文本 %q", tt.Texts())
	}
	if got := shell.app.Snapshot().Proxies.Chain.Steps; len(got) == 0 ||
		got[0].Name != target {
		t.Fatalf("切组后链路条未更新：%+v", got)
	}
}

func TestProxiesPage_PathBarReportsChainError(t *testing.T) {
	snap := proxiesSnapshot()
	snap.Proxies.Chain = app.ChainView{
		Steps: []app.ChainStep{
			{Name: "CHAIN-ROOT", Kind: app.ChainStepGroup, Available: true},
		},
		Depth: 1,
		Loop:  true,
	}
	_, tt := proxiesTester(t, snap, proxiesWidth, proxiesHeight)

	if !tt.HasText(locales.ProxiesChainError()) {
		t.Fatalf("链路异常未提示；文本 %q", tt.Texts())
	}
	if !tt.HasText("CHAIN-ROOT") {
		t.Fatalf("链路异常时应保留已解析的层级；文本 %q", tt.Texts())
	}
}

func TestProxiesPage_LocateActivatesGroupAndHighlightsFor2Seconds(t *testing.T) {
	snap := proxiesSnapshot()
	shell, tt := proxiesTester(t, snap, proxiesWidth, proxiesHeight)
	target := snap.Proxies.Groups[len(snap.Proxies.Groups)-1].Name

	shell.app.LocateProxyGroup(target)
	settleProxies(shell, tt)
	settleProxies(shell, tt)

	if got := shell.app.Snapshot().Proxies.ActiveGroup; got != target {
		t.Fatalf("定位后活动组 = %q，want %q", got, target)
	}
	if !shell.isGroupHighlighted(target, tt.Now()) {
		t.Fatal("定位后未点亮目标组高亮")
	}
	// 组栏与工作台标题同时高亮：标题旁的「已定位」徽标让颜色不是唯一线索，
	// 也让读屏器能读出刚刚定位到这里。
	if !tt.HasText(locales.ProxiesLocated()) {
		t.Fatalf("工作台标题未标记定位；文本 %q", tt.Texts())
	}
	if !tt.HasText(proxyNodeName(len(snap.Proxies.Groups)-1, 0)) {
		t.Fatalf("定位后未显示目标组成员；文本 %q", tt.Texts())
	}

	tt.Advance(1500 * time.Millisecond)
	if !shell.isGroupHighlighted(target, tt.Now()) || !tt.HasText(locales.ProxiesLocated()) {
		t.Fatal("2 秒尚未到期时高亮提前熄灭")
	}
	tt.Advance(600 * time.Millisecond)
	tt.Frame()
	if shell.isGroupHighlighted(target, tt.Now()) {
		t.Fatal("超过 2 秒后高亮未自动熄灭")
	}
	if tt.HasText(locales.ProxiesLocated()) {
		t.Fatalf("高亮熄灭后标题仍显示定位徽标；文本 %q", tt.Texts())
	}
}

// TestProxiesPage_LocateClearsConflictingFiltersAndScrollsRail 覆盖 FR-016：
// 目标组被搜索/地区/状态筛选遮挡时自动放宽条件，并把组栏滚到目标行。
func TestProxiesPage_LocateClearsConflictingFiltersAndScrollsRail(t *testing.T) {
	// 组数超过一屏，才能验证组栏滚动到目标行。
	snap := proxiesScaleSnapshot(30, 210)
	last := len(snap.Proxies.Groups) - 1
	target := snap.Proxies.Groups[last].Name
	// 目标组成员全部不可用且未测：在「仅可用」筛选下会被完全隐藏。
	for i := range snap.Proxies.Groups[last].Nodes {
		snap.Proxies.Groups[last].Nodes[i].Available = false
		snap.Proxies.Groups[last].Nodes[i].Delay = 0
	}
	snap.Proxies.Groups[last].Now = ""

	shell := New(app.NewWithState(snap))
	shell.Navigate("/proxies")
	// 通过 app 制造冲突筛选，而不是直接改快照：只有 app 的 allGroups
	// 保留完整成员，定位放宽条件后目标组才能重新列出成员。
	shell.app.SetProxyQuery("不存在的节点")
	shell.app.SetProxyRegion("香港")
	shell.app.SetProxyFilter(uistate.ProxyFilterAvailable)
	shell.app.FlushForTest()
	tt := mygoui.NewTester(shell.View, proxiesWidth, proxiesHeight)

	if tt.HasText(locales.ProxiesLocated()) {
		t.Fatal("定位前不应显示定位徽标")
	}

	shell.app.LocateProxyGroup(target)
	settleProxies(shell, tt)
	settleProxies(shell, tt)

	prefs := shell.app.Snapshot().Proxies.Prefs
	if prefs.Query != "" || prefs.Region != "" || prefs.Filter != uistate.ProxyFilterAll {
		t.Fatalf("定位未清除冲突筛选：query=%q region=%q filter=%q",
			prefs.Query, prefs.Region, prefs.Filter)
	}
	if shell.filter != "" {
		t.Fatalf("定位后搜索框未清空：%q", shell.filter)
	}
	if got := shell.app.Snapshot().Proxies.ActiveGroup; got != target {
		t.Fatalf("定位后活动组 = %q，want %q", got, target)
	}
	if first, visibleLast := shell.proxies.rail.Visible(); last < first || last > visibleLast {
		t.Fatalf("组栏未滚到目标行：目标 %d，可见 %d–%d", last, first, visibleLast)
	}
	if !tt.HasText(proxyNodeName(last, 0)) {
		t.Fatalf("放宽筛选后目标组成员仍不可见；文本 %q", tt.Texts())
	}
	if !tt.HasText(locales.ProxiesLocated()) {
		t.Fatalf("工作台标题未标记定位；文本 %q", tt.Texts())
	}
}

func TestProxiesPage_PortFallback_ShowsNotice(t *testing.T) {
	snap := proxiesSnapshot()
	snap.Run.PortFallback = true
	snap.Run.PreferredPort = 7897
	snap.Run.MixedPort = 17897

	_, tt := proxiesTester(t, snap, proxiesWidth, proxiesHeight)
	if !tt.HasText(locales.PortFallbackNotice(7897, 17897)) {
		t.Fatalf("未提示端口回退；文本 %q", tt.Texts())
	}
}

func TestProxiesPage_ToolbarShowsModesAndFilter(t *testing.T) {
	snap := proxiesSnapshot()
	_, tt := proxiesTester(t, snap, proxiesWidth, proxiesHeight)

	for _, want := range []string{
		locales.TrayModeRule(), locales.TrayModeGlobal(), locales.TrayModeDirect(),
		locales.ProxiesTestAll(),
	} {
		if !tt.HasText(want) {
			t.Fatalf("工具栏缺少 %q；文本 %q", want, tt.Texts())
		}
	}
}

func TestProxiesPage_FilterWithNoMatch_ExplainsWhy(t *testing.T) {
	snap := proxiesSnapshot()
	snap.Proxies.Prefs.Query = "不存在的节点"
	for gi := range snap.Proxies.Groups {
		snap.Proxies.Groups[gi].Nodes = nil
	}

	_, tt := proxiesTester(t, snap, proxiesWidth, proxiesHeight)
	if !tt.HasText(locales.ProxiesNoMatch("不存在的节点")) {
		t.Fatalf("未提示无匹配；文本 %q", tt.Texts())
	}
	if !tt.HasText(locales.ProxiesClearFilter()) {
		t.Fatalf("缺少清除筛选入口；文本 %q", tt.Texts())
	}
}

// proxiesGridLeft 是网格内容区的左边界：页面内边距 + 组栏 + 两栏间距。
// 用它把组栏里与网格重名的文本排除在网格断言之外。
const proxiesGridLeft float32 = 22 + 248 + 16

// TestProxiesPage_TwoColumnGeometry 校验布局契约里的关键尺寸：
// 组栏 248、卡片间距 10、窄窗卡片不窄于 184，且网格不越出窗口右边缘。
func TestProxiesPage_TwoColumnGeometry(t *testing.T) {
	cases := []struct {
		width  int
		height int
		minGap float32
	}{
		{proxiesWidth, proxiesHeight, 210},
		{900, 600, 194},
	}
	for _, tc := range cases {
		snap := proxiesSnapshot()
		_, tt := proxiesTester(t, snap, tc.width, tc.height)

		rail, ok := tt.Find(snap.Proxies.Groups[0].Name)
		if !ok {
			t.Fatalf("%d 宽：组栏缺少首个组；文本 %q", tc.width, tt.Texts())
		}
		if rail.X < theme.PagePaddingX-1 ||
			rail.X+rail.W > theme.PagePaddingX+theme.ProxiesRailWidth {
			t.Fatalf("%d 宽：组名 %+v 不在 248 DIP 的组栏内", tc.width, rail)
		}

		first, ok1 := tt.Find(proxyNodeName(0, 0))
		second, ok2 := tt.Find(proxyNodeName(0, 1))
		if !ok1 || !ok2 {
			t.Fatalf("%d 宽：网格缺少首行卡片；文本 %q", tc.width, tt.Texts())
		}
		gap := second.X - first.X
		if gap < tc.minGap {
			t.Fatalf("%d 宽：相邻卡片起点间距 %.1f，want ≥ %.1f", tc.width, gap, tc.minGap)
		}
		if second.X+second.W > float32(tc.width)-theme.PagePaddingX+1 {
			t.Fatalf("%d 宽：卡片越出右边缘 %+v", tc.width, second)
		}
	}
}

// proxiesRichSnapshot 是 US2 的检索夹具：首组 10 个成员覆盖 3 种协议、
// 8 个地区（含「未标注」）、未测、不可用与订阅信息类节点。
func proxiesRichSnapshot() app.Snapshot {
	snap := proxiesSnapshot()
	hk := func(code, label, flag string) app.RegionRef {
		return app.RegionRef{Code: code, Label: label, Flag: flag}
	}
	nodes := []app.NodeView{
		{Name: "🇭🇰 香港 01", Protocol: "hy2", Delay: 42, Available: true,
			Region: hk("HK", "香港", "🇭🇰")},
		{Name: "🇭🇰 香港 02", Protocol: "hy2", Delay: 88, Available: true,
			Region: hk("HK", "香港", "🇭🇰")},
		{Name: "🇭🇰 香港 03", Protocol: "hy2", Available: true,
			Region: hk("HK", "香港", "🇭🇰")},
		{Name: "🇯🇵 日本 01", Protocol: "trojan", Delay: 120, Available: true,
			Region: hk("JP", "日本", "🇯🇵")},
		{Name: "🇸🇬 新加坡 01", Protocol: "anytls", Delay: 160, Available: true,
			Region: hk("SG", "新加坡", "🇸🇬")},
		{Name: "🇺🇸 美国 01", Protocol: "trojan", Delay: 320, Available: true,
			Region: hk("US", "美国", "🇺🇸")},
		{Name: "🇩🇪 德国 01", Protocol: "trojan", Available: false,
			Region: hk("DE", "德国", "🇩🇪")},
		{Name: "🇬🇧 英国 01", Delay: 55, Available: true,
			Region: hk("GB", "英国", "🇬🇧")},
		{Name: "🇫🇷 法国 01", Protocol: "trojan", Delay: 75, Available: true,
			Region: hk("FR", "法国", "🇫🇷")},
		{Name: "剩余流量：100 GB", Available: true},
	}
	first := &snap.Proxies.Groups[0]
	first.Nodes = nodes
	first.Now = nodes[0].Name
	first.Stats = app.GroupStats{Total: 10, Available: 9, Untested: 2, Attention: 2}
	snap.Proxies.ActiveNode = nodes[0].Name
	snap.Proxies.ActiveGroup = first.Name
	snap.Proxies.Prefs.ActiveGroup = first.Name
	snap.Proxies.Regions = []app.RegionFacet{
		{Code: "HK", Label: "香港", Flag: "🇭🇰", Count: 3},
		{Code: "DE", Label: "德国", Flag: "🇩🇪", Count: 1},
		{Code: "FR", Label: "法国", Flag: "🇫🇷", Count: 1},
		{Code: "GB", Label: "英国", Flag: "🇬🇧", Count: 1},
		{Code: "JP", Label: "日本", Flag: "🇯🇵", Count: 1},
		{Code: "SG", Label: "新加坡", Flag: "🇸🇬", Count: 1},
		{Code: "US", Label: "美国", Flag: "🇺🇸", Count: 1},
		{Label: "未标注", Count: 1},
	}
	return snap
}

// findInGrid 报告网格区域里是否有这段文本，排除组栏里的同名文本。
func findInGrid(t *testing.T, tt *mygoui.Tester, text string) bool {
	t.Helper()
	r, ok := tt.Find(text)
	return ok && r.X > proxiesGridLeft
}

// TestProxiesPage_DetailedCardsShowProtocolAndRegion 断言详细密度卡片常驻
// 显示协议与地区，未识别时显示明确占位（FR-004）。
func TestProxiesPage_DetailedCardsShowProtocolAndRegion(t *testing.T) {
	snap := proxiesRichSnapshot()
	_, tt := proxiesTester(t, snap, proxiesWidth, proxiesHeight)

	for _, want := range []string{
		"hy2", "trojan", "anytls",
		"🇭🇰 香港", "🇯🇵 日本",
		locales.ProxiesProtocolUnknown(), locales.ProxiesRegionUnknown(),
	} {
		if !findInGrid(t, tt, want) {
			t.Fatalf("卡片缺少 %q；文本 %q", want, tt.Texts())
		}
	}
	if !tt.HasText("剩余流量：100 GB") {
		t.Fatalf("订阅信息类节点被隐藏；文本 %q", tt.Texts())
	}
}

// TestProxiesPage_CompactDensityHidesChips 断言紧凑密度只保留名称与延时，
// 切回详细后协议与地区重新出现。
func TestProxiesPage_CompactDensityHidesChips(t *testing.T) {
	snap := proxiesRichSnapshot()
	snap.Proxies.Prefs.Density = "compact"

	shell, tt := proxiesTester(t, snap, proxiesWidth, proxiesHeight)
	if findInGrid(t, tt, "hy2") {
		t.Fatalf("紧凑密度不应显示协议 chip；文本 %q", tt.Texts())
	}
	if !tt.HasText("🇭🇰 香港 01") {
		t.Fatalf("紧凑密度缺少节点名；文本 %q", tt.Texts())
	}

	if err := tt.Click(locales.ProxiesDensityDetailed()); err != nil {
		t.Fatalf("切换详细密度: %v", err)
	}
	settleProxies(shell, tt)
	if got := shell.app.Snapshot().Proxies.Prefs.Density; got != "detailed" {
		t.Fatalf("密度偏好 = %q，want detailed", got)
	}
	if !tt.HasText("hy2") {
		t.Fatalf("切回详细后未显示协议；文本 %q", tt.Texts())
	}
}

// TestProxiesPage_SortControlReordersCards 通过排序控件的可读标签驱动四种
// 排序，断言偏好写回与「按延时」的实际顺序。
func TestProxiesPage_SortControlReordersCards(t *testing.T) {
	snap := proxiesRichSnapshot()
	shell, tt := proxiesTester(t, snap, proxiesWidth, proxiesHeight)

	if err := tt.Click(locales.ProxiesSortLabel()); err != nil {
		t.Fatalf("展开排序下拉: %v", err)
	}
	if err := tt.Click(locales.ProxiesSortDelay()); err != nil {
		t.Fatalf("选择按延时: %v", err)
	}
	settleProxies(shell, tt)

	view := shell.app.Snapshot().Proxies
	if view.Prefs.Sort != "delay" {
		t.Fatalf("排序偏好 = %q，want delay", view.Prefs.Sort)
	}
	got := gridNodeNames(view.Groups[0])
	want := []string{
		"🇭🇰 香港 01", "🇬🇧 英国 01", "🇫🇷 法国 01", "🇭🇰 香港 02",
		"🇯🇵 日本 01", "🇸🇬 新加坡 01", "🇺🇸 美国 01",
	}
	if !slices.Equal(got[:len(want)], want) || got[len(got)-1] != "🇩🇪 德国 01" {
		t.Fatalf("按延时顺序 = %v", got)
	}

	// 名称排序：旗帜代码决定先后，订阅信息类排最后。
	if err := tt.Click(locales.ProxiesSortLabel()); err != nil {
		t.Fatalf("再次展开排序下拉: %v", err)
	}
	if err := tt.Click(locales.ProxiesSortName()); err != nil {
		t.Fatalf("选择按名称: %v", err)
	}
	settleProxies(shell, tt)
	got = gridNodeNames(shell.app.Snapshot().Proxies.Groups[0])
	if got[0] != "剩余流量：100 GB" || got[len(got)-1] != "🇺🇸 美国 01" {
		t.Fatalf("按名称顺序 = %v", got)
	}

	// 地区排序：成员最多的香港排在最前。
	if err := tt.Click(locales.ProxiesSortLabel()); err != nil {
		t.Fatalf("第三次展开排序下拉: %v", err)
	}
	if err := tt.Click(locales.ProxiesSortRegion()); err != nil {
		t.Fatalf("选择按地区: %v", err)
	}
	settleProxies(shell, tt)
	got = gridNodeNames(shell.app.Snapshot().Proxies.Groups[0])
	for _, name := range got[:3] {
		if !strings.Contains(name, "香港") {
			t.Fatalf("按地区排序前三个应都是香港节点：%v", got)
		}
	}
}

// TestProxiesPage_FilterControlNarrowsMembers 驱动四种状态筛选并断言成员数。
func TestProxiesPage_FilterControlNarrowsMembers(t *testing.T) {
	cases := []struct {
		label string
		want  int
	}{
		{locales.ProxiesFilterAvailable(), 7},
		{locales.ProxiesFilterUntested(), 2},
		{locales.ProxiesFilterAttention(), 2},
	}
	for _, tc := range cases {
		snap := proxiesRichSnapshot()
		shell, tt := proxiesTester(t, snap, proxiesWidth, proxiesHeight)
		if err := tt.Click(locales.ProxiesFilterLabel()); err != nil {
			t.Fatalf("展开筛选下拉: %v", err)
		}
		if err := tt.Click(tc.label); err != nil {
			t.Fatalf("选择 %q: %v", tc.label, err)
		}
		settleProxies(shell, tt)
		view := shell.app.Snapshot().Proxies
		if got := len(view.Groups[0].Nodes); got != tc.want {
			t.Fatalf("%q 后成员 = %d，want %d", tc.label, got, tc.want)
		}
		if view.Groups[0].Stats.Total != 10 {
			t.Fatalf("%q 影响了组统计：%+v", tc.label, view.Groups[0].Stats)
		}
	}
}

// TestProxiesPage_RegionBarFiltersAndTogglesOff 断言地区 chip 单选、再次点击
// 取消，并且筛选不影响组统计与地区计数。
func TestProxiesPage_RegionBarFiltersAndTogglesOff(t *testing.T) {
	snap := proxiesRichSnapshot()
	shell, tt := proxiesTester(t, snap, proxiesWidth, proxiesHeight)

	chip := "🇭🇰 香港"
	if err := tt.Click(chip); err != nil {
		t.Fatalf("点击地区 chip: %v", err)
	}
	settleProxies(shell, tt)
	view := shell.app.Snapshot().Proxies
	if view.Prefs.Region != "香港" {
		t.Fatalf("地区偏好 = %q，want 香港", view.Prefs.Region)
	}
	if got := len(view.Groups[0].Nodes); got != 3 {
		t.Fatalf("香港节点 = %d，want 3", got)
	}
	if findInGrid(t, tt, "🇯🇵 日本 01") {
		t.Fatalf("地区筛选后仍显示日本节点；文本 %q", tt.Texts())
	}
	if !tt.HasText(locales.ProxiesClearFilter()) {
		t.Fatalf("缺少清除筛选入口；文本 %q", tt.Texts())
	}

	if err := tt.Click(chip); err != nil {
		t.Fatalf("再次点击地区 chip: %v", err)
	}
	settleProxies(shell, tt)
	if got := shell.app.Snapshot().Proxies.Prefs.Region; got != "" {
		t.Fatalf("再次点击后地区偏好 = %q，want 空", got)
	}
	if got := len(shell.app.Snapshot().Proxies.Groups[0].Nodes); got != 10 {
		t.Fatalf("取消地区筛选后成员 = %d，want 10", got)
	}
}

// TestProxiesPage_RegionBarOtherMenuListsRest 断言前 6 个之外的地区进入
// 「其他 N」下拉，并可直接选中。
func TestProxiesPage_RegionBarOtherMenuListsRest(t *testing.T) {
	snap := proxiesRichSnapshot()
	shell, tt := proxiesTester(t, snap, proxiesWidth, proxiesHeight)

	more := locales.ProxiesRegionMore(2)
	if !tt.HasText(more) {
		t.Fatalf("缺少「%s」入口；文本 %q", more, tt.Texts())
	}
	if err := tt.Click(more); err != nil {
		t.Fatalf("展开其他地区: %v", err)
	}
	if !tt.HasText(locales.ProxiesRegionMenuTitle()) {
		t.Fatalf("其他地区下拉未展开；文本 %q", tt.Texts())
	}
	if err := tt.Click("🇺🇸 美国，1"); err != nil {
		t.Fatalf("选择美国: %v", err)
	}
	settleProxies(shell, tt)
	view := shell.app.Snapshot().Proxies
	if view.Prefs.Region != "美国" {
		t.Fatalf("地区偏好 = %q，want 美国", view.Prefs.Region)
	}
	if got := len(view.Groups[0].Nodes); got != 1 {
		t.Fatalf("美国节点 = %d，want 1", got)
	}
}

// TestProxiesPage_ScopeSegmentAndAllScopeSearch 断言作用域 segmented 能写回
// 偏好；「全部」作用域搜索时组栏标出命中数，并切到首个命中组。
func TestProxiesPage_ScopeSegmentAndAllScopeSearch(t *testing.T) {
	snap := proxiesRichSnapshot()
	shell, tt := proxiesTester(t, snap, proxiesWidth, proxiesHeight)

	if err := tt.Click(locales.ProxiesScopeAll()); err != nil {
		t.Fatalf("切换全部作用域: %v", err)
	}
	settleProxies(shell, tt)
	if got := shell.app.Snapshot().Proxies.Prefs.Scope; got != "all" {
		t.Fatalf("作用域 = %q，want all", got)
	}

	// 切到没有 hy2 节点的组，再搜索 hy2：应自动落回首个命中组。
	if err := tt.Click(proxyGroupName(1)); err != nil {
		t.Fatalf("切换到第二个组: %v", err)
	}
	settleProxies(shell, tt)
	shell.app.SetProxyQuery("hy2")
	settleProxies(shell, tt)
	settleProxies(shell, tt)

	view := shell.app.Snapshot().Proxies
	if view.ActiveGroup != proxyGroupName(0) {
		t.Fatalf("全部作用域搜索后活动组 = %q，want %q", view.ActiveGroup, proxyGroupName(0))
	}
	if got := view.Groups[0].MatchCount; got != 3 {
		t.Fatalf("首个组命中数 = %d，want 3", got)
	}
	if !tt.HasText(locales.ProxiesRailMatches(3)) {
		t.Fatalf("组栏缺少命中数标注；文本 %q", tt.Texts())
	}
	if !tt.HasText("🇭🇰 香港 01") {
		t.Fatalf("命中组未显示成员；文本 %q", tt.Texts())
	}
}

// TestProxiesPage_ClearFiltersRestoresAllMembers 断言工具条清空入口同时清掉
// 搜索词、地区与状态筛选。
func TestProxiesPage_ClearFiltersRestoresAllMembers(t *testing.T) {
	snap := proxiesRichSnapshot()
	shell, tt := proxiesTester(t, snap, proxiesWidth, proxiesHeight)
	shell.app.SetProxyQuery("hy2")
	settleProxies(shell, tt)
	if got := len(shell.app.Snapshot().Proxies.Groups[0].Nodes); got != 3 {
		t.Fatalf("搜索后成员 = %d，want 3", got)
	}

	if err := tt.Click(locales.ProxiesClearFilter()); err != nil {
		t.Fatalf("点击清除筛选: %v", err)
	}
	settleProxies(shell, tt)
	view := shell.app.Snapshot().Proxies
	if view.Prefs.Query != "" || view.Prefs.Region != "" || view.Prefs.Filter != "all" {
		t.Fatalf("筛选未清空：%+v", view.Prefs)
	}
	if got := len(view.Groups[0].Nodes); got != 10 {
		t.Fatalf("清空后成员 = %d，want 10", got)
	}
}

// gridNodeNames 返回快照里某个组的成员名，便于断言排序结果。
func gridNodeNames(g app.GroupView) []string {
	out := make([]string, 0, len(g.Nodes))
	for _, n := range g.Nodes {
		out = append(out, n.Name)
	}
	return out
}

// narrowProxyWidth 是内容宽刚好小于 760 的窗口宽：减去左右页面内边距 44 后
// 内容宽 716，组栏应折叠为工作台头部的组选择下拉。
const narrowProxyWidth = 760

func TestProxiesPage_GroupSurfaceFollowsGlassStyle(t *testing.T) {
	for _, layout := range []struct {
		name  string
		width int
	}{{"rail", proxiesWidth}, {"dropdown", narrowProxyWidth}} {
		t.Run(layout.name, func(t *testing.T) {
			snap := proxiesScaleSnapshot(6, 12)
			shell, tt := proxiesTester(t, snap, layout.width, 600)
			tt.SetPreferences(mygoui.Preferences{ReduceMotion: true})
			group := snap.Proxies.Groups[2]
			label := railLabel(group, snap.Proxies.Prefs)
			if layout.width == narrowProxyWidth {
				if err := tt.Click(railLabel(snap.Proxies.Groups[0], snap.Proxies.Prefs)); err != nil {
					t.Fatal(err)
				}
				label = proxyGroupMenuLabel(group, snap.Proxies.Prefs)
			}
			seen := make(map[uint64]string)
			for _, style := range []string{verge.GlassStyleSolid, verge.GlassStyleLiquid, verge.GlassStyleLens} {
				if err := shell.app.SetGlassStyle(style); err != nil {
					t.Fatal(err)
				}
				settleProxies(shell, tt)
				row, ok := tt.Access(label)
				if !ok || row.Offscreen {
					t.Fatalf("切换组件风格后策略组行不可见：%+v", row)
				}
				// 只取行左侧的留白，避免文字或徽标导致误判。
				r := row.Bounds
				origin := image.Pt(int(r.X)+1, int(r.Y)+3)
				patch := image.NewRGBA(image.Rect(0, 0, 5, int(r.H)-6))
				draw.Draw(patch, patch.Bounds(), tt.Image(), origin, draw.Src)
				hash := hashImage(patch)
				if other, ok := seen[hash]; ok {
					t.Fatalf("%s 和 %s 显示了同样的组列表底板", other, style)
				}
				seen[hash] = style
			}
		})
	}
}

// TestProxiesPage_NarrowWindowCollapsesRailIntoHeadSelect 覆盖 FR-018：内容宽
// 小于 760 时不再画 248 DIP 的组栏，改为头部组选择下拉，节点区占满宽度；
// 下拉里的每一组都能切换，行为与组栏一致。
func TestProxiesPage_NarrowWindowCollapsesRailIntoHeadSelect(t *testing.T) {
	snap := proxiesSnapshot()
	active := snap.Proxies.Groups[0]
	target := snap.Proxies.Groups[1]
	shell, tt := proxiesTester(t, snap, narrowProxyWidth, 600)

	if _, ok := tt.Access(locales.TrayGroups()); ok {
		t.Fatalf("窄窗下仍绘制了组栏；文本 %q", tt.Texts())
	}
	if !tt.HasText(active.Name) {
		t.Fatalf("窄窗头部缺少当前组名；文本 %q", tt.Texts())
	}
	if tt.HasText(target.Name) {
		t.Fatalf("组栏折叠后仍显示其他组名 %q；文本 %q", target.Name, tt.Texts())
	}
	// 头部触发器用与组栏一致的读屏名，读屏器仍能听到类型、健康与只读状态。
	triggerLabel := railLabel(active, snap.Proxies.Prefs)
	if _, ok := tt.Access(triggerLabel); !ok {
		t.Fatalf("窄窗头部缺少组选择触发器 %q；文本 %q", triggerLabel, tt.Texts())
	}
	if !tt.HasText(locales.ProxiesGroupHealth(active.Stats.Available, active.Stats.Total)) {
		t.Fatalf("头部缺少健康摘要；文本 %q", tt.Texts())
	}

	if err := tt.Click(triggerLabel); err != nil {
		t.Fatalf("展开组选择下拉: %v", err)
	}
	if !tt.HasText(locales.ProxiesGroupMenuTitle()) {
		t.Fatalf("组选择下拉未展开；文本 %q", tt.Texts())
	}
	targetLabel := proxyGroupMenuLabel(target, snap.Proxies.Prefs)
	if err := tt.Click(targetLabel); err != nil {
		t.Fatalf("选择组 %q: %v", target.Name, err)
	}
	settleProxies(shell, tt)
	settleProxies(shell, tt)

	if got := shell.app.Snapshot().Proxies.ActiveGroup; got != target.Name {
		t.Fatalf("下拉切组后活动组 = %q，want %q", got, target.Name)
	}
	if !tt.HasText(proxyNodeName(1, 0)) {
		t.Fatalf("切组后未显示该组成员；文本 %q", tt.Texts())
	}
	if tt.HasText(proxyNodeName(0, 0)) {
		t.Fatalf("切组后仍显示旧组成员；文本 %q", tt.Texts())
	}
	if tt.HasText(locales.ProxiesGroupMenuTitle()) {
		t.Fatalf("选中后下拉未收起；文本 %q", tt.Texts())
	}
	// 折叠后节点区占满窗口，不允许横向溢出。
	checkLayout(t, tt, narrowProxyWidth, 600, []string{
		target.Name, locales.ProxiesTestAll(), locales.ProxiesTestGroup(),
		proxyNodeName(1, 0),
	})
}

// TestProxiesPage_NarrowLocateKeepsLocatedBadge 断言窄窗折叠布局里跨页定位
// 仍有文字线索：头部下拉的触发器读屏名追加「已定位」，标题改用强调色。
func TestProxiesPage_NarrowLocateKeepsLocatedBadge(t *testing.T) {
	snap := proxiesSnapshot()
	shell, tt := proxiesTester(t, snap, narrowProxyWidth, 600)
	target := snap.Proxies.Groups[len(snap.Proxies.Groups)-1].Name

	shell.app.LocateProxyGroup(target)
	settleProxies(shell, tt)
	settleProxies(shell, tt)

	if got := shell.app.Snapshot().Proxies.ActiveGroup; got != target {
		t.Fatalf("定位后活动组 = %q，want %q", got, target)
	}
	if !tt.HasText(locales.ProxiesLocated()) {
		t.Fatalf("窄窗定位后缺少「已定位」提示；文本 %q", tt.Texts())
	}
	if !shell.isGroupHighlighted(target, tt.Now()) {
		t.Fatal("窄窗定位后未点亮高亮窗口")
	}
	tt.Advance(2100 * time.Millisecond)
	tt.Frame()
	if tt.HasText(locales.ProxiesLocated()) {
		t.Fatalf("2 秒后仍显示定位提示；文本 %q", tt.Texts())
	}
}

// TestProxiesPage_900x600CompletesCoreFlow 覆盖 SC-008：窗口允许的最小尺寸
// 900×600 下依次切组、搜索、选节点与整组测速，全程无横向溢出、无错误提示。
func TestProxiesPage_900x600CompletesCoreFlow(t *testing.T) {
	snap := proxiesSnapshot()
	shell, tt := proxiesTester(t, snap, 900, 600)
	target := snap.Proxies.Groups[2].Name

	// 900 宽仍保留组栏（3 列网格），内容宽 856 不小于 760。
	if _, ok := tt.Access(locales.TrayGroups()); !ok {
		t.Fatalf("900 宽不应折叠组栏；文本 %q", tt.Texts())
	}
	if err := tt.Click(target); err != nil {
		t.Fatalf("在组栏切换到 %q: %v", target, err)
	}
	settleProxies(shell, tt)
	if got := shell.app.Snapshot().Proxies.ActiveGroup; got != target {
		t.Fatalf("切组后活动组 = %q，want %q", got, target)
	}

	// 在搜索框输入节点名片段，只有命中成员留在网格里。
	if err := tt.Click(locales.ProxiesSearchLabel()); err != nil {
		t.Fatalf("聚焦搜索框: %v", err)
	}
	tt.Type("N01")
	settleProxies(shell, tt)
	settleProxies(shell, tt)
	if got := shell.app.Snapshot().Proxies.Prefs.Query; got != "N01" {
		t.Fatalf("搜索词 = %q，want N01", got)
	}
	node := proxyNodeName(2, 1)
	if !tt.HasText(node) {
		t.Fatalf("搜索后缺少命中节点 %q；文本 %q", node, tt.Texts())
	}
	if tt.HasText(proxyNodeName(2, 0)) {
		t.Fatalf("搜索后仍显示未命中节点；文本 %q", tt.Texts())
	}

	// 选节点与整组测速在没有内核客户端时都应是安全空操作。
	if err := tt.Click(node); err != nil {
		t.Fatalf("点击节点 %q: %v", node, err)
	}
	settleProxies(shell, tt)
	if err := tt.Click(locales.ProxiesTestGroup()); err != nil {
		t.Fatalf("点击整组测速: %v", err)
	}
	settleProxies(shell, tt)
	if notices := shell.app.Snapshot().Notices; len(notices) != 0 {
		t.Fatalf("全流程产生了错误提示：%+v", notices)
	}
	if !tt.HasText(node) {
		t.Fatalf("全流程后节点消失；文本 %q", tt.Texts())
	}

	checkLayout(t, tt, 900, 600, []string{
		locales.NavProxies(), target, node,
		locales.ProxiesTestAll(), locales.ProxiesTestGroup(),
	})
}

// TestProxiesPage_EmptyStatesExplainAndOfferActions 覆盖 FR-019：五类空态与
// 组为空各有说明与可执行入口，且「组为空」不会和服务信息类节点混淆。
func TestProxiesPage_EmptyStatesExplainAndOfferActions(t *testing.T) {
	t.Run("no-profile", func(t *testing.T) {
		snap := app.DefaultSnapshot()
		_, tt := proxiesTester(t, snap, proxiesWidth, proxiesHeight)
		for _, want := range []string{
			locales.ProxiesEmptyTitle(), locales.ProxiesEmptyBody(),
			locales.HomeImportUrl(), locales.HomeImportFile(),
		} {
			if !tt.HasText(want) {
				t.Fatalf("无订阅空态缺少 %q；文本 %q", want, tt.Texts())
			}
		}
	})

	t.Run("starting", func(t *testing.T) {
		snap := app.DefaultSnapshot()
		snap.Home.Profile.HasProfile = true
		snap.Run.Phase = app.PhaseStarting
		_, tt := proxiesTester(t, snap, proxiesWidth, proxiesHeight)
		if !tt.HasText(locales.CoreStarting()) {
			t.Fatalf("启动中空态缺少说明；文本 %q", tt.Texts())
		}
	})

	t.Run("failed", func(t *testing.T) {
		snap := app.DefaultSnapshot()
		snap.Home.Profile.HasProfile = true
		snap.Run.Phase = app.PhaseFailed
		snap.Run.FailureDetail = "rules[138] error: can't download MMDB"
		shell, tt := proxiesTester(t, snap, proxiesWidth, proxiesHeight)
		for _, want := range []string{
			locales.CoreFailedTitle(), locales.CoreFailedHint(),
			snap.Run.FailureDetail, locales.CoreRetry(), locales.ObsEmptyFailedLogs(),
		} {
			if !tt.HasText(want) {
				t.Fatalf("失败空态缺少 %q；文本 %q", want, tt.Texts())
			}
		}
		if err := tt.Click(locales.ObsEmptyFailedLogs()); err != nil {
			t.Fatalf("点击查看日志: %v", err)
		}
		settleProxies(shell, tt)
		if got := shell.router.Path(); got != "/logs" {
			t.Fatalf("查看日志后路由 = %q，want /logs", got)
		}
		if got := shell.app.Snapshot().Logs.Source; got != app.LogSourceApp {
			t.Fatalf("日志来源 = %q，want %q", got, app.LogSourceApp)
		}
	})

	t.Run("not-running", func(t *testing.T) {
		snap := app.DefaultSnapshot()
		snap.Home.Profile.HasProfile = true
		shell, tt := proxiesTester(t, snap, proxiesWidth, proxiesHeight)
		for _, want := range []string{
			locales.ProxiesPendingTitle(), locales.ProxiesPendingBody(),
			locales.ObsEmptyFailedLogs(),
		} {
			if !tt.HasText(want) {
				t.Fatalf("未运行空态缺少 %q；文本 %q", want, tt.Texts())
			}
		}
		if err := tt.Click(locales.ObsEmptyFailedLogs()); err != nil {
			t.Fatalf("点击查看日志: %v", err)
		}
		settleProxies(shell, tt)
		if got := shell.router.Path(); got != "/logs" {
			t.Fatalf("查看日志后路由 = %q，want /logs", got)
		}
	})

	t.Run("ready-without-nodes", func(t *testing.T) {
		snap := app.DefaultSnapshot()
		snap.Home.Profile.HasProfile = true
		snap.Run.Phase = app.PhaseReady
		_, tt := proxiesTester(t, snap, proxiesWidth, proxiesHeight)
		for _, want := range []string{
			locales.ProxiesNoNodesTitle(), locales.ProxiesNoNodesBody(),
			locales.ObsEmptyFailedLogs(),
		} {
			if !tt.HasText(want) {
				t.Fatalf("无节点空态缺少 %q；文本 %q", want, tt.Texts())
			}
		}
	})

	t.Run("filter-no-match", func(t *testing.T) {
		snap := proxiesRichSnapshot()
		shell, tt := proxiesTester(t, snap, proxiesWidth, proxiesHeight)
		shell.app.SetProxyQuery("不存在")
		settleProxies(shell, tt)
		if !tt.HasText(locales.ProxiesNoMatch("不存在")) {
			t.Fatalf("过滤无结果缺少说明；文本 %q", tt.Texts())
		}
		if err := tt.Click(locales.ProxiesClearFilter()); err != nil {
			t.Fatalf("点击清除筛选: %v", err)
		}
		settleProxies(shell, tt)
		if got := shell.app.Snapshot().Proxies.Prefs.Query; got != "" {
			t.Fatalf("清除后搜索词 = %q，want 空", got)
		}
		if !tt.HasText(snap.Proxies.Groups[0].Nodes[0].Name) {
			t.Fatalf("清除后成员未恢复；文本 %q", tt.Texts())
		}
	})

	t.Run("group-empty", func(t *testing.T) {
		snap := proxiesRichSnapshot()
		first := &snap.Proxies.Groups[0]
		first.Nodes = nil
		first.Now = ""
		first.Stats = app.GroupStats{}
		second := snap.Proxies.Groups[1]
		shell, tt := proxiesTester(t, snap, proxiesWidth, proxiesHeight)

		for _, want := range []string{
			locales.ProxiesGroupEmpty(), locales.ProxiesGroupEmptyBody(),
			locales.ProxiesGroupPickAction(),
		} {
			if !tt.HasText(want) {
				t.Fatalf("组为空空态缺少 %q；文本 %q", want, tt.Texts())
			}
		}
		// 组为空只说明成员为 0，不能把订阅信息类节点当成空态吞掉。
		if tt.HasText(locales.ProxiesEmptyTitle()) {
			t.Fatalf("组为空与无订阅空态混淆；文本 %q", tt.Texts())
		}

		if err := tt.Click(locales.ProxiesGroupPickAction()); err != nil {
			t.Fatalf("展开组选择: %v", err)
		}
		if err := tt.Click(proxyGroupMenuLabel(second, snap.Proxies.Prefs)); err != nil {
			t.Fatalf("选择组 %q: %v", second.Name, err)
		}
		settleProxies(shell, tt)
		settleProxies(shell, tt)
		if got := shell.app.Snapshot().Proxies.ActiveGroup; got != second.Name {
			t.Fatalf("切换后活动组 = %q，want %q", got, second.Name)
		}
		if !tt.HasText(second.Nodes[0].Name) {
			t.Fatalf("切换后未显示新组成员；文本 %q", tt.Texts())
		}
	})
}
