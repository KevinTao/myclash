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
)

// main 按参数渲染一页并写出 PNG。
func main() {
	out := flag.String("out", ".", "输出目录")
	page := flag.String("page", "proxies", "页面：home / proxies")
	dark := flag.Bool("dark", false, "渲染深色方案")
	width := flag.Int("width", 1180, "窗口宽度")
	height := flag.Int("height", 760, "窗口高度")
	flag.Parse()

	snap := sampleSnapshot()
	snap.Verge.ThemeMode = "light"
	if *dark {
		snap.Verge.ThemeMode = "dark"
	}

	shell := appui.New(app.NewWithState(snap))
	tt := mygoui.NewTester(shell.View, *width, *height)
	tt.SetDark(*dark)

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
		return "首页"
	default:
		return "代理"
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
	snap.Sysproxy = app.SysproxyView{Enabled: true, Host: "127.0.0.1", Port: 7897}

	groups := []app.GroupView{
		{Name: "🚀 节点选择", Now: "🇭🇰 香港 01 · IPLC", Nodes: []app.NodeView{
			{Name: "🇭🇰 香港 01 · IPLC", Delay: 42, Available: true},
			{Name: "🇯🇵 日本 03 · IEPL", Delay: 78, Available: true},
			{Name: "🇸🇬 新加坡 02", Delay: 126, Available: true},
			{Name: "🇺🇸 美国 05 · 流媒体", Delay: 268, Available: true},
			{Name: "🇩🇪 德国 01", Delay: 0, Available: false},
		}},
		{Name: "♻️ 自动选择", Now: "🇭🇰 香港 01 · IPLC", Nodes: []app.NodeView{
			{Name: "🇭🇰 香港 01 · IPLC", Delay: 42, Available: true},
			{Name: "🇯🇵 日本 03 · IEPL", Delay: 78, Available: true},
		}},
		{Name: "🌍 国外媒体", Now: "🇺🇸 美国 05 · 流媒体", Nodes: []app.NodeView{
			{Name: "🇺🇸 美国 05 · 流媒体", Delay: 268, Available: true},
		}},
	}
	snap.Proxies.Groups = groups
	snap.Proxies.Rows = flatten(groups)

	return snap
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
