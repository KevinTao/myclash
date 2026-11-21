package server

import (
	"os"
	"path/filepath"
	"testing"
)

// testRecord 构造一条指向临时数据目录的安装记录。
func testRecord(t *testing.T, dataDir string) InstallRecord {
	t.Helper()
	return InstallRecord{
		Version: "0.1.0",
		Proto:   1,
		AppPath: filepath.Join(dataDir, "MyClash"),
		DataDir: dataDir,
		UID:     uint32(os.Getuid()),
		GID:     uint32(os.Getgid()),
	}
}

func TestInstallRecord_Validate(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	good := testRecord(t, dir)
	if err := good.Validate(); err != nil {
		t.Fatalf("合法记录被拒: %v", err)
	}

	bad := map[string]func(*InstallRecord){
		"缺版本":        func(r *InstallRecord) { r.Version = "" },
		"缺协议":        func(r *InstallRecord) { r.Proto = 0 },
		"相对 appPath": func(r *InstallRecord) { r.AppPath = "MyClash" },
		"空 dataDir":  func(r *InstallRecord) { r.DataDir = "" },
	}
	for name, mutate := range bad {
		rec := good
		mutate(&rec)
		if err := rec.Validate(); err == nil {
			t.Fatalf("%s: 应拒绝", name)
		}
	}
}

func TestInstallRecord_AllowsPath(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	rec := testRecord(t, dir)

	if !rec.AllowsPath(filepath.Join(dir, "logs", "core.log")) {
		t.Fatal("数据目录内的新文件应被允许")
	}
	if rec.AllowsPath(filepath.Join(dir, "..", "escape.yaml")) {
		t.Fatal("../ 逃逸应被拒绝")
	}
	if rec.AllowsPath("/etc/passwd") {
		t.Fatal("数据目录外的路径应被拒绝")
	}

	outside := t.TempDir()
	link := filepath.Join(dir, "link")
	if err := os.Symlink(outside, link); err != nil {
		t.Skipf("无法创建符号链接: %v", err)
	}
	if rec.AllowsPath(filepath.Join(link, "secret.yaml")) {
		t.Fatal("符号链接逃逸应被拒绝")
	}
}

func TestInstallRecord_AllowsConfigPath(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	rec := testRecord(t, dir)

	if !rec.AllowsConfigPath(filepath.Join(dir, "clash-verge.yaml")) {
		t.Fatal("clash-verge.yaml 应被允许")
	}
	if !rec.AllowsConfigPath(filepath.Join(dir, "clash-verge-2.yaml")) {
		t.Fatal("clash-verge-2.yaml 应被允许")
	}
	if rec.AllowsConfigPath(filepath.Join(dir, "other.yaml")) {
		t.Fatal("非 clash-verge* 文件应被拒绝")
	}
	if rec.AllowsConfigPath(filepath.Join(dir, "clash-verge.yaml.bak")) {
		t.Fatal("非 .yaml 后缀应被拒绝")
	}
}

func TestInstallRecord_SaveLoadRoundTrip(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "install.json")
	rec := testRecord(t, t.TempDir())
	rec.InstalledAt = "2026-11-17T01:00:00Z"
	if err := SaveRecord(path, rec); err != nil {
		t.Fatalf("SaveRecord: %v", err)
	}
	got, err := LoadRecord(path)
	if err != nil {
		t.Fatalf("LoadRecord: %v", err)
	}
	if got.AppPath != rec.AppPath || got.DataDir != rec.DataDir || got.UID != rec.UID {
		t.Fatalf("读回 %+v, want %+v", got, rec)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("Stat: %v", err)
	}
	if info.Mode().Perm() != 0o644 {
		t.Fatalf("权限 = %v, want 0644", info.Mode().Perm())
	}
}

func TestInstallRecord_AllowsApp(t *testing.T) {
	t.Parallel()

	rec := testRecord(t, t.TempDir())
	if !rec.AllowsApp(rec.AppPath) {
		t.Fatal("同一路径应被允许")
	}
	if rec.AllowsApp(rec.AppPath + "-other") {
		t.Fatal("不同路径应被拒绝")
	}
}
