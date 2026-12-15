// Command preview 把界面渲染成 PNG，用于设计走查与截图。
//
// 它用假数据构造 Snapshot，不启动内核，也不打开窗口：
//
//	go run ./tools/preview -out /tmp -page proxies
package main

import (
	"flag"
	"fmt"
	"image"
	"image/png"
	"log"
	"os"
	"path/filepath"
	"sort"

	mygoui "github.com/egoist/mygo/ui"

	"github.com/myclash/myclash/internal/app"
	appui "github.com/myclash/myclash/internal/ui"
	"github.com/myclash/myclash/internal/ui/theme"
	"github.com/myclash/myclash/locales"
)

// previewOptions 是预览工具的命令行参数。
type previewOptions struct {
	// out 是输出目录。
	out string
	// page 是页面名。
	page string
	// disconnected 表示渲染未开启代理的待机态。
	disconnected bool
	// width 与 height 是窗口尺寸。
	width, height int
	// name 是输出文件名（不含 .png）。
	name string
	// native 使用真实 GPU 原生窗口截图，使 2K 太阳系贴图与 3D 地球着色器生效。
	native bool
}

// parseFlags 解析命令行参数。
func parseFlags() previewOptions {
	out := flag.String("out", ".", "输出目录")
	page := flag.String(
		"page", "proxies",
		"页面：home / proxies / profiles / connections / rules / logs / unlock / settings / tables / all",
	)
	disconnected := flag.Bool("disconnected", false, "渲染未开启代理的待机态")
	width := flag.Int("width", 1180, "窗口宽度")
	height := flag.Int("height", 760, "窗口高度")
	name := flag.String(
		"name", "", "输出文件名（不含 .png）；留空按页面生成，如 proxies-dark")
	native := flag.Bool("native", false, "使用原生 GPU 窗口截图（保留 2K 行星贴图与着色器）")
	flag.Parse()
	return previewOptions{
		out: *out, page: *page, disconnected: *disconnected,
		width: *width, height: *height, name: *name, native: *native,
	}
}

// main 按参数渲染一页并写出 PNG。
func main() {
	opts := parseFlags()
	if opts.native {
		renderNative(opts)
		return
	}
	if opts.page == "tables" {
		renderTables(opts.out, opts.width, opts.height)
		return
	}

	tt := previewTester(opts)
	path := filepath.Join(opts.out, outputName(opts.page, opts.name)+".png")
	if err := writePNG(path, tt.Image()); err != nil {
		log.Fatalf("写出 %s: %v", path, err)
	}
	log.Printf("已渲染 %s", path)
}

// pagePath 返回页面名对应的路由路径。
func pagePath(page string) string {
	switch page {
	case "home":
		return "/"
	case "profiles":
		return "/profiles"
	case "connections":
		return "/connections"
	case "rules":
		return "/rules"
	case "logs":
		return "/logs"
	case "unlock":
		return "/unlock"
	case "settings":
		return "/settings"
	default:
		return "/proxies"
	}
}

// previewTester 构造带壁纸与外壳的测试渲染器。
func previewTester(opts previewOptions) *mygoui.Tester {
	snap := sampleSnapshot()
	if opts.page == "settings" {
		snap = sampleSettingsSnapshot()
	}
	snap.Settings.Config.ReduceMotion = true
	if opts.disconnected {
		snap.Sysproxy.Enabled = false
		snap.System.Tun.Enabled = false
		snap.System.Tun.Active = false
	}

	shell := appui.New(app.NewWithState(snap))
	shell.Navigate(pagePath(opts.page))
	// 真实窗口用系统材质透出桌面；预览画一张壁纸模拟桌面，再套上窗口材质，
	// 玻璃列表才有可模糊、折射的内容。只影响预览，应用本身不画壁纸。
	view := func(c *mygoui.Context) {
		root := mygoui.Column(c).Fill()
		root.Draw(func(pt *mygoui.Painter, r mygoui.Rect) {
			previewWallpaper(theme.PaletteFor(c))(pt, r)
		})
		root.Children(func() { shell.View(c) })
	}
	tt := mygoui.NewTesterWith(view, opts.width, opts.height, mygoui.TesterOptions{Dark: true})
	tt.SetVibrancy(true)
	return tt
}

// outputName 返回输出文件名（不含 .png）：优先用 -name，否则按页面
// 生成，例如 proxies 与 proxies-dark。
func outputName(page, name string) string {
	if name != "" {
		return name
	}
	return page + "-dark"
}

// writePNG 把渲染结果写到 path。
func writePNG(path string, img image.Image) error {
	// 路径来自命令行参数，是用户显式指定的输出位置。
	f, err := os.Create(path) //nolint:gosec // 用户指定的输出路径
	if err != nil {
		return err
	}
	if err := png.Encode(f, img); err != nil {
		_ = f.Close()
		return err
	}
	return f.Close()
}

// tabLabel 返回页面对应的标签文本。
func tabLabel(page string) string {
	switch page {
	case "home":
		return locales.NavHome()
	case "profiles":
		return locales.NavProfiles()
	case "connections":
		return locales.NavConnections()
	case "rules":
		return locales.NavRules()
	case "logs":
		return locales.NavLogs()
	case "unlock":
		return locales.NavUnlock()
	case "settings":
		return locales.NavSettings()
	default:
		return locales.NavProxies()
	}
}

// sampleSnapshot 构造一份接近真实的展示数据。
func sampleSnapshot() app.Snapshot {
	snap := app.DefaultSnapshot()
	snap.Home.Profile = app.ProfileView{
		HasProfile: true, Name: "Example · 主订阅", UpdatedAt: "2026-11-11 12:09", Usable: true,
		Usage: app.ProfileUsage{
			Used: "42.5 GiB", Total: "200.0 GiB", Remaining: "157.5 GiB",
			Expire: "2026-12-13", Fraction: 0.2125, HasQuota: true, Has: true, ResetDays: 16,
		},
	}
	snap.Run.Phase = app.PhaseReady
	snap.Run.Mode = "rule"
	snap.Run.Nodes = 185
	snap.Run.MixedPort = 7897
	snap.Sysproxy = app.SysproxyView{Enabled: true, Host: "127.0.0.1", Port: 7897}
	sampleTraffic(&snap)
	sampleProxies(&snap)
	sampleProfiles(&snap)
	sampleObservability(&snap)
	return snap
}

// sampleTraffic 填一段起伏的流量历史，让图表、坐标轴与会话数据都接近真实。
func sampleTraffic(snap *app.Snapshot) {
	for i := 0; i < app.TrafficSamples; i++ {
		down := 5.4 + 3.2*float64((i*7)%19)/19
		up := 0.9 + 0.5*float64((i*5)%13)/13
		snap.Traffic.DownHistory[i] = down * 1024 * 1024
		snap.Traffic.UpHistory[i] = up * 1024 * 1024
	}
	snap.Traffic.Count = app.TrafficSamples
	snap.Traffic.Ready = true
	snap.Traffic.Down = snap.Traffic.DownHistory[app.TrafficSamples-1]
	snap.Traffic.Up = snap.Traffic.UpHistory[app.TrafficSamples-1]
	snap.Traffic.DownValue, snap.Traffic.DownUnit = "8.61", "MB/s"
	snap.Traffic.UpValue, snap.Traffic.UpUnit = "1.24", "MB/s"
	snap.Traffic.TotalDown, snap.Traffic.TotalUp = 1230*1024*1024, 340*1024*1024
	snap.Traffic.TotalDownText, snap.Traffic.TotalUpText = "1.20 GB", "340 MB"
	snap.Traffic.TotalDownValue, snap.Traffic.TotalDownUnit = "1.20", "GB"
	snap.SysInfo = app.SystemInfoView{
		MemoryBytes: 64 * 1024 * 1024,
		MemoryText:  "64.2 MB",
		CPUPercent:  1.4,
		CPUText:     "1.4%",
		GPUPercent:  2.8,
		GPUText:     "2.8%",
		OSVersion:   "macOS 15.2 (arm64)",
		CoreVersion: "Mihomo v1.19.33",
	}
	snap.NetDiag.LocalIP = "116.228.89.12"
	snap.NetDiag.LocalLocation = "上海"
	snap.NetDiag.HasLocalGeo = true
	snap.NetDiag.LocalLat = 31.23
	snap.NetDiag.LocalLon = 121.47
	snap.NetDiag.PublicIP = "203.0.113.42"
	snap.NetDiag.Location = "中国香港"
	snap.NetDiag.HasGeo = true
	snap.NetDiag.Lat = 22.32
	snap.NetDiag.Lon = 114.17
	snap.Traffic.TotalUpValue, snap.Traffic.TotalUpUnit = "340", "MB"
	snap.Traffic.PeakDownText, snap.Traffic.PeakUpText = "8.61 MB/s", "1.24 MB/s"
	snap.Traffic.AvgDownText, snap.Traffic.AvgUpText = "6.90 MB/s", "1.12 MB/s"
	snap.Traffic.Active = 18
	snap.Traffic.YMax = 16 * 1024 * 1024
	snap.Traffic.YLabels = [5]string{"16M", "12M", "8.0M", "4.0M", "0"}

	for i := 0; i < app.TrafficMinutes; i++ {
		down := 14.0 + 8.0*float64((i*11)%23)/23
		up := 3.0 + 2.0*float64((i*7)%17)/17
		snap.Traffic.MinuteDown[i] = down * 1024 * 1024
		snap.Traffic.MinuteUp[i] = up * 1024 * 1024
	}
	snap.Traffic.MinuteCount = app.TrafficMinutes
	snap.Traffic.MinutePeakText = "32 MB"
	snap.Traffic.MinuteYMax = 40 * 1024 * 1024
	snap.Traffic.MinuteYLabels = [5]string{"40M", "30M", "20M", "10M", "0"}
}

// previewRegion 是预览数据里的一个地区：名称、旗帜与节点数。29 个地区合计
// 74 个节点，与内部大配置夹具的口径一致。
type previewRegion struct {
	code, label, flag string
	count             int
}

// previewRegions 返回预览用的地区表。
func previewRegions() []previewRegion {
	return []previewRegion{
		{"HK", "香港", "🇭🇰", 5},
		{"JP", "日本", "🇯🇵", 5},
		{"US", "美国", "🇺🇸", 5},
		{"SG", "新加坡", "🇸🇬", 5},
		{"TW", "台湾", "🇹🇼", 5},
		{"KR", "韩国", "🇰🇷", 3},
		{"MY", "马来西亚", "🇲🇾", 3},
		{"TH", "泰国", "🇹🇭", 3},
		{"GB", "英国", "🇬🇧", 3},
		{"DE", "德国", "🇩🇪", 2},
		{"FR", "法国", "🇫🇷", 2},
		{"NL", "荷兰", "🇳🇱", 2},
		{"CA", "加拿大", "🇨🇦", 2},
		{"AU", "澳大利亚", "🇦🇺", 2},
		{"IT", "意大利", "🇮🇹", 2},
		{"CH", "瑞士", "🇨🇭", 2},
		{"UA", "乌克兰", "🇺🇦", 2},
		{"TR", "土耳其", "🇹🇷", 2},
		{"IS", "冰岛", "🇮🇸", 2},
		{"IN", "印度", "🇮🇳", 1},
		{"VN", "越南", "🇻🇳", 2},
		{"PH", "菲律宾", "🇵🇭", 2},
		{"ID", "印度尼西亚", "🇮🇩", 1},
		{"KH", "柬埔寨", "🇰🇭", 1},
		{"MX", "墨西哥", "🇲🇽", 2},
		{"BR", "巴西", "🇧🇷", 2},
		{"AR", "阿根廷", "🇦🇷", 2},
		{"NO", "挪威", "🇳🇴", 2},
		{"NG", "尼日利亚", "🇳🇬", 2},
	}
}

// previewNodes 按地区表生成 74 个节点：三种协议轮换，延时从 38ms 起起伏，
// 每第 13 个节点标为不可用，让健康条与红色胶囊都能出现在预览里。
func previewNodes() []app.NodeView {
	protocols := []string{"trojan", "hy2", "ss"}
	var out []app.NodeView
	idx := 0
	for _, r := range previewRegions() {
		for i := 1; i <= r.count; i++ {
			idx++
			available := idx%13 != 0
			delay := 0
			if available {
				delay = 38 + (idx*17)%240
			}
			out = append(out, app.NodeView{
				Name:      fmt.Sprintf("%s %s %02d", r.flag, r.label, i),
				Delay:     delay,
				Available: available,
				Protocol:  protocols[idx%len(protocols)],
				Region:    app.RegionRef{Code: r.code, Label: r.label, Flag: r.flag},
			})
		}
	}
	return out
}

// previewPicker 按地区前缀从节点表里挑成员，最多取 limit 个；用于把一个
// 组写成「香港 3 个、日本 2 个……」这样的可读形式。
func previewPicker(nodes []app.NodeView) func(flag string, limit int) []app.NodeView {
	return func(flag string, limit int) []app.NodeView {
		var out []app.NodeView
		for _, n := range nodes {
			if n.Region.Flag != flag || len(out) >= limit {
				continue
			}
			out = append(out, n)
		}
		return out
	}
}

// sampleProxies 填 11 个组、74 个节点、29 个地区、3 层嵌套的代理页数据。
func sampleProxies(snap *app.Snapshot) {
	nodes := previewNodes()
	pick := previewPicker(nodes)
	auto := previewGroup("♻️ 自动选择", "URLTest", false, concatNodes(
		pick("🇭🇰", 3), pick("🇯🇵", 3), pick("🇺🇸", 2), pick("🇸🇬", 2)))
	groups := []app.GroupView{
		// 入口组像真实订阅一样列出全部 74 个节点，并额外指向一个子组，
		// 让截图同时出现嵌套卡片、进入按钮与三层链路。
		previewGroup("🚀 代理", "Selector", true, concatNodes(
			[]app.NodeView{previewNested("🔰 节点选择", "Selector")}, nodes)),
		previewGroup("🔰 节点选择", "Selector", true, concatNodes(
			[]app.NodeView{previewNested("♻️ 自动选择", "URLTest")},
			pick("🇭🇰", 2), pick("🇯🇵", 2), pick("🇺🇸", 2), pick("🇸🇬", 2),
			pick("🇹🇼", 2), pick("🇰🇷", 2))),
		previewGroup("🤖 AI 服务", "Selector", true, concatNodes(
			[]app.NodeView{previewNested("🔰 节点选择", "Selector")},
			pick("🇯🇵", 5), pick("🇺🇸", 5), pick("🇸🇬", 5))),
		previewGroup("📺 流媒体", "Selector", true, concatNodes(
			pick("🇺🇸", 5), pick("🇯🇵", 3), pick("🇸🇬", 3), pick("🇭🇰", 2), pick("🇬🇧", 2))),
		previewGroup("🎮 游戏", "Selector", true, concatNodes(
			pick("🇯🇵", 5), pick("🇰🇷", 3), pick("🇭🇰", 3), pick("🇹🇼", 2))),
		previewGroup("🌍 国际", "Selector", true, concatNodes(
			pick("🇺🇸", 5), pick("🇬🇧", 3), pick("🇩🇪", 2), pick("🇫🇷", 2), pick("🇳🇱", 2))),
		previewGroup("🇨🇳 国内", "Selector", true, concatNodes(
			pick("🇭🇰", 5), pick("🇹🇼", 5), pick("🇸🇬", 5))),
		previewGroup("📱 社交", "Selector", true, concatNodes(
			pick("🇸🇬", 5), pick("🇺🇸", 3), pick("🇯🇵", 2), pick("🇭🇰", 2))),
		previewGroup("🎵 音乐", "Selector", true, concatNodes(
			pick("🇺🇸", 4), pick("🇯🇵", 4), pick("🇭🇰", 2))),
		previewGroup("🛒 购物", "Selector", true, concatNodes(
			pick("🇺🇸", 3), pick("🇯🇵", 3), pick("🇸🇬", 2), pick("🇭🇰", 2))),
		auto,
	}
	groups[0].Now = "🔰 节点选择"
	groups[1].Now = "♻️ 自动选择"
	groups[len(groups)-1].Now = "🇭🇰 香港 01"
	snap.Proxies.Groups = groups
	snap.Proxies.Prefs = app.ProxiesPrefs{
		ActiveGroup: "🚀 代理", Sort: "default", Density: "detailed",
		Filter: "all", Scope: "group",
	}
	snap.Proxies.ActiveGroup = "🚀 代理"
	snap.Proxies.ActiveNode = groups[0].Now
	snap.Proxies.Regions = previewRegionFacets(groups[0].Nodes)
	snap.Proxies.Chain = previewChain(groups, "🚀 代理")
	snap.Proxies.ActiveDelay = snap.Proxies.Chain.Terminal.Delay
	snap.Proxies.ActiveAvailable = snap.Proxies.Chain.Terminal.Available
	snap.Proxies.Total, snap.Proxies.Online = previewTotals(nodes)
}

// previewNested 把一个组写成另一个组的成员。
func previewNested(name, typ string) app.NodeView {
	return app.NodeView{Name: name, GroupType: typ, Available: true}
}

// previewGroup 用成员构造策略组，并按完整成员列表计算概览统计。
func previewGroup(name, typ string, selectable bool, nodes []app.NodeView) app.GroupView {
	return app.GroupView{
		Name: name, Type: typ, Nodes: nodes, Selectable: selectable,
		Stats: previewStats(nodes),
	}
}

// concatNodes 顺次拼接多段成员。
func concatNodes(parts ...[]app.NodeView) []app.NodeView {
	var out []app.NodeView
	for _, part := range parts {
		out = append(out, part...)
	}
	return out
}

// previewStats 与 app 的组概览口径一致：可用数、未测数、需关注数与平均延时。
func previewStats(nodes []app.NodeView) app.GroupStats {
	stats := app.GroupStats{Total: len(nodes)}
	sum, tested := 0, 0
	for _, n := range nodes {
		if n.Available {
			stats.Available++
		}
		if n.Available && n.Delay == 0 {
			stats.Untested++
		}
		if !n.Available || n.Delay > 300 {
			stats.Attention++
		}
		if n.Available && n.Delay > 0 {
			sum += n.Delay
			tested++
		}
	}
	if tested > 0 {
		stats.AverageDelay = sum / tested
	}
	return stats
}

// previewRegionFacets 统计一个组的地区分布，按节点数降序，供地区筛选条使用。
func previewRegionFacets(nodes []app.NodeView) []app.RegionFacet {
	index := map[string]int{}
	var out []app.RegionFacet
	for _, n := range nodes {
		if n.GroupType != "" {
			continue
		}
		key := n.Region.Label
		if i, ok := index[key]; ok {
			out[i].Count++
			continue
		}
		index[key] = len(out)
		out = append(out, app.RegionFacet{
			Code: n.Region.Code, Label: n.Region.Label, Flag: n.Region.Flag, Count: 1,
		})
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Count > out[j].Count })
	return out
}

// previewChain 沿每个组的当前成员向下解析，得到活动组到具体节点的链路。
func previewChain(groups []app.GroupView, active string) app.ChainView {
	byName := make(map[string]app.GroupView, len(groups))
	for _, g := range groups {
		byName[g.Name] = g
	}
	var chain app.ChainView
	name := active
	for depth := 0; depth < 8; depth++ {
		g, ok := byName[name]
		if !ok {
			break
		}
		chain.Steps = append(chain.Steps, app.ChainStep{
			Name: g.Name, Kind: app.ChainStepGroup, Available: true,
		})
		chain.Depth++
		node, ok := previewMember(g, g.Now)
		if !ok {
			return chain
		}
		if node.GroupType == "" {
			chain.Steps = append(chain.Steps, app.ChainStep{
				Name: node.Name, Kind: app.ChainStepNode,
				Delay: node.Delay, Available: node.Available,
			})
			chain.Terminal = node
			return chain
		}
		name = node.Name
	}
	chain.Truncated = true
	return chain
}

// previewMember 返回组里指定名字的成员。
func previewMember(g app.GroupView, name string) (app.NodeView, bool) {
	for _, n := range g.Nodes {
		if n.Name == name {
			return n, true
		}
	}
	return app.NodeView{}, false
}

// previewTotals 统计唯一节点的总数与可用数，与「全部测速」的去重口径一致。
func previewTotals(nodes []app.NodeView) (total, online int) {
	seen := map[string]bool{}
	for _, n := range nodes {
		if _, ok := seen[n.Name]; ok {
			continue
		}
		seen[n.Name] = true
		if n.Available {
			online++
		}
	}
	return len(seen), online
}

// sampleProfiles 填四份配置，覆盖当前项、普通项、本地文件与失败项。
func sampleProfiles(snap *app.Snapshot) {
	snap.Profiles = app.ProfilesVM{
		Current: "a",
		Rows: []app.ProfileRow{
			{
				UID: "a", Name: "Example · 主订阅", Type: "remote", Status: "active",
				IsCurrent: true, UpdatedAt: "3 分钟前", NextUpdate: "23 小时后",
				Usage: app.ProfileUsage{
					Used: "68.4 GB", Total: "200 GB", Expire: "2026-12-30", Has: true,
				},
			},
			{
				UID: "b", Name: "Backup · 备用订阅", Type: "remote", Status: "active",
				UpdatedAt: "昨天 22:10", NextUpdate: "5 小时后",
			},
			{UID: "c", Name: "local-rules.yaml", Type: "local", Status: "active"},
			{
				UID: "d", Name: "Airport · 已过期", Type: "remote", Status: "failed",
				LastError: "订阅返回 403，地址可能已过期。",
				Usage: app.ProfileUsage{
					Used: "18.2 GB", Expire: "2026-02-01", Has: true,
					ExpiringSoon: true, DaysLeft: 2,
				},
			},
		},
	}
}
