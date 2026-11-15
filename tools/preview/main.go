// Command preview 把界面渲染成 PNG，用于设计走查与截图。
//
// 它用假数据构造 Snapshot，不启动内核，也不打开窗口：
//
//	go run ./tools/preview -out /tmp -page proxies
package main

import (
	"flag"
	"image"
	"image/png"
	"log"
	"os"
	"path/filepath"

	mygoui "github.com/egoist/mygo/ui"

	"github.com/myclash/myclash/internal/app"
	appui "github.com/myclash/myclash/internal/ui"
	"github.com/myclash/myclash/internal/ui/theme"
	"github.com/myclash/myclash/locales"
)

// main 按参数渲染一页并写出 PNG。
func main() {
	out := flag.String("out", ".", "输出目录")
	page := flag.String(
		"page", "proxies",
		"页面：home / proxies / profiles / connections / rules / logs / tables",
	)
	dark := flag.Bool("dark", false, "渲染深色方案")
	width := flag.Int("width", 1180, "窗口宽度")
	height := flag.Int("height", 760, "窗口高度")
	flag.Parse()

	if *page == "tables" {
		renderTables(*out, *dark, *width, *height)
		return
	}

	snap := sampleSnapshot()
	snap.Verge.ThemeMode = "light"
	if *dark {
		snap.Verge.ThemeMode = "dark"
	}

	shell := appui.New(app.NewWithState(snap))
	// 真实窗口用系统材质透出桌面；预览画一张壁纸模拟桌面，再套上窗口材质，
	// 玻璃列表才有可模糊、折射的内容。只影响预览，应用本身不画壁纸。
	view := func(c *mygoui.Context) {
		root := mygoui.Column(c).Fill()
		root.Draw(func(pt *mygoui.Painter, r mygoui.Rect) {
			previewWallpaper(theme.PaletteFor(c))(pt, r)
		})
		root.Children(func() { shell.View(c) })
	}
	tt := mygoui.NewTester(view, *width, *height)
	tt.SetDark(*dark)
	tt.SetVibrancy(true)

	if err := tt.Click(tabLabel(*page)); err != nil {
		log.Fatalf("切换到 %s: %v", *page, err)
	}

	name := *page + ".png"
	if *dark {
		name = *page + "-dark.png"
	}
	path := filepath.Join(*out, name)
	if err := writePNG(path, tt.Image()); err != nil {
		log.Fatalf("写出 %s: %v", path, err)
	}
	log.Printf("已渲染 %s", path)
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
	default:
		return locales.NavProxies()
	}
}

// sampleSnapshot 构造一份接近真实的展示数据。
func sampleSnapshot() app.Snapshot {
	snap := app.DefaultSnapshot()
	snap.Home.Profile = app.ProfileView{
		HasProfile: true, Name: "xb1821.com", UpdatedAt: "2026-11-11 12:09", Usable: true,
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

// sampleProxies 填三个策略组，覆盖选中、未选中与不可用三种行。
func sampleProxies(snap *app.Snapshot) {
	groups := []app.GroupView{
		{Name: "🚀 节点选择", Type: "Selector", Now: "🇭🇰 香港 01 · IPLC", Nodes: []app.NodeView{
			{Name: "🇭🇰 香港 01 · IPLC", Delay: 42, Available: true},
			{Name: "🇭🇰 香港 02 · IPLC", Delay: 48, Available: true},
			{Name: "🇭🇰 香港 03 · BGP", Delay: 58, Available: true},
			{Name: "🇯🇵 东京 01", Delay: 86, Available: true},
			{Name: "🇯🇵 东京 02", Delay: 92, Available: true},
			{Name: "🇯🇵 大阪 01", Delay: 104, Available: true},
			{Name: "🇸🇬 新加坡 01", Delay: 163, Available: true},
			{Name: "🇸🇬 新加坡 02", Delay: 178, Available: true},
			{Name: "🇺🇸 洛杉矶 01", Delay: 186, Available: true},
			{Name: "🇺🇸 洛杉矶 03", Delay: 0, Available: false},
			{Name: "🇩🇪 法兰克福 01", Delay: 248, Available: true},
			{Name: "🇬🇧 伦敦 01", Delay: 0, Available: false},
		}},
		{Name: "♻️ 自动选择", Type: "URLTest", Now: "🇭🇰 香港 01 · IPLC", Nodes: []app.NodeView{
			{Name: "🇭🇰 香港 01 · IPLC", Delay: 42, Available: true},
			{Name: "🇯🇵 日本 03 · IEPL", Delay: 78, Available: true},
		}},
		{Name: "🌍 国外媒体", Type: "Fallback", Now: "🇺🇸 美国 05 · 流媒体", Nodes: []app.NodeView{
			{Name: "🇺🇸 美国 05 · 流媒体", Delay: 268, Available: true},
			{Name: "🚀 节点选择", GroupType: "Selector"},
		}},
	}
	snap.Proxies.Groups = groups
	snap.Proxies.Rows = flatten(groups)
	snap.Proxies.ActiveGroup = "🚀 节点选择"
	snap.Proxies.ActiveNode = "🇭🇰 香港 01 · IPLC"
	snap.Proxies.ActiveDelay = 42
	snap.Proxies.ActiveAvailable = true
	snap.Proxies.AverageDelay = 104
	snap.Proxies.Total = 15
	snap.Proxies.Online = 13
}

// sampleProfiles 填四份配置，覆盖当前项、普通项、本地文件与失败项。
func sampleProfiles(snap *app.Snapshot) {
	snap.Profiles = app.ProfilesVM{
		Current: "a",
		Rows: []app.ProfileRow{
			{
				UID: "a", Name: "xb1821.com", Type: "remote", Status: "active",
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

// flatten 把策略组展开成列表行，与 app 的投影保持一致。
func flatten(groups []app.GroupView) []app.ProxyRow {
	var rows []app.ProxyRow
	for _, g := range groups {
		rows = append(rows, app.ProxyRow{Kind: app.RowGroup, Group: g.Name, Name: g.Name})
		for _, n := range g.Nodes {
			rows = append(rows, app.ProxyRow{
				Kind: app.RowNode, Group: g.Name, Name: n.Name,
				Delay: n.Delay, Available: n.Available, Selected: n.Name == g.Now,
			})
		}
	}
	return rows
}
