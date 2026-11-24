package app

import (
	"log/slog"
	"path/filepath"
	"strings"
	"testing"

	"github.com/myclash/myclash/internal/config/verge"
	"github.com/myclash/myclash/internal/core/logger"
	"github.com/myclash/myclash/internal/errs"
)

func TestFormatProxyEnv_AllFiveShells(t *testing.T) {
	t.Parallel()
	cases := []struct {
		shell string
		want  []string
	}{
		{verge.EnvBash, []string{"export ", "http://127.0.0.1:9988", "socks5://127.0.0.1:9988"}},
		{verge.EnvCmd, []string{"set http_proxy=http://127.0.0.1:9988", "&& set all_proxy=socks5://127.0.0.1:9988"}},
		{verge.EnvPowerShell, []string{`$env:HTTP_PROXY="http://127.0.0.1:9988"`, `$env:ALL_PROXY="socks5://127.0.0.1:9988"`}},
		{verge.EnvNushell, []string{`$env.http_proxy = "http://127.0.0.1:9988"`, `$env.all_proxy = "socks5://127.0.0.1:9988"`}},
		{verge.EnvFish, []string{"set -gx http_proxy http://127.0.0.1:9988", "set -gx all_proxy socks5://127.0.0.1:9988"}},
	}
	for _, tc := range cases {
		got := FormatProxyEnv(tc.shell, "127.0.0.1", 9988)
		for _, sub := range tc.want {
			if !strings.Contains(got, sub) {
				t.Errorf("shell=%s got=%q missing %q", tc.shell, got, sub)
			}
		}
	}
}

func TestCopyProxyEnvAndDiagnostics_SanitizesSecrets(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	logDir := filepath.Join(dir, "logs")
	lg, err := logger.New(logger.Options{Dir: logDir})
	if err != nil {
		t.Fatalf("logger.New: %v", err)
	}
	defer func() { _ = lg.Close() }()

	// 写入一条含敏感凭据的错误日志，验证诊断摘要脱敏。
	slog.New(lg.Handler()).Error("subscribe failed",
		"url", "https://sub.example.com/sub/topsecret123456?token=my_raw_token",
	)

	a := New()
	a.SetDataDir(dir)
	a.SetAppLogger(lg, logDir)
	a.SetExpectedVersion("0.9.0-test")
	a.mu.Lock()
	a.proxyHost = "127.0.0.1"
	a.proxyPort = 17890
	a.mu.Unlock()

	var copied string
	a.writeClipboard = func(s string) error {
		copied = s
		return nil
	}
	var openedDir string
	a.openPath = func(p string) error {
		openedDir = p
		return nil
	}

	cmd, err := a.CopyProxyEnv(verge.EnvFish)
	if err != nil {
		t.Fatalf("CopyProxyEnv: %v", err)
	}
	if copied != cmd || !strings.Contains(cmd, "127.0.0.1:17890") {
		t.Fatalf("copied=%q cmd=%q", copied, cmd)
	}

	diag, err := a.CopyDiagnostics()
	if err != nil {
		t.Fatalf("CopyDiagnostics: %v", err)
	}
	if !strings.Contains(diag, "127.0.0.1:17890") || !strings.Contains(diag, "MyClash Diagnostics") {
		t.Fatalf("unexpected diagnostics: %q", diag)
	}
	if strings.Contains(diag, "my_raw_token") || strings.Contains(diag, "topsecret123456") {
		t.Fatalf("diagnostics leaked secret: %q", diag)
	}

	if err := a.OpenConfigDir(); err != nil || openedDir != dir {
		t.Fatalf("OpenConfigDir err=%v dir=%q", err, openedDir)
	}
	if err := a.OpenLogsDir(); err != nil || openedDir != logDir {
		t.Fatalf("OpenLogsDir err=%v dir=%q", err, openedDir)
	}

	var relaunched bool
	a.SetRelaunch(func() { relaunched = true })
	if err := a.RelaunchApp(); err != nil || !relaunched {
		t.Fatalf("RelaunchApp err=%v relaunched=%v", err, relaunched)
	}

	if err := a.OpenExternalURL("javascript:alert(1)"); errs.KindOf(err) != errs.KindInvalidConfig {
		t.Fatalf("expected invalid url error, got %v", err)
	}
}
