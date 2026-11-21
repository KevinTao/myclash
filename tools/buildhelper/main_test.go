package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestOutputPath_PerPlatform(t *testing.T) {
	t.Parallel()

	cases := []struct {
		goos, goarch, want string
	}{
		{"darwin", "arm64", filepath.Join("resources", "darwin-arm64", "bin", "myclash-helper")},
		{"linux", "amd64", filepath.Join("resources", "linux-amd64", "bin", "myclash-helper")},
		{"windows", "amd64", filepath.Join("resources", "windows-amd64", "bin", "myclash-helper.exe")},
	}
	for _, c := range cases {
		if got := outputPath("resources", c.goos, c.goarch); got != c.want {
			t.Fatalf("outputPath(%s/%s) = %q, want %q", c.goos, c.goarch, got, c.want)
		}
	}
}

func TestOutputPath_RespectsResourcesRoot(t *testing.T) {
	t.Parallel()

	got := outputPath(filepath.Join("build", "pkg"), "darwin", "amd64")
	want := filepath.Join("build", "pkg", "darwin-amd64", "bin", "myclash-helper")
	if got != want {
		t.Fatalf("outputPath = %q, want %q", got, want)
	}
}

func TestAllTargets_NoDuplicates(t *testing.T) {
	t.Parallel()

	seen := map[target]bool{}
	for _, tgt := range allTargets {
		if seen[tgt] {
			t.Fatalf("重复的编译目标：%+v", tgt)
		}
		seen[tgt] = true
	}
}

func TestReadVersion_FromManifest(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	path := filepath.Join(dir, "mygo.json")
	if err := os.WriteFile(path, []byte(`{"name":"MyClash","version":"1.2.3"}`), 0o600); err != nil {
		t.Fatalf("写清单: %v", err)
	}
	if got := readVersion(path); got != "1.2.3" {
		t.Fatalf("readVersion = %q, want 1.2.3", got)
	}
	if got := readVersion(filepath.Join(dir, "absent.json")); got != "dev" {
		t.Fatalf("缺失清单 = %q, want dev", got)
	}
	if got := readVersion(path + ".bad"); got != "dev" {
		t.Fatalf("坏路径 = %q, want dev", got)
	}
}

func TestBuildCacheHint(t *testing.T) {
	t.Parallel()

	cacheErr := "open /Users/x/Library/Caches/go-build/ab/cd: operation not permitted"
	if hint := buildCacheHint(cacheErr); !strings.Contains(hint, "GOCACHE") {
		t.Fatalf("缓存不可写时应提示 GOCACHE：%q", hint)
	}
	if hint := buildCacheHint("some other failure"); hint != "" {
		t.Fatalf("普通失败不应追加提示：%q", hint)
	}
}

func TestModuleRootFrom(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "go.mod"), []byte("module example\n"), 0o600); err != nil {
		t.Fatalf("写 go.mod: %v", err)
	}
	nested := filepath.Join(root, "tools", "buildhelper")
	if err := os.MkdirAll(nested, 0o755); err != nil {
		t.Fatalf("创建子目录: %v", err)
	}
	got, err := moduleRootFrom(nested)
	if err != nil {
		t.Fatalf("moduleRootFrom: %v", err)
	}
	if got != root {
		t.Fatalf("模块根 = %q, want %q", got, root)
	}
}

func TestResolvePath(t *testing.T) {
	t.Parallel()

	if got := resolvePath("/repo", "resources"); got != "/repo/resources" {
		t.Fatalf("相对路径 = %q", got)
	}
	if got := resolvePath("/repo", "/abs/resources"); got != "/abs/resources" {
		t.Fatalf("绝对路径 = %q", got)
	}
}
