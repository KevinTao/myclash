package widget

import (
	"image/png"
	"math"
	"os"
	"testing"

	mygoui "github.com/egoist/mygo/ui"

	"github.com/myclash/myclash/internal/ui/theme"
)

func TestLiquidGauge_RendersPercentagesAndLabels(t *testing.T) {
	items := []struct {
		frac  float64
		label string
		phase float64
	}{
		{0.89, "T", 0.3},
		{0.67, "W", 1.7},
		{0.83, "T", 3.1},
		{0.18, "余量", 4.2},
	}

	render := func(p theme.Palette) *mygoui.Tester {
		return mygoui.NewTester(func(c *mygoui.Context) {
			bg := mygoui.RGBA(18, 44, 56, 1)
			mygoui.Box(c).Fill().Background(bg).Center().Children(func() {
				mygoui.Row(c).Gap(16).AlignItems(mygoui.Center).Children(func() {
					for i, item := range items {
						LiquidGauge(c, p, item.frac,
							LiquidGaugeLabel(item.label),
							LiquidGaugePhase(item.phase),
							LiquidGaugeAutoTint(i == 3),
							LiquidGaugeKey(item.label+string(rune('0'+i))),
							LiquidGaugeAnimate(false),
						)
					}
				})
			})
		}, 380, 180)
	}

	darkTT := render(theme.DarkPalette())
	for _, want := range []string{"89%", "67%", "83%", "18%", "W", "余量"} {
		if !darkTT.HasText(want) {
			t.Errorf("深色模式缺少文本 %q", want)
		}
	}

	// 验证不同液位会产生可区分的像素渲染（0% 空瓶 vs 80% 充液）。
	emptyTT := mygoui.NewTester(func(c *mygoui.Context) {
		mygoui.Box(c).Fill().Background(mygoui.RGBA(18, 44, 56, 1)).Center().Children(func() {
			LiquidGauge(c, theme.DarkPalette(), 0, LiquidGaugeAnimate(false), LiquidGaugeValueText(""))
		})
	}, 120, 140)
	fullTT := mygoui.NewTester(func(c *mygoui.Context) {
		mygoui.Box(c).Fill().Background(mygoui.RGBA(18, 44, 56, 1)).Center().Children(func() {
			LiquidGauge(c, theme.DarkPalette(), 0.80, LiquidGaugeAnimate(false), LiquidGaugeValueText(""))
		})
	}, 120, 140)
	if emptyTT.Image().At(60, 88) == fullTT.Image().At(60, 88) {
		t.Fatal("0% 与 80% 液位的胶囊下部像素不应完全一致")
	}

	// 可选导出预览 PNG 供视觉走查。
	if outPath := os.Getenv("MYCLASH_DUMP_LIQUID_GAUGE"); outPath != "" {
		f, err := os.Create(outPath)
		if err != nil {
			t.Fatalf("创建预览图失败: %v", err)
		}
		if err := png.Encode(f, darkTT.Image()); err != nil {
			_ = f.Close()
			t.Fatalf("编码预览图失败: %v", err)
		}
		_ = f.Close()
	}
}

func TestLiquidGauge_ClampsInvalidFractionsAndCustomValue(t *testing.T) {
	tt := mygoui.NewTester(func(c *mygoui.Context) {
		mygoui.Row(c).Gap(8).Children(func() {
			LiquidGauge(c, theme.DarkPalette(), -0.5, LiquidGaugeKey("neg"), LiquidGaugeAnimate(false))
			LiquidGauge(c, theme.DarkPalette(), 1.8, LiquidGaugeKey("over"), LiquidGaugeAnimate(false))
			LiquidGauge(c, theme.DarkPalette(), math.NaN(),
				LiquidGaugeKey("nan"),
				LiquidGaugeSize(64, 112),
				LiquidGaugeValueText("—"),
				LiquidGaugeLabel("流量余量"),
				LiquidGaugeTooltip("暂无订阅配额数据"),
				LiquidGaugeAnimate(false),
			)
		})
	}, 260, 180)
	for _, want := range []string{"0%", "100%", "—", "流量余量"} {
		if !tt.HasText(want) {
			t.Errorf("缺少文本 %q", want)
		}
	}
}
