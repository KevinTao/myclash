//go:build !windows

package install

import (
	"context"
	"errors"

	"github.com/myclash/myclash/internal/errs"
)

// shellExecuteRunas 只用于 Windows；其他平台返回不支持。
func shellExecuteRunas(context.Context, string, []string) error {
	return errs.Wrap(errs.KindUnsupported, "提权执行",
		errors.New("当前平台不支持 ShellExecute 提权"))
}
