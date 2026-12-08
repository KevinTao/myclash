package ui

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	mygoui "github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/shader"

	"github.com/myclash/myclash/internal/ui/assets"
	"github.com/myclash/myclash/internal/ui/theme"
)

func TestEarthShader_CompilesAndRenders(t *testing.T) {
	if _, err := shader.Compile(earthShaderSrc); err != nil {
		t.Fatalf("3D 地球着色器编译失败: %v", err)
	}

	r := mygoui.Rect{X: 0, Y: 0, W: 1180, H: 760}
	standby := computeEarthPose(r, 0, 0, 121.47)
	horizon := computeEarthPose(r, 1, 0, 121.47)
	if horizon.radius <= standby.radius*2 {
		t.Fatalf("连接后地球应大幅放大为地平线：standby=%.1f horizon=%.1f", standby.radius, horizon.radius)
	}
	if horizon.pitch <= standby.pitch {
		t.Fatalf("连接后地球应向前滚动（Pitch 增大）：standby=%.2f horizon=%.2f", standby.pitch, horizon.pitch)
	}
	if horizon.centerY <= standby.centerY {
		t.Fatalf("连接后球心应下移以呈现地平线：standby=%.1f horizon=%.1f", standby.centerY, horizon.centerY)
	}

	// 验证在待机与连接两种状态下都能成功渲染且产生可见像素差异。
	render := func(connect float32) *mygoui.Tester {
		var g earthGlobeRenderer
		view := func(c *mygoui.Context) {
			mygoui.Box(c).Fill().Draw(func(pt *mygoui.Painter, rect mygoui.Rect) {
				if !g.draw(pt, rect, theme.PresetLightColor(theme.PresetDefault), connect, 0, false, earthGeoScene{}) {
					t.Error("earthGlobeRenderer.draw 返回 false")
				}
			})
		}
		return mygoui.NewTester(view, 640, 360)
	}

	darkStandby := render(0).Image()
	darkCyber := render(1).Image()
	if darkStandby.At(320, 180) == darkCyber.At(320, 180) {
		t.Fatal("深色待机态与赛博地平线态中心像素不应完全一致")
	}

	assets.ReleaseEarthPixels()
	if restored := render(1).Image(); !bytes.Equal(darkCyber.Pix, restored.Pix) {
		t.Fatal("释放贴图的 CPU 像素后，应能从嵌入图像恢复相同的画面")
	}

	// 若指定了 MYCLASH_DUMP_EARTH_DIR，导出深色高清预览图供设计走查。
	if outDir := os.Getenv("MYCLASH_DUMP_EARTH_DIR"); outDir != "" {
		var cache earthGeoCache
		scene := cache.collectEarthGeoScene(earthMultiHopSnapshot(), "上网", "")
		cases := []struct {
			name    string
			connect float32
			geo     earthGeoScene
		}{
			{"earth-dark-standby.png", 0, earthGeoScene{}},
			{"earth-dark-horizon-cyber.png", 1, earthGeoScene{}},
			{"earth-dark-route.png", 1, scene},
		}
		for _, tc := range cases {
			var g earthGlobeRenderer
			view := func(c *mygoui.Context) {
				mygoui.Box(c).Fill().Draw(func(pt *mygoui.Painter, rect mygoui.Rect) {
					g.draw(pt, rect, theme.PresetLightColor(theme.PresetDefault), tc.connect, 0, false, tc.geo)
				})
			}
			tt := mygoui.NewTester(view, 1180, 760)
			f, err := os.Create(filepath.Join(outDir, tc.name))
			if err != nil {
				t.Fatalf("创建预览文件 %s: %v", tc.name, err)
			}
			if err := png.Encode(f, tt.Image()); err != nil {
				_ = f.Close()
				t.Fatalf("编码预览图 %s: %v", tc.name, err)
			}
			_ = f.Close()
		}
	}
}

func TestEarthShader_PresetChangesDirectionalLighting(t *testing.T) {
	for _, mode := range []struct {
		name    string
		connect float32
	}{
		{"standby", 0},
		{"horizon", 1},
	} {
		t.Run(mode.name, func(t *testing.T) {
			const width, height = 240, 160
			var g earthGlobeRenderer
			sunColor := theme.PresetLightColor(theme.PresetNeon)
			tt := mygoui.NewTester(func(c *mygoui.Context) {
				mygoui.Box(c).Fill().Draw(func(pt *mygoui.Painter, r mygoui.Rect) {
					if !g.draw(pt, r, sunColor, mode.connect, 0, false, earthGeoScene{}) {
						t.Fatal("地球着色器无法绘制")
					}
				})
			}, width, height)
			neon := tt.Image()
			sunColor = theme.PresetLightColor(theme.PresetAmber)
			tt.Frame()
			amber := tt.Image()

			x, y := 93, 48 // 待机球面左上方
			if mode.connect == 1 {
				x, y = 75, 80 // 连接时地平线内的受光面
			}
			warmth := func(r, b uint8) int { return int(r) - int(b) }
			warm, cool := amber.RGBAAt(x, y), neon.RGBAAt(x, y)
			if warmth(warm.R, warm.B) <= warmth(cool.R, cool.B)+10 {
				t.Fatalf("切换至琥珀后，受光地表应明显变暖：neon=%v amber=%v", cool, warm)
			}
			if mode.connect == 0 {
				const shadowX, shadowY = 152, 119
				if amber.RGBAAt(shadowX, shadowY) != neon.RGBAAt(shadowX, shadowY) {
					t.Fatal("背光地表应保留原有环境光色")
				}
			}
		})
	}
}

func TestEarthShader_SunColorTransition(t *testing.T) {
	var g earthGlobeRenderer
	neon := theme.PresetLightColor(theme.PresetNeon)
	amber := theme.PresetLightColor(theme.PresetAmber)
	aurora := theme.PresetLightColor(theme.PresetAurora)
	target := neon
	var shown mygoui.Color
	tt := mygoui.NewTester(func(c *mygoui.Context) {
		root := mygoui.Column(c).Fill()
		shown = animateEarthSunColor(root, target)
		root.Draw(func(pt *mygoui.Painter, r mygoui.Rect) {
			g.draw(pt, r, shown, 0, 0, false, earthGeoScene{})
		})
	}, 120, 80)
	sample := func() [3]int {
		img := tt.Image()
		var result [3]int
		for i, p := range []image.Point{{X: 48, Y: 8}, {X: 46, Y: 24}, {X: 42, Y: 16}} {
			c := img.RGBAAt(p.X, p.Y)
			result[i] = int(c.R) - int(c.B)
		}
		return result
	}

	start := sample()
	target = amber
	tt.Frame()
	if shown != neon || sample() != start {
		t.Fatal("启动光色过渡时应延续当前帧")
	}
	tt.Advance(earthSunTransitionDuration / 2)
	mid, midColor := sample(), shown
	if midColor == neon || midColor == amber {
		t.Fatalf("过渡中途应显示中间色，当前颜色 %v", midColor)
	}

	target = aurora
	tt.Frame()
	if shown != midColor {
		t.Fatalf("连续切换应从当前光色继续过渡：%v → %v", midColor, shown)
	}
	tt.Advance(earthSunTransitionDuration + time.Second/60)
	if shown != aurora {
		t.Fatalf("连续切换应到达最新预设色，当前颜色 %v", shown)
	}

	target = amber
	tt.Frame()
	tt.Advance(earthSunTransitionDuration + time.Second/60)
	end := sample()
	for i, layer := range []string{"太阳", "球面", "大气"} {
		if !(start[i] < mid[i] && mid[i] < end[i]) {
			t.Fatalf("%s应同步由霓虹紫渐变为琥珀暖色，色温指标为 %d、%d、%d", layer, start[i], mid[i], end[i])
		}
	}
}

func TestEarthShader_NightLightsInShadow(t *testing.T) {
	bitmap := func(v uint8) *mygoui.Bitmap {
		img := image.NewRGBA(image.Rect(0, 0, 1, 1))
		img.SetRGBA(0, 0, color.RGBA{R: v, G: v, B: v, A: 255})
		return mygoui.NewBitmap(img)
	}
	land, black, white := bitmap(120), bitmap(0), bitmap(255)
	prog, u := compiledEarthShader()
	if prog == nil {
		t.Fatal("地球着色器编译失败")
	}

	values := prog.NewValues().
		Vec2(u.yaw, 1, 0).
		Vec2(u.pitch, 1, 0).
		Color(u.sunColor, theme.PresetLightColor(theme.PresetNeon)).
		Float(u.centerX, 60).
		Float(u.centerY, 60).
		Float(u.radius, 48)
	night, clouds := black, black
	tt := mygoui.NewTester(func(c *mygoui.Context) {
		mygoui.Box(c).Fill().Draw(func(pt *mygoui.Painter, r mygoui.Rect) {
			prog.Draw(pt, r, shader.Options{Values: values, Images: [4]*mygoui.Bitmap{land, night, clouds}})
		})
	}, 120, 120)
	sample := func() (day, dusk, shadow color.RGBA) {
		img := tt.Image()
		return img.RGBAAt(39, 33), img.RGBAAt(60, 54), img.RGBAAt(80, 79)
	}
	day, dusk, shadow := sample()
	if int(day.R) <= int(shadow.R)+30 {
		t.Fatalf("向阳面应明显亮于背光面，day=%v shadow=%v", day, shadow)
	}
	night = white
	tt.Frame()
	litDay, litDusk, litShadow := sample()
	if litDay != day {
		t.Fatalf("城市灯在日照下应熄灭，before=%v after=%v", day, litDay)
	}
	duskGain, shadowGain := int(litDusk.R)-int(dusk.R), int(litShadow.R)-int(shadow.R)
	if duskGain <= 0 || shadowGain <= duskGain+30 || int(litShadow.R)-int(shadow.R) <= int(litShadow.B)-int(shadow.B) {
		t.Fatalf("城市灯应在晨昏渐亮、在暗面呈暖色，dusk=%v → %v shadow=%v → %v", dusk, litDusk, shadow, litShadow)
	}
	values.Color(u.sunColor, theme.PresetLightColor(theme.PresetAmber))
	tt.Frame()
	if _, _, amberShadow := sample(); amberShadow != litShadow {
		t.Fatalf("切换预设时应保留背光城市灯色，before=%v after=%v", litShadow, amberShadow)
	}
	clouds = white
	tt.Frame()
	_, _, cloudyLit := sample()
	night = black
	tt.Frame()
	_, _, cloudy := sample()
	if int(cloudyLit.R)-int(cloudy.R) >= shadowGain/4 {
		t.Fatalf("厚云应遮住大部分城市灯光，before=%v after=%v", cloudy, cloudyLit)
	}
}
