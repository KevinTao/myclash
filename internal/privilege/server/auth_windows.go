//go:build windows

package server

import (
	"fmt"
	"net"

	"golang.org/x/sys/windows"
)

// handleConn 是能暴露命名管道句柄的连接。
type handleConn interface {
	// Handle 返回底层命名管道句柄。
	Handle() windows.Handle
}

// peerIdentity 取命名管道客户端进程的用户 SID。
func peerIdentity(conn net.Conn) (PeerIdentity, error) {
	hc, ok := conn.(handleConn)
	if !ok {
		return PeerIdentity{}, fmt.Errorf("不是命名管道连接")
	}
	var pid uint32
	if err := windows.GetNamedPipeClientProcessId(hc.Handle(), &pid); err != nil {
		return PeerIdentity{}, fmt.Errorf("读取客户端进程: %w", err)
	}
	proc, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return PeerIdentity{}, fmt.Errorf("打开客户端进程: %w", err)
	}
	defer windows.CloseHandle(proc) //nolint:errcheck // 关闭失败不影响判定

	var token windows.Token
	if err := windows.OpenProcessToken(proc, windows.TOKEN_QUERY, &token); err != nil {
		return PeerIdentity{}, fmt.Errorf("打开客户端令牌: %w", err)
	}
	defer token.Close() //nolint:errcheck // 关闭失败不影响判定

	user, err := token.GetTokenUser()
	if err != nil {
		return PeerIdentity{}, fmt.Errorf("读取客户端用户: %w", err)
	}
	if user.User.Sid == nil {
		return PeerIdentity{}, fmt.Errorf("客户端令牌没有用户 SID")
	}
	return PeerIdentity{SID: user.User.Sid.String()}, nil
}
