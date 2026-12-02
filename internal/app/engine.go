package app

import (
	"context"
	"errors"
	"log/slog"
	"path/filepath"
	"time"

	"github.com/myclash/myclash/internal/config/profiles"
	"github.com/myclash/myclash/internal/core/logger"
	"github.com/myclash/myclash/internal/net/ports"

	"github.com/myclash/myclash/internal/errs"
	"github.com/myclash/myclash/internal/mihomo/client"
)

// DefaultMixedPort 是内核混合端口的默认值，与设置页展示的一致。
const DefaultMixedPort = 7897

// kernelStartTimeout 是等待内核就绪的上限。首次启动可能要下载地理数据，
// 因此留出比常规重载更宽的时间。
const kernelStartTimeout = 90 * time.Second

// kernelEngine 是内核能力的最小接口，生产实现是 embed.Engine。
type kernelEngine interface {
	// Start 应用配置并启动内核。
	Start(ctx context.Context, cfg []byte) error
	// Stop 关闭内核并释放端口。
	Stop(ctx context.Context) error
	// SetMode 切换代理模式。
	SetMode(mode string) error
	// Mode 返回内核当前的代理模式。
	Mode() string
}

// kernelClient 是内核 REST 能力的最小接口，生产实现是 client.Client。
type kernelClient interface {
	// Proxies 返回全部代理与策略组。
	Proxies(ctx context.Context) (map[string]client.Proxy, error)
	// Select 在策略组中选择节点。
	Select(ctx context.Context, group, node string) error
	// Delay 测试节点对 testURL 的延迟（毫秒）。
	Delay(ctx context.Context, name, testURL string, timeoutMS int) (int, error)
	// Configs 读取内核运行配置（TUN 是否真的开启）。
	Configs(ctx context.Context) (client.Configs, error)
}

// SetKernel 注入进程内内核与它的客户端，并设置写进运行配置的混合端口。
//
// 若当前实际模式是服务模式，这里只登记进程内内核，不抢占激活槽位。

// SetKernel 注入进程内内核与它的客户端，并设置写进运行配置的混合端口。
//
// 若当前实际模式是服务模式，这里只登记进程内内核，不抢占激活槽位。
func (a *App) SetKernel(eng kernelEngine, cli kernelClient, mixedPort int) {
	a.mu.Lock()
	a.embeddedEngine = eng
	a.embeddedClient = cli
	a.mixedPort = mixedPort
	if a.modeActual != ModeService {
		a.kernel = eng
		a.kernelClient = cli
	}
	a.mu.Unlock()
}

// SetServiceKernel 注入服务模式内核与它的 REST 客户端。
//
// 实际是否使用它由运行模式决定；切换时由 activateRuntimeMode 交换激活槽位。

// SetServiceKernel 注入服务模式内核与它的 REST 客户端。
//
// 实际是否使用它由运行模式决定；切换时由 activateRuntimeMode 交换激活槽位。
func (a *App) SetServiceKernel(eng kernelEngine, cli kernelClient) {
	a.mu.Lock()
	a.serviceEngine = eng
	a.serviceREST = cli
	if a.modeActual == ModeService {
		a.kernel = eng
		a.kernelClient = cli
	}
	a.mu.Unlock()
}

// StartKernel 用配置正文启动内核，并把策略组写进快照。
//
// 它立即返回；进度与失败通过 Snapshot.Run 暴露。

// StartKernel 用配置正文启动内核，并把策略组写进快照。
//
// 它立即返回；进度与失败通过 Snapshot.Run 暴露。
func (a *App) StartKernel(cfg []byte) {
	a.startKernel(cfg, profiles.Item{})
}

// startKernelForItem 用某份配置的覆写启动内核。

// startKernelForItem 用某份配置的覆写启动内核。
func (a *App) startKernelForItem(item profiles.Item, cfg []byte) {
	a.startKernel(cfg, item)
}

// startKernel 选择端口并异步执行管道与内核启动。

// startKernel 选择端口并异步执行管道与内核启动。
func (a *App) startKernel(cfg []byte, item profiles.Item) {
	eng, cli := a.kernelDeps()
	if eng == nil || cli == nil {
		a.failRun(errs.KindUnsupported, "内核未初始化")
		return
	}

	port, fallback, err := a.effectivePort()
	if err != nil {
		a.failRun(errs.KindOf(err), err.Error())
		return
	}

	a.mu.Lock()
	a.lastKernelCfg = append([]byte(nil), cfg...)
	a.lastKernelItem = item
	a.mu.Unlock()

	a.beginKernelStart(port, fallback)
	go a.runKernel(eng, cli, cfg, port, item)
}

// kernelDeps 取回注入的内核与客户端。

// kernelDeps 取回注入的内核与客户端。
func (a *App) kernelDeps() (kernelEngine, kernelClient) {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.kernel, a.kernelClient
}

// beginKernelStart 发布「正在启动」，并记下本次使用的端口。

// beginKernelStart 发布「正在启动」，并记下本次使用的端口。
func (a *App) beginKernelStart(port int, fallback bool) {
	preferred := a.preferredPort()
	a.publish(func(s *Snapshot) {
		s.Run.Phase = PhaseStarting
		s.Run.Failure = ""
		s.Run.FailureDetail = ""
		s.Run.MixedPort = port
		s.Run.PortFallback = fallback
		s.Run.PreferredPort = preferred
	})
}

// runKernel 启动内核并读出策略组；失败时记录原因。

// runKernel 启动内核并读出策略组；失败时记录原因。
func (a *App) runKernel(
	eng kernelEngine, cli kernelClient, body []byte, port int, item profiles.Item,
) {
	a.kernelMu.Lock()
	defer a.kernelMu.Unlock()

	// 内核就绪有上限：起不来要能转成明确的失败，而不是一直转圈（FR-026）。
	ctx, cancel := context.WithTimeout(context.Background(), kernelStartTimeout)
	defer cancel()

	out, err := a.prepareRuntimeConfig(ctx, body, port, item)
	if err != nil {
		a.failRun(errs.KindOf(err), err.Error())
		return
	}
	if err := a.writeRuntimeConfig(out.YAML); err != nil {
		a.failRun(errs.KindOf(err), err.Error())
		return
	}
	if err := eng.Start(ctx, out.YAML); err != nil {
		a.failRun(errs.KindOf(err), err.Error())
		return
	}
	a.publishRuntime(item.UID, out)

	proxies, err := cli.Proxies(ctx)
	if err != nil {
		a.failRun(errs.KindOf(err), err.Error())
		return
	}

	a.replaySelections(cli)
	if refreshed, ok := a.refreshAfterReplay(cli); ok {
		proxies = refreshed
	}
	a.publishReady(ctx, cli, proxies)
	a.startTraffic(cli)
	a.syncMode(eng)
	a.onKernelReady(cli)
	slog.Info("内核启动就绪", "uid", item.UID, "port", port)
}

// publishReady 把就绪状态与策略组写入快照。

// publishReady 把就绪状态与策略组写入快照。
func (a *App) publishReady(ctx context.Context, cli kernelClient, proxies map[string]client.Proxy) {
	groups, nodes := groupViews(proxies)
	routeNodes := proxyRouteNodes(ctx, cli, proxies, groups)
	applyChainRouteRegions(routeNodes, a.chainsPipelineInput())
	a.publish(func(s *Snapshot) {
		s.Run.Phase = PhaseReady
		s.Run.Failure = ""
		s.Run.FailureDetail = ""
		s.Run.Nodes = nodes
		s.Proxies.RouteNodes = routeNodes
		a.applyGroups(s, groups)
	})
}

// applyGroups 更新策略组，并按当前视图偏好重建代理页快照。
//
// 只在 publish 的闭包里调用（主线程），因此不需要额外加锁。

// applyGroups 更新策略组，并按当前视图偏好重建代理页快照。
//
// 只在 publish 的闭包里调用（主线程），因此不需要额外加锁。
func (a *App) applyGroups(s *Snapshot, groups []GroupView) {
	a.allGroups = groups
	a.rebuildProxies(s)
}

// failRun 记录一次启动失败，并在服务模式下进入降级判定。

// failRun 记录一次启动失败，并在服务模式下进入降级判定。
func (a *App) failRun(kind errs.Kind, detail string) {
	slog.Error("内核启动失败", "kind", string(kind), "err", logger.Sanitize(detail))
	a.publish(func(s *Snapshot) {
		s.Run.Phase = PhaseFailed
		s.Run.Failure = string(kind)
		s.Run.FailureDetail = detail
	})
	a.AddFailure(PendingFailure{
		ID: "core:start", Kind: "core", Message: "内核启动失败",
		Detail: detail, Action: "restartCore",
	})
	if a.ModeActual() == ModeService && !a.ModeDegraded() {
		a.degradeToEmbedded(degradeReasonOf(errs.Wrap(kind, "启动内核", errors.New("内核启动失败"))))
	}
}

// SelectProxy 在策略组中选择节点：写回内核、刷新快照，并记住这次选择。
//
// 自动测速、负载均衡、链式等组不允许手动选择：直接返回并给出原因，
// 不向内核发起请求，避免把内核拒绝冒泡成失败提示。

// SelectProxy 在策略组中选择节点：写回内核、刷新快照，并记住这次选择。
//
// 自动测速、负载均衡、链式等组不允许手动选择：直接返回并给出原因，
// 不向内核发起请求，避免把内核拒绝冒泡成失败提示。
func (a *App) SelectProxy(group, node string) {
	if g, ok := findGroup(a.Snapshot().Proxies.Groups, group); ok && !g.Selectable {
		a.notify("info", "该策略组由内核自动选择", group+" 不支持手动选择节点。", "")
		return
	}

	a.mu.RLock()
	cli := a.kernelClient
	a.mu.RUnlock()

	if cli == nil {
		return
	}

	go func() {
		ctx := context.Background()
		if err := cli.Select(ctx, group, node); err != nil {
			kind := errs.KindOf(err)
			a.publish(func(s *Snapshot) {
				s.Run.Failure = string(kind)
			})
			return
		}
		proxies, err := cli.Proxies(ctx)
		if err != nil {
			return
		}
		groups, nodes := groupViews(proxies)
		routeNodes := proxyRouteNodes(ctx, cli, proxies, groups)
		applyChainRouteRegions(routeNodes, a.chainsPipelineInput())
		a.publish(func(s *Snapshot) {
			s.Run.Nodes = nodes
			s.Proxies.RouteNodes = routeNodes
			a.applyGroups(s, groups)
		})
		a.rememberSelection(group, node)
		a.maybeAutoCloseConnections("proxy:" + group)
	}()
}

// rememberSelection 把选择写进 profiles.yaml，重启后据此回放。

// rememberSelection 把选择写进 profiles.yaml，重启后据此回放。
func (a *App) rememberSelection(group, node string) {
	dir := a.DataDir()
	if dir == "" {
		return
	}
	path := filepath.Join(dir, "profiles.yaml")

	a.writeMu.Lock()
	defer a.writeMu.Unlock()

	idx, err := profiles.LoadIndex(path)
	if err != nil {
		return
	}
	item, at := idx.Find(idx.Current)
	if at < 0 {
		return
	}
	if item.Selected == nil {
		item.Selected = map[string]string{}
	}
	item.Selected[group] = node
	idx.Items[at] = item
	_ = profiles.SaveIndex(path, idx)
}

// replaySelections 把上次记住的选择重新应用到内核。

// replaySelections 把上次记住的选择重新应用到内核。
func (a *App) replaySelections(cli kernelClient) {
	dir := a.DataDir()
	if dir == "" {
		return
	}
	a.writeMu.Lock()
	idx, err := profiles.LoadIndex(filepath.Join(dir, "profiles.yaml"))
	a.writeMu.Unlock()
	if err != nil {
		return
	}
	item, at := idx.Find(idx.Current)
	if at < 0 {
		return
	}
	replaySelectedMap(cli, item.Selected)
}

// replaySelectedMap 把给定的策略组选择映射回放到内核。

// replaySelectedMap 把给定的策略组选择映射回放到内核。
func replaySelectedMap(cli kernelClient, selected map[string]string) {
	if len(selected) == 0 {
		return
	}
	ctx := context.Background()
	for group, node := range selected {
		_ = cli.Select(ctx, group, node)
	}
}

// SetMode 切换代理模式并刷新快照。
//
// 进程内内核关闭了 REST 的 PATCH /configs，所以这里走内核自身的接口，
// 而不是发 HTTP 请求。

// SetMode 异步切换代理模式并刷新快照，不阻塞 UI 主线程。
//
// 进程内内核关闭了 REST 的 PATCH /configs，所以这里走内核自身的接口；
// 失败时仅记录错误并通知界面回弹，不误把运行中的内核标记为 PhaseFailed。
func (a *App) SetMode(mode string) {
	eng, _ := a.kernelDeps()
	if eng == nil {
		return
	}
	seq := a.modeSeq.Add(1)
	go func() {
		if err := eng.SetMode(mode); err != nil {
			if a.modeSeq.Load() != seq {
				return
			}
			detail := logger.Sanitize(err.Error())
			slog.Warn("切换分流模式失败", "mode", mode, "err", detail)
			a.publish(func(s *Snapshot) {
				s.Run.ModeError = detail
				s.Run.ModeRejectSeq++
			})
			a.notify("error", "切换分流模式失败", detail, "")
			return
		}
		if a.modeSeq.Load() != seq {
			return
		}
		actual := eng.Mode()
		a.publish(func(s *Snapshot) {
			s.Run.Mode = actual
			s.Run.ModeError = ""
			s.Run.Failure = ""
			s.Run.FailureDetail = ""
		})
		a.maybeAutoCloseConnections("mode:" + actual)
	}()
}

// syncMode 把内核当前模式同步进快照，供启动时使用。

// syncMode 把内核当前模式同步进快照，供启动时使用。
func (a *App) syncMode(eng kernelEngine) {
	if eng == nil {
		return
	}
	mode := eng.Mode()
	a.publish(func(s *Snapshot) { s.Run.Mode = mode })
}

// preferredPort 返回配置里的首选端口（未配置时为默认值）。

// preferredPort 返回配置里的首选端口（未配置时为默认值）。
func (a *App) preferredPort() int {
	a.mu.RLock()
	defer a.mu.RUnlock()
	if a.mixedPort == 0 {
		return DefaultMixedPort
	}
	return a.mixedPort
}

// effectivePort 选择本次要用的混合端口。
//
// 首选端口被占用时向后回退，并同步系统代理要指向的端口——否则用户开了
// 系统代理也只会连到一个没在监听的端口。

// effectivePort 选择本次要用的混合端口。
//
// 首选端口被占用时向后回退，并同步系统代理要指向的端口——否则用户开了
// 系统代理也只会连到一个没在监听的端口。
func (a *App) effectivePort() (port int, fallback bool, err error) {
	a.mu.RLock()
	configured, pick := a.mixedPort, a.pickPort
	a.mu.RUnlock()

	if configured == 0 {
		configured = DefaultMixedPort
	}
	if pick == nil {
		pick = func(preferred int) (int, error) { return ports.Pick(DefaultProxyHost, preferred, 20) }
	}

	got, pickErr := pick(configured)
	if pickErr != nil {
		return 0, false, pickErr
	}
	reapplySysproxy := false
	if got != configured {
		a.mu.Lock()
		reapplySysproxy = a.snap.Sysproxy.Enabled && a.proxyPort != got
		a.proxyPort = got
		a.mu.Unlock()
	}
	if reapplySysproxy {
		a.ApplySysproxy(true)
	}
	return got, got != configured, nil
}

// refreshAfterReplay 在回放选择后重新读取一次代理表。

// refreshAfterReplay 在回放选择后重新读取一次代理表。
func (a *App) refreshAfterReplay(cli kernelClient) (map[string]client.Proxy, bool) {
	got, err := cli.Proxies(context.Background())
	if err != nil {
		return nil, false
	}
	return got, true
}

// groupTypes 是会被展示为策略组的类型名（小写比较）。
var groupTypes = map[string]bool{
	"selector":    true,
	"urltest":     true,
	"fallback":    true,
	"loadbalance": true,
	"relay":       true,
}

// groupViews 把内核返回的代理表转换成界面要画的策略组与节点。
//
// 内置出口（DIRECT、REJECT 等）不作为组展示；成员名在同一组内保持内核顺序。
