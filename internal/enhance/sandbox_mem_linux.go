//go:build linux

package enhance

import (
	"fmt"
	"os"
	"strconv"
	"strings"
)

// platformRSS 从 /proc/<pid>/status 读取 VmRSS。
func platformRSS(pid int) (int64, error) {
	data, err := os.ReadFile(fmt.Sprintf("/proc/%d/status", pid))
	if err != nil {
		return 0, err
	}
	for _, line := range strings.Split(string(data), "\n") {
		raw, ok := strings.CutPrefix(line, "VmRSS:")
		if !ok {
			continue
		}
		kb, err := strconv.ParseInt(strings.TrimSpace(strings.TrimSuffix(raw, "kB")), 10, 64)
		if err != nil {
			return 0, fmt.Errorf("解析 VmRSS: %w", err)
		}
		return kb * 1024, nil
	}
	return 0, fmt.Errorf("/proc/%d/status 缺少 VmRSS", pid)
}
