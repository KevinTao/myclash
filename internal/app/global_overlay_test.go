package app

import (
	"bytes"
	"context"
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/myclash/myclash/internal/config/chains"
	"github.com/myclash/myclash/internal/config/profiles"
	"github.com/myclash/myclash/internal/config/rules"
)

// seedOverlayProfiles 写入两份可区分的订阅，最后一份是当前配置。
func seedOverlayProfiles(t *testing.T, dir string) {
	t.Helper()
	for _, uid := range []string{"background", "active"} {
		body := strings.Replace(chainTestProfileYAML, "MATCH,PROXY", "DOMAIN,"+uid+".example,DIRECT\n  - MATCH,PROXY", 1)
		seedItem(t, dir, profiles.Item{
			UID: uid, Name: uid, Type: profiles.SourceLocal, Selected: map[string]string{"PROXY": "HK-01"},
		}, body)
	}
}

func TestBackgroundOverlayReloadsOnlyCurrentProfile(t *testing.T) {
	a, dir, eng := newEditorTestApp(t)
	seedOverlayProfiles(t, dir)
	a.set(func(s *Snapshot) { s.Run.MixedPort = 8134 })
	a.flush()
	assertRuntime := func(starts int, chain bool) {
		t.Helper()
		disk, err := os.ReadFile(RuntimeConfigPath(dir))
		if err != nil || !bytes.Equal(disk, eng.last()) || eng.started() != starts {
			t.Fatalf("disk and engine differ, starts=%d want %d, err=%v", eng.started(), starts, err)
		}
		cfg := string(disk)
		if !strings.Contains(cfg, "active.example") || strings.Contains(cfg, "background.example") ||
			!strings.Contains(cfg, "mixed-port: 8134") || !strings.Contains(cfg, "shared.example") ||
			strings.Contains(cfg, "name: shared-chain") != chain {
			t.Fatalf("unexpected runtime:\n%s", disk)
		}
	}
	if err := a.AddRule(RuleEditInput{
		ProfileUID: "background", Target: RuleSaveTargetCustom,
		Rule: rules.Rule{Type: "DOMAIN", Payload: "shared.example", Proxy: "DIRECT"},
	}); err != nil {
		t.Fatal(err)
	}
	assertRuntime(1, false)
	if err := a.SaveChain(ChainEditInput{ProfileUID: "background", Chain: chains.Chain{
		Name: "shared-chain", Enabled: true, Hops: []string{"HK-01", "JP-Exit"}, Groups: []string{"PROXY"},
	}}); err != nil {
		t.Fatal(err)
	}
	assertRuntime(2, true)
	idx, err := profiles.LoadIndex(profiles.IndexPath(dir))
	if err != nil {
		t.Fatal(err)
	}
	bg, _ := idx.Find("background")
	active, _ := idx.Find("active")
	if idx.Current != "active" || active.Selected["PROXY"] != "HK-01" || bg.Selected["PROXY"] != "HK-01" {
		t.Fatalf("unexpected profile selection: %+v", idx)
	}
	for _, item := range []profiles.Item{active, bg} {
		raw, err := profiles.ReadItemBody(dir, item)
		if err != nil || strings.Contains(string(raw), "shared") || !strings.Contains(string(raw), item.UID+".example") {
			t.Fatalf("base profile %s changed: %s, err=%v", item.UID, raw, err)
		}
	}
	if err := a.ToggleChain("background", "shared-chain", false); err != nil {
		t.Fatal(err)
	}
	assertRuntime(3, false)
	if err := a.DeleteChain("background", "shared-chain"); err != nil {
		t.Fatal(err)
	}
	assertRuntime(4, false)
}

func TestGlobalOverlayValidatesBothProfilesAfterMerge(t *testing.T) {
	for _, incompatible := range []string{"background", "active"} {
		t.Run(incompatible, func(t *testing.T) {
			a, dir, eng := newEditorTestApp(t)
			seedOverlayProfiles(t, dir)
			writeTestFile(t, profiles.MergePath(dir, incompatible), []byte("proxy-groups: []\nrules: ['MATCH,DIRECT']\n"))
			indexPath := profiles.IndexPath(dir)
			indexBefore, err := os.ReadFile(indexPath)
			if err != nil {
				t.Fatal(err)
			}
			err = a.SaveChain(ChainEditInput{ProfileUID: "background", Chain: chains.Chain{
				Name: "chain", Enabled: true, Hops: []string{"HK-01", "JP-Exit"}, Groups: []string{"PROXY"},
			}})
			if err == nil || !strings.Contains(err.Error(), incompatible) || !strings.Contains(err.Error(), "目标策略组") {
				t.Fatalf("expected missing group in %s, got %v", incompatible, err)
			}
			err = a.AddRule(RuleEditInput{ProfileUID: "background", Target: RuleSaveTargetCustom,
				Rule: rules.Rule{Type: "DOMAIN", Payload: "shared.example", Proxy: "PROXY"},
			})
			if err == nil || !strings.Contains(err.Error(), incompatible) || !strings.Contains(err.Error(), "PROXY") {
				t.Fatalf("expected invalid rule policy in %s, got %v", incompatible, err)
			}
			for _, path := range []string{chains.Path(dir), rules.Path(dir), RuntimeConfigPath(dir)} {
				if _, err := os.Stat(path); !os.IsNotExist(err) {
					t.Fatalf("unexpected file %s: %v", path, err)
				}
			}
			indexAfter, err := os.ReadFile(indexPath)
			if err != nil || !bytes.Equal(indexBefore, indexAfter) || eng.started() != 0 {
				t.Fatalf("validation altered index or engine, err=%v", err)
			}
		})
	}
}

// rejectingOverlayEngine 模拟服务已收到新配置、但读取状态失败的情况。
type rejectingOverlayEngine struct{ *recordingEngine }

func (e rejectingOverlayEngine) Start(ctx context.Context, cfg []byte) error {
	if err := e.recordingEngine.Start(ctx, cfg); err != nil {
		return err
	}
	if bytes.Contains(cfg, []byte("name: rejected-chain")) {
		return errors.New("injected reload failure")
	}
	return nil
}

func TestGlobalOverlayReloadFailureRestoresFilesAndKernel(t *testing.T) {
	a, dir, eng := newEditorTestApp(t)
	seedOverlayProfiles(t, dir)
	a.SetKernel(rejectingOverlayEngine{eng}, &fakeKernelClient{proxies: sampleProxies()}, 7897)
	if err := a.AddRule(RuleEditInput{ProfileUID: "active", Target: RuleSaveTargetCustom,
		Rule: rules.Rule{Type: "DOMAIN", Payload: "previous.example", Proxy: "DIRECT"},
	}); err != nil {
		t.Fatal(err)
	}
	a.flush()
	prevRuntime := eng.last()
	prevHash := a.Snapshot().Runtime.Hash
	prevIndex, err := os.ReadFile(profiles.IndexPath(dir))
	if err != nil {
		t.Fatal(err)
	}
	err = a.SaveChain(ChainEditInput{ProfileUID: "background", Chain: chains.Chain{
		Name: "rejected-chain", Enabled: true, Hops: []string{"HK-01", "JP-Exit"}, Groups: []string{"PROXY"},
	}})
	if err == nil || !strings.Contains(err.Error(), "injected reload failure") {
		t.Fatalf("expected reload failure, got %v", err)
	}
	a.flush()
	for path, want := range map[string][]byte{profiles.IndexPath(dir): prevIndex, RuntimeConfigPath(dir): prevRuntime} {
		got, err := os.ReadFile(path)
		if err != nil || !bytes.Equal(got, want) {
			t.Fatalf("%s was not restored, err=%v", path, err)
		}
	}
	if _, err := os.Stat(chains.Path(dir)); !os.IsNotExist(err) {
		t.Fatalf("unexpected chain file after rollback, err=%v", err)
	}
	if eng.started() != 3 || !bytes.Equal(eng.last(), prevRuntime) || a.Snapshot().Runtime.Hash != prevHash {
		t.Fatal("kernel and published state should both use the previous runtime")
	}
}
