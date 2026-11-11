package profiles_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/myclash/myclash/internal/config/profiles"
)

func TestLoadIndex_NormalizesDefaults(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "profiles.yaml")
	raw := "current: a\nitems:\n  - uid: a\n    name: A\n    type: remote\n    url: https://example.com/a\n"
	if err := os.WriteFile(path, []byte(raw), 0o600); err != nil {
		t.Fatal(err)
	}

	idx, err := profiles.LoadIndex(path)
	if err != nil {
		t.Fatalf("LoadIndex: %v", err)
	}
	it := idx.Items[0]
	if it.File != "a.yaml" {
		t.Fatalf("File = %q, want a.yaml", it.File)
	}
	if it.Option.UpdateInterval != profiles.DefaultInterval || it.Option.Timeout != profiles.DefaultTimeout {
		t.Fatalf("Option 默认值未补齐：%+v", it.Option)
	}
	if !it.Option.AutoUpdateEnabled() {
		t.Fatal("远程配置应默认开启自动更新")
	}
}

func TestSaveIndex_PreservesUnknownKeysAndComments(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "profiles.yaml")
	raw := `# 顶部注释
current: a
custom: keep-me
items:
  - uid: a
    name: 旧名称
    type: remote
    url: https://example.com/a
    custom_item: keep-item # 条目注释
`
	if err := os.WriteFile(path, []byte(raw), 0o600); err != nil {
		t.Fatal(err)
	}

	idx, err := profiles.LoadIndex(path)
	if err != nil {
		t.Fatalf("LoadIndex: %v", err)
	}
	idx.Items[0].Name = "新名称"
	if err := profiles.SaveIndex(path, idx); err != nil {
		t.Fatalf("SaveIndex: %v", err)
	}

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	out := string(data)
	for _, want := range []string{"custom: keep-me", "custom_item: keep-item", "# 顶部注释", "# 条目注释", "新名称"} {
		if !strings.Contains(out, want) {
			t.Fatalf("保存后缺少 %q，输出：\n%s", want, out)
		}
	}
	if strings.Contains(out, "旧名称") {
		t.Fatalf("旧名称仍存在：\n%s", out)
	}
}

func TestMove_ReordersItems(t *testing.T) {
	t.Parallel()

	idx := profiles.Index{Items: []profiles.Item{
		{UID: "a"}, {UID: "b"}, {UID: "c"},
	}}
	if err := idx.Move(0, 2); err != nil {
		t.Fatalf("Move: %v", err)
	}
	got := []string{idx.Items[0].UID, idx.Items[1].UID, idx.Items[2].UID}
	want := []string{"b", "c", "a"}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("顺序 = %v, want %v", got, want)
		}
	}
}

func TestMove_OutOfRange_DoesNotChange(t *testing.T) {
	t.Parallel()

	idx := profiles.Index{Items: []profiles.Item{{UID: "a"}, {UID: "b"}}}
	if err := idx.Move(-1, 0); err == nil {
		t.Fatal("越界应报错")
	}
	if err := idx.Move(0, 9); err == nil {
		t.Fatal("越界应报错")
	}
	if idx.Items[0].UID != "a" || idx.Items[1].UID != "b" {
		t.Fatalf("越界后顺序被改动：%+v", idx.Items)
	}
}

func TestRemoveMany_ClearsCurrentAndReturnsRemoved(t *testing.T) {
	t.Parallel()

	idx := profiles.Index{Current: "b", Items: []profiles.Item{
		{UID: "a"}, {UID: "b"}, {UID: "c"},
	}}
	removed := idx.RemoveMany([]string{"b", "c"})
	if len(removed) != 2 {
		t.Fatalf("removed = %d, want 2", len(removed))
	}
	if idx.Current != "" {
		t.Fatalf("Current = %q, want empty", idx.Current)
	}
	if len(idx.Items) != 1 || idx.Items[0].UID != "a" {
		t.Fatalf("剩余项 = %+v", idx.Items)
	}
}

func TestFindByURL(t *testing.T) {
	t.Parallel()

	idx := profiles.Index{Items: []profiles.Item{
		{UID: "a", URL: "https://example.com/a"},
	}}
	it, at := idx.FindByURL(" https://example.com/a ")
	if at != 0 || it.UID != "a" {
		t.Fatalf("FindByURL 返回 %+v, at=%d", it, at)
	}
	if _, at := idx.FindByURL("https://example.com/b"); at != -1 {
		t.Fatalf("不存在的 URL 应对应 -1，得到 %d", at)
	}
}

func TestItemValidate(t *testing.T) {
	t.Parallel()

	valid := profiles.Item{
		UID: "a", Name: "A", Type: profiles.SourceRemote,
		URL:    "https://example.com/a",
		Option: profiles.Option{UpdateInterval: 1440, Timeout: 30},
	}
	if err := valid.Validate(); err != nil {
		t.Fatalf("有效项被拒绝：%v", err)
	}

	bad := valid
	bad.Name = ""
	if err := bad.Validate(); err == nil {
		t.Fatal("空名称应被拒绝")
	}
	bad = valid
	bad.Type = profiles.SourceLocal
	bad.URL = ""
	if err := bad.Validate(); err == nil {
		t.Fatal("本地项缺少来源路径应被拒绝")
	}
}

func TestSaveIndex_ClearsManagedKeysWhenEmpty(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "profiles.yaml")
	raw := `current: a
items:
  - uid: a
    name: A
    type: remote
    url: https://example.com/a
    status: active
    last_error: boom
    last_failed_at: 1800000000
    editable: true
    option:
      update_interval: 1440
      timeout: 30
      with_proxy: true
      enable_merge: true
    extra:
      update_retry: "1"
      next_attempt: "1800000600"
    custom_item: keep-item
`
	if err := os.WriteFile(path, []byte(raw), 0o600); err != nil {
		t.Fatal(err)
	}

	idx, err := profiles.LoadIndex(path)
	if err != nil {
		t.Fatalf("LoadIndex: %v", err)
	}
	it := idx.Items[0]
	it.LastError = ""
	it.LastFailedAt = 0
	it.Editable = false
	it.Option.WithProxy = false
	it.Option.EnableMerge = nil
	it.Extra = nil
	idx.Items[0] = it
	if err := profiles.SaveIndex(path, idx); err != nil {
		t.Fatalf("SaveIndex: %v", err)
	}

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	out := string(data)
	for _, gone := range []string{"last_error", "last_failed_at", "editable", "with_proxy", "enable_merge", "update_retry", "next_attempt"} {
		if strings.Contains(out, gone) {
			t.Fatalf("清空后仍保留 %q，输出：\n%s", gone, out)
		}
	}
	if !strings.Contains(out, "custom_item: keep-item") {
		t.Fatalf("未知键被误删：\n%s", out)
	}
}
