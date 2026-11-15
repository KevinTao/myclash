package main

import (
	"log"
	"path/filepath"

	mygoui "github.com/egoist/mygo/ui"

	"github.com/myclash/myclash/internal/ui/theme"
	"github.com/myclash/myclash/internal/ui/widget"
)

// connectionRow 是连接表的一行展示数据。
type connectionRow struct {
	host, process, rule, rate string
}

// ruleRow 是规则表的一行展示数据。
type ruleRow struct {
	kind, payload, target string
}

// tablesDemo 保存两张表各自的滚动状态，视图每帧重建时位置不丢。
type tablesDemo struct {
	connections mygoui.ListState
	rules       mygoui.ListState
}

// renderTables 渲染连接表与规则表的浅色或深色走查图。
func renderTables(out string, dark bool, width, height int) {
	name := "tables.png"
	mode := theme.ModeLight
	if dark {
		name, mode = "tables-dark.png", theme.ModeDark
	}
	demo := &tablesDemo{}
	tt := mygoui.NewTester(demo.view(mode), width, height)
	tt.SetDark(dark)
	// 真实窗口用系统材质透出桌面；预览用壁纸模拟这一层，玻璃才有可折射的内容。
	tt.SetVibrancy(true)

	path := filepath.Join(out, name)
	if err := writePNG(path, tt.Image()); err != nil {
		log.Fatalf("写出 %s: %v", path, err)
	}
	log.Printf("已渲染 %s", path)
}

// view 把连接表与规则表上下排布，作为表格组件的设计走查页。
func (d *tablesDemo) view(mode string) func(c *mygoui.Context) {
	return func(c *mygoui.Context) {
		theme.Apply(c, mode)
		p := theme.PaletteFor(c)

		root := mygoui.Column(c).Fill()
		root.Draw(previewWallpaper(p))
		root.Children(func() {
			tablesToolbar(c, p)
			mygoui.Box(c).Height(1).Background(p.Separator)
			mygoui.Column(c).
				Grow(1).
				Background(p.Content).
				Padding(theme.PagePaddingY, theme.PagePaddingX, theme.PagePaddingBottom).
				Children(func() {
					widget.SectionTitle(c, p, "连接 · 活动 8 条")
					mygoui.Column(c).Height(286).Children(func() {
						d.connectionTable(c, p)
					})
					mygoui.Box(c).Height(theme.SpaceM)
					widget.SectionTitle(c, p, "规则 · 生效 12 条")
					d.ruleTable(c, p)
				})
		})
	}
}

// previewWallpaper 复刻设计稿的彩色壁纸，只在预览里用：真实窗口由系统
// 材质透出桌面，玻璃才有可模糊、折射的内容。颜色全部取自色板。
func previewWallpaper(p theme.Palette) func(*mygoui.Painter, mygoui.Rect) {
	base := theme.LightPalette().Window
	if p.Dark {
		base = theme.DarkPalette().Window
	}
	return func(pt *mygoui.Painter, r mygoui.Rect) {
		pt.Fill(r, base, 0)
		glows := []struct {
			x, y, radius float32
			c            mygoui.Color
		}{
			{0.12, 0.18, 780, p.Blue},
			{0.86, 0.14, 760, p.Purple},
			{0.74, 0.82, 780, p.Orange},
			{0.22, 0.88, 720, p.Blue},
		}
		for _, g := range glows {
			pt.FillRadialGradient(r, mygoui.RadialGradient{
				Center: mygoui.Point{X: g.x, Y: g.y},
				Radius: g.radius,
				Stops: []mygoui.GradientStop{
					{Color: g.c.Alpha(0.55), At: 0},
					{Color: mygoui.Transparent, At: 1},
				},
			}, 0)
		}
	}
}

// tablesToolbar 模拟页面工具条，让表格处在真实的内容区留白里。
func tablesToolbar(c *mygoui.Context, p theme.Palette) {
	mygoui.Row(c).
		Height(theme.ToolbarHeight).
		Padding(0, theme.SpaceXL).
		Gap(theme.SpaceM).
		AlignItems(mygoui.Center).
		Background(p.Toolbar).
		Children(func() {
			mygoui.Text(c, "组件 · 表格").
				FontSize(theme.TextRow).
				FontWeight(600).
				LetterSpacing(-0.065).
				TextColor(p.TextMuted).
				SingleLine()
			mygoui.Spacer(c)
			widget.Pill(c, p, "List / Table", p.TextMuted, p.Fill, mygoui.Transparent)
		})
}

// connectionTable 按设计稿的四列绘制连接表。
func (d *tablesDemo) connectionTable(c *mygoui.Context, p theme.Palette) {
	rows := demoConnections
	widget.Table(c, p, &d.connections, widget.TableOptions{
		Columns: []widget.TableColumn{
			{Title: "目标"},
			{Title: "进程", Width: 115},
			{Title: "规则", Width: 115},
			{Title: "速率", Width: 92, Align: mygoui.End},
		},
		Rows:        len(rows),
		AccessLabel: "活动连接",
		Key:         func(row int) any { return rows[row].host },
		Label:       func(row int) string { return rows[row].host },
		Cell: func(row, col int) {
			r := rows[row]
			switch col {
			case 0:
				widget.TableText(c, p, r.host)
			case 1:
				widget.TableMuted(c, p, r.process)
			case 2:
				widget.TableMuted(c, p, r.rule)
			case 3:
				widget.TableNumber(c, p, r.rate)
			}
		},
		OnActivate: func(int) {},
	})
}

// ruleTable 按设计稿的三列绘制规则表，类型列用等宽标签。
func (d *tablesDemo) ruleTable(c *mygoui.Context, p theme.Palette) {
	rows := demoRules
	widget.Table(c, p, &d.rules, widget.TableOptions{
		Columns: []widget.TableColumn{
			{Title: "类型", Width: 170},
			{Title: "匹配内容"},
			{Title: "策略", Width: 120},
		},
		Rows:        len(rows),
		AccessLabel: "生效规则",
		Key:         func(row int) any { return rows[row].kind + "|" + rows[row].payload },
		Label:       func(row int) string { return rows[row].kind + " " + rows[row].payload },
		Cell: func(row, col int) {
			r := rows[row]
			switch col {
			case 0:
				widget.TableBadge(c, p, r.kind)
			case 1:
				widget.TableMono(c, p, r.payload)
			case 2:
				widget.TableMuted(c, p, r.target)
			}
		},
		OnActivate: func(int) {},
	})
}

// demoConnections 覆盖长域名、短域名、不同进程与上下行速率。
var demoConnections = []connectionRow{
	{"rr1---sn-3c27sn7s.googlevideo.com", "Chrome", "节点选择", "↓ 3.8 MB/s"},
	{"www.youtube.com", "Chrome", "节点选择", "↓ 1.2 MB/s"},
	{"api.github.com", "git", "节点选择", "↑ 84 KB/s"},
	{"chat.openai.com", "Safari", "节点选择", "↓ 210 KB/s"},
	{"cdn.jsdelivr.net", "Safari", "节点选择", "↓ 640 KB/s"},
	{"update.telemetry.local", "System", "DIRECT", "↓ 12 KB/s"},
	{"time.apple.com", "ntpd", "DIRECT", "↑ 2 KB/s"},
	{"192.168.1.24:8080", "Docker", "局域网直连", "↑ 1.4 MB/s"},
}

// demoRules 按设计稿的顺序覆盖常见规则类型。
var demoRules = []ruleRow{
	{"DOMAIN-SUFFIX", "openai.com", "节点选择"},
	{"DOMAIN-SUFFIX", "youtube.com", "节点选择"},
	{"DOMAIN-KEYWORD", "github", "节点选择"},
	{"DOMAIN-REGEX", "^ads?[0-9]*\\.example\\.com$", "REJECT"},
	{"IP-CIDR", "192.168.0.0/16", "DIRECT"},
	{"IP-CIDR6", "fc00::/7", "DIRECT"},
	{"GEOIP", "CN", "DIRECT"},
	{"GEOSITE", "netflix", "国外媒体"},
	{"PROCESS-NAME", "Telegram", "节点选择"},
	{"NETWORK", "udp", "节点选择"},
	{"SRC-PORT", "6881", "DIRECT"},
	{"MATCH", "—", "节点选择"},
}
