package ui

import (
	"testing"

	mygoui "github.com/egoist/mygo/ui"

	"github.com/myclash/myclash/internal/app"
)

func TestHomeSubscriptionCard_ShowsProgressAndExpiry(t *testing.T) {
	snap := app.DefaultSnapshot()
	snap.Run.Phase = app.PhaseReady
	snap.Home.Profile = app.ProfileView{
		HasProfile: true,
		Name:       "xb1821.com",
		UpdatedAt:  "2026-11-28 14:20",
		Usable:     true,
		Usage: app.ProfileUsage{
			Used:      "42.5 GiB",
			Total:     "200.0 GiB",
			Remaining: "157.5 GiB",
			Expire:    "2026-12-13",
			Fraction:  0.2125,
			HasQuota:  true,
			Has:       true,
			ResetDays: 16,
		},
	}
	shell := New(app.NewWithState(snap))
	tt := mygoui.NewTester(shell.View, 1180, 760)

	for _, want := range []string{
		"当前订阅",
		"xb1821.com",
		"上次更新 14:20",
		"42.5 GiB / 200.0 GiB",
		"21%",
		"剩余 157.5 GiB",
		"到期 2026-12-13",
	} {
		if !tt.HasText(want) {
			t.Errorf("首页缺少订阅信息文本 %q；当前文本 %q", want, tt.Texts())
		}
	}
}

func TestHomeSubscriptionCard_ShowsFallbackRemainingTrafficWithoutTotal(t *testing.T) {
	snap := app.DefaultSnapshot()
	snap.Run.Phase = app.PhaseReady
	snap.Home.Profile = app.ProfileView{
		HasProfile: true,
		Name:       "local.yaml",
		Usable:     true,
		Usage: app.ProfileUsage{
			Remaining: "139.18 GB",
			Expire:    "2026-12-13",
			Has:       true,
			ResetDays: 16,
		},
	}
	shell := New(app.NewWithState(snap))
	tt := mygoui.NewTester(shell.View, 1180, 760)

	for _, want := range []string{"剩余流量", "139.18 GB", "剩余 139.18 GB", "到期 2026-12-13"} {
		if !tt.HasText(want) {
			t.Errorf("首页缺少兜底订阅文本 %q；当前文本 %q", want, tt.Texts())
		}
	}
}
