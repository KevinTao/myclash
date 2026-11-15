package widget

import (
	mygoui "github.com/egoist/mygo/ui"

	"github.com/myclash/myclash/internal/ui/theme"
)

// TrafficData 是流量图需要的数值与刻度标签。
type TrafficData struct {
	// Down 与 Up 是最近 60 秒的速率（字节/秒），旧到新。
	Down, Up []float64
	// Count 是有效采样数，从 Down/Up 的开头向后取。
	Count int
	// YMax 是纵轴上限。
	YMax float64
	// YLabels 是从上到下的 5 个刻度文本。
	YLabels [5]string
	// AxisLabels 是从左到右的 5 个时间刻度文本。
	AxisLabels [5]string
	// Summary 是给读屏软件的一句话摘要；空表示不提供。
	Summary string
}

// VolumeData 是每分钟流量柱状图需要的数值与刻度标签。
type VolumeData struct {
	// Down 与 Up 是最近每分钟的流量（字节），旧到新，长度即柱子的槽位。
	Down, Up []float64
	// Count 是有效桶数，从 Down/Up 的开头向后取；不足槽位时左端留空。
	Count int
	// YMax 是纵轴上限。
	YMax float64
	// YLabels 是从上到下的 5 个刻度文本。
	YLabels [5]string
	// AxisLabels 是从左到右的 5 个时间刻度文本。
	AxisLabels [5]string
	// Summary 是给读屏软件的一句话摘要；空表示不提供。
	Summary string
}

// TrafficChart 返回上、下行双面积折线图，附带时间轴。
func TrafficChart(
	c *mygoui.Context, p theme.Palette, data TrafficData,
	height float32, emptyText string,
) mygoui.Element {
	return chartBlock(c, p, height, data.Summary, data.AxisLabels,
		data.Count < 2, emptyText, func(pt *mygoui.Painter, r mygoui.Rect) {
			paintTraffic(pt, r, p, data)
		})
}

// VolumeChart 返回每分钟上下行堆叠柱状图，附带时间轴。
func VolumeChart(
	c *mygoui.Context, p theme.Palette, data VolumeData,
	height float32, emptyText string,
) mygoui.Element {
	return chartBlock(c, p, height, data.Summary, data.AxisLabels,
		data.Count == 0, emptyText, func(pt *mygoui.Painter, r mygoui.Rect) {
			paintVolume(pt, r, p, data)
		})
}

// chartBlock 组合图表本体、读屏摘要、空态提示与时间轴。
func chartBlock(
	c *mygoui.Context, p theme.Palette, height float32,
	summary string, labels [5]string, empty bool, emptyText string,
	draw func(*mygoui.Painter, mygoui.Rect),
) mygoui.Element {
	return mygoui.Column(c).Gap(theme.SpaceTiny).Children(func() {
		chart := mygoui.Box(c).Height(height).Draw(draw)
		// 图表的数值不是文字，读屏软件看不到；用一句话把当前趋势说清楚。
		if summary != "" {
			chart.Label(summary)
		}
		if empty && emptyText != "" {
			chart.Children(func() {
				mygoui.Column(c).Fill().Center().Children(func() {
					mygoui.Text(c, emptyText).FontSize(theme.TextMicro).TextColor(p.TextMuted)
				})
			})
		}
		chartAxis(c, p, labels)
	})
}

// chartAxis 绘制图表底部的时间刻度行。
func chartAxis(c *mygoui.Context, p theme.Palette, labels [5]string) {
	mygoui.Row(c).Padding(theme.SpaceTiny, 2, 0, 42).
		Justify(mygoui.SpaceBetween).
		Children(func() {
			for _, label := range labels {
				mygoui.Text(c, label).FontSize(theme.TextEyebrow).TextColor(p.TextFaint)
			}
		})
}

// chartPlot 返回图表去掉坐标轴留白后的绘图区；太小时 ok 为假。
func chartPlot(r mygoui.Rect) (mygoui.Rect, bool) {
	const (
		left   = float32(40)
		top    = float32(8)
		right  = float32(8)
		bottom = float32(6)
	)
	plot := mygoui.Rect{
		X: r.X + left, Y: r.Y + top,
		W: r.W - left - right, H: r.H - top - bottom,
	}
	return plot, plot.W > 10 && plot.H > 10
}

// paintChartGrid 绘制横网格与纵轴刻度，返回绘图区。
func paintChartGrid(
	pt *mygoui.Painter, r mygoui.Rect, p theme.Palette, labels [5]string,
) (mygoui.Rect, bool) {
	plot, ok := chartPlot(r)
	if !ok {
		return plot, false
	}
	for i := 0; i < len(labels); i++ {
		y := plot.Y + plot.H*float32(i)/float32(len(labels)-1)
		pt.Line(plot.X, y, plot.X+plot.W, y, 1, p.Separator)
		pt.Text(r.X+2, y-6, labels[i], theme.TextEyebrow, p.TextFaint)
	}
	return plot, true
}

// paintTraffic 绘制网格、面积折线与空态基线。
func paintTraffic(
	pt *mygoui.Painter, r mygoui.Rect, p theme.Palette, data TrafficData,
) {
	plot, ok := paintChartGrid(pt, r, p, data.YLabels)
	if !ok {
		return
	}

	n := min(data.Count, len(data.Down), len(data.Up))
	if n < 2 {
		y := plot.Y + plot.H - 2
		pt.Line(plot.X, y, plot.X+plot.W, y, 1, p.Separator)
		return
	}

	down, up := data.Down[:n], data.Up[:n]
	yMax := data.YMax
	if yMax <= 0 {
		yMax = 1
	}
	xAt := func(i int) float32 { return plot.X + float32(i)/float32(n-1)*plot.W }
	yAt := func(v float64) float32 {
		return plot.Y + plot.H - float32(min(v, yMax)/yMax)*plot.H
	}
	pt.Clip(plot, 0, func() {
		series(pt, plot, down, xAt, yAt, p.ChartDown, p.ChartDownTop,
			p.ChartDown.Alpha(0))
		series(pt, plot, up, xAt, yAt, p.ChartUp, p.ChartUpTop,
			p.ChartUp.Alpha(0))
	})
}

// series 画一条面积折线与末端数据点。
func series(
	pt *mygoui.Painter, plot mygoui.Rect, values []float64,
	xAt func(int) float32, yAt func(float64) float32,
	color, fillTop, fillBottom mygoui.Color,
) {
	area := &mygoui.Path{}
	area.MoveTo(xAt(0), plot.Y+plot.H)
	for i, v := range values {
		area.LineTo(xAt(i), yAt(v))
	}
	area.LineTo(xAt(len(values)-1), plot.Y+plot.H)
	area.Close()
	pt.FillPathGradient(area, mygoui.LinearGradient{
		From: fillTop, To: fillBottom, Angle: 180, Oklab: false,
	})

	line := &mygoui.Path{}
	line.MoveTo(xAt(0), yAt(values[0]))
	for i := 1; i < len(values); i++ {
		line.LineTo(xAt(i), yAt(values[i]))
	}
	line.Join(mygoui.RoundJoin).Cap(mygoui.RoundCap)
	pt.StrokePath(line, 2, color)

	lastX, lastY := xAt(len(values)-1), yAt(values[len(values)-1])
	halo := &mygoui.Path{}
	halo.Circle(lastX, lastY, 6)
	pt.FillPath(halo, color.Alpha(0.16))
	dot := &mygoui.Path{}
	dot.Circle(lastX, lastY, 2.6)
	pt.FillPath(dot, color)
}

// paintVolume 绘制网格、堆叠柱与空态基线。
//
// 槽位固定为数组长度：有效桶靠右排，刚启动时左端留空，随着分钟累积逐渐
// 铺满，横轴刻度始终表示同一个时间窗口，「现在」永远在最右端。
func paintVolume(
	pt *mygoui.Painter, r mygoui.Rect, p theme.Palette, data VolumeData,
) {
	plot, ok := paintChartGrid(pt, r, p, data.YLabels)
	if !ok {
		return
	}
	baseY := plot.Y + plot.H
	pt.Line(plot.X, baseY, plot.X+plot.W, baseY, 1, p.Separator)

	slots := min(len(data.Down), len(data.Up))
	valid := min(data.Count, slots)
	if valid == 0 {
		return
	}
	paintVolumeBars(pt, plot, p, data, slots, valid)
}

// paintVolumeBars 绘制堆叠柱：下载在下、上传在上，最后一个桶高亮。
func paintVolumeBars(
	pt *mygoui.Painter, plot mygoui.Rect, p theme.Palette, data VolumeData,
	slots, valid int,
) {
	yMax := data.YMax
	if yMax <= 0 {
		yMax = 1
	}
	baseY := plot.Y + plot.H
	slotW := plot.W / float32(slots)
	barW := max(float32(2), min(float32(12), slotW*0.62))
	radius := min(float32(2), barW/2)

	for i := slots - valid; i < slots; i++ {
		down := max(data.Down[i], 0)
		up := max(data.Up[i], 0)
		if down+up <= 0 {
			continue
		}
		x := plot.X + float32(i)*slotW + (slotW-barW)/2
		downH := float32(min(down, yMax)/yMax) * plot.H
		upH := float32(min(up, max(yMax-down, 0))/yMax) * plot.H
		alpha := float32(0.72)
		if i == slots-1 {
			alpha = 0.98
		}
		pt.FillRadii(mygoui.Rect{X: x, Y: baseY - downH, W: barW, H: downH},
			theme.Radii(radius), p.ChartDown.Alpha(alpha))
		pt.FillRadii(mygoui.Rect{X: x, Y: baseY - downH - upH, W: barW, H: upH},
			theme.Radii(radius), p.ChartUp.Alpha(alpha))
	}
}
