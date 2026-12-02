package client_test

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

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
			"HK 01":{"type":"Shadowsocks","dialer-proxy":"JP 01","history":[{"time":"2026-11-11T00:00:00Z","delay":120}]},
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
	if relay := got["HK 01"].DialerProxy; relay != "JP 01" {
		t.Fatalf("dialer-proxy = %q, want JP 01", relay)
	}
	if d := got["JP 01"].LastDelay(); d != 0 {
		t.Fatalf("无历史记录 LastDelay = %d, want 0", d)
	}
}

func TestProxyProviderNodes_DecodesDialerProxy(t *testing.T) {
	c := newServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/providers/proxies" {
			t.Errorf("path = %q", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"providers":{
			"feed":{"proxies":[{"name":"Tokyo","type":"Socks5","dialer-proxy":"Entry"}]},
			"other":{"proxies":[{"name":"Tokyo","type":"Socks5","dialer-proxy":"Other entry"},
				{"name":"Los Angeles","type":"Socks5","dialer-proxy":"Entry"}]}
		}}`))
	})
	nodes, err := c.ProxyProviderNodes(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if nodes["Los Angeles"].DialerProxy != "Entry" || nodes["Tokyo"].DialerProxy != "" {
		t.Fatalf("订阅节点的中转信息有误：%+v", nodes)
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

func TestNewUnix_ReadsProxiesAndErrorsOnBadStatus(t *testing.T) {
	t.Parallel()

	dir, err := os.MkdirTemp("", "mcu")
	if err != nil {
		t.Fatalf("MkdirTemp: %v", err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })

	sock := filepath.Join(dir, "k.sock")
	ln, err := net.Listen("unix", sock)
	if err != nil {
		t.Fatalf("Listen unix: %v", err)
	}
	srv := &http.Server{
		ReadHeaderTimeout: time.Second,
		Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Path {
			case "/proxies":
				_, _ = w.Write([]byte(`{"proxies":{"G":{"type":"Selector","now":"N1"}}}`))
			default:
				w.WriteHeader(http.StatusBadGateway)
			}
		}),
	}
	go func() { _ = srv.Serve(ln) }()
	t.Cleanup(func() { _ = srv.Close() })

	uc := client.NewUnix(sock, "sec")
	got, err := uc.Proxies(context.Background())
	if err != nil || got["G"].Now != "N1" {
		t.Fatalf("NewUnix Proxies got=%+v err=%v", got, err)
	}
	if _, err := uc.Connections(context.Background()); err == nil {
		t.Fatal("Connections 非 2xx 应返回错误")
	}
	if _, err := uc.ConnectionsDetail(context.Background()); err == nil {
		t.Fatal("ConnectionsDetail 非 2xx 应返回错误")
	}
	if _, err := uc.Rules(context.Background()); err == nil {
		t.Fatal("Rules 非 2xx 应返回错误")
	}
	if _, err := uc.RuleProviders(context.Background()); err == nil {
		t.Fatal("RuleProviders 非 2xx 应返回错误")
	}
}
