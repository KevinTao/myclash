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

func uidOrder(idx profiles.Index) []string {
	out := make([]string, 0, len(idx.Items))
	for _, it := range idx.Items {
		out = append(out, it.UID)
	}
	return out
}

func TestMoveMany_MovesRowsTogetherBeforeTarget(t *testing.T) {
	t.Parallel()

	idx := profiles.Index{Items: []profiles.Item{{UID: "a"}, {UID: "b"}, {UID: "c"}, {UID: "d"}}}
	if err := idx.MoveMany([]int{0, 2}, 3); err != nil {
		t.Fatalf("MoveMany: %v", err)
	}
	got, want := uidOrder(idx), []string{"b", "a", "c", "d"}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("顺序 = %v, want %v", got, want)
		}
	}
}

func TestMoveMany_EndAppendsRows(t *testing.T) {
	t.Parallel()

	idx := profiles.Index{Items: []profiles.Item{{UID: "a"}, {UID: "b"}, {UID: "c"}}}
	if err := idx.MoveMany([]int{1}, 3); err != nil {
		t.Fatalf("MoveMany: %v", err)
	}
	got, want := uidOrder(idx), []string{"a", "c", "b"}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("顺序 = %v, want %v", got, want)
		}
	}
}

func TestMoveMany_InvalidInputDoesNotChange(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name string
		rows []int
		to   int
	}{
		{"空选择", nil, 0},
		{"重复下标", []int{0, 0}, 2},
		{"源越界", []int{4}, 1},
		{"负下标", []int{-1}, 1},
		{"目标越界", []int{0}, 5},
		{"负目标", []int{0}, -1},
	}
	for _, tc := range cases {
		idx := profiles.Index{Items: []profiles.Item{{UID: "a"}, {UID: "b"}, {UID: "c"}}}
		if err := idx.MoveMany(tc.rows, tc.to); err == nil {
			t.Fatalf("%s：应报错", tc.name)
		}
		if got := uidOrder(idx); len(got) != 3 || got[0] != "a" || got[1] != "b" || got[2] != "c" {
			t.Fatalf("%s：顺序被改动 %v", tc.name, got)
		}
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

func TestItemValidate_RejectsPathTraversal(t *testing.T) {
	t.Parallel()

	cases := []profiles.Item{
		{UID: "../evil", Name: "bad", Type: profiles.SourceLocal},
		{UID: "ok", Name: "bad", Type: profiles.SourceLocal, File: "../secret.yaml"},
		{UID: "ok", Name: "bad", Type: profiles.SourceLocal, File: "sub/dir.yaml"},
	}
	for _, it := range cases {
		if err := it.Validate(); err == nil {
			t.Fatalf("应拒绝越界路径 %+v", it)
		}
	}
}

func TestItemBody_HonorsCustomFile(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	it := profiles.Item{UID: "u1", File: "verge-custom.yaml"}
	want := []byte("mode: rule\n")
	if err := profiles.WriteItemBody(dir, it, want); err != nil {
		t.Fatalf("WriteItemBody: %v", err)
	}
	got, err := profiles.ReadItemBody(dir, it)
	if err != nil {
		t.Fatalf("ReadItemBody: %v", err)
	}
	if string(got) != string(want) {
		t.Fatalf("ReadItemBody = %q, want %q", got, want)
	}
}
