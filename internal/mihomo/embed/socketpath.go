package embed

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
)

// 大多数系统的 unix socket 路径上限是 104 字节（sun_path）。留一点余量。
const maxSocketPathLen = 96

// SocketPath 返回内核 REST 接口要用的 socket 路径。
//
// 优先放在数据目录里；如果路径过长（用户名或目录名很长时很常见），改用
// 临时目录下的短名，避免 bind 时报出难以理解的 EINVAL。
func SocketPath(dataDir string) string {
	if dataDir == "" {
		return ""
	}
	preferred := filepath.Join(dataDir, "kernel.sock")
	if len(preferred) <= maxSocketPathLen {
		return preferred
	}

	sum := sha256.Sum256([]byte(dataDir))
	short := "myclash-" + hex.EncodeToString(sum[:4]) + ".sock"
	return filepath.Join(os.TempDir(), short)
}
