package dialog

import (
	"context"
	"slices"
	"testing"
	"time"

	mygoui "github.com/egoist/mygo/ui"

	"github.com/myclash/myclash/internal/app"
	"github.com/myclash/myclash/internal/config/chains"
	"github.com/myclash/myclash/locales"
)

func TestChainEditorTestsDraftAndClearsResultWhenHopsChange(t *testing.T) {
	nodes := []chains.ProxyCandidate{{Name: "Entry"}, {Name: "Relay"}, {Name: "Exit"}}
	ed := NewChainEditorAdd(app.ProfileChainsView{UID: "subscription", EntryCandidates: nodes, HopCandidates: nodes})
	ed.Enabled = false
	started := make(chan app.ChainEditInput, 1)
	reply := make(chan app.ChainTestResult, 1)
	act := ChainEditorActions{Test: func(ctx context.Context, in app.ChainEditInput) (app.ChainTestResult, error) {
		started <- in
		select {
		case result := <-reply:
			return result, nil
		case <-ctx.Done():
			return app.ChainTestResult{}, ctx.Err()
		}
	}}
	tt := mygoui.NewTester(func(c *mygoui.Context) { ChainEditorDialog(c, &ed, act) }, 900, 600)
	_ = tt.Click(locales.ChainsTestAction())
	if ed.test != nil {
		t.Fatal("the probe should wait for the hops to be chosen")
	}

	ed.Hops = []string{"Entry", "Relay", "Exit"}
	tt.Frame()
	if err := tt.Click(locales.ChainsTestAction()); err != nil {
		t.Fatal(err)
	}
	select {
	case in := <-started:
		if in.ProfileUID != ed.ProfileUID || !slices.Equal(in.Chain.Hops, ed.Hops) || in.Chain.Name != "" || in.Chain.Enabled {
			t.Fatalf("unexpected probe input: %+v", in)
		}
	case <-time.After(time.Second):
		t.Fatal("the unnamed draft did not start testing")
	}
	if !tt.HasText(locales.ChainsTestRunning()) {
		t.Fatal("missing in-progress status")
	}
	reply <- app.ChainTestResult{FailedHop: 2, Detail: "connection refused"}
	deadline := time.Now().Add(time.Second)
	want := locales.ChainsTestFailedAt("2", "Relay")
	for !tt.HasText(want) && time.Now().Before(deadline) {
		tt.Advance(100 * time.Millisecond)
		time.Sleep(time.Millisecond)
	}
	if !tt.HasText(want) || !tt.HasText("connection refused") {
		t.Fatal("the probe failure did not identify the relay")
	}
	ed.Hops = []string{"Entry", "Exit"}
	tt.Frame()
	if ed.test != nil || tt.HasText(want) {
		t.Fatal("the old result must disappear after changing the route")
	}
}

func TestChainEditorCancelsProbeOnClose(t *testing.T) {
	nodes := []chains.ProxyCandidate{{Name: "Entry"}, {Name: "Exit"}}
	ed := NewChainEditorAdd(app.ProfileChainsView{EntryCandidates: nodes, HopCandidates: nodes})
	ed.Hops = []string{"Entry", "Exit"}
	stopped := make(chan struct{})
	act := ChainEditorActions{Test: func(ctx context.Context, in app.ChainEditInput) (app.ChainTestResult, error) {
		<-ctx.Done()
		close(stopped)
		return app.ChainTestResult{}, ctx.Err()
	}}
	tt := mygoui.NewTester(func(c *mygoui.Context) { ChainEditorDialog(c, &ed, act) }, 900, 600)
	for _, button := range []string{locales.ChainsTestAction(), locales.ActionCancel()} {
		if err := tt.Click(button); err != nil {
			t.Fatal(err)
		}
	}
	select {
	case <-stopped:
	case <-time.After(time.Second):
		t.Fatal("closing the editor should cancel the in-flight test")
	}
}
