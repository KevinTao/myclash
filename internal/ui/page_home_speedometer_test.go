package ui

import (
	"image/png"
	"os"
	"path/filepath"
	"testing"

	mygoui "github.com/egoist/mygo/ui"

	"github.com/myclash/myclash/internal/app"
	"github.com/myclash/myclash/internal/ui/theme"
)

func TestSpeedToRatio_MonotonicLogScale(t *testing.T) {
	samples := []float64{
		0,
		512,
		1024,
		10 * 1024,
		100 * 1024,
		1024 * 1024,
		10 * 1024 * 1024,
		100 * 1024 * 1024,
	}
	prev := float32(-1)
	for _, s := range samples {
		got := speedToRatio(s)
		if got < 0 || got > 1 {
			t.Fatalf("speedToRatio(%v) 超出 [0,1]：%v", s, got)
		}
		if got <= prev && s > 0 {
			t.Fatalf("speedToRatio(%v)=%v 应严格大于前值 %v", s, got, prev)
		}
		prev = got
	}
	if speedToRatio(0) != 0 {
		t.Fatalf("0 速率应映射到 0，got %v", speedToRatio(0))
	}
	if speedToRatio(500*1024*1024) != 1 {
		t.Fatalf("超量程速率应截断到 1，got %v", speedToRatio(500*1024*1024))
	}
}

func TestHomeSpeedometerCard_RendersDarkAndLight(t *testing.T) {
	snap := app.DefaultSnapshot()
	snap.Traffic = app.TrafficView{
		Ready:     true,
		Down:      8.61 * 1024 * 1024,
		Up:        1.24 * 1024 * 1024,
		DownValue: "8.61",
		DownUnit:  "MB/s",
		UpValue:   "1.24",
		UpUnit:    "MB/s",
	}

	render := func(dark bool) *mygoui.Tester {
		sh := New(app.NewWithState(snap))
		mode := "light"
		if dark {
			mode = "dark"
		}
		view := func(c *mygoui.Context) {
			theme.Apply(c, mode)
			p := theme.PaletteFor(c)
			mygoui.Column(c).Fill().Padding(20).Background(p.BgFrom).Children(func() {
				sh.homeSpeedometerCard(c, snap, p).Width(320)
			})
		}
		tt := mygoui.NewTester(view, 360, 210)
		tt.SetDark(dark)
		return tt
	}

	darkTT := render(true)
	if !darkTT.HasText("8.61") || !darkTT.HasText("1.24 MB/s") {
		t.Fatalf("深色码表缺少预期速率文本：%q", darkTT.Texts())
	}

	lightTT := render(false)
	if !lightTT.HasText("8.61") || !lightTT.HasText("1.24 MB/s") {
		t.Fatalf("浅色码表缺少预期速率文本：%q", lightTT.Texts())
	}

	if outDir := os.Getenv("MYCLASH_DUMP_GAUGE_DIR"); outDir != "" {
		for name, tt := range map[string]*mygoui.Tester{
			"gauge-dark.png":  darkTT,
			"gauge-light.png": lightTT,
		} {
			f, err := os.Create(filepath.Join(outDir, name))
			if err != nil {
				t.Fatalf("创建 %s: %v", name, err)
			}
			if err := png.Encode(f, tt.Image()); err != nil {
				_ = f.Close()
				t.Fatalf("编码 %s: %v", name, err)
			}
			_ = f.Close()
		}
	}
}
