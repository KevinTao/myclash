//go:build darwin || linux || freebsd || openbsd || netbsd

package app

import (
	"os"
	"os/exec"
	"runtime"
	"strings"
	"syscall"
	"time"
)

// processCPUTime 返回当前进程累计消耗的用户态与内核态 CPU 时间。
func processCPUTime() time.Duration {
	var ru syscall.Rusage
	if err := syscall.Getrusage(syscall.RUSAGE_SELF, &ru); err != nil {
		return 0
	}
	user := time.Duration(ru.Utime.Sec)*time.Second + time.Duration(ru.Utime.Usec)*time.Microsecond
	sys := time.Duration(ru.Stime.Sec)*time.Second + time.Duration(ru.Stime.Usec)*time.Microsecond
	return user + sys
}

// detectOSVersion 读取当前 Unix 平台的操作系统发行版本与架构名称。
func detectOSVersion() string {
	switch runtime.GOOS {
	case "darwin":
		if out, err := exec.Command("sw_vers", "-productVersion").Output(); err == nil {
			if ver := strings.TrimSpace(string(out)); ver != "" {
				return "macOS " + ver + " (" + runtime.GOARCH + ")"
			}
		}
		return "macOS (" + runtime.GOARCH + ")"
	case "linux":
		if data, err := os.ReadFile("/etc/os-release"); err == nil {
			for _, line := range strings.Split(string(data), "\n") {
				if strings.HasPrefix(line, "PRETTY_NAME=") {
					name := strings.Trim(strings.TrimPrefix(line, "PRETTY_NAME="), "\"'")
					if name != "" {
						return name + " (" + runtime.GOARCH + ")"
					}
				}
			}
		}
		return "Linux (" + runtime.GOARCH + ")"
	default:
		return runtime.GOOS + " (" + runtime.GOARCH + ")"
	}
}
