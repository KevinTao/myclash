package app

import (
	"os"
	"slices"
	"testing"
	"time"

	"github.com/myclash/myclash/internal/config/uistate"
	"github.com/myclash/myclash/internal/mihomo/client"
)

func TestProxyFavoritePersistsAcrossGroupsAndRestart(t *testing.T) {
	t.Parallel()
	const name = "🇯🇵 日本 01"
	const group = "🔰 节点选择"
	a, dir := newProxyPrefsApp(t, `{"proxies":{"activeGroup":"🔰 节点选择","futureFlag":true}}`)

	if err := a.SetProxyFavorite(name, true); err != nil {
		t.Fatal(err)
	}
	a.SetProxyFilter(uistate.ProxyFilterFavorite)
	a.SetProxyScope(uistate.ProxyScopeAll)
	a.SetProxyQuery("日本")
	a.flush()

	view := a.Snapshot().Proxies
	if view.ActiveGroup != group || view.ActiveNode != "🇭🇰 香港 01" {
		t.Fatalf("收藏或过滤改变了当前出口：%+v", view)
	}
	for _, g := range view.Groups {
		if len(g.Nodes) != 1 || g.Nodes[0].Name != name || !g.Nodes[0].Favorite {
			t.Fatalf("组 %q 应仅匹配收藏节点 %q：%+v", g.Name, name, g.Nodes)
		}
	}
	a.SetProxyQuery("香港")
	a.flush()
	if len(a.Snapshot().Proxies.Groups[0].Nodes) != 0 {
		t.Fatal("收藏筛选应与搜索词同时生效")
	}

	restarted, _ := newProxyPrefsAppAt(t, dir, "")
	view = restarted.Snapshot().Proxies
	if len(view.AllGroups[0].Nodes) < 2 || !slices.ContainsFunc(view.AllGroups[0].Nodes, func(n NodeView) bool {
		return n.Name == name && n.Favorite
	}) {
		t.Fatalf("重启后完整组列表没有恢复收藏：%+v", view.AllGroups)
	}
	if err := restarted.SetProxyFavorite(name, false); err != nil {
		t.Fatal(err)
	}
	restarted.flush()
	if len(restarted.Snapshot().Proxies.Groups[0].Nodes) != 0 {
		t.Fatal("取消收藏后节点仍在收藏筛选结果中")
	}
	st, err := uistate.Load(uistate.Path(dir))
	if err != nil || len(st.Proxies.Favorites) != 0 || string(st.Proxies.Unknown["futureFlag"]) != "true" {
		t.Fatalf("取消收藏未正确保存或覆盖其他偏好：%+v，%v", st.Proxies, err)
	}
}

// prefsFixtureProxies 返回两个共享节点池的策略组，用于代理页偏好用例。
func prefsFixtureProxies() map[string]client.Proxy {
	return map[string]client.Proxy{
		"🔰 节点选择": {Type: "Selector", Now: "🇭🇰 香港 01", All: []string{
			"🇭🇰 香港 01", "🇯🇵 日本 01", "🇺🇸 美国 01", "♻️ 自动选择",
		}},
		"♻️ 自动选择": {Type: "URLTest", Now: "🇯🇵 日本 01", All: []string{
			"🇭🇰 香港 01", "🇯🇵 日本 01", "🇺🇸 美国 01",
		}},
		"🇭🇰 香港 01": {Type: "Hysteria2", Alive: true, History: []client.DelayHistory{{Delay: 42}}},
		"🇯🇵 日本 01": {Type: "Trojan", Alive: true},
		"🇺🇸 美国 01": {Type: "Trojan", Alive: true},
	}
}

// newProxyPrefsApp 用可选的初始 ui_state.json 启动一个就绪的测试应用。
func newProxyPrefsApp(t *testing.T, initialState string) (*App, string) {
	t.Helper()
	return newProxyPrefsAppAt(t, t.TempDir(), initialState)
}

// newProxyPrefsAppAt 在指定数据目录启动应用，用于模拟「重启后重新加载」。
func newProxyPrefsAppAt(t *testing.T, dir, initialState string) (*App, string) {
	t.Helper()

	if initialState != "" {
		if err := os.WriteFile(uistate.Path(dir), []byte(initialState), 0o600); err != nil {
			t.Fatalf("写入初始界面偏好: %v", err)
		}
	}
	a := New()
	a.schedule = func(*App) {}
	a.SetDataDir(dir)
	a.pickPort = func(int) (int, error) { return 17897, nil }
	a.SetKernel(&fakeEngine{}, &fakeKernelClient{proxies: prefsFixtureProxies()}, 7897)
	a.StartKernel([]byte("proxies: []\n"))
	waitReadyPhase(t, a, 10*time.Second)
	return a, dir
}

func TestSetProxySort_PersistsAndKeepsOtherState(t *testing.T) {
	t.Parallel()

	initial := `{
		"sidebar_width": 240,
		"connections": {"sort": "ulSpeed", "columns": [{"id": "process", "visible": true}]},
		"proxies": {
			"activeGroup": "🔰 节点选择",
			"sort": "name",
			"density": "compact",
			"filter": "untested",
			"scope": "all",
			"futureFlag": true
		}
	}`
	a, dir := newProxyPrefsApp(t, initial)

	a.SetProxySort(uistate.ProxySortDelay)
	a.flush()
	if got := a.Snapshot().Proxies.Prefs.Sort; got != uistate.ProxySortDelay {
		t.Fatalf("快照 Sort = %q, want delay", got)
	}

	st, err := uistate.Load(uistate.Path(dir))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if st.Proxies.Sort != uistate.ProxySortDelay {
		t.Fatalf("持久化 Sort = %q, want delay", st.Proxies.Sort)
	}
	if st.Proxies.ActiveGroup != "🔰 节点选择" ||
		st.Proxies.Density != uistate.ProxyDensityCompact ||
		st.Proxies.Filter != uistate.ProxyFilterUntested ||
		st.Proxies.Scope != uistate.ProxyScopeAll {
		t.Fatalf("未变更的代理偏好被覆盖：%+v", st.Proxies)
	}
	if string(st.Proxies.Unknown["futureFlag"]) != "true" {
		t.Fatalf("proxies 段未知字段丢失：%v", st.Proxies.Unknown)
	}
	if st.Connections.Sort != uistate.SortUlSpeed {
		t.Fatalf("连接偏好被覆盖：%q", st.Connections.Sort)
	}
	if string(st.Unknown["sidebar_width"]) != "240" {
		t.Fatalf("顶层未知字段丢失：%v", st.Unknown)
	}
}

func TestSetProxyPreferences_InvalidValuesFallBack(t *testing.T) {
	t.Parallel()

	a, dir := newProxyPrefsApp(t, "")
	a.SetProxySort("bogus")
	a.SetProxyDensity("bogus")
	a.SetProxyFilter("bogus")
	a.SetProxyScope("bogus")
	a.flush()

	prefs := a.Snapshot().Proxies.Prefs
	if prefs.Sort != uistate.ProxySortDefault ||
		prefs.Density != uistate.ProxyDensityDetailed ||
		prefs.Filter != uistate.ProxyFilterAll ||
		prefs.Scope != uistate.ProxyScopeGroup {
		t.Fatalf("非法值未回退：%+v", prefs)
	}

	st, err := uistate.Load(uistate.Path(dir))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if st.Proxies.Sort != uistate.ProxySortDefault ||
		st.Proxies.Density != uistate.ProxyDensityDetailed ||
		st.Proxies.Filter != uistate.ProxyFilterAll ||
		st.Proxies.Scope != uistate.ProxyScopeGroup {
		t.Fatalf("持久化未回退默认：%+v", st.Proxies)
	}
}

func TestSetProxyActiveGroup_MissingFallsBackToFirst(t *testing.T) {
	t.Parallel()

	a, dir := newProxyPrefsApp(t, "")
	first := a.Snapshot().Proxies.Groups[0].Name

	a.SetProxyActiveGroup("不存在的组")
	a.flush()
	if got := a.Snapshot().Proxies.ActiveGroup; got != first {
		t.Fatalf("缺失组未回退首个组：%q, want %q", got, first)
	}
	st, err := uistate.Load(uistate.Path(dir))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if st.Proxies.ActiveGroup != "" {
		t.Fatalf("缺失组不应写入持久化偏好：%q", st.Proxies.ActiveGroup)
	}

	a.SetProxyActiveGroup("🔰 节点选择")
	a.flush()
	if got := a.Snapshot().Proxies.ActiveGroup; got != "🔰 节点选择" {
		t.Fatalf("活动组 = %q", got)
	}
	st, err = uistate.Load(uistate.Path(dir))
	if err != nil {
		t.Fatalf("Reload: %v", err)
	}
	if st.Proxies.ActiveGroup != "🔰 节点选择" {
		t.Fatalf("活动组未持久化：%q", st.Proxies.ActiveGroup)
	}
}

func TestProxiesPrefs_RestartRestoresViewPreferences(t *testing.T) {
	t.Parallel()

	initial := `{"proxies": {
		"activeGroup": "♻️ 自动选择",
		"sort": "name",
		"density": "compact",
		"filter": "untested",
		"scope": "all"
	}}`
	a, dir := newProxyPrefsApp(t, initial)
	a.flush()
	want := a.Snapshot().Proxies.Prefs
	if want.ActiveGroup != "♻️ 自动选择" ||
		want.Sort != uistate.ProxySortName ||
		want.Density != uistate.ProxyDensityCompact ||
		want.Filter != uistate.ProxyFilterUntested ||
		want.Scope != uistate.ProxyScopeAll {
		t.Fatalf("首次加载的代理偏好 = %+v", want)
	}

	// 重启：同一数据目录重新加载偏好并等内核给出组列表。
	b, _ := newProxyPrefsAppAt(t, dir, "")
	b.flush()
	got := b.Snapshot().Proxies.Prefs
	if got != want {
		t.Fatalf("重启后代理偏好 = %+v，want %+v", got, want)
	}
	if active := b.Snapshot().Proxies.ActiveGroup; active != "♻️ 自动选择" {
		t.Fatalf("重启后活动组 = %q，want ♻️ 自动选择", active)
	}
}

func TestProxiesPrefs_MissingActiveGroupFallsBackToFirstGroup(t *testing.T) {
	t.Parallel()

	initial := `{"proxies": {
		"activeGroup": "已删除的组",
		"sort": "region",
		"density": "compact",
		"filter": "attention",
		"scope": "all"
	}}`
	a, dir := newProxyPrefsApp(t, initial)
	a.flush()

	snap := a.Snapshot()
	first := snap.Proxies.Groups[0].Name
	if snap.Proxies.ActiveGroup != first || snap.Proxies.Prefs.ActiveGroup != first {
		t.Fatalf("缺失组未回退首个组：view=%q prefs=%q want %q",
			snap.Proxies.ActiveGroup, snap.Proxies.Prefs.ActiveGroup, first)
	}
	// 回退只发生在内存里，其余偏好不受影响。
	if snap.Proxies.Prefs.Sort != uistate.ProxySortRegion ||
		snap.Proxies.Prefs.Density != uistate.ProxyDensityCompact ||
		snap.Proxies.Prefs.Filter != uistate.ProxyFilterAttention ||
		snap.Proxies.Prefs.Scope != uistate.ProxyScopeAll {
		t.Fatalf("回退活动组时改动了其他偏好：%+v", snap.Proxies.Prefs)
	}
	st, err := uistate.Load(uistate.Path(dir))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if st.Proxies.ActiveGroup != "已删除的组" {
		t.Fatalf("回退写回了持久化偏好：%q", st.Proxies.ActiveGroup)
	}
}

func TestEnterProxyGroup_ChangesWithoutPersisting(t *testing.T) {
	t.Parallel()

	initial := `{"proxies": {"activeGroup": "🔰 节点选择"}}`
	a, dir := newProxyPrefsApp(t, initial)
	a.flush()
	if got := a.Snapshot().Proxies.ActiveGroup; got != "🔰 节点选择" {
		t.Fatalf("初始活动组 = %q", got)
	}

	// 进入嵌套子组只影响会话内的活动组，不写偏好，重启后仍回到父组。
	a.EnterProxyGroup("♻️ 自动选择")
	a.flush()
	if got := a.Snapshot().Proxies.ActiveGroup; got != "♻️ 自动选择" {
		t.Fatalf("进入子组后活动组 = %q", got)
	}
	st, err := uistate.Load(uistate.Path(dir))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if st.Proxies.ActiveGroup != "🔰 节点选择" {
		t.Fatalf("进入子组写入了持久化偏好：%q", st.Proxies.ActiveGroup)
	}

	// 组不存在时保持当前组，既不切换也不写偏好。
	a.EnterProxyGroup("不存在的组")
	a.flush()
	if got := a.Snapshot().Proxies.ActiveGroup; got != "♻️ 自动选择" {
		t.Fatalf("缺失组改变了活动组：%q", got)
	}
}

func TestSetProxyQuery_ScopeFiltersOnlyActiveGroupAndKeepsSelection(t *testing.T) {
	t.Parallel()

	a, _ := newProxyPrefsApp(t, "")
	a.SetProxyActiveGroup("🔰 节点选择")
	a.SetProxyScope(uistate.ProxyScopeGroup)
	a.SetProxyQuery("日本")
	a.flush()

	snap := a.Snapshot()
	active := groupByName(snap.Proxies.Groups, "🔰 节点选择")
	other := groupByName(snap.Proxies.Groups, "♻️ 自动选择")
	if active == nil || other == nil {
		t.Fatalf("组被删除：%v", snap.Proxies.Groups)
	}
	if got := names(active.Nodes); len(got) != 1 || got[0] != "🇯🇵 日本 01" {
		t.Fatalf("本组搜索结果 = %v", got)
	}
	if len(other.Nodes) != 3 {
		t.Fatalf("本组作用域不应过滤其他组：%v", names(other.Nodes))
	}
	if active.Now != "🇭🇰 香港 01" {
		t.Fatalf("搜索改变了当前选择：%q", active.Now)
	}
	if snap.Proxies.Prefs.Query != "日本" {
		t.Fatalf("搜索词 = %q, want 日本", snap.Proxies.Prefs.Query)
	}

	a.SetProxyScope(uistate.ProxyScopeAll)
	a.flush()
	snap = a.Snapshot()
	for _, g := range snap.Proxies.Groups {
		if len(g.Nodes) != 1 || g.Nodes[0].Name != "🇯🇵 日本 01" {
			t.Fatalf("全部作用域未过滤 %q：%v", g.Name, names(g.Nodes))
		}
		if g.MatchCount != 1 {
			t.Fatalf("组 %q 命中数 = %d, want 1", g.Name, g.MatchCount)
		}
	}

	a.SetProxyQuery("")
	a.flush()
	if got := len(groupByName(a.Snapshot().Proxies.Groups, "🔰 节点选择").Nodes); got != 4 {
		t.Fatalf("清空搜索后成员数 = %d, want 4", got)
	}
}

func TestSetProxyRegion_FiltersActiveGroupOnly(t *testing.T) {
	t.Parallel()

	a, _ := newProxyPrefsApp(t, "")
	a.SetProxyActiveGroup("🔰 节点选择")
	a.SetProxyRegion("香港")
	a.flush()

	snap := a.Snapshot()
	active := groupByName(snap.Proxies.Groups, "🔰 节点选择")
	if got := names(active.Nodes); len(got) != 1 || got[0] != "🇭🇰 香港 01" {
		t.Fatalf("地区筛选结果 = %v", got)
	}
	if len(snap.Proxies.Regions) != 4 {
		t.Fatalf("地区统计不应随筛选变化：%+v", snap.Proxies.Regions)
	}
	if got := len(groupByName(snap.Proxies.Groups, "♻️ 自动选择").Nodes); got != 3 {
		t.Fatalf("地区筛选不应影响其他组：%d", got)
	}

	a.SetProxyRegion("")
	a.flush()
	if got := len(groupByName(a.Snapshot().Proxies.Groups, "🔰 节点选择").Nodes); got != 4 {
		t.Fatalf("取消地区筛选后成员数 = %d, want 4", got)
	}
}
