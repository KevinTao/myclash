package backup

import (
	"archive/zip"
	"os"
	"path/filepath"
	"strings"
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
		"rules_config.yaml":  "prepend: []\n",
		"chains_config.yaml": "chains: []\n",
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
	if m.SchemaVersion != 2 || len(m.Files) != 8 {
		t.Fatalf("unexpected backup manifest: %+v", m)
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
	if _, err := Restore(dir2, filepath.Join(BackupsDir(dir2), imported.Name)); err != nil {
		t.Fatalf("restore imported backup: %v", err)
	}
	for name, want := range map[string]string{"rules_config.yaml": "prepend: []\n", "chains_config.yaml": "chains: []\n"} {
		got, err := os.ReadFile(filepath.Join(dir2, name))
		if err != nil || string(got) != want {
			t.Fatalf("%s after import and restore = %q, err=%v", name, got, err)
		}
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

func TestRestoreClearsOverlaysMissingFromBackup(t *testing.T) {
	dir := t.TempDir()
	e, err := Create(dir, CreateOptions{})
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"rules_config.yaml", "chains_config.yaml"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("{}\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := Restore(dir, filepath.Join(BackupsDir(dir), e.Name)); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"rules_config.yaml", "chains_config.yaml"} {
		if _, err := os.Stat(filepath.Join(dir, name)); !os.IsNotExist(err) {
			t.Fatalf("%s should be absent after restore, err=%v", name, err)
		}
	}
}

func TestRestoreRejectsIncompleteOrOldManifestBeforeChangingOverlays(t *testing.T) {
	for name, entries := range map[string]map[string]string{
		"old schema":        {ManifestFileName: `{"schema_version":1,"files":{}}`},
		"missing file list": {ManifestFileName: `{"schema_version":2}`},
		"unlisted overlay":  {ManifestFileName: `{"schema_version":2,"files":{}}`, "rules_config.yaml": "{}\n"},
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			overlay := filepath.Join(dir, "rules_config.yaml")
			const original = "prepend: []\n"
			if err := os.WriteFile(overlay, []byte(original), 0o600); err != nil {
				t.Fatal(err)
			}
			archive := filepath.Join(dir, "invalid.zip")
			f, err := os.Create(archive)
			if err != nil {
				t.Fatal(err)
			}
			zw := zip.NewWriter(f)
			for name, body := range entries {
				w, err := zw.Create(name)
				if err != nil {
					t.Fatal(err)
				}
				if _, err := w.Write([]byte(body)); err != nil {
					t.Fatal(err)
				}
			}
			if err := zw.Close(); err != nil {
				t.Fatal(err)
			}
			if err := f.Close(); err != nil {
				t.Fatal(err)
			}
			if _, err := Restore(dir, archive); err == nil {
				t.Fatal("accepted invalid backup")
			}
			got, err := os.ReadFile(overlay)
			if err != nil || string(got) != original {
				t.Fatalf("existing overlay changed: %q, err=%v", got, err)
			}
		})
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
	_, _ = w2.Write([]byte(`{"schema_version":2,"files":{"verge.yaml":"deadbeef"}}`))
	_ = zw2.Close()
	_ = f2.Close()
	if _, err := ValidateZip(badHashPath); err == nil || !strings.Contains(err.Error(), "校验和不匹配") {
		t.Fatalf("expected checksum mismatch error, got %v", err)
	}
}
