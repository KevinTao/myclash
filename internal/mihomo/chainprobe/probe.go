package chainprobe

import (
	"context"
	"errors"
	"fmt"
	"io"
	"time"

	"github.com/metacubex/mihomo/adapter"
	"github.com/metacubex/mihomo/adapter/outboundgroup"
	"github.com/metacubex/mihomo/common/utils"
	"github.com/metacubex/mihomo/component/resolver"
	"github.com/metacubex/mihomo/config"
	C "github.com/metacubex/mihomo/constant"
	P "github.com/metacubex/mihomo/constant/provider"
	"github.com/metacubex/mihomo/log"
	"github.com/metacubex/mihomo/tunnel"
	"gopkg.in/yaml.v3"

	"github.com/myclash/myclash/internal/config/chains"
	"github.com/myclash/myclash/internal/core/logger"
)

// probe sets up only the proxy table in this process. It never starts listeners.
func probe(ctx context.Context, req Request) (Result, error) {
	count := len(req.Plan.Targets)
	if count < chains.MinHops || count > chains.MaxHops || req.TimeoutMS <= 0 || req.TimeoutMS > 10000 {
		return Result{}, errors.New("无效的链路测试参数")
	}
	log.SetLevel(log.SILENT)
	raw, err := config.UnmarshalRawConfig(req.Plan.Base)
	if err != nil {
		return Result{}, err
	}
	caches := planCachedProviders(req.HomeDir, req.WorkDir, raw.ProxyProvider)
	C.SetHomeDir(req.WorkDir)
	cfg, err := config.ParseRawConfig(raw)
	if err != nil {
		return Result{}, err
	}
	resolver.DisableIPv6 = !cfg.General.IPv6
	resolver.DefaultHosts = resolver.NewHosts(cfg.Hosts)

	var draft []map[string]any
	if err := yaml.Unmarshal(req.Plan.Nodes, &draft); err != nil {
		return Result{}, err
	}
	for i, node := range draft {
		proxy, err := adapter.ParseProxy(node, adapter.WithTunnelForAPI(tunnel.Tunnel))
		if err != nil {
			return Result{FailedHop: i + 2, Detail: logger.Sanitize(err.Error())}, nil
		}
		cfg.Proxies[proxy.Name()] = proxy
	}
	tunnel.UpdateProxies(cfg.Proxies, cfg.Providers)
	defer func() {
		for _, provider := range cfg.Providers {
			if closer, ok := provider.(io.Closer); ok {
				_ = closer.Close()
			}
		}
		for _, proxy := range cfg.Proxies {
			_ = proxy.Close()
		}
	}()

	entry := cfg.Proxies[req.Plan.Targets[0]]
	prep := probeEntry{
		proxies: cfg.Proxies, selections: req.Selections,
		caches: caches, providers: make(map[string]error),
		visiting: make(map[C.Proxy]bool), ready: make(map[C.Proxy]bool),
	}
	if err := prep.prepare(entry); err != nil {
		return Result{FailedHop: 1, Detail: logger.Sanitize(err.Error())}, nil
	}
	entryMember := ""
	if group, ok := entry.Adapter().(outboundgroup.ProxyGroup); ok {
		entryMember = group.Now()
	}

	want, err := utils.NewUnsignedRanges[uint16]("204")
	if err != nil {
		return Result{}, err
	}
	result := testPrefixes(req.Plan.Targets, func(name string) (int, error) {
		return measure(ctx, cfg.Proxies[name], req.URL, time.Duration(req.TimeoutMS)*time.Millisecond, want)
	})
	result.EntryMember = entryMember
	return result, nil
}

// measure includes connection setup and requires the expected endpoint response.
func measure(ctx context.Context, proxy C.Proxy, url string, timeout time.Duration, want utils.IntRanges[uint16]) (int, error) {
	if proxy == nil {
		return 0, errors.New("找不到测试节点")
	}
	attemptCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	delay, err := proxy.URLTest(attemptCtx, url, want)
	if err == nil && !proxy.AliveForTestUrl(url) {
		err = errors.New("测速地址未返回 HTTP 204")
	}
	return int(delay), err
}

// testPrefixes first probes the full route, then isolates a failed prefix.
func testPrefixes(targets []string, attempt func(string) (int, error)) Result {
	last := len(targets) - 1
	delay, err := attempt(targets[last])
	if err == nil {
		return Result{DelayMS: delay}
	}
	for i, target := range targets[:last] {
		if _, prefixErr := attempt(target); prefixErr != nil {
			return Result{FailedHop: i + 1, Detail: logger.Sanitize(prefixErr.Error())}
		}
	}
	return Result{FailedHop: last + 1, Detail: logger.Sanitize(err.Error())}
}

// probeEntry initializes only the cached providers needed by the entry route.
type probeEntry struct {
	proxies    map[string]C.Proxy
	selections map[string]string
	caches     map[string]providerCache
	providers  map[string]error
	visiting   map[C.Proxy]bool
	ready      map[C.Proxy]bool
}

// prepare loads a proxy's selected group members and any dialer dependencies.
func (p *probeEntry) prepare(proxy C.Proxy) error {
	if proxy == nil {
		return errors.New("入口依赖的节点不存在")
	}
	if p.ready[proxy] {
		return nil
	}
	if p.visiting[proxy] {
		return fmt.Errorf("入口依赖 %q 形成循环", proxy.Name())
	}
	p.visiting[proxy] = true
	defer delete(p.visiting, proxy)
	if group, ok := proxy.Adapter().(outboundgroup.ProxyGroup); ok {
		if err := p.prepareGroup(group); err != nil {
			return err
		}
	} else if dialer := proxy.ProxyInfo().DialerProxy; dialer != "" {
		if err := p.prepare(p.proxies[dialer]); err != nil {
			return err
		}
	}
	p.ready[proxy] = true
	return nil
}

// prepareGroup restores a known choice before resolving the group's route.
func (p *probeEntry) prepareGroup(group outboundgroup.ProxyGroup) error {
	var providerErr error
	for _, provider := range group.Providers() {
		if err := p.loadProvider(provider); err != nil && providerErr == nil {
			providerErr = err
		}
	}
	name := group.Name()
	if choice := p.selections[name]; choice != "" {
		if selector, ok := group.(outboundgroup.SelectAble); ok {
			if err := selector.Set(choice); err != nil {
				if providerErr != nil {
					return providerErr
				}
				return fmt.Errorf("入口组 %q 的节点 %q 在测试配置中不可用", name, choice)
			}
			providerErr = nil
		}
	}
	if providerErr != nil {
		return providerErr
	}
	now := group.Now()
	for _, member := range group.Proxies() {
		if now == "" || member.Name() == now {
			if member.Name() == "COMPATIBLE" {
				return fmt.Errorf("入口组 %q 没有可用节点", name)
			}
			if err := p.prepare(member); err != nil {
				return err
			}
			if now != "" {
				break
			}
		}
	}
	return nil
}

// loadProvider initializes cached file providers once and surfaces missing caches.
func (p *probeEntry) loadProvider(provider P.ProxyProvider) error {
	if provider.VehicleType() != P.File {
		return nil
	}
	name := provider.Name()
	if err, ok := p.providers[name]; ok {
		return err
	}
	err := p.caches[name].copy()
	if err == nil {
		err = provider.Initial()
	}
	if err != nil {
		err = fmt.Errorf("无法读取节点来源 %q 的本地缓存: %w", name, err)
	}
	p.providers[name] = err
	return err
}
