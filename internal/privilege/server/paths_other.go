//go:build !darwin && !linux && !windows

package server

import (
	"os"
	"path/filepath"
)

// otherDir 返回不支持平台上的记录目录，保证任意 GOOS 可编译。
func otherDir() string { return filepath.Join(os.TempDir(), "myclash-helper") }

// RecordPath 返回不支持平台上的安装记录路径。
func RecordPath() string { return filepath.Join(otherDir(), FileName) }

// SocketPath 返回不支持平台上的 helper socket 路径。
func SocketPath() string { return filepath.Join(otherDir(), "helper.sock") }

// StatePath 返回不支持平台上的状态文件路径。
func StatePath() string { return filepath.Join(otherDir(), "state.json") }

// RequiresSID 报告本平台是否用 SID 表示调用方身份。
func RequiresSID() bool { return false }
