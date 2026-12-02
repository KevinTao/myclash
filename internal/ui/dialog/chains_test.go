package dialog

import (
	"testing"

	"github.com/myclash/myclash/internal/app"
	"github.com/myclash/myclash/internal/config/chains"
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
	if !ed.SelectedGroups["PROXY"] {
		t.Fatal("expected first group PROXY pre-selected")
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
	if len(in.Chain.Hops) != 3 || len(in.Chain.Groups) != 2 {
		t.Fatalf("unexpected hops/groups: %+v", in.Chain)
	}
}
