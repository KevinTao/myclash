//go:build darwin

package enhance

import (
	"fmt"
	"os/exec"
	"strconv"
	"strings"
)

// platformRSS 用 ps 读取进程常驻内存；ps 的 RSS 单位是 KiB。
func platformRSS(pid int) (int64, error) {
	// pid 是 cmd.Process.Pid 的十进制表示，不含用户可控参数。
	out, err := exec.Command("ps", "-o", "rss=", "-p", strconv.Itoa(pid)).Output() //nolint:gosec // 同上
	if err != nil {
		return 0, fmt.Errorf("ps 读取 RSS: %w", err)
	}
	kb, err := strconv.ParseInt(strings.TrimSpace(string(out)), 10, 64)
	if err != nil {
		return 0, fmt.Errorf("解析 ps RSS: %w", err)
	}
	return kb * 1024, nil
}
