package app

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/myclash/myclash/internal/config/profiles"
)

func TestRestartKernel_WithActiveProfileAndInlineConfig(t *testing.T) {
	t.Parallel()

	// 场景 A：无 DataDir 但之前调用过 StartKernel(cfg)，应回放最近一次配置。
	a := New()
	eng := &fakeEngine{}
	cli := &fakeKernelClient{proxies: sampleProxies()}
	a.SetKernel(eng, cli, 7897)
	a.StartKernel([]byte("mixed-port: 7890\n"))
	waitSnapshot(t, a, func(s Snapshot) bool { return s.Run.Phase == PhaseReady })
	if !eng.started {
		t.Fatal("首次启动未生效")
	}

	eng.started = false
	a.publish(func(s *Snapshot) { s.Run.Phase = PhaseFailed })
	waitSnapshot(t, a, func(s Snapshot) bool { return s.Run.Phase == PhaseFailed })

	a.RestartKernel()
	waitSnapshot(t, a, func(s Snapshot) bool { return s.Run.Phase == PhaseReady && eng.started })
	if !eng.started {
		t.Fatal("回放最近配置重启内核未触发 Start")
	}

	// 场景 B：有 DataDir 且含激活配置，即使先 Stop/Failed 也能重新拉起。
	dir := t.TempDir()
	profPath := filepath.Join(dir, "profiles", "p1.yaml")
	if err := os.MkdirAll(filepath.Dir(profPath), 0o700); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	if err := os.WriteFile(profPath, []byte("mixed-port: 7890\n"), 0o600); err != nil {
		t.Fatalf("WriteFile profile: %v", err)
	}
	idx := profiles.Index{
		Current: "p1",
		Items: []profiles.Item{
			{UID: "p1", Name: "主配置", File: filepath.Join("profiles", "p1.yaml"), Status: profiles.StatusActive},
		},
	}
	if err := profiles.SaveIndex(filepath.Join(dir, "profiles.yaml"), idx); err != nil {
		t.Fatalf("SaveIndex: %v", err)
	}

	b := New()
	b.SetDataDir(dir)
	engB := &fakeEngine{}
	cliB := &fakeKernelClient{proxies: sampleProxies()}
	b.SetKernel(engB, cliB, 7897)
	b.RestartKernel()
	waitSnapshot(t, b, func(s Snapshot) bool { return s.Run.Phase == PhaseReady })
	if b.Snapshot().Run.Phase != PhaseReady {
		t.Fatalf("重启后 Phase = %q, want ready", b.Snapshot().Run.Phase)
	}
	_ = context.Background()
}

func TestAppSeams_OpenLogDirAndCopyTextSanitizes(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	a := New()
	a.SetDataDir(dir)

	var openedPath string
	a.SetOpenPathFunc(func(p string) error {
		openedPath = p
		return nil
	})
	if err := a.OpenLogDir(); err != nil {
		t.Fatalf("OpenLogDir: %v", err)
	}
	wantDir := filepath.Join(dir, "logs")
	if openedPath != wantDir {
		t.Fatalf("打开目录 = %q, want %q", openedPath, wantDir)
	}
	info, err := os.Stat(wantDir)
	if err != nil || !info.IsDir() {
		t.Fatalf("OpenLogDir 未自动创建日志目录：%v", err)
	}

	a.SetOpenPathFunc(func(string) error { return errors.New("shell disabled") })
	if err := a.OpenLogDir(); err == nil {
		t.Fatal("注入报错时 OpenLogDir 应透出错误")
	}

	var copied string
	a.SetClipboardFunc(func(s string) error {
		copied = s
		return nil
	})
	if err := a.CopyText("https://sub.example.com/get?token=secretTok999"); err != nil {
		t.Fatalf("CopyText: %v", err)
	}
	if copied != "https://sub.example.com/get?token=***" {
		t.Fatalf("剪贴板未执行脱敏：got %q", copied)
	}
}
