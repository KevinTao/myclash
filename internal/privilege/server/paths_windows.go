//go:build windows

package server

import (
	"os"
	"path/filepath"
)

// PipeName 是 Windows 上 helper 的命名管道地址。
const PipeName = `\\.\pipe\myclash-helper`

// recordDir 返回 ProgramData 下的安装目录；无法获取时回落到当前目录。
func recordDir() string {
	if dir := os.Getenv("ProgramData"); dir != "" {
		return filepath.Join(dir, "MyClash")
	}
	return filepath.Join(os.Getenv("ProgramFiles"), "MyClash")
}

// RecordPath 返回 Windows 的安装记录路径。
func RecordPath() string { return filepath.Join(recordDir(), FileName) }

// SocketPath 返回 Windows 的 helper 命名管道地址。
func SocketPath() string { return PipeName }

// StatePath 返回 Windows 的内核状态文件路径。
func StatePath() string { return filepath.Join(recordDir(), "state.json") }

// RequiresSID 报告本平台是否用 SID 表示调用方身份。
func RequiresSID() bool { return true }
