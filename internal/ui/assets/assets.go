// Package assets 嵌入界面使用的内置静态资源（深浅主题背景图等）。
package assets

import (
	"bytes"
	_ "embed"
	"image/jpeg"
	"sync"

	mygoui "github.com/egoist/mygo/ui"
)

//go:embed bg_dark.jpg
var bgDarkData []byte

//go:embed bg_dark_cyber.jpg
var bgDarkCyberData []byte

//go:embed bg_light.jpg
var bgLightData []byte

//go:embed bg_light_cyber.jpg
var bgLightCyberData []byte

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
		if img, err := jpeg.Decode(bytes.NewReader(data)); err == nil {
			c.bmp = mygoui.NewBitmap(img)
		}
	})
	return c.bmp
}

var (
	darkBackdrop       cachedImage
	darkCyberBackdrop  cachedImage
	lightBackdrop      cachedImage
	lightCyberBackdrop cachedImage
	earthDayBitmap     cachedBitmap
	earthNightBitmap   cachedBitmap
	earthCloudsBitmap  cachedBitmap
)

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

// Backdrop 返回深浅主题与连接状态对应的内置地球壁纸；解码只在首次调用时执行一次。
// connected 为 true 时返回赛博地球版本，false 时返回基础 NASA 地球版本。
func Backdrop(dark, connected bool) mygoui.ImageSource {
	switch {
	case dark && connected:
		return darkCyberBackdrop.get(bgDarkCyberData)
	case dark:
		return darkBackdrop.get(bgDarkData)
	case connected:
		return lightCyberBackdrop.get(bgLightCyberData)
	default:
		return lightBackdrop.get(bgLightData)
	}
}
