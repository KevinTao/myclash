//go:build darwin || linux

package server

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// writeFakeCore 写一个模拟 --core 的 shell 脚本。
//
// 它按协议从 stdin 读 secret、reload 与 shutdown，并在 shutdown 后退出。
func writeFakeCore(t *testing.T, dir string) string {
	t.Helper()

	path := filepath.Join(dir, "MyClash")
	script := `#!/bin/sh
echo "fake core started"
while read -r line; do
	case "$line" in
		secret*) ;;
		reload) echo "reloaded" ;;
		shutdown) echo "shutting down"; exit 0 ;;
	esac
done
exit 0
`
	if err := os.WriteFile(path, []byte(script), 0o755); err != nil {
		t.Fatalf("写脚本: %v", err)
	}
	return path
}

func TestExecSpawner_StartsAndStopsRealProcess(t *testing.T) {
	dir := shortTempDir(t)
	appPath := writeFakeCore(t, dir)
	logPath := filepath.Join(dir, "logs", "core.log")

	ch, err := execSpawner(context.Background(), LaunchSpec{
		AppPath:    appPath,
		ConfigPath: filepath.Join(dir, "clash-verge.yaml"),
		SocketPath: filepath.Join(dir, "core.sock"),
		LogPath:    logPath,
		Secret:     "0123456789abcdef",
	})
	if err != nil {
		t.Fatalf("execSpawner: %v", err)
	}
	if ch.PID() <= 0 {
		t.Fatalf("PID = %d", ch.PID())
	}
	if err := ch.WriteCommand("shutdown"); err != nil {
		t.Fatalf("WriteCommand: %v", err)
	}
	select {
	case <-ch.Done():
	case <-time.After(5 * time.Second):
		_ = ch.Kill()
		t.Fatal("内核未在期限内退出")
	}

	data, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatalf("读取日志: %v", err)
	}
	if !strings.Contains(string(data), "fake core started") {
		t.Fatalf("日志缺少内核输出：%q", data)
	}
	// secret 不应出现在日志里。
	if strings.Contains(string(data), "0123456789abcdef") {
		t.Fatalf("日志泄漏 secret：%q", data)
	}
}

func TestOpenLogFile_SanitizesWrites(t *testing.T) {
	dir := shortTempDir(t)
	path := filepath.Join(dir, "logs", "core.log")
	file, err := openLogFile(path)
	if err != nil {
		t.Fatalf("openLogFile: %v", err)
	}
	if _, err := file.Write([]byte("password: hunter2\n")); err != nil {
		t.Fatalf("Write: %v", err)
	}
	if err := file.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("读取: %v", err)
	}
	if strings.Contains(string(data), "hunter2") {
		t.Fatalf("日志未脱敏：%s", data)
	}
}

func TestProbeSocket_ReadyAndCancelled(t *testing.T) {
	dir := shortTempDir(t)
	socketPath := filepath.Join(dir, "core.sock")
	ln, err := listen(socketPath, uint32(os.Getgid()))
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	defer func() { _ = ln.Close() }()

	if err := probeSocket(context.Background(), socketPath); err != nil {
		t.Fatalf("probeSocket: %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := probeSocket(ctx, filepath.Join(dir, "absent.sock")); err == nil {
		t.Fatal("取消后应返回错误")
	}
	if err := probeSocket(context.Background(), ""); err == nil {
		t.Fatal("空路径应返回错误")
	}
}

func TestExecChild_WriteAfterExitFails(t *testing.T) {
	dir := shortTempDir(t)
	appPath := writeFakeCore(t, dir)
	ch, err := execSpawner(context.Background(), LaunchSpec{
		AppPath: appPath, ConfigPath: filepath.Join(dir, "clash-verge.yaml"),
		SocketPath: filepath.Join(dir, "core.sock"),
		LogPath:    filepath.Join(dir, "core.log"), Secret: "0123456789abcdef",
	})
	if err != nil {
		t.Fatalf("execSpawner: %v", err)
	}
	_ = ch.WriteCommand("shutdown")
	<-ch.Done()
	if err := ch.WriteCommand("reload"); err == nil {
		t.Fatal("退出后写命令应失败")
	}
	if err := ch.Kill(); err != nil {
		t.Fatalf("Kill 已退出进程应安全: %v", err)
	}
}
