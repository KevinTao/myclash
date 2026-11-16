package app

import (
	"os"
	"regexp"
	"testing"

	"gopkg.in/yaml.v3"

	"github.com/myclash/myclash/internal/config/uistate"
	"github.com/myclash/myclash/internal/mihomo/client"
)

// largeFixture 是脱敏大配置夹具的解析结果。
type largeFixture struct {
	Proxies []struct {
		Name     string `yaml:"name"`
		Type     string `yaml:"type"`
		Server   string `yaml:"server"`
		Password string `yaml:"password"`
		SNI      string `yaml:"sni"`
	} `yaml:"proxies"`
	ProxyGroups []struct {
		Name    string   `yaml:"name"`
		Type    string   `yaml:"type"`
		Proxies []string `yaml:"proxies"`
	} `yaml:"proxy-groups"`
}

// loadLargeFixture 读取并解析夹具；夹具缺失或损坏时终止用例。
func loadLargeFixture(t *testing.T) largeFixture {
	t.Helper()

	data, err := os.ReadFile("testdata/proxies_large.yaml")
	if err != nil {
		t.Fatalf("读取夹具: %v", err)
	}
	var f largeFixture
	if err := yaml.Unmarshal(data, &f); err != nil {
		t.Fatalf("解析夹具: %v", err)
	}
	return f
}

// fixtureProxies 把夹具转换成内核代理表；每组的当前成员取第一个成员，
// 从而形成 AI 服务 → 节点选择 → 自动选择 → 香港 01 的三层链路。
func fixtureProxies(f largeFixture) map[string]client.Proxy {
	proxies := make(map[string]client.Proxy, len(f.Proxies)+len(f.ProxyGroups))
	for _, p := range f.Proxies {
		proxies[p.Name] = client.Proxy{Type: fixtureKernelType(p.Type)}
	}
	for _, g := range f.ProxyGroups {
		p := client.Proxy{Type: fixtureKernelType(g.Type), All: g.Proxies}
		if len(g.Proxies) > 0 {
			p.Now = g.Proxies[0]
		}
		proxies[g.Name] = p
	}
	return proxies
}

// fixtureKernelType 把 Clash 配置里的类型名映射成内核返回的类型名。
func fixtureKernelType(typ string) string {
	switch typ {
	case "select":
		return "Selector"
	case "url-test":
		return "URLTest"
	case "fallback":
		return "Fallback"
	case "load-balance":
		return "LoadBalance"
	case "relay":
		return "Relay"
	case "hysteria2":
		return "Hysteria2"
	case "anytls":
		return "AnyTLS"
	case "trojan":
		return "Trojan"
	}
	return typ
}

func TestLargeFixtureShape(t *testing.T) {
	t.Parallel()

	f := loadLargeFixture(t)
	if len(f.ProxyGroups) != 11 {
		t.Fatalf("组数 = %d, want 11", len(f.ProxyGroups))
	}
	if len(f.Proxies) != 74 {
		t.Fatalf("节点数 = %d, want 74", len(f.Proxies))
	}

	groupNames := make(map[string]bool, len(f.ProxyGroups))
	members := make(map[string]bool)
	for _, g := range f.ProxyGroups {
		groupNames[g.Name] = true
	}
	for _, g := range f.ProxyGroups {
		for _, member := range g.Proxies {
			if !groupNames[member] {
				members[member] = true
			}
		}
	}
	if len(members) != 74 {
		t.Fatalf("唯一节点数 = %d, want 74", len(members))
	}
	for _, p := range f.Proxies {
		if !members[p.Name] {
			t.Fatalf("节点 %q 未出现在任何组中", p.Name)
		}
	}

	regions := make(map[string]bool)
	protocols := make(map[string]int)
	for _, p := range f.Proxies {
		region := parseRegion(p.Name)
		if region.Code == "" {
			t.Fatalf("节点 %q 未解析出地区", p.Name)
		}
		regions[region.Code] = true
		protocols[protocolShort(fixtureKernelType(p.Type))]++
	}
	if len(regions) != 29 {
		t.Fatalf("地区数 = %d, want 29", len(regions))
	}
	if len(protocols) != 3 {
		t.Fatalf("协议种类 = %d, want 3: %v", len(protocols), protocols)
	}
	if protocols["hy2"] != 9 || protocols["trojan"] != 58 || protocols["anytls"] != 7 {
		t.Fatalf("协议分布 = %v, want hy2=9 trojan=58 anytls=7", protocols)
	}

	depth := maxFixtureGroupDepth(f)
	if depth != 3 {
		t.Fatalf("最大嵌套深度 = %d, want 3", depth)
	}

	assertFixtureSanitized(t, f)

	groups, _ := groupViews(fixtureProxies(f))
	if len(groups) != 11 {
		t.Fatalf("groupViews 组数 = %d, want 11", len(groups))
	}
	selectable := 0
	for _, g := range groups {
		if g.Selectable {
			selectable++
		}
		if g.Stats.Total != len(g.Nodes) {
			t.Fatalf("组 %q 统计总数 = %d, 成员 = %d", g.Name, g.Stats.Total, len(g.Nodes))
		}
	}
	if selectable != 10 {
		t.Fatalf("可手动选择组数 = %d, want 10", selectable)
	}

	prefs := ProxiesPrefs{
		ActiveGroup: "🤖 AI 服务",
		Sort:        uistate.ProxySortDefault,
		Density:     uistate.ProxyDensityDetailed,
		Filter:      uistate.ProxyFilterAll,
		Scope:       uistate.ProxyScopeGroup,
	}
	view := buildProxiesView(groups, prefs)
	if view.Chain.Depth != 3 || view.Chain.Loop || view.Chain.Truncated {
		t.Fatalf("三层链路 = %+v", view.Chain)
	}
	if view.Chain.Terminal.Name != "🇭🇰 香港 01" {
		t.Fatalf("链路末端 = %q, want 🇭🇰 香港 01", view.Chain.Terminal.Name)
	}
	if view.Total != 74 {
		t.Fatalf("视图唯一节点总数 = %d, want 74", view.Total)
	}
	if view.ActiveGroup != "🤖 AI 服务" {
		t.Fatalf("活动组 = %q", view.ActiveGroup)
	}
}

// maxFixtureGroupDepth 计算组引用图的最大嵌套层数（组自身计 1 层）。
func maxFixtureGroupDepth(f largeFixture) int {
	members := make(map[string][]string, len(f.ProxyGroups))
	names := make(map[string]bool, len(f.ProxyGroups))
	for _, g := range f.ProxyGroups {
		members[g.Name] = g.Proxies
		names[g.Name] = true
	}
	var walk func(name string, seen map[string]bool) int
	walk = func(name string, seen map[string]bool) int {
		if seen[name] {
			return 0
		}
		seen[name] = true
		best := 1
		for _, member := range members[name] {
			if !names[member] {
				continue
			}
			if got := 1 + walk(member, seen); got > best {
				best = got
			}
		}
		return best
	}
	deepest := 0
	for name := range names {
		if got := walk(name, map[string]bool{}); got > deepest {
			deepest = got
		}
	}
	return deepest
}

// assertFixtureSanitized 确保夹具只包含文档地址与占位口令，防止真实订阅数据入库。
func assertFixtureSanitized(t *testing.T, f largeFixture) {
	t.Helper()

	docAddr := regexp.MustCompile(`^(192\.0\.2|198\.51\.100|203\.0\.113)\.\d{1,3}$`)
	for _, p := range f.Proxies {
		if !docAddr.MatchString(p.Server) {
			t.Fatalf("节点 %q 使用了非文档地址 %q", p.Name, p.Server)
		}
		if p.SNI != "example.invalid" {
			t.Fatalf("节点 %q 的 SNI 不是占位域名：%q", p.Name, p.SNI)
		}
		if len(p.Password) < len("fixture-password-") ||
			p.Password[:len("fixture-password-")] != "fixture-password-" {
			t.Fatalf("节点 %q 使用了非占位口令", p.Name)
		}
	}
}
