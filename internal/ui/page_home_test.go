package ui

import (
	"strconv"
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

func TestHomePage_ShowsSessionFacts(t *testing.T) {
	snap := layoutSnapshot()
	tt := newTester(t, snap)

	for _, want := range []string{
		locales.HeroEyebrow(),
		locales.HomeSubscription(snap.Home.Profile.Name),
		locales.HomeQuickMode(),
		locales.HomeQuickGroup(),
		locales.HomeQuickNode(),
		locales.TrafficTitle(),
		locales.HomeVolumeTitle(),
		locales.HomePeakDown(),
		snap.Traffic.PeakDownText,
		locales.HomeSessionDown(),
		snap.Traffic.TotalDownValue,
		locales.HomeActiveConnectionsSuffix(),
		strconv.Itoa(snap.Traffic.Active),
		snap.Traffic.MinutePeakText + " " + locales.HomePerMinute(),
		locales.HomeMinutesAgo(60),
	} {
		if !tt.HasText(want) {
			t.Fatalf("缺少 %q；当前文本 %q", want, tt.Texts())
		}
	}
}

func TestHomePage_ImportEntryInToolbar(t *testing.T) {
	tt := newTester(t, layoutSnapshot())

	if err := tt.Click(locales.HomeImportAction()); err != nil {
		t.Fatalf("点击导入入口: %v", err)
	}
	if !tt.HasText(locales.ImportDialogTitle()) {
		t.Fatalf("导入对话框未打开；当前文本 %q", tt.Texts())
	}
}

func TestHomePage_GroupSelectSwitchesQuickControls(t *testing.T) {
	snap := layoutSnapshot()
	shell := New(app.NewWithState(snap))
	tt := newTesterFor(t, shell, 1180, 760)

	if shell.homeGroup != "🚀 节点选择" {
		t.Fatalf("初始策略组 = %q", shell.homeGroup)
	}
	// 组类型徽标只在快捷控制里出现，点它即可展开策略组下拉。
	if err := tt.Click(locales.HomeGroupManual()); err != nil {
		t.Fatalf("展开策略组下拉: %v", err)
	}
	if !tt.HasText(locales.HomeGroupMenuTitle()) {
		t.Fatalf("策略组下拉未展开；当前文本 %q", tt.Texts())
	}
	if err := tt.Click("♻️ 自动选择"); err != nil {
		t.Fatalf("选择自动选择组: %v", err)
	}
	if shell.homeGroup != "♻️ 自动选择" {
		t.Fatalf("切换后策略组 = %q", shell.homeGroup)
	}
	if !tt.HasText(locales.HomeGroupAuto()) {
		t.Fatalf("自动组徽标未显示；当前文本 %q", tt.Texts())
	}
}

func TestHomePage_NodeSelectShowsChosenNode(t *testing.T) {
	snap := layoutSnapshot()
	shell := New(app.NewWithState(snap))
	tt := newTesterFor(t, shell, 1180, 760)

	// 节点字段的延迟文本在首页唯一，点它展开节点下拉。
	if err := tt.Click("42 ms"); err != nil {
		t.Fatalf("展开节点下拉: %v", err)
	}
	if !tt.HasText(locales.HomeNodeMenuTitle("🚀 节点选择")) {
		t.Fatalf("节点下拉未展开；当前文本 %q", tt.Texts())
	}
	if err := tt.Click("🇯🇵 东京 01"); err != nil {
		t.Fatalf("选择节点: %v", err)
	}
	if shell.homePendingNode != "🇯🇵 东京 01" {
		t.Fatalf("待确认节点 = %q", shell.homePendingNode)
	}
	if !tt.HasText("🇯🇵 东京 01") {
		t.Fatalf("节点字段未显示新选择；当前文本 %q", tt.Texts())
	}
}

func TestHomePage_HidesQuickControlsWithoutGroups(t *testing.T) {
	snap := layoutSnapshot()
	snap.Proxies = app.ProxiesView{}
	tt := newTester(t, snap)

	if tt.HasText(locales.HomeQuickGroup()) {
		t.Fatalf("没有策略组时不应显示快捷控制；当前文本 %q", tt.Texts())
	}
	if !tt.HasText(locales.TrafficTitle()) {
		t.Fatalf("没有策略组时仍应显示流量卡；当前文本 %q", tt.Texts())
	}
}

func TestHomePage_LongProfileNameFits(t *testing.T) {
	snap := layoutSnapshot()
	snap.Home.Profile.Name = strings.Repeat("很长的机场订阅名称", 12)

	shell := New(app.NewWithState(snap))
	tt := newTesterFor(t, shell, 900, 600)

	name := locales.HomeSubscription(snap.Home.Profile.Name)
	r, ok := tt.Find(name)
	if !ok {
		// 名称被截断显示时找不到完整文本，说明没有溢出窗口，符合预期。
		return
	}
	if r.X < 0 || r.X+r.W > 900 {
		t.Fatalf("订阅名超出窗口：%+v", r)
	}
}

// TestHomePage_ChartsShareOneBaseline 断言两张图表卡等高，摘要行落在同一条基线上。
func TestHomePage_ChartsShareOneBaseline(t *testing.T) {
	tt := newTester(t, layoutSnapshot())

	liveAxis, ok := tt.Find(locales.TrafficSecondsAgo(60))
	if !ok {
		t.Fatalf("缺少实时图刻度；当前文本 %q", tt.Texts())
	}
	volumeAxis, ok := tt.Find(locales.HomeMinutesAgo(60))
	if !ok {
		t.Fatalf("缺少分钟图刻度；当前文本 %q", tt.Texts())
	}
	if abs32(liveAxis.Y-volumeAxis.Y) > 1 {
		t.Fatalf("两张图的横轴不在同一高度：%.1f / %.1f", liveAxis.Y, volumeAxis.Y)
	}

	liveSummary, ok := tt.Find(locales.HomePeakDown())
	if !ok {
		t.Fatalf("缺少实时图摘要；当前文本 %q", tt.Texts())
	}
	volumeSummary, ok := tt.Find(locales.HomeVolumePeak())
	if !ok {
		t.Fatalf("缺少流量统计摘要；当前文本 %q", tt.Texts())
	}
	if abs32(liveSummary.Y-volumeSummary.Y) > 1 {
		t.Fatalf("两张卡的摘要不在同一高度：%.1f / %.1f",
			liveSummary.Y, volumeSummary.Y)
	}
}

// abs32 返回 f 的绝对值。
func abs32(f float32) float32 {
	if f < 0 {
		return -f
	}
	return f
}

// TestHomePage_AutoGroupNodeIsReadOnly 断言自动组的节点不能手动指定。
func TestHomePage_AutoGroupNodeIsReadOnly(t *testing.T) {
	snap := layoutSnapshot()
	shell := New(app.NewWithState(snap))
	tt := newTesterFor(t, shell, 1180, 760)

	if err := tt.Click(locales.HomeGroupManual()); err != nil {
		t.Fatalf("展开策略组下拉: %v", err)
	}
	if err := tt.Click("♻️ 自动选择"); err != nil {
		t.Fatalf("选择自动选择组: %v", err)
	}
	if err := tt.Click("42 ms"); err != nil {
		t.Fatalf("展开节点下拉: %v", err)
	}
	// 只读组的选项被禁用；点击不改变待确认节点。
	_ = tt.Click("🇯🇵 东京 02")
	if shell.homePendingNode != "" {
		t.Fatalf("自动组不应提交节点选择，得到 %q", shell.homePendingNode)
	}
}

// TestHomePage_WaitsWithoutTraffic 覆盖内核还没给出流量时的空态。
func TestHomePage_WaitsWithoutTraffic(t *testing.T) {
	snap := layoutSnapshot()
	snap.Traffic = app.TrafficView{}
	tt := newTester(t, snap)

	for _, want := range []string{locales.TrafficWaiting(), locales.HomeVolumeWaiting()} {
		if !tt.HasText(want) {
			t.Fatalf("缺少空态 %q；当前文本 %q", want, tt.Texts())
		}
	}
	if !tt.HasText("—") {
		t.Fatalf("没有流量时应显示破折号；当前文本 %q", tt.Texts())
	}
}

// TestHomePage_ShowsSyncedRulesCountPill 验证首页状态胶囊与规则总数同步显示。
func TestHomePage_ShowsSyncedRulesCountPill(t *testing.T) {
	snap := layoutSnapshot()
	snap.Home.RulesCount = 1234
	tt := newTester(t, snap)
	if !tt.HasText(locales.HomeRulesCount(1234)) {
		t.Fatalf("首页状态胶囊缺少规则总数 %q；当前文本 %q", locales.HomeRulesCount(1234), tt.Texts())
	}
}
