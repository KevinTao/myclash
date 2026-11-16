package app

import (
	"context"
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
}

// SetKernel 注入内核与它的客户端，并设置写进运行配置的混合端口。
func (a *App) SetKernel(eng kernelEngine, cli kernelClient, mixedPort int) {
	a.mu.Lock()
	a.kernel = eng
	a.kernelClient = cli
	a.mixedPort = mixedPort
	a.mu.Unlock()
}

// StartKernel 用配置正文启动内核，并把策略组写进快照。
//
// 它立即返回；进度与失败通过 Snapshot.Run 暴露。
func (a *App) StartKernel(cfg []byte) {
	a.startKernel(cfg, profiles.Item{})
}

// startKernelForItem 用某份配置的覆写启动内核。
func (a *App) startKernelForItem(item profiles.Item, cfg []byte) {
	a.startKernel(cfg, item)
}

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
func (a *App) kernelDeps() (kernelEngine, kernelClient) {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.kernel, a.kernelClient
}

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
	a.publishReady(proxies)
	a.startTraffic(cli)
	a.syncMode(eng)
	a.onKernelReady(cli)
	slog.Info("内核启动就绪", "uid", item.UID, "port", port)
}

// publishReady 把就绪状态与策略组写入快照。
func (a *App) publishReady(proxies map[string]client.Proxy) {
	groups, nodes := groupViews(proxies)
	a.publish(func(s *Snapshot) {
		s.Run.Phase = PhaseReady
		s.Run.Failure = ""
		s.Run.FailureDetail = ""
		s.Run.Nodes = nodes
		a.applyGroups(s, groups)
	})
}

// applyGroups 更新策略组，并按当前视图偏好重建代理页快照。
//
// 只在 publish 的闭包里调用（主线程），因此不需要额外加锁。
func (a *App) applyGroups(s *Snapshot, groups []GroupView) {
	a.allGroups = groups
	a.rebuildProxies(s)
}

// failRun 记录一次启动失败。
func (a *App) failRun(kind errs.Kind, detail string) {
	slog.Error("内核启动失败", "kind", string(kind), "err", logger.Sanitize(detail))
	a.publish(func(s *Snapshot) {
		s.Run.Phase = PhaseFailed
		s.Run.Failure = string(kind)
		s.Run.FailureDetail = detail
	})
}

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
		a.publish(func(s *Snapshot) {
			s.Run.Nodes = nodes
			a.applyGroups(s, groups)
		})
		a.rememberSelection(group, node)
		a.maybeAutoCloseConnections("proxy:" + group)
	}()
}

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
func (a *App) SetMode(mode string) {
	eng, _ := a.kernelDeps()
	if eng == nil {
		return
	}
	if err := eng.SetMode(mode); err != nil {
		a.failRun(errs.KindOf(err), err.Error())
		return
	}
	actual := eng.Mode()
	a.publish(func(s *Snapshot) {
		s.Run.Mode = actual
		s.Run.Failure = ""
		s.Run.FailureDetail = ""
	})
	a.maybeAutoCloseConnections("mode:" + actual)
}

// syncMode 把内核当前模式同步进快照，供启动时使用。
func (a *App) syncMode(eng kernelEngine) {
	if eng == nil {
		return
	}
	mode := eng.Mode()
	a.publish(func(s *Snapshot) { s.Run.Mode = mode })
}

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
func groupViews(proxies map[string]client.Proxy) ([]GroupView, int) {
	names := make([]string, 0, len(proxies))
	for name := range proxies {
		names = append(names, name)
	}
	sortStrings(names)

	var groups []GroupView
	nodes := 0
	for _, name := range names {
		p := proxies[name]
		if !groupTypes[toLower(p.Type)] {
			continue
		}
		members := make([]NodeView, 0, len(p.All))
		for _, member := range p.All {
			if builtinOutbound(member) {
				continue
			}
			delay := 0
			available := true
			groupType := ""
			protocol := ""
			if mp, ok := proxies[member]; ok {
				delay = mp.LastDelay()
				available = mp.Alive || delay > 0
				if groupTypes[toLower(mp.Type)] {
					groupType = mp.Type
				} else {
					protocol = protocolShort(mp.Type)
				}
			}
			members = append(members, NodeView{
				Name: member, Delay: delay, Available: available, GroupType: groupType,
				Protocol: protocol, Region: parseRegion(member),
			})
		}
		groups = append(groups, GroupView{
			Name: name, Type: p.Type, Now: p.Now, Nodes: members,
			Selectable: selectableGroupType(p.Type), Stats: summarizeGroup(members),
		})
		nodes += len(members)
	}
	return groups, nodes
}

// sortStrings 排序字符串切片（就地）。
func sortStrings(list []string) {
	for i := 1; i < len(list); i++ {
		for j := i; j > 0 && list[j] < list[j-1]; j-- {
			list[j], list[j-1] = list[j-1], list[j]
		}
	}
}

// toLower 把 ASCII 大写转小写，够用于比较内核的类型名。
func toLower(s string) string {
	out := []byte(s)
	for i, c := range out {
		if c >= 'A' && c <= 'Z' {
			out[i] = c + ('a' - 'A')
		}
	}
	return string(out)
}

// builtinOutbound 判断是否是内核内置出口，这类成员不作为可选节点。
func builtinOutbound(name string) bool {
	switch name {
	case "DIRECT", "REJECT", "REJECT-DROP", "PASS", "PASS-RULE", "COMPATIBLE":
		return true
	}
	return false
}

// selectableGroupType 报告该类型的策略组是否允许手动选择成员。
//
// 内核只有 Selector、Fallback、URLTest 实现 SelectAble；URLTest 属于自动
// 测速组，按规格 FR-013 必须只读，因此最终只有 Selector 与 Fallback 可选。
func selectableGroupType(typ string) bool {
	switch toLower(typ) {
	case "selector", "fallback":
		return true
	}
	return false
}

// findGroup 按名称查找策略组。
func findGroup(groups []GroupView, name string) (GroupView, bool) {
	for _, g := range groups {
		if g.Name == name {
			return g, true
		}
	}
	return GroupView{}, false
}
