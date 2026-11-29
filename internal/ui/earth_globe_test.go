package ui

import (
	"image/png"
	"os"
	"path/filepath"
	"testing"

	mygoui "github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/shader"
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

	// 验证在暗色/浅色与待机/连接四种状态下都能成功渲染且产生可见像素差异。
	render := func(dark bool, connect float32) *mygoui.Tester {
		var g earthGlobeRenderer
		view := func(c *mygoui.Context) {
			mygoui.Box(c).Fill().Draw(func(pt *mygoui.Painter, rect mygoui.Rect) {
				if !g.draw(pt, rect, dark, connect, false, earthGeoScene{}) {
					t.Error("earthGlobeRenderer.draw 返回 false")
				}
			})
		}
		return mygoui.NewTester(view, 640, 360)
	}

	darkStandby := render(true, 0).Image()
	darkCyber := render(true, 1).Image()
	if darkStandby.At(320, 180) == darkCyber.At(320, 180) {
		t.Fatal("深色待机态与赛博地平线态中心像素不应完全一致")
	}

	lightStandby := render(false, 0).Image()
	lightCyber := render(false, 1).Image()
	if lightStandby.At(320, 180) == lightCyber.At(320, 180) {
		t.Fatal("浅色待机态与赛博地平线态中心像素不应完全一致")
	}

	// 若指定了 MYCLASH_DUMP_EARTH_DIR，导出四态高清预览图供设计走查。
	if outDir := os.Getenv("MYCLASH_DUMP_EARTH_DIR"); outDir != "" {
		cases := []struct {
			name    string
			dark    bool
			connect float32
		}{
			{"earth-dark-standby.png", true, 0},
			{"earth-dark-horizon-cyber.png", true, 1},
			{"earth-light-standby.png", false, 0},
			{"earth-light-horizon-cyber.png", false, 1},
		}
		for _, tc := range cases {
			var g earthGlobeRenderer
			view := func(c *mygoui.Context) {
				mygoui.Box(c).Fill().Draw(func(pt *mygoui.Painter, rect mygoui.Rect) {
					g.draw(pt, rect, tc.dark, tc.connect, false, earthGeoScene{})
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
