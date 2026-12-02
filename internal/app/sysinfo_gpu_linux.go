//go:build linux

package app

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// processGPUTime 通过 Linux /proc/self/fdinfo 中的 DRM fdinfo（drm-engine-*）
// 统计当前进程累计消耗的 GPU 时间；内核或驱动不支持时返回 false。
func processGPUTime() (time.Duration, bool) {
	entries, err := os.ReadDir("/proc/self/fdinfo")
	if err != nil {
		return 0, false
	}
	var total time.Duration
	var found bool
	for _, entry := range entries {
		data, err := os.ReadFile(filepath.Join("/proc/self/fdinfo", entry.Name()))
		if err != nil {
			continue
		}
		for _, line := range strings.Split(string(data), "\n") {
			if !strings.HasPrefix(line, "drm-engine-") {
				continue
			}
			_, rest, ok := strings.Cut(line, ":")
			if !ok {
				continue
			}
			fields := strings.Fields(rest)
			if len(fields) < 2 || fields[1] != "ns" {
				continue
			}
			if ns, err := strconv.ParseInt(fields[0], 10, 64); err == nil && ns >= 0 {
				total += time.Duration(ns)
				found = true
			}
		}
	}
	return total, found
}
