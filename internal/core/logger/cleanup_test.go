package logger

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestCleanOldLogs_DeletesExpiredAndKeepsTodayAndActive(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	now := time.Date(2026, 11, 22, 12, 0, 0, 0, time.Local)

	files := map[string]time.Time{
		"myclash.log":   now.AddDate(0, 0, -30),  // 活跃日志永不删
		"core.log":      now.AddDate(0, 0, -30),  // 内核活跃日志永不删
		"myclash.log.1": now.AddDate(0, 0, -10),  // 过期轮转文件，应删除
		"myclash.log.2": now.AddDate(0, 0, -2),   // 未过期，应保留
		"today.log.1":   now.Add(-2 * time.Hour), // 当日文件，永不删
		"notes.txt":     now.AddDate(0, 0, -30),  // 非日志文件，不删
	}
	for name, mtime := range files {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte("x"), 0o600); err != nil {
			t.Fatalf("写测试文件 %s: %v", name, err)
		}
		if err := os.Chtimes(p, mtime, mtime); err != nil {
			t.Fatalf("改时间 %s: %v", name, err)
		}
	}

	// retentionDays=0 永不清理。
	removed, err := CleanOldLogs(dir, 0, now)
	if err != nil || removed != 0 {
		t.Fatalf("retention=0 异常：removed=%d err=%v", removed, err)
	}

	// retentionDays=7 仅删 myclash.log.1。
	removed, err = CleanOldLogs(dir, 7, now)
	if err != nil {
		t.Fatalf("CleanOldLogs: %v", err)
	}
	if removed != 1 {
		t.Fatalf("removed = %d, want 1", removed)
	}
	if _, err := os.Stat(filepath.Join(dir, "myclash.log.1")); !os.IsNotExist(err) {
		t.Fatal("过期日志 myclash.log.1 未删除")
	}
	for _, keep := range []string{"myclash.log", "core.log", "myclash.log.2", "today.log.1", "notes.txt"} {
		if _, err := os.Stat(filepath.Join(dir, keep)); err != nil {
			t.Fatalf("文件 %s 被误删: %v", keep, err)
		}
	}
}
