//go:build darwin || linux || freebsd || netbsd || openbsd

package server

import (
	"errors"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
)

// sysProcAttr 让内核进程独立成组，便于整组回收。
func sysProcAttr() *syscall.SysProcAttr { return &syscall.SysProcAttr{Setpgid: true} }

// killGroup 强杀整个进程组（负 PID）；进程已不存在时视为成功。
func killGroup(pid int) error {
	err := syscall.Kill(-pid, syscall.SIGKILL)
	if errors.Is(err, syscall.ESRCH) {
		return nil
	}
	return err
}

// terminateProcess 给进程组发 SIGTERM。
func terminateProcess(pid int) error { return syscall.Kill(-pid, syscall.SIGTERM) }

// processAlive 用信号 0 探测进程是否存在。
func processAlive(pid int) bool {
	if pid <= 0 {
		return false
	}
	proc, err := os.FindProcess(pid)
	if err != nil {
		return false
	}
	return proc.Signal(syscall.Signal(0)) == nil
}

// processCommandLine 用 ps 读取命令行；失败时返回错误。
func processCommandLine(pid int) (string, error) {
	// 命令与参数都是常量，PID 只用于读取命令行。
	//nolint:gosec // 命令与参数都是常量
	out, err := exec.Command("ps", "-o", "args=", "-p", strconv.Itoa(pid)).Output()
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(out)), nil
}
