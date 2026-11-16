package app

import (
	"reflect"
	"testing"

	"github.com/myclash/myclash/internal/config/uistate"
)

func TestProtocolShort_MapsKnownAndKeepsUnknown(t *testing.T) {
	t.Parallel()

	cases := []struct {
		in   string
		want string
	}{
		{"Hysteria2", "hy2"},
		{"Trojan", "trojan"},
		{"AnyTLS", "anytls"},
		{"Shadowsocks", "ss"},
		{"Vmess", "vmess"},
		{"Vless", "vless"},
		{"Tuic", "tuic"},
		{"WireGuard", "WireGuard"},
		{"", ""},
	}
	for _, tc := range cases {
		if got := protocolShort(tc.in); got != tc.want {
			t.Errorf("protocolShort(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestParseRegion_FlagKeywordAndUnknown(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name  string
		code  string
		label string
	}{
		{"🇭🇰 香港 01", "HK", "香港"},
		{"🇲🇾 马来西亚 01", "MY", "马来西亚"},
		{"新加坡 02", "SG", "新加坡"},
		{"印度尼西亚 01", "ID", "印度尼西亚"},
		{"印度 01", "IN", "印度"},
		{"剩余流量：100 GB", "", regionUnknownLabel},
		{"家宽 TR 01", "", regionUnknownLabel},
	}
	for _, tc := range cases {
		got := parseRegion(tc.name)
		if got.Code != tc.code || got.Label != tc.label {
			t.Errorf("parseRegion(%q) = %+v, want code=%q label=%q", tc.name, got, tc.code, tc.label)
		}
		if tc.code != "" && got.Flag == "" {
			t.Errorf("parseRegion(%q) 缺少旗帜", tc.name)
		}
		if tc.code == "" && got.Flag != "" {
			t.Errorf("parseRegion(%q) 未识别却返回旗帜 %q", tc.name, got.Flag)
		}
	}
}

func TestRegionFacets_CountsAndOrder(t *testing.T) {
	t.Parallel()

	nodes := []NodeView{
		{Name: "🇭🇰 香港 01", Region: parseRegion("🇭🇰 香港 01")},
		{Name: "🇭🇰 香港 02", Region: parseRegion("🇭🇰 香港 02")},
		{Name: "🇯🇵 日本 01", Region: parseRegion("🇯🇵 日本 01")},
		{Name: "剩余流量", Region: parseRegion("剩余流量")},
	}
	facets := regionFacets(nodes)
	if len(facets) != 3 {
		t.Fatalf("地区数 = %d, want 3: %+v", len(facets), facets)
	}
	total := 0
	for _, f := range facets {
		total += f.Count
	}
	if total != len(nodes) {
		t.Fatalf("地区计数之和 = %d, want %d", total, len(nodes))
	}
	if facets[0].Label != "香港" || facets[0].Count != 2 {
		t.Fatalf("首位地区 = %+v, want 香港 ×2", facets[0])
	}
}

func TestSortNodes_DelayNameNaturalAndRegion(t *testing.T) {
	t.Parallel()

	nodes := []NodeView{
		{Name: "A 10", Delay: 0, Available: true},
		{Name: "A 2", Delay: 120, Available: true},
		{Name: "A 1", Delay: 80, Available: true},
		{Name: "Z", Available: false},
	}

	delay := sortNodes(nodes, uistate.ProxySortDelay)
	got := names(delay)
	want := []string{"A 1", "A 2", "A 10", "Z"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("延时排序 = %v, want %v", got, want)
	}

	byName := sortNodes(nodes, uistate.ProxySortName)
	got = names(byName)
	want = []string{"A 1", "A 2", "A 10", "Z"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("名称自然序 = %v, want %v", got, want)
	}

	regional := []NodeView{
		{Name: "a", Region: RegionRef{Label: "日本"}},
		{Name: "b", Region: RegionRef{Label: "香港"}},
		{Name: "c", Region: RegionRef{Label: "香港"}},
	}
	got = names(sortNodes(regional, uistate.ProxySortRegion))
	want = []string{"b", "c", "a"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("地区排序 = %v, want %v", got, want)
	}

	def := sortNodes(nodes, uistate.ProxySortDefault)
	if !reflect.DeepEqual(names(def), names(nodes)) {
		t.Fatalf("默认排序改变了内核顺序：%v", names(def))
	}
	if nodes[0].Name != "A 10" {
		t.Fatal("排序不应修改入参切片")
	}
}

func TestFilterNodes_StatusQueryRegionAndTrafficNode(t *testing.T) {
	t.Parallel()

	nodes := []NodeView{
		{Name: "🇭🇰 香港 01", Protocol: "hy2", Delay: 50, Available: true, Region: parseRegion("🇭🇰 香港 01")},
		{Name: "🇯🇵 日本 01", Protocol: "trojan", Available: true, Region: parseRegion("🇯🇵 日本 01")},
		{Name: "🇺🇸 美国 01", Protocol: "trojan", Delay: 500, Available: true, Region: parseRegion("🇺🇸 美国 01")},
		{Name: "不可用节点", Protocol: "trojan", Available: false},
		{Name: "剩余流量：100 GB", Available: true},
	}

	cases := []struct {
		name   string
		prefs  ProxiesPrefs
		region bool
		want   []string
	}{
		{"全部", ProxiesPrefs{Filter: uistate.ProxyFilterAll}, false,
			names(nodes)},
		{"仅可用", ProxiesPrefs{Filter: uistate.ProxyFilterAvailable}, false,
			[]string{"🇭🇰 香港 01", "🇺🇸 美国 01"}},
		{"仅未测", ProxiesPrefs{Filter: uistate.ProxyFilterUntested}, false,
			[]string{"🇯🇵 日本 01", "剩余流量：100 GB"}},
		{"需关注", ProxiesPrefs{Filter: uistate.ProxyFilterAttention}, false,
			[]string{"🇺🇸 美国 01", "不可用节点"}},
		{"协议搜索", ProxiesPrefs{Filter: uistate.ProxyFilterAll, Query: "hy2"}, false,
			[]string{"🇭🇰 香港 01"}},
		{"地区搜索", ProxiesPrefs{Filter: uistate.ProxyFilterAll, Query: "香港"}, false,
			[]string{"🇭🇰 香港 01"}},
		{"地区筛选", ProxiesPrefs{Filter: uistate.ProxyFilterAll, Region: "日本"}, true,
			[]string{"🇯🇵 日本 01"}},
		{"订阅信息不过滤", ProxiesPrefs{Filter: uistate.ProxyFilterAll, Query: "流量"}, false,
			[]string{"剩余流量：100 GB"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := names(filterNodes(nodes, tc.prefs, false, tc.region))
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("结果 = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestBuildProxiesView_FallbackStatsRegionsChainAndMatches(t *testing.T) {
	t.Parallel()

	groups := []GroupView{
		{
			Name: "A", Type: "Selector", Now: "B", Selectable: true,
			Nodes: []NodeView{
				{Name: "B", GroupType: "URLTest", Available: true},
				{Name: "🇭🇰 香港 01", Protocol: "hy2", Delay: 60, Available: true, Region: parseRegion("🇭🇰 香港 01")},
				{Name: "🇯🇵 日本 01", Protocol: "trojan", Available: true, Region: parseRegion("🇯🇵 日本 01")},
			},
		},
		{
			Name: "B", Type: "URLTest", Now: "🇭🇰 香港 01", Selectable: false,
			Nodes: []NodeView{
				{Name: "🇭🇰 香港 01", Protocol: "hy2", Delay: 42, Available: true, Region: parseRegion("🇭🇰 香港 01")},
				{Name: "🇯🇵 日本 01", Protocol: "trojan", Available: true, Region: parseRegion("🇯🇵 日本 01")},
			},
		},
		{Name: "C", Type: "Selector", Selectable: true},
	}

	prefs := ProxiesPrefs{
		ActiveGroup: "不存在的组",
		Sort:        uistate.ProxySortDefault,
		Density:     uistate.ProxyDensityDetailed,
		Filter:      uistate.ProxyFilterAll,
		Scope:       uistate.ProxyScopeGroup,
		Query:       "hy2",
	}
	view := buildProxiesView(groups, prefs)

	if view.ActiveGroup != "A" {
		t.Fatalf("ActiveGroup = %q, want A（偏好缺失时回退第一组）", view.ActiveGroup)
	}
	if view.ActiveNode != "B" {
		t.Fatalf("ActiveNode = %q, want B", view.ActiveNode)
	}
	if view.Chain.Depth != 2 || view.Chain.Terminal.Name != "🇭🇰 香港 01" {
		t.Fatalf("链路 = %+v", view.Chain)
	}
	if view.ActiveDelay != 42 || !view.ActiveAvailable {
		t.Fatalf("活动节点延时 = %d/%v, want 42/true", view.ActiveDelay, view.ActiveAvailable)
	}

	if a := groupByName(view.Groups, "A"); a == nil {
		t.Fatal("活动组被删除")
	} else {
		if len(a.Nodes) != 1 || a.Nodes[0].Name != "🇭🇰 香港 01" {
			t.Fatalf("本组搜索应只留香港节点，得到 %v", names(a.Nodes))
		}
		if a.Stats.Total != 3 {
			t.Fatalf("组统计被过滤影响：Total = %d, want 3", a.Stats.Total)
		}
		if a.MatchCount != 0 {
			t.Fatalf("本组作用域不应产生命中计数：%d", a.MatchCount)
		}
	}

	if b := groupByName(view.Groups, "B"); b == nil {
		t.Fatal("未选中组 B 不应被删除")
	} else if len(b.Nodes) != 2 {
		t.Fatalf("本组作用域不应过滤非活动组，B 成员 = %v", names(b.Nodes))
	}

	if len(view.Regions) != 3 {
		t.Fatalf("地区数 = %d, want 3（B/香港/日本）: %+v", len(view.Regions), view.Regions)
	}
	if view.Total != 2 || view.Online != 2 {
		t.Fatalf("唯一节点统计 = %d/%d, want 2/2", view.Total, view.Online)
	}

	allPrefs := prefs
	allPrefs.Scope = uistate.ProxyScopeAll
	all := buildProxiesView(groups, allPrefs)
	if got := groupByName(all.Groups, "A").MatchCount; got != 1 {
		t.Fatalf("A 命中数 = %d, want 1", got)
	}
	if got := groupByName(all.Groups, "B").MatchCount; got != 1 {
		t.Fatalf("B 命中数 = %d, want 1", got)
	}
	if got := groupByName(all.Groups, "C").MatchCount; got != 0 {
		t.Fatalf("C 命中数 = %d, want 0", got)
	}
	if len(all.Groups) != 3 {
		t.Fatalf("搜索删除了组：%d", len(all.Groups))
	}
}

func TestBuildChain_ThreeLevelsLoopAndTruncation(t *testing.T) {
	t.Parallel()

	node := NodeView{Name: "N", Delay: 42, Available: true}
	three := []GroupView{
		{Name: "A", Now: "B", Nodes: []NodeView{{Name: "B", GroupType: "Selector"}}},
		{Name: "B", Now: "C", Nodes: []NodeView{{Name: "C", GroupType: "URLTest"}}},
		{Name: "C", Now: "N", Nodes: []NodeView{node}},
	}
	chain := buildChain(three, "A")
	if chain.Depth != 3 || len(chain.Steps) != 4 || chain.Loop || chain.Truncated {
		t.Fatalf("三层链路 = %+v", chain)
	}
	if chain.Terminal.Name != "N" || chain.Terminal.Delay != 42 {
		t.Fatalf("末端节点 = %+v", chain.Terminal)
	}

	loop := []GroupView{
		{Name: "A", Now: "B", Nodes: []NodeView{{Name: "B", GroupType: "Selector"}}},
		{Name: "B", Now: "A", Nodes: []NodeView{{Name: "A", GroupType: "Selector"}}},
	}
	chain = buildChain(loop, "A")
	if !chain.Loop || chain.Depth != 2 {
		t.Fatalf("循环链路 = %+v", chain)
	}

	deep := make([]GroupView, 0, 9)
	for i := 0; i < 9; i++ {
		g := GroupView{Name: string(rune('A' + i))}
		if i == 8 {
			g.Nodes = []NodeView{node}
			g.Now = "N"
		} else {
			g.Nodes = []NodeView{{Name: string(rune('A' + i + 1)), GroupType: "Selector"}}
			g.Now = string(rune('A' + i + 1))
		}
		deep = append(deep, g)
	}
	chain = buildChain(deep, "A")
	if !chain.Truncated || chain.Depth != maxChainGroups || chain.Loop {
		t.Fatalf("超深链路 = %+v", chain)
	}
}

// names 提取节点名，便于断言顺序。
func names(nodes []NodeView) []string {
	out := make([]string, len(nodes))
	for i, n := range nodes {
		out[i] = n.Name
	}
	return out
}

// groupByName 按名称查找组；不存在时返回 nil。
func groupByName(groups []GroupView, name string) *GroupView {
	for i := range groups {
		if groups[i].Name == name {
			return &groups[i]
		}
	}
	return nil
}

// TestBuildProxiesView_RegionSortOrdersByCountThenName 断言「按地区」排序先按
// 地区节点数降序，再按名称自然序，且不改变当前选择。
func TestBuildProxiesView_RegionSortOrdersByCountThenName(t *testing.T) {
	t.Parallel()

	nodes := []NodeView{
		{Name: "🇯🇵 日本 01", Region: parseRegion("🇯🇵 日本 01")},
		{Name: "🇭🇰 香港 02", Available: true, Delay: 30, Region: parseRegion("🇭🇰 香港 02")},
		{Name: "🇺🇸 美国 01", Available: true, Delay: 90, Region: parseRegion("🇺🇸 美国 01")},
		{Name: "🇭🇰 香港 10", Available: true, Delay: 60, Region: parseRegion("🇭🇰 香港 10")},
		{Name: "🇭🇰 香港 01", Available: true, Delay: 50, Region: parseRegion("🇭🇰 香港 01")},
	}
	groups := []GroupView{{
		Name: "A", Type: "Selector", Selectable: true, Now: "🇭🇰 香港 02", Nodes: nodes,
	}}
	view := buildProxiesView(groups, ProxiesPrefs{Sort: uistate.ProxySortRegion})

	got := names(view.Groups[0].Nodes)
	want := []string{
		"🇭🇰 香港 01", "🇭🇰 香港 02", "🇭🇰 香港 10",
		"🇯🇵 日本 01", "🇺🇸 美国 01",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("按地区排序 = %v，want %v", got, want)
	}
	if view.Groups[0].Now != "🇭🇰 香港 02" {
		t.Fatalf("排序改变了当前选择：%q", view.Groups[0].Now)
	}
	if view.ActiveNode != "🇭🇰 香港 02" {
		t.Fatalf("活动节点 = %q", view.ActiveNode)
	}
}

// TestBuildProxiesView_RegionFilterKeepsStatsAndRegionCounts 断言地区筛选只影响
// 展示：组统计、地区计数与活动选择都保持未过滤口径。
func TestBuildProxiesView_RegionFilterKeepsStatsAndRegionCounts(t *testing.T) {
	t.Parallel()

	nodes := []NodeView{
		{Name: "🇭🇰 香港 01", Protocol: "hy2", Delay: 50, Available: true,
			Region: parseRegion("🇭🇰 香港 01")},
		{Name: "🇭🇰 香港 02", Protocol: "hy2", Delay: 30, Available: true,
			Region: parseRegion("🇭🇰 香港 02")},
		{Name: "🇭🇰 香港 03", Protocol: "hy2", Available: true,
			Region: parseRegion("🇭🇰 香港 03")},
		{Name: "🇯🇵 日本 01", Protocol: "trojan", Delay: 20, Available: true,
			Region: parseRegion("🇯🇵 日本 01")},
		{Name: "🇺🇸 美国 01", Protocol: "trojan", Available: false,
			Region: parseRegion("🇺🇸 美国 01")},
	}
	groups := []GroupView{
		{Name: "A", Type: "Selector", Selectable: true, Now: "🇭🇰 香港 02", Nodes: nodes},
		{Name: "B", Type: "Selector", Selectable: true, Now: "🇯🇵 日本 01",
			Nodes: append([]NodeView(nil), nodes...)},
	}
	prefs := ProxiesPrefs{
		Sort:   uistate.ProxySortDelay,
		Filter: uistate.ProxyFilterAvailable,
		Scope:  uistate.ProxyScopeGroup,
		Region: "香港",
	}
	view := buildProxiesView(groups, prefs)

	a := groupByName(view.Groups, "A")
	if a == nil {
		t.Fatal("活动组被删除")
	}
	if got := names(a.Nodes); !reflect.DeepEqual(got, []string{"🇭🇰 香港 02", "🇭🇰 香港 01"}) {
		t.Fatalf("地区+可用筛选结果 = %v", got)
	}
	want := GroupStats{
		Total: 5, Available: 4, Untested: 1, Attention: 1, AverageDelay: (50 + 30 + 20) / 3,
	}
	if a.Stats != want {
		t.Fatalf("组统计被过滤影响：%+v，want %+v", a.Stats, want)
	}
	if got := len(view.Regions); got != 3 {
		t.Fatalf("地区数 = %d，want 3：%+v", got, view.Regions)
	}
	if view.Regions[0].Label != "香港" || view.Regions[0].Count != 3 {
		t.Fatalf("地区计数被过滤影响：%+v", view.Regions[0])
	}
	if a.Now != "🇭🇰 香港 02" || view.ActiveNode != "🇭🇰 香港 02" {
		t.Fatalf("筛选改变了当前选择：组 %q，活动 %q", a.Now, view.ActiveNode)
	}
	if view.Total != 5 || view.Online != 4 {
		t.Fatalf("全局统计 = %d/%d，want 5/4", view.Total, view.Online)
	}

	// 全部作用域下地区筛选只作用于活动组，非活动组只按状态筛选。
	all := prefs
	all.Scope = uistate.ProxyScopeAll
	multi := buildProxiesView(groups, all)
	b := groupByName(multi.Groups, "B")
	if b == nil {
		t.Fatal("非活动组被删除")
	}
	if got := names(b.Nodes); !reflect.DeepEqual(got, []string{"🇯🇵 日本 01", "🇭🇰 香港 02", "🇭🇰 香港 01"}) {
		t.Fatalf("全部作用域下非活动组成员 = %v", got)
	}
}
