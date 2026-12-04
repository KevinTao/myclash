package app

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/myclash/myclash/internal/config/chains"
	"github.com/myclash/myclash/internal/config/profiles"
	"github.com/myclash/myclash/internal/mihomo/client"
)

func TestDraftChainProbeUsesAllHopsAndFindsFailedRelay(t *testing.T) {
	var exitCalls, relayCalls, entryCalls atomic.Int32
	var breakRelay atomic.Bool
	endpoint := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodHead {
			t.Error("probe should use HEAD")
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	t.Cleanup(endpoint.Close)
	dest := strings.TrimPrefix(endpoint.URL, "http://")
	exit := chainConnectProxy(t, func(host string) bool {
		exitCalls.Add(1)
		return host == dest
	})
	relay := chainConnectProxy(t, func(host string) bool {
		relayCalls.Add(1)
		return !breakRelay.Load() && (host == exit || host == dest)
	})
	entry := chainConnectProxy(t, func(host string) bool {
		entryCalls.Add(1)
		return host == relay || host == dest
	})

	a, uid := setupChainTestApp(t)
	dir := a.DataDir()
	item, err := a.profileItem(uid)
	if err != nil {
		t.Fatal(err)
	}
	item.Selected = map[string]string{"Entry group": "REJECT"}
	// The running selection must take precedence over the saved choice.
	cli := &fakeKernelClient{proxies: map[string]client.Proxy{"Entry group": {Now: "Cached entry"}}}
	a.mu.Lock()
	a.kernelClient = cli
	a.proxyRuntime = proxyRuntimeState{uid: uid}
	a.snap.Run.Phase = PhaseReady
	a.mu.Unlock()
	indexPath := profiles.IndexPath(dir)
	if err := profiles.SaveIndex(indexPath, profiles.Index{Current: uid, Items: []profiles.Item{item}}); err != nil {
		t.Fatal(err)
	}
	relayIP, relayPort, _ := net.SplitHostPort(relay)
	exitIP, exitPort, _ := net.SplitHostPort(exit)
	entryIP, entryPort, _ := net.SplitHostPort(entry)
	body := fmt.Sprintf(`
proxies:
  - {name: Relay, type: http, server: %s, port: %s}
  - {name: Exit, type: http, server: %s, port: %s}
proxy-providers:
  cached:
    type: http
    url: http://127.0.0.1:1/subscription
    path: cache.yaml
proxy-groups:
  - {name: Entry group, type: select, proxies: [REJECT], use: [cached]}
rules:
  - MATCH,DIRECT
`, relayIP, relayPort, exitIP, exitPort)
	if err := profiles.WriteItemBody(dir, item, []byte(body)); err != nil {
		t.Fatal(err)
	}
	cachePath := filepath.Join(dir, "cache.yaml")
	cache := fmt.Appendf(nil, "proxies: [{name: Cached entry, type: http, server: %s, port: %s}]\n", entryIP, entryPort)
	if err := os.WriteFile(cachePath, cache, 0o600); err != nil {
		t.Fatal(err)
	}
	indexBefore, err := os.ReadFile(indexPath)
	if err != nil {
		t.Fatal(err)
	}
	in := ChainEditInput{ProfileUID: uid, Chain: chains.Chain{Hops: []string{"Entry group", "Relay", "Exit"}}}
	check := func() ChainTestResult {
		t.Helper()
		result, err := a.testChain(t.Context(), in, endpoint.URL)
		if err != nil {
			t.Fatal(err)
		}
		return result
	}
	result := check()
	if result.DelayMS <= 0 || result.EntryMember != "Cached entry" ||
		entryCalls.Load() != 1 || relayCalls.Load() != 1 || exitCalls.Load() != 1 {
		t.Fatalf("expected a real request through all three hops: %+v, requests %d/%d/%d",
			result, entryCalls.Load(), relayCalls.Load(), exitCalls.Load())
	}

	breakRelay.Store(true)
	result = check()
	if result.DelayMS != 0 || result.FailedHop != 2 || result.Detail == "" || exitCalls.Load() != 1 || relayCalls.Load() < 3 {
		t.Fatalf("expected the failed relay prefix, got %+v, requests %d/%d/%d",
			result, entryCalls.Load(), relayCalls.Load(), exitCalls.Load())
	}

	if got, err := os.ReadFile(indexPath); err != nil || !bytes.Equal(got, indexBefore) {
		t.Fatal("the probe modified profile selections")
	}
	if len(cli.selects) != 0 {
		t.Fatalf("the probe switched the running core: %v", cli.selects)
	}
	if got, err := os.ReadFile(cachePath); err != nil || !bytes.Equal(got, cache) {
		t.Fatal("the probe modified the provider cache")
	}
	for _, path := range []string{chains.Path(dir), RuntimeConfigPath(dir)} {
		if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("unexpected probe output on disk: %s, %v", path, err)
		}
	}
}

func TestDraftChainProbeCanBeCanceled(t *testing.T) {
	entered := make(chan struct{})
	endpoint := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		close(entered)
		<-r.Context().Done()
	}))
	t.Cleanup(endpoint.Close)
	proxy := chainConnectProxy(t, func(string) bool { return true })
	ip, port, _ := net.SplitHostPort(proxy)
	a, uid := setupChainTestApp(t)
	item, err := a.profileItem(uid)
	if err != nil {
		t.Fatal(err)
	}
	body := fmt.Appendf(nil, `
proxies:
  - {name: A, type: http, server: %s, port: %s}
  - {name: B, type: http, server: %s, port: %s}
rules: [MATCH,DIRECT]
`, ip, port, ip, port)
	if err := profiles.WriteItemBody(a.DataDir(), item, body); err != nil {
		t.Fatal(err)
	}

	ctx, stop := context.WithCancel(t.Context())
	defer stop()
	done := make(chan error, 1)
	go func() {
		_, err := a.testChain(ctx, ChainEditInput{ProfileUID: uid, Chain: chains.Chain{Hops: []string{"A", "B"}}}, endpoint.URL)
		done <- err
	}()
	select {
	case <-entered:
	case err := <-done:
		t.Fatalf("probe exited before reaching the server: %v", err)
	case <-time.After(5 * time.Second):
		t.Fatal("probe never connected")
	}
	stop()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("expected cancellation, got %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("canceling the draft should terminate the probe process")
	}
}

// chainConnectProxy runs a local CONNECT hop that can restrict its next hop.
func chainConnectProxy(t *testing.T, allow func(string) bool) string {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodConnect || !allow(r.Host) {
			http.Error(w, "test hop rejected the connection", http.StatusBadGateway)
			return
		}
		upstream, err := net.DialTimeout("tcp", r.Host, 2*time.Second)
		if err != nil {
			http.Error(w, "could not dial test target", http.StatusBadGateway)
			return
		}
		defer upstream.Close()
		conn, rw, err := http.NewResponseController(w).Hijack()
		if err != nil {
			t.Error(err)
			return
		}
		defer conn.Close()
		_, _ = rw.WriteString("HTTP/1.1 200 Connection Established\r\n\r\n")
		if err := rw.Flush(); err != nil {
			return
		}
		go func() {
			_, _ = io.Copy(upstream, rw)
			_ = upstream.Close()
		}()
		_, _ = io.Copy(conn, upstream)
	}))
	t.Cleanup(server.Close)
	return strings.TrimPrefix(server.URL, "http://")
}
