package backup

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func newFakeWebDAVTransport(user, pass string) http.RoundTripper {
	var mu sync.Mutex
	files := map[string][]byte{}
	dirExists := false

	return roundTripFunc(func(r *http.Request) (*http.Response, error) {
		u, p, ok := r.BasicAuth()
		if !ok || u != user || p != pass {
			return &http.Response{
				StatusCode: http.StatusUnauthorized,
				Body:       io.NopCloser(strings.NewReader("unauthorized")),
			}, nil
		}
		mu.Lock()
		defer mu.Unlock()
		switch r.Method {
		case "MKCOL":
			dirExists = true
			return &http.Response{
				StatusCode: http.StatusCreated,
				Body:       io.NopCloser(strings.NewReader("")),
			}, nil
		case "PROPFIND":
			if !dirExists {
				return &http.Response{
					StatusCode: http.StatusNotFound,
					Body:       io.NopCloser(strings.NewReader("")),
				}, nil
			}
			var b bytes.Buffer
			b.WriteString(`<?xml version="1.0" encoding="utf-8"?><D:multistatus xmlns:D="DAV:">`)
			for name, data := range files {
				fmt.Fprintf(&b, `<D:response><D:href>/dav/%s</D:href><D:propstat><D:prop>`+
					`<D:getcontentlength>%d</D:getcontentlength>`+
					`<D:getlastmodified>Wed, 25 Nov 2026 10:00:00 GMT</D:getlastmodified>`+
					`</D:prop></D:propstat></D:response>`, name, len(data))
			}
			b.WriteString(`</D:multistatus>`)
			return &http.Response{
				StatusCode: http.StatusMultiStatus,
				Body:       io.NopCloser(&b),
			}, nil
		case http.MethodPut:
			name := path.Base(r.URL.Path)
			data, _ := io.ReadAll(r.Body)
			files[name] = data
			return &http.Response{
				StatusCode: http.StatusCreated,
				Body:       io.NopCloser(strings.NewReader("")),
			}, nil
		case http.MethodGet:
			name := path.Base(r.URL.Path)
			data, exists := files[name]
			if !exists {
				return &http.Response{
					StatusCode: http.StatusNotFound,
					Body:       io.NopCloser(strings.NewReader("")),
				}, nil
			}
			return &http.Response{
				StatusCode: http.StatusOK,
				Body:       io.NopCloser(bytes.NewReader(data)),
			}, nil
		case http.MethodDelete:
			delete(files, path.Base(r.URL.Path))
			return &http.Response{
				StatusCode: http.StatusNoContent,
				Body:       io.NopCloser(strings.NewReader("")),
			}, nil
		default:
			return &http.Response{
				StatusCode: http.StatusMethodNotAllowed,
				Body:       io.NopCloser(strings.NewReader("")),
			}, nil
		}
	})
}

func TestWebDAVClient_FullCRUDAndAuthError(t *testing.T) {
	t.Parallel()
	tr := newFakeWebDAVTransport("alice", "pass123")
	cli, err := NewWebDAVClient(WebDAVConfig{
		URL: "https://dav.example.com/dav", Username: "alice", Password: "pass123",
	}, &http.Client{Transport: tr})
	if err != nil {
		t.Fatalf("NewWebDAVClient: %v", err)
	}

	ctx := context.Background()
	if err := cli.Test(ctx); err != nil {
		t.Fatalf("Test: %v", err)
	}
	src := filepath.Join(t.TempDir(), "myclash-backup-20261125-100000-darwin.zip")
	if err := os.WriteFile(src, []byte("zip-bytes"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := cli.Upload(ctx, filepath.Base(src), src); err != nil {
		t.Fatalf("Upload: %v", err)
	}

	entries, err := cli.List(ctx)
	if err != nil || len(entries) != 1 || entries[0].Size != 9 {
		t.Fatalf("List: err=%v entries=%+v", err, entries)
	}

	dst := filepath.Join(t.TempDir(), "downloaded.zip")
	if err := cli.Download(ctx, entries[0].Name, dst); err != nil {
		t.Fatalf("Download: %v", err)
	}
	got, _ := os.ReadFile(dst)
	if string(got) != "zip-bytes" {
		t.Fatalf("downloaded = %q, want zip-bytes", got)
	}

	if err := cli.Delete(ctx, entries[0].Name); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	entries, err = cli.List(ctx)
	if err != nil || len(entries) != 0 {
		t.Fatalf("after delete List: err=%v entries=%+v", err, entries)
	}

	// 错误凭据应返回 401 提示。
	badCli, _ := NewWebDAVClient(WebDAVConfig{
		URL: "https://dav.example.com/dav", Username: "alice", Password: "wrong",
	}, &http.Client{Transport: tr})
	if err := badCli.Test(ctx); err == nil || !strings.Contains(err.Error(), "401") {
		t.Fatalf("expected 401 error, got %v", err)
	}
}
