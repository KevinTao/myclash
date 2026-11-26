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
