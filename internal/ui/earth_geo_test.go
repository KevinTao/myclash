package ui

import (
	"math"
	"slices"
	"testing"
	"time"

	mygoui "github.com/egoist/mygo/ui"

	"github.com/myclash/myclash/internal/app"
)

func earthMultiHopSnapshot() app.Snapshot {
	snap := app.DefaultSnapshot()
	snap.Sysproxy.Enabled = true
	snap.NetDiag = app.NetDiagView{HasLocalGeo: true, LocalLat: 31.23, LocalLon: 121.47, LocalLocation: "上海"}
	snap.Proxies.Groups = []app.GroupView{
		{Name: "上网", Now: "自动选择"},
		{Name: "自动选择", Now: "洛杉矶出口"},
		{Name: "接入", Now: "香港接入"},
	}
	snap.Proxies.RouteNodes = map[string]app.ProxyRouteNode{
		"洛杉矶出口": {DialerProxy: "东京转发"},
		"东京转发":  {DialerProxy: "接入"},
		"香港接入":  {},
	}
	return snap
}

func TestEarthGeo_DialerChainAndUnknownLocations(t *testing.T) {
	var cache earthGeoCache
	arcCount := func(scene earthGeoScene) int {
		return len(resolveHorizonRouteLayout(mygoui.Rect{}, earthProjection{}, scene, 0).arcs)
	}
	snap := earthMultiHopSnapshot()
	scene := cache.collectEarthGeoScene(snap, "上网", "")
	keys := make([]string, 0, len(scene.route))
	for _, hop := range scene.route {
		keys = append(keys, hop.key)
	}
	if want := []string{"HK", "JP-TYO", "US-LA"}; !slices.Equal(keys, want) {
		t.Fatalf("航线顺序 = %v，期望 %v", keys, want)
	}
	if !scene.route[0].relay || !scene.route[1].relay || !scene.route[2].active || arcCount(scene) != 3 {
		t.Fatalf("中转节点或航段缺失：%+v", scene.route)
	}
	if scene := cache.collectEarthGeoScene(snap, "上网", "东京转发"); arcCount(scene) != 2 {
		t.Fatalf("待确认节点应使用自己的中转链，得到 %+v", scene.route)
	}

	snap.Proxies.RouteNodes["洛杉矶出口"] = app.ProxyRouteNode{DialerProxy: "无定位中转"}
	snap.Proxies.RouteNodes["无定位中转"] = app.ProxyRouteNode{DialerProxy: "接入"}
	scene = cache.collectEarthGeoScene(snap, "上网", "")
	if len(scene.route) != 3 || scene.route[1].key != "" || arcCount(scene) != 1 {
		t.Fatalf("未知坐标应保留航段断点，得到 %+v", scene.route)
	}
	snap.NetDiag.HasLocalGeo = false
	if scene := cache.collectEarthGeoScene(snap, "上网", ""); scene.hasOrig || arcCount(scene) != 0 {
		t.Fatalf("未知本机坐标时不应生成起点或起始航段，得到 %+v", scene)
	}
	snap.Proxies.RouteNodes["香港接入"] = app.ProxyRouteNode{DialerProxy: "洛杉矶出口"}
	if scene := cache.collectEarthGeoScene(snap, "上网", ""); len(scene.route) != 0 {
		t.Fatalf("中转循环应终止，得到 %+v", scene.route)
	}
	snap.Run.Mode = "direct"
	if scene := cache.collectEarthGeoScene(snap, "上网", "东京转发"); len(scene.route) != 0 {
		t.Fatalf("直连模式不应生成代理航线，得到 %+v", scene.route)
	}
}

func TestEarthGeo_HorizonPreservesScaleAndFitsTranspacificRoute(t *testing.T) {
	var cache earthGeoCache
	scene := cache.collectEarthGeoScene(earthMultiHopSnapshot(), "上网", "")
	for _, r := range []mygoui.Rect{
		{W: 1180, H: 760},
		{X: 40, Y: 25, W: 900, H: 600},
		{W: 760, H: 580},
		{W: 1180, H: 560},
	} {
		horizon := computeEarthPose(r, 1, 0)
		frame, ok := frameEarthRoute(horizon, scene)
		if !ok {
			t.Fatal("已连接航线应计算地平线朝向")
		}
		if frame.radius != horizon.radius || frame.centerY != horizon.centerY || frame.centerX != horizon.centerX {
			t.Fatalf("窗口 %+v 下航线构图不应缩小或偏移地平线：got=%+v want=%+v", r, frame, horizon)
		}
		if frame.radius < r.W*0.90 {
			t.Fatalf("窗口 %+v 下地平线半径过小：radius=%v", r, frame.radius)
		}

		proj := newEarthProjection(frame)
		layout := resolveHorizonRouteLayout(r, proj, scene, 1)
		if len(layout.arcs) != 3 {
			t.Fatalf("窗口 %+v 下应保留 3 段航线，得到 %d", r, len(layout.arcs))
		}
		// 起点与所有沿途跳点均应位于正面半球且完整落在窗口内。
		checkPoint := func(name string, v vec3d) {
			p := proj.project(v, 1)
			if p.z <= 0 || p.x < r.X || p.x > r.X+r.W || p.y < r.Y || p.y > r.Y+r.H {
				t.Fatalf("窗口 %+v 下节点 %s 不可见或越界：%+v", r, name, p)
			}
		}
		checkPoint("origin", layout.originVec)
		for i, hop := range scene.route {
			checkPoint(hop.key, layout.hopVecs[i])
		}
		// 压缩后的整条跨洋多跳弧线应完整落在窗口内。
		for _, arc := range layout.arcs {
			for i := 0; i <= 48; i++ {
				p := arc.project(proj, float64(i)/48)
				if p.x < r.X || p.x > r.X+r.W || p.y < r.Y || p.y > r.Y+r.H {
					t.Fatalf("窗口 %+v 下地平线航线超出画面：%+v", r, p)
				}
			}
		}
	}

	// 近距离航线（上海 -> 香港）在默认窗口下无需压缩，保持 1:1 真实地理坐标。
	shortSnap := app.DefaultSnapshot()
	shortSnap.Sysproxy.Enabled = true
	shortSnap.NetDiag = app.NetDiagView{HasLocalGeo: true, LocalLat: 31.23, LocalLon: 121.47, LocalLocation: "上海"}
	shortSnap.Proxies.Groups = []app.GroupView{{Name: "上网", Now: "香港节点"}}
	shortSnap.Proxies.RouteNodes = map[string]app.ProxyRouteNode{"香港节点": {}}
	var shortCache earthGeoCache
	shortScene := shortCache.collectEarthGeoScene(shortSnap, "上网", "")
	rDef := mygoui.Rect{W: 1180, H: 760}
	shortFrame, ok := frameEarthRoute(computeEarthPose(rDef, 1, 0), shortScene)
	if !ok {
		t.Fatal("近距离航线应计算地平线朝向")
	}
	shortLayout := resolveHorizonRouteLayout(rDef, newEarthProjection(shortFrame), shortScene, 1)
	wantOrig := geoToUnitVec(31.23, 121.47)
	if math.Abs(shortLayout.originVec.x-wantOrig.x) > 1e-6 ||
		math.Abs(shortLayout.originVec.y-wantOrig.y) > 1e-6 ||
		math.Abs(shortLayout.originVec.z-wantOrig.z) > 1e-6 {
		t.Fatalf("近距离航线不应被无谓压缩：got=%+v want=%+v", shortLayout.originVec, wantOrig)
	}

	a := geoToUnitVec(0, 0)
	b := geoToUnitVec(0, 180)
	arc, ok := newEarthRouteArc(a, b)
	if !ok {
		t.Fatal("对跖点之间应生成航线")
	}
	end := arc.project(newEarthProjection(earthPose{radius: 1}), 1)
	if math.Hypot(float64(end.x), float64(end.y)) > 1e-6 || math.Abs(end.z+1) > 1e-6 {
		t.Fatalf("对跖点航线终点有误：%+v", end)
	}
}

func TestEarthGeo_CollectsRegionsAndProjectsAccurately(t *testing.T) {
	var cache earthGeoCache
	snap := layoutSnapshot()
	snap.NetDiag.HasLocalGeo = true
	snap.NetDiag.LocalLat = 31.23
	snap.NetDiag.LocalLon = 121.47
	snap.NetDiag.LocalLocation = "上海"
	snap.NetDiag.HasGeo = true
	snap.NetDiag.Lat = 22.32
	snap.NetDiag.Lon = 114.17
	snap.NetDiag.PublicIP = "203.0.113.42"

	scene := cache.collectEarthGeoScene(snap, "", "")
	if !scene.hasOrig || scene.origin.label != "上海" {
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
	pose := computeEarthPose(mygoui.Rect{X: 0, Y: 0, W: 1000, H: 600}, 0, 121.47)
	prOrigin := newEarthProjection(pose).project(geoToUnitVec(31.23, 121.47), 1.0)
	if math.Abs(float64(prOrigin.x-pose.centerX)) > 0.5 || prOrigin.z <= 0 {
		t.Fatalf("启动时当前 IP 应正对屏幕水平正中：pr=%+v centerX=%v", prOrigin, pose.centerX)
	}

	// 验证正向投影与着色器旋转严格互逆：在 yaw=0, pitch=0 时 (lat=0, lon=0) 应落在球心正中且 z=1。
	zeroPose := earthPose{centerX: 500, centerY: 300, radius: 200, yaw: 0, pitch: 0}
	pr := newEarthProjection(zeroPose).project(geoToUnitVec(0, 0), 1.0)
	if math.Abs(float64(pr.x-500)) > 0.01 || math.Abs(float64(pr.y-300)) > 0.01 || math.Abs(pr.z-1.0) > 0.001 {
		t.Fatalf("球心正中投影偏差：%+v", pr)
	}
}

func TestEarthGlobe_QuickFocusOnNodeSwitch(t *testing.T) {
	var g earthGlobeRenderer
	t0 := time.Unix(1_700_000_000, 0)

	// 初始帧：起点上海（121.47°E），选中香港（114.17°E）。
	s0 := earthGeoScene{
		hasOrig:   true,
		origin:    earthNodeMarker{key: "ORIGIN", lat: 31.23, lon: 121.47},
		hasActive: true,
		activeKey: "HK",
		activeLon: 114.17,
	}
	yaw0, focusing0 := g.stepYaw(t0, s0, true)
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
	_, focusing1 := g.stepYaw(t0.Add(16*time.Millisecond), s1, true)
	if !focusing1 {
		t.Fatal("切换节点后应立即进入快速旋转聚焦状态")
	}
	// 动画完成后（>=650ms）应精确停靠在洛杉矶经度（模 2π 等价）。
	yawEnd, focusingEnd := g.stepYaw(t0.Add(700*time.Millisecond), s1, true)
	if focusingEnd {
		t.Fatal("650ms 后应结束聚焦动画")
	}
	wantTarget := -118.24 * math.Pi / 180.0
	if math.Abs(shortestAngleDelta(float64(yawEnd), wantTarget)) > 0.01 {
		t.Fatalf("聚焦结束后应精确对准新节点经度：got=%v want=%v", yawEnd, wantTarget)
	}
	if yaw, focusing := g.stepYaw(t0.Add(2*time.Second), s1, true); focusing || yaw != yawEnd {
		t.Fatalf("关闭自转时聚焦完成后应保持朝向：yaw=%v，目标=%v，聚焦=%v", yaw, yawEnd, focusing)
	}

	// 减少动态效果时，节点改变后直接到位；失败时恢复原有朝向。
	yawReduced, moving := g.stepYaw(t0.Add(3*time.Second), s0, false)
	if moving || math.Abs(shortestAngleDelta(float64(yawReduced), 114.17*math.Pi/180)) > 0.01 {
		t.Fatalf("减少动态效果时应直接恢复到已生效节点：yaw=%v moving=%v", yawReduced, moving)
	}
}

func TestEarthGeo_HomePreviewRejectsOldAndFailedSelections(t *testing.T) {
	group := app.GroupView{Name: "上网", Now: "东京"}
	s := &Shell{homeGroup: group.Name, homePendingGroup: group.Name, homePendingNode: "巴黎", homePendingSeq: 4}
	s.syncHomeNodeSelection(app.ProxySelectionView{Seq: 2, Group: group.Name, Node: "巴黎", Failed: true})
	if s.earthNodePreview(true) != "巴黎" || s.earthNodePreview(false) != "" {
		t.Fatal("行程中应按当前路由和最新请求显示预览")
	}
	s.syncHomeNodeSelection(app.ProxySelectionView{Seq: 4, Group: group.Name, Node: "巴黎", Pending: true})
	if got := s.homeNodeName(group); got != "巴黎" {
		t.Fatalf("提交后应预览巴黎，得到 %q", got)
	}
	s.syncHomeNodeSelection(app.ProxySelectionView{Seq: 4, Group: group.Name, Node: "巴黎", Failed: true})
	if s.earthNodePreview(true) != "" || s.homeNodeName(group) != "东京" {
		t.Fatal("失败后应恢复已生效的东京节点")
	}
}

func TestEarthGeo_StartupActiveGroupAndChainExitGeoName(t *testing.T) {
	// 新启动时 GLOBAL 按字典序排在业务策略组之前；首页与 3D 地球应优先沿用持久化的
	// ActiveGroup，同时链式出口节点即使名称包含入口地名（如「香港-洛杉矶」），也应以
	// GeoName（原落地跳点）解析坐标并完整画出多跳弧线。
	snap := app.DefaultSnapshot()
	snap.Home.Profile.HasProfile = true
	snap.NetDiag = app.NetDiagView{HasLocalGeo: true, LocalLat: 31.23, LocalLon: 121.47, LocalLocation: "上海"}
	snap.Proxies.ActiveGroup = "🚀 节点选择"
	snap.Proxies.Groups = []app.GroupView{
		{Name: "GLOBAL", Now: "DIRECT"},
		{Name: "🚀 节点选择", Now: "香港-洛杉矶"},
	}
	snap.Proxies.RouteNodes = map[string]app.ProxyRouteNode{
		"香港-洛杉矶": {
			Region:      app.RegionRef{Code: "US", Label: "美国"},
			DialerProxy: "东京 01 [香港-洛杉矶 #1]",
			GeoName:     "洛杉矶 01",
		},
		"东京 01 [香港-洛杉矶 #1]": {
			Region:      app.RegionRef{Code: "JP", Label: "日本"},
			DialerProxy: "香港 01",
			GeoName:     "东京 01",
		},
		"香港 01": {
			Region: app.RegionRef{Code: "HK", Label: "香港"},
		},
	}

	shell := New(app.NewWithState(snap))
	if _, ok := shell.homeGroupView(snap); !ok || shell.homeGroup != "🚀 节点选择" {
		t.Fatalf("新启动应优先选中持久化活动组，got %q", shell.homeGroup)
	}

	scene := shell.earthGeo.collectEarthGeoScene(snap, shell.homeGroup, "")
	keys := make([]string, 0, len(scene.route))
	for _, hop := range scene.route {
		keys = append(keys, hop.key)
	}
	if want := []string{"HK", "JP-TYO", "US-LA"}; !slices.Equal(keys, want) {
		t.Fatalf("链式航线跳点 = %v，期望 %v", keys, want)
	}

	r := mygoui.Rect{W: 1180, H: 760}
	frame, ok := frameEarthRoute(computeEarthPose(r, 1, 0), scene)
	if !ok {
		t.Fatal("切入连接态后应计算出地平线航线朝向")
	}
	layout := resolveHorizonRouteLayout(r, newEarthProjection(frame), scene, 1)
	if len(layout.arcs) != 3 {
		t.Fatalf("地平线态应画出 3 段跳转弧线，实际 %d", len(layout.arcs))
	}
}

func TestSliceEarthArcByDistance_TrimsBothEndpointsOutsideMarkerRings(t *testing.T) {
	samples := []earthArcSample{
		{x: 0, y: 0, front: true},
		{x: 50, y: 0, front: true},
		{x: 100, y: 0, front: true},
	}
	cumLen := []float32{0, 50, 100}
	got := sliceEarthArcByDistance(samples, cumLen, 14, 85)
	if len(got) != 3 {
		t.Fatalf("裁剪后点数 = %d，期望 3：%#v", len(got), got)
	}
	if math.Abs(float64(got[0].x-14)) > 0.01 || math.Abs(float64(got[len(got)-1].x-85)) > 0.01 {
		t.Fatalf("起终点未按留白裁剪：start=%+v end=%+v", got[0], got[len(got)-1])
	}
}
