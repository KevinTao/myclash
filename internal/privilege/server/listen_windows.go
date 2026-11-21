//go:build windows

package server

import (
	"fmt"
	"net"
	"os"
	"sync"
	"sync/atomic"
	"time"

	"golang.org/x/sys/windows"
)

// pipeListener 是命名管道监听器（每次 Accept 新建一个管道实例）。
type pipeListener struct {
	name   string
	closed atomic.Bool

	mu      sync.Mutex
	current windows.Handle
}

// listen 创建命名管道监听器。
func listen(pipePath string, _ uint32) (net.Listener, error) {
	if pipePath == "" {
		return nil, fmt.Errorf("管道路径为空")
	}
	return &pipeListener{name: pipePath}, nil
}

// Accept 等待一个客户端连接。
func (l *pipeListener) Accept() (net.Conn, error) {
	for {
		if l.closed.Load() {
			return nil, net.ErrClosed
		}
		handle, err := windows.CreateNamedPipe(
			windows.StringToUTF16Ptr(l.name),
			windows.PIPE_ACCESS_DUPLEX,
			windows.PIPE_TYPE_BYTE|windows.PIPE_READMODE_BYTE|windows.PIPE_WAIT,
			windows.PIPE_UNLIMITED_INSTANCES,
			1<<16, 1<<16, 0, nil,
		)
		if err != nil {
			return nil, err
		}
		l.mu.Lock()
		l.current = handle
		l.mu.Unlock()

		err = windows.ConnectNamedPipe(handle, nil)
		if err == windows.ERROR_PIPE_CONNECTED {
			err = nil
		}
		l.mu.Lock()
		l.current = 0
		l.mu.Unlock()
		if err != nil {
			_ = windows.CloseHandle(handle)
			if l.closed.Load() {
				return nil, net.ErrClosed
			}
			continue
		}
		return newServerPipeConn(handle), nil
	}
}

// Close 取消等待并关闭当前管道实例。
func (l *pipeListener) Close() error {
	l.closed.Store(true)
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.current != 0 {
		_ = windows.CancelIoEx(l.current, nil)
		_ = windows.CloseHandle(l.current)
		l.current = 0
	}
	return nil
}

// Addr 返回管道名。
func (l *pipeListener) Addr() net.Addr { return pipeAddr(l.name) }

// serverPipeConn 是服务端的命名管道连接。
type serverPipeConn struct {
	handle windows.Handle
	file   *os.File
}

// newServerPipeConn 用句柄创建连接。
func newServerPipeConn(handle windows.Handle) *serverPipeConn {
	return &serverPipeConn{handle: handle, file: os.NewFile(uintptr(handle), "myclash-helper-pipe")}
}

// Handle 暴露句柄，供对端 SID 校验使用。
func (c *serverPipeConn) Handle() windows.Handle { return c.handle }

// Read 从管道读取。
func (c *serverPipeConn) Read(p []byte) (int, error) { return c.file.Read(p) }

// Write 向管道写入。
func (c *serverPipeConn) Write(p []byte) (int, error) { return c.file.Write(p) }

// Close 关闭管道。
func (c *serverPipeConn) Close() error { return c.file.Close() }

// LocalAddr 返回本地地址占位。
func (c *serverPipeConn) LocalAddr() net.Addr { return pipeAddr("local") }

// RemoteAddr 返回对端地址占位。
func (c *serverPipeConn) RemoteAddr() net.Addr { return pipeAddr("remote") }

// SetDeadline 忽略期限（超时由服务端读写循环控制）。
func (c *serverPipeConn) SetDeadline(time.Time) error { return nil }

// SetReadDeadline 忽略读期限。
func (c *serverPipeConn) SetReadDeadline(time.Time) error { return nil }

// SetWriteDeadline 忽略写期限。
func (c *serverPipeConn) SetWriteDeadline(time.Time) error { return nil }

// pipeAddr 是命名管道的 net.Addr 实现。
type pipeAddr string

// Network 返回传输类型。
func (a pipeAddr) Network() string { return "pipe" }

// String 返回管道名。
func (a pipeAddr) String() string { return string(a) }
