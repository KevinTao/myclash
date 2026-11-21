// Package corehost 实现应用二进制的 --core 模式：以管理员身份运行内嵌内核。
//
// 它由提权服务拉起，只做四件事：读取 stdin 下达的 secret、加载配置启动
// 内核、按 stdin 命令重载或退出、把日志脱敏后写出。EOF 等价于 shutdown，
// 因此应用崩溃或服务停止后内核不会成为孤儿。
package corehost

import (
	"bufio"
	"context"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"

	"github.com/myclash/myclash/internal/core/logger"
	"github.com/myclash/myclash/internal/mihomo/embed"
)

// secretPrefix 是 stdin 第一行的固定前缀。
const secretPrefix = "secret "

// Options 是 --core 模式的启动参数。
type Options struct {
	// ConfigPath 是运行配置路径。
	ConfigPath string
	// SocketPath 是 REST 接口监听的 unix socket 路径。
	SocketPath string
	// LogPath 是内核日志路径（服务端会重定向 stdout/stderr，这里仅记录）。
	LogPath string
}

// Kernel 是 corehost 需要的内核能力。
type Kernel interface {
	// Start 应用配置并启动内核。
	Start(ctx context.Context, cfg []byte) error
	// Stop 关闭内核并释放资源。
	Stop(ctx context.Context) error
}

// Deps 是可注入依赖，便于无内核测试。
type Deps struct {
	// NewKernel 用 socket、secret 与工作目录创建内核。
	NewKernel func(socketPath, secret, homeDir string) Kernel
	// ReadFile 读取配置正文。
	ReadFile func(path string) ([]byte, error)
	// Output 是日志输出；nil 表示 os.Stdout。
	Output io.Writer
}

// IsCoreCommand 报告命令行是否要求进入 --core 模式。
//
// 该判断必须在单实例锁与任何 UI 初始化之前完成。
func IsCoreCommand(args []string) bool {
	for _, arg := range args {
		if arg == "--core" {
			return true
		}
	}
	return false
}

// ParseArgs 解析 --core 之后的参数。
func ParseArgs(args []string) (Options, error) {
	fs := flag.NewFlagSet("core", flag.ContinueOnError)
	config := fs.String("config", "", "运行配置路径")
	socket := fs.String("socket", "", "REST unix socket 路径")
	logPath := fs.String("log", "", "内核日志路径")
	if err := fs.Parse(args); err != nil {
		return Options{}, err
	}
	if *config == "" {
		return Options{}, fmt.Errorf("缺少 --config")
	}
	if *socket == "" {
		return Options{}, fmt.Errorf("缺少 --socket")
	}
	return Options{ConfigPath: *config, SocketPath: *socket, LogPath: *logPath}, nil
}

// Run 执行内核托管，直到 stdin 下达 shutdown 或读到 EOF。
func Run(ctx context.Context, opts Options, stdin io.Reader, deps Deps) error {
	if deps.NewKernel == nil {
		deps.NewKernel = newEmbedKernel
	}
	if deps.ReadFile == nil {
		deps.ReadFile = os.ReadFile
	}
	installLogging(deps.Output)

	reader := bufio.NewReader(stdin)
	secret, err := readSecret(reader)
	if err != nil {
		return err
	}
	homeDir := filepath.Dir(opts.ConfigPath)
	kernel := deps.NewKernel(opts.SocketPath, secret, homeDir)

	if err := startKernel(ctx, kernel, deps.ReadFile, opts.ConfigPath); err != nil {
		return err
	}
	defer func() { _ = kernel.Stop(context.Background()) }()

	scanner := bufio.NewScanner(reader)
	for scanner.Scan() {
		switch strings.TrimSpace(scanner.Text()) {
		case "reload":
			if err := startKernel(ctx, kernel, deps.ReadFile, opts.ConfigPath); err != nil {
				return err
			}
		case "shutdown":
			return nil
		case "":
			continue
		default:
			slog.Warn("忽略未知的内核控制命令")
		}
	}
	return nil
}

// readSecret 读取 stdin 第一行的 secret。
func readSecret(reader *bufio.Reader) (string, error) {
	line, err := reader.ReadString('\n')
	if err != nil && line == "" {
		return "", fmt.Errorf("读取 secret: %w", err)
	}
	line = strings.TrimSpace(line)
	if !strings.HasPrefix(line, secretPrefix) {
		return "", fmt.Errorf("第一行必须是 %q", strings.TrimSpace(secretPrefix))
	}
	secret := strings.TrimSpace(strings.TrimPrefix(line, secretPrefix))
	if secret == "" {
		return "", fmt.Errorf("secret 为空")
	}
	return secret, nil
}

// startKernel 读取配置并启动内核。
func startKernel(
	ctx context.Context, kernel Kernel, readFile func(string) ([]byte, error), path string,
) error {
	cfg, err := readFile(path)
	if err != nil {
		return fmt.Errorf("读取运行配置: %w", err)
	}
	return kernel.Start(ctx, cfg)
}

// installLogging 把默认日志器换成脱敏输出，避免内核日志泄漏订阅凭据。
func installLogging(out io.Writer) {
	if out == nil {
		out = os.Stdout
	}
	handler := slog.NewTextHandler(&sanitizeWriter{w: out},
		&slog.HandlerOptions{Level: slog.LevelInfo})
	slog.SetDefault(slog.New(handler))
}

// sanitizeWriter 在写出前脱敏。
type sanitizeWriter struct {
	w io.Writer
}

// Write 先脱敏再写出，返回原始长度。
func (s *sanitizeWriter) Write(p []byte) (int, error) {
	if _, err := io.WriteString(s.w, logger.Sanitize(string(p))); err != nil {
		return 0, err
	}
	return len(p), nil
}

// newEmbedKernel 创建进程内内核（在 --core 进程里就是「内核本体」）。
func newEmbedKernel(socketPath, secret, homeDir string) Kernel {
	return embed.New(embed.Options{SocketPath: socketPath, Secret: secret, HomeDir: homeDir})
}
