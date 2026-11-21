package ui

import (
	"testing"
	"time"

	mygoui "github.com/egoist/mygo/ui"

	"github.com/myclash/myclash/internal/app"
	"github.com/myclash/myclash/locales"
)

// 注意：本文件的测试不使用 t.Parallel()（ui.NewTester 共享字形图集）。

// migrationTester 用带向导的快照渲染外壳。
func migrationTester(t *testing.T, trigger string) (*app.App, *mygoui.Tester) {
	t.Helper()
	snap := app.DefaultSnapshot()
	snap.System.Migration = app.MigrationView{
		Open: true, Trigger: trigger, Fingerprint: trigger + ":0.0.9", ServiceVersion: "0.0.9",
	}
	a := app.NewWithState(snap)
	a.SetDataDir(t.TempDir())
	shell := New(a)
	t.Cleanup(func() { waitAppIdleUI(t, a) })
	return a, mygoui.NewTester(shell.View, 1180, 760)
}

func TestShellMigration_ShowsWizardOverShell(t *testing.T) {
	_, tt := migrationTester(t, "versionMismatch")
	if !tt.HasText(locales.MigrationTitle()) {
		t.Fatalf("缺少向导标题；文本 %q", tt.Texts())
	}
	// 非阻塞：主界面仍在向导背后渲染。
	if !tt.HasText(locales.NavProxies()) {
		t.Fatalf("向导不应阻断主界面；文本 %q", tt.Texts())
	}
}

func TestShellMigration_EscClosesAndKeepsNoAck(t *testing.T) {
	a, tt := migrationTester(t, "versionMismatch")
	if err := tt.Click(locales.MigrationDontShow()); err != nil {
		t.Fatalf("勾选不再提示: %v", err)
	}
	tt.Key(0, mygoui.KeyEscape)
	if tt.HasText(locales.MigrationTitle()) {
		t.Fatal("Esc 后向导仍在")
	}
	if a.MigrationAck() != "" {
		t.Fatalf("Esc 不应写指纹：%q", a.MigrationAck())
	}
}

func TestShellMigration_LaterWithDontShowWritesAck(t *testing.T) {
	a, tt := migrationTester(t, "versionMismatch")
	if err := tt.Click(locales.MigrationDontShow()); err != nil {
		t.Fatalf("勾选不再提示: %v", err)
	}
	if err := tt.Click(locales.MigrationDismiss()); err != nil {
		t.Fatalf("点击稍后处理: %v", err)
	}
	if a.MigrationAck() != "versionMismatch:0.0.9" {
		t.Fatalf("指纹 = %q", a.MigrationAck())
	}
}

func TestShellMigration_ChoiceClosesWizard(t *testing.T) {
	_, tt := migrationTester(t, "tunWithoutService")
	if err := tt.Click(locales.MigrationUseEmbedded()); err != nil {
		t.Fatalf("点击继续普通模式: %v", err)
	}
	if tt.HasText(locales.MigrationTitle()) {
		t.Fatal("选择后向导仍打开")
	}
}

// waitAppIdleUI 等待应用的异步提交静默一段时间，避免与临时目录清理竞争。
func waitAppIdleUI(t *testing.T, a *app.App) {
	t.Helper()
	last := a.Commits()
	since := time.Now()
	deadline := time.Now().Add(3 * time.Second)
	for {
		if commits := a.Commits(); commits != last {
			last = commits
			since = time.Now()
		}
		if time.Since(since) > 40*time.Millisecond {
			return
		}
		if time.Now().After(deadline) {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
}
