package client_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/myclash/myclash/internal/mihomo/client"
)

func TestConfigsAndUpdateGeo(t *testing.T) {
	t.Parallel()

	var geoCalled bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/configs":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"mode":"rule","mixed-port":7897,"tun":{"enable":true}}`))
		case r.Method == http.MethodPost && r.URL.Path == "/configs/geo":
			geoCalled = true
			w.WriteHeader(http.StatusNoContent)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	cli := client.NewHTTP(srv.URL, "secret")
	cfg, err := cli.Configs(context.Background())
	if err != nil {
		t.Fatalf("Configs: %v", err)
	}
	if cfg.Mode != "rule" || cfg.MixedPort != 7897 || !cfg.Tun.Enable {
		t.Fatalf("Configs 返回异常：%+v", cfg)
	}
	if err := cli.UpdateGeo(context.Background()); err != nil {
		t.Fatalf("UpdateGeo: %v", err)
	}
	if !geoCalled {
		t.Fatal("未调用 POST /configs/geo")
	}
}
