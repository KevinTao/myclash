package install

import (
	"context"
	"fmt"
	"log/slog"
	"os/exec"
	"strings"

	"github.com/myclash/myclash/internal/core/logger"
	"github.com/myclash/myclash/internal/errs"
)

// Runner 执行一条系统命令并返回输出。
//
// 生产实现是 ExecRunner；测试注入记录器，断言命令序列而不触碰系统。
type Runner func(ctx context.Context, name string, args ...string) ([]byte, error)

// ExecRunner 用 os/exec 执行命令。
func ExecRunner(ctx context.Context, name string, args ...string) ([]byte, error) {
	// 命令与参数由本包常量与校验过的路径给出，不拼接用户输入。
	out, err := exec.CommandContext(ctx, name, args...).CombinedOutput() //nolint:gosec // 见上
	if err != nil {
		return out, fmt.Errorf("%s: %w: %s", name, err, strings.TrimSpace(string(out)))
	}
	return out, nil
}

// logWarn 记录一条脱敏告警。
func logWarn(msg string, err error) {
	if err == nil {
		return
	}
	slog.Warn(msg, "err", logger.Sanitize(err.Error()))
}

// wrapCommand 把命令失败映射为错误分类。
func wrapCommand(op string, kind errs.Kind, err error, out []byte) error {
	detail := strings.TrimSpace(string(out))
	if detail != "" {
		return errs.Wrap(kind, op, fmt.Errorf("%w（%s）", err, detail))
	}
	return errs.Wrap(kind, op, err)
}
