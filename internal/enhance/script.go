package enhance

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"sync/atomic"
	"time"

	"gopkg.in/yaml.v3"

	"github.com/myclash/myclash/internal/errs"
)

// scriptTimeout 是单次脚本执行的上限。
const scriptTimeout = 3 * time.Second

// scriptMemoryLimit 是脚本子进程的 RSS 上限。
const scriptMemoryLimit = 128 << 20

// sandboxRequest 是父进程发给子进程的请求。
type sandboxRequest struct {
	// Script 是用户脚本源码。
	Script string `json:"script"`
	// Config 是脚本看到的配置对象。
	Config any `json:"config"`
	// ProfileName 是传给 main 的第二个参数。
	ProfileName string `json:"profileName"`
}

// sandboxResponse 是子进程返回的结果。
type sandboxResponse struct {
	// Config 是脚本返回的配置。
	Config any `json:"config,omitempty"`
	// Error 是脚本失败的描述；空表示成功。
	Error string `json:"error,omitempty"`
}

// execSandbox 可由测试替换，避免依赖真实子进程。
var execSandbox = runSandboxProcess

// runScript 执行脚本并把结果转回 YAML 节点。
func runScript(
	ctx context.Context, script []byte, doc *yaml.Node, profileName, stage string,
) (*yaml.Node, error) {
	var cfg any
	if err := doc.Decode(&cfg); err != nil {
		return nil, errs.Wrap(errs.KindInvalidConfig, "脚本读取配置", err)
	}

	ctx, cancel := context.WithTimeout(ctx, scriptTimeout)
	defer cancel()
	resp, err := execSandbox(ctx, sandboxRequest{
		Script:      string(script),
		Config:      cfg,
		ProfileName: profileName,
	})
	if err != nil {
		return nil, errs.Wrap(errs.KindScript, "执行 "+stage, err)
	}
	if resp.Error != "" {
		return nil, errs.Wrap(errs.KindScript, "执行 "+stage, errors.New(resp.Error))
	}

	node := &yaml.Node{}
	if err := node.Encode(resp.Config); err != nil {
		return nil, errs.Wrap(errs.KindScript, "脚本返回值", err)
	}
	if node.Kind == yaml.DocumentNode && len(node.Content) > 0 {
		return node.Content[0], nil
	}
	if node.Kind != yaml.MappingNode {
		return nil, errs.Wrap(errs.KindScript, "脚本返回值", errors.New("main 必须返回配置对象"))
	}
	return node, nil
}

// runSandboxProcess 在子进程中执行脚本，并施加超时与 RSS 上限。
func runSandboxProcess(ctx context.Context, req sandboxRequest) (sandboxResponse, error) {
	cmd, stdout, stderr, err := newSandboxCommand(ctx)
	if err != nil {
		return sandboxResponse{}, err
	}
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return sandboxResponse{}, fmt.Errorf("创建 stdin: %w", err)
	}
	if err := cmd.Start(); err != nil {
		return sandboxResponse{}, fmt.Errorf("启动脚本沙箱: %w", err)
	}

	done := make(chan struct{})
	var memExceeded atomic.Bool
	go watchRSS(cmd.Process.Pid, scriptMemoryLimit, done, &memExceeded)

	if err := writeSandboxRequest(stdin, req); err != nil {
		_ = cmd.Process.Kill()
		<-done
		_ = cmd.Wait()
		return sandboxResponse{}, fmt.Errorf("写入脚本请求: %w", err)
	}

	waitErr := cmd.Wait()
	close(done)
	if err := sandboxExitError(ctx, waitErr, stderr.String(), memExceeded.Load()); err != nil {
		return sandboxResponse{}, err
	}
	return decodeSandboxResponse(stdout.Bytes())
}

// newSandboxCommand 构造隐藏子命令并接好输出缓冲。
func newSandboxCommand(ctx context.Context) (*exec.Cmd, *bytes.Buffer, *bytes.Buffer, error) {
	exe, err := os.Executable()
	if err != nil {
		return nil, nil, nil, fmt.Errorf("定位可执行文件: %w", err)
	}
	// exe 来自 os.Executable，不接受外部输入。
	cmd := exec.CommandContext(ctx, exe, "--script-sandbox") //nolint:gosec // 同上
	stdout, stderr := &bytes.Buffer{}, &bytes.Buffer{}
	cmd.Stdout, cmd.Stderr = stdout, stderr
	return cmd, stdout, stderr, nil
}

// writeSandboxRequest 把请求 JSON 写入子进程 stdin 并关闭。
func writeSandboxRequest(stdin io.WriteCloser, req sandboxRequest) error {
	defer func() { _ = stdin.Close() }()
	return json.NewEncoder(stdin).Encode(req)
}

// sandboxExitError 把超时、内存超限与退出码翻译成可读错误。
func sandboxExitError(ctx context.Context, waitErr error, stderr string, memExceeded bool) error {
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return fmt.Errorf("脚本执行超过 %s", scriptTimeout)
	}
	if memExceeded {
		return fmt.Errorf("脚本内存超过 %dMiB", scriptMemoryLimit>>20)
	}
	if waitErr == nil {
		return nil
	}
	msg := strings.TrimSpace(stderr)
	if msg == "" {
		msg = waitErr.Error()
	}
	return fmt.Errorf("脚本沙箱退出: %s", msg)
}

// decodeSandboxResponse 解析子进程写回的 JSON。
func decodeSandboxResponse(data []byte) (sandboxResponse, error) {
	var resp sandboxResponse
	if err := json.Unmarshal(data, &resp); err != nil {
		return sandboxResponse{}, fmt.Errorf("解析脚本结果: %w", err)
	}
	return resp, nil
}
