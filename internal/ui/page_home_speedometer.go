package ui

import (
	"math"

	mygoui "github.com/egoist/mygo/ui"
	ggcard "github.com/kevintao/goglass/components/card"
	gggauge "github.com/kevintao/goglass/components/gauge"

	"github.com/myclash/myclash/internal/app"
	"github.com/myclash/myclash/internal/ui/theme"
	"github.com/myclash/myclash/locales"
)

// speedToRatio 把字节/秒速率按对数刻度映射到 [0, 1]，兼顾 KB/s 到 100+ MB/s：
// 0 -> 0.00, 1 KB/s -> 0.06, 10 KB/s -> 0.248, 100 KB/s -> 0.436,
// 1 MB/s -> 0.624, 10 MB/s -> 0.812, 100 MB/s+ -> 1.00。
func speedToRatio(bytesPerSec float64) float32 {
	if bytesPerSec <= 0 {
		return 0
	}
	const kb = 1024.0
	if bytesPerSec < kb {
		return float32((bytesPerSec / kb) * 0.06)
	}
	// log10(bytesPerSec / 1KB) 在 [0, 5] 区间对应 1 KB/s .. 100 MB/s。
	lg := math.Log10(bytesPerSec / kb)
	r := 0.06 + (lg/5.0)*0.94
	if r < 0 {
		return 0
	}
	if r > 1 {
		return 1
	}
	return float32(r)
}

// homeSpeedometerCard 使用两个 goglass 仪表盘（Arc 风格）分别展示实时下载与上传网速。
func (s *Shell) homeSpeedometerCard(c *mygoui.Context, snap app.Snapshot, p theme.Palette) ggcard.Card {
	tv := snap.Traffic

	downVal, downUnit := tv.DownValue, tv.DownUnit
	upVal, upUnit := tv.UpValue, tv.UpUnit
	downPct, upPct := 0.0, 0.0
	if tv.Ready {
		downPct = float64(speedToRatio(tv.Down)) * 100
		upPct = float64(speedToRatio(tv.Up)) * 100
	} else {
		downVal, downUnit = "0.0", "B/s"
		upVal, upUnit = "0.0", "B/s"
	}

	_, winH := c.Size()
	compact := winH < homeDashboardCompactThreshold
	dialH := float32(124)
	if compact {
		dialH = 92
	}
	return homeCard(c, p, p.ChartDown,
		ggcard.Small(true),
		ggcard.Content(func() {
			mygoui.Row(c).Gap(8).AlignItems(mygoui.Center).Children(func() {
				homeTrafficGauge(c, p, "speed-down", locales.TrafficDown(), downVal, downUnit, downPct, dialH, p.ChartDown)
				homeTrafficGauge(c, p, "speed-up", locales.TrafficUp(), upVal, upUnit, upPct, dialH, p.ChartUp)
			})
		}),
	)
}

// homeTrafficGauge 绘制单个 goglass Arc 速率仪表盘（下载或上传），
// 按采样值更新弧线，避免每次速率变化都触发一轮全窗口重绘。
func homeTrafficGauge(
	c *mygoui.Context, p theme.Palette, key, title, valText, unitText string,
	pct float64, height float32, tint mygoui.Color,
) {
	c.Key(key)
	v := pct
	gggauge.New(c, &v, 0, 100,
		gggauge.Arc,
		gggauge.Frameless(true),
		gggauge.Small(true),
		gggauge.Height(height),
		gggauge.Caption(title),
		gggauge.Label(unitText),
		gggauge.Format(func(float64) string { return valText }),
		gggauge.Tint(tint),
		gggauge.Light(gggauge.LightGlow),
		gggauge.Animated(false),
		gggauge.Name(title+" "+trafficRateText(valText, unitText)),
		gaugeSkin(p),
	).Grow(1).Basis(0)
}
