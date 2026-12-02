// Package assets 嵌入界面使用的内置静态资源（深色地球背景图等）。
package assets

import (
	_ "embed"
	"sync"

	mygoui "github.com/egoist/mygo/ui"
)

//go:embed bg_dark.jpg
var bgDarkData []byte

//go:embed bg_dark_cyber.jpg
var bgDarkCyberData []byte

//go:embed earth_day.jpg
var earthDayData []byte

//go:embed earth_night.jpg
var earthNightData []byte

//go:embed earth_clouds.jpg
var earthCloudsData []byte

// cachedImage 惰性解码并缓存内嵌的 ui.ImageSource。
type cachedImage struct {
	once sync.Once
	img  mygoui.ImageSource
}

// get 在首次调用时解码 data 并返回缓存的图像资源。
func (c *cachedImage) get(data []byte) mygoui.ImageSource {
	c.once.Do(func() {
		if img, err := mygoui.DecodeImage(data); err == nil {
			c.img = img
		}
	})
	return c.img
}

// cachedBitmap 惰性解码并缓存内嵌的着色器位图纹理。
type cachedBitmap struct {
	once sync.Once
	bmp  *mygoui.Bitmap
}

// get 在首次调用时解码 JPEG 字节流并返回缓存的位图。
func (c *cachedBitmap) get(data []byte) *mygoui.Bitmap {
	c.once.Do(func() {
		if bmp, err := mygoui.DecodeBitmap(data); err == nil {
			c.bmp = bmp
		}
	})
	return c.bmp
}

var (
	darkBackdrop      cachedImage
	darkCyberBackdrop cachedImage
	earthDayBitmap    cachedBitmap
	earthNightBitmap  cachedBitmap
	earthCloudsBitmap cachedBitmap
	releaseEarthOnce  sync.Once
)

// ReleaseEarthPixels 丢弃 GPU 已上传的像素副本。贴图仍可从内嵌 JPEG 恢复。
// 在 GPU 绘制过地球后于主线程调用。
func ReleaseEarthPixels() {
	releaseEarthOnce.Do(func() {
		for _, bmp := range []*mygoui.Bitmap{EarthDayBitmap(), EarthNightBitmap(), EarthCloudsBitmap()} {
			if bmp != nil {
				bmp.ReleasePixels()
			}
		}
	})
}

// EarthDayBitmap 返回 3D 地球着色器使用的 NASA 白天经纬度贴图。
func EarthDayBitmap() *mygoui.Bitmap {
	return earthDayBitmap.get(earthDayData)
}

// EarthNightBitmap 返回 3D 地球着色器使用的 NASA 夜间城市光网经纬度贴图。
func EarthNightBitmap() *mygoui.Bitmap {
	return earthNightBitmap.get(earthNightData)
}

// EarthCloudsBitmap 返回 3D 地球着色器使用的卫星云层经纬度贴图。
func EarthCloudsBitmap() *mygoui.Bitmap {
	return earthCloudsBitmap.get(earthCloudsData)
}

// Backdrop 返回对应连接状态的深色地球壁纸；解码只执行一次。
func Backdrop(connected bool) mygoui.ImageSource {
	if connected {
		return darkCyberBackdrop.get(bgDarkCyberData)
	}
	return darkBackdrop.get(bgDarkData)
}
