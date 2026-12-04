package ui

import (
	"math"
	"time"

	mygoui "github.com/egoist/mygo/ui"
	ggcard "github.com/kevintao/goglass/components/card"
	ggtheme "github.com/kevintao/goglass/theme"

	"github.com/myclash/myclash/internal/app"
	"github.com/myclash/myclash/internal/ui/theme"
	"github.com/myclash/myclash/locales"
)

const (
	// 汽车码表扫描角度：左下 150° 顺时针扫到右下 390°（共 240°）。
	speedDialStartDeg float64 = 150
	speedDialSweepDeg float64 = 240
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

// homeSpeedometerCard 绘制右上角「汽车码表」样式的实时上下行网速仪表盘卡片：
// 左侧为双同心圆弧仪表盘（外圈下载 + 阻尼指针、内圈上传），右侧为精确数值读数。
func (s *Shell) homeSpeedometerCard(c *mygoui.Context, snap app.Snapshot, p theme.Palette) ggcard.Card {
	gt := ggtheme.Resolve(c)
	tv := snap.Traffic

	downVal, downUnit := tv.DownValue, tv.DownUnit
	upVal, upUnit := tv.UpValue, tv.UpUnit
	targetDown := float32(0)
	targetUp := float32(0)
	if tv.Ready {
		targetDown = speedToRatio(tv.Down)
		targetUp = speedToRatio(tv.Up)
	} else {
		downVal, downUnit = "0.0", "B/s"
		upVal, upUnit = "0.0", "B/s"
	}

	_, winH := c.Size()
	compact := winH < homeDashboardCompactThreshold
	dialW, dialH := float32(156), float32(134)
	dialTopPad, valFont := float32(46), float32(20)
	readoutGap := float32(8)
	if compact {
		dialW, dialH = 124, 98
		dialTopPad, valFont = 30, 17
		readoutGap = 5
	}

	return homeCard(c, p, p.ChartDown,
		ggcard.Small(true),
		ggcard.Content(func() {
			mygoui.Row(c).Gap(14).AlignItems(mygoui.Center).Children(func() {
				dial := mygoui.Box(c).Size(dialW, dialH)
				animDown := dial.AnimateWith("home-speed-down", targetDown, 360*time.Millisecond, mygoui.EaseOut)
				animUp := dial.AnimateWith("home-speed-up", targetUp, 360*time.Millisecond, mygoui.EaseOut)
				dial.Draw(func(pt *mygoui.Painter, r mygoui.Rect) {
					drawSpeedometerDial(pt, r, p, gt, animDown, animUp)
				})
				// 仪表盘中心数字读数叠层（下载主读数）。
				dial.Children(func() {
					mygoui.Column(c).
						Fill().
						Padding(dialTopPad, 0, 0, 0).
						Center().
						Gap(1).
						Children(func() {
							mygoui.Text(c, downVal).
								FontSize(valFont).
								FontWeight(700).
								LetterSpacing(-0.4).
								TextColor(gt.Foreground).
								SingleLine()
							mygoui.Text(c, downUnit).
								FontSize(10).
								FontWeight(500).
								TextColor(gt.MutedText).
								SingleLine()
						})
				})

				// 右侧精确上下行速率读数栏。
				mygoui.Column(c).Grow(1).Gap(readoutGap).Children(func() {
					speedometerReadout(c, locales.TrafficDown(), trafficRateText(downVal, downUnit), p.ChartDown, gt)
					speedometerReadout(c, locales.TrafficUp(), trafficRateText(upVal, upUnit), p.ChartUp, gt)
				})
			})
		}),
	)
}

// speedometerReadout 绘制码表右侧的单行速率指示条（色点 + 标签 + 数值）。
func speedometerReadout(c *mygoui.Context, label, rate string, accent mygoui.Color, gt ggtheme.Theme) {
	mygoui.Column(c).
		Padding(7, 10).
		Radius(10).
		Background(accent.Alpha(0.11)).
		Border(gt.Hairline, accent.Alpha(0.28)).
		Gap(2).
		Children(func() {
			mygoui.Row(c).Gap(6).AlignItems(mygoui.Center).Children(func() {
				mygoui.Box(c).Size(7, 7).Radius(4).Background(accent)
				mygoui.Text(c, label).
					FontSize(theme.TextMicro).
					FontWeight(500).
					TextColor(gt.MutedText).
					SingleLine()
			})
			mygoui.Text(c, rate).
				FontSize(15).
				FontWeight(700).
				LetterSpacing(-0.2).
				TextColor(gt.Foreground).
				SingleLine()
		})
}

// drawSpeedometerDial 绘制双同心圆弧汽车码表：
// 外圈表示下载速度（带刻度与阻尼指针），内圈表示上传速度。
func drawSpeedometerDial(pt *mygoui.Painter, r mygoui.Rect, p theme.Palette, gt ggtheme.Theme, downRatio, upRatio float32) {
	cx := r.X + r.W*0.50
	cy := r.Y + r.H*0.56
	outerR := min(r.W, r.H)*0.46 - 2
	innerR := outerR - 13
	if outerR < 24 {
		return
	}

	trackColor := mygoui.RGBA(255, 255, 255, 0.12)

	// 1. 外圈与内圈底轨。
	outerTrack := buildArcPath(cx, cy, outerR, speedDialStartDeg, speedDialStartDeg+speedDialSweepDeg, 48)
	pt.StrokePath(outerTrack, 7.5, trackColor)

	innerTrack := buildArcPath(cx, cy, innerR, speedDialStartDeg, speedDialStartDeg+speedDialSweepDeg, 42)
	pt.StrokePath(innerTrack, 4.5, trackColor.Alpha(0.75))

	// 2. 外圈刻度线（6 个主刻度 + 20 个次刻度）。
	const totalTicks = 25
	for i := 0; i <= totalTicks; i++ {
		frac := float64(i) / float64(totalTicks)
		ang := degToRad(speedDialStartDeg + speedDialSweepDeg*frac)
		major := i%5 == 0
		r1 := outerR + 5.5
		r2 := outerR + 8.5
		w := float32(1.0)
		alpha := float32(0.28)
		if major {
			r2 = outerR + 10.5
			w = 1.6
			alpha = 0.55
		}
		tickColor := gt.MutedText.Alpha(alpha)
		if float32(frac) <= downRatio && downRatio > 0.01 {
			tickColor = p.ChartDown.Alpha(0.85)
		}
		x0 := cx + float32(math.Cos(ang))*r1
		y0 := cy + float32(math.Sin(ang))*r1
		x1 := cx + float32(math.Cos(ang))*r2
		y1 := cy + float32(math.Sin(ang))*r2
		tickPath := (&mygoui.Path{}).Cap(mygoui.RoundCap).MoveTo(x0, y0).LineTo(x1, y1)
		pt.StrokePath(tickPath, w, tickColor)
	}

	// 3. 外圈下载发光弧。
	downClamped := clamp01(downRatio)
	if downClamped > 0.005 {
		endDeg := speedDialStartDeg + speedDialSweepDeg*float64(downClamped)
		steps := max(8, int(48*downClamped))
		arc := buildArcPath(cx, cy, outerR, speedDialStartDeg, endDeg, steps)
		cyanEnd := mygoui.RGBA(34, 211, 238, 1)
		// 柔和发光外晕。
		pt.StrokePath(arc, 13, p.ChartDown.Alpha(0.22))
		pt.StrokePathGradient(arc, 7.5, mygoui.LinearGradient{
			Angle: 45,
			Stops: []mygoui.GradientStop{
				{Color: p.ChartDown, At: 0},
				{Color: cyanEnd, At: 1},
			},
		})
	}

	// 4. 内圈上传发光弧。
	upClamped := clamp01(upRatio)
	if upClamped > 0.005 {
		endDeg := speedDialStartDeg + speedDialSweepDeg*float64(upClamped)
		steps := max(8, int(42*upClamped))
		arc := buildArcPath(cx, cy, innerR, speedDialStartDeg, endDeg, steps)
		violetEnd := mygoui.RGBA(192, 132, 252, 1)
		pt.StrokePath(arc, 9, p.ChartUp.Alpha(0.20))
		pt.StrokePathGradient(arc, 4.5, mygoui.LinearGradient{
			Angle: 45,
			Stops: []mygoui.GradientStop{
				{Color: p.ChartUp, At: 0},
				{Color: violetEnd, At: 1},
			},
		})
	}

	// 5. 汽车码表指针（从表盘中心枢轴指向当前下载刻度）与中心圆帽。
	needleAng := degToRad(speedDialStartDeg + speedDialSweepDeg*float64(downClamped))
	cosA := float32(math.Cos(needleAng))
	sinA := float32(math.Sin(needleAng))
	tipR := outerR - 1
	tipX := cx + cosA*tipR
	tipY := cy + sinA*tipR

	needleColor := mygoui.RGBA(56, 189, 248, 0.95)
	needlePath := (&mygoui.Path{}).Cap(mygoui.RoundCap).MoveTo(cx, cy).LineTo(tipX, tipY)
	pt.StrokePath(needlePath, 2.4, needleColor)
	// 中心枢轴圆帽。
	hubOuter := (&mygoui.Path{}).Circle(cx, cy, 4.8)
	pt.FillPath(hubOuter, needleColor.Alpha(0.30))
	hubCore := (&mygoui.Path{}).Circle(cx, cy, 2.6)
	pt.FillPath(hubCore, gt.Foreground)
	// 指针尖端微光点。
	tipDot := (&mygoui.Path{}).Circle(tipX, tipY, 3.2)
	pt.FillPath(tipDot, mygoui.RGBA(224, 247, 255, 0.95))
	tipHalo := (&mygoui.Path{}).Circle(tipX, tipY, 6.2)
	pt.FillPath(tipHalo, p.ChartDown.Alpha(0.32))

	// 内环微弱高光装饰圆。
	centerRing := (&mygoui.Path{}).Circle(cx, cy, innerR-10)
	pt.StrokePath(centerRing, 0.75, trackColor.Alpha(0.45))
}

// buildArcPath 构造圆心 (cx, cy)、半径 radius 从 startDeg 到 endDeg 的圆弧路径。
func buildArcPath(cx, cy, radius float32, startDeg, endDeg float64, steps int) *mygoui.Path {
	path := (&mygoui.Path{}).Cap(mygoui.RoundCap)
	if steps < 2 {
		steps = 2
	}
	for i := 0; i <= steps; i++ {
		t := float64(i) / float64(steps)
		ang := degToRad(startDeg + (endDeg-startDeg)*t)
		x := cx + float32(math.Cos(ang))*radius
		y := cy + float32(math.Sin(ang))*radius
		if i == 0 {
			path.MoveTo(x, y)
		} else {
			path.LineTo(x, y)
		}
	}
	return path
}

// degToRad 将角度转换为弧度。
func degToRad(deg float64) float64 {
	return deg * math.Pi / 180.0
}
