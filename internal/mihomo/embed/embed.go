// Package embed 把内核以库的方式跑在应用进程内。
//
// 它只做三件事：解析配置、应用配置、在 unix socket 上启动 REST 接口。
// 进程内没有单独的内核进程，因此 TUN 等需要 root 的能力不在这里实现。
package embed

import (
	"context"
	"net"
	"os"
	"sync"
	"time"

	"github.com/metacubex/mihomo/constant"
	"github.com/metacubex/mihomo/hub/executor"
	"github.com/metacubex/mihomo/hub/route"
	"github.com/metacubex/mihomo/tunnel"

	"github.com/myclash/myclash/internal/enhance"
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
	if len(e.opts.SocketPath) > maxSocketPathLen {
		return errs.Wrap(errs.KindUnsupported, "启动内核接口",
			errPathTooLong(e.opts.SocketPath))
	}

	e.mu.Lock()
	defer e.mu.Unlock()

	err := enhance.WithValidateLock(func() error {
		if e.opts.HomeDir != "" {
			constant.SetHomeDir(e.opts.HomeDir)
		}
		parsed, err := executor.ParseWithBytes(cfg)
		if err != nil {
			return errs.Wrap(errs.KindInvalidConfig, "解析内核配置", err)
		}
		executor.ApplyConfig(parsed, true)
		return nil
	})
	if err != nil {
		return err
	}

	if !e.started {
		// 上一次运行被强杀时 socket 文件会留下，直接 bind 会失败并导致
		// 界面永远读不到节点，所以先清掉残留。
		if e.opts.SocketPath != "" {
			_ = os.Remove(e.opts.SocketPath)
		}
		route.SetEmbedMode(true) // 进程内不允许 /restart 重启自身
		route.ReCreateServer(&route.Config{UnixAddr: e.opts.SocketPath, Secret: e.opts.Secret})
		e.started = true

		// 接口在后台 goroutine 里绑定，等它真的能连上再返回，否则调用方
		// 立刻读 /proxies 会拿到「连接被拒」，表现为启动失败。
		if err := waitSocket(e.opts.SocketPath, 5*time.Second); err != nil {
			e.started = false
			return errs.Wrap(errs.KindCoreNotReady, "等待内核接口就绪", err)
		}
	}
	return nil
}

// errPathTooLong 说明 socket 路径超限，并提示改用 SocketPath。
func errPathTooLong(path string) error {
	return errString("unix socket 路径超过 " + itoa(maxSocketPathLen) + " 字节：" + path)
}

// errString 是最小的 error 实现。
type errString string

// Error 实现 error 接口。
func (e errString) Error() string { return string(e) }

// itoa 把非负整数转成十进制字符串，避免为一行引入 strconv 依赖到本文件。
func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var buf [8]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	return string(buf[i:])
}

// waitSocket 轮询直到 socket 能建立连接或超时。
func waitSocket(path string, timeout time.Duration) error {
	if path == "" {
		return nil
	}
	deadline := time.Now().Add(timeout)
	var lastErr error
	for {
		conn, err := net.DialTimeout("unix", path, 200*time.Millisecond)
		if err == nil {
			_ = conn.Close()
			return nil
		}
		lastErr = err
		if time.Now().After(deadline) {
			return lastErr
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// SetMode 切换代理模式。
//
// 进程内模式下 mihomo 关闭了 REST 的 PATCH /configs（见其 configRouter 的
// embedMode 分支），因此必须直接调 tunnel 包，而不是发 HTTP 请求。
func (e *Engine) SetMode(mode string) error {
	m, ok := tunnel.ModeMapping[mode]
	if !ok {
		return errs.Wrap(errs.KindInvalidConfig, "切换代理模式",
			errString("未知模式 "+mode))
	}
	tunnel.SetMode(m)
	return nil
}

// Mode 返回内核当前的代理模式。
func (e *Engine) Mode() string { return tunnel.Mode().String() }

// Stop 关闭内核并释放端口与接口。
func (e *Engine) Stop(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return errs.Wrap(errs.KindTimeout, "停止内核", err)
	}

	e.mu.Lock()
	defer e.mu.Unlock()

	_ = enhance.WithValidateLock(func() error {
		executor.Shutdown()
		return nil
	})
	e.started = false
	return nil
}

// Started 报告接口是否已启动。
func (e *Engine) Started() bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.started
}
