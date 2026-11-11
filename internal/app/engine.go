package app

import (
	"context"
	"path/filepath"
	"strings"
	"time"

	"github.com/myclash/myclash/internal/config/profiles"
	"github.com/myclash/myclash/internal/net/ports"

	"gopkg.in/yaml.v3"

	"github.com/myclash/myclash/internal/errs"
	"github.com/myclash/myclash/internal/mihomo/client"
)

// DefaultMixedPort 是内核混合端口的默认值，与设置页展示的一致。
const DefaultMixedPort = 7897

// kernelStartTimeout 是等待内核就绪的上限。首次启动可能要下载地理数据，
// 因此留出比常规重载更宽的时间。
const kernelStartTimeout = 90 * time.Second

// geoMirror 是地理数据的下载前缀。默认的 GitHub 直连在部分网络下不可用，
// 这里改用 CDN 镜像；可用 geox-url 覆盖。
const geoMirror = "https://cdn.jsdelivr.net/gh/MetaCubeX/meta-rules-dat@release"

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

	a.beginKernelStart(port, fallback)
	go a.runKernel(eng, cli, cfg, port)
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
func (a *App) runKernel(eng kernelEngine, cli kernelClient, body []byte, port int) {
	// 内核就绪有上限：起不来要能转成明确的失败，而不是一直转圈（FR-026）。
	ctx, cancel := context.WithTimeout(context.Background(), kernelStartTimeout)
	defer cancel()

	cfg, err := PrepareRuntimeConfig(body, port)
	if err != nil {
		a.failRun(errs.KindOf(err), err.Error())
		return
	}
	if err := eng.Start(ctx, cfg); err != nil {
		a.failRun(errs.KindOf(err), err.Error())
		return
	}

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
	a.syncMode(eng)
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

// applyGroups 更新策略组并按当前过滤词重算列表行。
//
// 只在 publish 的闭包里调用（主线程），因此不需要额外加锁。
func (a *App) applyGroups(s *Snapshot, groups []GroupView) {
	a.allGroups = groups
	s.Proxies.Groups = groups
	s.Proxies.Rows = flattenGroups(filterGroups(groups, a.filter))
}

// SetFilter 按名称过滤策略组与节点，空串恢复全部。
func (a *App) SetFilter(text string) {
	a.publish(func(s *Snapshot) {
		a.filter = text
		s.Proxies.Filter = text
		s.Proxies.Rows = flattenGroups(filterGroups(a.allGroups, text))
	})
}

// filterGroups 返回过滤后的策略组。
//
// 组名命中时保留整组；否则只保留名字命中的节点，且丢弃没有命中的组。
func filterGroups(groups []GroupView, filter string) []GroupView {
	needle := strings.ToLower(strings.TrimSpace(filter))
	if needle == "" {
		return groups
	}

	out := make([]GroupView, 0, len(groups))
	for _, g := range groups {
		if strings.Contains(strings.ToLower(g.Name), needle) {
			out = append(out, g)
			continue
		}
		nodes := make([]NodeView, 0, len(g.Nodes))
		for _, n := range g.Nodes {
			if strings.Contains(strings.ToLower(n.Name), needle) {
				nodes = append(nodes, n)
			}
		}
		if len(nodes) == 0 {
			continue
		}
		g.Nodes = nodes
		out = append(out, g)
	}
	return out
}

// failRun 记录一次启动失败。
func (a *App) failRun(kind errs.Kind, detail string) {
	a.publish(func(s *Snapshot) {
		s.Run.Phase = PhaseFailed
		s.Run.Failure = string(kind)
		s.Run.FailureDetail = detail
	})
}

// SelectProxy 在策略组中选择节点：写回内核、刷新快照，并记住这次选择。
func (a *App) SelectProxy(group, node string) {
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
	}()
}

// rememberSelection 把选择写进 profiles.yaml，重启后据此回放。
func (a *App) rememberSelection(group, node string) {
	dir := a.DataDir()
	if dir == "" {
		return
	}
	path := filepath.Join(dir, "profiles.yaml")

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
	idx, err := profiles.LoadIndex(filepath.Join(dir, "profiles.yaml"))
	if err != nil {
		return
	}
	item, at := idx.Find(idx.Current)
	if at < 0 {
		return
	}
	ctx := context.Background()
	for group, node := range item.Selected {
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
	if got != configured {
		a.mu.Lock()
		a.proxyPort = got
		a.mu.Unlock()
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
			if mp, ok := proxies[member]; ok {
				delay = mp.LastDelay()
				available = mp.Alive || delay > 0
			}
			members = append(members, NodeView{Name: member, Delay: delay, Available: available})
		}
		groups = append(groups, GroupView{Name: name, Now: p.Now, Nodes: members})
		nodes += len(members)
	}
	return groups, nodes
}

// flattenGroups 把策略组展开成列表行：每个组一行组头，随后是它的成员。
func flattenGroups(groups []GroupView) []ProxyRow {
	total := 0
	for _, g := range groups {
		total += 1 + len(g.Nodes)
	}
	rows := make([]ProxyRow, 0, total)
	for _, g := range groups {
		rows = append(rows, ProxyRow{Kind: RowGroup, Group: g.Name, Name: g.Name})
		for _, n := range g.Nodes {
			rows = append(rows, ProxyRow{
				Kind: RowNode, Group: g.Name, Name: n.Name,
				Delay: n.Delay, Available: n.Available, Selected: n.Name == g.Now,
			})
		}
	}
	return rows
}

// PrepareRuntimeConfig 把订阅正文变成内核可直接应用的运行配置：
// 覆盖混合端口，并补齐界面上没有暴露但必需的三项默认值。
func PrepareRuntimeConfig(body []byte, mixedPort int) ([]byte, error) {
	var cfg map[string]any
	if err := yaml.Unmarshal(body, &cfg); err != nil {
		return nil, errs.Wrap(errs.KindInvalidConfig, "解析运行配置", err)
	}
	if cfg == nil {
		cfg = map[string]any{}
	}
	// 端口与外部控制器由本应用接管：订阅里写死的值会与已安装的客户端抢端口。
	for _, key := range []string{
		"port", "socks-port", "redir-port", "tproxy-port",
		"external-controller", "external-controller-unix", "external-controller-pipe",
		"external-ui", "external-ui-url", "secret",
	} {
		delete(cfg, key)
	}
	cfg["mixed-port"] = mixedPort

	if _, ok := cfg["mode"]; !ok {
		cfg["mode"] = "rule"
	}
	if _, ok := cfg["log-level"]; !ok {
		cfg["log-level"] = "info"
	}
	if _, ok := cfg["allow-lan"]; !ok {
		cfg["allow-lan"] = false
	}

	// TUN 需要提权，本阶段一律关闭，避免内核因权限失败而整体起不来。
	if tun, ok := cfg["tun"].(map[string]any); ok {
		tun["enable"] = false
		cfg["tun"] = tun
	}

	// 规则里的 GEOIP/GEOSITE 需要地理数据；默认地址在国内网络常超时。
	if _, ok := cfg["geox-url"]; !ok {
		cfg["geox-url"] = map[string]any{
			"mmdb":    geoMirror + "/geoip.metadb",
			"geoip":   geoMirror + "/geoip.dat",
			"geosite": geoMirror + "/geosite.dat",
			"asn":     geoMirror + "/GeoLite2-ASN.mmdb",
		}
	}

	out, err := yaml.Marshal(cfg)
	if err != nil {
		return nil, errs.Wrap(errs.KindInvalidConfig, "序列化运行配置", err)
	}
	return out, nil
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
