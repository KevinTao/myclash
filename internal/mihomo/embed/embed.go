// Package embed 把内核以库的方式跑在应用进程内。
//
// 它只做三件事：解析配置、应用配置、在 unix socket 上启动 REST 接口。
// 进程内没有单独的内核进程，因此 TUN 等需要 root 的能力不在这里实现。
package embed

import (
	"context"
	"os"
	"sync"

	"github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/hub/executor"
	"github.com/metacubex/mihomo/hub/route"

	"github.com/myclash/myclash/internal/errs"
)

// Options 是启动参数。
type Options struct {
	// SocketPath 是 REST 接口监听的 unix socket 路径。
	SocketPath string
	// Secret 是 REST 接口的访问令牌。
	Secret string
	// HomeDir 是内核的工作目录，地理数据与缓存都放在这里；空表示不改。
	HomeDir string
}

// Engine 是进程内内核。
type Engine struct {
	opts Options

	mu      sync.Mutex
	started bool
}

// New 创建引擎。
func New(opts Options) *Engine { return &Engine{opts: opts} }

// Start 解析并应用配置，然后在 socket 上启动 REST 接口。
//
// 重复调用会应用新配置；接口只启动一次。
func (e *Engine) Start(ctx context.Context, cfg []byte) error {
	if err := ctx.Err(); err != nil {
		return errs.Wrap(errs.KindTimeout, "启动内核", err)
	}

	if e.opts.HomeDir != "" {
		constant.SetHomeDir(e.opts.HomeDir)
	}

	parsed, err := executor.ParseWithBytes(cfg)
	if err != nil {
		return errs.Wrap(errs.KindInvalidConfig, "解析内核配置", err)
	}

	e.mu.Lock()
	defer e.mu.Unlock()

	executor.ApplyConfig(parsed, true)

	if !e.started {
		// 上一次运行被强杀时 socket 文件会留下，直接 bind 会失败并导致
		// 界面永远读不到节点，所以先清掉残留。
		if e.opts.SocketPath != "" {
			_ = os.Remove(e.opts.SocketPath)
		}
		route.SetEmbedMode(true) // 进程内不允许 /restart 重启自身
		route.ReCreateServer(&route.Config{UnixAddr: e.opts.SocketPath, Secret: e.opts.Secret})
		e.started = true
	}
	return nil
}

// Stop 关闭内核并释放端口与接口。
func (e *Engine) Stop(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return errs.Wrap(errs.KindTimeout, "停止内核", err)
	}

	e.mu.Lock()
	defer e.mu.Unlock()

	executor.Shutdown()
	e.started = false
	return nil
}

// Started 报告接口是否已启动。
func (e *Engine) Started() bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.started
}
