package widget

import (
	"math"

	mygoui "github.com/egoist/mygo/ui"

	"github.com/myclash/myclash/internal/ui/theme"
)

// Ring 返回一枚环形进度指示，中央显示数值与单位。
func Ring(
	c *mygoui.Context, p theme.Palette, size, fraction float32,
	value, unit string, color mygoui.Color,
) mygoui.Element {
	fraction = max(0, min(1, fraction))
	return mygoui.Box(c).Size(size, size).Draw(func(pt *mygoui.Painter, r mygoui.Rect) {
		stroke := float32(6)
		cx, cy := r.X+r.W/2, r.Y+r.H/2
		radius := min(r.W, r.H)/2 - stroke/2 - 1

		track := &mygoui.Path{}
		track.Circle(cx, cy, radius)
		pt.StrokePath(track, stroke, p.RingTrack)

		if fraction <= 0 {
			return
		}
		arc := arcPath(cx, cy, radius, -90, 360*fraction)
		arc.Cap(mygoui.RoundCap)
		pt.StrokePath(arc, stroke, color)
	}).Children(func() {
		mygoui.Column(c).Fill().Center().Gap(1).Children(func() {
			mygoui.Text(c, value).
				FontSize(20).
				FontWeight(600).
				TextColor(p.Text).
				TextAlign(mygoui.Center)
			if unit != "" {
				mygoui.Text(c, unit).
					FontSize(10).
					FontWeight(500).
					TextColor(p.TextMuted).
					TextAlign(mygoui.Center)
			}
		})
	})
}

// arcPath 返回从 start 度开始、顺时针扫过 sweep 度的圆弧路径。
func arcPath(cx, cy, radius, start, sweep float32) *mygoui.Path {
	path := &mygoui.Path{}
	if sweep <= 0 {
		return path
	}
	segments := int(math.Ceil(float64(sweep) / 90))
	step := sweep / float32(segments)
	angle := start
	x, y := pointOnCircle(cx, cy, radius, angle)
	path.MoveTo(x, y)
	for i := 0; i < segments; i++ {
		a1 := float64(angle) * math.Pi / 180
		a2 := float64(angle+step) * math.Pi / 180
		k := 4.0 / 3.0 * math.Tan((a2-a1)/4)
		x1 := float32(float64(x) - k*float64(y-cy))
		y1 := float32(float64(y) + k*float64(x-cx))
		nx, ny := pointOnCircle(cx, cy, radius, angle+step)
		x2 := float32(float64(nx) + k*float64(ny-cy))
		y2 := float32(float64(ny) - k*float64(nx-cx))
		path.CubeTo(x1, y1, x2, y2, nx, ny)
		angle += step
		x, y = nx, ny
	}
	return path
}

// pointOnCircle 返回圆上 angle 度的点，0 度为右侧、顺时针为正。
func pointOnCircle(cx, cy, radius, angle float32) (float32, float32) {
	rad := float64(angle) * math.Pi / 180
	return cx + radius*float32(math.Cos(rad)), cy + radius*float32(math.Sin(rad))
}
