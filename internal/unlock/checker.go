// Package unlock 实现 12 项流媒体与 AI 服务的代理出口解锁检测（UL-01～UL-03）。
package unlock

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

// 服务分类与检测状态常量。
const (
	CategoryMedia  = "media"
	CategoryAI     = "ai"
	CategoryCustom = "custom"

	StatusIdle       Status = "idle"
	StatusChecking   Status = "checking"
	StatusUnlocked   Status = "unlocked"
	StatusOriginals  Status = "originals"
	StatusRestricted Status = "restricted"
	StatusFailed     Status = "failed"

	defaultItemTimeout  = 12 * time.Second
	defaultTotalTimeout = 60 * time.Second
	defaultConcurrency  = 4
	maxProbeBodyBytes   = 256 << 10
	probeUserAgent      = "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 " +
		"(KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36"
)

// Status 表示单个服务的解锁检测状态。
type Status string

// CustomSite 描述用户自定义的连通性检测站点。
type CustomSite struct {
	// ID 是自定义站点的稳定标识。
	ID string `json:"id"`
	// Name 是站点展示名称。
	Name string `json:"name"`
	// URL 是站点探测地址。
	URL string `json:"url"`
}

// ItemResult 表示单个服务的检测结果、地区标识、耗时与详情（UL-01）。
type ItemResult struct {
	// ID 是服务的稳定英文标识（如 netflix、chatgpt 或自定义站点 ID）。
	ID string
	// Name 是服务展示名称（如 Netflix、Disney+）。
	Name string
	// URL 是用于首页连通性检测或自定义探测的目标地址。
	URL string
	// Category 是服务分类（media、ai 或 custom）。
	Category string
	// Custom 标识该条目是否为用户自定义站点。
	Custom bool
	// Status 是当前检测状态。
	Status Status
	// Region 是识别出的解锁地区码（如 US、JP、TW），未知时为空。
	Region string
	// Detail 是附加说明或失败原因。
	Detail string
	// Elapsed 是本次探测耗时。
	Elapsed time.Duration
	// Checked 是最近一次完成检测的时间。
	Checked time.Time
}

// Options 配置解锁检测器的代理出口、并发度与超时预算（UL-02）。
type Options struct {
	// ProxyURL 是本机混合端口 HTTP 代理地址（如 http://127.0.0.1:7897）。
	ProxyURL string
	// Client 允许测试注入自定义 HTTP 客户端；非空时优先使用。
	Client *http.Client
	// ItemTimeout 是单项探测超时；<= 0 时使用 12s。
	ItemTimeout time.Duration
	// TotalTimeout 是全量探测总超时；<= 0 时使用 60s。
	TotalTimeout time.Duration
	// Concurrency 是最大并发探测数；<= 0 时使用 4。
	Concurrency int
	// CustomSites 是附加的用户自定义检测站点列表。
	CustomSites []CustomSite
}

// provider 描述单个服务的元数据与探测函数。
type provider struct {
	id       string
	name     string
	probeURL string
	category string
	custom   bool
	check    func(ctx context.Context, cli *http.Client) (Status, string, string)
}

// Checker 执行内置与自定义站点的并发连通检测。
type Checker struct {
	client       *http.Client
	itemTimeout  time.Duration
	totalTimeout time.Duration
	concurrency  int
	providers    []provider
}

// allProviders 按稳定展示顺序注册全部 12 项内置检测服务（UL-01）。
func allProviders() []provider {
	return append(mediaProviders(), aiProviders()...)
}

// providersWithCustom 返回内置服务与用户自定义站点合并后的探测器列表。
func providersWithCustom(customs []CustomSite) []provider {
	ps := allProviders()
	for _, cs := range customs {
		id := strings.TrimSpace(cs.ID)
		name := strings.TrimSpace(cs.Name)
		target := strings.TrimSpace(cs.URL)
		if id == "" || name == "" || target == "" {
			continue
		}
		urlCopy := target
		ps = append(ps, provider{
			id:       id,
			name:     name,
			probeURL: urlCopy,
			category: CategoryCustom,
			custom:   true,
			check: func(ctx context.Context, cli *http.Client) (Status, string, string) {
				return checkCustomSite(ctx, cli, urlCopy)
			},
		})
	}
	return ps
}

// DefaultItems 返回处于未检测（idle）状态的全部 12 项内置服务列表。
func DefaultItems() []ItemResult {
	return ItemsWithCustom(nil)
}

// ItemsWithCustom 返回包含内置服务与自定义站点的初始 idle 列表。
func ItemsWithCustom(customs []CustomSite) []ItemResult {
	ps := providersWithCustom(customs)
	out := make([]ItemResult, 0, len(ps))
	for _, p := range ps {
		out = append(out, ItemResult{
			ID:       p.id,
			Name:     p.name,
			URL:      p.probeURL,
			Category: p.category,
			Custom:   p.custom,
			Status:   StatusIdle,
		})
	}
	return out
}

// ProbeTargetFor 查找指定 ID 对应站点的名称与探测地址。
func ProbeTargetFor(id string, customs []CustomSite) (name, probeURL string, ok bool) {
	for _, p := range providersWithCustom(customs) {
		if p.id == id {
			return p.name, p.probeURL, true
		}
	}
	return "", "", false
}

// NewChecker 基于给定的代理与超时配置构造检测器。
func NewChecker(opts Options) *Checker {
	itemTO := opts.ItemTimeout
	if itemTO <= 0 {
		itemTO = defaultItemTimeout
	}
	totalTO := opts.TotalTimeout
	if totalTO <= 0 {
		totalTO = defaultTotalTimeout
	}
	conc := opts.Concurrency
	if conc <= 0 {
		conc = defaultConcurrency
	}
	cli := opts.Client
	if cli == nil {
		cli = buildProxyClient(opts.ProxyURL, itemTO)
	}
	return &Checker{
		client:       cli,
		itemTimeout:  itemTO,
		totalTimeout: totalTO,
		concurrency:  conc,
		providers:    providersWithCustom(opts.CustomSites),
	}
}

// CheckOne 仅探测指定 ID 的单个服务并返回结果（UL-02）。
func (c *Checker) CheckOne(ctx context.Context, id string) ItemResult {
	for _, p := range c.providers {
		if p.id == id {
			return c.runProvider(ctx, p)
		}
	}
	return ItemResult{
		ID:     id,
		Name:   id,
		Status: StatusFailed,
		Detail: "未知检测项",
	}
}

// CheckAll 并发探测全部 12 项服务，每完成一项即调用 onResult 流式回填（UL-02）。
func (c *Checker) CheckAll(ctx context.Context, onResult func(ItemResult)) []ItemResult {
	totalCtx, cancel := context.WithTimeout(ctx, c.totalTimeout)
	defer cancel()

	results := make([]ItemResult, len(c.providers))
	sem := make(chan struct{}, c.concurrency)
	var wg sync.WaitGroup
	var cbMu sync.Mutex

	for i, p := range c.providers {
		idx := i
		prov := p
		wg.Add(1)
		go func() {
			defer wg.Done()
			select {
			case sem <- struct{}{}:
				defer func() { <-sem }()
			case <-totalCtx.Done():
				res := canceledResult(prov)
				results[idx] = res
				if onResult != nil {
					cbMu.Lock()
					onResult(res)
					cbMu.Unlock()
				}
				return
			}
			res := c.runProvider(totalCtx, prov)
			results[idx] = res
			if onResult != nil {
				cbMu.Lock()
				onResult(res)
				cbMu.Unlock()
			}
		}()
	}
	wg.Wait()
	return results
}

// FormatReport 将解锁检测结果格式化为可读的纯文本报告，便于复制反馈（UL-03）。
func FormatReport(items []ItemResult, mode string, now time.Time) string {
	var b strings.Builder
	fmt.Fprintf(&b, "MyClash Unlock Report (%s, mode=%s)\n", now.Format("2006-01-02 15:04:05"), mode)
	for _, it := range items {
		region := ""
		if it.Region != "" {
			region = " [" + it.Region + "]"
		}
		detail := ""
		if it.Detail != "" {
			detail = " - " + it.Detail
		}
		fmt.Fprintf(&b, "- %-12s: %s%s (%dms)%s\n",
			it.Name, it.Status, region, it.Elapsed.Milliseconds(), detail)
	}
	return b.String()
}

// runProvider 在单项超时上下文下执行单个探测器并记录耗时。
func (c *Checker) runProvider(ctx context.Context, p provider) ItemResult {
	itemCtx, cancel := context.WithTimeout(ctx, c.itemTimeout)
	defer cancel()
	start := time.Now()
	st, region, detail := p.check(itemCtx, c.client)
	return ItemResult{
		ID:       p.id,
		Name:     p.name,
		URL:      p.probeURL,
		Category: p.category,
		Custom:   p.custom,
		Status:   st,
		Region:   strings.ToUpper(strings.TrimSpace(region)),
		Detail:   strings.TrimSpace(detail),
		Elapsed:  time.Since(start),
		Checked:  time.Now(),
	}
}

// canceledResult 构造因整体取消或超时未能启动的失败条目。
func canceledResult(p provider) ItemResult {
	return ItemResult{
		ID:       p.id,
		Name:     p.name,
		URL:      p.probeURL,
		Category: p.category,
		Custom:   p.custom,
		Status:   StatusFailed,
		Detail:   "已取消或超时",
		Checked:  time.Now(),
	}
}

// checkCustomSite 通过 GET 请求探测自定义站点的连通性。
func checkCustomSite(ctx context.Context, cli *http.Client, target string) (Status, string, string) {
	code, hdr, _, err := probeGET(ctx, cli, target)
	if err != nil {
		return StatusFailed, "", err.Error()
	}
	if code == http.StatusForbidden || code == http.StatusUnavailableForLegalReasons {
		return StatusRestricted, "", fmt.Sprintf("HTTP %d", code)
	}
	if code >= 200 && code < 400 {
		return StatusUnlocked, extractRegionHeader(hdr), ""
	}
	return StatusFailed, "", fmt.Sprintf("HTTP %d", code)
}

// buildProxyClient 构造强制经本地混合端口 HTTP 代理发出的 http.Client。
func buildProxyClient(proxyURL string, timeout time.Duration) *http.Client {
	tr := &http.Transport{
		DisableKeepAlives:     true,
		TLSHandshakeTimeout:   8 * time.Second,
		ResponseHeaderTimeout: timeout,
	}
	if u, err := url.Parse(strings.TrimSpace(proxyURL)); err == nil && u.Host != "" {
		tr.Proxy = http.ProxyURL(u)
	}
	return &http.Client{
		Transport: tr,
		Timeout:   timeout,
	}
}

// probeGET 发送带通用浏览器 UA 的 GET 请求并返回状态码、响应头与截断后的正文。
func probeGET(
	ctx context.Context, cli *http.Client, target string,
) (int, http.Header, string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return 0, nil, "", err
	}
	req.Header.Set("User-Agent", probeUserAgent)
	req.Header.Set("Accept-Language", "en-US,en;q=0.9")
	resp, err := cli.Do(req)
	if err != nil {
		return 0, nil, "", err
	}
	defer func() { _ = resp.Body.Close() }()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxProbeBodyBytes))
	if err != nil {
		return resp.StatusCode, resp.Header, "", err
	}
	return resp.StatusCode, resp.Header, string(raw), nil
}

// extractQuoted 提取 s 中 start 与紧随其后的双引号之间的子串；找不到返回空串。
func extractQuoted(s, start string) string {
	idx := strings.Index(s, start)
	if idx < 0 {
		return ""
	}
	rest := s[idx+len(start):]
	endIdx := strings.Index(rest, `"`)
	if endIdx < 0 {
		return ""
	}
	return strings.TrimSpace(rest[:endIdx])
}
