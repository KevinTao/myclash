package enhance

import (
	"errors"
	"os"
	"sync/atomic"
	"time"
)

// errRSSUnsupported 表示当前平台无法读取进程常驻内存。
var errRSSUnsupported = errors.New("当前平台不支持读取进程 RSS")

// readRSS 读取进程常驻内存（字节）；测试可替换。
var readRSS = platformRSS

// watchRSS 每 50ms 读取一次 pid 的 RSS，超过 limit 时终止进程并置 exceeded。
//
// 读取失败（进程已退出、平台不支持）时静默跳过，退化到仅超时限制。
func watchRSS(pid int, limit int64, done <-chan struct{}, exceeded *atomic.Bool) {
	ticker := time.NewTicker(50 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-done:
			return
		case <-ticker.C:
			rss, err := readRSS(pid)
			if err != nil || rss <= 0 {
				continue
			}
			if rss <= limit {
				continue
			}
			exceeded.Store(true)
			if p, err := os.FindProcess(pid); err == nil {
				_ = p.Kill()
			}
			return
		}
	}
}
