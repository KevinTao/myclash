package widget

import (
	"math"

	mygoui "github.com/egoist/mygo/ui"

	"github.com/myclash/myclash/internal/ui/theme"
)

// Ring 返回一枚延迟环：底环、带柔光的进度弧，中央是数值与单位。
//
// 环径、线宽与字号取自设计稿；进度弧先描一道更宽的半透明弧作光晕，再描
// 实线，等同样式表里的 drop-shadow，但只多画一遍路径。
func Ring(
	c *mygoui.Context, p theme.Palette, size, fraction float32,
	value, unit string, color mygoui.Color,
) mygoui.Element {
	fraction = max(0, min(1, fraction))
	return mygoui.Box(c).Size(size, size).Draw(func(pt *mygoui.Painter, r mygoui.Rect) {
		// 设计稿的环画在 100×100 画布上：半径 42、线宽 7，按比例缩放到 size。
		stroke := max(2, min(r.W, r.H)*0.07)
		cx, cy := r.X+r.W/2, r.Y+r.H/2
		radius := min(r.W, r.H) / 2 * 0.84

		track := &mygoui.Path{}
		track.Circle(cx, cy, radius)
		pt.StrokePath(track, stroke, p.RingTrack)

		if fraction <= 0 {
			return
		}
		arc := arcPath(cx, cy, radius, -90, 360*fraction)
		arc.Cap(mygoui.RoundCap)
		glow := arcPath(cx, cy, radius, -90, 360*fraction)
		glow.Cap(mygoui.RoundCap)
		pt.StrokePath(glow, stroke+4, color.Alpha(0.28))
		pt.StrokePath(arc, stroke, color)
	}).Children(func() {
		mygoui.Column(c).Fill().Center().Gap(theme.SpaceHair).Children(func() {
			mygoui.Text(c, value).
				FontSize(theme.TextRing).
				FontWeight(600).
				LetterSpacing(-0.4).
				TextColor(p.Text).
				TextAlign(mygoui.Center)
			if unit != "" {
				mygoui.Text(c, unit).
					FontSize(theme.TextEyebrow).
					FontWeight(500).
					LetterSpacing(0.2).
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
