package ui

import (
	"testing"

	"github.com/myclash/myclash/internal/app"
	"github.com/myclash/myclash/locales"
)

// 注意：本文件的测试不使用 t.Parallel()（ui.NewTester 共享字形图集）。

// guardSnapshot 构造带守卫状态的快照。
func guardSnapshot(view app.GuardView, failures []app.PendingFailure) app.Snapshot {
	snap := app.DefaultSnapshot()
	snap.System.Guard = view
	snap.System.Failures = failures
	return snap
}

func TestSettingsPage_GuardAndNetworkSections(t *testing.T) {
	snap := guardSnapshot(app.GuardView{Enabled: true, IntervalSeconds: 30}, nil)
	_, tt := topbarTester(t, snap)
	if err := tt.Click(locales.NavSettings()); err != nil {
		t.Fatalf("打开设置: %v", err)
	}
	for _, want := range []string{
		locales.GuardLabel(), locales.NetworkLabel(), locales.NetworkBody(),
	} {
		if !tt.HasText(want) {
			t.Fatalf("缺少 %q；文本 %q", want, tt.Texts())
		}
	}
	if tt.HasText(locales.FailuresTitle()) {
		t.Fatalf("无失败项时不应显示待处理分组；文本 %q", tt.Texts())
	}
}

func TestSettingsPage_GuardStoppedShowsReasonAndReenable(t *testing.T) {
	snap := guardSnapshot(app.GuardView{
		Enabled: false, Stopped: true, StopReason: "repeatedFailure",
	}, nil)
	_, tt := topbarTester(t, snap)
	if err := tt.Click(locales.NavSettings()); err != nil {
		t.Fatalf("打开设置: %v", err)
	}
	if !tt.HasText(locales.GuardStoppedRepeatedBody()) {
		t.Fatalf("缺少停止原因；文本 %q", tt.Texts())
	}
	if !tt.HasText(locales.GuardReenable()) {
		t.Fatalf("缺少重新启用入口；文本 %q", tt.Texts())
	}
}

func TestSettingsPage_FailuresListShowsRetry(t *testing.T) {
	failure := app.PendingFailure{
		ID: "tun:enable", Kind: "tun", Message: "TUN 操作失败，已恢复到操作前的可用状态",
		Action: "retryTun",
	}
	snap := guardSnapshot(app.GuardView{Enabled: true, IntervalSeconds: 30},
		[]app.PendingFailure{failure})
	_, tt := topbarTester(t, snap)
	if err := tt.Click(locales.NavSettings()); err != nil {
		t.Fatalf("打开设置: %v", err)
	}
	if !tt.HasText(locales.FailuresTitle()) {
		t.Fatalf("缺少待处理分组；文本 %q", tt.Texts())
	}
	if !tt.HasText(failure.Message) {
		t.Fatalf("缺少失败原因；文本 %q", tt.Texts())
	}
	want := locales.FailureRetry(failureSummary(failure.Message))
	if !tt.HasText(want) {
		t.Fatalf("缺少重试按钮 %q；文本 %q", want, tt.Texts())
	}
	if !tt.HasText(locales.FailureViewLogs()) {
		t.Fatalf("缺少查看日志；文本 %q", tt.Texts())
	}
}

func TestSettingsPage_FailureRetryClicksDispatch(t *testing.T) {
	failure := app.PendingFailure{
		ID: "guard:stopped", Kind: "guard", Message: "系统代理无法保持，已停止自动恢复",
		Action: "reenableGuard",
	}
	snap := guardSnapshot(app.GuardView{
		Enabled: false, Stopped: true, StopReason: "repeatedFailure",
	}, []app.PendingFailure{failure})
	_, tt := topbarTester(t, snap)
	if err := tt.Click(locales.NavSettings()); err != nil {
		t.Fatalf("打开设置: %v", err)
	}
	label := locales.FailureRetry(failureSummary(failure.Message))
	if err := tt.Click(label); err != nil {
		t.Fatalf("点击重试: %v", err)
	}
}

func TestFailureSummary_Truncates(t *testing.T) {
	short := failureSummary("短原因")
	if short != "短原因" {
		t.Fatalf("summary = %q", short)
	}
	long := failureSummary("这是一个非常长的失败原因，超过二十四个字符，需要被截断显示")
	if len([]rune(long)) > 25 {
		t.Fatalf("summary 过长：%q", long)
	}
}
