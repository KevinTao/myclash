//go:build windows

package server

import (
	"syscall"

	"golang.org/x/sys/windows"
)

// sysProcAttr 让内核进程独立成组。
func sysProcAttr() *syscall.SysProcAttr {
	return &syscall.SysProcAttr{CreationFlags: windows.CREATE_NEW_PROCESS_GROUP}
}

// killGroup 强杀内核进程；Windows 没有进程组信号，直接终止进程。
func killGroup(pid int) error {
	handle, err := windows.OpenProcess(windows.PROCESS_TERMINATE, false, uint32(pid))
	if err != nil {
		return err
	}
	defer windows.CloseHandle(handle) //nolint:errcheck // 关闭失败不影响终止结果
	return windows.TerminateProcess(handle, 1)
}

// terminateProcess 在 Windows 上与强杀等价。
func terminateProcess(pid int) error { return killGroup(pid) }

// processAlive 用 SYNCHRONIZE 探测进程是否仍存活。
func processAlive(pid int) bool {
	handle, err := windows.OpenProcess(
		windows.PROCESS_QUERY_LIMITED_INFORMATION|windows.SYNCHRONIZE, false, uint32(pid))
	if err != nil {
		return false
	}
	defer windows.CloseHandle(handle) //nolint:errcheck // 关闭失败不影响判定
	event, err := windows.WaitForSingleObject(handle, 0)
	return err == nil && event == uint32(windows.WAIT_TIMEOUT)
}

// processCommandLine 返回进程映像的完整路径。
func processCommandLine(pid int) (string, error) {
	handle, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(pid))
	if err != nil {
		return "", err
	}
	defer windows.CloseHandle(handle) //nolint:errcheck // 关闭失败不影响读取
	buf := make([]uint16, windows.MAX_PATH)
	size := uint32(len(buf))
	if err := windows.QueryFullProcessImageName(handle, 0, &buf[0], &size); err != nil {
		return "", err
	}
	return windows.UTF16ToString(buf[:size]), nil
}
