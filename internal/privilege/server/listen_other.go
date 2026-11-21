//go:build !darwin && !linux && !freebsd && !netbsd && !openbsd && !windows

package server

import (
	"net"

	"github.com/myclash/myclash/internal/errs"
)

// listen 在不支持的平台上返回 KindUnsupported。
func listen(string, uint32) (net.Listener, error) {
	return nil, errs.Wrap(errs.KindUnsupported, "监听提权服务",
		errString("当前平台不支持提权服务"))
}
