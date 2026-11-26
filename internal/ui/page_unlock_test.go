package ui

import (
	"testing"
	"time"

	mygoui "github.com/egoist/mygo/ui"

	"github.com/myclash/myclash/internal/app"
	"github.com/myclash/myclash/internal/unlock"
	"github.com/myclash/myclash/locales"
)

func TestUnlockPage_RendersTwelveServicesAndStreamingState(t *testing.T) {
	snap := app.DefaultSnapshot()
	snap.Unlock.Items[0].Status = unlock.StatusUnlocked
	snap.Unlock.Items[0].Region = "US"
	snap.Unlock.Items[0].Elapsed = 120 * time.Millisecond
	snap.Unlock.Done = 1

	s := New(app.NewWithState(snap))
	s.Navigate("/unlock")

	tt := mygoui.NewTester(s.View, 1180, 760)
	tt.Frame()

	for _, want := range []string{"Netflix", "Disney+", "ChatGPT", "Claude", "Gemini", "Muse", "1 / 12"} {
		if !tt.HasText(want) {
			t.Fatalf("解锁页缺少 %q；文本 %q", want, tt.Texts())
		}
	}
	if !tt.HasText(locales.UnlockStatusUnlocked() + " · US") {
		t.Fatalf("缺少 Netflix 已解锁地区徽章；文本 %q", tt.Texts())
	}
}
