package widget

import (
	"testing"

	mygoui "github.com/egoist/mygo/ui"

	"github.com/myclash/myclash/internal/ui/icons"
	"github.com/myclash/myclash/internal/ui/theme"
)

func TestWidgets_Render(t *testing.T) {
	tt := mygoui.NewTester(func(c *mygoui.Context) {
		p := theme.LightPalette()
		mygoui.Column(c).Padding(20).Gap(12).Children(func() {
			CardTitled(c, p, "Section", func() {
				mygoui.Text(c, "Card body")
				Pill(c, p, "On", p.GreenText, p.GreenSoft, p.Green)
			})
			mygoui.Row(c).Gap(8).Children(func() {
				SmallButton(c, p, icons.Check, "Apply", true)
				IconButton(c, p, icons.Settings, "Settings", false)
				IconTile(c, 36, 10, p.Accent, p.Purple, p.AccentText, icons.Bolt, 18)
			})
			Ring(c, p, 80, 0.65, "42", "ms", p.Green)
			EmptyState(c, p, icons.Sparkle, "Empty", "Nothing here yet.", 420, nil)
			TrafficChart(c, p, TrafficData{Count: 0}, 100, "Waiting for traffic")
		})
	}, 640, 620)

	for _, want := range []string{"Section", "Card body", "On", "Apply", "42", "Empty", "Waiting for traffic"} {
		if !tt.HasText(want) {
			t.Errorf("缺少文本 %q", want)
		}
	}
}

func TestTrafficChart_DrawsSamples(t *testing.T) {
	tt := mygoui.NewTester(func(c *mygoui.Context) {
		p := theme.DarkPalette()
		down := make([]float64, 60)
		up := make([]float64, 60)
		for i := range down {
			down[i] = float64(i) * 1024
			up[i] = float64(60-i) * 512
		}
		TrafficChart(c, p, TrafficData{
			Down: down, Up: up, Count: 60, YMax: 60 * 1024,
			YLabels:    [5]string{"60K", "45K", "30K", "15K", "0"},
			AxisLabels: [5]string{"60s", "45s", "30s", "15s", "now"},
		}, 140, "")
	}, 600, 220)
	if tt.FramePending() {
		tt.Frame()
	}
}
