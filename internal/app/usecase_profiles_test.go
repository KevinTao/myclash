package app

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/myclash/myclash/internal/config/profiles"
)

func newProfilesTestApp(t *testing.T) (*App, string) {
	t.Helper()
	dir := t.TempDir()
	a := New()
	a.schedule = func(*App) {}
	a.SetDataDir(dir)
	// 这些用例只断言索引与正文；不注入内核，避免后台启动与临时目录清理竞争。
	a.SetKernel(nil, nil, 0)
	return a, dir
}

func TestCreateLocalProfile_WritesIndexAndBody(t *testing.T) {
	a, dir := newProfilesTestApp(t)
	a.CreateLocalProfile("Demo")
	a.flush()

	idx, err := profiles.LoadIndex(profiles.IndexPath(dir))
	if err != nil {
		t.Fatalf("LoadIndex: %v", err)
	}
	if len(idx.Items) != 1 || idx.Current != idx.Items[0].UID {
		t.Fatalf("索引 = %+v", idx)
	}
	if _, err := profiles.ReadBody(dir, idx.Current); err != nil {
		t.Fatalf("正文未写入: %v", err)
	}
	if got := a.Snapshot().Profiles.Rows; len(got) != 1 || !got[0].IsCurrent {
		t.Fatalf("快照行 = %+v", got)
	}
}

// seedProfiles 写入按 uids 顺序的本地配置与索引，并设置当前项。
func seedProfiles(t *testing.T, dir, current string, uids ...string) {
	t.Helper()
	idx := profiles.Index{Current: current}
	for _, uid := range uids {
		it := profiles.Item{
			UID: uid, Name: uid, Type: profiles.SourceLocal, URL: uid,
			File: uid + ".yaml", Status: profiles.StatusActive,
		}
		if err := profiles.WriteBody(dir, uid, []byte("proxies: []\n")); err != nil {
			t.Fatalf("WriteBody(%s): %v", uid, err)
		}
		idx.Items = append(idx.Items, it)
	}
	if err := profiles.SaveIndex(profiles.IndexPath(dir), idx); err != nil {
		t.Fatalf("SaveIndex: %v", err)
	}
}

// writeTestFile 创建父目录并写入测试文件。
func writeTestFile(t *testing.T, path string, data []byte) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
}

// loadTestIndex 读取索引并在失败时终止用例。
func loadTestIndex(t *testing.T, dir string) profiles.Index {
	t.Helper()
	idx, err := profiles.LoadIndex(profiles.IndexPath(dir))
	if err != nil {
		t.Fatalf("LoadIndex: %v", err)
	}
	return idx
}

func TestDeleteProfiles_CurrentFallsBackToNextThenPrevious(t *testing.T) {
	a, dir := newProfilesTestApp(t)
	seedProfiles(t, dir, "b", "a", "b", "c")
	// 去掉内核，避免异步启动写盘与 TempDir 清理竞争。
	a.SetKernel(nil, nil, 0)

	if err := a.DeleteProfiles([]string{"b"}); err != nil {
		t.Fatalf("删除 b: %v", err)
	}
	if got := loadTestIndex(t, dir); got.Current != "c" {
		t.Fatalf("删除中间当前项后 Current = %q, want c", got.Current)
	}

	if err := a.DeleteProfiles([]string{"c"}); err != nil {
		t.Fatalf("删除 c: %v", err)
	}
	if got := loadTestIndex(t, dir); got.Current != "a" {
		t.Fatalf("删除末尾当前项后 Current = %q, want a", got.Current)
	}

	if err := a.DeleteProfiles([]string{"a"}); err != nil {
		t.Fatalf("删除 a: %v", err)
	}
	if got := loadTestIndex(t, dir); got.Current != "" || len(got.Items) != 0 {
		t.Fatalf("删除最后一项后索引 = %+v", got)
	}
}

func TestDeleteProfiles_BatchRemovesFilesWithoutOrphans(t *testing.T) {
	a, dir := newProfilesTestApp(t)
	seedProfiles(t, dir, "a", "a", "b", "c")
	writeTestFile(t, profiles.MergePath(dir, "a"), []byte("dns: {}\n"))
	writeTestFile(t, profiles.ScriptPath(dir, "a"), []byte("function main() {}\n"))
	writeTestFile(t, profiles.IconPath(dir, "a", ".png"), []byte("png"))
	writeTestFile(t, profiles.IconPath(dir, "c", ".png"), []byte("keep"))
	keep := filepath.Join(profiles.ProfilesDir(dir), "keep.yaml")
	writeTestFile(t, keep, []byte("untouched\n"))
	a.SetKernel(nil, nil, 0)

	if err := a.DeleteProfiles([]string{"a", "b"}); err != nil {
		t.Fatalf("批量删除: %v", err)
	}

	idx := loadTestIndex(t, dir)
	if len(idx.Items) != 1 || idx.Items[0].UID != "c" || idx.Current != "c" {
		t.Fatalf("删除后索引 = %+v", idx)
	}
	for _, path := range []string{
		profiles.BodyPath(dir, "a"), profiles.MergePath(dir, "a"),
		profiles.ScriptPath(dir, "a"), profiles.IconPath(dir, "a", ".png"),
		profiles.BodyPath(dir, "b"),
	} {
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Fatalf("被删配置的文件仍存在：%s (%v)", path, err)
		}
	}
	for _, path := range []string{
		profiles.BodyPath(dir, "c"), profiles.IconPath(dir, "c", ".png"), keep,
	} {
		if _, err := os.Stat(path); err != nil {
			t.Fatalf("无关文件被删除：%s (%v)", path, err)
		}
	}

	a.flush()
	if got := a.Snapshot().Profiles; got.Current != "c" || len(got.Rows) != 1 || got.Rows[0].UID != "c" {
		t.Fatalf("快照未刷新：%+v", got)
	}
}

func TestDeleteProfiles_RollsBackWhenFileRemovalFails(t *testing.T) {
	a, dir := newProfilesTestApp(t)
	seedProfiles(t, dir, "a", "a", "b")
	writeTestFile(t, profiles.MergePath(dir, "a"), []byte("dns: {}\n"))
	writeTestFile(t, profiles.IconPath(dir, "a", ".png"), []byte("png"))
	// b 的正文换成非空目录，删除必然失败，用于验证前面的删除被回滚。
	if err := os.Remove(profiles.BodyPath(dir, "b")); err != nil {
		t.Fatal(err)
	}
	writeTestFile(t, filepath.Join(profiles.BodyPath(dir, "b"), "child"), []byte("x"))
	a.SetKernel(nil, nil, 0)

	if err := a.DeleteProfiles([]string{"a", "b"}); err == nil {
		t.Fatal("文件删除失败时应返回错误")
	}

	idx := loadTestIndex(t, dir)
	if len(idx.Items) != 2 || idx.Items[0].UID != "a" || idx.Items[1].UID != "b" || idx.Current != "a" {
		t.Fatalf("失败后索引被改动：%+v", idx)
	}
	body, err := profiles.ReadBody(dir, "a")
	if err != nil || string(body) != "proxies: []\n" {
		t.Fatalf("正文未回滚：%q (%v)", body, err)
	}
	for _, path := range []string{profiles.MergePath(dir, "a"), profiles.IconPath(dir, "a", ".png")} {
		if _, err := os.Stat(path); err != nil {
			t.Fatalf("回滚后文件缺失：%s (%v)", path, err)
		}
	}
}

func TestDeleteProfiles_RollsBackWhenIndexSaveFails(t *testing.T) {
	a, dir := newProfilesTestApp(t)
	seedProfiles(t, dir, "a", "a", "b")
	a.SetKernel(nil, nil, 0)
	// 数据目录去掉写权限，正文仍可删除（profiles/ 自己可写），但索引写不进去。
	if err := os.Chmod(dir, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o700) })

	if err := a.DeleteProfiles([]string{"a"}); err == nil {
		t.Fatal("索引写入失败时应返回错误")
	}
	if _, err := profiles.ReadBody(dir, "a"); err != nil {
		t.Fatalf("索引写入失败后正文未回滚：%v", err)
	}
	idx := loadTestIndex(t, dir)
	if len(idx.Items) != 2 || idx.Current != "a" {
		t.Fatalf("索引被改动：%+v", idx)
	}
}

func TestDeleteProfiles_BatchWithoutCurrent_KeepsCurrent(t *testing.T) {
	a, dir := newProfilesTestApp(t)
	seedProfiles(t, dir, "b", "a", "b", "c")
	a.SetKernel(nil, nil, 0)

	if err := a.DeleteProfiles([]string{"a", "c"}); err != nil {
		t.Fatalf("批量删除: %v", err)
	}
	if got := loadTestIndex(t, dir); got.Current != "b" || len(got.Items) != 1 {
		t.Fatalf("不含当前项的批量删除后索引 = %+v", got)
	}
}

func TestProfileDeleteSummary_ReportsCountAndCurrent(t *testing.T) {
	a, dir := newProfilesTestApp(t)
	seedProfiles(t, dir, "b", "a", "b", "c")

	if n, current := a.ProfileDeleteSummary([]string{"a", "b"}); n != 2 || !current {
		t.Fatalf("含当前项：n=%d current=%v", n, current)
	}
	if n, current := a.ProfileDeleteSummary([]string{"a", "ghost"}); n != 1 || current {
		t.Fatalf("不含当前项：n=%d current=%v", n, current)
	}
	if n, current := a.ProfileDeleteSummary(nil); n != 0 || current {
		t.Fatalf("空选择：n=%d current=%v", n, current)
	}
}

func TestReorderProfiles_PersistsOrderAndKeepsNodeData(t *testing.T) {
	a, dir := newProfilesTestApp(t)
	raw := `current: a
items:
  # 第一份
  - uid: a
    name: a
    type: local
    url: a
    file: a.yaml
    status: active
    future_field: keep-me
  - uid: b
    name: b
    type: local
    url: b
    file: b.yaml
    status: active
  - uid: c
    name: c
    type: local
    url: c
    file: c.yaml
    status: active
`
	writeTestFile(t, profiles.IndexPath(dir), []byte(raw))

	if err := a.ReorderProfiles(0, 2); err != nil {
		t.Fatalf("ReorderProfiles: %v", err)
	}

	idx := loadTestIndex(t, dir)
	got := []string{idx.Items[0].UID, idx.Items[1].UID, idx.Items[2].UID}
	want := []string{"b", "c", "a"}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("顺序 = %v, want %v", got, want)
		}
	}
	if idx.Current != "a" {
		t.Fatalf("排序不应改变 Current：%q", idx.Current)
	}
	data, err := os.ReadFile(profiles.IndexPath(dir))
	if err != nil {
		t.Fatal(err)
	}
	for _, keep := range []string{"future_field: keep-me", "# 第一份"} {
		if !bytes.Contains(data, []byte(keep)) {
			t.Fatalf("排序丢失了 %q：\n%s", keep, data)
		}
	}
}

func TestReorderProfiles_InvalidIndexKeepsFile(t *testing.T) {
	a, dir := newProfilesTestApp(t)
	seedProfiles(t, dir, "a", "a", "b")
	before, err := os.ReadFile(profiles.IndexPath(dir))
	if err != nil {
		t.Fatal(err)
	}

	if err := a.ReorderProfiles(-1, 1); err == nil {
		t.Fatal("负下标应报错")
	}
	if err := a.ReorderProfiles(0, 9); err == nil {
		t.Fatal("目标越界应报错")
	}
	after, err := os.ReadFile(profiles.IndexPath(dir))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(before, after) {
		t.Fatalf("非法排序写动了索引：\n%s", after)
	}
}

func TestReorderProfilesMany_MovesRowsTogether(t *testing.T) {
	a, dir := newProfilesTestApp(t)
	seedProfiles(t, dir, "", "a", "b", "c", "d")

	if err := a.ReorderProfilesMany([]int{0, 2}, 3); err != nil {
		t.Fatalf("ReorderProfilesMany: %v", err)
	}
	idx := loadTestIndex(t, dir)
	got := []string{idx.Items[0].UID, idx.Items[1].UID, idx.Items[2].UID, idx.Items[3].UID}
	want := []string{"b", "a", "c", "d"}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("顺序 = %v, want %v", got, want)
		}
	}

	if err := a.ReorderProfilesMany([]int{0}, 4); err != nil {
		t.Fatalf("ReorderProfilesMany 到末尾: %v", err)
	}
	idx = loadTestIndex(t, dir)
	got = []string{idx.Items[0].UID, idx.Items[1].UID, idx.Items[2].UID, idx.Items[3].UID}
	want = []string{"a", "c", "d", "b"}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("末尾排序 = %v, want %v", got, want)
		}
	}
}

func TestImportSwitchRestart_KeepsCurrent(t *testing.T) {
	dir := t.TempDir()
	srv := func(body string) *httptest.Server {
		return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			_, _ = w.Write([]byte(body))
		}))
	}
	a1 := srv("proxies:\n  - name: a\n")
	defer a1.Close()
	b1 := srv("proxies:\n  - name: b\n")
	defer b1.Close()

	im := NewImporter(dir)
	first, err := im.ImportURL(context.Background(), a1.URL)
	if err != nil {
		t.Fatal(err)
	}
	second, err := im.ImportURL(context.Background(), b1.URL)
	if err != nil {
		t.Fatal(err)
	}

	app1 := New()
	app1.schedule = func(*App) {}
	app1.SetDataDir(dir)
	app1.SetKernel(&fakeEngine{}, &fakeKernelClient{}, 7897)
	app1.RefreshProfiles()
	app1.flush()
	if got := app1.Snapshot().Profiles.Current; got != second.UID {
		t.Fatalf("首次启动 Current = %q, want %q", got, second.UID)
	}

	app2 := New()
	app2.schedule = func(*App) {}
	app2.SetDataDir(dir)
	app2.SetKernel(&fakeEngine{}, &fakeKernelClient{}, 7897)
	app2.Restore()
	app2.flush()
	snap := app2.Snapshot()
	if snap.Profiles.Current != second.UID {
		t.Fatalf("重启后 Current = %q, want %q", snap.Profiles.Current, second.UID)
	}
	if len(snap.Profiles.Rows) != 2 || snap.Profiles.Rows[0].UID != first.UID {
		t.Fatalf("重启后列表 = %+v", snap.Profiles.Rows)
	}
}
