package assets

import "testing"

func TestBackdrop_DecodesAllVariants(t *testing.T) {
	darkBase := Backdrop(true, false)
	darkCyber := Backdrop(true, true)
	lightBase := Backdrop(false, false)
	lightCyber := Backdrop(false, true)

	for name, img := range map[string]any{
		"darkBase":   darkBase,
		"darkCyber":  darkCyber,
		"lightBase":  lightBase,
		"lightCyber": lightCyber,
	} {
		if img == nil {
			t.Fatalf("内置背景图 %s 解码失败", name)
		}
	}
	if darkBase == darkCyber {
		t.Fatal("深色基础地球与赛博地球应为不同图片")
	}
	if lightBase == lightCyber {
		t.Fatal("浅色基础地球与赛博地球应为不同图片")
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
