package main

import (
	"strings"
	"testing"

	mygoui "github.com/egoist/mygo/ui"

	"github.com/myclash/myclash/internal/app"
	appui "github.com/myclash/myclash/internal/ui"
	"github.com/myclash/myclash/locales"
)

// TestSampleProxiesShape 断言预览数据与内部大配置夹具同形：11 个组、74 个
// 唯一节点、29 个地区、3 种协议与 3 层嵌套。预览是对外截图，数据形状一旦
// 缩水，设计走查就会看到与真实页面不同的东西。
func TestSampleProxiesShape(t *testing.T) {
	var snap app.Snapshot
	sampleProxies(&snap)
	view := snap.Proxies

	if len(view.Groups) != 11 {
		t.Fatalf("组数 = %d, want 11", len(view.Groups))
	}
	unique := map[string]app.NodeView{}
	regions := map[string]bool{}
	protocols := map[string]bool{}
	names := map[string]bool{}
	for _, g := range view.Groups {
		names[g.Name] = true
		if g.Stats.Total != len(g.Nodes) {
			t.Errorf("组 %q 统计 Total = %d, 成员 %d", g.Name, g.Stats.Total, len(g.Nodes))
		}
		for _, n := range g.Nodes {
			if n.GroupType != "" {
				continue
			}
			unique[n.Name] = n
			regions[n.Region.Label] = true
			protocols[n.Protocol] = true
		}
	}
	if len(unique) != 74 {
		t.Fatalf("唯一节点 = %d, want 74", len(unique))
	}
	if len(regions) != 29 {
		t.Fatalf("地区数 = %d, want 29", len(regions))
	}
	if len(protocols) != 3 {
		t.Fatalf("协议种类 = %d, want 3：%v", len(protocols), protocols)
	}

	// 每个嵌套成员都必须指向真实存在的组，否则「进入组」无处可去。
	for _, g := range view.Groups {
		for _, n := range g.Nodes {
			if n.GroupType != "" && !names[n.Name] {
				t.Fatalf("组 %q 的嵌套成员 %q 不存在", g.Name, n.Name)
			}
		}
	}

	if view.ActiveGroup != "🚀 代理" || view.Prefs.ActiveGroup != view.ActiveGroup {
		t.Fatalf("活动组 = %q / %q", view.ActiveGroup, view.Prefs.ActiveGroup)
	}
	// 三层嵌套：代理 → 节点选择 → 自动选择 → 具体节点。
	if view.Chain.Depth != 3 || view.Chain.Terminal.Name == "" || view.Chain.Loop {
		t.Fatalf("链路 = %+v, want 3 层且末端为具体节点", view.Chain)
	}
	if view.Total != 74 || view.Online == 0 || view.Online >= view.Total {
		t.Fatalf("总数/可用 = %d/%d", view.Total, view.Online)
	}
	if len(view.Regions) == 0 {
		t.Fatal("活动组缺少地区统计")
	}
}

// TestSampleProxiesIsSanitized 断言预览数据只含虚构名称，不带订阅地址、域名
// 或口令，避免截图把真实配置带进仓库。
func TestSampleProxiesIsSanitized(t *testing.T) {
	var snap app.Snapshot
	sampleProxies(&snap)
	for _, g := range snap.Proxies.Groups {
		check := func(name string) {
			lower := strings.ToLower(name)
			for _, bad := range []string{"http://", "https://", "uuid", "password"} {
				if strings.Contains(lower, bad) {
					t.Fatalf("预览名称含有敏感内容：%q", name)
				}
			}
		}
		check(g.Name)
		for _, n := range g.Nodes {
			check(n.Name)
		}
	}
}

// renderProxies 用与命令相同的渲染管线画一帧代理页，返回测试器。
func renderProxies(t *testing.T, width int) *mygoui.Tester {
	t.Helper()
	snap := sampleSnapshot()
	shell := appui.New(app.NewWithState(snap))
	tt := mygoui.NewTester(shell.View, width, 760)
	if err := tt.Click(locales.NavProxies()); err != nil {
		t.Fatalf("切换到代理页: %v", err)
	}
	return tt
}

// TestPreviewProxies1180 断言默认截图的内容：11 个组都在组栏，网格首行 4 列。
func TestPreviewProxies1180(t *testing.T) {
	var snap app.Snapshot
	sampleProxies(&snap)
	tt := renderProxies(t, 1180)

	for _, g := range snap.Proxies.Groups {
		if !tt.HasText(g.Name) {
			t.Fatalf("组栏缺少 %q", g.Name)
		}
	}
	// 网格行把该行的卡片名连成一个读屏名；首行恰好四个名字就说明是 4 列。
	first := make([]string, 0, 4)
	for _, n := range snap.Proxies.Groups[0].Nodes[:4] {
		first = append(first, n.Name)
	}
	if row := strings.Join(first, "，"); !tt.HasText(row) {
		t.Fatalf("1180 宽首行不是 4 列，缺少行读屏名 %q", row)
	}
	// 组栏必须仍是 248 宽的一列玻璃列表，而不是被主题包装撑满或塌成 0。
	rail, ok := tt.Access(locales.TrayGroups())
	if !ok {
		t.Fatal("1180 宽缺少组栏")
	}
	if rail.Bounds.W < 240 || rail.Bounds.W > 260 || rail.Bounds.H < 300 {
		t.Fatalf("组栏矩形异常：%+v", rail.Bounds)
	}
	// 三层链路与当前成员都应出现在链路条上。
	if !tt.HasText("♻️ 自动选择") {
		t.Fatalf("链路条缺少中间组；文本 %q", tt.Texts())
	}
}

// TestPreviewProxies900KeepsRailAndThreeColumns 断言 900 宽的评审截图仍是
// 双栏 3 列：最小窗口不能因为折叠逻辑提前触发而变成单栏。
func TestPreviewProxies900KeepsRailAndThreeColumns(t *testing.T) {
	var snap app.Snapshot
	sampleProxies(&snap)
	tt := renderProxies(t, 900)
	if _, ok := tt.Access(locales.TrayGroups()); !ok {
		t.Fatal("900 宽组栏被折叠")
	}
	first := make([]string, 0, 3)
	for _, n := range snap.Proxies.Groups[0].Nodes[:3] {
		first = append(first, n.Name)
	}
	if row := strings.Join(first, "，"); !tt.HasText(row) {
		t.Fatalf("900 宽首行不是 3 列，缺少行读屏名 %q", row)
	}
}

// TestPreviewProxies760CollapsesRail 断言窄窗截图确实折叠了组栏，改用头部
// 组下拉；否则这张图会与默认图重复。
func TestPreviewProxies760CollapsesRail(t *testing.T) {
	tt := renderProxies(t, 760)
	if _, ok := tt.Access(locales.TrayGroups()); ok {
		t.Fatal("760 宽仍显示组栏，窄窗截图没有体现降级")
	}
	// 组栏已折叠，页面上唯一的组名只可能来自工作台头部的组选择触发器。
	trigger := ""
	for _, text := range tt.Texts() {
		if strings.HasPrefix(text, "🚀 代理，") {
			trigger = text
			break
		}
	}
	if trigger == "" {
		t.Fatalf("窄窗头部缺少组选择触发器；文本 %q", tt.Texts())
	}
	if err := tt.Click(trigger); err != nil {
		t.Fatalf("点击头部组选择触发器: %v", err)
	}
	if !tt.HasText(locales.ProxiesGroupMenuTitle()) {
		t.Fatalf("点击头部触发器未展开组下拉；文本 %q", tt.Texts())
	}
}

// previewSettings 渲染设置页截图。
func previewSettings(t *testing.T, width int) *mygoui.Tester {
	t.Helper()
	snap := sampleSettingsSnapshot()
	shell := appui.New(app.NewWithState(snap))
	tt := mygoui.NewTester(shell.View, width, 760)
	if err := tt.Click(locales.NavSettings()); err != nil {
		t.Fatalf("切换到设置页: %v", err)
	}
	return tt
}

// TestSampleSettings_HasRealisticState 断言设置页样例包含服务/TUN/守卫/失败项。
func TestSampleSettings_HasRealisticState(t *testing.T) {
	snap := sampleSettingsSnapshot()
	if !snap.System.Service.Running || !snap.System.Service.VersionMatch {
		t.Fatalf("服务状态不真实：%+v", snap.System.Service)
	}
	if !snap.System.Tun.Active || snap.System.Tun.Interface == "" {
		t.Fatalf("TUN 状态不真实：%+v", snap.System.Tun)
	}
	if !snap.System.Guard.Enabled || len(snap.System.Failures) == 0 {
		t.Fatalf("守卫或失败项缺失：%+v / %+v", snap.System.Guard, snap.System.Failures)
	}
	// 其他页面截图不应被设置页样例污染。
	if sampleSnapshot().System.Service.Running {
		t.Fatal("通用样例不应带服务状态")
	}
}

// TestPreviewSettings 断言设置页截图渲染出四个分组。
func TestPreviewSettings(t *testing.T) {
	tt := previewSettings(t, 1180)
	for _, want := range []string{
		locales.SettingsGroupSystem(),
		locales.ServiceLabel(),
		locales.ModeLabel(),
		locales.TunLabel(),
		locales.GuardLabel(),
		locales.NetworkLabel(),
		locales.FailuresTitle(),
	} {
		if !tt.HasText(want) {
			t.Fatalf("设置页缺少 %q；文本 %q", want, tt.Texts())
		}
	}
	if !tt.HasText(locales.ServiceStateRunning("0.1.0")) {
		t.Fatalf("缺少服务运行态；文本 %q", tt.Texts())
	}
}

// TestPreviewSettingsAllGroups 断言 M5 全量 7 分组均可在预览管线下切换并渲染关键文本。
func TestPreviewSettingsAllGroups(t *testing.T) {
	tt := previewSettings(t, 1180)
	checks := []struct {
		group string
		want  string
	}{
		{locales.SettingsGroupClash(), locales.ClashPortsButton()},
		{locales.SettingsGroupAppearance(), locales.AppearanceCustomizeButton()},
		{locales.SettingsGroupGeneral(), locales.GeneralHotkeysButton()},
		{locales.SettingsGroupBackup(), locales.BackupCreateNow()},
		{locales.SettingsGroupAdvanced(), locales.AdvancedCopyEnv()},
		{locales.SettingsGroupAbout(), locales.AboutCopyVersion()},
	}
	for _, tc := range checks {
		if err := tt.Click(tc.group); err != nil {
			t.Fatalf("切换分组 %q: %v", tc.group, err)
		}
		tt.Frame()
		if !tt.HasText(tc.want) {
			t.Fatalf("分组 %q 缺少 %q；文本 %q", tc.group, tc.want, tt.Texts())
		}
	}
	// 窄窗（900px）下分组栏自动折叠为顶部横向按钮行，同样可正常渲染。
	narrow := previewSettings(t, 900)
	if !narrow.HasText(locales.SettingsGroupSystem()) {
		t.Fatalf("窄窗设置页缺少系统分组；文本 %q", narrow.Texts())
	}
}
