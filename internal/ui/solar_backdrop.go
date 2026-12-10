package ui

import (
	"image"
	"log/slog"
	"math"
	"sync"

	"github.com/egoist/mygo"
	mygoui "github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/shader"

	"github.com/myclash/myclash/internal/ui/assets"
)

// solarTextureSlots bounds the app's non-Earth texture references, including pending decodes.
const solarTextureSlots = 3

// solarTexture is a decoded map or a reservation for a decode in progress.
type solarTexture struct {
	bitmap *mygoui.Bitmap
	stamp  uint64
	busy   bool
	failed bool
	// uploadPending is cleared on the first draw using the newest pixels.
	uploadPending bool
}

// solarBackdrop owns the viewport cache and asynchronous texture publication.
type solarBackdrop struct {
	win      *mygo.Window
	textures [len(solarObjects)]solarTexture
	used     [len(solarObjects)]bool
	stamp    uint64
	visible  bool
	closed   bool
	load     func(string, func(*image.RGBA, error))
	wake     func()
	offHide  func()
	cache    *mygoui.Canvas
	key      solarFrameKey
	stats    solarBackdropStats
}

// solarFrameKey contains the state of a settled scene, excluding foreground state.
type solarFrameKey struct {
	r          mygoui.Rect
	scale      float32
	body       solarBody
	earthLayer bool
	maps       [len(solarObjects)]*mygoui.Bitmap
}

// suspend stops accepting visible work while allowing an in-flight decode to become reusable.
func (s *solarBackdrop) suspend() {
	s.visible = false
	s.used = [len(solarObjects)]bool{}
	s.key = solarFrameKey{}
}

// loadSolarMap decodes off the UI thread and publishes the result on the main thread.
func loadSolarMap(name string, publish func(*image.RGBA, error)) {
	go func() {
		pixels, err := assets.DecodeSolarTexture(name)
		mygo.RunOnMain(func() { publish(pixels, err) })
	}()
}

// release disconnects pending completions from the destroyed window and drops texture references.
func (s *solarBackdrop) release() {
	s.suspend()
	s.closed = true
	s.cache = nil
	if s.offHide != nil {
		s.offHide()
		s.offHide = nil
	}
	s.win, s.load, s.wake = nil, nil, nil
	s.textures = [len(solarObjects)]solarTexture{}
}

// texture requests only one decode for a body and keeps a fixed-size resident set.
func (s *solarBackdrop) texture(body solarBody) *mygoui.Bitmap {
	if body == solarEarth {
		return assets.EarthDayBitmap()
	}
	t := &s.textures[body]
	// A failed map stays on its static fallback for this visit. After it leaves
	// the requested set, allow a later visit to retry using the same slot.
	retry := t.failed && s.stamp-t.stamp > 1
	t.stamp = s.stamp
	if t.busy || t.failed && !retry {
		return nil
	}
	if !retry && t.bitmap != nil {
		return t.bitmap
	}
	s.requestTexture(body, t)
	return nil
}

// requestTexture starts a decode after reserving capacity for its result.
func (s *solarBackdrop) requestTexture(body solarBody, t *solarTexture) {
	if (s.win == nil && s.load == nil) || !s.visible || s.closed || !s.reserveTexture(t) {
		return
	}
	t.failed = false
	s.stats.loads++
	load := s.load
	if load == nil {
		load = loadSolarMap
	}
	name := solarObjects[body].name
	load(name, func(pixels *image.RGBA, err error) {
		s.finishTexture(body, pixels, err)
	})
}

// finishTexture accepts a CPU completion only while the original window still owns this scene.
func (s *solarBackdrop) finishTexture(body solarBody, pixels *image.RGBA, err error) {
	if s.closed {
		return
	}
	item := &s.textures[body]
	item.busy, item.failed = false, err != nil
	if err != nil {
		slog.Warn("太阳系贴图不可用", "天体", solarObjects[body].name, "错误", err)
	} else {
		s.stats.loaded[body]++
		item.uploadPending = true
		if item.bitmap == nil {
			item.bitmap = mygoui.NewBitmap(pixels)
		} else {
			item.bitmap.Update(pixels)
		}
	}
	if !s.visible || (!s.used[body] && !s.hasWaitingTexture()) {
		return
	}
	if s.wake != nil {
		s.wake()
	} else if s.win != nil && s.win.IsVisible() {
		s.win.Invalidate()
	}
}

// reserveTexture protects current and pending maps and reuses an unpinned GPU bitmap.
func (s *solarBackdrop) reserveTexture(t *solarTexture) bool {
	if t.bitmap != nil {
		t.busy = true
		s.stats.noteTextureSlots(s.textures)
		return true
	}
	count, oldest := 0, -1
	for i := range s.textures {
		item := s.textures[i]
		if item.busy || item.bitmap != nil {
			count++
		}
		if !s.used[i] && !item.busy && item.bitmap != nil &&
			(oldest < 0 || item.stamp < s.textures[oldest].stamp) {
			oldest = i
		}
	}
	if count >= solarTextureSlots {
		if oldest < 0 {
			return false
		}
		s.key = solarFrameKey{}
		t.bitmap = s.textures[oldest].bitmap
		s.textures[oldest] = solarTexture{}
		s.stats.reusedSlots++
	}
	t.busy = true
	s.stats.noteTextureSlots(s.textures)
	return true
}

// hasWaitingTexture reports whether freeing a decode slot unblocks a current object.
func (s *solarBackdrop) hasWaitingTexture() bool {
	for id, item := range s.textures {
		if solarBody(id) != solarEarth && s.used[id] && item.bitmap == nil && !item.failed && !item.busy {
			return true
		}
	}
	return false
}

// solarItem is one visible body and its projection.
type solarItem struct {
	body solarBody
	disc solarDisc
}

// solarSceneItems projects candidate bodies for the current view, drops those outside the viewport
// and orders the rest from far to near so planets, the Moon and the Sun occlude one another by real
// depth. Settled frames only keep the Sun and target (plus the Moon on the home Earth view).
func solarSceneItems(r mygoui.Rect, cam solarLook, from, to solarBody, settled bool) ([4]solarItem, int) {
	var candidates [4]solarBody
	count := 0
	addCandidate := func(b solarBody) {
		for i := range count {
			if candidates[i] == b {
				return
			}
		}
		candidates[count] = b
		count++
	}
	addCandidate(solarSun)
	addCandidate(to)
	if !settled {
		addCandidate(from)
	}
	if to == solarEarth || (!settled && from == solarEarth) {
		addCandidate(solarMoon)
	}

	var items [4]solarItem
	n := 0
	if settled {
		cam = solarStation(to)
	}
	for _, body := range candidates[:count] {
		disc := cam.project(r, body)
		if settled && body == to {
			disc = solarStationDisc(r, to)
		}
		if !disc.onScreen(r, body) {
			continue
		}
		i := n
		for ; i > 0 && items[i-1].disc.depth < disc.depth; i-- {
			items[i] = items[i-1]
		}
		items[i] = solarItem{body, disc}
		n++
	}
	return items, n
}

// solarBodyOpacity softens the appearance or exit of a non-settled endpoint that already sits
// inside the other station's frustum, preventing a single-frame pop at t=0 or t=1.
func solarBodyOpacity(body, from, to solarBody, progress float32) float32 {
	if progress == 1 || body == solarSun {
		return 1
	}
	opacity := float32(1)
	if body == to && !(from == solarEarth && to == solarMoon) && progress < .15 {
		opacity = min(opacity, earthPageEase(clamp01(progress/.15)))
	}
	if body == from && !(to == solarEarth && from == solarMoon) && progress > .85 {
		opacity = min(opacity, earthPageEase(clamp01((1-progress)/.15)))
	}
	return opacity
}

// pinnedSolarBody reports whether a visible body may request a texture. Passing bodies only use a
// map that is already resident, so a flight never churns the bounded texture slots.
func pinnedSolarBody(body, from, to solarBody, settled bool) bool {
	return body == solarSun || body == from || body == to || settled && to == solarEarth && body == solarMoon
}

// prepareTextures pins visible endpoints and prefetches the destination when accelerated.
func (s *solarBackdrop) prepareTextures(
	accelerated bool, items []solarItem, from, to solarBody, settled, earthLayer bool,
) [len(solarObjects)]*mygoui.Bitmap {
	s.used = [len(solarObjects)]bool{}
	for _, item := range items {
		s.stats.visible[item.body]++
		if pinnedSolarBody(item.body, from, to, settled) && (item.body != solarEarth || !earthLayer) {
			s.used[item.body] = true
		}
	}
	var maps [len(solarObjects)]*mygoui.Bitmap
	if !accelerated {
		return maps
	}
	if to != solarEarth {
		s.used[to] = true
		s.texture(to)
	}
	for _, item := range items {
		switch {
		case s.used[item.body]:
			maps[item.body] = s.texture(item.body)
		case item.body != solarEarth && s.textures[item.body].bitmap != nil && !s.textures[item.body].busy:
			maps[item.body] = s.textures[item.body].bitmap
		}
	}
	return maps
}

// paint draws the shared sky and visible bodies in depth order. When Earth is painted by its own
// layer, earth is called at Earth's depth while moving and on top of a settled frame.
func (s *solarBackdrop) paint(
	pt *mygoui.Painter, r mygoui.Rect, cam solarLook, from, to solarBody, progress float32,
	earth func(*mygoui.Painter, solarDisc),
) {
	s.visible = true
	s.stamp++
	settled := progress == 1
	if settled {
		cam = solarStation(to)
	}
	all, n := solarSceneItems(r, cam, from, to, settled)
	items := all[:n]
	maps := s.prepareTextures(pt.Accelerated(), items, from, to, settled, earth != nil)
	earthDisc, earthSeen := solarDisc{}, false
	for _, item := range items {
		if item.body == solarEarth {
			earthDisc, earthSeen = item.disc, true
		}
	}
	draw := func(p *mygoui.Painter, withEarth bool) {
		drawSolarSky(p, r, cam)
		for _, item := range items {
			if item.body == solarEarth && earth != nil {
				if withEarth {
					earth(p, item.disc)
				}
				continue
			}
			opacity := solarBodyOpacity(item.body, from, to, progress)
			if opacity <= 0 {
				continue
			}
			s.stats.bodyDraws[item.body]++
			if maps[item.body] != nil && s.textures[item.body].uploadPending {
				s.textures[item.body].uploadPending = false
				s.stats.uploadSubmissions++
			}
			drawSolarDisc(p, r, item.body, item.disc, maps[item.body], cam, opacity)
		}
	}
	if !settled {
		draw(pt, true)
		if earth != nil && !earthSeen {
			earth(pt, cam.project(r, solarEarth))
		}
		return
	}
	s.paintRetained(pt, solarFrameKey{r: r, scale: pt.Scale(), body: to, earthLayer: earth != nil, maps: maps},
		func(p *mygoui.Painter) { draw(p, false) })
	if earth != nil {
		if !earthSeen {
			earthDisc = solarStation(to).project(r, solarEarth)
		}
		earth(pt, earthDisc)
	}
}

// paintRetained captures a settled background once and only composites it on subsequent frames.
func (s *solarBackdrop) paintRetained(pt *mygoui.Painter, key solarFrameKey, draw func(*mygoui.Painter)) {
	r := key.r
	if s.cache == nil || s.key != key {
		w, h := earthFrameSize(r, key.scale)
		if w == 0 || h == 0 {
			return
		}
		if s.cache == nil {
			s.cache = mygoui.NewCanvas(w, h)
		} else if cw, ch := s.cache.Size(); cw != w || ch != h {
			s.cache = mygoui.NewCanvas(w, h)
		}
		s.cache.Draw(pt, func(p *mygoui.Painter) {
			transform := mygoui.Translation(-r.X, -r.Y).Then(mygoui.Scaling(float32(w)/r.W, float32(h)/r.H))
			p.Transform(transform, 0, 0, func() { draw(p) })
		})
		s.stats.surfaceRenders++
		s.key = key
	}
	pt.Image(s.cache.Bitmap(), r, mygoui.FillBox)
}

const solarSkyShader = `package main
var Shift vec2
func Fragment(dst vec4, pos vec2) vec4 {
    space := pos + Shift
    cell := floor(space / 23.0)
    cell.x = cell.x - 128.0 * floor(cell.x / 128.0)
    rnd := fract(sin(dot(cell, vec2(12.9898, 78.233))) * 43758.5453)
    offset := vec2(fract(rnd*19.0),fract(rnd*53.0))*0.72 + 0.14
    d := length(fract(space/23.0)-offset)
    lit := (1.0-smoothstep(0.014,0.060,d))*step(0.86,rnd)*(rnd-0.81)*4.3
    y := pos.y / max(rectSize().y,1.0)
    dark := mix(vec3(0.016,0.025,0.052),vec3(0.034,0.048,0.088),y)
    return vec4(dark + lit*vec3(0.74,0.82,1.0),1.0)
}`

const solarDiscShader = `package main
var Center vec2
var Radius float
var Tint vec3
var Light vec3
var Angle float
var HasMap float
var Sun float
var Rings float
var Opacity float
func Fragment(dst vec4, pos vec2) vec4 {
    p := (pos-Center)/max(Radius,1.0)
    d2 := dot(p,p)
    d := sqrt(d2)
    edge := 1.0-smoothstep(0.985,1.01,d)
    ringColor := vec3(0.0)
    ringAlpha := 0.0
    ringFront := 0.0
    if Rings > 0.0 {
        rp := vec2(p.x*0.966-p.y*0.259,p.x*0.259+p.y*0.966)
        band := length(rp*vec2(1.0,2.8))
        if band > 1.05 && band < 1.58 {
            detail := 0.48 + 0.24*sin(band*79.0) + 0.18*sin(band*41.0)
            gap := smoothstep(0.012,0.028,abs(band-1.38))
            ringAlpha = gap * smoothstep(1.05,1.10,band) * (1.0-smoothstep(1.53,1.58,band)) * 0.87
            ringColor = vec3(0.92,0.76,0.57) * detail
            if rp.y > 0.0 { ringFront = 1.0 }
        }
    }
    if Sun > 0.0 {
        corona := exp(-max(d-0.97,0.0)*5.2) * (1.0-smoothstep(1.32,1.50,d)) * 0.52
        if edge <= 0.0 {
            if corona <= 0.0 { return vec4(0.0) }
            return vec4(vec3(1.0,0.58,0.18)*corona, corona) * Opacity
        }
        z := sqrt(max(0.0,1.0-d2))
        lat := asin(clamp(-p.y,-1.0,1.0))
        u := fract(0.5+(atan2(p.x,z)+Angle)/6.2831853)
        v := clamp(0.5-lat/3.14159265,0.002,0.998)
        surface := Tint
        if HasMap > 0.0 {
            surface = image0Sample(vec2(u,v)*image0Size()).rgb
        }
        lit := clamp(surface*1.13+vec3(0.17,0.06,0.012)+vec3(0.18,0.08,0.01)*pow(1.0-z,2.0), 0.0, 1.0)
        outAlpha := edge + (1.0-edge)*corona
        outColor := lit*edge + vec3(1.0,0.58,0.18)*corona*(1.0-edge)
        return vec4(outColor, outAlpha) * Opacity
    }
    if edge <= 0.0 {
        if ringAlpha <= 0.0 { return vec4(0.0) }
        return vec4(ringColor*ringAlpha, ringAlpha) * Opacity
    }
    z := sqrt(max(0.0,1.0-d2))
    lat := asin(clamp(-p.y,-1.0,1.0))
    u := fract(0.5+(atan2(p.x,z)+Angle)/6.2831853)
    v := clamp(0.5-lat/3.14159265,0.002,0.998)
    surface := Tint
    if HasMap > 0.0 {
        surface = image0Sample(vec2(u,v)*image0Size()).rgb
    }
    daylight := smoothstep(-0.22,0.75,dot(vec3(p.x,-p.y,z),Light))
    lit := clamp(surface*(0.21+daylight*1.01) + Tint*pow(1.0-z,3.0)*(0.06+daylight*0.07), 0.0, 1.0)
    if ringAlpha <= 0.0 {
        return vec4(lit*edge, edge) * Opacity
    }
    if ringFront > 0.5 {
        outAlpha := ringAlpha + edge*(1.0-ringAlpha)
        outColor := ringColor*ringAlpha + lit*edge*(1.0-ringAlpha)
        return vec4(outColor, outAlpha) * Opacity
    }
    outAlpha := edge + ringAlpha*(1.0-edge)
    outColor := lit*edge + ringColor*ringAlpha*(1.0-edge)
    return vec4(outColor, outAlpha) * Opacity
}`

var solarShaders = sync.OnceValues(func() (*shader.Shader, *shader.Shader) {
	sky, _ := shader.Compile(solarSkyShader)
	planet, _ := shader.Compile(solarDiscShader)
	return sky, planet
})

// drawSolarSky renders one star field whose origin moves with the camera.
func drawSolarSky(p *mygoui.Painter, r mygoui.Rect, cam solarLook) {
	const skyWrap = 128.0 * 23.0
	shiftX := float32(math.Mod(cam.yaw/(2*math.Pi)*skyWrap+cam.at.x*18, skyWrap))
	shiftY := float32(cam.pitch*468 - cam.at.y*24 + cam.at.z*14)
	if sky, _ := solarShaders(); sky != nil && p.Accelerated() {
		sky.Draw(p, r, shader.Options{Uniforms: map[string]any{"Shift": [2]float32{shiftX, shiftY}}})
		return
	}
	p.FillGradient(r, mygoui.LinearGradient{Angle: 135, From: mygoui.RGB(4, 8, 20), To: mygoui.RGB(12, 21, 43)}, 0)
	const step = 48
	x0, y0 := math.Floor(float64(shiftX)/step), math.Floor(float64(shiftY)/step)
	for row := 0; row <= int(r.H)/step+1; row++ {
		for col := 0; col <= int(r.W)/step+1; col++ {
			x, y := int(x0)+col, int(y0)+row
			// Spatial coordinates are wrapped for a periodic 32-bit hash.
			const hashPeriod = 1 << 16
			hx := uint32((x%hashPeriod + hashPeriod) % hashPeriod)
			hy := uint32((y%hashPeriod + hashPeriod) % hashPeriod)
			seed := hx*1973 ^ hy*9277
			seed = (seed ^ (seed >> 9)) * 2246822519
			if seed%5 == 0 {
				continue
			}
			dot := mygoui.Rect{X: r.X + float32(x*step) + float32(seed%37) - shiftX,
				Y: r.Y + float32(y*step) + float32((seed>>10)%41) - shiftY, W: 1, H: 1}
			if r.Contains(dot.X, dot.Y) {
				p.Fill(dot, mygoui.RGBA(141, 170, 220, float32(18+seed%51)/255), 0)
			}
		}
	}
}

// drawSolarDisc clips each shader invocation to the planet's projected screen bounds.
func drawSolarDisc(p *mygoui.Painter, viewport mygoui.Rect, id solarBody, d solarDisc, bitmap *mygoui.Bitmap, cam solarLook, opacity float32) {
	extent := d.radius * solarExtent(id)
	rings, sun, mapped := float32(0), float32(0), float32(0)
	if id == solarSaturn {
		rings = 1
	}
	if id == solarSun {
		sun = 1
	}
	if bitmap != nil {
		mapped = 1
	}
	left, top := max(viewport.X, d.x-extent), max(viewport.Y, d.y-extent)
	right, bottom := min(viewport.X+viewport.W, d.x+extent), min(viewport.Y+viewport.H, d.y+extent)
	area := mygoui.Rect{X: left, Y: top, W: right - left, H: bottom - top}
	if area.W <= 0 || area.H <= 0 {
		return
	}
	obj := solarObjects[id]
	if _, shaderProgram := solarShaders(); shaderProgram != nil && p.Accelerated() {
		shaderProgram.Draw(p, area, shader.Options{Uniforms: map[string]any{
			"Center": [2]float32{d.x - left, d.y - top}, "Radius": d.radius,
			"Tint": obj.tint, "Light": cam.solarLight(id), "Angle": cam.surfaceAngle(id),
			"HasMap": mapped, "Sun": sun, "Rings": rings, "Opacity": opacity,
		}, Images: [4]*mygoui.Bitmap{bitmap}})
		return
	}
	circle := mygoui.Rect{X: d.x - d.radius, Y: d.y - d.radius, W: 2 * d.radius, H: 2 * d.radius}
	tint := obj.tint
	tint.A = uint8(float32(tint.A) * opacity)
	dark := mygoui.RGBA(17, 26, 45, opacity)
	p.Clip(viewport, 0, func() {
		if id == solarSaturn {
			p.Transform(mygoui.Rotation(-16), d.x, d.y, func() {
				band := mygoui.Rect{X: d.x - d.radius*1.57, Y: d.y - d.radius*.33, W: d.radius * 3.14, H: d.radius * .66}
				p.Fill(band, mygoui.RGBA(197, 163, 126, .54*opacity), d.radius)
			})
		}
		p.FillGradient(circle, mygoui.LinearGradient{Angle: 135, From: tint, To: dark}, d.radius)
	})
}
