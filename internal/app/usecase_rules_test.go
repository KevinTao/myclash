package app

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/myclash/myclash/internal/config/uistate"
	"github.com/myclash/myclash/internal/mihomo/client"
)

// fakeRulesClient 模拟规则、规则集查询与单条刷新接口，支持统计刷新次数。
type fakeRulesClient struct {
	fakeKernelClient
	mu             sync.Mutex
	rules          []client.RuleRaw
	providers      map[string]client.RuleProviderRaw
	rulesErr       error
	providersErr   error
	updateErrs     map[string]error
	rulesCalls     int
	providersCalls int
	updatedNames   []string
}

func (f *fakeRulesClient) Rules(context.Context) ([]client.RuleRaw, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.rulesCalls++
	if f.rulesErr != nil {
		return nil, f.rulesErr
	}
	return append([]client.RuleRaw(nil), f.rules...), nil
}

func (f *fakeRulesClient) RuleProviders(context.Context) (map[string]client.RuleProviderRaw, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.providersCalls++
	if f.providersErr != nil {
		return nil, f.providersErr
	}
	out := make(map[string]client.RuleProviderRaw, len(f.providers))
	for k, v := range f.providers {
		out[k] = v
	}
	return out, nil
}

func (f *fakeRulesClient) UpdateRuleProvider(_ context.Context, name string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.updatedNames = append(f.updatedNames, name)
	if f.updateErrs != nil {
		if err, ok := f.updateErrs[name]; ok {
			return err
		}
	}
	return nil
}

func sampleRulesClient() *fakeRulesClient {
	ts := time.Date(2026, 5, 1, 8, 30, 0, 0, time.UTC)
	return &fakeRulesClient{
		fakeKernelClient: fakeKernelClient{proxies: sampleProxies()},
		rules: []client.RuleRaw{
			{Index: 0, Type: "GEOIP", Payload: "CN", Proxy: "DIRECT", Size: 1234},
			{Index: 1, Type: "GEOSITE", Payload: "geolocation-!cn", Proxy: "PROXY", Size: 567},
			{Index: 2, Type: "RuleSet", Payload: "alpha_list", Proxy: "PROXY", Size: -1},
			{Index: 3, Type: "Match", Payload: "", Proxy: "DIRECT", Size: -1},
		},
		providers: map[string]client.RuleProviderRaw{
			"z_file":   {Name: "z_file", Behavior: "ipcidr", Format: "mrs", RuleCount: 42, VehicleType: "File", UpdatedAt: ts},
			"a_http":   {Name: "a_http", Behavior: "domain", Format: "yaml", RuleCount: 150, VehicleType: "HTTP", UpdatedAt: ts},
			"m_inline": {Name: "m_inline", Behavior: "classical", Format: "", RuleCount: 3, VehicleType: "Inline"},
			"b_compat": {Name: "b_compat", Behavior: "domain", Format: "", RuleCount: 1, VehicleType: "Compatible"},
		},
	}
}

func TestRules_ReadyRefreshSyncsHomeCountAndSizeAndProviders(t *testing.T) {
	t.Parallel()

	a := New()
	cli := sampleRulesClient()
	a.SetKernel(&fakeEngine{}, cli, 7897)
	a.publish(func(s *Snapshot) {
		s.Run.Phase = PhaseReady
		a.applyGroups(s, []GroupView{{Name: "PROXY", Type: "Selector", Now: "HK"}})
	})
	a.flush()
	a.onKernelReady(cli)

	waitSnapshot(t, a, func(s Snapshot) bool { return s.Rules.Total == 4 })
	snap := a.Snapshot()
	if snap.Home.RulesCount != 4 {
		t.Fatalf("Home.RulesCount = %d, want 4", snap.Home.RulesCount)
	}
	if len(snap.Rules.Rules) != 4 {
		t.Fatalf("Rules 条数 = %d, want 4", len(snap.Rules.Rules))
	}
	if snap.Rules.Rules[0].Index != 1 || snap.Rules.Rules[0].SizeText != "1234" || snap.Rules.Rules[0].CanLocate {
		t.Fatalf("第 1 条规则映射有误：%+v", snap.Rules.Rules[0])
	}
	if snap.Rules.Rules[2].Index != 3 || snap.Rules.Rules[2].SizeText != "—" || !snap.Rules.Rules[2].CanLocate {
		t.Fatalf("第 3 条 RuleSet 映射有误：%+v", snap.Rules.Rules[2])
	}

	provs := snap.Rules.Providers
	if len(provs) != 4 {
		t.Fatalf("规则集数量 = %d, want 4", len(provs))
	}
	wantOrder := []string{"a_http", "b_compat", "m_inline", "z_file"}
	for i, w := range wantOrder {
		if provs[i].Name != w {
			t.Fatalf("规则集排序[%d] = %q, want %q", i, provs[i].Name, w)
		}
	}
	if !provs[0].CanUpdate || provs[1].CanUpdate || provs[2].CanUpdate || !provs[3].CanUpdate {
		t.Fatalf("CanUpdate 标记异常：%+v", provs)
	}
	if provs[2].Format != "—" || provs[2].UpdatedAtText != "—" {
		t.Fatalf("Inline 规则集空字段应映射为 —：%+v", provs[2])
	}
}

func TestRules_SearchDebouncePreservesIndexAndErrorRetainsOldList(t *testing.T) {
	t.Parallel()

	a := New()
	cli := sampleRulesClient()
	a.SetKernel(&fakeEngine{}, cli, 7897)
	a.publish(func(s *Snapshot) {
		s.Run.Phase = PhaseReady
		a.applyGroups(s, []GroupView{{Name: "PROXY", Type: "Selector", Now: "HK"}})
	})
	a.flush()
	a.RefreshRules()
	waitSnapshot(t, a, func(s Snapshot) bool { return s.Rules.Total == 4 })

	a.SetRulesSearch("alpha_list")
	time.Sleep(110 * time.Millisecond)
	waitSnapshot(t, a, func(s Snapshot) bool { return s.Rules.Query == "alpha_list" })
	snap := a.Snapshot()
	if len(snap.Rules.Rules) != 1 || snap.Rules.Rules[0].Index != 3 {
		t.Fatalf("搜索过滤未保留 1-based 原序：%+v", snap.Rules.Rules)
	}

	a.SetRulesSearch("")
	time.Sleep(110 * time.Millisecond)
	cli.mu.Lock()
	cli.rulesErr = errors.New("rules fetch timeout")
	cli.mu.Unlock()
	a.RefreshRules()
	waitSnapshot(t, a, func(s Snapshot) bool { return s.Rules.Error != "" })
	errSnap := a.Snapshot()
	if errSnap.Rules.Total != 4 || errSnap.Home.RulesCount != 4 || len(errSnap.Rules.Rules) != 4 {
		t.Fatalf("就绪态失败应保留旧规则与首页计数：total=%d home=%d len=%d",
			errSnap.Rules.Total, errSnap.Home.RulesCount, len(errSnap.Rules.Rules))
	}
}

func TestRules_UpdateProvidersRefreshOnceAndLocateProxyGroup(t *testing.T) {
	t.Parallel()

	a := New()
	cli := sampleRulesClient()
	cli.updateErrs = map[string]error{"z_file": errors.New("503 upstream timeout")}
	a.SetKernel(&fakeEngine{}, cli, 7897)
	a.publish(func(s *Snapshot) {
		s.Run.Phase = PhaseReady
		a.applyGroups(s, []GroupView{{Name: "PROXY", Type: "Selector", Now: "HK"}})
	})
	a.flush()
	a.RefreshRules()
	waitSnapshot(t, a, func(s Snapshot) bool { return len(s.Rules.Providers) == 4 })

	cli.mu.Lock()
	baseRulesCalls := cli.rulesCalls
	cli.mu.Unlock()

	a.UpdateAllRuleProviders()
	waitSnapshot(t, a, func(s Snapshot) bool {
		return !s.Rules.UpdatingAll && s.Rules.Providers[3].LastError != ""
	})
	cli.mu.Lock()
	afterAllCalls := cli.rulesCalls
	updated := append([]string(nil), cli.updatedNames...)
	cli.mu.Unlock()

	if afterAllCalls-baseRulesCalls != 1 {
		t.Fatalf("批量更新结束后应只统一刷新 1 次规则：delta = %d", afterAllCalls-baseRulesCalls)
	}
	if len(updated) != 2 {
		t.Fatalf("应仅更新 HTTP/File 2 个可刷新规则集并跳过 Inline/Compatible：updated = %v", updated)
	}
	if a.Snapshot().Rules.Providers[0].LastError != "" {
		t.Fatalf("a_http 更新成功不应有错误：%q", a.Snapshot().Rules.Providers[0].LastError)
	}

	// 单个更新成功后也应触发刷新。
	a.UpdateRuleProvider("a_http")
	waitSnapshot(t, a, func(s Snapshot) bool {
		cli.mu.Lock()
		n := cli.rulesCalls
		cli.mu.Unlock()
		return !s.Rules.Providers[0].Updating && n == afterAllCalls+1
	})

	// 跨页定位内置策略仅发提示且不改变 LocateSeq；定位常规策略组应清过滤并推进 LocateSeq。
	noticesBefore := len(a.Snapshot().Notices)
	seqBefore := a.Snapshot().Proxies.LocateSeq
	a.LocateProxyGroup("DIRECT")
	waitSnapshot(t, a, func(s Snapshot) bool { return len(s.Notices) > noticesBefore })
	if a.Snapshot().Proxies.LocateSeq != seqBefore {
		t.Fatal("内置策略 DIRECT 不应推进 LocateSeq")
	}

	a.SetProxyQuery("nonexistent")
	waitSnapshot(t, a, func(s Snapshot) bool { return s.Proxies.Prefs.Query == "nonexistent" })
	a.SetProxyRegion("香港")
	a.SetProxyFilter(uistate.ProxyFilterAvailable)
	waitSnapshot(t, a, func(s Snapshot) bool {
		return s.Proxies.Prefs.Region == "香港" &&
			s.Proxies.Prefs.Filter == uistate.ProxyFilterAvailable
	})
	a.LocateProxyGroup("PROXY")
	waitSnapshot(t, a, func(s Snapshot) bool { return s.Proxies.LocateSeq == seqBefore+1 })
	locSnap := a.Snapshot()
	if locSnap.Proxies.LocatedGroup != "PROXY" || locSnap.Proxies.Prefs.Query != "" {
		t.Fatalf("跨页定位状态有误：group=%q query=%q", locSnap.Proxies.LocatedGroup, locSnap.Proxies.Prefs.Query)
	}
	// FR-016：目标组可能被当前搜索/地区/状态筛选遮挡，定位必须放宽这些条件，
	// 并直接激活目标组（不持久化，重启仍回到入口组）。
	if prefs := locSnap.Proxies.Prefs; prefs.Query != "" || prefs.Region != "" ||
		prefs.Filter != uistate.ProxyFilterAll || prefs.ActiveGroup != "PROXY" {
		t.Fatalf("定位未放宽筛选或未激活目标组：%+v", prefs)
	}
}
