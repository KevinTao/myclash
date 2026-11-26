package ui

import (
	"testing"
	"time"

	mygoui "github.com/egoist/mygo/ui"

	"github.com/myclash/myclash/internal/app"
	"github.com/myclash/myclash/internal/ui/theme"
	"github.com/myclash/myclash/internal/unlock"
)

// TestUnlockPage_RenderBudget 断言 12 项流式刷新与全量渲染平均帧耗时 ≤ 4ms。
func TestUnlockPage_RenderBudget(t *testing.T) {
	if raceDetectorEnabled {
		t.Skip("竞态检测会放大帧耗时，性能预算不适用于 -race")
	}
	snap := app.DefaultSnapshot()
	for i := range snap.Unlock.Items {
		snap.Unlock.Items[i].Status = unlock.StatusUnlocked
		snap.Unlock.Items[i].Region = "US"
		snap.Unlock.Items[i].Elapsed = 88 * time.Millisecond
	}
	snap.Unlock.Done = len(snap.Unlock.Items)
	sh := New(app.NewWithState(snap))

	tt := mygoui.NewTester(func(c *mygoui.Context) {
		s := sh.app.Snapshot()
		theme.Apply(c, s.Verge.ThemeMode)
		p := theme.PaletteFor(c)
		mygoui.Column(c).Fill().Children(func() {
			sh.unlockPage(c, s, p)
		})
	}, 1180, 760)
	tt.Frame()

	const frames = 20
	start := time.Now()
	for i := 0; i < frames; i++ {
		tt.Frame()
	}
	avg := time.Since(start) / frames
	t.Logf("unlock 12-service avg frame = %v", avg)
	if avg > 4*time.Millisecond {
		t.Fatalf("avg frame = %v, exceeds 4ms budget", avg)
	}
}
