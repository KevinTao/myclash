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
// - 在同一球面上采样 NASA 地表、独立云层与夜间灯光；
// - 支持自转（Yaw）、前滚（Pitch）、缩放与下移（Radius / CenterY）；
// - 支持待机全球态（Connect=0）到连接地平线态（Connect=1）的连续过渡；
// - 地球左上方的太阳用预设色照亮地表、云层和大气。
const earthShaderSrc = `package main

var Time float
var Yaw vec2
var Pitch vec2
var Connect float
var SunColor vec3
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
	return (1.0-smoothstep(0.0, 0.085, d)) * twinkle * (0.35 + 0.65*(rnd-0.86)/0.14)
}

func Fragment(dst vec4, pos vec2) vec4 {
	const pi = 3.14159265
	size := rectSize()
	vertical := pos.y / max(size.y, 1.0)
	sky := smoothstep(0.0, 1.0, vertical)
	bg := mix(vec3(0.020, 0.032, 0.075), vec3(0.045, 0.070, 0.145), sky)
	if vertical < 0.85 {
		stars := starField(pos, Time) * (1.0-smoothstep(0.05, 0.85, vertical))
		bg += vec3(0.70, 0.84, 1.0) * stars * 0.72
	}

	// 计算当前像素相对球心的归一化坐标。
	rSafe := max(Radius, 1.0)
	p := vec2(pos.x-CenterX, pos.y-CenterY) / rSafe
	r2 := dot(p, p)
	dist := sqrt(r2)

	// 太阳从镜头左上方斜照，镜头前滚时逐渐转向逆光，让地平线仍可见暗面。
	sunDirection := normalize(mix(vec3(-0.54, 0.78, -0.13), vec3(-0.56, 0.50, -0.68), Connect))
	sunPos := vec2(max(CenterX-0.80*rSafe, size.x*0.40),
		CenterY-rSafe-size.y*mix(0.035, 0.15, Connect))
	sunSize := max(min(size.x, size.y)*0.015, 1.0)
	sunDist := length(pos-sunPos) / sunSize
	if sunDist < 12.0 {
		glow := exp(-sunDist*0.52)*0.58*(1.0-smoothstep(7.0, 12.0, sunDist))
		core := 1.0-smoothstep(0.38, 0.78, sunDist)
		bg = mix(bg, mix(SunColor, vec3(1.0), 0.30), glow)
		bg = mix(bg, mix(SunColor, vec3(1.0), 0.78), core)
	}

	// 向阳边缘散射预设光色，背光边缘保留微弱的蓝色环境光。
	outside := max(dist-1.0, 0.0)
	upperLimb := 1.0-smoothstep(-0.95, 0.50, p.y)
	shoulder := 0.58 + 0.42*upperLimb
	thinHalo := exp(-outside*mix(49.0, 78.0, Connect))
	broadHalo := exp(-outside*mix(12.0, 21.0, Connect))
	atmosBlue := mix(vec3(0.22, 0.56, 1.0), vec3(0.13, 0.62, 1.0), Connect)
	rimIncidence := dot(vec2(p.x, -p.y), sunDirection.xy)/max(dist, 1.0)
	rimLight := smoothstep(-0.12, 0.78, rimIncidence)
	rimStrength := shoulder*mix(0.16, 1.0, rimLight)
	halo := (thinHalo*0.74 + broadHalo*0.26)*rimStrength
	atmosColor := mix(atmosBlue, SunColor, 0.84*rimLight)
	bg += atmosColor*halo*mix(0.52, 0.88, Connect)
	// 外缘覆盖率在 1.003 处已经归零。
	if dist >= 1.003 {
		return vec4(clamp(bg, 0.0, 1.0), 1.0)
	}

	// 球面法线（屏幕 Y 向下，故世界 Y 取 -p.y）。
	nz := sqrt(max(0.0, 1.0-min(r2, 1.0)))
	n := vec3(p.x, -p.y, nz)

	// 先绕 X 轴前滚（Pitch），再绕 Y 轴自转（Yaw）。
	cp := Pitch.x
	sp := Pitch.y
	y1 := n.y*cp - n.z*sp
	z1 := n.y*sp + n.z*cp
	x1 := n.x

	cy := Yaw.x
	sy := Yaw.y
	x2 := x1*cy + z1*sy
	z2 := -x1*sy + z1*cy
	y2 := y1

	// 球面坐标 -> 经纬度贴图 UV。
	lat := asin(clamp(y2, -1.0, 1.0))
	lon := atan2(x2, z2)
	texU := fract(lon/(2.0*pi) + 0.5)
	texV := clamp(0.5-lat/pi, 0.002, 0.998)

	dayTex := image0Sample(vec2(texU, texV) * image0Size()).rgb

	// 云层独立缓慢漂移，纹理亮度保留薄云和风暴云带的细节。
	cloudU := fract(texU + Time*0.00036)
	cloudSample := image2Sample(vec2(cloudU, texV)*image2Size()).r
	clouds := smoothstep(0.10, 0.88, cloudSample)

	incidence := dot(n, sunDirection)
	daylight := smoothstep(-0.07, 0.58, incidence)
	night := 1.0-smoothstep(-0.23, 0.06, incidence)
	sunlight := mix(vec3(1.0), SunColor, 0.64)
	fresnel := pow(1.0-nz, 3.1)
	terrainLuma := dot(dayTex, vec3(0.24, 0.65, 0.11))

	// 待机保留海陆本色，地平线压低饱和度以突出云层与大气。
	naturalTerrain := dayTex*vec3(0.95, 1.06, 1.24) + vec3(0.025, 0.048, 0.091)
	horizonTerrain := mix(naturalTerrain, vec3(terrainLuma)*0.80 + vec3(0.035, 0.060, 0.095), 0.56)
	terrain := mix(naturalTerrain, horizonTerrain, Connect)
	terrainShade := terrain*(vec3(0.19, 0.23, 0.30)+sunlight*daylight*1.08) + SunColor*(daylight*0.09)
	cloudShade := mix(vec3(0.09, 0.13, 0.21), sunlight*0.99, daylight)
	planet := mix(terrainShade, cloudShade, clouds*mix(0.79, 0.85, Connect))
	planet += atmosColor*fresnel*rimStrength*mix(0.68, 1.08, Connect)

	// 城市灯是独立的暖色自发光，随晨昏渐隐，并受云层遮挡。
	if night > 0.0 {
		nightTex := image1Sample(vec2(texU, texV) * image1Size()).rgb
		city := smoothstep(0.10, 0.65, dot(nightTex, vec3(0.43, 0.42, 0.15)))
		city *= night*(1.0-clouds*0.92)
		planet += vec3(1.0, 0.73, 0.41)*city*0.88
	}
	edge := 1.0-smoothstep(0.995, 1.003, dist)
	return vec4(clamp(mix(bg, planet, edge), 0.0, 1.0), 1.0)
}
`

var (
	earthShaderOnce sync.Once
	earthShaderProg *shader.Shader
	earthUniforms   earthShaderUniforms
)

// earthShaderUniforms 缓存 3D 地球着色器的所有 Uniform 句柄。
type earthShaderUniforms struct {
	time     shader.Uniform
	yaw      shader.Uniform
	pitch    shader.Uniform
	connect  shader.Uniform
	sunColor shader.Uniform
	centerX  shader.Uniform
	centerY  shader.Uniform
	radius   shader.Uniform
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
			time:     prog.Uniform("Time"),
			yaw:      prog.Uniform("Yaw"),
			pitch:    prog.Uniform("Pitch"),
			connect:  prog.Uniform("Connect"),
			sunColor: prog.Uniform("SunColor"),
			centerX:  prog.Uniform("CenterX"),
			centerY:  prog.Uniform("CenterY"),
			radius:   prog.Uniform("Radius"),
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
// - connect=0（待机）：完整球体居中悬浮于窗口中央，从当前 IP 所在经度正面朝向观察者开始极缓慢自转；
// - connect=1（已连接）：球体向前滚动（Pitch 增大）并大幅放大下沉，呈现铺满窗口宽度的宽阔地平线。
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

// earthRouteCamera 按本机和沿途节点的中心方向计算地平线镜头的朝向。
func earthRouteCamera(geo earthGeoScene) (earthPose, bool) {
	var direction vec3d
	var anchor vec3d
	collect := func(node earthNodeMarker) {
		anchor = geoToUnitVec(node.lat, node.lon)
		direction.x += anchor.x
		direction.y += anchor.y
		direction.z += anchor.z
	}
	if geo.hasOrig {
		collect(geo.origin)
	}
	hasRoute := false
	for _, node := range geo.route {
		if node.key != "" {
			collect(node)
			hasRoute = true
		}
	}
	if !hasRoute {
		return earthPose{}, false
	}
	if math.Hypot(math.Hypot(direction.x, direction.z), direction.y) < 1e-6 {
		direction = anchor
	}

	lat := math.Atan2(direction.y, math.Hypot(direction.x, direction.z))
	const deg = math.Pi / 180
	cameraLat := max(-70*deg, min(60*deg, lat-62*deg))
	return earthPose{
		radius: 1,
		yaw:    float32(math.Atan2(direction.x, direction.z)),
		pitch:  float32(-cameraLat),
	}, true
}

// frameEarthRoute 将地平线镜头转向当前代理航线，同时保持完整地平线半径与顶点位置，
// 避免窗口缩小或跨洋长航线导致地球缩成小球而破坏地平线观感。
func frameEarthRoute(horizon earthPose, geo earthGeoScene) (earthPose, bool) {
	unitPose, ok := earthRouteCamera(geo)
	if !ok {
		return earthPose{}, false
	}
	horizon.yaw, horizon.pitch = unitPose.yaw, unitPose.pitch
	return horizon, true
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

	frameRect   mygoui.Rect
	frameFrom   earthPose
	frameTarget earthPose
	frameStart  time.Time

	values    *shader.Values
	gpuUpload earthTextureUpload
}

const (
	earthSpinRadPerSec         = 0.022
	earthAmbientFPS            = 30
	earthFocusDuration         = 650 * time.Millisecond
	earthSunTransitionDuration = 420 * time.Millisecond
	earthTextureUploadDelay    = 250 * time.Millisecond
)

// animateEarthSunColor 用同一个颜色值驱动太阳、地表、云层和大气散射。
func animateEarthSunColor(root mygoui.Element, target mygoui.Color) mygoui.Color {
	return root.AnimateColor("earth-sun-color", target, mygoui.Animation{
		Duration: earthSunTransitionDuration,
		Ease:     mygoui.EaseInOut,
		Oklab:    true,
	})
}

// earthTextureUpload 追踪 3D 地球贴图首帧上传时机，便于上传完成后释放 CPU 侧像素缓冲。
type earthTextureUpload struct {
	firstDraw time.Time
	released  bool
}

// readyToRelease 给 GPU 首帧提交预留时间；绘制回调可能在首次提交前执行多次。
func (u *earthTextureUpload) readyToRelease(now time.Time) bool {
	if u.released {
		return false
	}
	if u.firstDraw.IsZero() {
		u.firstDraw = now
	}
	if now.Sub(u.firstDraw) < earthTextureUploadDelay {
		return false
	}
	u.released = true
	return true
}

// shortestAngleDelta 返回从 from 到 to 的最短有符号角位移，范围 [-π, π]。
func shortestAngleDelta(from, to float64) float64 {
	d := math.Mod(to-from+math.Pi, 2*math.Pi)
	if d < 0 {
		d += 2 * math.Pi
	}
	return d - math.Pi
}

// stepRouteFrame 平滑切换到新航线的构图，调整窗口大小时直接使用新尺寸。
func (g *earthGlobeRenderer) stepRouteFrame(
	now time.Time, r mygoui.Rect, target earthPose,
) (earthPose, bool) {
	if g.frameTarget.radius == 0 || g.frameRect != r {
		g.frameRect = r
		g.frameFrom, g.frameTarget, g.frameStart = target, target, time.Time{}
		return target, false
	}
	current := g.frameTarget
	t := clamp01(float32(now.Sub(g.frameStart).Seconds() / earthFocusDuration.Seconds()))
	focusing := t < 1
	if focusing {
		u := 1 - t
		eased := 1 - u*u*u
		current.centerY = lerp32(g.frameFrom.centerY, current.centerY, eased)
		current.radius = lerp32(g.frameFrom.radius, current.radius, eased)
		current.pitch = lerp32(g.frameFrom.pitch, current.pitch, eased)
		angleDelta := shortestAngleDelta(float64(g.frameFrom.yaw), float64(current.yaw))
		current.yaw = g.frameFrom.yaw + float32(angleDelta)*eased
	}
	if g.frameTarget != target {
		g.frameFrom, g.frameTarget, g.frameStart = current, target, now
		focusing = true
	}
	return current, focusing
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
			g.originLocked = true
		}
		g.curYaw = initLon * math.Pi / 180.0
		g.lastActiveKey = geo.activeKey
		return float32(g.curYaw), false
	}

	// 首次拿到真实 IP 探测经度且尚未主动切过节点时，快速对齐到当前 IP 所在地。
	if !g.originLocked && geo.hasOrig {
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
	pt *mygoui.Painter, r mygoui.Rect, sunColor mygoui.Color, connect, moduleCamera float32, animate bool, geo earthGeoScene,
) bool {
	prog, u := compiledEarthShader()
	if prog == nil {
		return false
	}
	dayBmp := assets.EarthDayBitmap()
	nightBmp := assets.EarthNightBitmap()
	cloudsBmp := assets.EarthCloudsBitmap()
	if dayBmp == nil || nightBmp == nil || cloudsBmp == nil {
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
	if connect > 0 {
		horizon := computeEarthPose(r, 1, 0, 0)
		if target, ok := frameEarthRoute(horizon, geo); ok {
			framed, moving := g.stepRouteFrame(now, r, target)
			focusing = focusing || moving
			t := clamp01(connect)
			pose.radius = lerp32(pose.radius, framed.radius, t)
			pose.centerY = lerp32(pose.centerY, framed.centerY, t)
			pose.pitch = lerp32(pose.pitch, framed.pitch, t)
			if t == 1 {
				// 固定镜头用同一个角度，避免每帧插值舍入误差改变航线的遮罩键。
				pose.yaw = framed.yaw
			} else {
				pose.yaw += float32(shortestAngleDelta(float64(yaw), float64(framed.yaw))) * t
			}
		} else {
			g.frameTarget = earthPose{}
		}
	} else {
		g.frameTarget = earthPose{}
	}
	pose = frameModuleEarth(pose, r, moduleCamera)
	if g.values == nil {
		g.values = prog.NewValues()
	}

	accelerated := pt.Accelerated()
	if accelerated && !g.gpuUpload.released {
		if g.gpuUpload.readyToRelease(now) {
			assets.ReleaseEarthPixels()
		} else if !animate {
			// 没有持续动画时也安排一次绘制，及时释放贴图的 CPU 副本。
			pt.After(earthTextureUploadDelay - now.Sub(g.gpuUpload.firstDraw))
		}
	}

	projection := newEarthProjection(pose)
	g.values.
		Float(u.time, float32(elapsed)).
		Vec2(u.yaw, float32(projection.cy), float32(projection.sy)).
		Vec2(u.pitch, float32(projection.cp), float32(projection.sp)).
		Float(u.connect, clamp01(connect)).
		Color(u.sunColor, sunColor).
		Float(u.centerX, pose.centerX-r.X).
		Float(u.centerY, pose.centerY-r.Y).
		Float(u.radius, pose.radius)

	prog.Draw(pt, r, shader.Options{
		Values: g.values,
		Images: [4]*mygoui.Bitmap{dayBmp, nightBmp, cloudsBmp},
	})

	drawEarthGeoOverlay(pt, r, projection, geo, connect, elapsed)

	if animate && accelerated {
		if focusing || (connect > 0.001 && connect < 0.999) {
			pt.AnimationFrameRate(60)
		} else {
			// 自转和航线光点使用稳定的背景帧率，交互过渡可用更高帧率。
			pt.AnimationFrameRate(earthAmbientFPS)
		}
	}
	return true
}
