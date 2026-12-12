package ui

import (
	"math"
	"testing"
	"time"

	mygoui "github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/shader"
)

func TestSolarSceneRouteAtlas(t *testing.T) {
	if len(solarRoutes) != 28 {
		t.Fatalf("路线数为 %d，预期 28", len(solarRoutes))
	}
	for _, route := range Routes {
		if body := solarPageBody(route.Path); solarObjects[body].path != route.Path {
			t.Fatalf("路由 %q 没有天体机位", route.Path)
		}
	}
	start := time.Unix(100, 0)
	number := 0
	for from := solarEarth; from < solarSun; from++ {
		for to := from + 1; to < solarSun; to++ {
			number++
			route, id := findSolarRoute(from, to)
			wantKind := byte('B')
			switch number {
			case 1, 16, 24, 28:
				wantKind = 'A'
			case 7:
				wantKind = 'C'
			}
			if id != number || route.kind != wantKind {
				t.Fatalf("路线 %d 的编号或类型出错：%d %c", number, id, route.kind)
			}
			forward := beginSolarFlight(start, from, to, solarStation(from), vec3d{}, false)
			backward := beginSolarFlight(start, to, from, solarStation(to), vec3d{}, false)
			for i := 0; i <= 96; i++ {
				p := float64(i) / 96
				a, _ := forward.cubic(p)
				b, _ := backward.cubic(1 - p)
				if delta := offsetSolar(a, b); math.Abs(delta.x)+math.Abs(delta.y)+math.Abs(delta.z) > 1e-5 {
					t.Fatalf("路线 %d 在 %.2f 处的去回路径不一致", id, p)
				}
				for body, obj := range solarObjects {
					d := offsetSolar(a, obj.center)
					if d.x*d.x+d.y*d.y+d.z*d.z < obj.radius*obj.radius {
						t.Fatalf("路线 %d 在 %.2f 穿过天体 %d", id, p, body)
					}
				}
			}
		}
	}
}

// TestSolarFlightFramingAndPacing 按播放时间检查 56 个方向，避免几何路径合格但画面回摆或空场。
func TestSolarFlightFramingAndPacing(t *testing.T) {
	start := time.Unix(100, 0)
	for _, route := range solarRoutes {
		for _, from := range []solarBody{route.from, route.to} {
			to := route.to
			if from == to {
				to = route.from
			}
			f := beginSolarFlight(start, from, to, solarStation(from), vec3d{}, false)
			if f.duration < 360*time.Millisecond || f.duration > 620*time.Millisecond ||
				route.kind != 'B' && f.duration > 410*time.Millisecond {
				t.Fatalf("%d → %d 时长超出预算：%v", from, to, f.duration)
			}
			var turn float64
			prev := f.begin
			for i := 0; i <= 120; i++ {
				pose, _, _ := f.sample(start.Add(f.duration * time.Duration(i) / 120))
				turn += math.Abs(shortestAngleDelta(prev.yaw, pose.yaw))
				for _, r := range []mygoui.Rect{{W: 900, H: 600}, {W: 1920, H: 600}} {
					a, b := pose.project(r, from), pose.project(r, to)
					if !a.onScreen(r, from) && !b.onScreen(r, to) {
						t.Fatalf("%d → %d 第 %d 帧两端均未入镜：%+v", from, to, i, r)
					}
					limit := 1.15 * solarStationRadius(r, to)
					if a.onScreen(r, from) && a.radius > limit || b.onScreen(r, to) && b.radius > limit {
						t.Fatalf("%d → %d 第 %d 帧贴近球面：%+v %+v", from, to, i, a, b)
					}
				}
				prev = pose
			}
			if prev != f.end || math.Abs(turn-math.Abs(shortestAngleDelta(f.begin.yaw, f.end.yaw))) > 1e-6 {
				t.Fatalf("%d → %d 未沿最短转角落位：累计 %.2f 弧度，终点 %+v", from, to, turn, prev)
			}
		}
	}
}

func TestSolarSceneRedirectKeepsPositionAndVelocity(t *testing.T) {
	start := time.Unix(100, 0)
	var c solarCamera
	c.advance(start, solarEarth, false)
	c.advance(start, solarSaturn, false)
	cut := start.Add(225 * time.Millisecond)
	before, speed, _ := c.flight.sample(cut)
	after, _, progress := c.advance(cut, solarMars, false)
	_, newVelocity, _ := c.flight.sample(cut)
	if progress != 0 || before != after || lengthSolar(offsetSolar(speed, newVelocity)) > 1e-6 {
		t.Fatalf("改线没有承接当前位置和速度：%+v → %+v，%+v → %+v", before, after, speed, newVelocity)
	}
	got, _, progress := c.advance(cut.Add(time.Second), solarMars, false)
	if progress != 1 || got != solarStation(solarMars) {
		t.Fatalf("连续切换未落到最后目标：%+v %.2f", got, progress)
	}
}

// TestSolarRapidRedirects 用相邻采样的实际转速验证连续两次改线，含上一次惯性尚未消失的情况。
func TestSolarRapidRedirects(t *testing.T) {
	now := time.Unix(100, 0)
	var c solarCamera
	c.advance(now, solarMercury, false)
	c.advance(now, solarNeptune, false)
	now = now.Add(c.flight.duration * 3 / 10)
	for _, to := range []solarBody{solarMars, solarSaturn} {
		const dt = time.Microsecond
		left, _, _ := c.flight.sample(now.Add(-dt))
		at, _, _ := c.advance(now, to, false)
		right, _, _ := c.flight.sample(now.Add(dt))
		yawDiff := shortestAngleDelta(left.yaw, at.yaw) - shortestAngleDelta(at.yaw, right.yaw)
		pitchDiff := at.pitch - left.pitch - (right.pitch - at.pitch)
		if math.Hypot(yawDiff, pitchDiff)/dt.Seconds() > .002 {
			t.Fatalf("改线到 %d 时角速度不连续：%+v → %+v → %+v", to, left, at, right)
		}
		for i := 0; i <= 100; i++ {
			pose, _, _ := c.flight.sample(now.Add(c.flight.duration * time.Duration(i) / 100))
			for _, obj := range solarObjects {
				if lengthSolar(offsetSolar(pose.at, obj.center)) < obj.radius {
					t.Fatalf("改线到 %d 时在 %d%% 穿过 %s", to, i, obj.name)
				}
			}
		}
		now = now.Add(35 * time.Millisecond)
	}
	pose, _, progress := c.advance(now, solarMoon, true)
	if progress != 1 || pose != solarStation(solarMoon) || !c.flight.start.IsZero() {
		t.Fatal("中途开启减少动态效果后应立即停在最后选中的机位")
	}
}

func TestSolarSceneStationFitsShortWindow(t *testing.T) {
	for _, w := range []mygoui.Rect{{W: 900, H: 600}, {W: 1180, H: 600}, {W: 1920, H: 600}} {
		for body := solarEarth; body < solarSun; body++ {
			projected := solarStation(body).project(w, body)
			still := solarStationDisc(w, body)
			if math.Hypot(float64(projected.x-still.x), float64(projected.y-still.y)) > .01 ||
				math.Abs(float64(projected.radius-still.radius)) > .01 {
				t.Fatalf("%s 到站投影和定格构图不一致：%+v → %+v", solarObjects[body].name, projected, still)
			}
		}
		d := solarStationDisc(w, solarSaturn)
		if d.x+d.radius*1.58 >= w.W || d.y-d.radius < 0 || d.y+d.radius > w.H {
			t.Fatalf("土星环或行星超出窗口 %+v：%+v", w, d)
		}
		sun := solarStation(solarEarth).project(w, solarSun)
		exposed := ((sun.x + sun.radius) - w.X) / (2 * sun.radius)
		if exposed < .15 || exposed > .60 {
			t.Fatalf("太阳在窗口 %+v 的横向露出量越界：%.3f (%+v)", w, exposed, sun)
		}
	}
}

func TestSolarSunScalesWithOrbit(t *testing.T) {
	r := mygoui.Rect{W: 900, H: 600}
	byOrbit := []solarBody{solarMercury, solarVenus, solarEarth, solarMars, solarJupiter, solarSaturn, solarNeptune}
	prevRadius := float32(math.MaxFloat32)
	prevExposed := float32(0)
	for _, body := range byOrbit {
		sun := solarStation(body).project(r, solarSun)
		if !sun.onScreen(r, solarSun) {
			t.Fatalf("%s 机位下太阳未入镜：%+v", solarObjects[body].name, sun)
		}
		exposed := ((sun.x + sun.radius) - r.X) / (2 * sun.radius)
		if exposed < .20 || exposed > .48 {
			t.Fatalf("%s 机位下太阳露出比例越界：%.3f", solarObjects[body].name, exposed)
		}
		if sun.radius >= prevRadius {
			t.Fatalf("%s 的太阳视半径 %.1f 不应大于内侧轨道的 %.1f", solarObjects[body].name, sun.radius, prevRadius)
		}
		if exposed <= prevExposed {
			t.Fatalf("%s 的太阳露出比例 %.3f 应大于内侧轨道的 %.3f", solarObjects[body].name, exposed, prevExposed)
		}
		prevRadius, prevExposed = sun.radius, exposed
	}
}

func TestSolarEarthMoonTransitionAndDepthOrder(t *testing.T) {
	r := mygoui.Rect{W: 900, H: 600}
	now := time.Unix(100, 0)
	flight := beginSolarFlight(now, solarEarth, solarMoon, solarStation(solarEarth), vec3d{}, false)
	prevMoonX := float32(math.MaxFloat32)
	prevMoonR := float32(0)
	for i := 0; i <= 10; i++ {
		tm := now.Add(time.Duration(float64(flight.duration) * float64(i) / 10))
		pose, _, prog := flight.sample(tm)
		moon := pose.project(r, solarMoon)
		if !moon.onScreen(r, solarMoon) {
			t.Fatalf("地月切页在 %.0f%% 时月球脱离视口：%+v", prog*100, moon)
		}
		if moon.x > prevMoonX+1 || moon.radius < prevMoonR-1 {
			t.Fatalf("地月切页在 %.0f%% 时月球轨迹不单调：x=%.1f(prev %.1f) r=%.1f(prev %.1f)",
				prog*100, moon.x, prevMoonX, moon.radius, prevMoonR)
		}
		prevMoonX, prevMoonR = moon.x, moon.radius

		items, n := solarSceneItems(r, pose, solarEarth, solarMoon, prog == 1)
		for j := 1; j < n; j++ {
			if items[j-1].disc.depth < items[j].disc.depth {
				t.Fatalf("深度排序错误：%+v 在 %+v 之前", items[j-1], items[j])
			}
		}
	}
	// Verify depth order dynamically flips on route 08: Venus behind Sun early, in front later.
	r08 := beginSolarFlight(now, solarMercury, solarVenus, solarStation(solarMercury), vec3d{}, false)
	var sawVenusBehindSun, sawVenusInFrontOfSun bool
	for i := 1; i < 20; i++ {
		pose, _, _ := r08.sample(now.Add(time.Duration(float64(r08.duration) * float64(i) / 20)))
		items, n := solarSceneItems(r, pose, solarMercury, solarVenus, false)
		sunIdx, venusIdx := -1, -1
		for k := range n {
			if items[k].body == solarSun {
				sunIdx = k
			}
			if items[k].body == solarVenus {
				venusIdx = k
			}
		}
		if sunIdx >= 0 && venusIdx >= 0 {
			if venusIdx < sunIdx && items[venusIdx].disc.depth > items[sunIdx].disc.depth {
				sawVenusBehindSun = true
			}
			if sunIdx < venusIdx && items[sunIdx].disc.depth > items[venusIdx].disc.depth {
				sawVenusInFrontOfSun = true
			}
		}
	}
	if !sawVenusBehindSun || !sawVenusInFrontOfSun {
		t.Fatalf("水星→金星运镜应同时出现金星在太阳后方与前方的深度切换：behind=%v front=%v",
			sawVenusBehindSun, sawVenusInFrontOfSun)
	}
}

func TestSolarShadersCompile(t *testing.T) {
	for _, item := range []struct{ name, src string }{{"sky", solarSkyShader}, {"disc", solarDiscShader}} {
		if _, err := shader.Compile(item.src); err != nil {
			t.Errorf("%s: %v", item.name, err)
		}
	}
}

func TestSolarHorizonRouteEndpoints(t *testing.T) {
	now := time.Unix(100, 0)
	for target := solarMercury; target < solarSun; target++ {
		var c solarCamera
		c.advance(now, solarEarth, false)
		c.advance(now, target, false)
		if c.flight.horizonWeight(0) != 1 || c.flight.horizonWeight(1) != 0 {
			t.Fatalf("从地平线出发 %v 时权重未由 1 降至 0", target)
		}
		now = now.Add(time.Second)
		c.advance(now, target, false)
		c.advance(now, solarEarth, false)
		if c.flight.horizonWeight(0) != 0 || c.flight.horizonWeight(1) != 1 {
			t.Fatalf("返回地平线 %v 时权重未由 0 升至 1", target)
		}
	}
}
