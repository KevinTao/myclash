package ui

import (
	"math"
	"slices"
	"strings"

	mygoui "github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/shader"

	"github.com/myclash/myclash/internal/app"
)

// geoCoord 表示一个地理坐标点（十进制度，北纬/东经为正）。
type geoCoord struct {
	key   string
	label string
	lat   float64
	lon   float64
}

// marker 把地点转换为地球叠加层可以绘制的标点。
func (c geoCoord) marker() earthNodeMarker {
	return earthNodeMarker{key: c.key, label: c.label, lat: c.lat, lon: c.lon}
}

// earthNodeMarker 是地球表面上的一个聚合节点或 IP 标点。
type earthNodeMarker struct {
	key    string
	label  string
	lat    float64
	lon    float64
	active bool
	relay  bool
}

// earthGeoScene 描述当前帧的本机位置、代理航段与地区标点。
type earthGeoScene struct {
	origin    earthNodeMarker
	hasOrig   bool
	hasActive bool
	activeKey string
	activeLon float64
	nodes     []earthNodeMarker
	route     []earthNodeMarker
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

// resolveEarthRoute 顺着策略组选择和 dialer-proxy 自出口向前追踪，再按连接顺序返回。
func (c *earthGeoCache) resolveEarthRoute(
	mode, preferredGroup, pendingNode string, nodes map[string]app.ProxyRouteNode,
) []earthNodeMarker {
	if strings.EqualFold(mode, "direct") {
		return nil
	}
	name := c.routeGroup(mode, preferredGroup)
	var route []earthNodeMarker
	visited := make(map[string]bool)
	for name != "" {
		if visited[name] {
			return nil
		}
		visited[name] = true
		if group, ok := c.groups[name]; ok {
			name = group.Now
			if group.Name == preferredGroup && pendingNode != "" {
				name = pendingNode
			}
			if name == "" && len(route) > 0 {
				route = append(route, earthNodeMarker{})
			}
			continue
		}
		node, ok := nodes[name]
		if !ok {
			switch name {
			case "DIRECT", "COMPATIBLE":
				// 直连表示链路到达本机。
			default:
				// 无法解析的跳点保留为航线断点。
				route = append(route, earthNodeMarker{})
			}
			break
		}
		marker := earthNodeMarker{}
		geoName := node.GeoName
		if geoName == "" {
			geoName = name
		}
		if c, ok := resolveNodeGeo(app.NodeView{Name: geoName, Region: node.Region}); ok {
			marker = c.marker()
			marker.active = len(route) == 0
			marker.relay = !marker.active
		}
		route = append(route, marker)
		name = node.DialerProxy
	}
	slices.Reverse(route)
	return route
}

// earthGeoCache 缓存从不可变策略组快照派生的索引与地区标点。
// 路由还取决于当前接管模式、节点选择和本机位置，每次读最新快照。
type earthGeoCache struct {
	source        []app.GroupView
	groups        map[string]app.GroupView
	firstGroup    string
	regions       []earthNodeMarker
	fallbackNodes map[string]app.ProxyRouteNode
}

// routeGroup 按当前分流模式与首页首选组解析用于绘制航线的策略组名。
func (c *earthGeoCache) routeGroup(mode, preferred string) string {
	if _, ok := c.groups["GLOBAL"]; ok && strings.EqualFold(mode, "global") {
		return "GLOBAL"
	}
	if _, ok := c.groups[preferred]; ok {
		return preferred
	}
	return c.firstGroup
}

// index 缓存当前策略组切片的地区标点与节点索引，避免每帧重复解析。
func (c *earthGeoCache) index(groups []app.GroupView) {
	if len(c.source) == len(groups) && (len(groups) == 0 || &c.source[0] == &groups[0]) {
		return
	}
	*c = earthGeoCache{source: groups, groups: make(map[string]app.GroupView, len(groups))}
	seen := make(map[string]bool)
	for _, group := range groups {
		c.groups[group.Name] = group
		if c.firstGroup == "" && group.Now != "" {
			c.firstGroup = group.Name
		}
		for _, node := range group.Nodes {
			if node.GroupType != "" {
				continue
			}
			if coord, ok := resolveNodeGeo(node); ok && !seen[coord.key] {
				seen[coord.key] = true
				c.regions = append(c.regions, coord.marker())
			}
		}
	}
}

// collectEarthGeoScene 从快照提取本机位置、地区标点及代理航线。
func (c *earthGeoCache) collectEarthGeoScene(
	snap app.Snapshot, preferredGroup, pendingNode string,
) earthGeoScene {
	c.index(snap.Proxies.Groups)
	var scene earthGeoScene
	if snap.NetDiag.HasLocalGeo {
		label := snap.NetDiag.LocalLocation
		if label == "" {
			label = "本机"
		}
		scene.origin = earthNodeMarker{
			key: "ORIGIN", label: label, lat: snap.NetDiag.LocalLat, lon: snap.NetDiag.LocalLon,
		}
		scene.hasOrig = true
	}

	nodes := c.routeNodes(snap.Proxies.RouteNodes)
	scene.route = c.resolveEarthRoute(snap.Run.Mode, preferredGroup, pendingNode, nodes)
	scene.attachMarkers(c.regions)
	return scene
}

// routeNodes 回退到策略组成员，供缺少独立路由索引的测试与预览使用。
func (c *earthGeoCache) routeNodes(
	nodes map[string]app.ProxyRouteNode,
) map[string]app.ProxyRouteNode {
	if nodes != nil || len(c.source) == 0 {
		return nodes
	}
	if c.fallbackNodes == nil {
		c.fallbackNodes = make(map[string]app.ProxyRouteNode)
		for _, group := range c.source {
			for _, node := range group.Nodes {
				if node.GroupType == "" {
					c.fallbackNodes[node.Name] = app.ProxyRouteNode{Region: node.Region}
				}
			}
		}
	}
	return c.fallbackNodes
}

// attachMarkers 用航线标点替换同地区的普通标点。
func (scene *earthGeoScene) attachMarkers(regions []earthNodeMarker) {
	if len(scene.route) == 0 {
		scene.nodes = regions
		return
	}
	onRoute := make(map[string]earthNodeMarker, len(scene.route))
	for _, node := range scene.route {
		if node.key != "" {
			onRoute[node.key] = node
		}
		if node.active {
			scene.hasActive = true
			scene.activeKey = node.key
			scene.activeLon = node.lon
		}
	}

	scene.nodes = make([]earthNodeMarker, 0, len(regions)+len(onRoute))
	for _, node := range regions {
		if _, ok := onRoute[node.key]; !ok {
			scene.nodes = append(scene.nodes, node)
		}
	}
	for _, node := range scene.route {
		if node.key != "" && onRoute[node.key] == node {
			scene.nodes = append(scene.nodes, node)
			delete(onRoute, node.key)
		}
	}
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

// earthProjection 在一帧中共享着色器和所有航线采样点的旋转系数。
type earthProjection struct {
	earthPose
	sy, cy, sp, cp float64
}

// newEarthProjection 预计算当前地球姿态的三角函数旋转系数。
func newEarthProjection(pose earthPose) earthProjection {
	sy, cy := math.Sincos(float64(pose.yaw))
	sp, cp := math.Sincos(float64(pose.pitch))
	return earthProjection{earthPose: pose, sy: sy, cy: cy, sp: sp, cp: cp}
}

// toCamera 将世界单位球面向量旋转到当前镜头空间（X 向右、Y 向上、Z 朝向观察者）。
func (p earthProjection) toCamera(v vec3d) vec3d {
	// Ry(-Yaw)
	x1 := v.x*p.cy - v.z*p.sy
	z1 := v.x*p.sy + v.z*p.cy
	// Rx(-Pitch)
	return vec3d{
		x: x1,
		y: v.y*p.cp + z1*p.sp,
		z: -v.y*p.sp + z1*p.cp,
	}
}

// fromCamera 将镜头空间单位向量旋回世界球面坐标，与 toCamera 严格互逆。
func (p earthProjection) fromCamera(c vec3d) vec3d {
	// Rx(+Pitch)
	y1 := c.y*p.cp - c.z*p.sp
	z1 := c.y*p.sp + c.z*p.cp
	// Ry(+Yaw)
	return vec3d{
		x: c.x*p.cy + z1*p.sy,
		y: y1,
		z: -c.x*p.sy + z1*p.cy,
	}
}

// project 使用与 earthShaderSrc 互逆的旋转矩阵把单位球面点投影到屏幕。
func (p earthProjection) project(v vec3d, alt float64) projectedPoint {
	c := p.toCamera(v)
	r := float64(p.radius) * alt
	return projectedPoint{
		x: p.centerX + float32(c.x*r),
		y: p.centerY - float32(c.y*r),
		z: c.z,
	}
}

// earthRouteArc 是相邻跳点之间抬升至球面上方的大圆弧。
type earthRouteArc struct {
	start   vec3d
	tangent vec3d
	angle   float64
	lift    float64
}

// newEarthRouteArc 为两个不同的球面坐标计算大圆弧及最高抬升量。
func newEarthRouteArc(a, b vec3d) (earthRouteArc, bool) {
	dot := a.x*b.x + a.y*b.y + a.z*b.z
	tangent := vec3d{b.x - dot*a.x, b.y - dot*a.y, b.z - dot*a.z}
	length := math.Sqrt(tangent.x*tangent.x + tangent.y*tangent.y + tangent.z*tangent.z)
	if length < 1e-8 {
		if dot >= 0 {
			return earthRouteArc{}, false
		}
		// 对跖点间有多条等长路径，选取固定的正交方向。
		tangent = vec3d{-a.z, 0, a.x}
		length = math.Hypot(tangent.x, tangent.z)
		if length < 1e-8 {
			tangent, length = vec3d{x: 1}, 1
		}
	}
	angle := math.Atan2(length, dot)
	if dot < -1+1e-15 {
		angle = math.Pi
	}
	return earthRouteArc{
		start: a, tangent: vec3d{tangent.x / length, tangent.y / length, tangent.z / length},
		angle: angle, lift: min(0.22, angle*0.22),
	}, true
}

// project 把弧线指定进度的空间点投影到窗口坐标。
func (arc earthRouteArc) project(projection earthProjection, progress float64) projectedPoint {
	sin, cos := math.Sincos(arc.angle * progress)
	point := vec3d{
		x: arc.start.x*cos + arc.tangent.x*sin,
		y: arc.start.y*cos + arc.tangent.y*sin,
		z: arc.start.z*cos + arc.tangent.z*sin,
	}
	return projection.project(point, 1+arc.lift*math.Sin(math.Pi*progress))
}

// earthRouteLayout 保存当前帧航线各跳点与弧段的最终球面位置。
// 地平线模式下若跨洋航线或窄窗口超出可视弧段，会将各跳点沿地平线弧面自适应压缩，
// 保持地球半径不变的同时完整呈现所有节点和连线。
type earthRouteLayout struct {
	originVec vec3d
	hasOrig   bool
	hopVecs   []vec3d
	nodeVecs  map[string]vec3d
	arcs      []earthRouteArc
}

// resolveHorizonRouteLayout 计算当前帧航线节点与弧段的展示球面坐标。
func resolveHorizonRouteLayout(
	r mygoui.Rect, projection earthProjection, scene earthGeoScene, connect float32,
) earthRouteLayout {
	layout := earthRouteLayout{
		hasOrig:  scene.hasOrig,
		hopVecs:  make([]vec3d, len(scene.route)),
		nodeVecs: make(map[string]vec3d, len(scene.route)),
	}
	type routePoint struct {
		isOrigin bool
		hopIndex int
		key      string
		realVec  vec3d
		az, el   float64
	}
	points := make([]routePoint, 0, len(scene.route)+1)
	if scene.hasOrig {
		v := geoToUnitVec(scene.origin.lat, scene.origin.lon)
		layout.originVec = v
		points = append(points, routePoint{isOrigin: true, key: scene.origin.key, realVec: v})
	}
	for i, hop := range scene.route {
		if hop.key == "" {
			continue
		}
		v := geoToUnitVec(hop.lat, hop.lon)
		layout.hopVecs[i] = v
		layout.nodeVecs[hop.key] = v
		points = append(points, routePoint{hopIndex: i, key: hop.key, realVec: v})
	}

	t := float64(clamp01(connect))
	if t > 0.001 && projection.radius >= 20 && len(points) > 0 {
		const deg = math.Pi / 180
		const maxFrontAz = 68 * deg

		marginX := max(52.0, float64(r.W)*0.12)
		// 切页时球心会偏离窗口中线，按较近的边缘留出标点空间。
		centerX := float64(projection.centerX - r.X)
		halfVisibleWidth := min(centerX, float64(r.W)-centerX)
		maxSafeX := max(0.08, (halfVisibleWidth-marginX)/float64(projection.radius))

		elHigh := 74 * deg
		elLow := 52 * deg
		if minNy := (float64(projection.centerY) - float64(r.Y+r.H*0.72)) / float64(projection.radius); minNy > math.Sin(elLow) {
			elLow = math.Asin(min(0.90, minNy))
		}
		if elLow > elHigh-4*deg {
			elLow = elHigh - 4*deg
		}

		minEl, maxEl := math.Pi, -math.Pi
		for i := range points {
			c := projection.toCamera(points[i].realVec)
			points[i].az = math.Atan2(c.x, c.z)
			points[i].el = math.Asin(max(-1.0, min(1.0, c.y)))
			minEl = min(minEl, points[i].el)
			maxEl = max(maxEl, points[i].el)
		}

		remapEl := minEl < elLow || maxEl > elHigh
		remappedEls := make([]float64, len(points))
		for i, pt := range points {
			el := pt.el
			if remapEl {
				if maxEl-minEl < 1e-4 {
					el = max(elLow, min(elHigh, el))
				} else {
					el = elLow + (el-minEl)/(maxEl-minEl)*(elHigh-elLow)
				}
			}
			remappedEls[i] = el
		}

		azScale := 1.0
		for i, pt := range points {
			absAz := math.Abs(pt.az)
			if absAz < 1e-6 {
				continue
			}
			cosEl := max(0.08, math.Cos(remappedEls[i]))
			limitAz := maxFrontAz
			if maxSafeX < cosEl {
				limitAz = min(limitAz, math.Asin(maxSafeX/cosEl))
			}
			if absAz > limitAz {
				azScale = min(azScale, limitAz/absAz)
			}
		}

		if remapEl || azScale < 1.0 {
			for i, pt := range points {
				az := pt.az * azScale
				el := remappedEls[i]
				cosEl := math.Cos(el)
				compressed := projection.fromCamera(vec3d{
					x: cosEl * math.Sin(az),
					y: math.Sin(el),
					z: cosEl * math.Cos(az),
				})
				v := compressed
				if t < 0.999 {
					bx := pt.realVec.x*(1-t) + compressed.x*t
					by := pt.realVec.y*(1-t) + compressed.y*t
					bz := pt.realVec.z*(1-t) + compressed.z*t
					if n := math.Sqrt(bx*bx + by*by + bz*bz); n > 1e-8 {
						v = vec3d{x: bx / n, y: by / n, z: bz / n}
					}
				}
				if pt.isOrigin {
					layout.originVec = v
				} else {
					layout.hopVecs[pt.hopIndex] = v
					layout.nodeVecs[pt.key] = v
				}
			}
		}
	}

	// 按相邻有效跳点生成最终弧段，并限制最大抬升高度避免弧顶超出窗口顶部。
	prevKey := ""
	var prevVec vec3d
	if layout.hasOrig {
		prevKey = scene.origin.key
		prevVec = layout.originVec
	}
	for i, hop := range scene.route {
		if prevKey != "" && hop.key != "" {
			if arc, ok := newEarthRouteArc(prevVec, layout.hopVecs[i]); ok {
				if projection.radius >= 20 {
					sinHalf, cosHalf := math.Sincos(arc.angle * 0.5)
					midPt := vec3d{
						x: arc.start.x*cosHalf + arc.tangent.x*sinHalf,
						y: arc.start.y*cosHalf + arc.tangent.y*sinHalf,
						z: arc.start.z*cosHalf + arc.tangent.z*sinHalf,
					}
					if nyMid := projection.toCamera(midPt).y; nyMid > 0.05 {
						maxAlt := (float64(projection.centerY) - float64(r.Y+18)) / (nyMid * float64(projection.radius))
						if maxAlt > 1 {
							arc.lift = min(arc.lift, maxAlt-1)
						} else {
							arc.lift = 0
						}
					}
				}
				layout.arcs = append(layout.arcs, arc)
			}
		}
		prevKey = hop.key
		prevVec = layout.hopVecs[i]
	}
	return layout
}

// drawEarthGeoOverlay 依次绘制航线、次级地点与沿途标点，远端标点随地球层一起淡出。
func drawEarthGeoOverlay(
	pt *mygoui.Painter, r mygoui.Rect, projection earthProjection, scene earthGeoScene,
	connect, opacity float32,
) {
	if projection.radius < 20 {
		return
	}
	var layout earthRouteLayout
	if connect > 0 {
		layout = resolveHorizonRouteLayout(r, projection, scene, connect)
	} else if scene.hasOrig {
		layout.originVec = geoToUnitVec(scene.origin.lat, scene.origin.lon)
	}
	pt.Clip(r, 0, func() {
		progress := clamp01((connect - 0.04) / 0.88)
		for i, arc := range layout.arcs {
			legProgress := clamp01(progress*float32(len(layout.arcs)) - float32(i))
			startPad := float32(12)
			if i == 0 {
				startPad = 14
			}
			endPad := float32(12)
			if i == len(layout.arcs)-1 {
				endPad = 15
			}
			drawEarthArc(pt, projection, arc, legProgress, connect, startPad, endPad)
		}
		for _, node := range scene.nodes {
			if !node.active && !node.relay {
				u := geoToUnitVec(node.lat, node.lon)
				drawEarthMarker(pt, r, projection, node, u, false, 0, opacity)
			}
		}
		for _, node := range scene.nodes {
			if node.active || node.relay {
				u, ok := layout.nodeVecs[node.key]
				if !ok {
					u = geoToUnitVec(node.lat, node.lon)
				}
				drawEarthMarker(pt, r, projection, node, u, false, connect, opacity)
			}
		}
		if scene.hasOrig {
			drawEarthMarker(pt, r, projection, scene.origin, layout.originVec, true, connect, opacity)
		}
	})
}

// earthArcInFront 判断抬升后的航段采样点是否被地球遮挡。
func earthArcInFront(pose earthPose, p projectedPoint) bool {
	dx, dy := p.x-pose.centerX, p.y-pose.centerY
	return p.z >= 0 || dx*dx+dy*dy >= pose.radius*pose.radius
}

// earthLightTipShader 复用 goglass/internal/light 的高斯光晕公式，用于弧线光斑。
var earthLightTipShader = shader.MustCompile(`package main

var Center vec2
var Sigma float
var Tint vec4

func Fragment(dst vec4, pos vec2) vec4 {
	d := (pos - Center) / Sigma
	r2 := dot(d, d)
	halo := exp(-0.5*r2) * (1.0 - smoothstep(9.0, 16.0, r2))
	alpha := Tint.a * halo
	return vec4(Tint.rgb*alpha, alpha)
}
`)

// drawEarthLightPolyline 按 goglass/internal/light 的 Glow 算法绘制弧线：
// 6 层源覆盖补偿的高斯泛光 + 亮色线体 + 白热光芯，并遵循系统减少透明度/高对比度设置。
func drawEarthLightPolyline(pt *mygoui.Painter, segment [][2]float32, width float32, col mygoui.Color, intensity float32) {
	if len(segment) < 2 || intensity <= 0.004 {
		return
	}
	if scale := pt.Scale(); scale > 0 {
		width = max(width, 1/scale)
	}
	reduceTrans := pt.Preferences().ReduceTransparency || pt.Preferences().HighContrast
	if !reduceTrans {
		const bloomWidthScale float32 = 1.6
		sigma := width * bloomWidthScale
		peak := min(float32(1), 0.28*intensity) * float32(col.A) / 255
		var previous float32
		for i := 6; i > 0; i-- {
			distance := float32(i) * 0.5
			alpha := peak * float32(math.Exp(-0.5*float64(distance*distance)))
			if alpha > previous && previous < 1 {
				pt.StrokePolyline(segment, width+2*sigma*distance, col.Alpha((alpha-previous)/(1-previous)))
				previous = alpha
			}
		}
	}
	baseAlpha := float32(col.A) / 255
	pt.StrokePolyline(segment, width, col.Alpha(min(float32(1), 0.92*intensity)*baseAlpha))
	core := col.Mix(mygoui.RGB(255, 255, 255), 0.52)
	pt.StrokePolyline(segment, max(0.8, width*0.36), core.Alpha(min(float32(1), 0.80*intensity)*baseAlpha))
}

// drawEarthLightTipFlare 按 goglass/internal/light 的 DrawTipFlare 绘制高斯光晕与白热亮点。
func drawEarthLightTipFlare(pt *mygoui.Painter, x, y, width float32, col mygoui.Color, intensity float32) {
	if intensity <= 0.004 {
		return
	}
	reduceTrans := pt.Preferences().ReduceTransparency || pt.Preferences().HighContrast
	baseAlpha := float32(col.A) / 255
	if !reduceTrans {
		outerRadius := max(float32(12), width*4.5)
		sigma := max(float32(0.5), outerRadius*0.28)
		pad := 4 * sigma
		box := mygoui.Rect{X: x - pad, Y: y - pad, W: 2 * pad, H: 2 * pad}
		tint := col.Alpha(min(float32(1), 0.52*min(intensity, 2)) * baseAlpha)
		earthLightTipShader.Draw(pt, box, shader.Options{
			Uniforms: map[string]any{
				"Center": [2]float32{pad, pad},
				"Sigma":  sigma,
				"Tint":   tint,
			},
		})
	}
	dotR := max(float32(1.3), width*0.42)
	core := col.Mix(mygoui.RGB(255, 255, 255), 0.78)
	pt.Fill(mygoui.Rect{X: x - dotR, Y: y - dotR, W: 2 * dotR, H: 2 * dotR}, core.Alpha(min(float32(1), 0.96*intensity)*baseAlpha), dotR)
}

// earthArcSample 记录投影到屏幕后的单个弧线采样点及其遮挡可见性。
type earthArcSample struct {
	x, y  float32
	front bool
}

// sliceEarthArcByDistance 按屏幕像素弧长从完整投影折线中截取 [dStart, dEnd] 子段，
// 使弧线起止点自然停在起终点圆环外侧，避免与地点光环重叠。
func sliceEarthArcByDistance(
	samples []earthArcSample, cumLen []float32, dStart, dEnd float32,
) []earthArcSample {
	if len(samples) < 2 || dEnd <= dStart {
		return nil
	}
	interpAt := func(dist float32) (earthArcSample, int) {
		for i := 1; i < len(cumLen); i++ {
			if cumLen[i] >= dist {
				segLen := cumLen[i] - cumLen[i-1]
				t := float32(0)
				if segLen > 1e-4 {
					t = clamp01((dist - cumLen[i-1]) / segLen)
				}
				a, b := samples[i-1], samples[i]
				return earthArcSample{
					x:     lerp32(a.x, b.x, t),
					y:     lerp32(a.y, b.y, t),
					front: a.front && b.front,
				}, i
			}
		}
		return samples[len(samples)-1], len(samples) - 1
	}

	startPt, startIdx := interpAt(dStart)
	endPt, endIdx := interpAt(dEnd)
	out := make([]earthArcSample, 0, max(2, endIdx-startIdx+2))
	out = append(out, startPt)
	for i := startIdx; i < endIdx; i++ {
		if cumLen[i] > dStart && cumLen[i] < dEnd {
			out = append(out, samples[i])
		}
	}
	out = append(out, endPt)
	return out
}

// drawEarthArc 使用 goglass light 高斯泛光、白热光芯与尖端光斑绘制本地到代理地区的弧线，
// 并在起终点按屏幕距离留白（startPad / endPad），避免与地点圆环重叠。
func drawEarthArc(
	pt *mygoui.Painter, projection earthProjection, arc earthRouteArc,
	progress, connect, startPad, endPad float32,
) {
	if progress <= 0.01 {
		return
	}
	const (
		steps    = 48
		arcWidth = float32(2.4)
	)
	var samples [steps + 1]earthArcSample
	var cumLen [steps + 1]float32
	for i := range samples {
		p := arc.project(projection, float64(i)/steps)
		samples[i] = earthArcSample{
			x:     p.x,
			y:     p.y,
			front: earthArcInFront(projection.earthPose, p),
		}
		if i > 0 {
			dx := samples[i].x - samples[i-1].x
			dy := samples[i].y - samples[i-1].y
			cumLen[i] = cumLen[i-1] + float32(math.Hypot(float64(dx), float64(dy)))
		}
	}
	totalLen := cumLen[steps]
	usableLen := totalLen - startPad - endPad
	if usableLen <= 4 {
		return
	}
	dEnd := startPad + usableLen*clamp01(progress)
	trimmed := sliceEarthArcByDistance(samples[:], cumLen[:], startPad, dEnd)
	if len(trimmed) < 2 {
		return
	}

	alpha := clamp01(connect * 1.3)
	glow := mygoui.RGBA(61, 182, 255, alpha)
	pts := make([][2]float32, len(trimmed))
	for i, s := range trimmed {
		pts[i] = [2]float32{s.x, s.y}
	}
	flush := func(first, last int, front bool) {
		if last <= first {
			return
		}
		segment := pts[first : last+1]
		if front {
			drawEarthLightPolyline(pt, segment, arcWidth, glow, 1.0)
		} else {
			pt.StrokePolyline(segment, 1.3, glow.Alpha(0.46*alpha))
		}
	}

	first := 0
	front := trimmed[0].front
	for i := 1; i < len(trimmed); i++ {
		if trimmed[i].front != front {
			flush(first, i, front)
			first, front = i, trimmed[i].front
		}
	}
	flush(first, len(trimmed)-1, front)

	tip := trimmed[len(trimmed)-1]
	if progress < 1 && tip.front {
		drawEarthLightTipFlare(pt, tip.x, tip.y, arcWidth, glow, 1.0)
	}
}

// drawEarthMarker 在地球表面对应位置绘制节点光点、光晕与胶囊标签。
func drawEarthMarker(
	pt *mygoui.Painter, r mygoui.Rect, projection earthProjection, m earthNodeMarker, u vec3d,
	isOrigin bool, connect, opacity float32,
) {
	pr := projection.project(u, 1.004)
	isRelay := m.relay && connect > 0.1
	onRoute := connect > 0.1 && (isOrigin || m.active || isRelay)
	if pr.z <= 0.04 && !onRoute {
		return
	}
	vis := clamp01(float32((pr.z - 0.04) / 0.28))
	if onRoute {
		vis = max(0.60, vis)
	}
	vis *= opacity

	var coreCol, haloCol mygoui.Color
	coreR := float32(2.0)
	haloR := float32(4.4)

	switch {
	case isOrigin:
		// 1. 当前 IP 所在地：温暖琥珀金色光点。
		coreCol = mygoui.RGBA(250, 204, 21, 0.98*vis)
		haloCol = mygoui.RGBA(250, 204, 21, 0.34*vis)
		coreR = 3.6
		haloR = 9.0
	case m.active || isRelay:
		// 2. 当前选中的代理节点：大号电光青/白芯双环光点。
		coreCol = mygoui.RGBA(34, 211, 238, 0.98*vis)
		haloCol = mygoui.RGBA(55, 170, 255, 0.35*vis)
		coreR = 4
		haloR = 10
		if isRelay {
			coreR, haloR = 2.7, 7
		}
	default:
		// 3. 其余未选中节点：淡雅冷灰紫次级光点，与选中的电光青和本机琥珀金明显区分。
		coreCol = mygoui.RGBA(148, 163, 204, 0.56*vis)
		haloCol = mygoui.RGBA(148, 163, 204, 0.16*vis)
		coreR = 1.9
		haloR = 4.2
	}

	pt.FillPath((&mygoui.Path{}).Circle(pr.x, pr.y, haloR), haloCol)
	if isOrigin {
		pt.StrokePath((&mygoui.Path{}).Circle(pr.x, pr.y, haloR*0.80), 1.0, coreCol.Alpha(0.58*vis))
	} else if m.active || isRelay {
		pt.StrokePath((&mygoui.Path{}).Circle(pr.x, pr.y, haloR*0.86), 1.2, coreCol.Alpha(0.68*vis))
	}
	pt.FillPath((&mygoui.Path{}).Circle(pr.x, pr.y, coreR), coreCol)
	if m.active || isRelay {
		pt.FillPath((&mygoui.Path{}).Circle(pr.x, pr.y, coreR*0.46), mygoui.RGBA(240, 253, 255, 0.96*vis))
	}

	if m.label == "" || (!onRoute && pr.z < 0.18) || (!isOrigin && !m.active && !isRelay) {
		return
	}

	fontSize := float32(10.5)
	tw, th := pt.MeasureText(140, mygoui.Span{Text: m.label, Size: fontSize})
	padX, padY := float32(6), float32(2.5)
	pillW := tw + padX*2
	pillH := th + padY*2
	px := pr.x + haloR + 3
	py := pr.y - pillH*0.5
	if isOrigin {
		px = pr.x - haloR - 3 - pillW
	}
	px = max(r.X+8, min(r.X+r.W-pillW-8, px))
	py = max(r.Y+8, min(r.Y+r.H-pillH-8, py))

	pillBg := mygoui.RGBA(10, 16, 32, 0.72*vis)
	pillBorder := coreCol.Alpha(0.45 * vis)
	textCol := mygoui.RGBA(240, 249, 255, 0.94*vis)
	box := mygoui.Rect{X: px, Y: py, W: pillW, H: pillH}
	pt.Fill(box, pillBg, pillH*0.5)
	pt.Stroke(box, pillBorder, pillH*0.5, 0.8)
	pt.Text(px+padX, py+padY, m.label, fontSize, textCol)
}
