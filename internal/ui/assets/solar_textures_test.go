package assets

import "testing"

func TestSolarTexturesDecode(t *testing.T) {
	for _, name := range []string{"mercury", "venus", "mars", "jupiter", "saturn", "neptune", "sun", "moon"} {
		img, err := DecodeSolarTexture(name)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if img.Bounds().Dx() != 2048 || img.Bounds().Dy() != 1024 {
			t.Fatalf("%s: 意外尺寸 %v", name, img.Bounds().Size())
		}
	}
}
