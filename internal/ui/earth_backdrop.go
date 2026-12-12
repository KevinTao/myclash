package ui

import (
	"math"
	"slices"

	mygoui "github.com/egoist/mygo/ui"
)

// earthFramePixelBudget bounds the retained color surface to 16 MiB of RGBA pixels.
const earthFramePixelBudget = 4 * 1024 * 1024

// earthFrameKey contains only inputs that change the background image.
type earthFrameKey struct {
	rect  mygoui.Rect
	scale float32
	pose  earthPose
	color mygoui.Color
	blend float32
	layer float32
}

// earthBackdrop retains the last settled Earth frame independently of foreground redraws.
type earthBackdrop struct {
	key     earthFrameKey
	geo     earthGeoScene
	canvas  *mygoui.Canvas
	renders uint64
}

// invalidate forgets content while preserving the reusable surface for the same window.
func (b *earthBackdrop) invalidate() {
	b.key = earthFrameKey{}
	b.geo = earthGeoScene{}
}

// sameEarthGeo reports whether both scenes paint the same markers and route.
func sameEarthGeo(a, b earthGeoScene) bool {
	return a.hasOrig == b.hasOrig && a.origin == b.origin &&
		slices.Equal(a.nodes, b.nodes) && slices.Equal(a.route, b.route)
}

// earthFrameSize chooses a proportional resolution that fits the surface budget.
func earthFrameSize(r mygoui.Rect, scale float32) (int, int) {
	w, h := float64(r.W*scale), float64(r.H*scale)
	if w <= 0 || h <= 0 {
		return 0, 0
	}
	if w*h > earthFramePixelBudget {
		factor := math.Sqrt(earthFramePixelBudget / (w * h))
		w, h = w*factor, h*factor
	}
	// Floor both dimensions before enforcing the cap on an extremely thin surface.
	height := min(earthFramePixelBudget, max(1, int(h)))
	width := min(earthFramePixelBudget/height, max(1, int(w)))
	return width, height
}

// paint redraws the retained image only after a background input changes.
func (b *earthBackdrop) paint(
	pt *mygoui.Painter, key earthFrameKey, geo earthGeoScene, draw func(*mygoui.Painter, float32),
) {
	if b.canvas == nil || b.key != key || !sameEarthGeo(b.geo, geo) {
		w, h := earthFrameSize(key.rect, key.scale)
		if w == 0 || h == 0 {
			return
		}
		if b.canvas == nil {
			b.canvas = mygoui.NewCanvas(w, h)
		} else if cw, ch := b.canvas.Size(); cw != w || ch != h {
			b.canvas = mygoui.NewCanvas(w, h)
		}
		b.canvas.Draw(pt, func(cp *mygoui.Painter) {
			scale := mygoui.Scaling(float32(w)/key.rect.W, float32(h)/key.rect.H)
			offset := mygoui.Translation(-key.rect.X, -key.rect.Y)
			cp.Transform(offset.Then(scale), 0, 0, func() { draw(cp, float32(w)/key.rect.W) })
		})
		b.key, b.geo = key, geo
		b.renders++
	}
	pt.Image(b.canvas.Bitmap(), key.rect, mygoui.FillBox)
}
