package assets

import "testing"

func TestBackdrop_DecodesAllVariants(t *testing.T) {
	standby, connected := Backdrop(false), Backdrop(true)
	if standby == nil || connected == nil {
		t.Fatal("内置深色背景图解码失败")
	}
	if standby == connected {
		t.Fatal("待机与连接应使用不同的背景图")
	}
	if EarthDayBitmap() == nil {
		t.Fatal("NASA 白天经纬度贴图解码失败")
	}
	if EarthNightBitmap() == nil {
		t.Fatal("NASA 夜间城市光网贴图解码失败")
	}
	if EarthCloudsBitmap() == nil {
		t.Fatal("地球云层贴图解码失败")
	}
}
