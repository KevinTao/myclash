package profile_test

import (
	"bytes"
	"context"
	"encoding/base64"
	"image"
	"image/jpeg"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/myclash/myclash/internal/config/profiles"
	"github.com/myclash/myclash/internal/errs"
	"github.com/myclash/myclash/internal/profile"
)

// iconPNG 返回一张有效的 PNG 图片。
func iconPNG(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 4, 4))
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("编码 PNG: %v", err)
	}
	return buf.Bytes()
}

// iconJPEG 返回一张有效的 JPEG 图片。
func iconJPEG(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 4, 4))
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, nil); err != nil {
		t.Fatalf("编码 JPEG: %v", err)
	}
	return buf.Bytes()
}

// tinyWebP 是 2×2 的 WebP 图片；标准库没有编码器，因此用固定样本。
const tinyWebP = "UklGRhwAAABXRUJQVlA4TA8AAAAvAUAAAAcQ/Y/+ByKi/wEA"

// writeIconSource 把图标写入一个本地文件并返回路径。
func writeIconSource(t *testing.T, name string, data []byte) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatalf("写入图标源文件: %v", err)
	}
	return path
}

func TestCacheIcon_LocalFileCopiesIntoCache(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	data := iconPNG(t)
	src := writeIconSource(t, "avatar.png", data)

	res, err := profile.CacheIcon(context.Background(), profile.IconOptions{
		Dir: dir, UID: "u1", Source: src,
	})
	if err != nil {
		t.Fatalf("CacheIcon: %v", err)
	}
	if res.Name != "u1.png" || res.Ext != ".png" || res.Remote {
		t.Fatalf("结果 = %+v", res)
	}
	cached, err := os.ReadFile(profiles.IconPath(dir, "u1", ".png"))
	if err != nil {
		t.Fatalf("读取缓存: %v", err)
	}
	if !bytes.Equal(cached, data) {
		t.Fatal("缓存内容与源文件不一致")
	}

	loaded, name, err := profile.LoadIcon(dir, "u1")
	if err != nil {
		t.Fatalf("LoadIcon: %v", err)
	}
	if name != "u1.png" || !bytes.Equal(loaded, data) {
		t.Fatalf("LoadIcon = %q, %d bytes", name, len(loaded))
	}
}

func TestCacheIcon_RemoteURLDownloads(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	data := iconPNG(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "image/png")
		_, _ = w.Write(data)
	}))
	defer srv.Close()

	res, err := profile.CacheIcon(context.Background(), profile.IconOptions{
		Dir: dir, UID: "u1", Source: srv.URL + "/icon.png",
	})
	if err != nil {
		t.Fatalf("CacheIcon: %v", err)
	}
	if !res.Remote || res.Name != "u1.png" {
		t.Fatalf("结果 = %+v", res)
	}
	cached, _, err := profile.LoadIcon(dir, "u1")
	if err != nil {
		t.Fatalf("LoadIcon: %v", err)
	}
	if !bytes.Equal(cached, data) {
		t.Fatal("远程图标内容不一致")
	}
}

func TestCacheIcon_AcceptsWebP(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	data, err := base64.StdEncoding.DecodeString(tinyWebP)
	if err != nil {
		t.Fatalf("解码 WebP 样本: %v", err)
	}
	src := writeIconSource(t, "avatar.webp", data)

	res, err := profile.CacheIcon(context.Background(), profile.IconOptions{
		Dir: dir, UID: "u1", Source: src,
	})
	if err != nil {
		t.Fatalf("CacheIcon: %v", err)
	}
	if res.Ext != ".webp" || res.Name != "u1.webp" {
		t.Fatalf("结果 = %+v", res)
	}
}

func TestCacheIcon_RejectsOversize(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	big := bytes.Repeat([]byte{0x89}, profile.MaxIconBytes+1)
	src := writeIconSource(t, "big.png", big)

	_, err := profile.CacheIcon(context.Background(), profile.IconOptions{
		Dir: dir, UID: "u1", Source: src,
	})
	if err == nil {
		t.Fatal("超过 1 MiB 的图标应被拒绝")
	}
	if got := errs.KindOf(err); got != errs.KindInvalidConfig {
		t.Fatalf("错误类别 = %q, want %q", got, errs.KindInvalidConfig)
	}
	if matches, _ := filepath.Glob(profiles.IconPath(dir, "u1", ".*")); len(matches) != 0 {
		t.Fatalf("失败后不应留下缓存：%v", matches)
	}
}

func TestCacheIcon_RejectsOversizeRemoteBody(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write(bytes.Repeat([]byte{0x89}, profile.MaxIconBytes+1))
	}))
	defer srv.Close()

	_, err := profile.CacheIcon(context.Background(), profile.IconOptions{
		Dir: dir, UID: "u1", Source: srv.URL,
	})
	if err == nil {
		t.Fatal("远程图标超过 1 MiB 应被拒绝")
	}
	if got := errs.KindOf(err); got != errs.KindInvalidConfig {
		t.Fatalf("错误类别 = %q, want %q", got, errs.KindInvalidConfig)
	}
}

func TestCacheIcon_RejectsNonImage(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	src := writeIconSource(t, "not-image.png", []byte("这不是图片"))

	_, err := profile.CacheIcon(context.Background(), profile.IconOptions{
		Dir: dir, UID: "u1", Source: src,
	})
	if err == nil {
		t.Fatal("非图片内容应被拒绝")
	}
	if got := errs.KindOf(err); got != errs.KindInvalidConfig {
		t.Fatalf("错误类别 = %q, want %q", got, errs.KindInvalidConfig)
	}
	if matches, _ := filepath.Glob(profiles.IconPath(dir, "u1", ".*")); len(matches) != 0 {
		t.Fatalf("失败后不应留下缓存：%v", matches)
	}
}

func TestCacheIcon_RejectsUnsafeNames(t *testing.T) {
	t.Parallel()

	pngData := iconPNG(t)
	validSrc := writeIconSource(t, "ok.png", pngData)

	cases := []struct {
		name string
		opt  profile.IconOptions
	}{
		{"uid traversal", profile.IconOptions{UID: "../escape", Source: validSrc}},
		{"uid absolute", profile.IconOptions{UID: "/tmp/escape", Source: validSrc}},
		{"uid dotdot", profile.IconOptions{UID: "..", Source: validSrc}},
		{"uid empty", profile.IconOptions{UID: "", Source: validSrc}},
		{"uid separator", profile.IconOptions{UID: "a/b", Source: validSrc}},
		{"source traversal", profile.IconOptions{UID: "u1", Source: "../secret.png"}},
		{"source empty", profile.IconOptions{UID: "u1", Source: ""}},
		{"source scheme", profile.IconOptions{UID: "u1", Source: "ftp://example.com/a.png"}},
		{"source host missing", profile.IconOptions{UID: "u1", Source: "https://"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tc.opt.Dir = t.TempDir()
			if _, err := profile.CacheIcon(context.Background(), tc.opt); err == nil {
				t.Fatalf("应拒绝 %+v", tc.opt)
			}
		})
	}
}

func TestCacheIcon_ReplacementRemovesOldExtension(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	pngSrc := writeIconSource(t, "avatar.png", iconPNG(t))
	jpegSrc := writeIconSource(t, "avatar.jpg", iconJPEG(t))

	if _, err := profile.CacheIcon(context.Background(), profile.IconOptions{
		Dir: dir, UID: "u1", Source: pngSrc,
	}); err != nil {
		t.Fatalf("首次 CacheIcon: %v", err)
	}
	if _, err := os.Stat(profiles.IconPath(dir, "u1", ".png")); err != nil {
		t.Fatalf("首次图标未写入: %v", err)
	}

	if _, err := profile.CacheIcon(context.Background(), profile.IconOptions{
		Dir: dir, UID: "u1", Source: jpegSrc,
	}); err != nil {
		t.Fatalf("替换 CacheIcon: %v", err)
	}
	if _, err := os.Stat(profiles.IconPath(dir, "u1", ".png")); !os.IsNotExist(err) {
		t.Fatalf("旧 PNG 未清理: %v", err)
	}
	if _, err := os.Stat(profiles.IconPath(dir, "u1", ".jpg")); err != nil {
		t.Fatalf("新 JPEG 未写入: %v", err)
	}
	if matches, _ := filepath.Glob(profiles.IconPath(dir, "u1", ".*")); len(matches) != 1 {
		t.Fatalf("缓存目录应只剩一个新图标：%v", matches)
	}

	loaded, name, err := profile.LoadIcon(dir, "u1")
	if err != nil {
		t.Fatalf("LoadIcon: %v", err)
	}
	if name != "u1.jpg" || !bytes.Equal(loaded, iconJPEG(t)) {
		t.Fatalf("LoadIcon = %q", name)
	}
}

func TestCacheIcon_FailureKeepsOldCache(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	pngSrc := writeIconSource(t, "avatar.png", iconPNG(t))
	if _, err := profile.CacheIcon(context.Background(), profile.IconOptions{
		Dir: dir, UID: "u1", Source: pngSrc,
	}); err != nil {
		t.Fatalf("首次 CacheIcon: %v", err)
	}

	badSrc := writeIconSource(t, "bad.png", []byte("not an image"))
	if _, err := profile.CacheIcon(context.Background(), profile.IconOptions{
		Dir: dir, UID: "u1", Source: badSrc,
	}); err == nil {
		t.Fatal("非法替换应失败")
	}
	if _, err := os.Stat(profiles.IconPath(dir, "u1", ".png")); err != nil {
		t.Fatalf("失败替换不应删除旧图标: %v", err)
	}
}

func TestRemoveIcon_DeletesAllExtensions(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	for _, ext := range []string{".png", ".jpg", ".webp"} {
		if err := os.MkdirAll(profiles.IconsDir(dir), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(profiles.IconPath(dir, "u1", ext), []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := profile.RemoveIcon(dir, "u1"); err != nil {
		t.Fatalf("RemoveIcon: %v", err)
	}
	if matches, _ := filepath.Glob(profiles.IconPath(dir, "u1", ".*")); len(matches) != 0 {
		t.Fatalf("仍有缓存文件：%v", matches)
	}
	if _, _, err := profile.LoadIcon(dir, "u1"); !os.IsNotExist(err) {
		t.Fatalf("LoadIcon 应返回不存在，got %v", err)
	}
}
