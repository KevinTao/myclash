package dialog

import (
	"slices"
	"testing"

	mygoui "github.com/egoist/mygo/ui"

	"github.com/myclash/myclash/internal/app"
	"github.com/myclash/myclash/internal/config/chains"
	"github.com/myclash/myclash/locales"
)

func TestChainEditorBuildInput(t *testing.T) {
	view := app.ProfileChainsView{
		UID:  "u1",
		Name: "MyProfile",
		EntryCandidates: []chains.ProxyCandidate{
			{Name: "HK-01", Type: "ss"},
			{Name: "SG-01", Type: "vmess"},
			{Name: "JP-01", Type: "vless"},
			{Name: "PROXY", Type: "select", IsGroup: true},
		},
		HopCandidates: []chains.ProxyCandidate{
			{Name: "HK-01", Type: "ss"},
			{Name: "SG-01", Type: "vmess"},
			{Name: "JP-01", Type: "vless"},
		},
		GroupNames: []string{"PROXY", "Streaming"},
	}

	ed := NewChainEditorAdd(view)
	if !ed.Open || len(ed.Hops) != 2 {
		t.Fatalf("unexpected initial editor state: %+v", ed)
	}
	if !slices.Equal(ed.Hops, []string{"", ""}) || len(ed.SelectedGroups) != 0 {
		t.Fatal("expected hops and groups to require an explicit choice")
	}
	ed.Name = "  HK-SG-JP  "
	ed.Hops = []string{"HK-01", "SG-01", "JP-01"}
	ed.SelectedGroups["Streaming"] = true

	in := ed.buildInput()
	if in.ProfileUID != "u1" || in.OldName != "" {
		t.Fatalf("unexpected meta: %+v", in)
	}
	if in.Chain.Name != "HK-SG-JP" {
		t.Fatalf("Name = %q, want HK-SG-JP", in.Chain.Name)
	}
	if len(in.Chain.Hops) != 3 || !slices.Equal(in.Chain.Groups, []string{"Streaming"}) {
		t.Fatalf("unexpected hops/groups: %+v", in.Chain)
	}
}

func TestChainEditorPicksHopsAndAddsRelayBeforeExit(t *testing.T) {
	nodes := []chains.ProxyCandidate{{Name: "Entry-01"}, {Name: "Relay-02"}, {Name: "Exit-03"}}
	ed := NewChainEditorAdd(app.ProfileChainsView{EntryCandidates: nodes, HopCandidates: nodes})
	ed.Name = "My chain"
	var saved app.ChainEditInput
	act := ChainEditorActions{Save: func(in app.ChainEditInput) error {
		saved = in
		return nil
	}}
	tt := mygoui.NewTester(func(c *mygoui.Context) { ChainEditorDialog(c, &ed, act) }, 900, 640)
	for _, label := range []string{"1 · " + locales.ChainsEditorHopEntry(), "Entry-01", "2 · " + locales.ChainsEditorHopExit(), "Exit-03", locales.ChainsEditorAddHop()} {
		if err := tt.Click(label); err != nil {
			t.Fatalf("click %q failed: %v; labels: %q", label, err, tt.Texts())
		}
	}
	if !slices.Equal(ed.Hops, []string{"Entry-01", "", "Exit-03"}) {
		t.Fatalf("adding a relay changed the exit: %v", ed.Hops)
	}
	if names, _ := ed.hopOptions(1); !slices.Equal(names, []string{"Relay-02"}) {
		t.Fatalf("relay options should exclude the chosen entry and exit: %v", names)
	}
	_ = tt.Click(locales.ChainsEditorSave())
	if saved.Chain.Name != "" {
		t.Fatal("an unselected relay should block saving")
	}
	for _, label := range []string{"2 · " + locales.ChainsEditorHopRelay("1"), "Relay-02", locales.ChainsEditorSave()} {
		if err := tt.Click(label); err != nil {
			t.Fatalf("click %q failed: %v; labels: %q", label, err, tt.Texts())
		}
	}
	if ed.Open || !slices.Equal(saved.Chain.Hops, []string{"Entry-01", "Relay-02", "Exit-03"}) {
		t.Fatalf("expected the edited chain to be saved in traffic order, got %+v", saved)
	}
}

func TestChainEditorRetainsUnavailableReferences(t *testing.T) {
	view := app.ProfileChainsView{EntryCandidates: []chains.ProxyCandidate{
		{Name: "Entry", IsGroup: true, References: []string{"Target"}},
		{Name: "Target", IsGroup: true}, {Name: "Exit"},
	}, GroupNames: []string{"Entry", "Target"}}
	row := app.ChainRow{Enabled: true, Name: "Chain", Hops: []string{"Entry", "Exit"}, Groups: []string{"Target", "Old target"}}
	view.HopCandidates = view.EntryCandidates[2:]
	ed := NewChainEditorEdit(view, row)
	if ed.validation() == "" || !ed.entryDependencies()["Target"] {
		t.Fatal("expected group loop validation")
	}
	ed.Enabled = false
	if issue := ed.validation(); issue != "" || !slices.Equal(ed.buildInput().Chain.Groups, row.Groups) {
		t.Fatalf("disabled draft should retain all references; issue=%q, groups=%v", issue, ed.buildInput().Chain.Groups)
	}
}

func TestChainsManagerSwitchUsesTheChosenGroup(t *testing.T) {
	row := app.ChainRow{Name: "Two-hop chain", Enabled: true, Hops: []string{"Entry", "Exit"}, Groups: []string{"Browse", "Video"}}
	m := NewChainsManager(app.ProfileChainsView{UID: "current", Name: "Test", Chains: []app.ChainRow{row}})
	snap := app.Snapshot{Run: app.RunState{Phase: app.PhaseReady, Mode: "rule"}, FollowProxy: app.FollowProxyView{ProfileUID: m.UID}}
	for _, group := range row.Groups {
		snap.Proxies.AllGroups = append(snap.Proxies.AllGroups, app.GroupView{
			Name: group, Selectable: true, Nodes: []app.NodeView{{Name: row.Name}},
		})
	}
	var switched []string
	act := ChainsManagerActions{Use: func(uid, group, name string) bool {
		switched = []string{uid, group, name}
		return true
	}}
	tt := mygoui.NewTester(func(c *mygoui.Context) { ChainsManagerDialog(c, &m, snap, act) }, 900, 600)
	_ = tt.Click(locales.ChainsUse())
	if switched != nil {
		t.Fatal("choosing a target group should be explicit")
	}
	for _, label := range []string{locales.ChainsUseGroup(), "Video", locales.ChainsUse()} {
		if err := tt.Click(label); err != nil {
			t.Fatalf("click %q failed: %v; labels: %q", label, err, tt.Texts())
		}
	}
	if !slices.Equal(switched, []string{m.UID, "Video", row.Name}) {
		t.Fatalf("wrong chain switch target: %v", switched)
	}
}
