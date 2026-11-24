package app

import (
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/myclash/myclash/internal/config/verge"
	"github.com/myclash/myclash/internal/core/logger"
	"github.com/myclash/myclash/internal/errs"
)

type fakeHotkeyRegistrar struct {
	mu             sync.Mutex
	registered     map[string]func()
	unregisterAllN int
	failFor        map[string]error
}

func newFakeHotkeyRegistrar() *fakeHotkeyRegistrar {
	return &fakeHotkeyRegistrar{
		registered: make(map[string]func()),
		failFor:    make(map[string]error),
	}
}

func (f *fakeHotkeyRegistrar) Register(acc string, fn func()) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err, ok := f.failFor[acc]; ok {
		return err
	}
	f.registered[acc] = fn
	return nil
}

func (f *fakeHotkeyRegistrar) Unregister(acc string) {
	f.mu.Lock()
	delete(f.registered, acc)
	f.mu.Unlock()
}

func (f *fakeHotkeyRegistrar) UnregisterAll() {
	f.mu.Lock()
	f.unregisterAllN++
	f.registered = make(map[string]func())
	f.mu.Unlock()
}

func (f *fakeHotkeyRegistrar) trigger(acc string) bool {
	f.mu.Lock()
	fn := f.registered[acc]
	f.mu.Unlock()
	if fn == nil {
		return false
	}
	fn()
	return true
}

func TestSaveHotkeys_RegistersSixActionsAndDispatches(t *testing.T) {
	t.Parallel()
	a := New()
	a.SetDataDir(t.TempDir())
	reg := newFakeHotkeyRegistrar()
	var toggled int
	a.SetHotkeys(reg, func() { toggled++ })

	bindings := []string{
		HotkeyToggleWindow + ",CmdOrCtrl+Shift+M",
		HotkeyModeRule + ",CmdOrCtrl+Shift+R",
		HotkeyModeGlobal + ",CmdOrCtrl+Shift+G",
		HotkeyModeDirect + ",CmdOrCtrl+Shift+D",
		HotkeyToggleSysproxy + ",CmdOrCtrl+Shift+P",
		HotkeyToggleTun + ",CmdOrCtrl+Shift+T",
	}
	if err := a.SaveHotkeys(true, bindings); err != nil {
		t.Fatalf("SaveHotkeys failed: %v", err)
	}
	if len(reg.registered) != 6 {
		t.Fatalf("registered count = %d, want 6", len(reg.registered))
	}
	if !reg.trigger("CmdOrCtrl+Shift+M") || toggled != 1 {
		t.Fatalf("toggle window not dispatched, toggled=%d", toggled)
	}

	// 关闭总开关应反注册全部热键。
	if err := a.SaveHotkeys(false, bindings); err != nil {
		t.Fatalf("disable SaveHotkeys failed: %v", err)
	}
	if len(reg.registered) != 0 {
		t.Fatalf("registered after disable = %d, want 0", len(reg.registered))
	}
}

func TestSaveHotkeys_RejectsDuplicateAccelerator(t *testing.T) {
	t.Parallel()
	a := New()
	a.SetDataDir(t.TempDir())
	reg := newFakeHotkeyRegistrar()
	a.SetHotkeys(reg, nil)

	err := a.SaveHotkeys(true, []string{
		HotkeyModeRule + ",CmdOrCtrl+Shift+R",
		HotkeyModeGlobal + ",cmdorctrl+shift+r",
	})
	if err == nil || errs.KindOf(err) != errs.KindInvalidConfig {
		t.Fatalf("err = %v, want KindInvalidConfig", err)
	}
}

func TestSaveHotkeys_ReportsSystemRegisterErrorAndCleansOnShutdown(t *testing.T) {
	t.Parallel()
	a := New()
	a.SetDataDir(t.TempDir())
	reg := newFakeHotkeyRegistrar()
	reg.failFor["CmdOrCtrl+Shift+X"] = errors.New("hotkey busy")
	a.SetHotkeys(reg, nil)

	err := a.SaveHotkeys(true, []string{HotkeyModeRule + ",CmdOrCtrl+Shift+X"})
	if err == nil {
		t.Fatal("expected registration error, got nil")
	}

	before := reg.unregisterAllN
	if err := a.Shutdown(); err != nil {
		t.Fatalf("Shutdown failed: %v", err)
	}
	if reg.unregisterAllN <= before {
		t.Fatalf("Shutdown did not call UnregisterAll (before=%d after=%d)", before, reg.unregisterAllN)
	}
}

func TestGeneralSettings_StartPageTrayScriptAndMisc(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	logDir := filepath.Join(dir, "logs")
	lg, err := logger.New(logger.Options{Dir: logDir})
	if err != nil {
		t.Fatalf("logger.New: %v", err)
	}
	defer func() { _ = lg.Close() }()

	now := time.Date(2026, 11, 24, 12, 0, 0, 0, time.UTC)
	oldLog := filepath.Join(logDir, "myclash.log.1")
	todayLog := filepath.Join(logDir, "myclash.log.2")
	if err := os.WriteFile(oldLog, []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(todayLog, []byte("today"), 0o600); err != nil {
		t.Fatal(err)
	}
	_ = os.Chtimes(oldLog, now.AddDate(0, 0, -10), now.AddDate(0, 0, -10))
	_ = os.Chtimes(todayLog, now.Add(-time.Hour), now.Add(-time.Hour))

	a := New()
	a.SetDataDir(dir)
	a.SetAppLogger(lg, logDir)
	a.now = func() time.Time { return now }

	if err := a.SetTrayClick(verge.TrayMenu); err != nil {
		t.Fatalf("SetTrayClick: %v", err)
	}
	if err := a.SaveLastPage("/proxies"); err != nil {
		t.Fatalf("SaveLastPage: %v", err)
	}
	if err := a.SetStartPage(StartPageLast); err != nil {
		t.Fatalf("SetStartPage: %v", err)
	}
	if got := a.ResolveStartPage(); got != "/proxies" {
		t.Fatalf("ResolveStartPage = %q, want /proxies", got)
	}

	called := make(chan string, 1)
	a.SetScriptRunner(func(p string) error {
		called <- p
		return errors.New("boom")
	})
	if err := a.SetStartupScript("/tmp/boot.sh"); err != nil {
		t.Fatalf("SetStartupScript: %v", err)
	}
	a.RunStartupScript()
	select {
	case got := <-called:
		if got != "/tmp/boot.sh" {
			t.Fatalf("script = %q, want /tmp/boot.sh", got)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("startup script not invoked")
	}

	err = a.SaveMiscSettings(MiscSettingsInput{
		AppLogLevel:                "debug",
		AppLogMaxSizeMB:            20,
		AppLogMaxFiles:             7,
		AutoLogCleanDays:           7,
		AutoCloseConnection:        false,
		AutoCheckUpdate:            false,
		ProxyLayoutColumn:          3,
		DefaultLatencyTest:         "https://example.com/204",
		DefaultLatencyTimeout:      3000,
		EnableAutoDelayDetection:   true,
		AutoDelayDetectionInterval: 10,
		EnableBuiltinEnhanced:      false,
	})
	if err != nil {
		t.Fatalf("SaveMiscSettings: %v", err)
	}

	cfg, err := verge.Load(verge.Path(dir))
	if err != nil {
		t.Fatalf("verge.Load: %v", err)
	}
	if cfg.BuiltinEnhancedEnabled() {
		t.Fatal("EnableBuiltinEnhanced should be false")
	}
	if cfg.ShouldAutoCloseConnection() {
		t.Fatal("AutoCloseConnection should be false")
	}
	if _, statErr := os.Stat(oldLog); !os.IsNotExist(statErr) {
		t.Fatalf("oldLog should have been cleaned, statErr=%v", statErr)
	}
	if _, statErr := os.Stat(todayLog); statErr != nil {
		t.Fatalf("todayLog must be kept, statErr=%v", statErr)
	}
}
