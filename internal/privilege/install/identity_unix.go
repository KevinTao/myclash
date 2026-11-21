//go:build darwin || linux || freebsd || netbsd || openbsd

package install

import "os"

// currentIdentity 返回当前进程的 UID 与 GID（Windows 上为 SID）。
func currentIdentity() (uid uint32, gid uint32, sid string) {
	// UID/GID 在 unix 上本来就落在 uint32 范围内。
	return uint32(os.Getuid()), uint32(os.Getgid()), "" //nolint:gosec // 见上
}
