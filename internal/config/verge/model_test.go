package verge_test

import (
	"os"
	"path/filepath"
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
	if got != verge.Default() {
		t.Fatalf("Load = %+v, want %+v", got, verge.Default())
	}
}

func TestNormalize_IllegalValues_FallBack(t *testing.T) {
	t.Parallel()

	got := verge.Config{ThemeMode: "neon", TrayClick: "explode", StartPage: ""}.Normalize()
	if got.ThemeMode != verge.ThemeSystem {
		t.Fatalf("ThemeMode = %q, want %q", got.ThemeMode, verge.ThemeSystem)
	}
	if got.TrayClick != verge.TrayShowWindow {
		t.Fatalf("TrayClick = %q, want %q", got.TrayClick, verge.TrayShowWindow)
	}
	if got.StartPage != verge.DefaultStartPage {
		t.Fatalf("StartPage = %q, want %q", got.StartPage, verge.DefaultStartPage)
	}
}

func TestSave_ThenLoad_RoundTrips(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "verge.yaml")
	want := verge.Config{ThemeMode: verge.ThemeDark, Language: "zh-Hans", StartPage: "/proxies", TrayClick: verge.TrayMenu}
	if err := verge.Save(path, want); err != nil {
		t.Fatalf("Save: %v", err)
	}

	got, err := verge.Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if got != want {
		t.Fatalf("读回 %+v, want %+v", got, want)
	}
}

func TestSave_KeepsUnknownKeys(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "verge.yaml")
	if err := os.WriteFile(path, []byte("theme_mode: light\nclash_core: verge-mihomo\n"), 0o600); err != nil {
		t.Fatalf("写入初始文件: %v", err)
	}

	if err := verge.Save(path, verge.Config{ThemeMode: verge.ThemeDark, StartPage: "/"}); err != nil {
		t.Fatalf("Save: %v", err)
	}

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("读取: %v", err)
	}
	if !strings.Contains(string(data), "clash_core") {
		t.Fatalf("未知键被丢弃：%s", data)
	}
}
