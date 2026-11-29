package ui

import (
	"math"
	"strings"

	mygoui "github.com/egoist/mygo/ui"

	"github.com/myclash/myclash/internal/app"
)

// geoCoord 表示一个地理坐标点（十进制度，北纬/东经为正）。
type geoCoord struct {
	key   string
	label string
	lat   float64
	lon   float64
}

// earthNodeMarker 是地球表面上的一个聚合节点或 IP 标点。
type earthNodeMarker struct {
	key    string
	label  string
	lat    float64
	lon    float64
	active bool
	isExit bool
}

// earthGeoScene 描述当前帧需要叠加绘制在 3D 地球上的起点、出口 IP 与所有地区节点。
type earthGeoScene struct {
	origin       earthNodeMarker
	hasOrig      bool
	originProbed bool
	hasActive    bool
	activeKey    string
	activeLon    float64
	nodes        []earthNodeMarker
}

// vec3d 表示三维单位球面上的浮点向量。
type vec3d struct {
	x, y, z float64
}

// projectedPoint 表示球面点投影到屏幕后的二维坐标与深度。
type projectedPoint struct {
	x, y float32
	z    float64 // >0 表示位于面向观察者的正面半球
}

// cityGeoTable 优先从节点名称中匹配常见城市，以获得更精准的经纬度落点。
var cityGeoTable = []struct {
	keywords []string
	coord    geoCoord
}{
	{[]string{"香港", "hong kong", "hk"}, geoCoord{"HK", "香港", 22.32, 114.17}},
	{[]string{"台湾", "台北", "taipei", "taiwan"}, geoCoord{"TW", "台北", 25.03, 121.57}},
	{[]string{"东京", "tokyo"}, geoCoord{"JP-TYO", "东京", 35.68, 139.69}},
	{[]string{"大阪", "osaka"}, geoCoord{"JP-OSA", "大阪", 34.69, 135.50}},
	{[]string{"新加坡", "狮城", "singapore"}, geoCoord{"SG", "新加坡", 1.35, 103.82}},
	{[]string{"首尔", "韩国", "seoul", "korea"}, geoCoord{"KR", "首尔", 37.57, 126.98}},
	{[]string{"洛杉矶", "los angeles"}, geoCoord{"US-LA", "洛杉矶", 34.05, -118.24}},
	{[]string{"硅谷", "圣何塞", "san jose", "sjc"}, geoCoord{"US-SJC", "圣何塞", 37.34, -121.89}},
	{[]string{"西雅图", "seattle"}, geoCoord{"US-SEA", "西雅图", 47.61, -122.33}},
	{[]string{"纽约", "new york"}, geoCoord{"US-NYC", "纽约", 40.71, -74.01}},
	{[]string{"法兰克福", "frankfurt"}, geoCoord{"DE-FRA", "法兰克福", 50.11, 8.68}},
	{[]string{"伦敦", "london"}, geoCoord{"GB-LON", "伦敦", 51.51, -0.13}},
	{[]string{"巴黎", "paris"}, geoCoord{"FR-PAR", "巴黎", 48.86, 2.35}},
	{[]string{"阿姆斯特丹", "amsterdam"}, geoCoord{"NL-AMS", "阿姆斯特丹", 52.37, 4.90}},
	{[]string{"悉尼", "sydney"}, geoCoord{"AU-SYD", "悉尼", -33.87, 151.21}},
	{[]string{"墨尔本", "melbourne"}, geoCoord{"AU-MEL", "墨尔本", -37.81, 144.96}},
	{[]string{"多伦多", "toronto"}, geoCoord{"CA-YYZ", "多伦多", 43.65, -79.38}},
	{[]string{"温哥华", "vancouver"}, geoCoord{"CA-YVR", "温哥华", 49.28, -123.12}},
	{[]string{"孟买", "mumbai"}, geoCoord{"IN-BOM", "孟买", 19.08, 72.88}},
	{[]string{"迪拜", "dubai"}, geoCoord{"AE-DXB", "迪拜", 25.20, 55.27}},
	{[]string{"莫斯科", "moscow"}, geoCoord{"RU-MOW", "莫斯科", 55.76, 37.62}},
	{[]string{"圣保罗", "sao paulo"}, geoCoord{"BR-GRU", "圣保罗", -23.55, -46.63}},
}

// isoGeoTable 兜底通过 ISO 3166-1 alpha-2 地区码定位国家/地区中心坐标。
var isoGeoTable = map[string]geoCoord{
	"HK": {"HK", "香港", 22.32, 114.17},
	"MO": {"MO", "澳门", 22.20, 113.54},
	"TW": {"TW", "台湾", 25.03, 121.57},
	"CN": {"CN", "中国", 31.23, 121.47},
	"JP": {"JP", "日本", 35.68, 139.69},
	"SG": {"SG", "新加坡", 1.35, 103.82},
	"KR": {"KR", "韩国", 37.57, 126.98},
	"US": {"US", "美国", 37.77, -122.42},
	"GB": {"GB", "英国", 51.51, -0.13},
	"UK": {"GB", "英国", 51.51, -0.13},
	"DE": {"DE", "德国", 50.11, 8.68},
	"FR": {"FR", "法国", 48.86, 2.35},
	"NL": {"NL", "荷兰", 52.37, 4.90},
	"AU": {"AU", "澳大利亚", -33.87, 151.21},
	"CA": {"CA", "加拿大", 43.65, -79.38},
	"IN": {"IN", "印度", 19.08, 72.88},
	"RU": {"RU", "俄罗斯", 55.76, 37.62},
	"BR": {"BR", "巴西", -23.55, -46.63},
	"TR": {"TR", "土耳其", 41.01, 28.98},
	"VN": {"VN", "越南", 21.03, 105.85},
	"TH": {"TH", "泰国", 13.76, 100.50},
	"MY": {"MY", "马来西亚", 3.14, 101.69},
	"PH": {"PH", "菲律宾", 14.60, 120.98},
	"ID": {"ID", "印度尼西亚", -6.21, 106.85},
	"AE": {"AE", "阿联酋", 25.20, 55.27},
	"CH": {"CH", "瑞士", 47.37, 8.54},
	"SE": {"SE", "瑞典", 59.33, 18.07},
	"IT": {"IT", "意大利", 45.46, 9.19},
	"ES": {"ES", "西班牙", 40.42, -3.70},
	"PL": {"PL", "波兰", 52.23, 21.01},
	"FI": {"FI", "芬兰", 60.17, 24.94},
	"NO": {"NO", "挪威", 59.91, 10.75},
	"IE": {"IE", "爱尔兰", 53.35, -6.26},
	"ZA": {"ZA", "南非", -26.20, 28.05},
	"AR": {"AR", "阿根廷", -34.60, -58.38},
	"MX": {"MX", "墨西哥", 19.43, -99.13},
	"CL": {"CL", "智利", -33.45, -70.67},
	"NZ": {"NZ", "新西兰", -36.85, 174.76},
	"IL": {"IL", "以色列", 32.09, 34.78},
	"SA": {"SA", "沙特", 24.71, 46.68},
	"UA": {"UA", "乌克兰", 50.45, 30.52},
	"CZ": {"CZ", "捷克", 50.08, 14.44},
	"AT": {"AT", "奥地利", 48.21, 16.37},
	"BE": {"BE", "比利时", 50.85, 4.35},
	"PT": {"PT", "葡萄牙", 38.72, -9.14},
	"GR": {"GR", "希腊", 37.98, 23.73},
	"DK": {"DK", "丹麦", 55.68, 12.57},
}

// resolveNodeGeo 根据节点名与 RegionRef 离线解析节点在地球上的经纬度。
func resolveNodeGeo(node app.NodeView) (geoCoord, bool) {
	lower := strings.ToLower(node.Name)
	for _, entry := range cityGeoTable {
		for _, kw := range entry.keywords {
			if strings.Contains(lower, kw) {
				return entry.coord, true
			}
		}
	}
	code := strings.ToUpper(strings.TrimSpace(node.Region.Code))
	if c, ok := isoGeoTable[code]; ok {
		if node.Region.Label != "" && node.Region.Label != "未标注" {
			c.label = node.Region.Label
		}
		return c, true
	}
	return geoCoord{}, false
}

// resolveActiveLeafNode 从当前首页选中的策略组沿嵌套组追踪到底层具体代理节点名。
func resolveActiveLeafNode(snap app.Snapshot, preferredGroup string) string {
	groups := snap.Proxies.Groups
	if len(groups) == 0 {
		return ""
	}
	byName := make(map[string]app.GroupView, len(groups))
	for _, g := range groups {
		byName[g.Name] = g
	}
	cur, ok := byName[preferredGroup]
	if !ok {
		for _, g := range groups {
			if g.Now != "" {
				cur = g
				ok = true
				break
			}
		}
	}
	if !ok {
		return ""
	}
	visited := make(map[string]bool)
	name := cur.Now
	for i := 0; i < 6 && name != ""; i++ {
		if visited[name] {
			break
		}
		visited[name] = true
		next, isGroup := byName[name]
		if !isGroup || next.Now == "" {
			break
		}
		name = next.Now
	}
	return name
}

// collectEarthGeoScene 从快照提取本机起点、当前选中节点与所有去重后的地区次级节点。
func collectEarthGeoScene(snap app.Snapshot, preferredGroup, pendingNode string) earthGeoScene {
	var scene earthGeoScene

	// 1. 起点（优先使用直连探测到的本机坐标，否则回退公网探测坐标，最后默认上海）。
	switch {
	case snap.NetDiag.HasLocalGeo:
		lbl := "本机"
		if snap.NetDiag.LocalLocation != "" {
			lbl = snap.NetDiag.LocalLocation
		}
		scene.origin = earthNodeMarker{
			key:   "ORIGIN",
			label: lbl,
			lat:   snap.NetDiag.LocalLat,
			lon:   snap.NetDiag.LocalLon,
		}
		scene.hasOrig = true
		scene.originProbed = true
	case snap.NetDiag.HasGeo && !isProxyConnected(snap):
		lbl := "当前 IP"
		if snap.NetDiag.Location != "" {
			lbl = snap.NetDiag.Location
		} else if snap.NetDiag.PublicIP != "" {
			lbl = snap.NetDiag.PublicIP
		}
		scene.origin = earthNodeMarker{
			key:   "ORIGIN",
			label: lbl,
			lat:   snap.NetDiag.Lat,
			lon:   snap.NetDiag.Lon,
		}
		scene.hasOrig = true
		scene.originProbed = true
	default:
		scene.origin = earthNodeMarker{
			key:   "ORIGIN",
			label: "本机",
			lat:   31.23,
			lon:   121.47,
		}
		scene.hasOrig = true
	}

	// 2. 追踪首页当前选中的底层代理节点（优先响应刚点击的待确认节点），仅高亮这一颗主选中节点。
	activeLeaf := pendingNode
	if activeLeaf == "" {
		activeLeaf = resolveActiveLeafNode(snap, preferredGroup)
	}
	hasActiveNode := false

	// 3. 聚合所有代理组里的节点地区/城市坐标。
	seen := make(map[string]int)
	for _, g := range snap.Proxies.Groups {
		for _, n := range g.Nodes {
			if n.GroupType != "" {
				continue
			}
			c, ok := resolveNodeGeo(n)
			if !ok {
				continue
			}
			isActive := activeLeaf != "" && n.Name == activeLeaf
			if isActive {
				hasActiveNode = true
				scene.hasActive = true
				scene.activeKey = c.key
				scene.activeLon = c.lon
			}
			if idx, exists := seen[c.key]; exists {
				if isActive {
					scene.nodes[idx].active = true
				}
				continue
			}
			seen[c.key] = len(scene.nodes)
			scene.nodes = append(scene.nodes, earthNodeMarker{
				key:    c.key,
				label:  c.label,
				lat:    c.lat,
				lon:    c.lon,
				active: isActive,
			})
		}
	}

	// 4. 若当前选中节点未能从名称解析出坐标，且已探测到代理出口 IP 坐标，则用出口 IP 作为选中目标。
	if !hasActiveNode && snap.NetDiag.HasGeo {
		lbl := snap.NetDiag.Location
		if lbl == "" {
			lbl = snap.NetDiag.PublicIP
		}
		if lbl == "" {
			lbl = "代理节点"
		}
		if math.Abs(snap.NetDiag.Lat-scene.origin.lat)+math.Abs(snap.NetDiag.Lon-scene.origin.lon) > 0.35 {
			scene.nodes = append(scene.nodes, earthNodeMarker{
				key:    "EXIT_IP",
				label:  lbl,
				lat:    snap.NetDiag.Lat,
				lon:    snap.NetDiag.Lon,
				active: true,
				isExit: true,
			})
		}
	}

	return scene
}

// geoToUnitVec 将经纬度（度）转换为三维单位球面坐标。
func geoToUnitVec(latDeg, lonDeg float64) vec3d {
	lat := latDeg * math.Pi / 180.0
	lon := lonDeg * math.Pi / 180.0
	cl := math.Cos(lat)
	return vec3d{
		x: cl * math.Sin(lon),
		y: math.Sin(lat),
		z: cl * math.Cos(lon),
	}
}

// projectUnitVec 使用与 earthShaderSrc 完全互逆的旋转矩阵把单位球面点投影到屏幕坐标。
func projectUnitVec(pose earthPose, v vec3d, alt float64) projectedPoint {
	cy := math.Cos(float64(pose.yaw))
	sy := math.Sin(float64(pose.yaw))
	// Ry(-Yaw)
	x1 := v.x*cy - v.z*sy
	y1 := v.y
	z1 := v.x*sy + v.z*cy

	cp := math.Cos(float64(pose.pitch))
	sp := math.Sin(float64(pose.pitch))
	// Rx(-Pitch)
	nx := x1
	ny := y1*cp + z1*sp
	nz := -y1*sp + z1*cp

	r := float64(pose.radius) * alt
	return projectedPoint{
		x: pose.centerX + float32(nx*r),
		y: pose.centerY - float32(ny*r),
		z: nz,
	}
}

// slerpUnitVec 在两个单位球面向量间执行球面线性插值。
func slerpUnitVec(a, b vec3d, t float64) vec3d {
	dot := a.x*b.x + a.y*b.y + a.z*b.z
	if dot > 1 {
		dot = 1
	} else if dot < -1 {
		dot = -1
	}
	omega := math.Acos(dot)
	if omega < 1e-4 {
		return a
	}
	so := math.Sin(omega)
	wa := math.Sin((1-t)*omega) / so
	wb := math.Sin(t*omega) / so
	return vec3d{
		x: a.x*wa + b.x*wb,
		y: a.y*wa + b.y*wb,
		z: a.z*wa + b.z*wb,
	}
}

// drawEarthGeoOverlay 在 3D 地球表面叠加绘制本机 IP 起点、当前选中节点、其余次级节点，
// 并在连接开启后（connect > 0）从当前所在地光点发射一条发光弧线连接到代理节点。
func drawEarthGeoOverlay(
	pt *mygoui.Painter, r mygoui.Rect, pose earthPose, scene earthGeoScene,
	dark bool, connect float32, elapsedSec float64,
) {
	if !scene.hasOrig || pose.radius < 20 {
		return
	}

	pt.Clip(r, 0, func() {
		origVec := geoToUnitVec(scene.origin.lat, scene.origin.lon)

		// 1. 仅在连接开启后，从当前所在地光点向当前选中代理节点发射发光弧线（随 connect 动画延展）。
		if connect > 0.01 {
			arcProgress := clamp01((connect - 0.04) / 0.88)
			for i, node := range scene.nodes {
				if !node.active && !node.isExit {
					continue
				}
				dstVec := geoToUnitVec(node.lat, node.lon)
				drawEarthArc(pt, pose, origVec, dstVec, arcProgress, dark, connect, elapsedSec, float64(i)*0.31)
				break
			}
		}

		// 2. 先绘制其余次级地区光点，再绘制本机起点与大号选中代理节点，确保主标点始终在最前。
		for _, node := range scene.nodes {
			if node.active || node.isExit {
				continue
			}
			drawEarthMarker(pt, pose, node, false, dark)
		}
		drawEarthMarker(pt, pose, scene.origin, true, dark)
		for _, node := range scene.nodes {
			if !node.active && !node.isExit {
				continue
			}
			drawEarthMarker(pt, pose, node, false, dark)
		}
	})
}

// drawEarthArc 在球面两点之间绘制立体抬升的发光大圆弧线及脉冲光点。
func drawEarthArc(
	pt *mygoui.Painter, pose earthPose, a, b vec3d,
	progress float32, dark bool, connect float32, elapsedSec, phase float64,
) {
	if progress <= 0.01 {
		return
	}
	dot := a.x*b.x + a.y*b.y + a.z*b.z
	if dot > 0.9999 {
		return
	}
	if dot < -1 {
		dot = -1
	}
	ang := math.Acos(dot)
	// 距离越远弧线抬升越高，呈现立体跨洲航线。
	lift := 0.06 + 0.20*(ang/math.Pi)

	const steps = 28
	var seg [][2]float32
	flush := func() {
		if len(seg) < 2 {
			seg = seg[:0]
			return
		}
		alpha := clamp01(connect * 1.15)
		cyan := mygoui.RGBA(34, 211, 238, 0.96*alpha)
		violet := mygoui.RGBA(168, 85, 247, 0.96*alpha)
		if !dark {
			cyan = mygoui.RGBA(2, 132, 199, 0.94*alpha)
			violet = mygoui.RGBA(124, 58, 237, 0.94*alpha)
		}
		// 使用 StrokePolyline 走 GPU 管线绘制动态弧线，避免每帧占用路径蒙版图集。
		pt.StrokePolyline(seg, 6.2, cyan.Alpha(0.26*alpha))
		mid := len(seg) / 2
		if mid >= 1 && mid < len(seg)-1 {
			pt.StrokePolyline(seg[:mid+1], 2.3, cyan)
			pt.StrokePolyline(seg[mid:], 2.3, violet)
		} else {
			pt.StrokePolyline(seg, 2.3, cyan)
		}
		seg = seg[:0]
	}

	maxS := float64(clamp01(progress))
	for i := 0; i <= steps; i++ {
		s := (float64(i) / float64(steps)) * maxS
		u := slerpUnitVec(a, b, s)
		alt := 1.0 + lift*math.Sin(math.Pi*s)
		pr := projectUnitVec(pose, u, alt)
		if pr.z > -0.08 {
			seg = append(seg, [2]float32{pr.x, pr.y})
		} else {
			flush()
		}
	}
	flush()

	// 延展阶段在弧线前端显示能量光头；完全连接后沿整条弧线循环发射脉冲光点。
	pulseT := maxS
	if maxS >= 0.99 {
		pulseT = math.Mod(elapsedSec*0.42+phase, 1.0)
		if pulseT < 0 {
			pulseT += 1.0
		}
	}
	pu := slerpUnitVec(a, b, pulseT)
	pAlt := 1.0 + lift*math.Sin(math.Pi*pulseT)
	pp := projectUnitVec(pose, pu, pAlt)
	if pp.z > 0.02 {
		haloCol := mygoui.RGBA(34, 211, 238, 0.46)
		coreCol := mygoui.RGBA(240, 253, 255, 0.98)
		if !dark {
			haloCol = mygoui.RGBA(14, 165, 233, 0.38)
			coreCol = mygoui.RGBA(2, 132, 199, 0.98)
		}
		pt.FillPath((&mygoui.Path{}).Circle(pp.x, pp.y, 6.8), haloCol)
		pt.FillPath((&mygoui.Path{}).Circle(pp.x, pp.y, 3.0), coreCol)
	}
}

// drawEarthMarker 在地球表面对应经纬度绘制节点光点、光晕与胶囊标签。
func drawEarthMarker(
	pt *mygoui.Painter, pose earthPose, m earthNodeMarker,
	isOrigin, dark bool,
) {
	u := geoToUnitVec(m.lat, m.lon)
	pr := projectUnitVec(pose, u, 1.004)
	if pr.z <= 0.04 {
		return
	}
	// 靠近星球边缘时柔和淡出。
	vis := float32(math.Min(1.0, (pr.z-0.04)/0.28))

	var coreCol, haloCol mygoui.Color
	coreR := float32(2.0)
	haloR := float32(4.4)

	switch {
	case isOrigin:
		// 1. 当前 IP 所在地：温暖琥珀金色光点。
		coreCol = mygoui.RGBA(250, 204, 21, 0.98*vis)
		haloCol = mygoui.RGBA(250, 204, 21, 0.34*vis)
		if !dark {
			coreCol = mygoui.RGBA(217, 119, 6, 0.96*vis)
			haloCol = mygoui.RGBA(245, 158, 11, 0.28*vis)
		}
		coreR = 3.6
		haloR = 9.0
	case m.active || m.isExit:
		// 2. 当前选中的代理节点：大号电光青/白芯双环光点。
		coreCol = mygoui.RGBA(34, 211, 238, 0.98*vis)
		haloCol = mygoui.RGBA(168, 85, 247, 0.40*vis)
		if !dark {
			coreCol = mygoui.RGBA(2, 132, 199, 0.98*vis)
			haloCol = mygoui.RGBA(124, 58, 237, 0.28*vis)
		}
		coreR = 4.6
		haloR = 13.0
	default:
		// 3. 其余未选中节点：淡雅冷灰紫次级光点，与选中的电光青和本机琥珀金明显区分。
		coreCol = mygoui.RGBA(148, 163, 204, 0.56*vis)
		haloCol = mygoui.RGBA(148, 163, 204, 0.16*vis)
		if !dark {
			coreCol = mygoui.RGBA(100, 116, 139, 0.48*vis)
			haloCol = mygoui.RGBA(100, 116, 139, 0.14*vis)
		}
		coreR = 1.9
		haloR = 4.2
	}

	pt.FillPath((&mygoui.Path{}).Circle(pr.x, pr.y, haloR), haloCol)
	if isOrigin {
		pt.StrokePath((&mygoui.Path{}).Circle(pr.x, pr.y, haloR*0.80), 1.0, coreCol.Alpha(0.58*vis))
	} else if m.active || m.isExit {
		pt.StrokePath((&mygoui.Path{}).Circle(pr.x, pr.y, haloR*0.86), 1.2, coreCol.Alpha(0.68*vis))
	}
	pt.FillPath((&mygoui.Path{}).Circle(pr.x, pr.y, coreR), coreCol)
	if m.active || m.isExit {
		pt.FillPath((&mygoui.Path{}).Circle(pr.x, pr.y, coreR*0.46), mygoui.RGBA(240, 253, 255, 0.96*vis))
	}

	// 仅为本机起点与当前选中代理节点显示胶囊标签，其余地区仅保留淡色次级光点。
	if m.label == "" || pr.z < 0.18 || (!isOrigin && !m.active && !m.isExit) {
		return
	}

	fontSize := float32(9.5)
	if isOrigin || m.active || m.isExit {
		fontSize = 10.5
	}
	tw, th := pt.MeasureText(140, mygoui.Span{Text: m.label, Size: fontSize})
	padX, padY := float32(6), float32(2.5)
	pillW := tw + padX*2
	pillH := th + padY*2
	px := pr.x + haloR + 3
	py := pr.y - pillH*0.5

	pillBg := mygoui.RGBA(10, 16, 32, 0.72*vis)
	pillBorder := coreCol.Alpha(0.45 * vis)
	textCol := mygoui.RGBA(240, 249, 255, 0.94*vis)
	if !dark {
		pillBg = mygoui.RGBA(255, 255, 255, 0.82*vis)
		textCol = mygoui.RGBA(15, 23, 42, 0.92*vis)
	}
	box := mygoui.Rect{X: px, Y: py, W: pillW, H: pillH}
	pt.Fill(box, pillBg, pillH*0.5)
	pt.Stroke(box, pillBorder, pillH*0.5, 0.8)
	pt.Text(px+padX, py+padY, m.label, fontSize, textCol)
}
