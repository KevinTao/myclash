//go:build !darwin && !linux && !freebsd && !openbsd && !netbsd

package app

import (
	"runtime"
	"time"
)

// processCPUTime 在非 Unix 平台上回退返回 0。
func processCPUTime() time.Duration {
	return 0
}

// detectOSVersion 返回当前非 Unix 平台的操作系统与架构名称。
func detectOSVersion() string {
	if runtime.GOOS == "windows" {
		return "Windows (" + runtime.GOARCH + ")"
	}
	return runtime.GOOS + " (" + runtime.GOARCH + ")"
}
