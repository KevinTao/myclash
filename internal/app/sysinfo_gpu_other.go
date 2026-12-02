//go:build !darwin && !linux

package app

import "time"

// processGPUTime 在暂不支持按进程 GPU 采样的平台上返回不可用。
func processGPUTime() (time.Duration, bool) {
	return 0, false
}
