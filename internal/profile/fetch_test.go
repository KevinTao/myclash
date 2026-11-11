package profile_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/myclash/myclash/internal/errs"
	"github.com/myclash/myclash/internal/profile"
)

func TestFetch_Success_ReturnsBody(t *testing.T) {
	t.Parallel()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("User-Agent"); got == "" {
			t.Errorf("缺少 User-Agent")
		}
		_, _ = w.Write([]byte("proxies:\n  - name: a\n"))
	}))
	t.Cleanup(srv.Close)

	body, err := profile.New().Fetch(context.Background(), srv.URL)
	if err != nil {
		t.Fatalf("Fetch: %v", err)
	}
	if string(body) != "proxies:\n  - name: a\n" {
		t.Fatalf("正文 = %q", body)
	}
}

func TestFetch_Unauthorized_IsNetworkKind(t *testing.T) {
	t.Parallel()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
	}))
	t.Cleanup(srv.Close)

	_, err := profile.New().Fetch(context.Background(), srv.URL)
	if got := errs.KindOf(err); got != errs.KindNetwork {
		t.Fatalf("KindOf = %q, want %q（err=%v）", got, errs.KindNetwork, err)
	}
}

func TestFetch_NotFound_IsInvalidConfig(t *testing.T) {
	t.Parallel()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	}))
	t.Cleanup(srv.Close)

	_, err := profile.New().Fetch(context.Background(), srv.URL)
	if got := errs.KindOf(err); got != errs.KindInvalidConfig {
		t.Fatalf("KindOf = %q, want %q（err=%v）", got, errs.KindInvalidConfig, err)
	}
}

func TestFetch_Timeout_IsTimeoutKind(t *testing.T) {
	t.Parallel()

	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		<-release
	}))
	t.Cleanup(func() {
		close(release)
		srv.Close()
	})

	f := profile.New()
	f.Timeout = 50 * time.Millisecond

	_, err := f.Fetch(context.Background(), srv.URL)
	if got := errs.KindOf(err); got != errs.KindTimeout {
		t.Fatalf("KindOf = %q, want %q（err=%v）", got, errs.KindTimeout, err)
	}
}

func TestFetch_EmptyBody_IsInvalidConfig(t *testing.T) {
	t.Parallel()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("   \n"))
	}))
	t.Cleanup(srv.Close)

	_, err := profile.New().Fetch(context.Background(), srv.URL)
	if got := errs.KindOf(err); got != errs.KindInvalidConfig {
		t.Fatalf("KindOf = %q, want %q（err=%v）", got, errs.KindInvalidConfig, err)
	}
}

func TestFetch_UnsupportedScheme_IsInvalidConfig(t *testing.T) {
	t.Parallel()

	for _, raw := range []string{"ftp://example.com/a.yaml", "file:///etc/passwd", "not-a-url"} {
		_, err := profile.New().Fetch(context.Background(), raw)
		if got := errs.KindOf(err); got != errs.KindInvalidConfig {
			t.Fatalf("%q: KindOf = %q, want %q", raw, got, errs.KindInvalidConfig)
		}
	}
}

func TestFetch_Forbidden_ExplainsRateLimitOrUserAgent(t *testing.T) {
	t.Parallel()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusForbidden)
	}))
	t.Cleanup(srv.Close)

	_, err := profile.New().Fetch(context.Background(), srv.URL)
	if got := errs.KindOf(err); got != errs.KindNetwork {
		t.Fatalf("KindOf = %q, want %q（err=%v）", got, errs.KindNetwork, err)
	}
	msg := err.Error()
	for _, want := range []string{"403", "User-Agent", "稍后重试"} {
		if !strings.Contains(msg, want) {
			t.Fatalf("403 文案缺少 %q：%q", want, msg)
		}
	}
}
