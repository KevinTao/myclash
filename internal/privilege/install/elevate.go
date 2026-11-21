package install

import (
	"context"
	"errors"
	"fmt"
	"runtime"
	"strings"

	"github.com/myclash/myclash/internal/errs"
)

// ElevateSpec 描述一次提权调用。
type ElevateSpec struct {
	// Command 是提权程序（osascript、pkexec 或 sc 之类）；空表示平台原生的
	// ShellExecute runas。
	Command string
	// Args 是传给提权程序的参数。
	Args []string
}

// runElevated 以管理员权限运行 helper 子命令。
func runElevated(ctx context.Context, opts Options, helperPath string, args []string) error {
	spec, err := buildElevateSpec(runtime.GOOS, helperPath, args)
	if err != nil {
		return err
	}
	if spec.Command == "" {
		// Windows：ShellExecuteW + runas，等待进程退出并检查退出码。
		return shellExecuteRunas(ctx, helperPath, args)
	}
	out, err := opts.Runner(ctx, spec.Command, spec.Args...)
	if err != nil {
		return wrapCommand("提权执行", errs.KindNoPrivilege, err, out)
	}
	return nil
}

// buildElevateSpec 返回平台对应的提权调用（纯函数，便于三平台用例断言）。
func buildElevateSpec(goos, helperPath string, args []string) (ElevateSpec, error) {
	if helperPath == "" {
		return ElevateSpec{}, errs.Wrap(errs.KindUnsupported, "提权",
			errors.New("找不到服务程序"))
	}
	switch goos {
	case "darwin":
		// do shell script 只接受一个字符串参数：必须把「helper + 子命令」整体
		// 用 shell 引号拼好，再作为单个 AppleScript 字符串传入。拆成多个相邻
		// 字符串会让 osascript 报语法错误（-2740），连授权框都不会弹出。
		command := shellQuote(helperPath) + shellJoin(args)
		script := "do shell script " + osascriptQuote(command) + " with administrator privileges"
		return ElevateSpec{Command: "osascript", Args: []string{"-e", script}}, nil
	case "linux":
		return ElevateSpec{Command: "pkexec", Args: append([]string{helperPath}, args...)}, nil
	case "windows":
		return ElevateSpec{}, nil
	default:
		return ElevateSpec{}, errs.Wrap(errs.KindUnsupported, "提权",
			errors.New("当前平台不支持安装提权服务"))
	}
}

// osascriptQuote 把路径包成 AppleScript 字符串的安全字面量。
func osascriptQuote(s string) string {
	escaped := strings.ReplaceAll(s, `\`, `\\`)
	escaped = strings.ReplaceAll(escaped, `"`, `\"`)
	return `"` + escaped + `"`
}

// shellJoin 把参数拼成单引号形式，供 do shell script 执行。
func shellJoin(args []string) string {
	var b strings.Builder
	for _, arg := range args {
		b.WriteByte(' ')
		b.WriteString(shellQuote(arg))
	}
	return b.String()
}

// shellQuote 用单引号转义一个参数。
func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// ManualInstallHint 返回无提权手段时给用户的手动命令。
func ManualInstallHint(opts Options) string {
	opts = opts.withDefaults()
	args := append([]string{helperForInstall(opts)}, HelperInstallArgs(opts, true)...)
	return strings.Join(quoteAll(args), " ")
}

// quoteAll 把命令转成可复制的字符串（含 shell 引号）。
func quoteAll(args []string) []string {
	out := make([]string, len(args))
	for i, arg := range args {
		out[i] = fmt.Sprintf("%q", arg)
	}
	return out
}
