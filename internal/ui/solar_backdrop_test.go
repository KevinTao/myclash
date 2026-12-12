package ui

import (
	"crypto/sha256"
	"errors"
	"image"
	"image/color"
	"testing"
	"time"

	mygoui "github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/shader"

	"github.com/myclash/myclash/internal/app"
)

func TestSolarMaterialPreservesBrightBands(t *testing.T) {
	// 在朝向光源的球心两侧放置两条浅色云带，过曝时两者会同时变为纯白。
	img := image.NewRGBA(image.Rect(0, 0, 32, 16))
	for y := range 16 {
		for x := range 32 {
			v := uint8(220)
			if x >= 16 {
				v = 248
			}
			img.SetRGBA(x, y, color.RGBA{R: v, G: v, B: v, A: 255})
		}
	}
	bitmap := mygoui.NewBitmap(img)
	_, prog := solarShaders()
	if prog == nil {
		t.Fatal("星球着色器编译失败")
	}
	tt := mygoui.NewTester(func(c *mygoui.Context) {
		mygoui.Box(c).Fill().Draw(func(p *mygoui.Painter, r mygoui.Rect) {
			prog.Draw(p, r, shader.Options{Uniforms: map[string]any{
				"Center": [2]float32{40, 40}, "Radius": float32(32), "PixelRadius": float32(32),
				"Light": [3]float32{0, 0, 1}, "Opacity": float32(1), "HasMap": float32(1),
			}, Images: [4]*mygoui.Bitmap{bitmap}})
		})
	}, 80, 80)
	frame := tt.Image()
	left, right := frame.RGBAAt(32, 40).R, frame.RGBAAt(47, 40).R
	if left < 190 || right == 255 || int(right)-int(left) < 18 {
		t.Fatalf("亮部应保留两条云带的层次，实际为 %d 和 %d", left, right)
	}
}

func TestSolarBackdropClipsProjectedBodiesAndKeepsEarthMoonException(t *testing.T) {
	r := mygoui.Rect{W: 900, H: 600}
	body := solarDisc{x: -28, y: 250, radius: 20, depth: 1}
	if body.onScreen(r, solarVenus) || !body.onScreen(r, solarSaturn) {
		t.Fatal("球体已出窗时，应只保留仍入镜的土星环")
	}
	body.depth = -.1
	if body.onScreen(r, solarSaturn) {
		t.Fatal("近裁剪面后方的天体不得绘制")
	}
	at := time.Unix(100, 0)
	camera := beginSolarFlight(at, solarEarth, solarMercury, solarStation(solarEarth), vec3d{}, false)
	pose, _, progress := camera.sample(at.Add(camera.duration / 2))
	backdrop := solarBackdrop{}
	settled := true
	page := solarEarth
	tt := mygoui.NewTester(func(c *mygoui.Context) {
		mygoui.Box(c).Fill().Draw(func(p *mygoui.Painter, viewport mygoui.Rect) {
			if settled {
				backdrop.paint(p, viewport, solarStation(page), page, page, 1, nil)
			} else {
				backdrop.paint(p, viewport, pose, solarEarth, solarMercury, progress, nil)
			}
		})
	}, 900, 600)
	if backdrop.stats.bodyDraws[solarMoon] != 1 {
		t.Fatal("地球全景应保留月球边缘")
	}
	page = solarMoon
	tt.Frame()
	if backdrop.stats.bodyDraws[solarEarth] != 1 {
		t.Fatal("月球定格不应绘制地球")
	}
	before := backdrop.stats.bodyDraws
	settled = false
	tt.Frame()
	var endpointDraws uint64
	for _, id := range []solarBody{solarEarth, solarMercury} {
		draws := backdrop.stats.bodyDraws[id] - before[id]
		if (draws == 1) != pose.project(r, id).onScreen(r, id) {
			t.Fatalf("天体 %d 的实际绘制与视野裁剪不符", id)
		}
		endpointDraws += draws
	}
	if endpointDraws > 2 {
		t.Fatal("一帧最多绘制两颗切页端点天体")
	}
}

func TestSolarBodyOpacityOnReturn(t *testing.T) {
	for _, p := range []float32{0, .08, .5, .92, 1} {
		if solarBodyOpacity(solarMars, solarMars, solarMars, p) != 1 {
			t.Fatal("快速返回原页面时，仍在画面里的天体不应闪烁")
		}
		if solarBodyOpacity(solarMoon, solarEarth, solarMoon, p) != 1 ||
			solarBodyOpacity(solarMoon, solarMoon, solarEarth, p) != 1 {
			t.Fatal("地月直航时月球应保持可见")
		}
	}
	for _, body := range []solarBody{solarEarth, solarMoon} {
		if solarBodyOpacity(body, solarJupiter, solarEarth, 0) != 0 ||
			solarBodyOpacity(body, solarEarth, solarJupiter, .99) >= .02 {
			t.Fatal("木星机位可见的远端地月应在切页边界平滑出入画")
		}
	}
}

func TestSolarBackdropRendersEveryNavigationPage(t *testing.T) {
	snap := app.DefaultSnapshot()
	snap.Settings.Config.ReduceMotion = true
	shell := New(app.NewWithState(snap))
	tt := mygoui.NewTester(shell.View, 900, 600)
	rendered := make(map[[32]byte]bool)
	for _, page := range Routes {
		shell.Navigate(page.Path)
		tt.Frame()
		backdrop := shell.solar
		if backdrop.cache == nil || backdrop.key.body != solarPageBody(page.Path) {
			t.Fatalf("%q 未绘制到映射的静态天体", page.Path)
		}
		canvas := backdrop.cache
		stats := backdrop.stats
		hash := sha256.Sum256(tt.Image().Pix)
		if rendered[hash] {
			t.Fatalf("%q 与其他页面得到相同图像", page.Path)
		}
		rendered[hash] = true
		tt.Frame()
		if backdrop.cache != canvas || backdrop.stats.earthShades != stats.earthShades ||
			backdrop.stats.bodyDraws != stats.bodyDraws || backdrop.stats.frameRequests != stats.frameRequests ||
			backdrop.stats.surfaceRenders != stats.surfaceRenders {
			t.Fatalf("%q 的静态背景不应在窗口重绘时申请新帧或重新创建画布", page.Path)
		}
	}
}

func TestSolarTextureDeliveryAfterRedirectHideAndRelease(t *testing.T) {
	completions := map[string]func(*image.RGBA, error){}
	wakes := 0
	s := solarBackdrop{
		visible: true,
		load: func(name string, done func(*image.RGBA, error)) {
			if completions[name] != nil {
				t.Fatalf("重复解码 %s", name)
			}
			completions[name] = done
		},
		wake: func() { wakes++ },
	}
	pixels := image.NewRGBA(image.Rect(0, 0, 4, 2))
	s.used[solarMars] = true
	s.texture(solarMars)
	s.used[solarMars], s.used[solarVenus] = false, true
	s.texture(solarVenus)
	s.used[solarMars], s.used[solarVenus] = true, false
	s.texture(solarMars)
	completions["venus"](pixels, nil)
	if wakes != 0 {
		t.Fatal("离场贴图完成不应请求重绘")
	}
	completions["mars"](pixels, nil)
	if wakes != 1 || s.texture(solarMars) == nil || s.stats.loads != 2 {
		t.Fatal("再次进入应订阅同一份在途解码")
	}
	s.used[solarMars], s.used[solarSaturn] = false, true
	s.texture(solarSaturn)
	s.suspend()
	completions["saturn"](nil, errors.New("test decode failure"))
	if wakes != 1 || !s.textures[solarSaturn].failed || s.stats.uploadSubmissions != 0 {
		t.Fatal("隐藏时不得因解码失败重绘或提交上传")
	}
	s.visible = true
	s.texture(solarNeptune)
	s.release()
	completions["neptune"](pixels, nil)
	if wakes != 1 || s.textures[solarNeptune].bitmap != nil {
		t.Fatal("销毁后不得发布旧窗口的贴图")
	}
}

func TestSolarTextureRetriesOnReturnAfterFailure(t *testing.T) {
	pixels := image.NewRGBA(image.Rect(0, 0, 4, 2))
	oldSlot := mygoui.NewBitmap(pixels)
	var complete func(*image.RGBA, error)
	s := solarBackdrop{
		visible: true,
		load:    func(_ string, done func(*image.RGBA, error)) { complete = done },
	}
	s.textures[solarSun] = solarTexture{bitmap: mygoui.NewBitmap(pixels), stamp: 1}
	s.textures[solarVenus] = solarTexture{bitmap: mygoui.NewBitmap(pixels), stamp: 1}
	s.textures[solarMars] = solarTexture{bitmap: oldSlot, stamp: 0}
	s.used[solarSun], s.used[solarVenus], s.used[solarSaturn] = true, true, true
	s.stamp = 1
	s.texture(solarSaturn)
	complete(nil, errors.New("test decode failure"))
	s.stamp++
	if got := s.texture(solarSaturn); got != nil || s.stats.loads != 1 {
		t.Fatalf("失败后应保持兜底，贴图为 %p，解码次数为 %d", got, s.stats.loads)
	}
	s.stamp += 2
	s.texture(solarSaturn)
	complete(pixels, nil)
	if got := s.texture(solarSaturn); got != oldSlot || s.stats.loads != 2 || s.stats.peakTextureSlots != 3 {
		t.Fatalf("返回后应重试并复用贴图槽，贴图为 %p，解码次数为 %d，槽峰值为 %d", got, s.stats.loads, s.stats.peakTextureSlots)
	}
}

func TestSolarTextureBudgetKeepsActiveAndPendingSlots(t *testing.T) {
	var s solarBackdrop
	oldest := mygoui.NewBitmap(image.NewRGBA(image.Rect(0, 0, 4, 2)))
	s.textures[solarMercury] = solarTexture{bitmap: oldest, stamp: 1}
	s.textures[solarSun] = solarTexture{bitmap: mygoui.NewBitmap(image.NewRGBA(image.Rect(0, 0, 4, 2))), stamp: 2}
	s.textures[solarVenus] = solarTexture{busy: true, stamp: 3}
	s.used[solarMercury], s.used[solarSun] = true, true
	destination := &s.textures[solarNeptune]
	if s.reserveTexture(destination) {
		t.Fatal("全部槽正在使用或准备时应使用低成本兜底")
	}
	s.used[solarMercury] = false
	if !s.reserveTexture(destination) || destination.bitmap != oldest || !destination.busy {
		t.Fatal("应复用最久未使用的 GPU 位图并为新目标保留槽")
	}
	if s.textures[solarMercury].bitmap != nil {
		t.Fatal("已复用的纹理不可继续由旧天体使用")
	}
}
