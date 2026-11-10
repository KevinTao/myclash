package store

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

type sample struct {
	Name string `yaml:"name" json:"name"`
	Port int    `yaml:"port" json:"port"`
}

func TestWriteYAML_ThenReadYAML_RoundTrips(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "verge.yaml")
	want := sample{Name: "main", Port: 7897}
	if err := WriteYAML(path, want); err != nil {
		t.Fatalf("WriteYAML: %v", err)
	}

	var got sample
	if err := ReadYAML(path, &got); err != nil {
		t.Fatalf("ReadYAML: %v", err)
	}
	if got != want {
		t.Fatalf("读回 %+v, want %+v", got, want)
	}
}

func TestWriteFileAtomic_WhenInterrupted_LeavesOriginalIntact(t *testing.T) {
	path := filepath.Join(t.TempDir(), "verge.yaml")
	if err := WriteFileAtomic(path, []byte("name: original\n"), 0o600); err != nil {
		t.Fatalf("首次写入: %v", err)
	}

	original := beforeRename
	t.Cleanup(func() { beforeRename = original })
	beforeRename = func() error { return errors.New("模拟替换前崩溃") }

	if err := WriteFileAtomic(path, []byte("name: 更新的内容\n"), 0o600); err == nil {
		t.Fatal("WriteFileAtomic 应当返回注入的错误")
	}

	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("读取原文件: %v", err)
	}
	if string(got) != "name: original\n" {
		t.Fatalf("原文件被改动: %q", got)
	}
}

func TestWriteFileAtomic_KeepsBackupOfPreviousContent(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "verge.yaml")
	if err := WriteFileAtomic(path, []byte("v1"), 0o600); err != nil {
		t.Fatalf("首次写入: %v", err)
	}
	if err := WriteFileAtomic(path, []byte("v2"), 0o600); err != nil {
		t.Fatalf("第二次写入: %v", err)
	}

	backup, err := os.ReadFile(path + ".bak")
	if err != nil {
		t.Fatalf("读取备份: %v", err)
	}
	if string(backup) != "v1" {
		t.Fatalf("备份内容 = %q, want %q", backup, "v1")
	}
}

func TestWriteJSON_ThenReadJSON_RoundTrips(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "ui_state.json")
	want := sample{Name: "state", Port: 1}
	if err := WriteJSON(path, want); err != nil {
		t.Fatalf("WriteJSON: %v", err)
	}

	var got sample
	if err := ReadJSON(path, &got); err != nil {
		t.Fatalf("ReadJSON: %v", err)
	}
	if got != want {
		t.Fatalf("读回 %+v, want %+v", got, want)
	}
}

func TestReadYAML_MissingFile_ReturnsError(t *testing.T) {
	t.Parallel()

	var v sample
	if err := ReadYAML(filepath.Join(t.TempDir(), "nope.yaml"), &v); err == nil {
		t.Fatal("读取不存在的文件应当返回错误")
	}
}

func TestMergeYAMLKeepingUnknown_PreservesHandWrittenKeys(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "verge.yaml")
	original := "theme_mode: system\n# 用户手写的字段\ncustom_field: keep-me\n"
	if err := WriteFileAtomic(path, []byte(original), 0o600); err != nil {
		t.Fatalf("写入初始文件: %v", err)
	}

	next := map[string]any{"theme_mode": "dark"}
	if err := MergeYAMLKeepingUnknown(path, next); err != nil {
		t.Fatalf("MergeYAMLKeepingUnknown: %v", err)
	}

	var got map[string]any
	if err := ReadYAML(path, &got); err != nil {
		t.Fatalf("读回: %v", err)
	}
	if got["theme_mode"] != "dark" {
		t.Fatalf("theme_mode = %v, want dark", got["theme_mode"])
	}
	if got["custom_field"] != "keep-me" {
		t.Fatalf("未知字段被丢弃: %v", got)
	}
}

func TestMergeYAMLKeepingUnknown_CreatesFileWhenMissing(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "ui_state.json.yaml")
	if err := MergeYAMLKeepingUnknown(path, map[string]any{"language": "zh-Hans"}); err != nil {
		t.Fatalf("MergeYAMLKeepingUnknown: %v", err)
	}

	var got map[string]any
	if err := ReadYAML(path, &got); err != nil {
		t.Fatalf("读回: %v", err)
	}
	if got["language"] != "zh-Hans" {
		t.Fatalf("language = %v, want zh-Hans", got["language"])
	}
}
