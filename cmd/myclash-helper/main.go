// Command myclash-helper 是随应用分发的提权服务二进制。
//
// 子命令：
//
//	install   复制自身、写安装记录、注册系统服务并启动（需管理员权限）
//	uninstall 停止内核与服务、删除注册项与文件（需管理员权限）
//	serve     以服务身份运行，接受应用的 8 个白名单操作
//	status    输出安装与运行状态（JSON）
//
// 它只读取安装记录声明的路径，不提供任意命令、任意文件或任意 URL 能力。
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/myclash/myclash/internal/privilege/install"
	"github.com/myclash/myclash/internal/privilege/server"
)

// version 是服务构建版本，由构建时 -ldflags "-X main.version=..." 注入。
var version = "dev"

// main 分发子命令。
func main() {
	slog.SetDefault(slog.New(slog.NewTextHandler(os.Stderr, nil)))
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}
	var err error
	switch os.Args[1] {
	case install.SubServe:
		err = runServe(os.Args[2:])
	case install.SubInstall:
		err = runInstall(os.Args[2:])
	case install.SubUninstall:
		err = runUninstall(os.Args[2:])
	case install.SubStatus:
		err = runStatus(os.Args[2:])
	case "version", "--version", "-version":
		fmt.Println(version)
	default:
		usage()
		os.Exit(2)
	}
	if err != nil {
		slog.Error("提权服务命令失败", "err", err)
		os.Exit(1)
	}
}

// usage 打印用法。
func usage() {
	fmt.Fprintln(os.Stderr, "用法: myclash-helper <install|uninstall|serve|status|version> [参数]")
}

// runServe 以服务身份运行，直到收到信号或应用断开。
func runServe(args []string) error {
	fs := flag.NewFlagSet("serve", flag.ExitOnError)
	recordPath := fs.String("record", "", "安装记录路径")
	socketPath := fs.String("socket", "", "监听地址")
	_ = fs.Parse(args)

	paths := install.DefaultPaths()
	if *recordPath != "" {
		paths.Record = *recordPath
	}
	if *socketPath != "" {
		paths.Socket = *socketPath
	}
	record, err := server.LoadRecord(paths.Record)
	if err != nil {
		return fmt.Errorf("读取安装记录: %w", err)
	}

	ctx, stop := signal.NotifyContext(context.Background(),
		syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	service := server.NewService(server.Options{
		Record:     record,
		SocketPath: paths.Socket,
	})
	slog.Info("提权服务启动", "version", version, "socket", paths.Socket)

	// 上一次异常退出可能留下内核进程；宽限期后回收。
	go func() {
		if err := service.Supervisor().ReclaimOrphans(ctx); err != nil {
			slog.Warn("回收遗留内核失败", "err", err)
		}
	}()

	serveErr := service.Serve(ctx)
	service.Supervisor().Shutdown(context.Background())
	return serveErr
}

// runInstall 在已提权的进程里完成安装。
func runInstall(args []string) error {
	fs := flag.NewFlagSet("install", flag.ExitOnError)
	bound, ids := bindInstallFlags(fs)
	force := fs.Bool("force", false, "修复或重装")
	_ = fs.Parse(args)
	opts := *bound
	applyIDs(&opts, ids)
	opts.Version = chooseVersion(opts.Version)
	install.Version = opts.Version

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	if *force {
		// 注册流程本身幂等；force 额外先清理旧注册，保证替换旧版本。
		_ = install.LocalUninstall(context.Background(), opts)
	}
	if err := install.LocalInstall(ctx, opts); err != nil {
		return fmt.Errorf("安装提权服务: %w", err)
	}
	fmt.Println("installed", opts.Version)
	return nil
}

// runUninstall 在已提权的进程里完成卸载。
func runUninstall(args []string) error {
	fs := flag.NewFlagSet("uninstall", flag.ExitOnError)
	bound, ids := bindInstallFlags(fs)
	_ = fs.Parse(args)
	opts := *bound
	applyIDs(&opts, ids)
	install.Version = chooseVersion(opts.Version)

	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	if err := install.LocalUninstall(ctx, opts); err != nil {
		return fmt.Errorf("卸载提权服务: %w", err)
	}
	fmt.Println("uninstalled")
	return nil
}

// statusJSON 是 status 子命令的输出。
type statusJSON struct {
	// Version 是 helper 自身版本。
	Version string `json:"version"`
	// Proto 是协议版本。
	Proto uint16 `json:"proto"`
	// Installed 表示安装记录、二进制或注册项存在。
	Installed bool `json:"installed"`
	// Running 表示 socket 握手成功。
	Running bool `json:"running"`
	// ServiceVersion 是握手返回的服务版本。
	ServiceVersion string `json:"serviceVersion,omitempty"`
	// RecordVersion 是安装记录里的版本。
	RecordVersion string `json:"recordVersion,omitempty"`
	// ErrorKind 是握手失败分类。
	ErrorKind string `json:"errorKind,omitempty"`
}

// runStatus 输出安装与运行状态。
func runStatus(args []string) error {
	fs := flag.NewFlagSet("status", flag.ExitOnError)
	recordPath := fs.String("record", "", "安装记录路径")
	socketPath := fs.String("socket", "", "监听地址")
	_ = fs.Parse(args)

	paths := install.DefaultPaths()
	if *recordPath != "" {
		paths.Record = *recordPath
	}
	if *socketPath != "" {
		paths.Socket = *socketPath
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	status, _ := install.Probe(ctx, paths)
	out := statusJSON{
		Version: version, Proto: 1,
		Installed: status.Installed, Running: status.Running,
		ServiceVersion: status.Version, RecordVersion: status.RecordVersion,
		ErrorKind: status.ErrorKind,
	}
	data, err := json.MarshalIndent(out, "", "  ")
	if err != nil {
		return err
	}
	fmt.Println(string(data))
	return nil
}

// installIDs 是安装用户身份的命令行绑定。
type installIDs struct {
	// uid 与 gid 是 unix 安装用户身份。
	uid, gid *uint
	// sid 是 Windows 安装用户 SID。
	sid *string
}

// applyIDs 把命令行身份写回安装选项。
func applyIDs(opts *install.Options, ids *installIDs) {
	if ids == nil {
		return
	}
	if ids.uid != nil {
		// UID/GID 在 unix 上落在 uint32 范围内；Windows 侧另用 --sid。
		opts.UID = uint32(*ids.uid) //nolint:gosec // 见上
	}
	if ids.gid != nil {
		opts.GID = uint32(*ids.gid) //nolint:gosec // 见上
	}
	if ids.sid != nil && *ids.sid != "" {
		opts.SID = *ids.sid
	}
}

// bindInstallFlags 绑定 install/uninstall 共用的路径与身份参数。
func bindInstallFlags(fs *flag.FlagSet) (*install.Options, *installIDs) {
	defaults := install.DefaultPaths()
	opts := &install.Options{}
	ids := &installIDs{
		uid: fs.Uint("uid", 0, "安装用户 UID"),
		gid: fs.Uint("gid", 0, "安装用户 GID"),
		sid: fs.String("sid", "", "安装用户 SID（Windows）"),
	}
	fs.StringVar(&opts.AppPath, "app", "", "应用二进制路径")
	fs.StringVar(&opts.DataDir, "data", "", "应用数据目录")
	fs.StringVar(&opts.HelperSource, "source", "", "helper 来源路径")
	fs.StringVar(&opts.Version, "version", version, "helper 版本")
	fs.StringVar(&opts.Paths.Helper, "helper", defaults.Helper, "helper 安装路径")
	fs.StringVar(&opts.Paths.Record, "record", defaults.Record, "安装记录路径")
	fs.StringVar(&opts.Paths.Socket, "socket", defaults.Socket, "监听地址")
	fs.StringVar(&opts.Paths.Unit, "unit", defaults.Unit, "服务定义路径")
	fs.StringVar(&opts.Paths.LogPath, "log", defaults.LogPath, "服务日志路径")
	fs.StringVar(&opts.Paths.State, "state", defaults.State, "内核状态路径")
	fs.StringVar(&opts.Paths.ServiceID, "service-id", defaults.ServiceID, "服务注册名")
	return opts, ids
}

// chooseVersion 选择要写入安装记录的版本。
func chooseVersion(flagValue string) string {
	if flagValue != "" {
		return flagValue
	}
	return version
}
