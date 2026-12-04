package app

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/myclash/myclash/internal/config/chains"
	"github.com/myclash/myclash/internal/config/profiles"
)

const chainTestProfileYAML = `
proxies:
  - name: HK-01
    type: socks5
    server: 127.0.0.1
    port: 1081
  - name: SG-01
    type: socks5
    server: 127.0.0.1
    port: 1082
  - name: JP-Exit
    type: socks5
    server: 127.0.0.1
    port: 1083
proxy-groups:
  - name: PROXY
    type: select
    proxies:
      - HK-01
      - SG-01
      - JP-Exit
rules:
  - MATCH,PROXY
`

func setupChainTestApp(t *testing.T) (*App, string) {
	t.Helper()
	dir := t.TempDir()
	uid := "p-chain-1"
	item := profiles.Item{
		UID:  uid,
		Type: profiles.SourceLocal,
		Name: "ChainTest",
		File: uid + ".yaml",
	}
	if err := os.MkdirAll(filepath.Join(dir, "profiles"), 0o700); err != nil {
		t.Fatalf("mkdir profiles: %v", err)
	}
	if err := profiles.WriteItemBody(dir, item, []byte(chainTestProfileYAML)); err != nil {
		t.Fatalf("write profile body: %v", err)
	}
	if err := profiles.SaveIndex(profiles.IndexPath(dir), profiles.Index{
		Current: uid,
		Items:   []profiles.Item{item},
	}); err != nil {
		t.Fatalf("save index: %v", err)
	}
	a := New()
	a.dir = dir
	return a, uid
}

func TestChainCRUDAndRuntimeInjection(t *testing.T) {
	a, uid := setupChainTestApp(t)

	view, err := a.LoadProfileChains(uid)
	if err != nil {
		t.Fatalf("LoadProfileChains: %v", err)
	}
	if len(view.HopCandidates) != 3 {
		t.Fatalf("HopCandidates = %d, want 3", len(view.HopCandidates))
	}
	if len(view.EntryCandidates) != 4 {
		t.Fatalf("EntryCandidates = %d, want 4 (3 proxies + 1 group)", len(view.EntryCandidates))
	}

	// Add 3-hop chain.
	err = a.SaveChain(ChainEditInput{
		ProfileUID: uid,
		Chain: chains.Chain{
			Name:    "HK-SG-JP",
			Enabled: true,
			Hops:    []string{"HK-01", "SG-01", "JP-Exit"},
			Groups:  []string{"PROXY"},
		},
	})
	if err != nil {
		t.Fatalf("SaveChain add: %v", err)
	}

	// Runtime YAML should contain the injected chain.
	rtBody, err := os.ReadFile(RuntimeConfigPath(a.DataDir()))
	if err != nil {
		t.Fatalf("read runtime config: %v", err)
	}
	if !strings.Contains(string(rtBody), "name: HK-SG-JP") {
		t.Fatalf("runtime config missing HK-SG-JP:\n%s", string(rtBody))
	}
	// Saving creates an available choice without persisting a manual selection.
	savedIdx, err := profiles.LoadIndex(profiles.IndexPath(a.DataDir()))
	if err != nil {
		t.Fatalf("load index: %v", err)
	}
	if it, at := savedIdx.Find(uid); at < 0 || len(it.Selected) != 0 {
		t.Fatalf("expected PROXY selection unchanged, got %+v", it.Selected)
	}

	// Update chain name and hops.
	err = a.SaveChain(ChainEditInput{
		ProfileUID: uid,
		OldName:    "HK-SG-JP",
		Chain: chains.Chain{
			Name:    "HK-JP-Direct",
			Enabled: true,
			Hops:    []string{"HK-01", "JP-Exit"},
			Groups:  []string{"PROXY"},
		},
	})
	if err != nil {
		t.Fatalf("SaveChain update: %v", err)
	}

	// Toggle off.
	if err := a.ToggleChain(uid, "HK-JP-Direct", false); err != nil {
		t.Fatalf("ToggleChain off: %v", err)
	}
	view, err = a.LoadProfileChains(uid)
	if err != nil {
		t.Fatalf("LoadProfileChains after toggle: %v", err)
	}
	if len(view.Chains) != 1 || view.Chains[0].Enabled {
		t.Fatalf("expected 1 disabled chain, got %+v", view.Chains)
	}

	// Delete chain.
	if err := a.DeleteChain(uid, "HK-JP-Direct"); err != nil {
		t.Fatalf("DeleteChain: %v", err)
	}
	view, err = a.LoadProfileChains(uid)
	if err != nil {
		t.Fatalf("LoadProfileChains after delete: %v", err)
	}
	if len(view.Chains) != 0 {
		t.Fatalf("expected 0 chains after delete, got %d", len(view.Chains))
	}
}

func TestChainSaveKeepsRuntimeChoiceUntilExplicitSwitch(t *testing.T) {
	a, uid := setupChainTestApp(t)
	core := &followProxyTestKernel{}
	a.SetKernel(core, core, 7897)
	item, err := a.profileItem(uid)
	if err != nil {
		t.Fatal(err)
	}
	a.runKernel(core, core, []byte(chainTestProfileYAML), 7897, item)
	a.flush()
	// 模拟尚未写入配置索引的内核运行中选择。
	if err := core.Select(context.Background(), "PROXY", "SG-01"); err != nil {
		t.Fatal(err)
	}
	ch := chains.Chain{Name: "HK-JP", Hops: []string{"HK-01", "JP-Exit"}, Groups: []string{"PROXY"}}
	if err := a.SaveChain(ChainEditInput{ProfileUID: uid, Chain: ch}); err != nil {
		t.Fatal(err)
	}
	if err := a.ToggleChain(uid, ch.Name, true); err != nil {
		t.Fatal(err)
	}
	a.flush()
	snap := a.Snapshot()
	group, _ := findGroup(snap.Proxies.AllGroups, "PROXY")
	if group.Now != "SG-01" || !snap.CanSelectChain("PROXY", ch.Name) || snap.FollowProxy.Node != "" {
		t.Fatalf("unexpected runtime after enabling chain: group=%+v follow=%+v", group, snap.FollowProxy)
	}
	if a.SelectChain("other-profile", "PROXY", ch.Name) || !a.SelectChain(uid, "PROXY", ch.Name) {
		t.Fatal("chain should only switch in the subscription currently running")
	}
	a.mu.RLock()
	done := a.proxySelectionTail
	a.mu.RUnlock()
	select {
	case <-done:
		a.flush()
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for the explicit chain selection")
	}
	item, err = a.profileItem(uid)
	if err != nil || item.Selected["PROXY"] != ch.Name || item.FollowProxy.Node != ch.Name {
		t.Fatalf("explicit choice was not saved: %+v, err=%v", item, err)
	}
}

func TestChainCandidatesRespectSubscriptionMerge(t *testing.T) {
	a, uid := setupChainTestApp(t)
	writeTestFile(t, profiles.MergePath(a.DataDir(), uid), []byte("proxy-groups: [{name: Merged, type: select, proxies: [HK-01]}]\n"))
	view, err := a.LoadProfileChains(uid)
	if err != nil || len(view.GroupNames) != 1 || view.GroupNames[0] != "Merged" {
		t.Fatalf("expected merged group, got %v, err=%v", view.GroupNames, err)
	}
}

func TestApplyChainRouteRegionsInheritsExitRegion(t *testing.T) {
	nodes := map[string]ProxyRouteNode{
		"办公专线": {
			Region:      parseRegion("办公专线"),
			DialerProxy: "新加坡 01 [办公专线 #1]",
		},
		"香港-洛杉矶": {
			Region:      parseRegion("香港-洛杉矶"),
			DialerProxy: "🇯🇵 东京 01 [香港-洛杉矶 #1]",
		},
		"🇯🇵 东京 01 [香港-洛杉矶 #1]": {
			Region:      parseRegion("东京 01 [香港-洛杉矶 #1]"),
			DialerProxy: "香港 01",
		},
	}
	cfg := chains.Config{
		Chains: []chains.Chain{
			{
				Name:    "办公专线",
				Enabled: true,
				Hops:    []string{"香港 01", "新加坡 01", "🇯🇵 日本住宅"},
			},
			{
				Name:    "香港-洛杉矶",
				Enabled: true,
				Hops:    []string{"香港 01", "🇯🇵 东京 01", "🇺🇸 洛杉矶 01"},
			},
		},
	}
	applyChainRouteRegions(nodes, cfg)
	if got := nodes["办公专线"]; got.Region.Code != "JP" || got.GeoName != "🇯🇵 日本住宅" {
		t.Fatalf("办公专线 = %+v, want Region.Code=JP GeoName=🇯🇵 日本住宅", got)
	}
	if got := nodes["香港-洛杉矶"]; got.Region.Code != "US" || got.GeoName != "🇺🇸 洛杉矶 01" {
		t.Fatalf("香港-洛杉矶 = %+v, want Region.Code=US GeoName=🇺🇸 洛杉矶 01", got)
	}
	if got := nodes["🇯🇵 东京 01 [香港-洛杉矶 #1]"]; got.Region.Code != "JP" || got.GeoName != "🇯🇵 东京 01" {
		t.Fatalf("中间跳点 = %+v, want Region.Code=JP GeoName=🇯🇵 东京 01", got)
	}
}

func TestSaveChain_DeletedTargetKeepsOverlay(t *testing.T) {
	a, _ := setupChainTestApp(t)
	err := a.SaveChain(ChainEditInput{ProfileUID: "removed", Chain: chains.Chain{
		Name: "stale", Enabled: true, Hops: []string{"HK-01", "JP-Exit"},
	}})
	if err == nil {
		t.Fatal("已删除配置的表单不应能修改全局链式节点")
	}
	cfg, err := chains.Load(chains.Path(a.DataDir()))
	if err != nil || !cfg.Empty() {
		t.Fatalf("链式配置已改变：%+v, err=%v", cfg, err)
	}
}
