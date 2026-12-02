package ui

import (
	"strings"
	"testing"

	mygoui "github.com/egoist/mygo/ui"

	"github.com/myclash/myclash/internal/app"
	"github.com/myclash/myclash/locales"
)

// newTesterFor 在指定窗口尺寸下运行外壳视图，供窄窗口用例复用。
func newTesterFor(t *testing.T, shell *Shell, width, height int) *mygoui.Tester {
	t.Helper()
	return mygoui.NewTester(shell.View, width, height)
}

func TestHomePage_ShowsFourCardsAndStatusBar(t *testing.T) {
	snap := layoutSnapshot()
	tt := newTester(t, snap)

	for _, want := range []string{
		"代理控制",
		"系统信息",
		"CPU 占用",
		"GPU 占用",
		"内存占用",
		"系统版本",
		"内核版本",
		"接管方式",
		"关闭",
		locales.SysproxyModeSystem(),
		locales.TunLabel(),
		"分流模式",
		locales.TrayModeRule(),
		locales.TrayModeGlobal(),
		locales.TrayModeDirect(),
		"代理组：🚀 节点选择",
		"🇭🇰 香港 01 · IPLC",
		"42 ms",
		"测速",
		"切换节点",
		"当前订阅",
		locales.HomeImportAction(),
		"Airport · 主订阅",
		"更新",
		locales.TrafficDown(),
		"8.61 MB/s",
		locales.TrafficUp(),
		"1.24 MB/s",
		locales.HomeVolumeTitle(),
		locales.HomeSessionDown(),
		"1.2 GB",
		locales.HomeSessionUp(),
		"340 MB",
		"18",
		locales.HomeActiveConnectionsSuffix(),
		"180 MB " + locales.HomePerMinute(),
		"网络诊断",
		"重新检测",
		"公网出口 IP",
		"归属地",
		"站点连通性",
		"GitHub",
		"Google",
		"YouTube",
		"Netflix",
		locales.CoreReady() + " · Mihomo",
		"混合端口 7890",
	} {
		if !tt.HasText(want) {
			t.Fatalf("缺少 %q；当前文本 %q", want, tt.Texts())
		}
	}
}

func TestHomePage_ImportEntryOpensDialog(t *testing.T) {
	tt := newTester(t, layoutSnapshot())

	if err := tt.Click(locales.HomeImportAction()); err != nil {
		t.Fatalf("点击导入入口: %v", err)
	}
	if !tt.HasText(locales.ImportDialogTitle()) {
		t.Fatalf("导入对话框未打开；当前文本 %q", tt.Texts())
	}
}

func TestHomePage_NodePopoverSelectsNode(t *testing.T) {
	snap := layoutSnapshot()
	shell := New(app.NewWithState(snap))
	tt := newTesterFor(t, shell, 1180, 760)

	if err := tt.Click("切换节点"); err != nil {
		t.Fatalf("展开节点浮层: %v", err)
	}
	if !tt.HasText("选择节点") {
		t.Fatalf("节点浮层未展开；当前文本 %q", tt.Texts())
	}
	if err := tt.Click("🇯🇵 东京 01"); err != nil {
		t.Fatalf("选择节点: %v", err)
	}
	if shell.homePendingNode != "🇯🇵 东京 01" {
		t.Fatalf("待确认节点 = %q", shell.homePendingNode)
	}
	if shell.homeNodePopoverOpen {
		t.Fatal("选择节点后应关闭浮层")
	}
	if !tt.HasText("🇯🇵 东京 01") {
		t.Fatalf("节点字段未显示新选择；当前文本 %q", tt.Texts())
	}
}

func TestHomePage_AutoGroupNodeIsReadOnly(t *testing.T) {
	snap := layoutSnapshot()
	shell := New(app.NewWithState(snap))
	shell.homeGroup = "♻️ 自动选择"
	tt := newTesterFor(t, shell, 1180, 760)

	if err := tt.Click("切换节点"); err != nil {
		t.Fatalf("展开节点浮层: %v", err)
	}
	// 只读组的选项被禁用；点击不改变待确认节点。
	_ = tt.Click("🇯🇵 东京 02")
	if shell.homePendingNode != "" {
		t.Fatalf("自动组不应提交节点选择，得到 %q", shell.homePendingNode)
	}
}

func TestHomePage_LongProfileNameFits(t *testing.T) {
	snap := layoutSnapshot()
	snap.Home.Profile.Name = strings.Repeat("很长的机场订阅名称", 12)

	shell := New(app.NewWithState(snap))
	tt := newTesterFor(t, shell, 900, 600)

	r, ok := tt.Find(snap.Home.Profile.Name)
	if !ok {
		return
	}
	if r.X < 0 || r.X+r.W > 900 {
		t.Fatalf("订阅名超出窗口：%+v", r)
	}
}

func TestHomePage_ConnectedDashboardKeepsChartDocked(t *testing.T) {
	snap := layoutSnapshot()
	snap.NetDiag.HasLocalGeo = true
	snap.NetDiag.LocalLat, snap.NetDiag.LocalLon = 31.23, 121.47
	snap.NetDiag.PublicIP = "2001:db8:ab12:3412:1234:5678:9abc:def0"
	snap.NetDiag.Location = "日本东京都千代田区"
	snap.Home.Profile.Usage = app.ProfileUsage{
		HasQuota: true, Used: "42.5 GiB", Total: "200 GiB", Remaining: "157.5 GiB",
		Fraction: 0.213, Expire: "2026-12-13", ExpiringSoon: true, DaysLeft: 1,
	}
	chartLabel := locales.HomeVolumeChartSummary()
	titles := []string{"系统信息", "当前订阅", "网络诊断"}
	statusLabel := locales.CoreReady() + " · Mihomo"
	for _, size := range [][2]int{{1180, 760}, {900, 600}, {760, 640}} {
		width, height := size[0], size[1]
		shell := New(app.NewWithState(snap))
		tt := newTesterFor(t, shell, width, height)
		checkLayout(t, tt, float32(width), float32(height), []string{
			"代理控制", "分流模式", "切换节点", "内核版本", "21%", "复制公网 IP", "Netflix",
			locales.HomeVolumeTitle(), chartLabel, statusLabel,
		})
		plot, _ := tt.Find(chartLabel)
		status, _ := tt.Find(statusLabel)
		if gutter := status.Y - plot.Y - plot.H; plot.H <= 0 || gutter < 0 || gutter > 45 {
			t.Fatalf("%v 图表未贴靠状态栏上方，图表 %+v，状态栏 %+v", size, plot, status)
		}
		first, _ := tt.Find(titles[0])
		for _, title := range titles[1:] {
			box, ok := tt.Find(title)
			if !ok || box.Y != first.Y {
				t.Errorf("%v %q 与系统信息标题未对齐：%+v / %+v", size, title, first, box)
			}
		}
		tt.Scroll(float32(width)/2, first.Y+40, 0, 450)
		if now, _ := tt.Find(chartLabel); now != plot {
			t.Errorf("%v 滚轮移动了图表：%+v -> %+v", size, plot, now)
		}
		if now, _ := tt.Find(titles[0]); now != first {
			t.Errorf("%v 滚轮移动了首页卡片：%+v -> %+v", size, first, now)
		}
	}
}

func TestHomePage_WaitsWithoutTraffic(t *testing.T) {
	snap := layoutSnapshot()
	snap.Traffic = app.TrafficView{}
	tt := newTester(t, snap)

	if !tt.HasText(locales.HomeVolumeWaiting()) {
		t.Fatalf("缺少空态 %q；当前文本 %q", locales.HomeVolumeWaiting(), tt.Texts())
	}
	if !tt.HasText("0.0 B/s") {
		t.Fatalf("没有流量时汽车码表应显示 0.0 B/s；当前文本 %q", tt.Texts())
	}
}

func TestHomePage_DisconnectedHidesSpeedometerAndVolume(t *testing.T) {
	snap := layoutSnapshot()
	snap.Sysproxy.Enabled = false
	snap.System.Tun.Enabled = false
	snap.System.Tun.Active = false
	tt := newTester(t, snap)

	for _, want := range []string{"代理控制", "当前订阅", "网络诊断"} {
		if !tt.HasText(want) {
			t.Fatalf("未连接时应展示 %q；当前文本 %q", want, tt.Texts())
		}
	}
	for _, hidden := range []string{locales.HomeVolumeTitle(), "8.61 MB/s", "1.24 MB/s"} {
		if tt.HasText(hidden) {
			t.Fatalf("未连接时应隐藏 %q；当前文本 %q", hidden, tt.Texts())
		}
	}
}

func TestHomePage_NetDiagShowsIPAndSites(t *testing.T) {
	snap := layoutSnapshot()
	snap.NetDiag = app.NetDiagView{
		PublicIP:  "203.0.113.42",
		Location:  "中国香港",
		CheckedAt: "14:30",
		Sites: []app.NetDiagSite{
			{Name: "GitHub", Status: app.NetDiagReachable, DelayMs: 86},
			{Name: "Google", Status: app.NetDiagReachable, DelayMs: 94},
			{Name: "YouTube", Status: app.NetDiagReachable, DelayMs: 112},
			{Name: "Netflix", Status: app.NetDiagTimeout},
		},
	}
	tt := newTester(t, snap)

	for _, want := range []string{
		"203.0.113.42",
		"中国香港",
		"14:30 检测",
		"可达",
		"86 ms",
		"94 ms",
		"112 ms",
		"超时",
	} {
		if !tt.HasText(want) {
			t.Fatalf("网络诊断卡片缺少 %q；当前文本 %q", want, tt.Texts())
		}
	}
}

func TestHomePage_ModeFailureClearsPendingAndShowsBadge(t *testing.T) {
	snap := layoutSnapshot()
	snap.Run.Mode = "rule"
	snap.Run.ModeError = "replace core timeout"
	snap.Run.ModeRejectSeq = 1
	shell := New(app.NewWithState(snap))
	shell.pendingMode = "global"

	tt := newTesterFor(t, shell, 1180, 760)
	if shell.pendingMode != "" {
		t.Fatalf("模式切换失败后应清空 pendingMode，得到 %q", shell.pendingMode)
	}
	if shell.modeIndex != 0 {
		t.Fatalf("模式切换失败后应回弹到 rule(0)，得到 %d", shell.modeIndex)
	}
	if !tt.HasText("切换失败") {
		t.Fatalf("缺少模式切换失败徽标；当前文本 %q", tt.Texts())
	}
}
