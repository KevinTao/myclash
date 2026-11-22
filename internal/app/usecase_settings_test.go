package app

import (
	"errors"
	"testing"

	"github.com/myclash/myclash/internal/config/uistate"
	"github.com/myclash/myclash/internal/config/verge"
)

func TestUpdateSettings_PersistsAndPublishesSnapshot(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	a := newTestApp()
	a.SetDataDir(dir)
	a.SetExpectedVersion("0.5.0")

	if err := a.RefreshSettings(); err != nil {
		t.Fatalf("RefreshSettings: %v", err)
	}
	a.flush()
	if got := a.Snapshot().Settings; got.Config.MixedPort != verge.DefaultMixedPort ||
		got.ActiveGroup != uistate.DefaultSettingsGroup || got.AppVersion != "0.5.0" {
		t.Fatalf("初始 Settings 快照异常：%+v", got)
	}

	err := a.UpdateSettings(func(cfg *verge.Config) error {
		cfg.AllowLAN = true
		cfg.MixedPort = 7899
		cfg.ThemeMode = verge.ThemeDark
		cfg.AutoCloseConnection = verge.Bool(false)
		return nil
	})
	if err != nil {
		t.Fatalf("UpdateSettings: %v", err)
	}
	a.flush()

	snap := a.Snapshot()
	if !snap.Settings.Config.AllowLAN || snap.Settings.Config.MixedPort != 7899 {
		t.Fatalf("Settings 快照未更新：%+v", snap.Settings.Config)
	}
	if snap.Verge.ThemeMode != verge.ThemeDark || snap.Verge.AutoCloseConnection {
		t.Fatalf("Verge 视图未同步：%+v", snap.Verge)
	}

	// 校验失败时不应落盘。
	wantErr := errors.New("invalid setting")
	if err := a.UpdateSettings(func(cfg *verge.Config) error {
		cfg.MixedPort = 8888
		return wantErr
	}); !errors.Is(err, wantErr) {
		t.Fatalf("err = %v, want %v", err, wantErr)
	}
	loaded, err := verge.Load(verge.Path(dir))
	if err != nil {
		t.Fatalf("Load verge: %v", err)
	}
	if loaded.MixedPort != 7899 {
		t.Fatalf("失败后磁盘被覆盖：MixedPort = %d", loaded.MixedPort)
	}
}

func TestSaveSettingsGroupAndLastPage_PersistsToUIState(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	a := newTestApp()
	a.SetDataDir(dir)

	if err := a.SaveSettingsGroup("clash"); err != nil {
		t.Fatalf("SaveSettingsGroup: %v", err)
	}
	if err := a.SaveLastPage("/rules"); err != nil {
		t.Fatalf("SaveLastPage: %v", err)
	}
	a.flush()

	snap := a.Snapshot()
	if snap.Settings.ActiveGroup != "clash" || snap.Settings.LastPage != "/rules" {
		t.Fatalf("快照未更新：group=%q page=%q", snap.Settings.ActiveGroup, snap.Settings.LastPage)
	}
	st, err := uistate.Load(uistate.Path(dir))
	if err != nil {
		t.Fatalf("Load uistate: %v", err)
	}
	if st.Settings.Group != "clash" || st.Settings.LastPage != "/rules" {
		t.Fatalf("持久化不一致：%+v", st.Settings)
	}
}
