// Package sidecar 实现服务模式的内核引擎。
//
// 内核由提权服务以管理员身份启动，本包只负责：把运行配置落盘、请求服务
// 启动/停止/重载内核、读取内核实际状态。它实现 app.kernelEngine 的四方法，
// 因此切换运行模式只需要换引擎，不需要改配置与观测链路。
package sidecar

import (
	"context"
	"errors"
	"sync"
	"time"

	"gopkg.in/yaml.v3"

	"github.com/myclash/myclash/internal/config/store"
	"github.com/myclash/myclash/internal/errs"
	mihomoclient "github.com/myclash/myclash/internal/mihomo/client"
	privilegeclient "github.com/myclash/myclash/internal/privilege/client"
	"github.com/myclash/myclash/internal/privilege/proto"
)

// 默认超时。
const (
	// reloadTimeout 是热加载配置的上限。
	reloadTimeout = 15 * time.Second
	// defaultMode 是读不到内核状态时的回退模式。
	defaultMode = "rule"
)

// ServiceClient 是引擎需要的提权服务调用面。
type ServiceClient interface {
	// StartCore 启动服务模式内核。
	StartCore(ctx context.Context, req proto.StartCoreRequest) (proto.StartCoreResponse, error)
	// StopCore 停止内核。
	StopCore(ctx context.Context) (proto.StopCoreResponse, error)
	// ReplaceCore 让内核重新加载配置。
	ReplaceCore(ctx context.Context, configPath string) (proto.ReplaceCoreResponse, error)
}

// RESTClient 是引擎需要的内核 REST 能力。
type RESTClient interface {
	// Configs 读取内核当前运行配置。
	Configs(ctx context.Context) (mihomoclient.Configs, error)
}

// Options 是服务模式引擎的构造参数。
type Options struct {
	// AppPath 是应用二进制路径（必须与安装记录一致）。
	AppPath string
	// ConfigPath 是运行配置路径（必须位于数据目录内）。
	ConfigPath string
	// SocketPath 是内核 REST 的 unix socket 路径。
	SocketPath string
	// LogPath 是内核日志路径。
	LogPath string
	// Secret 是内核 REST 访问令牌。
	Secret string
	// ExpectedVersion 是期望的服务版本；空表示不校验。
	ExpectedVersion string
	// Service 替换提权服务客户端，测试注入。
	Service ServiceClient
	// REST 返回内核 REST 客户端，测试注入。
	REST func() RESTClient
}

// Engine 是服务模式的内核引擎。
type Engine struct {
	opts Options
	svc  ServiceClient
	rest func() RESTClient

	mu   sync.RWMutex
	mode string
}

// New 创建服务模式引擎。
func New(opts Options) *Engine {
	svc := opts.Service
	if svc == nil {
		svc = privilegeclient.NewWithOptions(privilegeclient.Options{
			ExpectVersion: opts.ExpectedVersion,
		})
	}
	rest := opts.REST
	if rest == nil {
		socket, secret := opts.SocketPath, opts.Secret
		rest = func() RESTClient { return mihomoclient.NewUnix(socket, secret) }
	}
	return &Engine{opts: opts, svc: svc, rest: rest, mode: defaultMode}
}

// Start 落盘配置并让服务拉起内核，然后读取内核实际模式。
func (e *Engine) Start(ctx context.Context, cfg []byte) error {
	if len(cfg) == 0 {
		return errs.Wrap(errs.KindInvalidConfig, "启动内核", errors.New("配置为空"))
	}
	if err := store.WriteFileAtomic(e.opts.ConfigPath, cfg, 0o600); err != nil {
		return errs.Wrap(errs.KindInvalidConfig, "写入运行配置", err)
	}
	req := proto.StartCoreRequest{
		AppPath:    e.opts.AppPath,
		ConfigPath: e.opts.ConfigPath,
		SocketPath: e.opts.SocketPath,
		LogPath:    e.opts.LogPath,
		Secret:     e.opts.Secret,
		Mode:       "service",
	}
	if _, err := e.svc.StartCore(ctx, req); err != nil {
		return err
	}
	mode, err := e.readMode(ctx)
	if err != nil {
		return err
	}
	e.mu.Lock()
	e.mode = mode
	e.mu.Unlock()
	return nil
}

// Stop 请求服务停止内核。
func (e *Engine) Stop(ctx context.Context) error {
	_, err := e.svc.StopCore(ctx)
	return err
}

// SetMode 切换代理模式。
//
// 内核在独立进程里，不能直接调 mihomo 的 Go API，也不能用 REST PATCH
// （embed 模式禁用）。做法是把 mode 写进运行配置再让内核重载，语义与
// 「切换模式」一致，且不需要新增协议操作。
func (e *Engine) SetMode(mode string) error {
	switch mode {
	case "rule", "global", "direct":
	default:
		return errs.Wrap(errs.KindInvalidConfig, "切换代理模式",
			errors.New("未知模式 "+mode))
	}
	if err := patchConfigMode(e.opts.ConfigPath, mode); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), reloadTimeout)
	defer cancel()
	if _, err := e.svc.ReplaceCore(ctx, e.opts.ConfigPath); err != nil {
		return err
	}
	e.mu.Lock()
	e.mode = mode
	e.mu.Unlock()
	return nil
}

// Mode 返回最近一次确认的代理模式。
func (e *Engine) Mode() string {
	e.mu.RLock()
	defer e.mu.RUnlock()
	return e.mode
}

// readMode 从内核 REST 读取实际模式；失败按内核未就绪处理。
func (e *Engine) readMode(ctx context.Context) (string, error) {
	cfg, err := e.rest().Configs(ctx)
	if err != nil {
		return "", errs.Wrap(errs.KindCoreNotReady, "读取内核状态", err)
	}
	if cfg.Mode == "" {
		return defaultMode, nil
	}
	return cfg.Mode, nil
}

// patchConfigMode 把顶层 mode 写进运行配置，保留其它键。
func patchConfigMode(path, mode string) error {
	var doc yaml.Node
	if err := store.ReadYAML(path, &doc); err != nil {
		return errs.Wrap(errs.KindInvalidConfig, "读取运行配置", err)
	}
	root := &doc
	if doc.Kind == yaml.DocumentNode && len(doc.Content) > 0 {
		root = doc.Content[0]
	}
	if root.Kind != yaml.MappingNode {
		return errs.Wrap(errs.KindInvalidConfig, "写入运行配置",
			errors.New("运行配置顶层不是映射"))
	}
	modeNode := &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: mode}
	setMappingKey(root, "mode", modeNode)
	out, err := yaml.Marshal(&doc)
	if err != nil {
		return errs.Wrap(errs.KindInvalidConfig, "序列化运行配置", err)
	}
	if err := store.WriteFileAtomic(path, out, 0o600); err != nil {
		return errs.Wrap(errs.KindInvalidConfig, "写入运行配置", err)
	}
	return nil
}

// setMappingKey 覆盖或追加映射中的一个键。
func setMappingKey(m *yaml.Node, key string, value *yaml.Node) {
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value == key {
			m.Content[i+1] = value
			return
		}
	}
	m.Content = append(m.Content,
		&yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: key}, value)
}
