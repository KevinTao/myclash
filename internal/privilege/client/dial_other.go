//go:build !darwin && !linux && !freebsd && !netbsd && !openbsd && !windows

package client

import (
	"context"
	"net"

	"github.com/myclash/myclash/internal/errs"
)

// DefaultSocketPath 在不支持的平台上为空。
func DefaultSocketPath() string { return "" }

// dial 在不支持的平台上返回 KindUnsupported，保证任意 GOOS 可编译。
func dial(context.Context, string) (net.Conn, error) {
	return nil, errs.Wrap(errs.KindUnsupported, "连接提权服务",
		net.ErrClosed)
}
