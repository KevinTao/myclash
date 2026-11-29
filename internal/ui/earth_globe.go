package ui

import (
	"math"
	"sync"
	"time"

	mygoui "github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/shader"

	"github.com/myclash/myclash/internal/ui/assets"
)

// earthShaderSrc 是 3D 地球 GPU 片段着色器（Kage 语法）：
// - 通过射线球体求交（Ray-Sphere）采样 NASA 白天/夜间经纬度贴图；
// - 支持自转（Yaw）、前滚（Pitch）、缩放与下移（Radius / CenterY）；
// - 支持待机态（Connect=0）到赛博地平线态（Connect=1）的连续过渡；
// - 支持深色（Dark=1）与浅色（Dark=0）双主题光照与大气散射。
const earthShaderSrc = `package main

var Time float
var Yaw float
var Pitch float
var Connect float
var Dark float
var CenterX float
var CenterY float
var Radius float

func hash21(p vec2) float {
	p = fract(p * vec2(123.34, 456.21))
	p += dot(p, p + 45.32)
	return fract(p.x * p.y)
}

func starField(pos vec2, t float) float {
	cell := floor(pos / 34.0)
	local := fract(pos / 34.0) - 0.5
	rnd := hash21(cell)
	if rnd < 0.86 {
		return 0.0
	}
	offset := vec2(hash21(cell+11.7)-0.5, hash21(cell+29.3)-0.5) * 0.65
	d := length(local - offset)
	twinkle := 0.65 + 0.35*sin(t*1.6 + rnd*40.0)
	return smoothstep(0.085, 0.0, d) * twinkle * (0.35 + 0.65*(rnd-0.86)/0.14)
}

func Fragment(dst vec4, pos vec2) vec4 {
	const pi = 3.14159265
	sz := rectSize()
	w := max(sz.x, 1.0)
	h := max(sz.y, 1.0)
	uv := vec2(pos.x/w, pos.y/h)

	// 深浅主题背景渐变（星空 / 浅空）。
	darkBgTop := vec3(0.020, 0.032, 0.075)
	darkBgBot := vec3(0.045, 0.070, 0.145)
	darkBg := mix(darkBgTop, darkBgBot, smoothstep(0.0, 1.0, uv.y))

	lightBgTop := vec3(0.935, 0.955, 0.988)
	lightBgBot := vec3(0.845, 0.895, 0.968)
	lightBg := mix(lightBgTop, lightBgBot, smoothstep(0.0, 1.0, uv.y))

	bg := mix(lightBg, darkBg, Dark)

	// 深色模式上方星空点缀。
	if Dark > 0.01 {
		stars := starField(pos, Time) * smoothstep(0.85, 0.05, uv.y)
		bg += vec3(0.70, 0.84, 1.0) * stars * 0.72 * Dark
	}

	// 计算当前像素相对球心的归一化坐标。
	rSafe := max(Radius, 1.0)
	p := vec2(pos.x-CenterX, pos.y-CenterY) / rSafe
	r2 := dot(p, p)
	dist := sqrt(r2)

	// 外层大气光晕（随 Connect 从宁静天蓝过渡到赛博青紫）。
	atmosOut := exp(-max(dist-1.0, 0.0) * mix(10.5, 16.0, Connect))
	// 顶部地平线方向更亮，底部渐隐。
	topBias := smoothstep(0.45, -0.85, p.y)
	cyanCol := vec3(0.04, 0.82, 0.98)
	violetCol := vec3(0.56, 0.30, 0.98)
	cyberTint := mix(cyanCol, violetCol, smoothstep(-0.65, 0.65, p.x))

	darkAtmosCol := mix(vec3(0.18, 0.54, 0.96), cyberTint, Connect)
	lightAtmosCol := mix(vec3(0.46, 0.72, 0.96), mix(vec3(0.08, 0.68, 0.94), vec3(0.54, 0.36, 0.96), smoothstep(-0.6, 0.6, p.x)), Connect)

	// 深色模式用加色大气辉光，浅色模式用柔和混合以免过曝泛白。
	darkAtmosStrength := 0.65 * mix(0.75, 1.15, Connect)
	bgDarkHalo := bg + darkAtmosCol*atmosOut*(0.35+0.65*topBias)*darkAtmosStrength
	bgLightHalo := mix(bg, lightAtmosCol, clamp(atmosOut*(0.35+0.65*topBias)*mix(0.28, 0.42, Connect), 0.0, 0.65))
	bg = mix(bgLightHalo, bgDarkHalo, Dark)

	if dist >= 1.006 {
		return vec4(clamp(bg, 0.0, 1.0), 1.0)
	}

	// 球面法线（屏幕 Y 向下，故世界 Y 取 -p.y）。
	nz := sqrt(max(0.0, 1.0-min(r2, 1.0)))
	n := vec3(p.x, -p.y, nz)

	// 先绕 X 轴前滚（Pitch），再绕 Y 轴自转（Yaw）。
	cp := cos(Pitch)
	sp := sin(Pitch)
	y1 := n.y*cp - n.z*sp
	z1 := n.y*sp + n.z*cp
	x1 := n.x

	cy := cos(Yaw)
	sy := sin(Yaw)
	x2 := x1*cy + z1*sy
	z2 := -x1*sy + z1*cy
	y2 := y1

	// 球面坐标 -> 经纬度贴图 UV。
	lat := asin(clamp(y2, -1.0, 1.0))
	lon := atan2(x2, z2)
	texU := fract(lon/(2.0*pi) + 0.5)
	texV := clamp(0.5-lat/pi, 0.002, 0.998)

	dayTex := image0Sample(vec2(texU, texV) * image0Size()).rgb
	nightTex := image1Sample(vec2(texU, texV) * image1Size()).rgb

	// 粗略区分海洋与陆地：Blue Marble 里海洋偏深蓝，陆地绿/黄/白更亮。
	dayLuma := dot(dayTex, vec3(0.299, 0.587, 0.114))
	landMask := smoothstep(0.11, 0.24, dayTex.g+dayTex.r*0.5-dayTex.b*0.45)

	// 柔和斜向主光 + 边缘菲涅尔散射。
	lightDir := normalize(vec3(-0.42, 0.56, 0.71))
	diff := clamp(dot(n, lightDir), 0.0, 1.0)
	fresnel := pow(1.0-clamp(nz, 0.0, 1.0), 2.8)

	// 城市灯火提取（从 Black Marble 夜间贴图）。
	cityGlow := smoothstep(0.16, 0.72, dot(nightTex, vec3(0.45, 0.40, 0.15)))

	// 赛博全息经纬网格（极细精致线条，仅在 Connect > 0 时浮现）。
	latLine := abs(fract(lat*12.0/pi+0.5) - 0.5)
	lonLine := abs(fract(lon*18.0/pi+0.5) - 0.5)
	poleFade := smoothstep(0.15, 0.55, cos(lat))
	gridLat := smoothstep(0.015, 0.0, latLine)
	gridLon := smoothstep(0.013, 0.0, lonLine) * poleFade
	grid := max(gridLat, gridLon) * Connect

	// 动态沿经度扫过的能量脉冲波。
	pulseWave := 0.55 + 0.45*sin(lon*3.0 - Time*1.5 + lat*1.2)

	// 直接采样内置卫星云层贴图（O(1) 纹理查询，极低开销），叠加缓慢独立漂移。
	cloudU := fract(texU + Time*0.0012)
	clouds := smoothstep(0.16, 0.88, image2Sample(vec2(cloudU, texV)*image2Size()).r)

	// --- 深色模式星球着色 ---
	darkOcean := vec3(0.032, 0.072, 0.160) * (0.45 + 0.55*diff)
	darkLand := mix(vec3(0.095, 0.180, 0.305), vec3(0.18, 0.32, 0.48), dayLuma) * (0.50 + 0.55*diff)
	darkBase := mix(darkOcean, darkLand, landMask)
	// 云层在暗色模式下呈现柔和大气漫射白蓝，并适度遮掩其下的城市灯光。
	darkCloudCol := mix(vec3(0.16, 0.25, 0.40), vec3(0.56, 0.70, 0.88), diff)
	darkCloudCyber := mix(darkCloudCol, cyberTint*0.55+vec3(0.28, 0.36, 0.48), Connect*0.50)
	darkBase = mix(darkBase, darkCloudCyber, clouds*mix(0.44, 0.30, Connect))

	// 待机态：克制的暖白城市微光（被厚云柔和遮罩）。
	cityVis := cityGlow * (1.0 - clouds*0.52)
	darkStandbyCity := vec3(0.96, 0.84, 0.62) * cityVis * 0.88
	// 赛博态：电光青与霓虹紫节点光网 + 陆地轮廓微亮 + 极细全息网格。
	darkCyberCity := cyberTint * cityVis * (1.35 + 0.65*pulseWave)
	darkCyberLand := cyberTint * landMask * 0.16 * (0.45 + 0.55*diff)
	darkCyberGrid := cyberTint * grid * (0.22 + 0.16*pulseWave)
	darkPlanet := darkBase + mix(darkStandbyCity, darkCyberCity, Connect) + darkCyberLand*Connect + darkCyberGrid
	darkPlanet += darkAtmosCol * fresnel * mix(0.65, 1.30, Connect)

	// --- 浅色模式星球着色（清透立体、白昼卫星云层、避免过曝）---
	lightOcean := mix(vec3(0.60, 0.77, 0.94), vec3(0.78, 0.89, 0.98), diff)
	lightLand := mix(vec3(0.45, 0.60, 0.77), vec3(0.66, 0.78, 0.89), dayLuma) * (0.76 + 0.24*diff)
	lightBase := mix(lightOcean, lightLand, landMask*0.88)
	// 白昼洁白云层覆盖。
	lightCloudCol := mix(vec3(0.88, 0.93, 0.99), vec3(0.99, 0.995, 1.0), diff)
	lightBase = mix(lightBase, lightCloudCol, clouds*mix(0.65, 0.46, Connect))

	lightCyberAccent := mix(vec3(0.02, 0.58, 0.92), vec3(0.48, 0.30, 0.94), smoothstep(-0.6, 0.6, p.x))
	lightPlanet := mix(lightBase, lightCyberAccent, clamp((cityVis*0.65+grid*0.32)*Connect, 0.0, 0.80))
	lightPlanet = mix(lightPlanet, lightAtmosCol, clamp(fresnel*mix(0.45, 0.72, Connect), 0.0, 0.85))

	planet := mix(lightPlanet, darkPlanet, Dark)

	// 球体边缘抗锯齿混合进外层大气背景。
	edgeAA := smoothstep(1.004, 0.992, dist)
	finalCol := mix(bg, planet, edgeAA)
	return vec4(clamp(finalCol, 0.0, 1.0), 1.0)
}
`

var (
	earthShaderOnce sync.Once
	earthShaderProg *shader.Shader
	earthUniforms   earthShaderUniforms
)

// earthShaderUniforms 缓存 3D 地球着色器的所有 Uniform 句柄。
type earthShaderUniforms struct {
	time    shader.Uniform
	yaw     shader.Uniform
	pitch   shader.Uniform
	connect shader.Uniform
	dark    shader.Uniform
	centerX shader.Uniform
	centerY shader.Uniform
	radius  shader.Uniform
}

// compiledEarthShader 惰性编译并缓存 3D 地球 GPU 片段着色器。
func compiledEarthShader() (*shader.Shader, earthShaderUniforms) {
	earthShaderOnce.Do(func() {
		prog, err := shader.Compile(earthShaderSrc)
		if err != nil {
			return
		}
		earthShaderProg = prog
		earthUniforms = earthShaderUniforms{
			time:    prog.Uniform("Time"),
			yaw:     prog.Uniform("Yaw"),
			pitch:   prog.Uniform("Pitch"),
			connect: prog.Uniform("Connect"),
			dark:    prog.Uniform("Dark"),
			centerX: prog.Uniform("CenterX"),
			centerY: prog.Uniform("CenterY"),
			radius:  prog.Uniform("Radius"),
		}
	})
	return earthShaderProg, earthUniforms
}

// earthPose 描述某一帧 3D 地球的几何与姿态参数。
type earthPose struct {
	centerX float32
	centerY float32
	radius  float32
	yaw     float32
	pitch   float32
}

// computeEarthPose 按窗口尺寸、连接动画进度（0..1）、运行时间与起始经度计算地球姿态：
// - connect=0（待机）：默认从当前 IP 所在经度正面朝向观察者开始极缓慢自转；
// - connect=1（已连接）：球体向前滚动（Pitch 增大）并大幅放大下沉，呈现宽阔地平线。
func computeEarthPose(r mygoui.Rect, connect float32, elapsedSec float64, originLonDeg float64) earthPose {
	c := clamp01(connect)
	minDim := min(r.W, r.H)
	maxDim := max(r.W, r.H)

	// 待机态：完整球体居中悬浮于窗口中央，占比较大以突出星球主体感。
	rStandby := minDim * 0.36
	cxStandby := r.X + r.W*0.50
	cyStandby := r.Y + r.H*0.49

	// 已连接态：居中并大幅放大为大弧度地平线，地平线顶点停在窗口约 30% 高度的视觉带。
	rHorizon := maxDim * 0.92
	cxHorizon := r.X + r.W*0.50
	cyHorizon := r.Y + r.H*0.30 + rHorizon

	radius := lerp32(rStandby, rHorizon, c)
	centerX := lerp32(cxStandby, cxHorizon, c)
	centerY := lerp32(cyStandby, cyHorizon, c)

	// 从当前 IP 所在经度正面开始缓慢自转（约 4.7 分钟一圈）；连接时伴随轻微偏航推进。
	baseYaw := float32(originLonDeg * math.Pi / 180.0)
	spinYaw := float32(math.Mod(elapsedSec*0.022, 2*math.Pi))
	yaw := baseYaw + spinYaw + c*0.28

	// 纬度前滚：待机微倾展示北半球亚欧大陆（负 Pitch 倾北极朝向观察者），
	// 连接时向前滚动（Pitch 增大）至地平线俯瞰视角。
	pitch := lerp32(-0.36, 0.28, c)

	return earthPose{
		centerX: centerX,
		centerY: centerY,
		radius:  radius,
		yaw:     yaw,
		pitch:   pitch,
	}
}

// lerp32 在 a 与 b 之间按比例 t 做线性插值。
func lerp32(a, b, t float32) float32 {
	return a + (b-a)*t
}

// clamp01 将浮点数截断到 [0, 1] 区间。
func clamp01(v float32) float32 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

// earthGlobeRenderer 持有单窗口的着色器 Uniform 缓冲区、自转状态与节点切换快速聚焦动画。
type earthGlobeRenderer struct {
	start        time.Time
	lastTime     time.Time
	curYaw       float64
	originLocked bool

	lastActiveKey string
	focusing      bool
	focusStart    time.Time
	focusFromYaw  float64
	focusToYaw    float64

	values *shader.Values
}

const (
	earthSpinRadPerSec = 0.022
	earthFocusDuration = 650 * time.Millisecond
)

// shortestAngleDelta 返回从 from 到 to 的最短有符号角位移，范围 [-π, π]。
func shortestAngleDelta(from, to float64) float64 {
	d := math.Mod(to-from+math.Pi, 2*math.Pi)
	if d < 0 {
		d += 2 * math.Pi
	}
	return d - math.Pi
}

// stepYaw 推进地球当前经度朝向：
// - 启动首帧从当前 IP 所在地经度开始缓慢自转；
// - 切换选中节点时沿最短球面路径在 650ms 内快速平滑转至新节点所在经度，随后恢复缓慢自转。
func (g *earthGlobeRenderer) stepYaw(now time.Time, geo earthGeoScene) (float32, bool) {
	if g.start.IsZero() {
		g.start = now
		g.lastTime = now
		initLon := 121.47
		if geo.hasOrig {
			initLon = geo.origin.lon
			g.originLocked = geo.originProbed
		}
		g.curYaw = initLon * math.Pi / 180.0
		g.lastActiveKey = geo.activeKey
		return float32(g.curYaw), false
	}

	// 首次拿到真实 IP 探测经度且尚未主动切过节点时，快速对齐到当前 IP 所在地。
	if !g.originLocked && geo.hasOrig && geo.originProbed {
		g.originLocked = true
		if !g.focusing {
			target := geo.origin.lon * math.Pi / 180.0
			g.focusFromYaw = g.curYaw
			g.focusToYaw = g.curYaw + shortestAngleDelta(g.curYaw, target)
			g.focusStart = now
			g.focusing = true
		}
	}

	// 检测到选中节点地区变化，立即启动最短路径快速旋转至目标节点经度。
	if geo.hasActive && geo.activeKey != "" && geo.activeKey != g.lastActiveKey {
		g.lastActiveKey = geo.activeKey
		target := geo.activeLon * math.Pi / 180.0
		g.focusFromYaw = g.curYaw
		g.focusToYaw = g.curYaw + shortestAngleDelta(g.curYaw, target)
		g.focusStart = now
		g.focusing = true
	}

	dt := now.Sub(g.lastTime).Seconds()
	if dt < 0 {
		dt = 0
	} else if dt > 0.25 {
		dt = 0.25
	}
	g.lastTime = now

	if g.focusing {
		u := now.Sub(g.focusStart).Seconds() / earthFocusDuration.Seconds()
		if u >= 1.0 {
			g.curYaw = g.focusToYaw
			g.focusing = false
		} else if u > 0 {
			// Cubic EaseOut：起步迅捷、落点平稳停靠在目标节点上。
			eased := 1.0 - math.Pow(1.0-u, 3)
			g.curYaw = g.focusFromYaw + (g.focusToYaw-g.focusFromYaw)*eased
		}
		return float32(g.curYaw), g.focusing
	}

	g.curYaw += dt * earthSpinRadPerSec
	return float32(g.curYaw), false
}

// draw 在矩形 r 内绘制 3D 地球背景及其上的 IP/中转节点与发光连线；
// 若着色器或贴图不可用返回 false 以回退静态底图。
func (g *earthGlobeRenderer) draw(
	pt *mygoui.Painter, r mygoui.Rect, dark bool, connect float32, animate bool, geo earthGeoScene,
) bool {
	prog, u := compiledEarthShader()
	dayBmp := assets.EarthDayBitmap()
	nightBmp := assets.EarthNightBitmap()
	cloudsBmp := assets.EarthCloudsBitmap()
	if prog == nil || dayBmp == nil || nightBmp == nil || cloudsBmp == nil {
		return false
	}

	now := pt.Now()
	yaw, focusing := g.stepYaw(now, geo)
	elapsed := now.Sub(g.start).Seconds()
	if elapsed < 0 {
		elapsed = 0
	}

	pose := computeEarthPose(r, connect, elapsed, 0)
	pose.yaw = yaw
	if g.values == nil {
		g.values = prog.NewValues()
	}

	darkVal := float32(0)
	if dark {
		darkVal = 1
	}

	g.values.
		Float(u.time, float32(elapsed)).
		Float(u.yaw, pose.yaw).
		Float(u.pitch, pose.pitch).
		Float(u.connect, clamp01(connect)).
		Float(u.dark, darkVal).
		Float(u.centerX, pose.centerX-r.X).
		Float(u.centerY, pose.centerY-r.Y).
		Float(u.radius, pose.radius)

	prog.Draw(pt, r, shader.Options{
		Values: g.values,
		Images: [4]*mygoui.Bitmap{dayBmp, nightBmp, cloudsBmp},
	})

	drawEarthGeoOverlay(pt, r, pose, geo, dark, connect, elapsed)

	if animate && pt.Accelerated() {
		if focusing || (connect > 0.001 && connect < 0.999) {
			pt.AnimationFrameRate(60)
		} else {
			pt.AnimationFrameRate(30)
		}
	}
	return true
}
