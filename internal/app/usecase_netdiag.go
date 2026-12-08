package app

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/myclash/myclash/internal/unlock"
)

// NetDiagStatus 表示单个站点的连通性检测状态。
type NetDiagStatus string

const (
	// NetDiagIdle 表示尚未开始检测。
	NetDiagIdle NetDiagStatus = "idle"
	// NetDiagChecking 表示正在发起连通性探测。
	NetDiagChecking NetDiagStatus = "checking"
	// NetDiagReachable 表示探测成功且返回正常状态码。
	NetDiagReachable NetDiagStatus = "reachable"
	// NetDiagTimeout 表示探测超时、失败或返回错误状态码。
	NetDiagTimeout NetDiagStatus = "timeout"
)

// NetDiagSite 是首页网络诊断卡片中的单个站点检测项。
type NetDiagSite struct {
	// ID 是关联到站点检测模块的唯一标识；默认站点可为空或对应内置 ID。
	ID string
	// Name 是站点展示名称。
	Name string
	// URL 是用于连通性探测的目标地址。
	URL string
	// Status 是当前探测状态。
	Status NetDiagStatus
	// DelayMs 是可达时的往返延迟（毫秒）。
	DelayMs int
}

// NetDiagView 是首页网络诊断卡片的只读展示视图。
type NetDiagView struct {
	// PublicIP 是当前出口公网 IP。
	PublicIP string
	// Location 是出口公网 IP 归属地文本。
	Location string
	// HasGeo 表示出口 IP 经纬度是否有效。
	HasGeo bool
	// Lat 是出口 IP 纬度。
	Lat float64
	// Lon 是出口 IP 经度。
	Lon float64
	// LocalIP 是直连探测到的本机公网 IP。
	LocalIP string
	// LocalLocation 是本机直连归属地文本。
	LocalLocation string
	// HasLocalGeo 表示本机经纬度是否有效。
	HasLocalGeo bool
	// LocalLat 是本机纬度。
	LocalLat float64
	// LocalLon 是本机经度。
	LocalLon float64
	// CheckedAt 是最近一次完成检测的时间文本（HH:MM）。
	CheckedAt string
	// Running 表示当前是否正在执行检测。
	Running bool
	// Sites 是各常见站点的连通性检测结果列表。
	Sites []NetDiagSite
}

// defaultNetDiagSites 返回默认的固定基础站点探测列表（GitHub、Google）。
// YouTube 与 Netflix 默认以 PinnedIDs 形式固定到首页，用户可在站点检测页取消固定。
func defaultNetDiagSites() []NetDiagSite {
	return []NetDiagSite{
		{Name: "GitHub", URL: "https://github.com", Status: NetDiagIdle},
		{Name: "Google", URL: "https://www.google.com/generate_204", Status: NetDiagIdle},
	}
}

// buildNetDiagSites 将基础默认站点与用户固定到首页的站点合并，并保留已有探测状态。
func buildNetDiagSites(
	existing []NetDiagSite, pinnedIDs []string, customs []unlock.CustomSite,
) []NetDiagSite {
	prevByKey := make(map[string]NetDiagSite, len(existing))
	for _, s := range existing {
		if s.ID != "" {
			prevByKey["id:"+s.ID] = s
		}
		prevByKey["name:"+strings.ToLower(s.Name)] = s
	}

	out := defaultNetDiagSites()
	seenID := make(map[string]bool, len(out)+len(pinnedIDs))
	seenName := make(map[string]bool, len(out)+len(pinnedIDs))
	for i := range out {
		if out[i].ID != "" {
			seenID[out[i].ID] = true
		}
		seenName[strings.ToLower(out[i].Name)] = true
		if prev, ok := prevByKey["name:"+strings.ToLower(out[i].Name)]; ok {
			out[i].Status = prev.Status
			out[i].DelayMs = prev.DelayMs
		}
	}

	for _, id := range pinnedIDs {
		if seenID[id] {
			continue
		}
		name, probeURL, ok := unlock.ProbeTargetFor(id, customs)
		if !ok || seenName[strings.ToLower(name)] {
			continue
		}
		seenID[id] = true
		seenName[strings.ToLower(name)] = true
		site := NetDiagSite{
			ID:     id,
			Name:   name,
			URL:    probeURL,
			Status: NetDiagIdle,
		}
		if prev, ok := prevByKey["id:"+id]; ok && prev.URL == probeURL {
			site.Status = prev.Status
			site.DelayMs = prev.DelayMs
		}
		out = append(out, site)
	}
	return out
}

// defaultNetDiagView 返回初始的网络诊断展示视图。
func defaultNetDiagView() NetDiagView {
	return NetDiagView{
		Sites: buildNetDiagSites(nil, []string{"youtube", "netflix"}, nil),
	}
}

// probePinnedNetDiagSite 在后台探测单个新固定到首页的站点并回填结果。
func (a *App) probePinnedNetDiagSite(id string) {
	snap := a.Snapshot()
	var target NetDiagSite
	found := false
	for _, s := range snap.NetDiag.Sites {
		if s.ID == id {
			target = s
			found = true
			break
		}
	}
	if !found || target.URL == "" {
		return
	}
	a.publish(func(s *Snapshot) {
		next := append([]NetDiagSite(nil), s.NetDiag.Sites...)
		for i := range next {
			if next[i].ID == id {
				next[i].Status = NetDiagChecking
				break
			}
		}
		s.NetDiag.Sites = next
	})

	a.m6.netDiagMu.Lock()
	cli := a.m6.netDiagClient
	a.m6.netDiagMu.Unlock()
	customClient := cli != nil
	if cli == nil {
		cli, _ = a.newNetDiagClient()
	}

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
		defer cancel()
		if !customClient {
			defer cli.CloseIdleConnections()
		}
		res := probeSite(ctx, cli, target)
		a.publish(func(s *Snapshot) {
			next := append([]NetDiagSite(nil), s.NetDiag.Sites...)
			for i := range next {
				if next[i].ID == id {
					next[i] = res
					break
				}
			}
			s.NetDiag.Sites = next
		})
	}()
}

// SetNetDiagHTTPClient 注入自定义 HTTP 客户端供网络诊断单元测试使用。
func (a *App) SetNetDiagHTTPClient(cli *http.Client) {
	a.m6.netDiagMu.Lock()
	a.m6.netDiagClient = cli
	a.m6.netDiagMu.Unlock()
}

// EnsureLocalGeo 在尚未获取本机物理位置且未启用 TUN 时，发起一次独立的直连地理探测。
//
// 该探测与 StartNetDiag 的取消上下文解耦：新启动后立即切入系统代理或 TUN 触发
// CancelNetDiag 时不会中断进行中的本机定位，避免地球进入地平线态后缺失起点与首段航线。
func (a *App) EnsureLocalGeo() {
	snap := a.Snapshot()
	if snap.NetDiag.HasLocalGeo || snap.System.Tun.Enabled || snap.System.Tun.Active {
		return
	}
	a.m6.netDiagMu.Lock()
	if a.m6.localGeoProbing {
		a.m6.netDiagMu.Unlock()
		return
	}
	a.m6.localGeoProbing = true
	customCli := a.m6.netDiagClient
	a.m6.netDiagMu.Unlock()

	go func() {
		defer func() {
			a.m6.netDiagMu.Lock()
			a.m6.localGeoProbing = false
			a.m6.netDiagMu.Unlock()
		}()
		ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
		defer cancel()
		cli := customCli
		if cli == nil {
			cli = &http.Client{
				Transport: &http.Transport{DisableKeepAlives: true},
				Timeout:   4 * time.Second,
			}
		}
		res := probePublicIP(ctx, cli)
		if !res.hasGeo {
			return
		}
		a.publish(func(s *Snapshot) {
			if res.ip != "" {
				s.NetDiag.LocalIP = res.ip
			}
			if res.loc != "" {
				s.NetDiag.LocalLocation = res.loc
			}
			s.NetDiag.HasLocalGeo = true
			s.NetDiag.LocalLat = res.lat
			s.NetDiag.LocalLon = res.lon
		})
	}()
}

// CancelNetDiag 中止当前正在进行的网络诊断。
func (a *App) CancelNetDiag() {
	a.m6.netDiagMu.Lock()
	cancel := a.m6.netDiagCancel
	a.m6.netDiagCancel = nil
	a.m6.netDiagMu.Unlock()
	if cancel != nil {
		cancel()
	}
	a.publish(func(s *Snapshot) {
		s.NetDiag.Running = false
	})
}

// StartNetDiag 并发检测公网出口 IP、归属地与常见站点连通性，并将结果增量推送到快照。
func (a *App) StartNetDiag() {
	a.CancelNetDiag()
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)

	a.m6.netDiagMu.Lock()
	a.m6.netDiagCancel = cancel
	cli := a.m6.netDiagClient
	a.m6.netDiagMu.Unlock()

	customClient := cli != nil
	usingProxy := false
	if cli == nil {
		cli, usingProxy = a.newNetDiagClient()
	}
	snap := a.Snapshot()
	tunEnabled := snap.System.Tun.Enabled || snap.System.Tun.Active

	sites := buildNetDiagSites(nil, snap.Unlock.PinnedIDs, snap.Unlock.CustomSites)
	for i := range sites {
		sites[i].Status = NetDiagChecking
	}
	a.publish(func(s *Snapshot) {
		s.NetDiag.Running = true
		s.NetDiag.Sites = sites
	})

	go func() {
		defer cancel()
		if !customClient {
			defer cli.CloseIdleConnections()
		}
		var wg sync.WaitGroup

		wg.Add(1)
		go func() {
			defer wg.Done()
			res := probePublicIP(ctx, cli)
			if ctx.Err() != nil {
				return
			}
			if res.ip != "" || res.loc != "" || res.hasGeo {
				a.publish(func(s *Snapshot) {
					if res.ip != "" {
						s.NetDiag.PublicIP = res.ip
					}
					if res.loc != "" {
						s.NetDiag.Location = res.loc
					}
					if res.hasGeo {
						s.NetDiag.HasGeo = true
						s.NetDiag.Lat = res.lat
						s.NetDiag.Lon = res.lon
					}
					// 未走代理直连时，本次结果同时就是本机真实物理位置。
					if !usingProxy && !tunEnabled && !customClient {
						if res.ip != "" {
							s.NetDiag.LocalIP = res.ip
						}
						if res.loc != "" {
							s.NetDiag.LocalLocation = res.loc
						}
						if res.hasGeo {
							s.NetDiag.HasLocalGeo = true
							s.NetDiag.LocalLat = res.lat
							s.NetDiag.LocalLon = res.lon
						}
					}
				})
			}
		}()

		// 走代理时额外做一次独立直连探测，获取本机物理位置作为 3D 地球航线起点。
		if usingProxy && !tunEnabled && !customClient {
			a.EnsureLocalGeo()
		}

		for i, site := range sites {
			wg.Add(1)
			go func(idx int, target NetDiagSite) {
				defer wg.Done()
				res := probeSite(ctx, cli, target)
				if ctx.Err() != nil {
					return
				}
				a.publish(func(s *Snapshot) {
					next := append([]NetDiagSite(nil), s.NetDiag.Sites...)
					if idx < len(next) {
						next[idx] = res
					}
					s.NetDiag.Sites = next
				})
			}(i, site)
		}

		wg.Wait()
		if ctx.Err() != nil {
			return
		}
		checkedAt := a.nowTime().Format("15:04")
		a.publish(func(s *Snapshot) {
			s.NetDiag.Running = false
			s.NetDiag.CheckedAt = checkedAt
		})
	}()
}

// triggerAutoNetDiag 在代理接管状态切换后自动重测一次网络连通性；单元测试下跳过以避免外部请求。
func (a *App) triggerAutoNetDiag() {
	if testing.Testing() {
		return
	}
	a.StartNetDiag()
}

// newNetDiagClient 按当前实际接管方式构造探测客户端，与浏览器/系统真实路由保持一致：
// - 开启「系统代理」且内核就绪：走混合端口代理；
// - 「关闭」或「TUN 模式」：直接发包（关闭时走真实直连，TUN 开启时由系统 TUN 网卡接管）。
func (a *App) newNetDiagClient() (*http.Client, bool) {
	tr := http.DefaultTransport.(*http.Transport).Clone()
	tr.Proxy = nil
	usingProxy := false
	snap := a.Snapshot()
	if snap.Run.Phase == PhaseReady && snap.Sysproxy.Enabled {
		host, port := a.effectiveProxyEndpoint(a.loadCurrentVerge())
		if port > 0 {
			if proxyURL, err := url.Parse(fmt.Sprintf("http://%s:%d", host, port)); err == nil {
				tr.Proxy = http.ProxyURL(proxyURL)
				usingProxy = true
			}
		}
	}
	return &http.Client{
		Transport: tr,
		Timeout:   5 * time.Second,
	}, usingProxy
}

// ipAPIResponse 对应 ip-api.com 返回的 JSON 结构。
type ipAPIResponse struct {
	// Status 是接口返回状态（如 success）。
	Status string `json:"status"`
	// Country 是国家或地区名。
	Country string `json:"country"`
	// RegionName 是省/州名。
	RegionName string `json:"regionName"`
	// City 是城市名。
	City string `json:"city"`
	// Query 是查询到的公网 IP。
	Query string `json:"query"`
	// Lat 是纬度。
	Lat float64 `json:"lat"`
	// Lon 是经度。
	Lon float64 `json:"lon"`
}

// ipProbeResult 保存单次公网 IP 与经纬度探测结果。
type ipProbeResult struct {
	ip     string
	loc    string
	lat    float64
	lon    float64
	hasGeo bool
}

// probePublicIP 请求 ip-api.com 获取公网 IP、归属地与经纬度。
func probePublicIP(ctx context.Context, cli *http.Client) ipProbeResult {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet,
		"http://ip-api.com/json/?lang=zh-CN&fields=status,country,regionName,city,query,lat,lon", nil)
	if err != nil {
		return ipProbeResult{}
	}
	resp, err := cli.Do(req)
	if err != nil {
		return ipProbeResult{}
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return ipProbeResult{}
	}
	var payload ipAPIResponse
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return ipProbeResult{}
	}
	return ipProbeResult{
		ip:     strings.TrimSpace(payload.Query),
		loc:    formatLocation(payload.Country, payload.RegionName, payload.City),
		lat:    payload.Lat,
		lon:    payload.Lon,
		hasGeo: payload.Lat != 0 || payload.Lon != 0,
	}
}

// formatLocation 将国家、地区与城市拼接为简洁的归属地文本。
func formatLocation(country, region, city string) string {
	country = strings.TrimSpace(country)
	region = strings.TrimSpace(region)
	city = strings.TrimSpace(city)
	if country == "" {
		return region
	}
	if region != "" && region != country && !strings.Contains(country, region) {
		return country + region
	}
	if city != "" && city != country && !strings.Contains(country, city) {
		return country + " " + city
	}
	return country
}

// probeSite 对单个站点发起 HTTP GET 探测并记录延迟与可达状态。
func probeSite(ctx context.Context, cli *http.Client, site NetDiagSite) NetDiagSite {
	start := time.Now()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, site.URL, nil)
	if err != nil {
		site.Status = NetDiagTimeout
		site.DelayMs = 0
		return site
	}
	resp, err := cli.Do(req)
	if err != nil {
		site.Status = NetDiagTimeout
		site.DelayMs = 0
		return site
	}
	resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 400 {
		site.Status = NetDiagTimeout
		site.DelayMs = 0
		return site
	}
	ms := int(time.Since(start).Milliseconds())
	if ms < 1 {
		ms = 1
	}
	site.Status = NetDiagReachable
	site.DelayMs = ms
	return site
}
