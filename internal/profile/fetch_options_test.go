package profile_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/myclash/myclash/internal/profile"
)

func TestFetchWith_HonorsUAAndConditionalRequest(t *testing.T) {
	t.Parallel()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("User-Agent"); got != "custom-agent" {
			t.Errorf("UA = %q", got)
		}
		if got := r.Header.Get("If-None-Match"); got != "etag-1" {
			t.Errorf("If-None-Match = %q", got)
		}
		w.Header().Set("ETag", "etag-1")
		w.WriteHeader(http.StatusNotModified)
	}))
	defer srv.Close()

	res, err := profile.New().FetchWith(context.Background(), profile.Options{
		URL:       srv.URL,
		UserAgent: "custom-agent",
		ETag:      "etag-1",
	})
	if err != nil {
		t.Fatalf("FetchWith: %v", err)
	}
	if !res.NotModified {
		t.Fatal("应识别 304")
	}
	if res.ETag != "etag-1" {
		t.Fatalf("ETag = %q", res.ETag)
	}
}

func TestFetchWith_ParsesMetaAndBody(t *testing.T) {
	t.Parallel()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("subscription-userinfo", "upload=10; download=20; total=100; expire=1767225600")
		w.Header().Set("profile-web-page-url", "https://example.com/profile")
		_, _ = w.Write([]byte("proxies: []\n"))
	}))
	defer srv.Close()

	res, err := profile.New().FetchWith(context.Background(), profile.Options{URL: srv.URL})
	if err != nil {
		t.Fatalf("FetchWith: %v", err)
	}
	if string(res.Body) != "proxies: []\n" {
		t.Fatalf("Body = %q", res.Body)
	}
	want := map[string]string{
		"upload": "10", "download": "20", "total": "100",
		"expire": "1767225600", "home": "https://example.com/profile",
	}
	for k, v := range want {
		if res.Meta[k] != v {
			t.Fatalf("Meta[%s] = %q, want %q", k, res.Meta[k], v)
		}
	}
}

func TestFetchWith_RejectsBadStatus(t *testing.T) {
	t.Parallel()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer srv.Close()

	if _, err := profile.New().FetchWith(context.Background(), profile.Options{URL: srv.URL}); err == nil {
		t.Fatal("401 应报错")
	}
}

func TestFetchWith_ParsesIntervalAndRedactsError(t *testing.T) {
	t.Parallel()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("profile-update-interval", "24")
		_, _ = w.Write([]byte("proxies: []\n"))
	}))
	res, err := profile.New().FetchWith(context.Background(), profile.Options{URL: srv.URL})
	srv.Close()
	if err != nil {
		t.Fatalf("FetchWith: %v", err)
	}
	if res.Meta["update_interval"] != "24" {
		t.Fatalf("Meta[update_interval] = %q, want 24", res.Meta["update_interval"])
	}

	_, err = profile.New().FetchWith(
		context.Background(),
		profile.Options{URL: srv.URL + "/sub?token=super-secret-token#frag"},
	)
	if err == nil {
		t.Fatal("已关闭服务应报错")
	}
	if strings.Contains(err.Error(), "super-secret-token") || strings.Contains(err.Error(), "frag") {
		t.Fatalf("错误信息泄露凭证：%v", err)
	}
}
