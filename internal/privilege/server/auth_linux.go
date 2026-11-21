//go:build linux

package server

import (
	"fmt"
	"net"

	"golang.org/x/sys/unix"
)

// peerIdentity 用 SO_PEERCRED 取对端 UID 与主组。
func peerIdentity(conn net.Conn) (PeerIdentity, error) {
	unixConn, ok := conn.(*net.UnixConn)
	if !ok {
		return PeerIdentity{}, fmt.Errorf("不是 unix socket 连接")
	}
	raw, err := unixConn.SyscallConn()
	if err != nil {
		return PeerIdentity{}, err
	}
	var cred *unix.Ucred
	var sockErr error
	if err := raw.Control(func(fd uintptr) {
		cred, sockErr = unix.GetsockoptUcred(int(fd), unix.SOL_SOCKET, unix.SO_PEERCRED)
	}); err != nil {
		return PeerIdentity{}, err
	}
	if sockErr != nil {
		return PeerIdentity{}, sockErr
	}
	if cred == nil {
		return PeerIdentity{}, fmt.Errorf("无法读取对端凭据")
	}
	return PeerIdentity{UID: cred.Uid, GID: cred.Gid}, nil
}
