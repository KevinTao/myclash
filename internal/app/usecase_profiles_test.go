package app

import (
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

func TestDeleteProfiles_CurrentFallsBack(t *testing.T) {
	a, dir := newProfilesTestApp(t)
	dir2 := dir
	_ = dir2

	// 直接构造三份配置，避免依赖启动内核。
	idx := profiles.Index{}
	for _, uid := range []string{"a", "b", "c"} {
		it := profiles.Item{UID: uid, Name: uid, Type: profiles.SourceLocal, URL: uid, File: uid + ".yaml", Status: profiles.StatusActive}
		if err := profiles.WriteBody(dir, uid, []byte("proxies: []\n")); err != nil {
			t.Fatal(err)
		}
		idx.Items = append(idx.Items, it)
	}
	idx.Current = "b"
	if err := profiles.SaveIndex(profiles.IndexPath(dir), idx); err != nil {
		t.Fatal(err)
	}
	a.RefreshProfiles()
	a.flush()
	// 不断言内核启动，去掉内核避免异步写盘与 TempDir 清理竞争。
	a.SetKernel(nil, nil, 0)

	a.DeleteProfiles([]string{"b"})
	a.flush()

	got, err := profiles.LoadIndex(profiles.IndexPath(dir))
	if err != nil {
		t.Fatal(err)
	}
	if got.Current == "b" || got.Current == "" {
		t.Fatalf("当前项 = %q, 应回退到相邻项", got.Current)
	}
	if _, err := os.Stat(profiles.BodyPath(dir, "b")); !os.IsNotExist(err) {
		t.Fatalf("删除后正文仍存在: %v", err)
	}
}

func TestReorderProfiles_Persists(t *testing.T) {
	a, dir := newProfilesTestApp(t)
	idx := profiles.Index{Items: []profiles.Item{
		{UID: "a", Name: "a", Type: profiles.SourceLocal, URL: "a", File: "a.yaml"},
		{UID: "b", Name: "b", Type: profiles.SourceLocal, URL: "b", File: "b.yaml"},
	}}
	if err := profiles.SaveIndex(profiles.IndexPath(dir), idx); err != nil {
		t.Fatal(err)
	}

	a.ReorderProfiles(0, 1)
	a.flush()

	got, err := profiles.LoadIndex(profiles.IndexPath(dir))
	if err != nil {
		t.Fatal(err)
	}
	if got.Items[0].UID != "b" || got.Items[1].UID != "a" {
		t.Fatalf("顺序 = %+v", got.Items)
	}
	if _, err := os.Stat(filepath.Join(dir, "profiles.yaml")); err != nil {
		t.Fatal(err)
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
