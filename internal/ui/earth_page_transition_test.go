package ui

import (
	"testing"
	"time"

	mygoui "github.com/egoist/mygo/ui"
)

func TestPageEarthCamera_KeepsModuleFramingAndReversesWithoutJump(t *testing.T) {
	path := "/proxies"
	var progress float32
	var tween earthTween
	instant := false
	tt := mygoui.NewTester(func(c *mygoui.Context) {
		target := float32(1)
		if path == "/" {
			target = 0
		}
		var moving bool
		progress, moving = tween.advance(c.Now(), target, earthPageCameraDuration, earthPageEase, instant)
		mygoui.Box(c).Fill()
		if moving {
			c.Invalidate()
		}
	}, 900, 600)
	if progress != 1 {
		t.Fatalf("直接打开代理页的镜头 = %v，想 1", progress)
	}
	for _, module := range []string{"/connections", "/logs", "/settings"} {
		path = module
		tt.Frame()
		tt.Advance(earthPageCameraDuration / 2)
		if progress != 1 {
			t.Fatalf("切到 %s 时模块镜头移动到 %v，想保持 1", module, progress)
		}
	}

	path = "/"
	tt.Frame()
	tt.Advance(earthPageCameraDuration / 2)
	tt.Frame()
	mid := progress
	if mid < 0.49 || mid > 0.51 {
		t.Fatalf("回程镜头中点 = %v，想约 0.5", mid)
	}
	path = "/proxies"
	tt.Frame()
	if progress != mid {
		t.Fatalf("中途反向时镜头跳变：%v → %v", mid, progress)
	}
	tt.Advance(earthPageCameraDuration + time.Second/60)
	if progress != 1 {
		t.Fatalf("再次进入代理页的镜头 = %v，想 1", progress)
	}

	path = "/"
	tt.Frame()
	tt.Advance(earthPageCameraDuration + time.Second/60)
	path = "/connections"
	tt.Frame()
	tt.Advance(earthPageCameraDuration / 2)
	tt.Frame()
	mid = progress
	path = "/logs"
	tt.Frame()
	if mid < 0.49 || mid > 0.51 || progress != mid {
		t.Fatalf("地球在入场中切换模块后应继续原轨迹：%v → %v", mid, progress)
	}
	tt.Advance(earthPageCameraDuration/2 + time.Second/60)
	if progress != 1 {
		t.Fatalf("更换模块后镜头未按原时间到位：%v", progress)
	}

	instant = true
	path = "/"
	tt.Frame()
	if progress != 0 {
		t.Fatalf("减少动态效果时镜头 = %v，想立即到 0", progress)
	}
}

func TestEarthTakeoverStartsAtLatestStateAfterWindowWasHidden(t *testing.T) {
	start := time.Unix(100, 0)
	s := new(Shell)
	s.earthTakeover.advance(start, 0, earthTakeoverDuration, mygoui.EaseInOut, false)
	s.earthTakeover.advance(start, 1, earthTakeoverDuration, mygoui.EaseInOut, false)
	half, moving := s.earthTakeover.advance(start.Add(425*time.Millisecond), 1, earthTakeoverDuration, mygoui.EaseInOut, false)
	if !moving || half <= 0 || half >= 1 {
		t.Fatalf("开始隐藏之前应处于过渡：%.3f %t", half, moving)
	}
	s.resetEarthBackdrop()
	got, moving := s.earthTakeover.advance(start.Add(500*time.Millisecond), 1, earthTakeoverDuration, mygoui.EaseInOut, false)
	if moving || got != 1 {
		t.Fatalf("恢复后应直接显示已接管状态：%.3f %t", got, moving)
	}
}

func TestPageEarthCamera_KeepsRouteOnScreen(t *testing.T) {
	var cache earthGeoCache
	scene := cache.collectEarthGeoScene(earthMultiHopSnapshot(), "上网", "")
	r := mygoui.Rect{X: 40, Y: 25, W: 900, H: 600}
	home, ok := frameEarthRoute(computeEarthPose(r, 1, 0), scene)
	if !ok {
		t.Fatal("航线样例缺少地平线镜头")
	}
	for _, progress := range []float32{0.25, 0.5, 0.75, 1} {
		proxy := frameModuleEarth(home, r, progress)
		if proxy.centerX <= home.centerX || proxy.centerY-proxy.radius <= home.centerY-home.radius || proxy.radius >= home.radius {
			t.Fatalf("进度 %.2f 的地球应向右下方退远：%+v", progress, proxy)
		}
		projection := newEarthProjection(proxy)
		layout := resolveHorizonRouteLayout(r, projection, scene, 1)
		if len(layout.arcs) != 3 {
			t.Fatalf("进度 %.2f 的地球应保留 3 段航线，得到 %d", progress, len(layout.arcs))
		}
		for _, arc := range layout.arcs {
			for sample := 0; sample <= 48; sample++ {
				p := arc.project(projection, float64(sample)/48)
				if p.x < r.X || p.x > r.X+r.W || p.y < r.Y || p.y > r.Y+r.H {
					t.Fatalf("切页进度 %.2f 时航线超出窗口：%+v", progress, p)
				}
			}
		}
	}
}
