//go:build windows

package client

import (
	"context"
	"fmt"
	"net"
	"os"
	"strings"
	"time"

	"golang.org/x/sys/windows"
)

// DefaultPipeName 是命名管道的默认地址。
const DefaultPipeName = `\\.\pipe\myclash-helper`

// DefaultSocketPath 返回 Windows 上 helper 的命名管道地址。
func DefaultSocketPath() string { return DefaultPipeName }

// dial 连接命名管道；管道忙时短暂等待，直到成功或上下文结束。
func dial(ctx context.Context, pipePath string) (net.Conn, error) {
	name := normalizePipeName(pipePath)
	path, err := windows.UTF16PtrFromString(name)
	if err != nil {
		return nil, err
	}
	for {
		handle, openErr := windows.CreateFile(
			path,
			windows.GENERIC_READ|windows.GENERIC_WRITE,
			0, nil, windows.OPEN_EXISTING, 0, 0,
		)
		if openErr == nil {
			return newPipeConn(handle, name), nil
		}
		if openErr != windows.ERROR_PIPE_BUSY {
			return nil, fmt.Errorf("连接命名管道: %w", openErr)
		}
		// 管道实例已满：短暂等待后重试，直到成功或上下文结束。
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(50 * time.Millisecond):
		}
	}
}

// normalizePipeName 补全 `\\.\pipe\` 前缀。
func normalizePipeName(path string) string {
	if strings.HasPrefix(path, `\\.\pipe\`) {
		return path
	}
	return `\\.\pipe\` + strings.TrimPrefix(path, `\\.\pipe\`)
}

// pipeConn 把命名管道句柄包装成 net.Conn。
//
// 命名管道句柄没有可用的 deadline 语义，超时由客户端在调用层统一处理。
type pipeConn struct {
	file *os.File
	name string
}

// newPipeConn 用句柄创建连接。
func newPipeConn(handle windows.Handle, name string) net.Conn {
	return &pipeConn{file: os.NewFile(uintptr(handle), name), name: name}
}

// Read 从管道读取。
func (c *pipeConn) Read(p []byte) (int, error) { return c.file.Read(p) }

// Write 向管道写入。
func (c *pipeConn) Write(p []byte) (int, error) { return c.file.Write(p) }

// Close 关闭管道。
func (c *pipeConn) Close() error { return c.file.Close() }

// LocalAddr 返回本地地址占位。
func (c *pipeConn) LocalAddr() net.Addr { return pipeAddr(c.name) }

// RemoteAddr 返回对端地址占位。
func (c *pipeConn) RemoteAddr() net.Addr { return pipeAddr(c.name) }

// SetDeadline 忽略期限设置（由调用层超时控制）。
func (c *pipeConn) SetDeadline(time.Time) error { return nil }

// SetReadDeadline 忽略读期限。
func (c *pipeConn) SetReadDeadline(time.Time) error { return nil }

// SetWriteDeadline 忽略写期限。
func (c *pipeConn) SetWriteDeadline(time.Time) error { return nil }

// pipeAddr 是命名管道的 net.Addr 实现。
type pipeAddr string

// Network 返回传输类型。
func (a pipeAddr) Network() string { return "pipe" }

// String 返回管道名。
func (a pipeAddr) String() string { return string(a) }
