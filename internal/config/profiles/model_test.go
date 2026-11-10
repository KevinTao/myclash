package profiles_test

import (
	"path/filepath"
	"testing"

	"github.com/myclash/myclash/internal/config/profiles"
)

func sampleIndex() profiles.Index {
	return profiles.Index{
		Current: "a",
		Items: []profiles.Item{
			{UID: "a", Name: "机场 A", Type: profiles.SourceRemote, URL: "https://example.com/a", Status: profiles.StatusActive},
			{UID: "b", Name: "机场 B", Type: profiles.SourceLocal, Status: profiles.StatusPending},
		},
	}
}

func TestSaveIndex_ThenLoadIndex_RoundTrips(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "profiles.yaml")
	want := sampleIndex()
	if err := profiles.SaveIndex(path, want); err != nil {
		t.Fatalf("SaveIndex: %v", err)
	}

	got, err := profiles.LoadIndex(path)
	if err != nil {
		t.Fatalf("LoadIndex: %v", err)
	}
	if got.Current != want.Current || len(got.Items) != len(want.Items) {
		t.Fatalf("读回 %+v, want %+v", got, want)
	}
	if got.Items[0].Name != "机场 A" || got.Items[1].Type != profiles.SourceLocal {
		t.Fatalf("字段丢失：%+v", got.Items)
	}
}

func TestLoadIndex_MissingFile_ReturnsEmpty(t *testing.T) {
	t.Parallel()

	got, err := profiles.LoadIndex(filepath.Join(t.TempDir(), "profiles.yaml"))
	if err != nil {
		t.Fatalf("LoadIndex: %v", err)
	}
	if got.Current != "" || len(got.Items) != 0 {
		t.Fatalf("空索引期望零值，得到 %+v", got)
	}
}

func TestCurrentItem_ReturnsActiveItem(t *testing.T) {
	t.Parallel()

	idx := sampleIndex()
	got, ok := idx.CurrentItem()
	if !ok {
		t.Fatal("CurrentItem 应找到当前项")
	}
	if got.UID != "a" {
		t.Fatalf("UID = %q, want a", got.UID)
	}
}

func TestCurrentItem_DanglingCurrent_ReportsMissing(t *testing.T) {
	t.Parallel()

	idx := profiles.Index{Current: "ghost"}
	if _, ok := idx.CurrentItem(); ok {
		t.Fatal("Current 指向不存在的项时应返回 false")
	}
}

func TestUpsert_KeepsOrderWhenReplacing(t *testing.T) {
	t.Parallel()

	idx := sampleIndex()
	idx.Upsert(profiles.Item{UID: "a", Name: "机场 A（改名）", Status: profiles.StatusFailed})

	if len(idx.Items) != 2 {
		t.Fatalf("项数 = %d, want 2", len(idx.Items))
	}
	if idx.Items[0].Name != "机场 A（改名）" {
		t.Fatalf("替换后名称 = %q", idx.Items[0].Name)
	}
	if idx.Items[1].UID != "b" {
		t.Fatalf("顺序被打乱：%+v", idx.Items)
	}
}

func TestRemove_ClearsCurrentWhenRemovingIt(t *testing.T) {
	t.Parallel()

	idx := sampleIndex()
	idx.Remove("a")

	if idx.Current != "" {
		t.Fatalf("删除当前项后 Current 应为空，得到 %q", idx.Current)
	}
	if len(idx.Items) != 1 || idx.Items[0].UID != "b" {
		t.Fatalf("剩余项不符：%+v", idx.Items)
	}
}

func TestWriteBody_ThenReadBody_RoundTrips(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	want := []byte("proxies: []\n")
	if err := profiles.WriteBody(dir, "abc", want); err != nil {
		t.Fatalf("WriteBody: %v", err)
	}

	got, err := profiles.ReadBody(dir, "abc")
	if err != nil {
		t.Fatalf("ReadBody: %v", err)
	}
	if string(got) != string(want) {
		t.Fatalf("读回 %q, want %q", got, want)
	}
}
