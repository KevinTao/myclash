package corehost

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

// fakeKernel 记录启动次数与配置，用于无内核测试。
type fakeKernel struct {
	mu       sync.Mutex
	starts   [][]byte
	stops    int
	startErr error
	homeDir  string
	secret   string
}

// Start 记录一次启动。
func (f *fakeKernel) Start(_ context.Context, cfg []byte) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.startErr != nil {
		return f.startErr
	}
	f.starts = append(f.starts, append([]byte(nil), cfg...))
	return nil
}

// Stop 记录一次停止。
func (f *fakeKernel) Stop(context.Context) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.stops++
	return nil
}

// newFake 返回假内核与装配好的依赖。
func newFake(t *testing.T) (*fakeKernel, Deps) {
	t.Helper()
	kernel := &fakeKernel{}
	deps := Deps{
		NewKernel: func(socketPath, secret, homeDir string) Kernel {
			kernel.secret = secret
			kernel.homeDir = homeDir
			return kernel
		},
		ReadFile: os.ReadFile,
		Output:   io.Discard,
	}
	return kernel, deps
}

func TestIsCoreCommand(t *testing.T) {
	t.Parallel()

	if !IsCoreCommand([]string{"--core", "--config", "x"}) {
		t.Fatal("应识别 --core")
	}
	if IsCoreCommand([]string{"--script-sandbox"}) {
		t.Fatal("不应误判其它隐藏模式")
	}
}

func TestParseArgs(t *testing.T) {
	t.Parallel()

	opts, err := ParseArgs([]string{
		"--config", "/data/clash-verge.yaml", "--socket", "/data/core.sock", "--log", "/data/core.log",
	})
	if err != nil {
		t.Fatalf("ParseArgs: %v", err)
	}
	if opts.ConfigPath != "/data/clash-verge.yaml" || opts.SocketPath != "/data/core.sock" {
		t.Fatalf("opts = %+v", opts)
	}
	if _, err := ParseArgs([]string{"--config", "/data/clash-verge.yaml"}); err == nil {
		t.Fatal("缺少 --socket 应报错")
	}
}

func TestRun_StartsAndHandlesCommands(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "clash-verge.yaml")
	if err := os.WriteFile(cfgPath, []byte("mixed-port: 7897\n"), 0o600); err != nil {
		t.Fatalf("写入配置: %v", err)
	}
	kernel, deps := newFake(t)
	stdin := strings.NewReader("secret s3cr3t-value\nreload\nshutdown\n")

	err := Run(context.Background(), Options{ConfigPath: cfgPath, SocketPath: filepath.Join(dir, "core.sock")},
		stdin, deps)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if len(kernel.starts) != 2 {
		t.Fatalf("启动次数 = %d, want 2（首次 + reload）", len(kernel.starts))
	}
	if !bytes.Contains(kernel.starts[0], []byte("mixed-port")) {
		t.Fatalf("未读到配置正文：%s", kernel.starts[0])
	}
	if kernel.stops != 1 {
		t.Fatalf("停止次数 = %d, want 1", kernel.stops)
	}
	if kernel.secret != "s3cr3t-value" {
		t.Fatalf("secret = %q", kernel.secret)
	}
	if kernel.homeDir != dir {
		t.Fatalf("homeDir = %q, want %q", kernel.homeDir, dir)
	}
}

func TestRun_EOFStopsKernel(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "clash-verge.yaml")
	if err := os.WriteFile(cfgPath, []byte("mixed-port: 7897\n"), 0o600); err != nil {
		t.Fatalf("写入配置: %v", err)
	}
	kernel, deps := newFake(t)
	if err := Run(context.Background(),
		Options{ConfigPath: cfgPath, SocketPath: filepath.Join(dir, "core.sock")},
		strings.NewReader("secret abc\n"), deps); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if kernel.stops != 1 {
		t.Fatalf("EOF 后停止次数 = %d, want 1", kernel.stops)
	}
}

func TestRun_RequiresSecret(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "clash-verge.yaml")
	kernel, deps := newFake(t)

	for _, stdin := range []string{"", "ping\n"} {
		err := Run(context.Background(),
			Options{ConfigPath: cfgPath, SocketPath: filepath.Join(dir, "core.sock")},
			strings.NewReader(stdin), deps)
		if err == nil {
			t.Fatalf("stdin=%q 应报错", stdin)
		}
	}
	if len(kernel.starts) != 0 {
		t.Fatal("缺少 secret 时不应启动内核")
	}
}

func TestRun_PropagatesKernelStartError(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "clash-verge.yaml")
	if err := os.WriteFile(cfgPath, []byte("mixed-port: 7897\n"), 0o600); err != nil {
		t.Fatalf("写入配置: %v", err)
	}
	kernel, deps := newFake(t)
	kernel.startErr = errors.New("config rejected")

	err := Run(context.Background(),
		Options{ConfigPath: cfgPath, SocketPath: filepath.Join(dir, "core.sock")},
		strings.NewReader("secret abc\n"), deps)
	if err == nil || !strings.Contains(err.Error(), "config rejected") {
		t.Fatalf("err = %v, want 启动失败", err)
	}
	if kernel.stops != 0 {
		t.Fatal("启动失败时不应调用 Stop")
	}
}

func TestSanitizeWriter_RedactsSecrets(t *testing.T) {
	t.Parallel()

	var buf bytes.Buffer
	w := &sanitizeWriter{w: &buf}
	line := "password: hunter2\n"
	n, err := w.Write([]byte(line))
	if err != nil {
		t.Fatalf("Write: %v", err)
	}
	if n != len(line) {
		t.Fatalf("n = %d, want %d", n, len(line))
	}
	if strings.Contains(buf.String(), "hunter2") {
		t.Fatalf("日志未脱敏：%s", buf.String())
	}
}
