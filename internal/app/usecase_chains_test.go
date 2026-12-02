package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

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
	// Enabling a chain with target group should auto-select it in profiles.yaml.
	savedIdx, err := profiles.LoadIndex(profiles.IndexPath(a.DataDir()))
	if err != nil {
		t.Fatalf("load index: %v", err)
	}
	if it, at := savedIdx.Find(uid); at < 0 || it.Selected["PROXY"] != "HK-SG-JP" {
		t.Fatalf("expected PROXY auto-selected to HK-SG-JP, got %+v", it.Selected)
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

func TestApplyChainRouteRegionsInheritsExitRegion(t *testing.T) {
	nodes := map[string]ProxyRouteNode{
		"办公专线": {
			Region:      parseRegion("办公专线"),
			DialerProxy: "新加坡 01 [办公专线 #1]",
		},
	}
	cfg := chains.Config{
		Chains: []chains.Chain{
			{
				Name:    "办公专线",
				Enabled: true,
				Hops:    []string{"香港 01", "新加坡 01", "🇯🇵 日本住宅"},
			},
		},
	}
	applyChainRouteRegions(nodes, cfg)
	if got := nodes["办公专线"].Region.Code; got != "JP" {
		t.Fatalf("inherited Region.Code = %q, want JP", got)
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
