package logger

import (
	"os"
	"path/filepath"
	"strings"
	"time"
)

// SetMaxBytes 动态更新单份日志轮转字节阈值（供杂项设置热更新，ST-29）。
func (l *Logger) SetMaxBytes(maxBytes int64) {
	if maxBytes <= 0 {
		return
	}
	l.mu.Lock()
	l.maxBytes = maxBytes
	l.mu.Unlock()
}

// CleanOldLogs 按保留天数删除日志目录中过期的历史日志文件（ST-29）。
//
// retentionDays <= 0 表示永不清理；无论保留天数如何，绝不删除活跃日志文件
// （myclash.log / core.log）或修改日期与 now 同一天的文件。
func CleanOldLogs(dir string, retentionDays int, now time.Time) (int, error) {
	if strings.TrimSpace(dir) == "" || retentionDays <= 0 {
		return 0, nil
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return 0, nil
		}
		return 0, err
	}

	cutoff := now.AddDate(0, 0, -retentionDays)
	removed := 0
	for _, entry := range entries {
		if !shouldRemoveLogFile(entry, cutoff, now) {
			continue
		}
		if rmErr := os.Remove(filepath.Join(dir, entry.Name())); rmErr == nil {
			removed++
		}
	}
	return removed, nil
}

// shouldRemoveLogFile 判断单个目录项是否为应删除的过期历史日志文件。
func shouldRemoveLogFile(entry os.DirEntry, cutoff, now time.Time) bool {
	if entry.IsDir() || !isCleanableLogFile(entry.Name()) {
		return false
	}
	info, err := entry.Info()
	if err != nil {
		return false
	}
	mod := info.ModTime()
	if sameDay(mod, now) {
		return false
	}
	return mod.Before(cutoff)
}

// sameDay 报告两个时间是否处于同一自然日。
func sameDay(a, b time.Time) bool {
	ay, am, ad := a.Date()
	by, bm, bd := b.Date()
	return ay == by && am == bm && ad == bd
}

// isCleanableLogFile 仅匹配轮转或归档日志文件，永不匹配当前活跃日志。
func isCleanableLogFile(name string) bool {
	if name == logFileName || name == "core.log" {
		return false
	}
	return strings.Contains(name, ".log")
}
