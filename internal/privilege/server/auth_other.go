//go:build !darwin && !linux && !windows

package server

import (
	"net"

	"github.com/myclash/myclash/internal/errs"
)

// peerIdentity 在不支持的平台上始终失败，保证任意 GOOS 可编译。
func peerIdentity(net.Conn) (PeerIdentity, error) {
	return PeerIdentity{}, errs.Wrap(errs.KindUnsupported, "校验调用方身份",
		errNoPeerIdentity)
}

// errNoPeerIdentity 说明该平台没有可用的对端身份来源。
var errNoPeerIdentity = errString("当前平台不支持对端身份校验")
