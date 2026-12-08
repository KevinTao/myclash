package app

import (
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/myclash/myclash/internal/unlock"
)

func TestUnlockUsecase_StreamingAllOneAndCopyReport(t *testing.T) {
	t.Parallel()
	a := New()
	a.SetUnlockHTTPClient(&http.Client{
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			h := http.Header{}
			h.Set("CF-IPCountry", "US")
			body := `{"countryCode":"US","GL":"US","currentTerritory":"US","animeSn":1,"code":0}` +
				"\nloc=US\n"
			return &http.Response{
				StatusCode: http.StatusOK,
				Header:     h,
				Body:       io.NopCloser(strings.NewReader(body)),
			}, nil
		}),
	})

	var copied string
	a.writeClipboard = func(s string) error {
		copied = s
		return nil
	}

	a.StartUnlockAll()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		a.FlushForTest()
		snap := a.Snapshot().Unlock
		if !snap.Running && snap.Done == 12 {
			break
		}
		time.Sleep(15 * time.Millisecond)
	}
	a.FlushForTest()
	snap := a.Snapshot().Unlock
	if snap.Running || snap.Done != 12 {
		t.Fatalf("unlock did not finish: running=%v done=%d", snap.Running, snap.Done)
	}
	for _, it := range snap.Items {
		if it.Status != unlock.StatusUnlocked {
			t.Fatalf("item %s = %+v, want unlocked", it.ID, it)
		}
	}

	report, err := a.CopyUnlockReport()
	if err != nil || copied != report || !strings.Contains(report, "Netflix") {
		t.Fatalf("CopyUnlockReport err=%v copied=%q", err, copied)
	}
}

func TestUnlockUsecase_CustomSiteAndHomePinning(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	a := newTestApp()
	a.SetDataDir(dir)
	if err := a.RefreshSettings(); err != nil {
		t.Fatalf("RefreshSettings: %v", err)
	}
	a.FlushForTest()

	// 添加自定义站点（自动补全 https://）。
	site, err := a.AddCustomUnlockSite("Cloudflare", "cloudflare.com")
	if err != nil {
		t.Fatalf("AddCustomUnlockSite: %v", err)
	}
	if site.URL != "https://cloudflare.com" {
		t.Fatalf("URL = %q, want https://cloudflare.com", site.URL)
	}
	a.FlushForTest()
	if got := a.Snapshot().Unlock.Total; got != 13 {
		t.Fatalf("Total = %d, want 13", got)
	}

	// 固定到首页站点检测。
	pinned, err := a.ToggleUnlockPin(site.ID)
	if err != nil || !pinned {
		t.Fatalf("ToggleUnlockPin(pin) = (%v, %v), want (true, nil)", pinned, err)
	}
	a.FlushForTest()
	if !a.Snapshot().Unlock.IsPinned(site.ID) {
		t.Fatalf("custom site should be pinned")
	}
	foundOnHome := false
	for _, s := range a.Snapshot().NetDiag.Sites {
		if s.ID == site.ID && s.Name == "Cloudflare" && s.URL == "https://cloudflare.com" {
			foundOnHome = true
			break
		}
	}
	if !foundOnHome {
		t.Fatalf("pinned custom site missing from NetDiag.Sites: %+v", a.Snapshot().NetDiag.Sites)
	}

	// 取消固定后从首页移除。
	pinned, err = a.ToggleUnlockPin(site.ID)
	if err != nil || pinned {
		t.Fatalf("ToggleUnlockPin(unpin) = (%v, %v), want (false, nil)", pinned, err)
	}
	a.FlushForTest()
	for _, s := range a.Snapshot().NetDiag.Sites {
		if s.ID == site.ID {
			t.Fatalf("unpinned site still present in NetDiag.Sites: %+v", s)
		}
	}

	// 重新固定内置站点 ChatGPT 并验证重启后仍保留自定义站点与固定状态。
	if _, err := a.ToggleUnlockPin("chatgpt"); err != nil {
		t.Fatalf("ToggleUnlockPin(chatgpt): %v", err)
	}
	b := newTestApp()
	b.SetDataDir(dir)
	if err := b.RefreshSettings(); err != nil {
		t.Fatalf("reload RefreshSettings: %v", err)
	}
	b.FlushForTest()
	if !b.Snapshot().Unlock.IsPinned("chatgpt") || b.Snapshot().Unlock.Total != 13 {
		t.Fatalf("reloaded unlock state mismatch: pinned=%v total=%d",
			b.Snapshot().Unlock.PinnedIDs, b.Snapshot().Unlock.Total)
	}

	// 删除自定义站点。
	if err := b.RemoveCustomUnlockSite(site.ID); err != nil {
		t.Fatalf("RemoveCustomUnlockSite: %v", err)
	}
	b.FlushForTest()
	if got := b.Snapshot().Unlock.Total; got != 12 {
		t.Fatalf("after remove Total = %d, want 12", got)
	}
}
