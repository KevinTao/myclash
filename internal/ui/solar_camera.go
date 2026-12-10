package ui

import (
	"math"
	"time"
)

// solarRoute records the atlas direction, arc kind and intermediate camera and aim points.
type solarRoute struct {
	from, to solarBody
	kind     byte
	via, aim vec3d
}

// solarRoutes follows the atlas numbering 01–28. A reverse flight reuses the same arc.
var solarRoutes = [...]solarRoute{
	{0, 1, 'A', vec3d{x: 1.43, z: 1.24}, vec3d{x: 1.28, z: .57}},
	{0, 2, 'B', vec3d{x: 2.06, z: -.65}, vec3d{x: .25, z: -.03}},
	{0, 3, 'B', vec3d{x: -.44, z: 1.54}, vec3d{x: -.35, z: .22}},
	{0, 4, 'B', vec3d{x: 2.57, z: -.57}, vec3d{x: 1.54, z: -.35}},
	{0, 5, 'B', vec3d{x: -.97, z: .43}, vec3d{x: -.51, z: -.38}},
	{0, 6, 'B', vec3d{x: 3.71, z: .98}, vec3d{x: 2.60, z: .61}},
	{0, 7, 'C', vec3d{x: 2.38, z: .76}, vec3d{x: 2.02, z: -.18}},
	{1, 2, 'B', vec3d{x: 1.28, z: -.51}, vec3d{x: .13, z: -.55}},
	{1, 3, 'B', vec3d{x: -1.02, z: 1.47}, vec3d{x: -.89, z: .31}},
	{1, 4, 'B', vec3d{x: 2.16, z: -.73}, vec3d{x: 1.25, z: -.54}},
	{1, 5, 'B', vec3d{x: -1.16, z: .58}, vec3d{x: -.53, z: -.16}},
	{1, 6, 'B', vec3d{x: 2.58, z: .86}, vec3d{x: 1.83, z: .03}},
	{1, 7, 'B', vec3d{x: 1.91, z: .56}, vec3d{x: 1.24, z: .06}},
	{2, 3, 'B', vec3d{x: -1.75, z: -.65}, vec3d{x: -.84, z: -.42}},
	{2, 4, 'B', vec3d{x: 1.23, z: -2.42}, vec3d{x: 1.07, z: -1.45}},
	{2, 5, 'A', vec3d{x: -1.03, z: -1.98}, vec3d{x: -.77, z: -1.34}},
	{2, 6, 'B', vec3d{x: 1.94, z: -.96}, vec3d{x: 1.42, z: -.22}},
	{2, 7, 'B', vec3d{x: 1.24, z: -.84}, vec3d{x: .84, z: -.13}},
	{3, 4, 'B', vec3d{x: -.82, z: -1.12}, vec3d{x: -.04, z: -.54}},
	{3, 5, 'B', vec3d{x: -2.43, z: -.20}, vec3d{x: -1.51, z: -.11}},
	{3, 6, 'B', vec3d{x: .89, z: 1.56}, vec3d{x: .51, z: .62}},
	{3, 7, 'B', vec3d{x: -.02, z: 1.66}, vec3d{x: -.55, z: .89}},
	{4, 5, 'B', vec3d{x: .28, z: -2.40}, vec3d{x: .52, z: -1.68}},
	{4, 6, 'A', vec3d{x: 3.20, z: -1.93}, vec3d{x: 2.37, z: -1.66}},
	{4, 7, 'B', vec3d{x: 2.81, z: -1.24}, vec3d{x: 2.34, z: -.52}},
	{5, 6, 'B', vec3d{x: .86, z: -2.70}, vec3d{x: .83, z: -1.74}},
	{5, 7, 'B', vec3d{x: .52, z: -1.34}, vec3d{x: .87, z: -.62}},
	{6, 7, 'A', vec3d{x: 3.21, z: -.69}, vec3d{x: 2.44, z: -.36}},
}

// findSolarRoute resolves a route in either direction and preserves its atlas number.
func findSolarRoute(from, to solarBody) (solarRoute, int) {
	for i, route := range solarRoutes {
		if route.from == from && route.to == to || route.from == to && route.to == from {
			return route, i + 1
		}
	}
	return solarRoute{}, 0
}

// Flight timing. Durations follow the travelled distance and the turn of the optical axis.
const (
	solarFlightMin = 470 * time.Millisecond
	solarFlightMax = 780 * time.Millisecond
	// solarMaxLift bounds the altitude added to clear a body.
	solarMaxLift = .7
)

// solarFlight contains one current cubic path and its independently aimed camera.
type solarFlight struct {
	start      time.Time
	duration   time.Duration
	from, to   solarBody
	begin, end solarLook
	p1, p2     vec3d
	// yaw and pitch are quadratic curves through the mid-route aim, in unwrapped radians.
	yaw, pitch [3]float64
	lift       float64
	homeStart  float32
	redirected bool
}

// solarCamera keeps only the latest flight and acts as the synchronous owner of its destination.
type solarCamera struct {
	ready       bool
	target      solarBody
	flight      solarFlight
	earthWeight float32
}

// addSolar sums world-space vectors.
func addSolar(a, b vec3d) vec3d { return vec3d{a.x + b.x, a.y + b.y, a.z + b.z} }

// scaleSolar multiplies a world-space vector by a scalar.
func scaleSolar(a vec3d, s float64) vec3d { return vec3d{a.x * s, a.y * s, a.z * s} }

// offsetSolar returns the vector from b to a.
func offsetSolar(a, b vec3d) vec3d { return addSolar(a, scaleSolar(b, -1)) }

// cubic evaluates the path and its derivative at the same geometric time.
func (f solarFlight) cubic(t float64) (vec3d, vec3d) {
	u := 1 - t
	at := addSolar(addSolar(scaleSolar(f.begin.at, u*u*u), scaleSolar(f.p1, 3*u*u*t)),
		addSolar(scaleSolar(f.p2, 3*u*t*t), scaleSolar(f.end.at, t*t*t)))
	v := addSolar(addSolar(scaleSolar(offsetSolar(f.p1, f.begin.at), 3*u*u),
		scaleSolar(offsetSolar(f.p2, f.p1), 6*u*t)), scaleSolar(offsetSolar(f.end.at, f.p2), 3*t*t))
	wave := math.Sin(math.Pi * t)
	at.y += f.lift * wave * wave
	v.y += 2 * math.Pi * f.lift * wave * math.Cos(math.Pi*t)
	return at, v
}

// solarClearance is the radius a passing camera keeps from a body. Endpoints only need to avoid
// their own surface, other bodies keep enough room not to fill the frame as they pass.
func solarClearance(body solarBody, at vec3d, from, to solarBody) float64 {
	radius := solarVisualRadius(body, at)
	switch {
	case body == solarSun:
		return radius * 1.3
	case body == from || body == to:
		radius *= 1.25
	default:
		radius *= 1.9
	}
	if body == solarSaturn {
		radius *= 1.35
	}
	return radius
}

// clearanceLift adds altitude only when the path enters a body's clearance.
func (f solarFlight) clearanceLift() float64 {
	var rise float64
	for i := 1; i < 96; i++ {
		t := float64(i) / 96
		at, _ := f.cubic(t)
		wave := math.Sin(math.Pi * t)
		for id := range solarObjects {
			body := solarBody(id)
			c, center := solarClearance(body, at, f.from, f.to), solarObjects[id].center
			d := math.Hypot(at.x-center.x, at.z-center.z)
			if need := math.Sqrt(max(0, c*c-d*d)) - (at.y - center.y); d < c && need > 0 {
				rise = max(rise, need/(wave*wave))
			}
		}
	}
	return min(rise, solarMaxLift)
}

// solarEase front-loads the motion so a click responds at once and the arrival settles slowly.
func solarEase(t float64) (eased, rate float64) {
	const k = 1.3
	s := 1 - math.Pow(1-t, k)
	ds := k * math.Pow(1-t, k-1)
	return s * s * (3 - 2*s), 6 * s * (1 - s) * ds
}

// solarQuadratic evaluates a quadratic curve that passes through its middle key at t = 0.5.
func solarQuadratic(keys [3]float64, t float64) float64 {
	u := 1 - t
	return u*u*keys[0] + 2*u*t*keys[1] + t*t*keys[2]
}

// solarAngleKeys unwraps begin, middle and end angles and returns the curve controls.
func solarAngleKeys(begin, middle, end float64) [3]float64 {
	middle = begin + shortestAngleDelta(begin, middle)
	end = middle + shortestAngleDelta(middle, end)
	return [3]float64{begin, 2*middle - (begin+end)/2, end}
}

// pushControlAround deflects a Bézier control point horizontally around a planet so the
// departure or arrival leg curves around the body instead of cutting through it.
func pushControlAround(anchor, ctrl, via, center vec3d, clearance float64) vec3d {
	for range 3 {
		ax, az := anchor.x-center.x, anchor.z-center.z
		dx, dz := ctrl.x-anchor.x, ctrl.z-anchor.z
		len2 := dx*dx + dz*dz
		if len2 < 1e-9 {
			return ctrl
		}
		s := min(1, max(0, -(ax*dx+az*dz)/len2))
		cx, cz := ax+s*dx, az+s*dz
		dist := math.Hypot(cx, cz)
		if dist >= clearance {
			return ctrl
		}
		nx, nz := cx, cz
		if dist < 1e-6 {
			nx, nz = -dz, dx
			if nx*(via.x-center.x)+nz*(via.z-center.z) < 0 {
				nx, nz = -nx, -nz
			}
		}
		nLen := math.Hypot(nx, nz)
		need := (clearance - dist) * 1.5
		ctrl.x += nx / nLen * need
		ctrl.z += nz / nLen * need
	}
	return ctrl
}

// clearEndpoints symmetrically keeps both ends of a non-redirected arc clear of their own planets
// in the XZ plane so routes curve smoothly around departure/arrival bodies without artificial lift.
func (f *solarFlight) clearEndpoints(via vec3d) {
	cFrom := solarClearance(f.from, f.begin.at, f.from, f.to) * 1.25
	cTo := solarClearance(f.to, f.end.at, f.from, f.to) * 1.25
	f.p1 = pushControlAround(f.begin.at, f.p1, via, solarObjects[f.from].center, cFrom)
	f.p2 = pushControlAround(f.end.at, f.p2, via, solarObjects[f.to].center, cTo)

	// Refine against the actual cubic curve symmetrically so forward and backward paths match.
	nudge := func(lo, hi int, center vec3d, clearance float64) vec3d {
		var worstDist float64 = clearance
		var worstAt vec3d
		var worstW float64
		for i := lo; i <= hi; i++ {
			t := float64(i) / 96
			at, _ := f.cubic(t)
			d := math.Hypot(at.x-center.x, at.z-center.z)
			if d < worstDist {
				worstDist, worstAt = d, at
				u := 1 - t
				if lo < 48 {
					worstW = 3 * u * u * t
				} else {
					worstW = 3 * u * t * t
				}
			}
		}
		if worstDist >= clearance || worstW < 1e-4 {
			return vec3d{}
		}
		nx, nz := worstAt.x-center.x, worstAt.z-center.z
		if worstDist < 1e-6 {
			nx, nz = via.x-center.x, via.z-center.z
		}
		nLen := max(math.Hypot(nx, nz), 1e-6)
		need := (clearance - worstDist) / worstW * 1.15
		return vec3d{x: nx / nLen * need, z: nz / nLen * need}
	}
	for range 4 {
		d1 := nudge(2, 36, solarObjects[f.from].center, cFrom)
		d2 := nudge(60, 94, solarObjects[f.to].center, cTo)
		if d1 == (vec3d{}) && d2 == (vec3d{}) {
			break
		}
		f.p1 = addSolar(f.p1, d1)
		f.p2 = addSolar(f.p2, d2)
	}
}

// beginSolarFlight anchors the new path at the live pose and preserves an in-flight tangent.
func beginSolarFlight(now time.Time, from, to solarBody, origin solarLook, speed vec3d, redirected bool) solarFlight {
	route, _ := findSolarRoute(from, to)
	end := solarStation(to)
	middle := scaleSolar(addSolar(origin.at, end.at), .5)
	via, aim := route.via, route.aim
	if from == to || route.kind == 0 {
		via, aim = middle, solarObjects[to].center
	}
	if redirected {
		// A redirect starts away from the atlas station, so only half of the atlas bend is kept.
		via = addSolar(middle, scaleSolar(offsetSolar(via, middle), .5))
	}
	// Keep the cruise altitude of both stations rather than diving to the orbital plane.
	via.y = middle.y
	shift := scaleSolar(offsetSolar(via, middle), 4.0/3)
	delta := offsetSolar(end.at, origin.at)
	f := solarFlight{start: now, from: from, to: to, begin: origin, end: end, redirected: redirected,
		p1: addSolar(addSolar(origin.at, scaleSolar(delta, 1.0/3)), shift),
		p2: addSolar(addSolar(origin.at, scaleSolar(delta, 2.0/3)), shift)}
	if !redirected {
		f.clearEndpoints(via)
	}
	f.aimAt(aim)
	f.duration = f.timing()
	if redirected {
		// Keep the inherited tangent for the chosen time and steer the second control toward the waypoint.
		f.p1 = addSolar(origin.at, scaleSolar(speed, f.duration.Seconds()/3))
		f.p2 = scaleSolar(offsetSolar(scaleSolar(via, 8),
			addSolar(addSolar(origin.at, scaleSolar(f.p1, 3)), end.at)), 1.0/3)
		f.aimAt(aim)
	}
	return f
}

// aimAt lifts the path where needed and sets the optical axis keys for its middle.
func (f *solarFlight) aimAt(aim vec3d) {
	f.lift = 0
	f.lift = f.clearanceLift()
	top, _ := f.cubic(.5)
	look := offsetSolar(aim, top)
	midYaw := math.Atan2(look.z, look.x)
	midPitch := math.Atan2(-look.y, math.Hypot(look.x, look.z))
	f.yaw = solarAngleKeys(f.begin.yaw, midYaw, f.end.yaw)
	f.pitch = [3]float64{f.begin.pitch, 2*midPitch - (f.begin.pitch+f.end.pitch)/2, f.end.pitch}
}

// timing derives a duration from path length and the total turn of the optical axis.
func (f solarFlight) timing() time.Duration {
	var length float64
	prev, _ := f.cubic(0)
	for i := 1; i <= 32; i++ {
		at, _ := f.cubic(float64(i) / 32)
		length += lengthSolar(offsetSolar(at, prev))
		prev = at
	}
	turn := math.Abs(f.yaw[1]-f.yaw[0]) + math.Abs(f.yaw[2]-f.yaw[1])
	d := 360*time.Millisecond + time.Duration((150*math.Sqrt(length)+45*turn)*float64(time.Millisecond))
	return min(solarFlightMax, max(solarFlightMin, d))
}

// sample reports a pose, its world velocity, and the fraction of the selected route.
func (f solarFlight) sample(now time.Time) (solarLook, vec3d, float32) {
	t := min(1, max(0, now.Sub(f.start).Seconds()/f.duration.Seconds()))
	eased, rate := solarEase(t)
	if f.redirected {
		eased, rate = t+t*t-t*t*t, 1+2*t-3*t*t
	}
	at, v := f.cubic(eased)
	look := solarLook{at: at, yaw: solarQuadratic(f.yaw, eased), pitch: solarQuadratic(f.pitch, eased)}
	return look, scaleSolar(v, rate/f.duration.Seconds()), float32(eased)
}

// horizonWeight composes the original horizon at either end without replaying a full-Earth stop.
func (f solarFlight) horizonWeight(progress float32) float32 {
	if f.to == solarEarth {
		return lerp32(f.homeStart, 1, earthPageEase(clamp01((progress-.72)/.28)))
	}
	return lerp32(f.homeStart, 0, earthPageEase(clamp01(progress/.28)))
}

// advance samples the live camera before switching its target. A reopened window starts at its actual route.
func (c *solarCamera) advance(now time.Time, target solarBody, instant bool) (solarLook, solarBody, float32) {
	if !c.ready || instant {
		*c = solarCamera{ready: true, target: target}
		if target == solarEarth {
			c.earthWeight = 1
		}
		return solarStation(target), target, 1
	}
	pose, from, progress := solarStation(c.target), c.target, float32(1)
	var speed vec3d
	if !c.flight.start.IsZero() {
		pose, speed, progress = c.flight.sample(now)
		c.earthWeight = c.flight.horizonWeight(progress)
		from = c.flight.from
		if progress == 1 {
			c.flight = solarFlight{}
			pose, from = solarStation(c.target), c.target
		} else if target != c.target && progress >= .5 {
			from = c.target
		}
	}
	if target != c.target {
		// Keep the visible origin on a redirect, including a redirect back to that page.
		c.flight = beginSolarFlight(now, from, target, pose, speed, progress < 1)
		c.flight.homeStart = c.earthWeight
		c.target = target
		progress = 0
	}
	return pose, from, progress
}
