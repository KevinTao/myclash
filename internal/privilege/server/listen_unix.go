//go:build darwin || linux || freebsd || netbsd || openbsd

package server

import (
	"log/slog"
	"net"
	"os"
	"path/filepath"
)

// listen 在 socketPath 上创建 unix socket。
//
// 权限按契约设置为 0660、owner root、group 为安装用户主组；目录 0755。
func listen(socketPath string, gid uint32) (net.Listener, error) {
	//nolint:gosec // socket 目录需可遍历
	if err := os.MkdirAll(filepath.Dir(socketPath), 0o755); err != nil {
		return nil, err
	}
	// 上次异常退出会留下 socket 文件，直接 bind 会失败。
	_ = os.Remove(socketPath)
	ln, err := net.Listen("unix", socketPath)
	if err != nil {
		return nil, err
	}
	//nolint:gosec // 契约要求 0660（root + 安装用户组）
	if err := os.Chmod(socketPath, 0o660); err != nil {
		_ = ln.Close()
		return nil, err
	}
	// chown 需要 root：以普通用户运行（测试、无权限环境）时保持当前属主。
	if err := os.Chown(socketPath, 0, int(gid)); err != nil {
		slog.Warn("设置 helper socket 属主失败", "err", err)
	}
	return ln, nil
}
