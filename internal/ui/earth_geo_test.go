package ui

import (
	"math"
	"testing"
	"time"

	mygoui "github.com/egoist/mygo/ui"
)

func TestEarthGeo_CollectsRegionsAndProjectsAccurately(t *testing.T) {
	snap := layoutSnapshot()
	snap.NetDiag.HasLocalGeo = true
	snap.NetDiag.LocalLat = 31.23
	snap.NetDiag.LocalLon = 121.47
	snap.NetDiag.LocalLocation = "上海"
	snap.NetDiag.HasGeo = true
	snap.NetDiag.Lat = 22.32
	snap.NetDiag.Lon = 114.17
	snap.NetDiag.PublicIP = "203.0.113.42"

	scene := collectEarthGeoScene(snap, "", "")
	if !scene.hasOrig || !scene.originProbed || scene.origin.label != "上海" {
		t.Fatalf("起点解析异常：%+v", scene.origin)
	}
	if len(scene.nodes) < 4 {
		t.Fatalf("应聚合多个地区节点，实际 %d：%#v", len(scene.nodes), scene.nodes)
	}
	activeCount := 0
	for _, n := range scene.nodes {
		if n.active {
			activeCount++
		}
	}
	if activeCount != 1 {
		t.Fatalf("应仅高亮 1 个当前选中的代理节点，实际 %d", activeCount)
	}

	// 验证初始 Yaw 对准当前 IP 经度时，当前 IP 位于水平正中（x == centerX）。
	pose := computeEarthPose(mygoui.Rect{X: 0, Y: 0, W: 1000, H: 600}, 0, 0, 121.47)
	prOrigin := projectUnitVec(pose, geoToUnitVec(31.23, 121.47), 1.0)
	if math.Abs(float64(prOrigin.x-pose.centerX)) > 0.5 || prOrigin.z <= 0 {
		t.Fatalf("启动时当前 IP 应正对屏幕水平正中：pr=%+v centerX=%v", prOrigin, pose.centerX)
	}

	// 验证正向投影与着色器旋转严格互逆：在 yaw=0, pitch=0 时 (lat=0, lon=0) 应落在球心正中且 z=1。
	zeroPose := earthPose{centerX: 500, centerY: 300, radius: 200, yaw: 0, pitch: 0}
	pr := projectUnitVec(zeroPose, geoToUnitVec(0, 0), 1.0)
	if math.Abs(float64(pr.x-500)) > 0.01 || math.Abs(float64(pr.y-300)) > 0.01 || math.Abs(pr.z-1.0) > 0.001 {
		t.Fatalf("球心正中投影偏差：%+v", pr)
	}
}

func TestEarthGlobe_QuickFocusOnNodeSwitch(t *testing.T) {
	var g earthGlobeRenderer
	t0 := time.Unix(1_700_000_000, 0)

	// 初始帧：起点上海（121.47°E），选中香港（114.17°E）。
	s0 := earthGeoScene{
		hasOrig:      true,
		originProbed: true,
		origin:       earthNodeMarker{key: "ORIGIN", lat: 31.23, lon: 121.47},
		hasActive:    true,
		activeKey:    "HK",
		activeLon:    114.17,
	}
	yaw0, focusing0 := g.stepYaw(t0, s0)
	if focusing0 {
		t.Fatal("首帧不应触发切换聚焦动画")
	}
	wantStart := float32(121.47 * math.Pi / 180.0)
	if math.Abs(float64(yaw0-wantStart)) > 0.01 {
		t.Fatalf("首帧应从当前 IP 经度开始：got=%v want=%v", yaw0, wantStart)
	}

	// 切换到洛杉矶（-118.24°W）：应沿最短路径向东跨太平洋转动，而非绕西半球长路。
	s1 := s0
	s1.activeKey = "US-LA"
	s1.activeLon = -118.24
	_, focusing1 := g.stepYaw(t0.Add(16*time.Millisecond), s1)
	if !focusing1 {
		t.Fatal("切换节点后应立即进入快速旋转聚焦状态")
	}
	// 动画完成后（>=650ms）应精确停靠在洛杉矶经度（模 2π 等价）。
	yawEnd, focusingEnd := g.stepYaw(t0.Add(700*time.Millisecond), s1)
	if focusingEnd {
		t.Fatal("650ms 后应结束聚焦动画并恢复缓慢自转")
	}
	wantTarget := -118.24 * math.Pi / 180.0
	if math.Abs(shortestAngleDelta(float64(yawEnd), wantTarget)) > 0.01 {
		t.Fatalf("聚焦结束后应精确对准新节点经度：got=%v want=%v", yawEnd, wantTarget)
	}
}
