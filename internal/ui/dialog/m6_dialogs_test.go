package dialog_test

import (
	"context"
	"errors"
	"testing"

	mygoui "github.com/egoist/mygo/ui"

	"github.com/myclash/myclash/internal/app"
	"github.com/myclash/myclash/internal/config/verge"
	"github.com/myclash/myclash/internal/ui/dialog"
	"github.com/myclash/myclash/internal/updater"
	"github.com/myclash/myclash/locales"
)

func TestWebDAVDialog_TestConnectionAndSave(t *testing.T) {
	var dlg dialog.WebDAV
	dlg.OpenFrom(verge.Default())
	dlg.URL = "https://dav.example.com/myclash"
	dlg.Username = "alice"
	dlg.Password = "secret"

	var testFail bool
	var saved app.WebDAVSettingsInput
	tt := mygoui.NewTester(func(c *mygoui.Context) {
		dialog.WebDAVDialog(c, &dlg, dialog.WebDAVActions{
			Test: func(_ context.Context, _ app.WebDAVSettingsInput) error {
				if testFail {
					return errors.New("401 unauthorized")
				}
				return nil
			},
			Save: func(in app.WebDAVSettingsInput) error {
				saved = in
				return nil
			},
		})
	}, 900, 640)

	testFail = true
	tt.Frame()
	if err := tt.Click(locales.WebdavTest()); err != nil {
		t.Fatalf("click test fail: %v", err)
	}
	tt.Frame()
	if dlg.Err == "" {
		t.Fatal("expected error text on failed WebDAV test")
	}

	testFail = false
	tt.Frame()
	if err := tt.Click(locales.WebdavTest()); err != nil {
		t.Fatalf("click test ok: %v", err)
	}
	tt.Frame()
	if dlg.Status == "" || dlg.Err != "" {
		t.Fatalf("expected status ok, got status=%q err=%q", dlg.Status, dlg.Err)
	}

	if err := tt.Click(locales.WebdavSave()); err != nil {
		t.Fatalf("click save: %v", err)
	}
	tt.Frame()
	if dlg.Open || saved.URL != "https://dav.example.com/myclash" {
		t.Fatalf("open=%v saved=%+v", dlg.Open, saved)
	}
}

func TestUpdaterDialog_PhasesAndActions(t *testing.T) {
	dlg := dialog.Updater{Open: true}
	st := updater.State{
		Phase:   updater.PhaseAvailable,
		Version: "0.7.0",
		Date:    "2026-11-25",
		Notes:   []updater.NoteLine{{Severity: updater.SeverityWarning, Text: "注意备份"}},
	}
	var downloaded, canceled, relaunched bool
	tt := mygoui.NewTester(func(c *mygoui.Context) {
		dialog.UpdaterDialog(c, &dlg, st, dialog.UpdaterActions{
			Download: func() { downloaded = true },
			Cancel:   func() { canceled = true },
			Relaunch: func() { relaunched = true },
		})
	}, 900, 640)

	tt.Frame()
	if err := tt.Click(locales.UpdaterDownloadInstall()); err != nil {
		t.Fatalf("click download: %v", err)
	}
	if !downloaded {
		t.Fatal("expected download callback")
	}

	st.Phase = updater.PhaseDownloading
	st.Downloaded, st.Total = 512, 1024
	tt.Frame()
	if err := tt.Click(locales.UpdaterCancelDownload()); err != nil {
		t.Fatalf("click cancel: %v", err)
	}
	if !canceled {
		t.Fatal("expected cancel callback")
	}

	st.Phase = updater.PhaseReadyRelaunch
	tt.Frame()
	if err := tt.Click(locales.UpdaterRelaunchNow()); err != nil {
		t.Fatalf("click relaunch: %v", err)
	}
	if !relaunched {
		t.Fatal("expected relaunch callback")
	}
}
