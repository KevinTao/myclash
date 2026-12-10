package ui

import (
	"strings"
	"testing"
	"time"

	mygoui "github.com/egoist/mygo/ui"

	"github.com/myclash/myclash/internal/app"
	"github.com/myclash/myclash/internal/ui/theme"
	"github.com/myclash/myclash/locales"
)

// newTesterFor 在指定窗口尺寸下运行外壳视图，供窄窗口用例复用。
func newTesterFor(t *testing.T, shell *Shell, width, height int) *mygoui.Tester {
	t.Helper()
	return mygoui.NewTester(shell.View, width, height)
}

func TestHomePage_ConnectedControlsStopRequestingIdleFrames(t *testing.T) {
	shell := New(app.NewWithState(layoutSnapshot()))
	tt := mygoui.NewTester(shell.View, 1180, 760)
	tt.Advance(time.Second)
	// 无头外壳使用静态底图；这里隔离检查首页控件是否自行维持重绘循环。
	if tt.FramePending() {
		t.Fatal("已连接的首页控件在空闲时仍持续请求帧")
	}

	for _, path := range []string{"/proxies", "/"} {
		shell.Navigate(path)
		tt.Frame()
		tt.Advance(time.Second)
		if tt.FramePending() {
			t.Fatalf("切换到 %q 结束后仍持续请求帧", path)
		}
	}
}

func TestHomePage_TrafficSampleUpdatesGaugeWithoutRequestingMoreFrames(t *testing.T) {
	snap := layoutSnapshot()
	shell := New(app.NewWithState(snap))
	tt := mygoui.NewTester(func(c *mygoui.Context) {
		shell.homeSpeedometerCard(c, snap, theme.GlassPalette(theme.DarkPalette())).Width(316)
	}, 360, 180)
	tt.Advance(time.Second)

	snap.Traffic.Down = 52000
	snap.Traffic.DownValue, snap.Traffic.DownUnit = "52.0", "KB/s"
	tt.Frame()
	if !tt.HasText(locales.TrafficDown() + " 52.0 KB/s") {
		t.Fatal("新的流量采样未显示到下载仪表盘")
	}
	if tt.FramePending() {
		t.Fatal("流量采样引发了后续动画帧")
	}
}

func TestHomePage_DashboardVisibilityFollowsRouteAndFocus(t *testing.T) {
	a := app.NewWithState(layoutSnapshot())
	shell := New(a)
	tt := mygoui.NewTester(shell.View, 1180, 760)
	tt.Advance(time.Second)
	if !a.IsDashboardVisible() {
		t.Fatal("聚焦在已连接首页时应开启仪表盘可见标志")
	}

	// 切到代理页后，仪表盘不再显示，应关闭主窗口流量重绘标志。
	shell.Navigate("/proxies")
	tt.Frame()
	if a.IsDashboardVisible() {
		t.Fatal("离开首页后应关闭仪表盘可见标志")
	}

	// 回到首页后恢复开启。
	shell.Navigate("/")
	tt.Frame()
	if !a.IsDashboardVisible() {
		t.Fatal("返回首页后应恢复仪表盘可见标志")
	}

	// 窗口失焦后应关闭仪表盘可见标志。
	tt.SetWindowActive(false)
	tt.Frame()
	if a.IsDashboardVisible() {
		t.Fatal("窗口失焦后应关闭仪表盘可见标志")
	}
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
		"切换节点",
		"当前订阅",
		locales.HomeImportAction(),
		"Airport · 主订阅",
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
	if btn, ok := tt.AccessByRole(mygoui.RoleButton, locales.ProxiesTestGroup()); !ok ||
		btn.Disabled || btn.Bounds.W != btn.Bounds.H {
		t.Fatalf("首页应有可操作的测速图标按钮：%+v", btn)
	}
	for _, name := range []string{"更新订阅", "重新检测"} {
		if btn, ok := tt.AccessByRole(mygoui.RoleButton, name); !ok || btn.Bounds.W != btn.Bounds.H {
			t.Fatalf("首页 %q 应为圆形图标按钮：%+v", name, btn)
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
	group := snap.Proxies.Groups[0].Name
	snap.Proxies.Groups[0].Selectable = true
	shell := New(app.NewWithState(snap))
	cli := &uiSelectClient{}
	shell.app.SetKernel(&uiFakeEngine{}, cli, 7897)
	tt := newTesterFor(t, shell, 1180, 760)

	if err := tt.Click("切换节点"); err != nil {
		t.Fatalf("展开节点浮层: %v", err)
	}
	tt.Advance(time.Second)
	if _, ok := tt.AccessByRole(mygoui.RolePopup, "选择节点"); !ok {
		t.Fatalf("节点浮层未展开；当前文本 %q", tt.Texts())
	}
	if trigger, ok := tt.AccessByRole(mygoui.RoleButton, locales.HomeNodeSelect()); !ok || !trigger.Expanded {
		t.Fatalf("切换节点按钮应报告展开状态：%+v", trigger)
	}
	if err := tt.Click("🇯🇵 东京 01"); err != nil {
		t.Fatalf("选择节点: %v", err)
	}
	if calls := waitSelectCalls(t, cli, 1); calls[0] != [2]string{group, "🇯🇵 东京 01"} {
		t.Fatalf("选择节点应提交到当前组，得到 %+v", calls)
	}
	if shell.homeNodePopoverOpen {
		t.Fatal("选择节点后应关闭浮层")
	}
	tt.Advance(500 * time.Millisecond)
	if _, ok := tt.AccessByRole(mygoui.RolePopup, "选择节点"); ok {
		t.Fatal("收拢动画结束后浮层应从可访问性树中移除")
	}
	if !tt.HasText("🇯🇵 东京 01") {
		t.Fatalf("节点字段未显示新选择；当前文本 %q", tt.Texts())
	}
}

func TestHomePage_NodePopoverSwitchesGroupAndSelectsItsNode(t *testing.T) {
	snap := layoutSnapshot()
	target := app.GroupView{Name: "游戏", Type: "Selector", Selectable: true, Now: "新加坡 游戏", Nodes: []app.NodeView{
		{Name: "新加坡 游戏", Available: true},
		{Name: "东京 游戏", Available: true},
	}}
	snap.Proxies.Groups = append(snap.Proxies.Groups, app.GroupView{Name: "空组", Type: "Selector"}, target)
	shell := New(app.NewWithState(snap))
	cli := &uiSelectClient{}
	shell.app.SetKernel(&uiFakeEngine{}, cli, 7897)
	shell.app.SetProxyScope("all")
	shell.app.SetProxyQuery("无匹配节点")
	shell.app.FlushForTest()
	if got := shell.app.Snapshot().Proxies.Groups[len(snap.Proxies.Groups)-1].Nodes; len(got) > 0 {
		t.Fatalf("代理页筛选应隐藏目标组节点，得到 %+v", got)
	}
	tt := newTesterFor(t, shell, 900, 600)
	tt.SetPreferences(mygoui.Preferences{ReduceMotion: true})

	if err := tt.Click("切换节点"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click(locales.QuickPanelSearchNodes()); err != nil {
		t.Fatal(err)
	}
	tt.Type("香港")
	for _, name := range []string{"空组", target.Name} {
		if err := tt.Click(locales.HomeGroupSelect()); err != nil {
			t.Fatal(err)
		}
		if err := tt.Click(name); err != nil {
			t.Fatal(err)
		}
		if shell.homeGroup != name || !shell.homeNodePopoverOpen || shell.homeNodeSearch != "" {
			t.Fatalf("切组后应继续显示节点浮层，策略组=%q，打开=%v，搜索=%q", shell.homeGroup, shell.homeNodePopoverOpen, shell.homeNodeSearch)
		}
		if name == "空组" && !tt.HasText(locales.ProxiesGroupEmpty()) {
			t.Fatalf("空组缺少提示：%q", tt.Texts())
		}
	}
	if got := cli.selected(); len(got) != 0 {
		t.Fatalf("浏览策略组时不应提交节点切换，得到 %+v", got)
	}
	if !tt.HasText("代理组："+target.Name) || !tt.HasText(target.Now) || tt.HasText("🇯🇵 东京 01") {
		t.Fatalf("首页和列表应立即更新为目标组，当前文本 %q", tt.Texts())
	}
	if err := tt.Click("东京 游戏"); err != nil {
		t.Fatal(err)
	}
	if calls := waitSelectCalls(t, cli, 1); calls[0] != [2]string{target.Name, "东京 游戏"} {
		t.Fatalf("选节点应提交到目标组，得到 %+v", calls)
	}
}

func TestHomePage_AutoGroupNodeIsReadOnly(t *testing.T) {
	snap := layoutSnapshot()
	shell := New(app.NewWithState(snap))
	tt := newTesterFor(t, shell, 1180, 760)
	tt.SetPreferences(mygoui.Preferences{ReduceMotion: true})

	if err := tt.Click("切换节点"); err != nil {
		t.Fatalf("展开节点浮层: %v", err)
	}
	if err := tt.Click(locales.HomeGroupSelect()); err != nil {
		t.Fatal(err)
	}
	tt.Key(0, mygoui.KeyEscape)
	if !shell.homeNodePopoverOpen {
		t.Fatal("Escape 应先关闭分组下拉，保留节点浮层")
	}
	if err := tt.Click(locales.HomeGroupSelect()); err != nil {
		t.Fatal(err)
	}
	tt.Key(0, mygoui.KeyDown)
	tt.Key(0, mygoui.KeyEnter)
	if shell.homeGroup != "♻️ 自动选择" || !tt.HasText(locales.HomeAutoGroupNote()) {
		t.Fatalf("键盘切组后应展示自动组和只读说明，策略组=%q，文本=%q", shell.homeGroup, tt.Texts())
	}
	// 只读组的选项被禁用；点击不改变待确认节点。
	_ = tt.Click("🇯🇵 东京 02")
	if shell.homePendingNode != "" {
		t.Fatalf("自动组不应提交节点选择，得到 %q", shell.homePendingNode)
	}
	tt.Key(0, mygoui.KeyEscape)
	if shell.homeNodePopoverOpen || tt.HasText(locales.HomeAutoGroupNote()) {
		t.Fatal("减少动态效果时 Escape 应立即收起节点浮层")
	}
}

func TestHomePage_NodePopoverTestsNodesWithoutSelecting(t *testing.T) {
	snap := layoutSnapshot()
	group := &snap.Proxies.Groups[0]
	group.Nodes = group.Nodes[:2]
	group.Selectable = true
	first, second := group.Nodes[0].Name, group.Nodes[1].Name
	shell := New(app.NewWithState(snap))
	cli := &uiDelayClient{calls: make(map[string]int), delays: map[string]int{first: 38, second: 71}}
	shell.app.SetKernel(&uiFakeEngine{}, cli, 7897)
	tt := newTesterFor(t, shell, 900, 600)
	tt.SetPreferences(mygoui.Preferences{ReduceMotion: true})
	if err := tt.Click("切换节点"); err != nil {
		t.Fatal(err)
	}

	node, nodeOK := tt.AccessByRole(mygoui.RoleButton, second)
	button, testOK := tt.AccessByRole(mygoui.RoleButton, locales.ProxiesTestNode()+" · "+second)
	if !nodeOK || !testOK || button.Disabled || node.Bounds.H != compactNodeRowHeight ||
		node.Bounds.Y != button.Bounds.Y || node.Bounds.X+node.Bounds.W > button.Bounds.X {
		t.Fatalf("紧凑节点行应有独立的选择和测速区域，选择 %+v，测速 %+v", node, button)
	}
	tt.ClickAt(button.Bounds.X+button.Bounds.W/2, button.Bounds.Y+button.Bounds.H/2)
	waitForApp(t, shell.app, func(s app.Snapshot) bool { return s.Proxies.AllGroups[0].Nodes[1].Delay == 71 })
	tt.Frame()
	if !tt.HasText(locales.HomeDelayMs(71)) || !shell.homeNodePopoverOpen {
		t.Fatalf("单节点测速应在浮层内显示结果，文本 %q", tt.Texts())
	}
	if err := tt.Click(locales.HomeTestGroup()); err != nil {
		t.Fatal(err)
	}
	waitForApp(t, shell.app, func(s app.Snapshot) bool { return s.Proxies.AllGroups[0].Nodes[0].Delay == 38 })
	tt.Frame()
	if snap := shell.app.Snapshot(); snap.Proxies.AllGroups[0].Now != first || snap.Proxies.Selection.Node != "" || !shell.homeNodePopoverOpen {
		t.Fatal("测速应在所查看的组内执行，保持节点浮层和当前出口")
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
	alignedRows := [][2]string{
		{"系统信息", "当前订阅"},
		{"系统信息", "网络诊断"},
		{"系统版本", "公网出口 IP"},
		{"内核版本", "归属地"},
		{"进程资源", "站点连通性"},
	}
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
		for _, row := range alignedRows {
			left, leftOK := tt.Find(row[0])
			right, rightOK := tt.Find(row[1])
			if !leftOK || !rightOK || left.Y != right.Y {
				t.Errorf("%v %q 与 %q 未对齐：%+v / %+v", size, row[0], row[1], left, right)
			}
		}
		first, _ := tt.Find("系统信息")
		tt.Scroll(float32(width)/2, first.Y+40, 0, 450)
		if now, _ := tt.Find(chartLabel); now != plot {
			t.Errorf("%v 滚轮移动了图表：%+v -> %+v", size, plot, now)
		}
		if now, _ := tt.Find("系统信息"); now != first {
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
			{Name: "YouTube", Status: app.NetDiagReachable, DelayMs: 1490},
			{Name: "Netflix", Status: app.NetDiagTimeout},
		},
	}
	tt := newTester(t, snap)

	for _, want := range []string{
		"203.0.113.42",
		"中国香港",
		"14:30 检测",
		"可达",
		"较慢",
		"86 ms",
		"94 ms",
		"1490 ms",
		"超时",
	} {
		if !tt.HasText(want) {
			t.Fatalf("网络诊断卡片缺少 %q；当前文本 %q", want, tt.Texts())
		}
	}
}

func TestHomePage_ConnectedNetDiagShowsFullRowsAndScrolls(t *testing.T) {
	snap := layoutSnapshot()
	snap.NetDiag.Sites = nil
	for i, name := range []string{"GitHub", "Google", "Pinterest", "Gemini", "ChatGPT", "Disney+", "Bilibili", "TikTok", "Example"} {
		snap.NetDiag.Sites = append(snap.NetDiag.Sites, app.NetDiagSite{
			Name: name, Status: app.NetDiagReachable, DelayMs: 801 + i,
		})
	}

	for _, size := range []struct {
		name          string
		width, height int
		lastVisible   string
	}{
		{"default", 1180, 760, "808 ms"},
		{"minimum", 900, 600, "803 ms"},
	} {
		t.Run(size.name, func(t *testing.T) {
			shell := New(app.NewWithState(snap))
			tt := newTesterFor(t, shell, size.width, size.height)
			first, firstOK := tt.Find("801 ms")
			last, lastOK := tt.Find(size.lastVisible)
			if !firstOK || !lastOK {
				t.Fatalf("可见站点行未完整显示：%q", tt.Texts())
			}
			chart, chartOK := tt.Find(locales.HomeVolumeTitle())
			if !chartOK || last.Y+last.H > chart.Y {
				t.Fatalf("站点结果 %+v 与流量图表 %+v 重叠", last, chart)
			}
			tt.Scroll(first.X+first.W/2, first.Y+first.H/2, 0, 450)
			tt.Advance(time.Second)
			tail, tailOK := tt.Find("809 ms")
			if !tailOK || tail.Y < first.Y || tail.Y+tail.H > last.Y+last.H+1 {
				t.Fatalf("滚动后最后一个站点的时延未完整显示：%+v，文本 %q", tail, tt.Texts())
			}
			if after, _ := tt.Find(locales.HomeVolumeTitle()); after != chart {
				t.Fatalf("滚动站点时移动了流量图表：%+v -> %+v", chart, after)
			}
		})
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

func TestHomeStatusBar_ShowsVersionAtBottomRight(t *testing.T) {
	snap := layoutSnapshot()
	snap.Settings.AppVersion = "0.1.0"
	tt := newTester(t, snap)

	statusRect, ok := tt.Find(locales.CoreReady() + " · Mihomo")
	if !ok {
		t.Fatalf("缺少底部状态栏核心状态文本；当前文本 %q", tt.Texts())
	}
	verRect, ok := tt.Find("v0.1.0")
	if !ok {
		t.Fatalf("缺少底部版本号 v0.1.0；当前文本 %q", tt.Texts())
	}
	statusMidY := statusRect.Y + statusRect.H/2
	verMidY := verRect.Y + verRect.H/2
	if diff := verMidY - statusMidY; diff < -1 || diff > 1 {
		t.Fatalf("版本号未与底部状态栏对齐：status=%+v ver=%+v", statusRect, verRect)
	}
	if verRect.X <= 1180/2 || verRect.X+verRect.W > 1180.5 {
		t.Fatalf("版本号未位于右下角：%+v", verRect)
	}

	emptySnap := layoutSnapshot()
	emptySnap.Settings.AppVersion = ""
	ttEmpty := newTester(t, emptySnap)
	if !ttEmpty.HasText("dev") {
		t.Fatalf("空版本号时应回退显示 dev；当前文本 %q", ttEmpty.Texts())
	}
}
