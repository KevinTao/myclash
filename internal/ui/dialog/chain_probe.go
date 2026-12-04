package dialog

import (
	"context"
	"slices"
	"strconv"
	"time"

	mygoui "github.com/egoist/mygo/ui"

	"github.com/myclash/myclash/internal/app"
	"github.com/myclash/myclash/internal/config/chains"
	"github.com/myclash/myclash/internal/ui/icons"
	"github.com/myclash/myclash/internal/ui/theme"
	"github.com/myclash/myclash/internal/ui/widget"
	"github.com/myclash/myclash/locales"
)

// chainEditorTest owns one probe and the exact hops it tested.
type chainEditorTest struct {
	hops    []string
	cancel  context.CancelFunc
	waiting <-chan chainTestOutcome
	outcome chainTestOutcome
}

// chainTestOutcome combines a connectivity result with any preparation error.
type chainTestOutcome struct {
	result app.ChainTestResult
	err    error
}

// startTest runs the probe without capturing mutable editor state in the worker.
func (d *ChainEditor) startTest(run func(context.Context, app.ChainEditInput) (app.ChainTestResult, error)) {
	d.stopTest()
	in := d.buildInput()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan chainTestOutcome, 1)
	d.test = &chainEditorTest{hops: in.Chain.Hops, cancel: cancel, waiting: done}
	go func() {
		result, err := run(ctx, in)
		done <- chainTestOutcome{result: result, err: err}
	}()
}

// stopTest cancels the process and discards its result for the old draft.
func (d *ChainEditor) stopTest() {
	if d.test != nil {
		d.test.cancel()
		d.test = nil
	}
}

// updateTest consumes results on the UI thread while the draft is unchanged.
func (d *ChainEditor) updateTest(c *mygoui.Context) {
	if d.test == nil {
		return
	}
	if !slices.Equal(d.Hops, d.test.hops) {
		d.stopTest()
		return
	}
	if d.test.waiting == nil {
		return
	}
	select {
	case d.test.outcome = <-d.test.waiting:
		d.test.waiting = nil
		d.test.cancel()
	default:
		c.After(100 * time.Millisecond)
	}
}

// chainTestButton permits testing once the hops alone are ready.
func chainTestButton(c *mygoui.Context, p theme.Palette, d *ChainEditor, act ChainEditorActions) {
	if act.Test == nil {
		return
	}
	if d.test != nil && d.test.waiting != nil {
		if widget.SmallButton(c, p, nil, locales.ChainsTestCancel(), false).Clicked() {
			d.stopTest()
		}
		return
	}
	ready := chains.ValidateProbeHops(d.Hops) == nil && len(d.unavailableHops()) == 0
	btn := widget.SmallButton(c, p, icons.Bolt, locales.ChainsTestAction(), false)
	if !ready {
		btn.Disabled(true).Opacity(0.55).Tooltip(locales.ChainsTestChooseHops())
	}
	if ready && btn.Clicked() {
		d.startTest(act.Test)
		c.After(100 * time.Millisecond)
	}
}

// chainTestStatus displays probe progress, latency or the first failed prefix.
func chainTestStatus(c *mygoui.Context, p theme.Palette, test *chainEditorTest) {
	if test == nil {
		return
	}
	out := test.outcome
	result := out.result
	mygoui.Column(c).FillWidth().Gap(theme.SpaceHair).Children(func() {
		switch {
		case test.waiting != nil:
			chainEditorHint(c, p.TextMuted, locales.ChainsTestRunning())
		case out.err != nil:
			chainEditorHint(c, p.RedText, locales.ChainsTestError(out.err.Error()))
		case result.FailedHop > 0 && result.FailedHop <= len(test.hops):
			i := result.FailedHop
			chainEditorHint(c, p.OrangeText, locales.ChainsTestFailedAt(strconv.Itoa(i), test.hops[i-1]))
			if result.Detail != "" {
				mygoui.Text(c, result.Detail).MinWidth(0).SingleLine().Ellipsis("…").Tooltip(result.Detail).
					FontSize(theme.TextSmall).TextColor(p.TextMuted)
			}
		case result.DelayMS > 0:
			chainEditorHint(c, p.GreenText, locales.ChainsTestSucceeded(strconv.Itoa(result.DelayMS)))
		}
		if result.EntryMember != "" {
			chainEditorHint(c, p.TextMuted, locales.ChainsTestEntryMember(result.EntryMember))
		}
	})
}
