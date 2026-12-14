package ui

import (
	"math"

	mygoui "github.com/egoist/mygo/ui"
)

// solarBody identifies a scene object. The Sun has no corresponding page.
type solarBody uint8

const (
	solarEarth solarBody = iota
	solarMercury
	solarVenus
	solarJupiter
	solarSaturn
	solarMars
	solarNeptune
	solarMoon
	solarSun
)

// Composition constants shared by every station and flight.
const (
	// solarLens is both the station distance in body radii and the focal length in station radii,
	// so every target lands with the same screen size through one constant lens.
	solarLens = 3.0
	// 光轴落在右侧略偏下，给顶部导航、左侧日冕和土星环留出空间。
	solarAnchorX, solarAnchorY = .64, .52
	// solarStationTilt raises every station above the orbital plane so farther bodies sit higher.
	solarStationTilt = .20
	// solarNearPlane culls objects at or behind the camera.
	solarNearPlane = .02
	// solarOrbitScale expands the orbital spacing uniformly from the atlas coordinates while
	// keeping planet sizes, Earth-Moon framing, and route geometry intact.
	solarOrbitScale = 1.8
	// solarSunBase and solarSunGrowth compress the Sun: its visual radius grows with camera distance,
	// so its apparent size still shrinks with orbit, but far more gently than a physical Sun.
	solarSunBase   = .33
	solarSunGrowth = .39
	// solarMoonDepth places the Moon behind Earth's right shoulder in the home frame, far enough that
	// Earth stays behind the camera on the Moon page.
	solarMoonDepth = 1.25
)

// solarObject uses design-scale coordinates from the route atlas rather than orbital distances.
type solarObject struct {
	name, path string
	center     vec3d
	radius     float64
	tint       mygoui.Color
}

// solarObjects keeps the atlas layout. The Moon is placed by init from the home composition.
var solarObjects = [...]solarObject{
	solarEarth:   {"earth", "/", vec3d{x: 1.67, z: .64}, .19, mygoui.RGB(53, 115, 160)},
	solarMercury: {"mercury", "/proxies", vec3d{x: .81, z: .41}, .115, mygoui.RGB(153, 143, 133)},
	solarVenus:   {"venus", "/profiles", vec3d{x: -.33, z: -1.29}, .145, mygoui.RGB(209, 168, 118)},
	solarJupiter: {"jupiter", "/connections", vec3d{x: -2.28, z: 1.17}, .26, mygoui.RGB(206, 159, 122)},
	solarSaturn:  {"saturn", "/rules", vec3d{x: 2.17, z: -2.02}, .21, mygoui.RGB(213, 184, 135)},
	solarMars:    {"mars", "/logs", vec3d{x: -1.46, z: -1.65}, .13, mygoui.RGB(204, 116, 85)},
	solarNeptune: {"neptune", "/unlock", vec3d{x: 3.09, z: -1.45}, .18, mygoui.RGB(81, 117, 214)},
	solarMoon:    {"moon", "/settings", vec3d{x: 1.98, z: .43}, .08, mygoui.RGB(177, 181, 190)},
	solarSun:     {name: "sun", radius: .51, tint: mygoui.RGB(247, 172, 80)},
}

// solarStations holds the fixed camera of every page, solved once from the composition rules.
var solarStations [solarSun]solarLook

// solarReferenceFrame is the 3:2 frame, in station-radius units, used to solve the stations.
var solarReferenceFrame = mygoui.Rect{W: 5, H: 5.0 / 1.5}

// init expands planet orbits proportionally, solves the fixed page stations, and places the Moon
// relative to the home Earth frame.
func init() {
	for body := solarEarth; body < solarSun; body++ {
		if body != solarMoon {
			solarObjects[body].center.x *= solarOrbitScale
			solarObjects[body].center.z *= solarOrbitScale
		}
	}
	solarObjects[solarSun].radius *= solarOrbitScale
	for body := solarEarth; body < solarSun; body++ {
		if body != solarMoon {
			solarStations[body] = solveSolarStation(body)
		}
	}
	placeSolarMoon()
	solarStations[solarMoon] = solveSolarStation(solarMoon)
}

// solarPageBody follows the order and fallback of the main-window router.
func solarPageBody(path string) solarBody {
	for id := solarEarth; id < solarSun; id++ {
		if solarObjects[id].path == path {
			return id
		}
	}
	return solarEarth
}

// solarDisc is the perspective projection of one object in logical window pixels.
type solarDisc struct {
	x, y, radius, depth float32
}

// solarExtent is the drawable envelope of a body in projected radii, including rings and corona.
func solarExtent(body solarBody) float32 {
	switch body {
	case solarSaturn:
		return 1.6
	case solarSun:
		return 1.5
	}
	return 1.08
}

// solarStationRadius fits the target sphere and its appendages inside the safe area.
func solarStationRadius(r mygoui.Rect, _ solarBody) float32 {
	return min(r.W*.20, r.H*.38)
}

// solarStationDisc describes the screen anchor used for arriving at every page.
func solarStationDisc(r mygoui.Rect, body solarBody) solarDisc {
	return solarDisc{
		x:      r.X + r.W*solarAnchorX,
		y:      r.Y + r.H*solarAnchorY,
		radius: solarStationRadius(r, body),
		depth:  float32(solarLens * solarObjects[body].radius),
	}
}

// onScreen returns false before any shader or texture work for an offscreen object.
func (d solarDisc) onScreen(r mygoui.Rect, body solarBody) bool {
	if d.radius <= 0 || d.depth < 0 {
		return false
	}
	extent := d.radius * solarExtent(body)
	return d.x+extent > r.X && d.x-extent < r.X+r.W &&
		d.y+extent > r.Y && d.y-extent < r.Y+r.H
}

// solarLook is a world-space camera pose. Its optical axis is independent of its motion.
type solarLook struct {
	at         vec3d
	yaw, pitch float64
}

// solarStation returns the fixed page camera.
func solarStation(body solarBody) solarLook {
	return solarStations[body]
}

// dotSolar is the scalar product of two world vectors.
func dotSolar(a, b vec3d) float64 { return a.x*b.x + a.y*b.y + a.z*b.z }

// lengthSolar is the Euclidean length of a world vector.
func lengthSolar(a vec3d) float64 { return math.Sqrt(dotSolar(a, a)) }

// axes returns the forward, right and up vectors. A positive pitch looks down.
func (cam solarLook) axes() (forward, right, up vec3d) {
	sy, cy := math.Sincos(cam.yaw)
	sp, cp := math.Sincos(cam.pitch)
	return vec3d{cp * cy, -sp, cp * sy}, vec3d{-sy, 0, cy}, vec3d{sp * cy, cp, sp * sy}
}

// solarFocal returns the horizontal and vertical focal lengths. The vertical lens follows the
// station radius, while the horizontal lens follows the width, so wide windows keep the Sun at
// the left edge instead of revealing it fully.
func solarFocal(r mygoui.Rect) (fx, fy float64) {
	return solarLens * float64(r.W) * .2, solarLens * float64(solarStationRadius(r, solarEarth))
}

// solarSunRadius is the compressed visual radius of the Sun seen from a camera distance.
func solarSunRadius(distance float64) float64 {
	return solarOrbitScale * solarSunBase * math.Pow(max(distance/solarOrbitScale, .25), solarSunGrowth)
}

// solarVisualRadius is the world radius used for projection and clearance.
func solarVisualRadius(body solarBody, camera vec3d) float64 {
	if body == solarSun {
		return solarSunRadius(lengthSolar(camera))
	}
	return solarObjects[body].radius
}

// project 用真实深度投影和排序。大角度擦过视口时，限制圆形贴图的边缘放大率，
// 避免改线时位于相机侧面的星球因深度接近零而突然铺满屏幕。
func (cam solarLook) project(r mygoui.Rect, body solarBody) solarDisc {
	forward, right, up := cam.axes()
	rel := offsetSolar(solarObjects[body].center, cam.at)
	depth := dotSolar(rel, forward)
	if depth <= solarNearPlane {
		return solarDisc{depth: -1}
	}
	sizeDepth := depth
	if body != solarSun {
		sizeDepth = max(depth, .8*lengthSolar(rel))
	}
	fx, fy := solarFocal(r)
	return solarDisc{
		x:      r.X + r.W*solarAnchorX + float32(fx*dotSolar(rel, right)/depth),
		y:      r.Y + r.H*solarAnchorY - float32(fy*dotSolar(rel, up)/depth),
		radius: float32(fy * solarVisualRadius(body, cam.at) / sizeDepth),
		depth:  float32(depth),
	}
}

// solarLight is the view-space light direction for a body. The true Sun direction is pulled toward
// the viewer so back-lit stations still read as planets rather than thin crescents.
func (cam solarLook) solarLight(body solarBody) [3]float32 {
	forward, right, up := cam.axes()
	c := solarObjects[body].center
	toSun := scaleSolar(c, -1/max(lengthSolar(c), 1e-6))
	l := vec3d{dotSolar(toSun, right), dotSolar(toSun, up), -dotSolar(toSun, forward)}
	l = addSolar(l, vec3d{y: .32, z: 1.1})
	n := max(lengthSolar(l), 1e-6)
	return [3]float32{float32(l.x / n), float32(l.y / n), float32(l.z / n)}
}

// surfaceAngle turns a body's map so the face toward the camera follows the viewing direction.
func (cam solarLook) surfaceAngle(body solarBody) float32 {
	c := solarObjects[body].center
	angle := -math.Atan2(cam.at.z-c.z, cam.at.x-c.x)
	// 固定本初经线，让到站时的大红斑和海王星风暴落在向阳面，途中沿用同一朝向。
	switch body {
	case solarJupiter:
		angle -= math.Pi
	case solarNeptune:
		angle += 1
	}
	return float32(angle)
}

// solarSunExposure is the share of the Sun's diameter shown at a station. Inner orbits see a larger
// Sun and show a smaller share of it; outer orbits see a smaller Sun and show more.
func solarSunExposure(orbit float64) float64 {
	return .24 + .18*float64(clamp01(float32((orbit/solarOrbitScale-.9)/2.5)))
}

// solarOrbitLook places a camera around a center and aims it back at that center.
func solarOrbitLook(center vec3d, distance, azimuth, tilt float64) solarLook {
	se, ce := math.Sincos(tilt)
	sa, ca := math.Sincos(azimuth)
	return solarLook{
		at:    vec3d{center.x + distance*ce*ca, center.y + distance*se, center.z + distance*ce*sa},
		yaw:   math.Remainder(azimuth+math.Pi, 2*math.Pi),
		pitch: tilt,
	}
}

// solarIntrusions counts bodies other than the target and the Sun inside the reference frame.
func solarIntrusions(look solarLook, target solarBody) int {
	count := 0
	for id := solarEarth; id < solarSun; id++ {
		if id == target || target == solarEarth && id == solarMoon {
			continue
		}
		if look.project(solarReferenceFrame, id).onScreen(solarReferenceFrame, id) {
			count++
		}
	}
	return count
}

// solveSolarStation finds the camera azimuth that puts the target on the anchor and the Sun's
// exposed share on the left edge. Of the valid solutions it prefers a clean frame, then the
// camera farther from the Sun, so the target stays in front of it.
func solveSolarStation(body solarBody) solarLook {
	obj := solarObjects[body]
	ref := solarReferenceFrame
	distance := solarLens * obj.radius
	exposure := solarSunExposure(math.Hypot(obj.center.x, obj.center.z))
	gap := func(azimuth float64) (float64, bool) {
		sun := solarOrbitLook(obj.center, distance, azimuth, solarStationTilt).project(ref, solarSun)
		if sun.depth <= 0 || sun.x >= ref.W*solarAnchorX {
			return 0, false
		}
		return float64(sun.x-ref.X) + float64(sun.radius)*(1-2*exposure), true
	}
	const steps = 720
	best, bestScore := solarOrbitLook(obj.center, distance, math.Atan2(obj.center.z, obj.center.x), solarStationTilt), math.Inf(-1)
	prev, prevOK := gap(0)
	for i := 1; i <= steps; i++ {
		lo, hi := 2*math.Pi*float64(i-1)/steps, 2*math.Pi*float64(i)/steps
		cur, ok := gap(hi)
		if ok && prevOK && (prev < 0) != (cur < 0) {
			low := prev
			for range 52 {
				mid := (lo + hi) / 2
				if g, _ := gap(mid); (g < 0) == (low < 0) {
					lo, low = mid, g
				} else {
					hi = mid
				}
			}
			look := solarOrbitLook(obj.center, distance, (lo+hi)/2, solarStationTilt)
			score := math.Hypot(look.at.x, look.at.z) - 100*float64(solarIntrusions(look, body))
			if score > bestScore {
				best, bestScore = look, score
			}
		}
		prev, prevOK = cur, ok
	}
	return best
}

// placeSolarMoon sets the Moon behind Earth's right shoulder in the home frame, at the screen
// position of the original home composition.
func placeSolarMoon() {
	look := solarStations[solarEarth]
	ref := solarReferenceFrame
	fx, fy := solarFocal(ref)
	forward, right, up := look.axes()
	sx := float64(.995-solarAnchorX) * float64(ref.W) / fx
	sy := float64(.36-solarAnchorY) * float64(ref.H) / fy
	dir := addSolar(forward, addSolar(scaleSolar(right, sx), scaleSolar(up, -sy)))
	moon := &solarObjects[solarMoon]
	moon.center = addSolar(look.at, scaleSolar(dir, solarMoonDepth))
	moon.radius = .074 * float64(min(ref.W, ref.H)) / fy * solarMoonDepth
}
