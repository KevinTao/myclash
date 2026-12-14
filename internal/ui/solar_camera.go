package ui

import (
	"math"
	"time"
)

// solarRoute 的两个控制柄分别相对出发、抵达机位，单位与场景一致。
// yawBias 是二次曲线控制角相对最短转角中线的偏移（弧度）。
type solarRoute struct {
	from, to       solarBody
	kind           byte
	depart, arrive vec3d
	yawBias        float64
}

// solarRoutes 沿用图册 01–28 的编号。分别调整两端切线，控制近景的入画速度和放大倍率。
// 往返时交换控制柄，镜头沿同一条弧线反向运动。
var solarRoutes = [...]solarRoute{
	{solarEarth, solarMercury, 'A', vec3d{x: -0.28, z: 0.22}, vec3d{x: 0.29, z: 0.51}, 0.06},
	{solarEarth, solarVenus, 'B', vec3d{x: 2.55, z: 0.19}, vec3d{x: 1.01, z: 0.65}, 0.88},
	{solarEarth, solarJupiter, 'B', vec3d{x: -0.84, z: 1.59}, vec3d{x: -2.43, z: 2.42}, 0.36},
	{solarEarth, solarSaturn, 'B', vec3d{x: 1.92, z: 0.75}, vec3d{x: 1.38, z: -0.35}, -0.44},
	{solarEarth, solarMars, 'B', vec3d{x: 3.79, z: 0.69}, vec3d{x: 2.27, z: -2.21}, 0.23},
	{solarEarth, solarNeptune, 'B', vec3d{x: 1.38, z: 0.85}, vec3d{x: 0.87, z: 1.26}, -0.05},
	{solarEarth, solarMoon, 'C', vec3d{x: 0.70, z: -0.15}, vec3d{x: 0.36, z: 0.73}, -0.22},
	{solarMercury, solarVenus, 'B', vec3d{x: 1.37, z: 0.07}, vec3d{x: 1.01, z: 0.25}, 0.88},
	{solarMercury, solarJupiter, 'B', vec3d{x: -0.29, z: 1.66}, vec3d{x: -2.21, z: 2.32}, 0.44},
	{solarMercury, solarSaturn, 'B', vec3d{x: 1.81, z: 1.36}, vec3d{x: 0.05, z: 0.40}, 0.56},
	{solarMercury, solarMars, 'B', vec3d{x: 1.71, z: 0.19}, vec3d{x: 1.86, z: -0.89}, 0.46},
	{solarMercury, solarNeptune, 'B', vec3d{x: 0.64, z: 0.98}, vec3d{x: 1.14, z: 1.79}, -0.44},
	{solarMercury, solarMoon, 'B', vec3d{x: 0.53, z: 0.60}, vec3d{x: 0.30, z: 0.75}, -0.25},
	{solarVenus, solarJupiter, 'B', vec3d{x: -0.83, z: -2.01}, vec3d{x: -0.44, z: -0.96}, 0.50},
	{solarVenus, solarSaturn, 'B', vec3d{x: 0.77, z: -0.82}, vec3d{x: 1.05, z: -2.08}, 0.06},
	{solarVenus, solarMars, 'A', vec3d{x: -0.32, z: -1.46}, vec3d{x: 0.36, z: -0.74}, -0.50},
	{solarVenus, solarNeptune, 'B', vec3d{x: 0.50, z: -1.38}, vec3d{x: 1.98, z: -1.80}, -0.15},
	{solarVenus, solarMoon, 'B', vec3d{x: 0.84, z: 0.01}, vec3d{x: 1.78, z: -0.33}, 0.39},
	{solarJupiter, solarSaturn, 'B', vec3d{x: -1.35, z: -3.22}, vec3d{x: 2.00, z: -3.40}, 0.25},
	{solarJupiter, solarMars, 'B', vec3d{x: -0.18, z: -0.25}, vec3d{x: -1.65, z: -1.16}, -0.44},
	{solarJupiter, solarNeptune, 'B', vec3d{x: -1.32, z: -4.52}, vec3d{x: 3.13, z: -2.55}, 0.44},
	{solarJupiter, solarMoon, 'B', vec3d{x: -2.82, z: 2.88}, vec3d{x: 0.38, z: 3.19}, 0.34},
	{solarSaturn, solarMars, 'B', vec3d{x: 1.43, z: -2.64}, vec3d{x: 0.42, z: -0.64}, -0.12},
	{solarSaturn, solarNeptune, 'A', vec3d{x: 0.64, z: -0.59}, vec3d{x: 0.72, z: -0.67}, -0.08},
	{solarSaturn, solarMoon, 'B', vec3d{x: -0.36, z: 0.49}, vec3d{x: 1.32, z: -0.30}, 0.34},
	{solarMars, solarNeptune, 'B', vec3d{x: 0.43, z: -1.42}, vec3d{x: 2.50, z: -2.06}, 0.08},
	{solarMars, solarMoon, 'B', vec3d{x: 1.26, z: -1.12}, vec3d{x: 2.28, z: -0.45}, 0.11},
	{solarNeptune, solarMoon, 'A', vec3d{x: 1.64, z: 0.55}, vec3d{x: 1.61, z: 1.26}, -0.20},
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
	solarFlightMin = 360 * time.Millisecond
	solarFlightMax = 620 * time.Millisecond
	// 改线只在短时间内保留惯性，避免把上一段的高速带到新路线中段。
	solarCarryTime = 100 * time.Millisecond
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
	// carry 保存改线瞬间的线速度和角速度，单位分别为场景单位/秒和弧度/秒。
	carry solarLook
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
	height, slope := solarLiftProfile(t)
	at.y += f.lift * height
	v.y += f.lift * slope
	return at, v
}

// solarLiftProfile 在改线初段就让出净空。实际起停速度由时间曲线控制。
func solarLiftProfile(t float64) (height, slope float64) {
	x := 1 - 2*t
	return 1 - x*x*x*x, 8 * x * x * x
}

// solarClearance 为入镜的端点留出更大的净空，避免贴近球面或掠过土星环。
func solarClearance(body solarBody, at vec3d, from, to solarBody) float64 {
	radius := solarVisualRadius(body, at)
	switch {
	case body == solarSun:
		return max(solarObjects[body].radius, radius*1.3)
	case body == from || body == to:
		radius *= 2.1
	default:
		radius *= 1.9
	}
	if body == solarSaturn {
		radius *= 1.18
	}
	return radius
}

// clearanceLift adds altitude only when the path enters a body's clearance.
func (f solarFlight) clearanceLift() float64 {
	var rise float64
	for i := 1; i < 96; i++ {
		t := float64(i) / 96
		at, _ := f.cubic(t)
		height, _ := solarLiftProfile(t)
		for id := range solarObjects {
			body := solarBody(id)
			c, center := solarClearance(body, at, f.from, f.to), solarObjects[id].center
			d := math.Hypot(at.x-center.x, at.z-center.z)
			if need := math.Sqrt(max(0, c*c-d*d)) - (at.y - center.y); d < c && need > 0 {
				rise = max(rise, need/height)
			}
		}
	}
	return min(rise, solarMaxLift)
}

// solarRedirectHandle 以当前绕日角度生成改线切线，并在靠近机位时缩短控制柄。
// 圆弧的三次贝塞尔控制柄长度为 4r/3 · tan(θ/4)，两站半径之差沿径向补齐。
func solarRedirectHandle(at, other vec3d, sweep float64) vec3d {
	r := math.Hypot(at.x, at.z)
	radial := (math.Hypot(other.x, other.z) - r) / (3 * max(r, solarNearPlane))
	tangent := 4.0 / 3 * math.Tan(sweep/4)
	return vec3d{x: at.x*radial - at.z*tangent, z: at.z*radial + at.x*tangent}
}

// handles 按飞行方向取控制柄。改线时相机已离开原机位，改用实时位置规划短弧。
func (r solarRoute) handles(
	from solarBody, a, b vec3d, turn float64, redirected bool,
) (vec3d, vec3d) {
	if redirected {
		sweep := turn + shortestAngleDelta(math.Atan2(a.z, a.x)+turn, math.Atan2(b.z, b.x))
		return solarRedirectHandle(a, b, sweep), solarRedirectHandle(b, a, -sweep)
	}
	scale := solarOrbitScale
	if r.kind == 'C' {
		// 地月局部弧相对地球机位定位，不随太阳系轨道倍增。
		scale = 1
	}
	if from == r.to {
		return scaleSolar(r.arrive, scale), scaleSolar(r.depart, scale)
	}
	return scaleSolar(r.depart, scale), scaleSolar(r.arrive, scale)
}

// beginSolarFlight 先确定实际路径和净空，再按路程和最短转角分配时间。
func beginSolarFlight(
	now time.Time, from, to solarBody, origin solarLook, speed vec3d, redirected bool,
) solarFlight {
	route, _ := findSolarRoute(from, to)
	end := solarStation(to)
	turn := shortestAngleDelta(origin.yaw, end.yaw)
	d1, d2 := route.handles(from, origin.at, end.at, turn, redirected)
	d1.y = (end.at.y - origin.at.y) / 3
	d2.y = -d1.y
	f := solarFlight{start: now, from: from, to: to, begin: origin, end: end,
		p1: addSolar(origin.at, d1), p2: addSolar(end.at, d2)}
	f.lift = f.clearanceLift()
	// 控制角留在首尾朝向之间，避免先转过头再回摆。改线不再追逐原路线的取景。
	bias := route.yawBias
	if redirected {
		bias = 0
		f.carry.at = speed
	}
	limit := math.Abs(turn) * .4
	midYaw := origin.yaw + turn/2 + min(limit, max(-limit, bias))
	f.yaw = [3]float64{origin.yaw, midYaw, origin.yaw + turn}
	// 巡航时稍微抬起视线，最终回到俯视机位。短距离折返无需再次抬头。
	travel := min(1, lengthSolar(offsetSolar(end.at, origin.at))/solarOrbitScale)
	pitch := (origin.pitch+end.pitch)/2 - .16*travel + min(.32, f.lift)
	f.pitch = [3]float64{origin.pitch, pitch, end.pitch}
	f.duration = f.timing()
	return f
}

// timing 让短弧接近前景切换的 394 ms，跨区路线按距离平方根和转角增加时间。
func (f solarFlight) timing() time.Duration {
	var length float64
	prev := f.begin.at
	for i := 1; i <= 32; i++ {
		at, _ := f.cubic(float64(i) / 32)
		length += lengthSolar(offsetSolar(at, prev))
		prev = at
	}
	scale := solarOrbitScale
	if f.from == solarEarth && f.to == solarMoon || f.from == solarMoon && f.to == solarEarth {
		scale = 1
	}
	turn := math.Abs(f.yaw[2] - f.yaw[0])
	ms := 240 + 82*math.Sqrt(length/scale) + 45*turn
	maxDur := solarFlightMax
	if route, _ := findSolarRoute(f.from, f.to); route.kind != 0 && route.kind != 'B' {
		maxDur = 410 * time.Millisecond
	}
	return min(maxDur, max(solarFlightMin, time.Duration(ms*float64(time.Millisecond))))
}

// solarPhase 保存平滑进度、惯性位移的时间系数，以及二者对秒的导数。
type solarPhase struct {
	progress, rate   float64
	carry, carryRate float64
}

// phase 两端平滑起停。改线叠加的 t(1-t/T)³ 在起点接续速度，在 T 时位移和速度归零。
func (f solarFlight) phase(now time.Time) solarPhase {
	elapsed := max(0, now.Sub(f.start).Seconds())
	t := min(1, elapsed/f.duration.Seconds())
	u := min(1, elapsed/solarCarryTime.Seconds())
	return solarPhase{
		progress: t * t * (3 - 2*t), rate: 6 * t * (1 - t) / f.duration.Seconds(),
		carry: elapsed * (1 - u) * (1 - u) * (1 - u), carryRate: (1 - 4*u) * (1 - u) * (1 - u),
	}
}

// angle 在连续展开的弧度上插值，避免越过 ±π 时突然翻转。
func (s solarPhase) angle(keys [3]float64, speed float64) float64 {
	t, u := s.progress, 1-s.progress
	return u*u*keys[0] + 2*u*t*keys[1] + t*t*keys[2] + speed*s.carry
}

// angularRate 仅在改线时求光轴曲线的导数，包含上次改线尚未消失的惯性。
func (s solarPhase) angularRate(keys [3]float64, speed float64) float64 {
	t, u := s.progress, 1-s.progress
	return 2*(u*(keys[1]-keys[0])+t*(keys[2]-keys[1]))*s.rate + speed*s.carryRate
}

// sample 返回实时机位、世界速度和进度。到站复用静态机位，消除角度绕回造成的尾帧差异。
func (f solarFlight) sample(now time.Time) (solarLook, vec3d, float32) {
	s := f.phase(now)
	if s.progress >= 1 {
		return f.end, vec3d{}, 1
	}
	at, v := f.cubic(s.progress)
	look := solarLook{
		at:  addSolar(at, scaleSolar(f.carry.at, s.carry)),
		yaw: s.angle(f.yaw, f.carry.yaw), pitch: s.angle(f.pitch, f.carry.pitch),
	}
	speed := addSolar(scaleSolar(v, s.rate), scaleSolar(f.carry.at, s.carryRate))
	return look, speed, float32(s.progress)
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
		next := beginSolarFlight(now, from, target, pose, speed, progress < 1)
		if progress < 1 {
			f := c.flight
			phase := f.phase(now)
			next.carry.yaw = phase.angularRate(f.yaw, f.carry.yaw)
			next.carry.pitch = phase.angularRate(f.pitch, f.carry.pitch)
		}
		next.homeStart = c.earthWeight
		c.flight = next
		c.target = target
		progress = 0
	}
	return pose, from, progress
}
