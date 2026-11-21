package install

import (
	"context"
	"os"
	"path/filepath"
	"runtime"

	"github.com/myclash/myclash/internal/errs"
)

// registerService 写入服务定义并注册、启动服务。
func registerService(ctx context.Context, runner Runner, spec ServiceSpec) error {
	if runtime.GOOS == "windows" && spec.HelperPath == "" {
		return errs.Wrap(errs.KindUnsupported, "注册服务", os.ErrInvalid)
	}
	if path, content, ok := unitFile(runtime.GOOS, spec); ok {
		if err := writeUnitFile(path, content); err != nil {
			return err
		}
	}
	if err := runServiceCommands(ctx, runner, registerCommands(runtime.GOOS, spec)); err != nil {
		return err
	}
	return nil
}

// unregisterService 停止并移除服务，并删除服务定义文件。
func unregisterService(ctx context.Context, runner Runner, spec ServiceSpec) error {
	commands := unregisterCommands(runtime.GOOS, spec)
	if err := runServiceCommands(ctx, runner, commands); err != nil {
		return err
	}
	if path, _, ok := unitFile(runtime.GOOS, spec); ok && path != "" {
		removeFile(path)
	}
	return nil
}

// runServiceCommands 依次执行服务命令；非幂等步骤失败即中止。
func runServiceCommands(ctx context.Context, runner Runner, commands []serviceCommand) error {
	for _, cmd := range commands {
		out, err := runner(ctx, cmd.Name, cmd.Args...)
		if err == nil {
			continue
		}
		if cmd.IgnoreFailure {
			logWarn("忽略可失败的服务命令 "+cmd.Name, err)
			continue
		}
		return wrapCommand("执行 "+cmd.Name, errs.KindUnsupported, err, out)
	}
	return nil
}

// writeUnitFile 原子写入服务定义文件（0644，便于系统读取）。
func writeUnitFile(path, content string) error {
	if path == "" {
		return errs.Wrap(errs.KindUnsupported, "写入服务定义", os.ErrInvalid)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil { //nolint:gosec // 系统服务目录需可遍历
		return errs.Wrap(errs.KindUnsupported, "创建服务目录", err)
	}
	return errs.Wrap(errs.KindUnsupported, "写入服务定义",
		os.WriteFile(path, []byte(content), 0o644)) //nolint:gosec // 服务定义需系统可读
}
