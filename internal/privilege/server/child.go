package server

import (
	"context"
	"io"
	"os"
	"os/exec"
	"path/filepath"
)

// LaunchSpec 描述一次内核进程的启动参数。
//
// secret 不经命令行传递（避免被 ps 看到），而是通过 stdin 的第一行下达。
type LaunchSpec struct {
	// AppPath 是应用二进制路径，以 --core 方式运行内核。
	AppPath string
	// ConfigPath 是运行配置路径。
	ConfigPath string
	// SocketPath 是内核 REST 的 unix socket 路径。
	SocketPath string
	// LogPath 是内核日志路径。
	LogPath string
	// Secret 是内核 REST 访问令牌。
	Secret string
}

// child 是已启动的内核进程句柄。
type child interface {
	// PID 返回进程号。
	PID() int
	// WriteCommand 向 stdin 写一行控制命令（reload/shutdown）。
	WriteCommand(line string) error
	// Kill 强杀整个进程组。
	Kill() error
	// Done 在进程退出后关闭。
	Done() <-chan struct{}
	// ExitErr 返回退出原因；需在 Done 关闭后调用。
	ExitErr() error
}

// spawner 启动内核进程；测试可注入假实现。
type spawner func(ctx context.Context, spec LaunchSpec) (child, error)

// execChild 是 exec.Cmd 实现的 child。
type execChild struct {
	stdin io.WriteCloser
	pid   int
	kill  func(pid int) error
	done  chan struct{}
	err   error
}

// PID 返回进程号。
func (c *execChild) PID() int { return c.pid }

// WriteCommand 向内核 stdin 写一行控制命令。
func (c *execChild) WriteCommand(line string) error {
	if c.stdin == nil {
		return os.ErrClosed
	}
	_, err := io.WriteString(c.stdin, line+"\n")
	return err
}

// Kill 强杀进程组；进程已退出时返回成功。
func (c *execChild) Kill() error {
	select {
	case <-c.done:
		return nil
	default:
	}
	return c.kill(c.pid)
}

// Done 在进程退出后关闭。
func (c *execChild) Done() <-chan struct{} { return c.done }

// ExitErr 返回退出原因。
func (c *execChild) ExitErr() error {
	<-c.done
	return c.err
}

// execSpawner 用 exec.Cmd 启动内核进程。
//
// 内核是应用二进制的 --core 模式：stdout/stderr 经脱敏写入日志文件，
// secret 走 stdin 第一行，控制命令随后续行下达。
func execSpawner(_ context.Context, spec LaunchSpec) (child, error) {
	logFile, err := openLogFile(spec.LogPath)
	if err != nil {
		return nil, err
	}
	// appPath 来自 install.json，且已通过路径白名单校验。
	cmd := exec.Command( //nolint:gosec // 见上
		spec.AppPath,
		"--core",
		"--config", spec.ConfigPath,
		"--socket", spec.SocketPath,
		"--log", spec.LogPath,
	)
	cmd.Dir = filepath.Dir(spec.ConfigPath)
	cmd.SysProcAttr = sysProcAttr()
	cmd.Stdout = logFile
	cmd.Stderr = logFile

	stdin, err := cmd.StdinPipe()
	if err != nil {
		_ = logFile.Close()
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		_ = logFile.Close()
		return nil, err
	}

	childProc := &execChild{
		stdin: stdin,
		pid:   cmd.Process.Pid,
		kill:  killGroup,
		done:  make(chan struct{}),
	}
	go func() {
		childProc.err = cmd.Wait()
		// Stdout/Stderr 不是 *os.File 时，exec 用管道在父进程里复制输出；
		// 必须等复制结束（Wait 返回）后再关闭日志句柄，否则日志会丢。
		_ = logFile.Close()
		_ = stdin.Close()
		close(childProc.done)
	}()
	// 第一条命令是 secret；它只在内存与 stdin 中出现。
	if err := childProc.WriteCommand("secret " + spec.Secret); err != nil {
		_ = childProc.Kill()
		<-childProc.Done()
		return nil, err
	}
	return childProc, nil
}
