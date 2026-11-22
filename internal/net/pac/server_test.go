package pac_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/myclash/myclash/internal/net/pac"
)

func TestHandler_DisabledReturns503AndEnabledRendersPort(t *testing.T) {
	t.Parallel()

	srv := pac.New()
	h := srv.Handler()

	// 默认关闭返回 503。
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, pac.EndpointPath, nil))
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("关闭时状态码 = %d, want 503", rec.Code)
	}

	// 开启后返回 200 并替换 %mixed-port%。
	srv.Update(true, `return "PROXY 127.0.0.1:%mixed-port%";`, 7899)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, pac.EndpointPath, nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("开启时状态码 = %d, want 200", rec.Code)
	}
	if got := rec.Header().Get("Content-Type"); !strings.Contains(got, "x-ns-proxy-autoconfig") {
		t.Fatalf("Content-Type = %q", got)
	}
	if !strings.Contains(rec.Body.String(), "127.0.0.1:7899") {
		t.Fatalf("端口未替换：%q", rec.Body.String())
	}

	// 端口动态变化后立即可见。
	srv.SetMixedPort(17897)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, pac.EndpointPath, nil))
	if !strings.Contains(rec.Body.String(), "127.0.0.1:17897") {
		t.Fatalf("端口变更未生效：%q", rec.Body.String())
	}

	// 再次关闭回到 503。
	srv.Update(false, "", 17897)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, pac.EndpointPath, nil))
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("关闭后状态码 = %d, want 503", rec.Code)
	}
}

func TestHandler_RejectsNonGetAndAllowsHead(t *testing.T) {
	t.Parallel()

	srv := pac.New()
	srv.Update(true, `return "DIRECT";`, 7897)
	h := srv.Handler()

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, pac.EndpointPath, nil))
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("POST 状态码 = %d, want 405", rec.Code)
	}

	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodHead, pac.EndpointPath, nil))
	if rec.Code != http.StatusOK || rec.Body.Len() != 0 {
		t.Fatalf("HEAD 异常：code=%d len=%d", rec.Code, rec.Body.Len())
	}
}
