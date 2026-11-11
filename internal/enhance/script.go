package enhance

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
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
func runScript(ctx context.Context, script []byte, doc *yaml.Node, profileName, stage string) (*yaml.Node, error) {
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
	exe, err := os.Executable()
	if err != nil {
		return sandboxResponse{}, fmt.Errorf("定位可执行文件: %w", err)
	}

	cmd := exec.CommandContext(ctx, exe, "--script-sandbox")
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr

	stdin, err := cmd.StdinPipe()
	if err != nil {
		return sandboxResponse{}, fmt.Errorf("创建 stdin: %w", err)
	}
	if err := cmd.Start(); err != nil {
		return sandboxResponse{}, fmt.Errorf("启动脚本沙箱: %w", err)
	}

	pid := cmd.Process.Pid
	done := make(chan struct{})
	go watchRSS(pid, scriptMemoryLimit, done)

	writeErr := json.NewEncoder(stdin).Encode(req)
	_ = stdin.Close()
	if writeErr != nil {
		_ = cmd.Process.Kill()
		<-done
		_ = cmd.Wait()
		return sandboxResponse{}, fmt.Errorf("写入脚本请求: %w", writeErr)
	}

	waitErr := cmd.Wait()
	close(done)

	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return sandboxResponse{}, fmt.Errorf("脚本执行超过 %s", scriptTimeout)
	}
	if waitErr != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = waitErr.Error()
		}
		return sandboxResponse{}, fmt.Errorf("脚本沙箱退出: %s", msg)
	}

	var resp sandboxResponse
	if err := json.Unmarshal(stdout.Bytes(), &resp); err != nil {
		return sandboxResponse{}, fmt.Errorf("解析脚本结果: %w", err)
	}
	return resp, nil
}

// watchRSS 轮询子进程 RSS，超过 limit 时终止它。
//
// 使用 ps 读取，避免为三个平台各写一份 proc/psapi 代码；ps 不可用时静默
// 退化为仅超时限制。
func watchRSS(pid int, limit int64, done <-chan struct{}) {
	ticker := time.NewTicker(50 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-done:
			return
		case <-ticker.C:
			out, err := exec.Command("ps", "-o", "rss=", "-p", strconv.Itoa(pid)).Output()
			if err != nil {
				continue
			}
			kb, err := strconv.ParseInt(strings.TrimSpace(string(out)), 10, 64)
			if err != nil || kb <= 0 {
				continue
			}
			if kb*1024 > limit {
				if p, err := os.FindProcess(pid); err == nil {
					_ = p.Kill()
				}
				return
			}
		}
	}
}
