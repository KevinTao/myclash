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
	if progress == 1 || body == solarSun || from == to {
		return 1
	}
	// 非地月直航时，月球随首页一起出入画，避免在远端机位突然出现或消失。
	if body == solarMoon && from != solarMoon && to != solarMoon {
		body = solarEarth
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
	draw := func(p *mygoui.Painter, withEarth bool, scale float32) {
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
			drawSolarDisc(p, r, item.body, item.disc, maps[item.body], cam, opacity, scale)
		}
	}
	if !settled {
		draw(pt, true, pt.Scale())
		if earth != nil && !earthSeen {
			earth(pt, cam.project(r, solarEarth))
		}
		return
	}
	s.paintRetained(pt, solarFrameKey{r: r, scale: pt.Scale(), body: to, earthLayer: earth != nil, maps: maps},
		func(p *mygoui.Painter, scale float32) { draw(p, false, scale) })
	if earth != nil {
		if !earthSeen {
			earthDisc = solarStation(to).project(r, solarEarth)
		}
		earth(pt, earthDisc)
	}
}

// paintRetained captures a settled background once and only composites it on subsequent frames.
func (s *solarBackdrop) paintRetained(
	pt *mygoui.Painter, key solarFrameKey, draw func(*mygoui.Painter, float32),
) {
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
			// Canvas 的 Scale 固定为 1，需显式传入定格面的实际像素比例。
			p.Transform(transform, 0, 0, func() { draw(p, float32(w)/r.W) })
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

// solarDiscShader shades the mapped sphere and composites its rings or corona in one pass.
const solarDiscShader = `package main
var Center vec2
var Radius float
var PixelRadius float
var Tint vec3
var Light vec3
var Angle float
var HasMap float
var Sun float
var Rings float
var Opacity float

// 在经度接缝处循环取样，南北极则停在最后一排像素。
func sampleMap(uv vec2) vec3 {
    size := image0Size()
    coord := vec2(fract(uv.x), uv.y) * size
    return image0Sample(clamp(coord, vec2(0.5), size-0.5)).rgb
}

// 仅在能分辨纹理的近景补偿双线性过滤，掠射角和小天体不放大噪点。
func surfaceColor(n vec3, pixels float, facing float) vec3 {
    if HasMap <= 0.0 { return Tint }
    u := 0.5+(atan2(n.x,n.z)+Angle)/6.2831853
    v := 0.5+asin(clamp(n.y,-1.0,1.0))/3.14159265
    uv := vec2(u,v)
    color := sampleMap(uv)
    weight := smoothstep(100.0,300.0,pixels)*smoothstep(0.20,0.65,facing)
    if weight > 0.0 {
        stepUV := 1.5/image0Size()
        dx := vec2(stepUV.x,0.0)
        dy := vec2(0.0,stepUV.y)
        avg := (sampleMap(uv+dx)+sampleMap(uv-dx)+sampleMap(uv+dy)+sampleMap(uv-dy))*0.25
        contrast := dot(color-avg,vec3(0.24,0.65,0.11))
        color = clamp(color+clamp(contrast,-0.07,0.07)*weight*0.65,0.0,1.0)
    }
    return color
}

// 与云带共享倾角。投回环面计算径向分带，再沿入射光方向求球体投影。
func saturnRing(p vec2, rp vec2, pixels float) vec4 {
    r := length(vec2(rp.x,rp.y*2.8))
    aa := 1.8/pixels
    if r < 1.05-aa || r > 1.56+aa { return vec4(0.0) }
    inner := smoothstep(1.05-aa,1.17+aa,r)
    outer := 1.0-smoothstep(1.56-aa,1.56+aa,r)
    gap := smoothstep(0.007-aa,0.010+aa,abs(r-1.39))
    density := mix(0.36,0.94,smoothstep(1.15,1.20,r))-0.17*smoothstep(1.38,1.41,r)
    bands := 0.78+0.08*sin(r*57.0)+0.04*sin(r*103.0)
    bands += smoothstep(140.0,320.0,pixels)*(0.045*sin(r*318.0)+0.03*sin(r*474.0))
    ringPoint := vec3(p.x,-p.y,rp.y*2.615)
    shadow := length(ringPoint-Light*min(dot(ringPoint,Light),0.0))
    lighting := 0.24+0.76*smoothstep(0.97,1.03,shadow)
    alpha := inner*outer*gap*density
    return vec4(vec3(1.0,0.87,0.70)*bands*lighting*alpha,alpha)
}

func Fragment(dst vec4, pos vec2) vec4 {
    p := (pos-Center)/max(Radius,1.0)
    d := length(p)
    pixels := max(PixelRadius,1.0)
    aa := 0.82/pixels
    edge := 1.0-smoothstep(1.0-aa,1.0+aa,d)
    z := sqrt(max(0.0,1.0-dot(p,p)))
    n := vec3(p,z)
    behind := vec4(0.0)
    front := vec4(0.0)
    if Rings > 0.0 {
        rp := vec2(p.x*0.965926-p.y*0.258819,p.x*0.258819+p.y*0.965926)
        n = vec3(rp.x,rp.y*0.93405-z/2.8,rp.y/2.8+z*0.93405)
        ring := saturnRing(p,rp,pixels)
        if rp.y > 0.0 { front = ring } else { behind = ring }
    }
    if Sun > 0.0 {
        corona := exp(-max(d-0.97,0.0)*5.2)*(1.0-smoothstep(1.32,1.50,d))*0.52
        behind = vec4(1.0,0.58,0.18,1.0)*corona
    }
    if edge <= 0.0 { return (front+behind)*Opacity }
    surface := surfaceColor(n,pixels,z)
    lit := vec3(0.0)
    if Sun > 0.0 {
        lit = (surface+vec3(0.025,0.035,0.008))*(0.73+0.27*sqrt(z))
    } else {
        incidence := dot(vec3(p.x,-p.y,z),Light)
        daylight := smoothstep(-0.28,1.0,incidence)
        limb := pow(1.0-z,3.0)
        lit = surface*(0.18+0.81*daylight)+Tint*limb*(0.035+0.08*daylight)
    }
    disc := vec4(clamp(lit,0.0,1.0)*edge,edge)+behind*(1.0-edge)
    return (front+disc*(1.0-front.a))*Opacity
}`

var solarShaders = sync.OnceValues(func() (*shader.Shader, *shader.Shader) {
	sky, _ := shader.Compile(solarSkyShader)
	planet, _ := shader.Compile(solarDiscShader)
	return sky, planet
})

// drawSolarSky renders one star field whose origin moves with the camera.
func drawSolarSky(p *mygoui.Painter, r mygoui.Rect, cam solarLook) {
	const skyWrap = 128.0 * 23.0
	shiftX := float32(math.Mod(cam.yaw/(2*math.Pi)*skyWrap+cam.at.x*18/solarOrbitScale, skyWrap))
	shiftY := float32(cam.pitch*468 - cam.at.y*24 + cam.at.z*14/solarOrbitScale)
	if sky, _ := solarShaders(); sky != nil && p.Accelerated() {
		sky.Draw(p, r, shader.Options{Uniforms: map[string]any{"Shift": [2]float32{shiftX, shiftY}}})
		return
	}
	p.FillGradient(r, mygoui.LinearGradient{Angle: 135, From: mygoui.RGB(4, 8, 20), To: mygoui.RGB(12, 21, 43)}, 0)
	// 与着色器共用一周的宽度。机位从展开角回到 ±π 时，星空仍落在同一格。
	const step = 46
	const columns = skyWrap / step
	x0, y0 := math.Floor(float64(shiftX)/step), math.Floor(float64(shiftY)/step)
	for row := 0; row <= int(r.H)/step+1; row++ {
		for col := 0; col <= int(r.W)/step+1; col++ {
			x, y := int(x0)+col, int(y0)+row
			const rows = 1 << 16
			hx := uint32((x%columns + columns) % columns)
			hy := uint32((y%rows + rows) % rows)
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
func drawSolarDisc(
	p *mygoui.Painter, viewport mygoui.Rect, id solarBody, d solarDisc,
	bitmap *mygoui.Bitmap, cam solarLook, opacity, scale float32,
) {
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
			"Center": [2]float32{d.x - left, d.y - top}, "Radius": d.radius, "PixelRadius": d.radius * scale,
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
