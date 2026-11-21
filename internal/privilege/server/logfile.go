package server

import (
	"os"
	"path/filepath"

	"github.com/myclash/myclash/internal/core/logger"
)

// openLogFile 打开内核日志（追加、0600），并包装成脱敏写入器。
func openLogFile(path string) (*sanitizeFile, error) {
	//nolint:gosec // 日志目录需可遍历（内核以 root 写、应用只读）
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}
	// 路径来自 startCore 请求，且已通过数据目录白名单校验。
	file, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600) //nolint:gosec // 见上
	if err != nil {
		return nil, err
	}
	return &sanitizeFile{File: file}, nil
}

// sanitizeFile 在写入日志前做隐私脱敏。
type sanitizeFile struct {
	*os.File
}

// Write 先脱敏再落盘；返回原始长度以符合 io.Writer 约定。
func (s *sanitizeFile) Write(p []byte) (int, error) {
	if _, err := s.WriteString(logger.Sanitize(string(p))); err != nil {
		return 0, err
	}
	return len(p), nil
}
