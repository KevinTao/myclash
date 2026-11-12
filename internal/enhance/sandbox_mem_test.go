package enhance

import (
	"errors"
	"os"
	"os/exec"
	"sync/atomic"
	"syscall"
	"testing"
	"time"
)

// TestWatchRSS_KillsProcessWhenLimitExceeded 验证内存看门狗会终止超限子进程。
func TestWatchRSS_KillsProcessWhenLimitExceeded(t *testing.T) {
	old := readRSS
	t.Cleanup(func() { readRSS = old })
	readRSS = func(int) (int64, error) { return scriptMemoryLimit + 1, nil }

	cmd := exec.Command(os.Args[0], "--rss-helper")
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	if err := cmd.Start(); err != nil {
		t.Fatalf("启动辅助进程: %v", err)
	}

	var exceeded atomic.Bool
	done := make(chan struct{})
	go watchRSS(cmd.Process.Pid, scriptMemoryLimit, done, &exceeded)

	wait := make(chan struct{}, 1)
	go func() { _ = cmd.Wait(); wait <- struct{}{} }()

	select {
	case <-wait:
	case <-time.After(5 * time.Second):
		_ = cmd.Process.Kill()
		<-wait
		t.Fatal("超过内存上限后进程未被终止")
	}
	close(done)

	if !exceeded.Load() {
		t.Fatal("内存超限标记未置位")
	}
}

// TestWatchRSS_StopsOnDone 验证退出信号能让看门狗结束，不遗留 goroutine。
func TestWatchRSS_StopsOnDone(t *testing.T) {
	old := readRSS
	t.Cleanup(func() { readRSS = old })
	readRSS = func(int) (int64, error) { return 1, nil }

	var exceeded atomic.Bool
	done := make(chan struct{})
	finished := make(chan struct{})
	go func() {
		watchRSS(os.Getpid(), scriptMemoryLimit, done, &exceeded)
		close(finished)
	}()

	close(done)
	select {
	case <-finished:
	case <-time.After(2 * time.Second):
		t.Fatal("看门狗未在收到退出信号后结束")
	}
	if exceeded.Load() {
		t.Fatal("未超限时不应置位")
	}
}

// TestPlatformRSS_CurrentProcess 验证当前平台能读到正数 RSS。
func TestPlatformRSS_CurrentProcess(t *testing.T) {
	rss, err := platformRSS(os.Getpid())
	if errors.Is(err, errRSSUnsupported) {
		t.Skip("当前平台不支持读取 RSS")
	}
	if errors.Is(err, syscall.EPERM) || errors.Is(err, syscall.EACCES) {
		// 受限测试沙箱不允许执行 ps；生产环境与 CI 不受影响。
		t.Skipf("无法在沙箱内读取 RSS：%v", err)
	}
	if err != nil {
		t.Fatalf("platformRSS: %v", err)
	}
	if rss <= 0 {
		t.Fatalf("RSS = %d, want > 0", rss)
	}
}
