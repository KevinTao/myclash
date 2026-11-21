package install

import (
	"os"
	"path/filepath"
	"runtime"
)

// Paths 是安装器使用的固定路径与服务标识。
type Paths struct {
	// Record 是 install.json 路径。
	Record string
	// Helper 是 helper 二进制的安装目标路径。
	Helper string
	// Socket 是 helper 的通讯地址（unix socket 或命名管道）。
	Socket string
	// Unit 是服务定义文件（plist / systemd unit）；Windows 为空。
	Unit string
	// State 是服务记录的内核状态文件路径。
	State string
	// LogPath 是服务日志路径。
	LogPath string
	// ServiceID 是服务注册名。
	ServiceID string
}

// DefaultPaths 返回当前平台的默认安装路径。
func DefaultPaths() Paths { return defaultPaths(runtime.GOOS) }

// defaultPaths 返回指定平台的默认安装路径（纯函数，便于三平台断言）。
func defaultPaths(goos string) Paths {
	switch goos {
	case "darwin":
		return Paths{
			Record:    "/Library/Application Support/io.github.myclash.myclash/install.json",
			Helper:    "/Library/PrivilegedHelperTools/io.github.myclash.myclash.helper",
			Socket:    "/var/run/myclash-helper/helper.sock",
			Unit:      "/Library/LaunchDaemons/io.github.myclash.myclash.helper.plist",
			State:     "/var/run/myclash-helper/state.json",
			LogPath:   "/var/log/myclash-helper.log",
			ServiceID: "io.github.myclash.myclash.helper",
		}
	case "linux":
		return Paths{
			Record:    "/etc/myclash-helper/install.json",
			Helper:    "/usr/local/libexec/myclash-helper",
			Socket:    "/run/myclash-helper/helper.sock",
			Unit:      "/etc/systemd/system/myclash-helper.service",
			State:     "/run/myclash-helper/state.json",
			LogPath:   "",
			ServiceID: "myclash-helper",
		}
	case "windows":
		programData := os.Getenv("ProgramData")
		if programData == "" {
			programData = `C:\ProgramData`
		}
		programFiles := os.Getenv("ProgramFiles")
		if programFiles == "" {
			programFiles = `C:\Program Files`
		}
		base := filepath.Join(programData, "MyClash")
		return Paths{
			Record:    filepath.Join(base, "install.json"),
			Helper:    filepath.Join(programFiles, "MyClash", "myclash-helper.exe"),
			Socket:    `\\.\pipe\myclash-helper`,
			Unit:      "",
			State:     filepath.Join(base, "state.json"),
			LogPath:   filepath.Join(base, "helper.log"),
			ServiceID: "MyClashHelper",
		}
	default:
		return Paths{}
	}
}
