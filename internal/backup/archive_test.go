package backup

import (
	"archive/zip"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func seedDataDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	files := map[string]string{
		"clash-verge.yaml":   "mixed-port: 7897\n",
		"verge.yaml":         "theme_mode: dark\n",
		"dns_config.yaml":    "enable: true\n",
		"profiles.yaml":      "current: u1\n",
		"profiles/u1.yaml":   "proxies: []\n",
		"profiles/u2.yaml":   "proxies: []\n",
		"logs/myclash.log":   "should-not-be-backed-up\n",
		"random-ignored.txt": "ignored\n",
	}
	for rel, body := range files {
		p := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func TestCreateListRestoreExportImportAndPrune(t *testing.T) {
	t.Parallel()
	dir := seedDataDir(t)
	now := time.Date(2026, 11, 25, 10, 0, 0, 0, time.UTC)

	entry, err := Create(dir, CreateOptions{
		AppVersion: "0.6.0",
		Now:        func() time.Time { return now },
	})
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	zipPath := filepath.Join(BackupsDir(dir), entry.Name)
	m, err := ValidateZip(zipPath)
	if err != nil {
		t.Fatalf("ValidateZip: %v", err)
	}
	if len(m.Files) != 6 {
		t.Fatalf("backed up files = %d, want 6 (%v)", len(m.Files), m.Files)
	}

	// 篡改文件后恢复，应完整还原。
	if err := os.WriteFile(filepath.Join(dir, "verge.yaml"), []byte("theme_mode: light\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Restore(dir, zipPath); err != nil {
		t.Fatalf("Restore: %v", err)
	}
	gotVerge, err := os.ReadFile(filepath.Join(dir, "verge.yaml"))
	if err != nil || string(gotVerge) != "theme_mode: dark\n" {
		t.Fatalf("verge.yaml not restored: %q (err=%v)", gotVerge, err)
	}

	// 导出与导入到另一个数据目录。
	exportPath := filepath.Join(t.TempDir(), "exported.zip")
	if err := ExportLocal(dir, entry.Name, exportPath); err != nil {
		t.Fatalf("ExportLocal: %v", err)
	}
	dir2 := t.TempDir()
	imported, err := ImportLocal(dir2, exportPath)
	if err != nil || imported.Name != "exported.zip" {
		t.Fatalf("ImportLocal: err=%v entry=%+v", err, imported)
	}

	// 自动备份滚动清理：创建 4 个自动备份，MaxAuto=2，仅保留 2 个自动 + 1 个手动。
	for i := 1; i <= 4; i++ {
		ts := now.Add(time.Duration(i) * time.Minute)
		if _, err := Create(dir, CreateOptions{
			AppVersion: "0.6.0",
			Auto:       true,
			MaxAuto:    2,
			Now:        func() time.Time { return ts },
		}); err != nil {
			t.Fatalf("Create auto %d: %v", i, err)
		}
	}
	list, err := ListLocal(dir)
	if err != nil {
		t.Fatalf("ListLocal: %v", err)
	}
	if len(list) != 3 {
		t.Fatalf("list len = %d, want 3 (1 manual + 2 auto): %+v", len(list), list)
	}
	if err := DeleteLocal(dir, entry.Name); err != nil {
		t.Fatalf("DeleteLocal: %v", err)
	}
}

func TestValidateZip_RejectsZipSlipAndTamperedHash(t *testing.T) {
	t.Parallel()

	// 1. zip-slip 路径穿越
	slipPath := filepath.Join(t.TempDir(), "slip.zip")
	f, err := os.Create(slipPath)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	w, _ := zw.Create("../evil.yaml")
	_, _ = w.Write([]byte("evil"))
	_ = zw.Close()
	_ = f.Close()
	if _, err := ValidateZip(slipPath); err == nil {
		t.Fatal("expected zip-slip rejection")
	}

	// 2. 校验和不匹配
	badHashPath := filepath.Join(t.TempDir(), "badhash.zip")
	f2, err := os.Create(badHashPath)
	if err != nil {
		t.Fatal(err)
	}
	zw2 := zip.NewWriter(f2)
	w1, _ := zw2.Create("verge.yaml")
	_, _ = w1.Write([]byte("tampered"))
	w2, _ := zw2.Create(ManifestFileName)
	_, _ = w2.Write([]byte(`{"schema_version":1,"files":{"verge.yaml":"deadbeef"}}`))
	_ = zw2.Close()
	_ = f2.Close()
	if _, err := ValidateZip(badHashPath); err == nil {
		t.Fatal("expected checksum mismatch error")
	}
}
