package app

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/myclash/myclash/internal/config/profiles"
	"github.com/myclash/myclash/internal/errs"
)

func TestImportURL_Success_ActivatesItem(t *testing.T) {
	t.Parallel()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("proxies:\n  - name: a\n"))
	}))
	t.Cleanup(srv.Close)

	dir := t.TempDir()
	im := NewImporter(dir)

	item, err := im.ImportURL(context.Background(), srv.URL)
	if err != nil {
		t.Fatalf("ImportURL: %v", err)
	}
	if item.Status != profiles.StatusActive {
		t.Fatalf("状态 = %q, want %q", item.Status, profiles.StatusActive)
	}

	idx, err := profiles.LoadIndex(filepath.Join(dir, "profiles.yaml"))
	if err != nil {
		t.Fatalf("读取索引: %v", err)
	}
	if idx.Current != item.UID {
		t.Fatalf("Current = %q, want %q", idx.Current, item.UID)
	}
	body, err := profiles.ReadBody(dir, item.UID)
	if err != nil {
		t.Fatalf("读取正文: %v", err)
	}
	if len(body) == 0 {
		t.Fatal("正文为空")
	}
}

func TestImportURL_Failure_KeepsPreviousCurrent(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	im := NewImporter(dir)
	ok := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("proxies: []\n"))
	}))
	t.Cleanup(ok.Close)

	first, err := im.ImportURL(context.Background(), ok.URL)
	if err != nil {
		t.Fatalf("首次导入: %v", err)
	}

	bad := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	t.Cleanup(bad.Close)

	if _, err := im.ImportURL(context.Background(), bad.URL); err == nil {
		t.Fatal("失败导入应返回错误")
	} else if got := errs.KindOf(err); got != errs.KindNetwork {
		t.Fatalf("KindOf = %q, want %q", got, errs.KindNetwork)
	}

	idx, err := profiles.LoadIndex(filepath.Join(dir, "profiles.yaml"))
	if err != nil {
		t.Fatalf("读取索引: %v", err)
	}
	if idx.Current != first.UID {
		t.Fatalf("失败后 Current = %q, want %q（不得破坏已有配置）", idx.Current, first.UID)
	}
}

func TestImportFile_Success(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	src := filepath.Join(dir, "sample.yaml")
	if err := os.WriteFile(src, []byte("proxies: []\n"), 0o600); err != nil {
		t.Fatalf("写样例行: %v", err)
	}

	im := NewImporter(dir)
	item, err := im.ImportFile(context.Background(), src)
	if err != nil {
		t.Fatalf("ImportFile: %v", err)
	}
	if item.Name != "sample" {
		t.Fatalf("Name = %q, want sample", item.Name)
	}
	if item.Type != profiles.SourceLocal {
		t.Fatalf("Type = %q, want %q", item.Type, profiles.SourceLocal)
	}
}

func TestImportFile_MissingFile_IsInvalidConfig(t *testing.T) {
	t.Parallel()

	im := NewImporter(t.TempDir())
	_, err := im.ImportFile(context.Background(), filepath.Join(t.TempDir(), "nope.yaml"))
	if got := errs.KindOf(err); got != errs.KindInvalidConfig {
		t.Fatalf("KindOf = %q, want %q", got, errs.KindInvalidConfig)
	}
}

func TestActivate_UnknownUID_KeepsCurrent(t *testing.T) {
	t.Parallel()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("proxies: []\n"))
	}))
	t.Cleanup(srv.Close)

	dir := t.TempDir()
	im := NewImporter(dir)
	item, err := im.ImportURL(context.Background(), srv.URL)
	if err != nil {
		t.Fatalf("导入: %v", err)
	}

	if err := im.Activate("ghost"); err == nil {
		t.Fatal("切换不存在的配置应报错")
	}

	idx, err := profiles.LoadIndex(filepath.Join(dir, "profiles.yaml"))
	if err != nil {
		t.Fatalf("读取索引: %v", err)
	}
	if idx.Current != item.UID {
		t.Fatalf("Current 被改动：%q, want %q", idx.Current, item.UID)
	}
}

func TestImportURL_SameURL_UpdatesExisting(t *testing.T) {
	t.Parallel()

	body := "proxies:\n  - name: a\n"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)

	dir := t.TempDir()
	im := NewImporter(dir)
	first, err := im.ImportURL(context.Background(), srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	body = "proxies:\n  - name: b\n"
	second, err := im.ImportURL(context.Background(), srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	if second.UID != first.UID {
		t.Fatalf("重复 URL 应更新原项：%q != %q", second.UID, first.UID)
	}
	idx, err := profiles.LoadIndex(filepath.Join(dir, "profiles.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if len(idx.Items) != 1 {
		t.Fatalf("重复导入产生了 %d 项", len(idx.Items))
	}
}

func TestImportURLWith_AddOnly_KeepsCurrent(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	im := NewImporter(dir)
	firstSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("proxies: []\n"))
	}))
	t.Cleanup(firstSrv.Close)
	secondSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("proxies: []\n"))
	}))
	t.Cleanup(secondSrv.Close)

	first, err := im.ImportURL(context.Background(), firstSrv.URL)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := im.ImportURLWith(context.Background(), secondSrv.URL, true); err != nil {
		t.Fatal(err)
	}
	idx, err := profiles.LoadIndex(filepath.Join(dir, "profiles.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if idx.Current != first.UID {
		t.Fatalf("仅添加不应切换当前项：%q", idx.Current)
	}
	if len(idx.Items) != 2 {
		t.Fatalf("项数 = %d, want 2", len(idx.Items))
	}
}

func TestImportURLNew_ForcesSecondEntry(t *testing.T) {
	t.Parallel()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("proxies: []\n"))
	}))
	t.Cleanup(srv.Close)

	dir := t.TempDir()
	im := NewImporter(dir)
	if _, err := im.ImportURL(context.Background(), srv.URL); err != nil {
		t.Fatal(err)
	}
	if _, err := im.ImportURLNew(context.Background(), srv.URL); err != nil {
		t.Fatal(err)
	}
	idx, err := profiles.LoadIndex(filepath.Join(dir, "profiles.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if len(idx.Items) != 2 {
		t.Fatalf("强制新建后项数 = %d, want 2", len(idx.Items))
	}
}

func TestImportURL_SameURL_ClearsStaleUpdateState(t *testing.T) {
	t.Parallel()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("proxies: []\n"))
	}))
	t.Cleanup(srv.Close)

	dir := t.TempDir()
	im := NewImporter(dir)
	first, err := im.ImportURL(context.Background(), srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	idx, err := profiles.LoadIndex(profiles.IndexPath(dir))
	if err != nil {
		t.Fatal(err)
	}
	item, at := idx.Find(first.UID)
	item.LastError = "旧错误"
	item.LastFailedAt = 123
	item.Extra = map[string]string{
		"etag": "stale", "last_modified": "stale",
		"update_retry": "1", "next_attempt": "1",
	}
	idx.Items[at] = item
	if err := profiles.SaveIndex(profiles.IndexPath(dir), idx); err != nil {
		t.Fatal(err)
	}

	if _, err := im.ImportURL(context.Background(), srv.URL); err != nil {
		t.Fatalf("再次导入: %v", err)
	}
	idx, err = profiles.LoadIndex(profiles.IndexPath(dir))
	if err != nil {
		t.Fatal(err)
	}
	got := idx.Items[0]
	if got.LastError != "" || got.LastFailedAt != 0 {
		t.Fatalf("重新导入未清理失败状态: %+v", got)
	}
	for _, key := range []string{"etag", "last_modified", "update_retry", "next_attempt"} {
		if _, ok := got.Extra[key]; ok {
			t.Fatalf("重新导入未清理 %q: %+v", key, got.Extra)
		}
	}
}
