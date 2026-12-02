package ui

import (
	"hash/fnv"
	"image"
	"strconv"
	"testing"
	"time"

	mygoui "github.com/egoist/mygo/ui"

	"github.com/myclash/myclash/internal/app"
	"github.com/myclash/myclash/internal/config/verge"
	"github.com/myclash/myclash/locales"
)

// newPopoverTester 用固定快照渲染托盘快捷面板，返回外壳与无窗口测试器。
func newPopoverTester(t *testing.T, snap app.Snapshot) (*Shell, *mygoui.Tester) {
	t.Helper()
	shell := New(app.NewWithState(snap))
	tt := mygoui.NewTester(shell.QuickPanel, QuickPanelWidth, QuickPanelHeight)
	tt.Frame()
	return shell, tt
}

// popoverReadySnapshot 返回内核就绪、有流量与两个策略组的快照。
func popoverReadySnapshot() app.Snapshot {
	snap := app.DefaultSnapshot()
	snap.Run.Phase = app.PhaseReady
	snap.Run.Mode = "rule"
	snap.Verge.GlassStyle = verge.GlassStyleLiquid
	snap.Sysproxy = app.SysproxyView{Enabled: false}
	snap.System.Service = app.ServiceView{Installed: true, Running: true, VersionMatch: true}
	snap.Traffic.Ready = true
	snap.Traffic.DownValue, snap.Traffic.DownUnit = "1.2", "MB/s"
	snap.Traffic.UpValue, snap.Traffic.UpUnit = "180", "KB/s"
	snap.Traffic.Active = 12
	snap.Traffic.Count = 2
	snap.Traffic.DownHistory[0], snap.Traffic.DownHistory[1] = 1024, 2048
	snap.Traffic.UpHistory[0], snap.Traffic.UpHistory[1] = 512, 1024
	snap.Proxies = app.ProxiesView{
		ActiveGroup: "GLOBAL",
		ActiveNode:  "HK 01",
		ActiveDelay: 120,
		Groups: []app.GroupView{
			{Name: "GLOBAL", Type: "Selector", Now: "HK 01", Selectable: true,
				Nodes: []app.NodeView{
					{Name: "HK 01", Delay: 120, Available: true, Region: app.RegionRef{Label: "香港"}},
					{Name: "JP 01", Delay: 80, Available: true},
				}},
			{Name: "Auto", Type: "URLTest", Now: "JP 01", Selectable: false,
				Nodes: []app.NodeView{
					{Name: "US 01", Delay: 200, Available: true},
					{Name: "JP 01", Delay: 80, Available: true},
				}},
		},
	}
	return snap
}

// clickPopoverSwitch 按无障碍名称点击一枚开关，并渲染下一帧。
func clickPopoverSwitch(t *testing.T, tt *mygoui.Tester, name string) {
	t.Helper()
	info, ok := tt.AccessByRole(mygoui.RoleSwitch, name)
	if !ok {
		t.Fatalf("找不到开关 %q；可访问节点 %+v", name, tt.AccessAll())
	}
	tt.ClickAt(info.Bounds.X+info.Bounds.W/2, info.Bounds.Y+info.Bounds.H/2)
	tt.Frame()
}

// waitForApp 等待应用把排队的变更提交进快照。
func waitForApp(t *testing.T, a *app.App, cond func(app.Snapshot) bool) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if cond(a.Snapshot()) {
			return
		}
		time.Sleep(2 * time.Millisecond)
	}
	t.Fatalf("等待快照变更超时：%+v", a.Snapshot())
}

func TestQuickPanel_ForcesDeepSpaceThemeWithoutGlobe(t *testing.T) {
	snap := popoverReadySnapshot()
	shell := New(app.NewWithState(snap))
	dark := false
	tt := mygoui.NewTester(func(c *mygoui.Context) {
		shell.QuickPanel(c)
		dark = c.Theme().Dark
	}, QuickPanelWidth, QuickPanelHeight)
	// 系统处于浅色外观时，面板仍必须应用深空主题。
	tt.SetDark(false)
	tt.Frame()

	if !dark {
		t.Fatal("浅色外观下快捷面板应强制深空主题")
	}
	if !shell.earth.start.IsZero() || shell.earth.values != nil {
		t.Fatalf("快捷面板不应绘制地球：start=%v values=%v", shell.earth.start, shell.earth.values)
	}
	if shell.homeConnectProgress != 0 {
		t.Fatalf("快捷面板不应推进首页连接动画：%v", shell.homeConnectProgress)
	}
}

func TestQuickPanel_ShowsStatusTrafficAndSummary(t *testing.T) {
	_, tt := newPopoverTester(t, popoverReadySnapshot())

	for _, want := range []string{
		locales.CoreReady(),
		"HK 01",
		locales.ProxiesDelay(120),
		"1.2 MB/s",
		"180 KB/s",
		"12",
		locales.HomeActiveConnectionsSuffix(),
		locales.SysproxyLabel(),
		locales.TunLabel(),
		locales.TrayModeRule(),
		locales.QuickPanelOpenMain(),
		"JP 01",
	} {
		if !tt.HasText(want) {
			t.Fatalf("面板缺少 %q；当前文本 %q", want, tt.Texts())
		}
	}
	if tt.HasText(locales.TrafficWaiting()) {
		t.Fatalf("流量就绪时不应显示等待占位：%q", tt.Texts())
	}
}

// hashImage 概括一帧画面的像素，用于比较不同材质风格是否真的改变了渲染。
func hashImage(img *image.RGBA) uint64 {
	h := fnv.New64a()
	_, _ = h.Write(img.Pix)
	return h.Sum64()
}

func TestQuickPanel_GlassStyleFollowsSetting(t *testing.T) {
	hashes := make(map[string]uint64, 3)
	for _, style := range []string{
		verge.GlassStyleSolid, verge.GlassStyleLiquid, verge.GlassStyleLens,
	} {
		snap := popoverReadySnapshot()
		snap.Verge.GlassStyle = style
		shell := New(app.NewWithState(snap))
		tt := mygoui.NewTester(shell.QuickPanel, QuickPanelWidth, QuickPanelHeight)
		// macOS 的快捷面板是系统材质弹层，组件风格只在材质之上才生效。
		tt.SetVibrancy(true)
		tt.Frame()
		hashes[style] = hashImage(tt.Image())
	}

	solid, liquid, lens := hashes[verge.GlassStyleSolid], hashes[verge.GlassStyleLiquid], hashes[verge.GlassStyleLens]
	if solid == liquid || solid == lens || liquid == lens {
		t.Fatalf("三种组件风格应渲染出不同画面：solid=%x liquid=%x lens=%x", solid, liquid, lens)
	}
}

func TestQuickPanel_TrafficNotReady_KeepsChartPlaceholder(t *testing.T) {
	snap := popoverReadySnapshot()
	snap.Traffic = app.TrafficView{}
	_, tt := newPopoverTester(t, snap)

	if !tt.HasText("—") {
		t.Fatalf("流量未就绪时应显示占位符：%q", tt.Texts())
	}
	if !tt.HasText(locales.TrafficWaiting()) {
		t.Fatalf("流量未就绪时应显示等待提示：%q", tt.Texts())
	}
}

func TestQuickPanel_SysproxyToggleDispatchesToApp(t *testing.T) {
	snap := popoverReadySnapshot()
	shell, tt := newPopoverTester(t, snap)

	clickPopoverSwitch(t, tt, locales.SysproxyLabel())

	// 测试环境没有系统代理实现：用例被分派后快照会记录 unsupported，
	// 开关则严格回退到真实状态。
	waitForApp(t, shell.app, func(s app.Snapshot) bool {
		return s.Sysproxy.Kind == "unsupported"
	})
	if got := shell.app.Snapshot().Sysproxy.Enabled; got {
		t.Fatalf("系统代理实现缺失时不应显示为已开启")
	}
}

func TestQuickPanel_TunWithoutServiceShowsInlineError(t *testing.T) {
	snap := popoverReadySnapshot()
	snap.System.Service = app.ServiceView{}
	shell, tt := newPopoverTester(t, snap)

	clickPopoverSwitch(t, tt, locales.TunLabel())

	if got := shell.popover.inlineError; got != locales.QuickPanelTunUnavailable() {
		t.Fatalf("inlineError = %q, want %q", got, locales.QuickPanelTunUnavailable())
	}
	if !tt.HasText(locales.QuickPanelTunUnavailable()) {
		t.Fatalf("面板缺少 TUN 不可用提示：%q", tt.Texts())
	}
	if got := shell.app.Snapshot().System.Tun; got.Enabled || got.Active {
		t.Fatalf("提权服务缺失时不应开启 TUN：%+v", got)
	}
}

func TestQuickPanel_ModeSegmentedDispatchesAndKeepsPending(t *testing.T) {
	shell, tt := newPopoverTester(t, popoverReadySnapshot())

	if err := tt.Click(locales.TrayModeGlobal()); err != nil {
		t.Fatalf("点击全局模式: %v", err)
	}
	tt.Frame()

	if got := shell.popover.pendingMode; got != "global" {
		t.Fatalf("popover.pendingMode = %q, want global", got)
	}
	if shell.pendingMode != "" {
		t.Fatalf("快捷面板切换模式不应污染主窗口 pendingMode：%q", shell.pendingMode)
	}
}

func TestQuickPanel_ModeErrorShownInline(t *testing.T) {
	snap := popoverReadySnapshot()
	snap.Run.ModeError = "内核拒绝写入"
	_, tt := newPopoverTester(t, snap)

	if !tt.HasText(locales.QuickPanelModeFailed()) {
		t.Fatalf("面板缺少模式切换失败提示：%q", tt.Texts())
	}
	if !tt.HasText("内核拒绝写入") {
		t.Fatalf("面板缺少失败原因：%q", tt.Texts())
	}
}

func TestQuickPanel_CoreNotReadyDisablesControls(t *testing.T) {
	snap := popoverReadySnapshot()
	snap.Run.Phase = app.PhaseFailed
	snap.Run.Failure = "startFailed"
	snap.Run.FailureDetail = "端口被占用"
	shell, tt := newPopoverTester(t, snap)

	info, ok := tt.AccessByRole(mygoui.RoleSwitch, locales.SysproxyLabel())
	if !ok {
		t.Fatal("找不到系统代理开关")
	}
	if !info.Disabled {
		t.Fatal("内核异常时系统代理开关应禁用")
	}
	if !tt.HasText(locales.CoreFailedTitle()) {
		t.Fatalf("面板缺少内核失败标题：%q", tt.Texts())
	}
	if !tt.HasText("端口被占用") {
		t.Fatalf("面板缺少失败原因：%q", tt.Texts())
	}
	// 分段控件即使收到点击也不得派发模式切换。
	if err := tt.Click(locales.TrayModeGlobal()); err == nil {
		tt.Frame()
		if shell.popover.pendingMode != "" || shell.pendingMode != "" {
			t.Fatalf("内核异常时不应切换分流模式：popover=%q main=%q", shell.popover.pendingMode, shell.pendingMode)
		}
	}
}

func TestQuickPanel_DirectModeShowsHint(t *testing.T) {
	snap := popoverReadySnapshot()
	snap.Run.Mode = "direct"
	_, tt := newPopoverTester(t, snap)

	if !tt.HasText(locales.QuickPanelDirectHint()) {
		t.Fatalf("直连模式应显示提示：%q", tt.Texts())
	}
	if tt.HasText("US 01") {
		t.Fatalf("直连模式不应渲染节点列表：%q", tt.Texts())
	}
}

func TestQuickPanel_EmptyGroupsShowsEmptyState(t *testing.T) {
	snap := popoverReadySnapshot()
	snap.Proxies = app.ProxiesView{}
	_, tt := newPopoverTester(t, snap)

	if !tt.HasText(locales.QuickPanelNoNodes()) {
		t.Fatalf("无策略组时应显示空态：%q", tt.Texts())
	}
	if !tt.HasText(locales.QuickPanelNoNodesHint()) {
		t.Fatalf("空态应给出导入/启用引导：%q", tt.Texts())
	}
}

func TestQuickPanel_GlobalModeFocusesGlobalGroup(t *testing.T) {
	snap := popoverReadySnapshot()
	snap.Run.Mode = "global"
	snap.Proxies.ActiveGroup = "Auto"
	snap.Proxies.ActiveNode = "JP 01"
	shell := New(app.NewWithState(snap))
	// 模拟从 rule 切到 global 的那一帧：上一帧模式仍是 rule。
	shell.popover.selectedGroup = "Auto"
	shell.popover.lastMode = "rule"
	tt := mygoui.NewTester(shell.QuickPanel, QuickPanelWidth, QuickPanelHeight)
	tt.Frame()

	if got := shell.popover.selectedGroup; got != "GLOBAL" {
		t.Fatalf("切到 global 时应自动定位 GLOBAL 组，got %q", got)
	}
}

func TestQuickPanel_GlobalModeWithoutGlobalGroupKeepsSelection(t *testing.T) {
	snap := popoverReadySnapshot()
	snap.Run.Mode = "global"
	snap.Proxies.Groups = snap.Proxies.Groups[1:]
	snap.Proxies.ActiveGroup = "Auto"
	snap.Proxies.ActiveNode = "JP 01"
	shell := New(app.NewWithState(snap))
	shell.popover.selectedGroup = "Auto"
	tt := mygoui.NewTester(shell.QuickPanel, QuickPanelWidth, QuickPanelHeight)
	tt.Frame()

	if got := shell.popover.selectedGroup; got != "Auto" {
		t.Fatalf("没有 GLOBAL 组时应保留原选中组，got %q", got)
	}
}

func TestQuickPanel_GlobalModeAlreadyFocusedDoesNotJump(t *testing.T) {
	snap := popoverReadySnapshot()
	snap.Run.Mode = "global"
	snap.Proxies.ActiveGroup = "Auto"
	snap.Proxies.ActiveNode = "JP 01"
	shell := New(app.NewWithState(snap))
	shell.popover.selectedGroup = "Auto"
	shell.popover.lastMode = "global"
	tt := mygoui.NewTester(shell.QuickPanel, QuickPanelWidth, QuickPanelHeight)
	tt.Frame()

	if got := shell.popover.selectedGroup; got != "Auto" {
		t.Fatalf("已处于 global 模式时不应再次跳组，got %q", got)
	}
}

func TestQuickPanel_SwitchesGroupByName(t *testing.T) {
	shell, tt := newPopoverTester(t, popoverReadySnapshot())

	if err := tt.Click("Auto"); err != nil {
		t.Fatalf("点击策略组 Auto: %v", err)
	}
	tt.Frame()

	if got := shell.popover.selectedGroup; got != "Auto" {
		t.Fatalf("selectedGroup = %q, want Auto", got)
	}
	if !tt.HasText("US 01") {
		t.Fatalf("切换策略组后应展示该组节点：%q", tt.Texts())
	}
}

func TestQuickPanel_NodeClickKeepsPanelOpen(t *testing.T) {
	snap := popoverReadySnapshot()
	shell, tt := newPopoverTester(t, snap)
	dismissed := 0
	shell.SetPopoverDismiss(func() { dismissed++ })

	if err := tt.Click("JP 01"); err != nil {
		t.Fatalf("点击节点 JP 01: %v", err)
	}
	tt.Frame()

	if shell.popover.pendingGroup != "GLOBAL" || shell.popover.pendingNode != "JP 01" {
		t.Fatalf("节点选择未记录待确认状态：%+v", shell.popover)
	}
	if dismissed != 0 {
		t.Fatalf("切换节点后应保持面板打开，dismissed = %d", dismissed)
	}
}

func TestQuickPanel_ReadonlyGroupRejectsNodeClick(t *testing.T) {
	snap := popoverReadySnapshot()
	shell, tt := newPopoverTester(t, snap)

	if err := tt.Click("Auto"); err != nil {
		t.Fatalf("点击策略组 Auto: %v", err)
	}
	tt.Frame()
	if !tt.HasText(locales.QuickPanelReadonlyGroup()) {
		t.Fatalf("自动组应标明只读：%q", tt.Texts())
	}
	// 只读组的节点即使被点到，也不得派发选择。
	if err := tt.Click("US 01"); err == nil {
		tt.Frame()
	}
	if shell.popover.pendingNode != "" {
		t.Fatalf("自动组不应派发节点选择：%+v", shell.popover)
	}
}

func TestQuickPanel_PicksUpExternalSnapshotChanges(t *testing.T) {
	snap := popoverReadySnapshot()
	shell, tt := newPopoverTester(t, snap)
	if tt.HasText(locales.SysproxyUnsupported()) {
		t.Fatalf("初始帧不应有系统代理失败提示：%q", tt.Texts())
	}

	// 外部（例如主窗口或右键菜单）触发的变更提交进快照后，面板无需重开
	// 即可在下一帧同步显示。
	shell.app.ApplySysproxy(false)
	waitForApp(t, shell.app, func(s app.Snapshot) bool {
		return s.Sysproxy.Kind == "unsupported"
	})
	tt.Frame()

	if !tt.HasText(locales.SysproxyUnsupported()) {
		t.Fatalf("外部变更后面板未同步失败原因：%q", tt.Texts())
	}
}

func TestQuickPanel_OpenMainDismissesFirst(t *testing.T) {
	shell, tt := newPopoverTester(t, popoverReadySnapshot())
	var order []string
	shell.SetPopoverDismiss(func() { order = append(order, "dismiss") })
	shell.Attach(nil)

	if err := tt.Click(locales.QuickPanelOpenMain()); err != nil {
		t.Fatalf("点击打开主窗口: %v", err)
	}
	tt.Frame()

	if len(order) != 1 || order[0] != "dismiss" {
		t.Fatalf("打开主窗口前应先收起面板，got %v", order)
	}
}

func TestQuickPanel_LongNodeListScrolls(t *testing.T) {
	snap := popoverReadySnapshot()
	nodes := make([]app.NodeView, 0, 40)
	for i := 1; i <= 40; i++ {
		nodes = append(nodes, app.NodeView{
			Name:      "Node " + strconv.Itoa(i),
			Delay:     100 + i,
			Available: true,
		})
	}
	snap.Proxies.Groups[0].Nodes = nodes
	snap.Proxies.ActiveNode = "Node 1"
	snap.Proxies.Groups[0].Now = "Node 1"
	shell, tt := newPopoverTester(t, snap)

	before, ok := tt.Find("Node 2")
	if !ok {
		t.Fatalf("节点列表行未渲染：%q", tt.Texts())
	}
	tt.Scroll(before.X+before.W/2, before.Y+before.H/2, 0, 400)
	tt.Frame()

	after, ok := tt.Find("Node 2")
	if ok && after.Y >= before.Y {
		t.Fatalf("节点列表未滚动：before=%v after=%v", before, after)
	}
	if shell.popover.selectedGroup != "GLOBAL" {
		t.Fatalf("selectedGroup 应保持有效：%q", shell.popover.selectedGroup)
	}
}

func TestQuickPanel_PendingNodeExpiresAfterTimeout(t *testing.T) {
	shell, tt := newPopoverTester(t, popoverReadySnapshot())

	if err := tt.Click("JP 01"); err != nil {
		t.Fatalf("点击节点 JP 01: %v", err)
	}
	tt.Frame()
	if shell.popover.pendingNode != "JP 01" {
		t.Fatalf("pendingNode = %q, want JP 01", shell.popover.pendingNode)
	}

	// 模拟超时仍未收到快照确认：下一帧应自动清除待确认状态。
	shell.popover.pendingAt = time.Now().Add(-popoverPendingTimeout - time.Second)
	tt.Frame()

	if shell.popover.pendingNode != "" || shell.popover.pendingGroup != "" {
		t.Fatalf("超时后应清除待确认节点：%+v", shell.popover)
	}
}

func TestQuickPanel_ResetPopoverTransientClearsState(t *testing.T) {
	shell, _ := newPopoverTester(t, popoverReadySnapshot())
	shell.popover.selectedGroup = "Auto"
	shell.popover.inlineError = "临时错误"
	shell.popover.pendingGroup = "GLOBAL"
	shell.popover.pendingNode = "JP 01"
	shell.popover.pendingAt = time.Now()
	shell.popover.pendingMode = "global"
	shell.popover.nodeSearch = "jp"

	shell.ResetPopoverTransient()

	if shell.popover.inlineError != "" ||
		shell.popover.pendingGroup != "" ||
		shell.popover.pendingNode != "" ||
		!shell.popover.pendingAt.IsZero() ||
		shell.popover.pendingMode != "" ||
		shell.popover.nodeSearch != "" {
		t.Fatalf("ResetPopoverTransient 未清空瞬态字段：%+v", shell.popover)
	}
	if shell.popover.selectedGroup != "Auto" {
		t.Fatalf("ResetPopoverTransient 应保留 selectedGroup，got %q", shell.popover.selectedGroup)
	}
}

func TestQuickPanel_LongNodeNameStaysWithinPanelWidth(t *testing.T) {
	snap := popoverReadySnapshot()
	longName := "香港-高速专线-IEPL-超长节点名称-2026-Premium-Ultra-Max-0123456789"
	snap.Proxies.ActiveNode = longName
	snap.Proxies.Groups[0].Now = longName
	snap.Proxies.Groups[0].Nodes[0].Name = longName
	_, tt := newPopoverTester(t, snap)

	bounds, ok := tt.Find(longName)
	if !ok {
		t.Fatalf("长节点名未渲染：%q", tt.Texts())
	}
	if bounds.X+bounds.W > QuickPanelWidth {
		t.Fatalf("长节点名超出面板宽度：right=%v width=%v", bounds.X+bounds.W, QuickPanelWidth)
	}
}

func TestQuickPanel_NodeSearchFiltersLargeGroup(t *testing.T) {
	snap := popoverReadySnapshot()
	nodes := make([]app.NodeView, 0, quickPanelSearchThreshold+4)
	for i := 1; i <= quickPanelSearchThreshold+2; i++ {
		nodes = append(nodes, app.NodeView{
			Name:      "HK Node " + strconv.Itoa(i),
			Delay:     80 + i,
			Available: true,
		})
	}
	nodes = append(nodes, app.NodeView{Name: "Tokyo-01", Delay: 65, Available: true})
	snap.Proxies.Groups[0].Nodes = nodes
	snap.Proxies.Groups[0].Now = "HK Node 1"
	snap.Proxies.ActiveNode = "HK Node 1"
	shell, tt := newPopoverTester(t, snap)

	if _, ok := tt.AccessByRole(mygoui.RoleTextField, locales.ProxiesSearchLabel()); !ok {
		t.Fatalf("节点数超过阈值时应渲染搜索框；可访问节点 %+v", tt.AccessAll())
	}

	shell.popover.nodeSearch = "tokyo"
	tt.Frame()

	if !tt.HasText("Tokyo-01") {
		t.Fatalf("过滤后应保留匹配节点 Tokyo-01：%q", tt.Texts())
	}
	if tt.HasText("HK Node 2") {
		t.Fatalf("过滤后不应显示不匹配的节点 HK Node 2：%q", tt.Texts())
	}
}
