package profile_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/myclash/myclash/internal/config/profiles"
	"github.com/myclash/myclash/internal/errs"
	"github.com/myclash/myclash/internal/profile"
)

// seedUpdate 在临时数据目录里写入一份远程配置与正文。
func seedUpdate(t *testing.T, dir string, item profiles.Item, body string) profiles.Item {
	t.Helper()
	item.Normalize()
	if err := profiles.WriteBody(dir, item.UID, []byte(body)); err != nil {
		t.Fatalf("WriteBody: %v", err)
	}
	idx := profiles.Index{Current: item.UID, Items: []profiles.Item{item}}
	if err := profiles.SaveIndex(profiles.IndexPath(dir), idx); err != nil {
		t.Fatalf("SaveIndex: %v", err)
	}
	return item
}

// updateServer 返回固定正文的订阅服务。
func updateServer(body string, headers map[string]string) *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		for k, v := range headers {
			w.Header().Set(k, v)
		}
		_, _ = w.Write([]byte(body))
	}))
}

func TestUpdate_Success_WritesBodyAndMetadata(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	srv := updateServer("proxies:\n  - name: new\n", map[string]string{
		"ETag":                  "etag-2",
		"Last-Modified":         "Wed, 11 Nov 2026 10:00:00 GMT",
		"subscription-userinfo": "upload=1; download=2; total=100; expire=1767225600",
		"profile-web-page-url":  "https://example.com/home",
	})
	defer srv.Close()
	now := time.Unix(1_800_000_000, 0)
	item := seedUpdate(t, dir, profiles.Item{
		UID: "u1", Name: "A", Type: profiles.SourceRemote, URL: srv.URL,
		Status: profiles.StatusActive, Updated: now.Add(-48 * time.Hour).Unix(),
	}, "proxies: []\n")

	res, err := profile.Update(context.Background(), profile.UpdateOptions{
		Dir: dir, Item: item, Now: now,
	})
	if err != nil {
		t.Fatalf("Update: %v", err)
	}
	if !res.Changed {
		t.Fatal("正文变化时应标记 Changed")
	}
	body, err := profiles.ReadBody(dir, "u1")
	if err != nil {
		t.Fatal(err)
	}
	if string(body) != "proxies:\n  - name: new\n" {
		t.Fatalf("正文 = %q", body)
	}

	idx, err := profiles.LoadIndex(profiles.IndexPath(dir))
	if err != nil {
		t.Fatal(err)
	}
	got := idx.Items[0]
	if got.Updated != now.Unix() || got.LastError != "" || got.LastFailedAt != 0 {
		t.Fatalf("索引项 = %+v", got)
	}
	if got.Extra["etag"] != "etag-2" || got.Extra["last_modified"] == "" {
		t.Fatalf("Extra = %+v", got.Extra)
	}
	if got.Extra["upload"] != "1" || got.Home != "https://example.com/home" {
		t.Fatalf("元数据未写入: item=%+v", got)
	}
	if res.Item.UID != "u1" || res.Item.Updated != now.Unix() {
		t.Fatalf("结果项 = %+v", res.Item)
	}
}

func TestUpdate_ValidationFailure_KeepsOldBody(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	srv := updateServer("proxies:\n  - name: bad\n", nil)
	defer srv.Close()
	now := time.Unix(1_800_000_000, 0)
	item := seedUpdate(t, dir, profiles.Item{
		UID: "u1", Name: "A", Type: profiles.SourceRemote, URL: srv.URL,
		Status: profiles.StatusActive, Updated: now.Add(-48 * time.Hour).Unix(),
	}, "proxies: []\n")

	validation := errs.Wrap(errs.KindInvalidConfig, "校验", errors.New("内核拒绝"))
	_, err := profile.Update(context.Background(), profile.UpdateOptions{
		Dir: dir, Item: item, Now: now,
		Validate: func(context.Context, []byte) error { return validation },
	})
	if err == nil {
		t.Fatal("校验失败应返回错误")
	}
	body, _ := profiles.ReadBody(dir, "u1")
	if string(body) != "proxies: []\n" {
		t.Fatalf("校验失败后正文被覆盖: %q", body)
	}
	idx, _ := profiles.LoadIndex(profiles.IndexPath(dir))
	got := idx.Items[0]
	if got.LastError == "" || got.LastFailedAt != now.Unix() {
		t.Fatalf("未记录失败: %+v", got)
	}
	if got.Updated != item.Updated {
		t.Fatalf("失败不应改变 Updated: %d", got.Updated)
	}
	if got.Status != profiles.StatusActive {
		t.Fatalf("旧正文可用时应保持 active: %q", got.Status)
	}
}

func TestUpdate_HTTPFailure_KeepsOldBodyAndRecordsRetry(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer srv.Close()
	now := time.Unix(1_800_000_000, 0)
	item := seedUpdate(t, dir, profiles.Item{
		UID: "u1", Name: "A", Type: profiles.SourceRemote, URL: srv.URL,
		Status: profiles.StatusActive, Updated: now.Add(-48 * time.Hour).Unix(),
	}, "proxies: []\n")

	_, err := profile.Update(context.Background(), profile.UpdateOptions{
		Dir: dir, Item: item, Now: now, Auto: true,
	})
	if err == nil {
		t.Fatal("HTTP 500 应返回错误")
	}
	if got := errs.KindOf(err); got != errs.KindNetwork {
		t.Fatalf("KindOf = %q", got)
	}
	body, _ := profiles.ReadBody(dir, "u1")
	if string(body) != "proxies: []\n" {
		t.Fatalf("失败后正文被覆盖: %q", body)
	}
	idx, _ := profiles.LoadIndex(profiles.IndexPath(dir))
	got := idx.Items[0]
	if got.LastError == "" || got.LastFailedAt != now.Unix() {
		t.Fatalf("未记录失败: %+v", got)
	}
	if got.Extra["update_retry"] != "1" {
		t.Fatalf("自动失败应标记一次重试: %+v", got.Extra)
	}
	if got.Extra["next_attempt"] == "" {
		t.Fatalf("自动失败应记录下次尝试时间: %+v", got.Extra)
	}
}

func TestUpdate_NotModified_RefreshesTimeWithoutWriting(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("If-None-Match") != "etag-1" {
			t.Errorf("If-None-Match = %q", r.Header.Get("If-None-Match"))
		}
		w.WriteHeader(http.StatusNotModified)
	}))
	defer srv.Close()
	now := time.Unix(1_800_000_000, 0)
	item := seedUpdate(t, dir, profiles.Item{
		UID: "u1", Name: "A", Type: profiles.SourceRemote, URL: srv.URL,
		Status: profiles.StatusActive, Updated: now.Add(-48 * time.Hour).Unix(),
		Extra: map[string]string{
			"etag": "etag-1", "upload": "10", "download": "20",
			"total": "100", "expire": "1767225600",
		},
	}, "proxies: []\n")
	res, err := profile.Update(context.Background(), profile.UpdateOptions{
		Dir: dir, Item: item, Now: now,
	})
	if err != nil {
		t.Fatalf("Update: %v", err)
	}
	if res.Changed || !res.NotModified {
		t.Fatalf("304 结果 = %+v", res)
	}
	body, _ := profiles.ReadBody(dir, "u1")
	if string(body) != "proxies: []\n" {
		t.Fatalf("304 改写了正文: %q", body)
	}
	idx, _ := profiles.LoadIndex(profiles.IndexPath(dir))
	got := idx.Items[0]
	if got.Updated != now.Unix() {
		t.Fatalf("304 未刷新更新时间: %+v", got)
	}
	if got.Extra["etag"] != "etag-1" || got.Extra["upload"] != "10" || got.Extra["total"] != "100" {
		t.Fatalf("304 不应清空缓存头与用量: %+v", got.Extra)
	}
}

func TestUpdate_SuccessWithoutETag_ClearsStaleHeader(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	srv := updateServer("proxies: []\nlog-level: debug\n", nil)
	defer srv.Close()
	now := time.Unix(1_800_000_000, 0)
	item := seedUpdate(t, dir, profiles.Item{
		UID: "u1", Name: "A", Type: profiles.SourceRemote, URL: srv.URL,
		Status: profiles.StatusActive, Updated: now.Add(-48 * time.Hour).Unix(),
		Extra: map[string]string{"etag": "etag-old", "upload": "10"},
	}, "proxies: []\n")

	if _, err := profile.Update(context.Background(), profile.UpdateOptions{
		Dir: dir, Item: item, Now: now,
	}); err != nil {
		t.Fatalf("Update: %v", err)
	}
	idx, _ := profiles.LoadIndex(profiles.IndexPath(dir))
	got := idx.Items[0]
	if got.Extra["etag"] != "" {
		t.Fatalf("200 未带 ETag 时应清除旧值: %+v", got.Extra)
	}
	if got.Extra["upload"] != "" {
		t.Fatalf("200 未提供用量时应删除旧值: %+v", got.Extra)
	}
}
