package widget

import (
	mygoui "github.com/egoist/mygo/ui"

	"github.com/myclash/myclash/internal/ui/theme"
)

// TrafficData 是流量图需要的数值与刻度标签。
type TrafficData struct {
	// Down 与 Up 是最近 60 秒的速率（字节/秒），旧到新。
	Down, Up []float64
	// Count 是有效采样数，从 Down/Up 的尾部取。
	Count int
	// YMax 是纵轴上限。
	YMax float64
	// YLabels 是从上到下的 5 个刻度文本。
	YLabels [5]string
	// AxisLabels 是从左到右的 5 个时间刻度文本。
	AxisLabels [5]string
}

// TrafficChart 返回上、下行双面积折线图，附带时间轴。
func TrafficChart(
	c *mygoui.Context, p theme.Palette, data TrafficData,
	height float32, emptyText string,
) mygoui.Element {
	return mygoui.Column(c).Gap(4).Children(func() {
		chart := mygoui.Box(c).Height(height).Draw(func(pt *mygoui.Painter, r mygoui.Rect) {
			paintTraffic(pt, r, p, data)
		})
		if data.Count < 2 && emptyText != "" {
			chart.Children(func() {
				mygoui.Column(c).Fill().Center().Children(func() {
					mygoui.Text(c, emptyText).FontSize(11).TextColor(p.TextMuted)
				})
			})
		}
		mygoui.Row(c).Padding(0, 0, 0, 40).
			Justify(mygoui.SpaceBetween).
			Children(func() {
				for _, label := range data.AxisLabels {
					mygoui.Text(c, label).FontSize(10.5).TextColor(p.TextMuted)
				}
			})
	})
}

// paintTraffic 绘制网格、面积折线与空态基线。
func paintTraffic(
	pt *mygoui.Painter, r mygoui.Rect, p theme.Palette, data TrafficData,
) {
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
	if plot.W <= 10 || plot.H <= 10 {
		return
	}

	for i := 0; i < len(data.YLabels); i++ {
		y := plot.Y + plot.H*float32(i)/float32(len(data.YLabels)-1)
		pt.Line(plot.X, y, plot.X+plot.W, y, 1, p.Separator)
		pt.Text(r.X+2, y-6, data.YLabels[i], 10, p.TextMuted)
	}

	n := min(data.Count, len(data.Down), len(data.Up))
	if n < 2 {
		y := plot.Y + plot.H - 2
		pt.Line(plot.X, y, plot.X+plot.W, y, 1, p.Separator)
		return
	}

	down, up := data.Down[len(data.Down)-n:], data.Up[len(data.Up)-n:]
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
