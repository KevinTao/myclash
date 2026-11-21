//go:build darwin

package server

import "path/filepath"

// 平台固定路径：安装记录、helper socket 与内核状态。
const (
	recordDirDarwin = "/Library/Application Support/io.github.myclash.myclash"
	socketDirDarwin = "/var/run/myclash-helper"
)

// RecordPath 返回 macOS 的安装记录路径。
func RecordPath() string { return filepath.Join(recordDirDarwin, FileName) }

// SocketPath 返回 macOS 的 helper socket 路径。
func SocketPath() string { return filepath.Join(socketDirDarwin, "helper.sock") }

// StatePath 返回 macOS 的内核状态文件路径。
func StatePath() string { return filepath.Join(socketDirDarwin, "state.json") }

// RequiresSID 报告本平台是否用 SID 表示调用方身份。
func RequiresSID() bool { return false }
