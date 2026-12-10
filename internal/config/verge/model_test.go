package verge_test

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/myclash/myclash/internal/config/verge"
)

func TestLoad_MissingFile_ReturnsDefaults(t *testing.T) {
	t.Parallel()

	got, err := verge.Load(filepath.Join(t.TempDir(), "verge.yaml"))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if !reflect.DeepEqual(got, verge.Default()) {
		t.Fatalf("Load = %+v, want %+v", got, verge.Default())
	}
}

func TestDefault_TrayClickIsPopover(t *testing.T) {
	t.Parallel()

	if got := verge.Default().TrayClick; got != verge.TrayPopover {
		t.Fatalf("Default().TrayClick = %q, want %q", got, verge.TrayPopover)
	}
}

func TestNormalize_IllegalValues_FallBack(t *testing.T) {
	t.Parallel()

	got := verge.Config{ThemeMode: "neon", TrayClick: "explode", StartPage: ""}.Normalize()
	if got.ThemeMode != verge.ThemeDark {
		t.Fatalf("ThemeMode = %q, want %q", got.ThemeMode, verge.ThemeDark)
	}
	if got.TrayClick != verge.TrayPopover {
		t.Fatalf("TrayClick = %q, want %q", got.TrayClick, verge.TrayPopover)
	}
	if got.StartPage != verge.DefaultStartPage {
		t.Fatalf("StartPage = %q, want %q", got.StartPage, verge.DefaultStartPage)
	}
}

func TestNormalize_EmptyTrayClick_FallsBackToPopover(t *testing.T) {
	t.Parallel()

	if got := (verge.Config{}).Normalize().TrayClick; got != verge.TrayPopover {
		t.Fatalf("TrayClick = %q, want %q", got, verge.TrayPopover)
	}
}

func TestNormalize_LegalTrayClicks_AreKept(t *testing.T) {
	t.Parallel()

	for _, want := range []string{
		verge.TrayPopover, verge.TrayShowWindow, verge.TrayMenu, verge.TrayNone,
	} {
		if got := (verge.Config{TrayClick: want}).Normalize().TrayClick; got != want {
			t.Fatalf("TrayClick = %q, want %q", got, want)
		}
	}
}

func TestSave_ThenLoad_RoundTrips(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "verge.yaml")
	want := verge.Default()
	want.ThemeMode = verge.ThemeDark
	want.Language = "zh-Hans"
	want.StartPage = "/proxies"
	want.TrayClick = verge.TrayMenu
	if err := verge.Save(path, want); err != nil {
		t.Fatalf("Save: %v", err)
	}

	got, err := verge.Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("读回 %+v, want %+v", got, want)
	}
}

func TestSave_KeepsUnknownKeys(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "verge.yaml")
	if err := os.WriteFile(path, []byte("theme_mode: light\nclash_core: verge-mihomo\n"), 0o600); err != nil {
		t.Fatalf("写入初始文件: %v", err)
	}

	cfg, err := verge.Load(path)
	if err != nil || cfg.ThemeMode != verge.ThemeDark {
		t.Fatalf("旧浅色配置读回 = %q (err=%v)，期望 dark", cfg.ThemeMode, err)
	}
	if err := verge.Save(path, cfg); err != nil {
		t.Fatalf("Save: %v", err)
	}

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("读取: %v", err)
	}
	if !strings.Contains(string(data), "clash_core") || !strings.Contains(string(data), "theme_mode: dark") {
		t.Fatalf("保存时应保留未知键并写入深色模式：%s", data)
	}
}

func TestAutoCloseConnection_DefaultsAndRoundTrip(t *testing.T) {
	t.Parallel()

	var def verge.Config
	if !def.ShouldAutoCloseConnection() {
		t.Fatal("AutoCloseConnection 为 nil 时应默认返回 true")
	}
	if !verge.Default().ShouldAutoCloseConnection() {
		t.Fatal("Default().ShouldAutoCloseConnection 应返回 true")
	}

	path := filepath.Join(t.TempDir(), "verge.yaml")
	if err := os.WriteFile(path, []byte("theme_mode: dark\ncustom_unknown: keep-me\n"), 0o600); err != nil {
		t.Fatalf("写入初始文件: %v", err)
	}
	cfg := verge.Default()
	cfg.AutoCloseConnection = verge.Bool(false)
	if err := verge.Save(path, cfg); err != nil {
		t.Fatalf("Save: %v", err)
	}

	got, err := verge.Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if got.ShouldAutoCloseConnection() {
		t.Fatal("显式设置 false 后 ShouldAutoCloseConnection() 仍返回 true")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("读取文件: %v", err)
	}
	if !strings.Contains(string(raw), "custom_unknown: keep-me") {
		t.Fatalf("未知键被丢失：%s", raw)
	}
	if !strings.Contains(string(raw), "auto_close_connection: false") {
		t.Fatalf("未写入 auto_close_connection: false：%s", raw)
	}
}

func TestSave_EarthRotationDisablePersistsAcrossSubsequentSaves(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "verge.yaml")
	cfg := verge.Default()
	cfg.EnableEarthRotation = true
	cfg.ReduceMotion = true
	if err := verge.Save(path, cfg); err != nil {
		t.Fatalf("Save true: %v", err)
	}
	cfg.EnableEarthRotation = false
	cfg.ReduceMotion = false
	if err := verge.Save(path, cfg); err != nil {
		t.Fatalf("Save false: %v", err)
	}

	// 模拟随后切换组件风格（重新 Load 并保存）：地球自转与减少动态效果必须保持关闭。
	reloaded, err := verge.Load(path)
	if err != nil {
		t.Fatalf("Load after disable: %v", err)
	}
	if reloaded.EnableEarthRotation || reloaded.ReduceMotion {
		t.Fatalf("关闭开关后重新加载仍为 true：EnableEarthRotation=%v ReduceMotion=%v", reloaded.EnableEarthRotation, reloaded.ReduceMotion)
	}
	reloaded.GlassStyle = verge.GlassStyleLens
	if err := verge.Save(path, reloaded); err != nil {
		t.Fatalf("Save glass style: %v", err)
	}
	final, err := verge.Load(path)
	if err != nil {
		t.Fatalf("Load final: %v", err)
	}
	if final.EnableEarthRotation || final.ReduceMotion || final.GlassStyle != verge.GlassStyleLens {
		t.Fatalf("切换组件风格后状态异常：EnableEarthRotation=%v ReduceMotion=%v GlassStyle=%q", final.EnableEarthRotation, final.ReduceMotion, final.GlassStyle)
	}
}
