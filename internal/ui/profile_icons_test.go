package ui

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"testing"

	"github.com/myclash/myclash/internal/app"
)

// uiIconPNG 返回一张指定颜色的 PNG。
func uiIconPNG(t *testing.T, c color.RGBA) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 4, 4))
	for y := 0; y < 4; y++ {
		for x := 0; x < 4; x++ {
			img.SetRGBA(x, y, c)
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("编码 PNG: %v", err)
	}
	return buf.Bytes()
}

func TestProfileIconCache_DecodesAndReusesByHash(t *testing.T) {
	var cache profileIconCache
	first := uiIconPNG(t, color.RGBA{R: 255, A: 255})
	second := uiIconPNG(t, color.RGBA{G: 255, A: 255})

	src := cache.image("u1", "", first)
	if src == nil {
		t.Fatal("有效 PNG 应解码成功")
	}
	if again := cache.image("u1", "", first); again != src {
		t.Fatal("相同 uid 与哈希应复用已解码图片")
	}
	if changed := cache.image("u1", "", second); changed == src {
		t.Fatal("哈希变化后应重新解码")
	}
	if nilSrc := cache.image("u2", "", []byte("not an image")); nilSrc != nil {
		t.Fatal("非图片应返回 nil")
	}
}

func TestProfileIconCache_PruneDropsRemovedProfiles(t *testing.T) {
	var cache profileIconCache
	src := cache.image("a", "", uiIconPNG(t, color.RGBA{B: 255, A: 255}))
	if src == nil {
		t.Fatal("解码失败")
	}
	cache.prune([]app.ProfileRow{{UID: "b"}})
	if got := cache.image("a", "", uiIconPNG(t, color.RGBA{B: 255, A: 255})); got == src {
		t.Fatal("prune 后应重新解码")
	}
	cache.prune(nil)
}
