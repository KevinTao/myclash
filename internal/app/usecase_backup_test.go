package app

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
	"time"

	"github.com/myclash/myclash/internal/backup"
	"github.com/myclash/myclash/internal/config/verge"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func newFakeWebDAVClientForApp(user, pass string) *http.Client {
	var mu sync.Mutex
	files := map[string][]byte{}
	return &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		u, p, ok := r.BasicAuth()
		if !ok || u != user || p != pass {
			return &http.Response{
				StatusCode: http.StatusUnauthorized,
				Body:       io.NopCloser(strings.NewReader("")),
			}, nil
		}
		mu.Lock()
		defer mu.Unlock()
		switch r.Method {
		case "MKCOL":
			return &http.Response{StatusCode: http.StatusCreated, Body: io.NopCloser(strings.NewReader(""))}, nil
		case "PROPFIND":
			var b bytes.Buffer
			b.WriteString(`<D:multistatus xmlns:D="DAV:">`)
			for name, data := range files {
				fmt.Fprintf(&b, `<D:response><D:href>/dav/%s</D:href><D:propstat><D:prop>`+
					`<D:getcontentlength>%d</D:getcontentlength></D:prop></D:propstat></D:response>`,
					name, len(data))
			}
			b.WriteString(`</D:multistatus>`)
			return &http.Response{StatusCode: http.StatusMultiStatus, Body: io.NopCloser(&b)}, nil
		case http.MethodPut:
			data, _ := io.ReadAll(r.Body)
			files[path.Base(r.URL.Path)] = data
			return &http.Response{StatusCode: http.StatusCreated, Body: io.NopCloser(strings.NewReader(""))}, nil
		case http.MethodGet:
			data, exists := files[path.Base(r.URL.Path)]
			if !exists {
				return &http.Response{StatusCode: http.StatusNotFound, Body: io.NopCloser(strings.NewReader(""))}, nil
			}
			return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(bytes.NewReader(data))}, nil
		case http.MethodDelete:
			delete(files, path.Base(r.URL.Path))
			return &http.Response{StatusCode: http.StatusNoContent, Body: io.NopCloser(strings.NewReader(""))}, nil
		default:
			return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(""))}, nil
		}
	})}
}

func TestBackupUsecase_LocalAutoAndWebDAVRoundTrip(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	a := New()
	a.SetDataDir(dir)
	a.m6.backupDelay = 20 * time.Millisecond
	a.SetWebDAVHTTPClient(newFakeWebDAVClientForApp("bob", "top-secret-pass"))

	// 先写入一条区分性设置。
	if err := a.SetGlassStyle(verge.GlassStyleSolid); err != nil {
		t.Fatalf("SetGlassStyle solid: %v", err)
	}

	entry, err := a.CreateLocalBackup()
	if err != nil {
		t.Fatalf("CreateLocalBackup: %v", err)
	}

	// 改写配置后恢复，应还原为 solid。
	if err := a.SetGlassStyle(verge.GlassStyleLens); err != nil {
		t.Fatalf("SetGlassStyle lens: %v", err)
	}
	if err := a.RestoreLocalBackup(entry.Name); err != nil {
		t.Fatalf("RestoreLocalBackup: %v", err)
	}
	cfg, err := verge.Load(verge.Path(dir))
	if err != nil || cfg.GlassStyle != verge.GlassStyleSolid {
		t.Fatalf("GlassStyle after restore = %q (err=%v), want solid", cfg.GlassStyle, err)
	}

	// 自动备份变更防抖触发。
	if err := a.SaveAutoBackupSettings(true, 12, true); err != nil {
		t.Fatalf("SaveAutoBackupSettings: %v", err)
	}
	a.TriggerAutoBackupOnChange()
	time.Sleep(80 * time.Millisecond)
	list, err := backup.ListLocal(dir)
	if err != nil || len(list) < 2 {
		t.Fatalf("expected auto backup created, list=%+v err=%v", list, err)
	}
	a.StopBackupScheduler()

	// WebDAV 加密存储：verge.yaml 绝不含明文密码。
	err = a.SaveWebDAVSettings(WebDAVSettingsInput{
		URL: "https://dav.example.com/dav", Username: "bob", Password: "top-secret-pass",
	})
	if err != nil {
		t.Fatalf("SaveWebDAVSettings: %v", err)
	}
	rawVerge, _ := os.ReadFile(verge.Path(dir))
	if strings.Contains(string(rawVerge), "top-secret-pass") {
		t.Fatalf("verge.yaml leaked plaintext WebDAV password:\n%s", rawVerge)
	}

	ctx := context.Background()
	if err := a.TestWebDAV(ctx, WebDAVSettingsInput{
		URL: "https://dav.example.com/dav", Username: "bob",
	}); err != nil {
		t.Fatalf("TestWebDAV with stored secret: %v", err)
	}
	overlays := map[string]string{
		"rules_config.yaml":  "prepend: [{type: DOMAIN, payload: saved.example, proxy: DIRECT}]\n",
		"chains_config.yaml": "chains: [{name: saved, enabled: false, hops: [first, last]}]\n",
	}
	for name, body := range overlays {
		writeTestFile(t, filepath.Join(dir, name), []byte(body))
	}
	if err := a.BackupToWebDAV(ctx); err != nil {
		t.Fatalf("BackupToWebDAV: %v", err)
	}
	a.FlushForTest()
	if len(a.Snapshot().Backup.Remote) != 1 {
		t.Fatalf("remote backups = %+v, want 1", a.Snapshot().Backup.Remote)
	}
	remoteName := a.Snapshot().Backup.Remote[0].Name
	for name := range overlays {
		writeTestFile(t, filepath.Join(dir, name), []byte("{}\n"))
	}
	if err := a.RestoreWebDAVBackup(ctx, remoteName); err != nil {
		t.Fatalf("RestoreWebDAVBackup: %v", err)
	}
	for name, want := range overlays {
		got, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil || string(got) != want {
			t.Fatalf("%s after WebDAV restore = %q, err=%v", name, got, err)
		}
	}
	if err := a.DeleteWebDAVBackup(ctx, remoteName); err != nil {
		t.Fatalf("DeleteWebDAVBackup: %v", err)
	}
	a.FlushForTest()
	if len(a.Snapshot().Backup.Remote) != 0 {
		t.Fatalf("remote backups after delete = %+v, want 0", a.Snapshot().Backup.Remote)
	}
}
