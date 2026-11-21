//go:build !darwin && !linux && !freebsd && !netbsd && !openbsd && !windows

package server

import (
	"os"
	"syscall"

	"github.com/myclash/myclash/internal/errs"
)

// sysProcAttr 在不支持的平台不设置额外属性。
func sysProcAttr() *syscall.SysProcAttr { return nil }

// killGroup 在不支持的平台上退化为直接杀进程。
func killGroup(pid int) error {
	proc, err := os.FindProcess(pid)
	if err != nil {
		return err
	}
	return proc.Kill()
}

// terminateProcess 在不支持的平台上与强杀等价。
func terminateProcess(pid int) error { return killGroup(pid) }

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

// processCommandLine 在不支持的平台上不可用。
func processCommandLine(int) (string, error) {
	return "", errs.Wrap(errs.KindUnsupported, "读取进程命令行", errPlatformUnsupported)
}

// errPlatformUnsupported 说明当前平台缺乏进程查询能力。
var errPlatformUnsupported = errString("当前平台不支持进程查询")
