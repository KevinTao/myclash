package client_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/myclash/myclash/internal/mihomo/client"
)

func newServer(t *testing.T, handler http.HandlerFunc) *client.Client {
	t.Helper()
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)
	return client.NewHTTP(srv.URL, "secret")
}

func TestProxies_ParsesGroupsAndDelays(t *testing.T) {
	t.Parallel()

	c := newServer(t, func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("Authorization"); got != "Bearer secret" {
			t.Errorf("Authorization = %q", got)
		}
		if r.URL.Path != "/proxies" {
			t.Errorf("path = %q", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"proxies":{
			"GLOBAL":{"type":"Selector","now":"HK 01","all":["HK 01","JP 01"]},
			"HK 01":{"type":"Shadowsocks","history":[{"time":"2026-11-11T00:00:00Z","delay":120}]},
			"JP 01":{"type":"Shadowsocks","alive":true}
		}}`))
	})

	got, err := c.Proxies(context.Background())
	if err != nil {
		t.Fatalf("Proxies: %v", err)
	}
	if len(got) != 3 {
		t.Fatalf("代理数 = %d, want 3", len(got))
	}
	if g := got["GLOBAL"]; g.Now != "HK 01" || len(g.All) != 2 {
		t.Fatalf("GLOBAL = %+v", g)
	}
	if d := got["HK 01"].LastDelay(); d != 120 {
		t.Fatalf("延迟 = %d, want 120", d)
	}
}

func TestSelect_SendsPutWithName(t *testing.T) {
	t.Parallel()

	var gotMethod, gotPath, gotName string
	c := newServer(t, func(w http.ResponseWriter, r *http.Request) {
		gotMethod, gotPath = r.Method, r.URL.Path
		var body struct{ Name string }
		_ = json.NewDecoder(r.Body).Decode(&body)
		gotName = body.Name
		w.WriteHeader(http.StatusNoContent)
	})

	if err := c.Select(context.Background(), "GLOBAL", "JP 01"); err != nil {
		t.Fatalf("Select: %v", err)
	}
	if gotMethod != http.MethodPut {
		t.Fatalf("method = %q", gotMethod)
	}
	if gotPath != "/proxies/GLOBAL" {
		t.Fatalf("path = %q", gotPath)
	}
	if gotName != "JP 01" {
		t.Fatalf("name = %q", gotName)
	}
}

func TestDelay_ParsesMilliseconds(t *testing.T) {
	t.Parallel()

	c := newServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("timeout") != "2000" {
			t.Errorf("timeout = %q", r.URL.Query().Get("timeout"))
		}
		_, _ = w.Write([]byte(`{"delay":87}`))
	})

	got, err := c.Delay(context.Background(), "HK 01", "https://example.com", 2000)
	if err != nil {
		t.Fatalf("Delay: %v", err)
	}
	if got != 87 {
		t.Fatalf("延迟 = %d, want 87", got)
	}
}

func TestDo_ServerError_IsCoreNotReady(t *testing.T) {
	t.Parallel()

	c := newServer(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"message":"boom"}`))
	})

	if _, err := c.Proxies(context.Background()); err == nil {
		t.Fatal("应当返回错误")
	}
}
