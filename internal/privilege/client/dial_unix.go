//go:build darwin || linux || freebsd || netbsd || openbsd

package client

import (
	"context"
	"net"
	"runtime"
)

// DefaultSocketPath 返回平台约定的 helper socket 地址。
func DefaultSocketPath() string {
	switch runtime.GOOS {
	case "darwin":
		return "/var/run/myclash-helper/helper.sock"
	default:
		return "/run/myclash-helper/helper.sock"
	}
}

// dial 通过 unix socket 连接提权服务。
func dial(ctx context.Context, socketPath string) (net.Conn, error) {
	var d net.Dialer
	return d.DialContext(ctx, "unix", socketPath)
}
