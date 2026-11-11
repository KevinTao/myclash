package client

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestConnections_ParsesTotalsAndCount(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/connections" {
			t.Fatalf("路径 = %q, want /connections", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{
			"downloadTotal": 12345,
			"uploadTotal": 678,
			"memory": 4096,
			"connections": [{}, {}, {}]
		}`))
	}))
	defer srv.Close()

	got, err := NewHTTP(srv.URL, "").Connections(context.Background())
	if err != nil {
		t.Fatalf("Connections: %v", err)
	}
	if got.DownloadTotal != 12345 || got.UploadTotal != 678 {
		t.Fatalf("累计流量 = %d/%d, want 12345/678", got.DownloadTotal, got.UploadTotal)
	}
	if got.Active != 3 {
		t.Fatalf("活动连接 = %d, want 3", got.Active)
	}
	if got.Memory != 4096 {
		t.Fatalf("内存 = %d, want 4096", got.Memory)
	}
}
