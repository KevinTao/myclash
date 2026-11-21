package server

import (
	"errors"
	"net"
)

// ErrUnauthorized 表示调用方身份不是安装用户。
var ErrUnauthorized = errors.New("调用方身份不被允许")

// PeerIdentity 是连接对端的身份。
type PeerIdentity struct {
	// UID 是 unix 对端用户 ID。
	UID uint32
	// GID 是 unix 对端主组 ID。
	GID uint32
	// SID 是 Windows 对端用户 SID。
	SID string
}

// CheckPeer 校验对端身份：只允许安装用户与 root/SYSTEM。
//
// 身份来自内核提供的对端凭据（unix socket）或命名管道客户端进程令牌
// （Windows），不读取请求体里的任何自述。
func CheckPeer(conn net.Conn, rec InstallRecord) error {
	peer, err := peerIdentity(conn)
	if err != nil {
		return err
	}
	if RequiresSID() {
		if rec.SID == "" || peer.SID != rec.SID {
			return ErrUnauthorized
		}
		return nil
	}
	// root 可以调用（它本就能做任何事）；其他用户必须与安装用户一致。
	if peer.UID != rec.UID && peer.UID != 0 {
		return ErrUnauthorized
	}
	return nil
}
