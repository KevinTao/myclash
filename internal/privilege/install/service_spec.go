package install

import (
	"fmt"
	"strings"
)

// ServiceSpec 是注册系统服务所需的信息。
type ServiceSpec struct {
	// ID 是服务注册名。
	ID string
	// HelperPath 是 helper 安装后的路径。
	HelperPath string
	// UnitPath 是服务定义文件路径；Windows 为空。
	UnitPath string
	// LogPath 是服务日志路径；空表示由系统日志收集。
	LogPath string
	// RecordPath 是安装记录路径（Windows 服务参数使用）。
	RecordPath string
	// SocketPath 是 helper 通讯地址。
	SocketPath string
	// StatePath 是内核状态文件路径。
	StatePath string
	// DataDir 是应用数据目录。
	DataDir string
}

// unitFile 返回服务定义文件的路径与内容；ok=false 表示该平台不使用文件。
func unitFile(goos string, spec ServiceSpec) (path, content string, ok bool) {
	switch goos {
	case "darwin":
		return spec.UnitPath, launchdPlist(spec), true
	case "linux":
		return spec.UnitPath, systemdUnit(spec), true
	default:
		return "", "", false
	}
}

// launchdPlist 生成 LaunchDaemon 定义。
func launchdPlist(spec ServiceSpec) string {
	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="UTF-8"?>` + "\n")
	b.WriteString(`<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" ` +
		`"http://www.apple.com/DTDs/PropertyList-1.0.dtd">` + "\n")
	b.WriteString(`<plist version="1.0">` + "\n<dict>\n")
	b.WriteString("  <key>Label</key>\n  <string>" + spec.ID + "</string>\n")
	b.WriteString("  <key>ProgramArguments</key>\n  <array>\n")
	b.WriteString("    <string>" + spec.HelperPath + "</string>\n")
	b.WriteString("    <string>serve</string>\n")
	b.WriteString("  </array>\n")
	b.WriteString("  <key>RunAtLoad</key>\n  <true/>\n")
	b.WriteString("  <key>KeepAlive</key>\n  <true/>\n")
	if spec.LogPath != "" {
		b.WriteString("  <key>StandardOutPath</key>\n  <string>" + spec.LogPath + "</string>\n")
		b.WriteString("  <key>StandardErrorPath</key>\n  <string>" + spec.LogPath + "</string>\n")
	}
	b.WriteString("</dict>\n</plist>\n")
	return b.String()
}

// systemdUnit 生成 systemd 服务定义。
func systemdUnit(spec ServiceSpec) string {
	return fmt.Sprintf(`[Unit]
Description=MyClash privilege helper
After=network.target

[Service]
Type=simple
ExecStart=%s serve
Restart=always
RestartSec=3

[Install]
WantedBy=multi-user.target
`, spec.HelperPath)
}

// serviceCommand 是一条服务管理命令；IgnoreFailure 表示幂等前置步骤，失败可继续。
type serviceCommand struct {
	// Name 是命令名。
	Name string
	// Args 是参数。
	Args []string
	// IgnoreFailure 为 true 时忽略失败（如停止一个并不存在的旧服务）。
	IgnoreFailure bool
}

// registerCommands 返回注册并启动服务的命令序列（先停旧实例，保证幂等）。
func registerCommands(goos string, spec ServiceSpec) []serviceCommand {
	switch goos {
	case "darwin":
		// 顺序不能换：uninstall/旧版本会留下持久化的 disabled 状态，
		// 未 enable 就 bootstrap 会返回 "Input/output error"（exit 5）。
		return []serviceCommand{
			{Name: "launchctl", Args: []string{"bootout", "system/" + spec.ID}, IgnoreFailure: true},
			{Name: "launchctl", Args: []string{"enable", "system/" + spec.ID}, IgnoreFailure: true},
			{Name: "launchctl", Args: []string{"bootstrap", "system", spec.UnitPath}},
		}
	case "linux":
		return []serviceCommand{
			{Name: "systemctl", Args: []string{"daemon-reload"}},
			{Name: "systemctl", Args: []string{"enable", "--now", spec.ID + ".service"}},
		}
	case "windows":
		return []serviceCommand{
			{Name: "sc.exe", Args: []string{"stop", spec.ID}, IgnoreFailure: true},
			{Name: "sc.exe", Args: []string{"delete", spec.ID}, IgnoreFailure: true},
			{Name: "sc.exe", Args: []string{"create", spec.ID, "binPath=", spec.HelperPath + " serve",
				"start=", "auto", "DisplayName=", "MyClash Helper"}},
			{Name: "sc.exe", Args: []string{"start", spec.ID}},
		}
	default:
		return nil
	}
}

// unregisterCommands 返回停止并移除服务的命令序列。
func unregisterCommands(goos string, spec ServiceSpec) []serviceCommand {
	switch goos {
	case "darwin":
		// 不调用 disable：它会在 launchctl 数据库里留下持久的 disabled 记录，
		// 让下次安装的 bootstrap 失败（Input/output error）。卸载只需要 bootout。
		return []serviceCommand{
			{Name: "launchctl", Args: []string{"bootout", "system/" + spec.ID}, IgnoreFailure: true},
		}
	case "linux":
		return []serviceCommand{
			{Name: "systemctl", Args: []string{"disable", "--now", spec.ID + ".service"},
				IgnoreFailure: true},
			{Name: "systemctl", Args: []string{"daemon-reload"}},
		}
	case "windows":
		return []serviceCommand{
			{Name: "sc.exe", Args: []string{"stop", spec.ID}, IgnoreFailure: true},
			{Name: "sc.exe", Args: []string{"delete", spec.ID}, IgnoreFailure: true},
		}
	default:
		return nil
	}
}
