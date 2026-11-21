package dialog_test

import (
	"testing"

	mygoui "github.com/egoist/mygo/ui"

	"github.com/myclash/myclash/internal/ui/dialog"
	"github.com/myclash/myclash/locales"
)

// 注意：本文件的测试不使用 t.Parallel()（ui.NewTester 共享字形图集）。

// migrationState 返回一份打开着的向导状态。
func migrationState(trigger string) *dialog.ServiceMigration {
	return &dialog.ServiceMigration{
		Open: true, Trigger: trigger, ServiceVersion: "0.0.9",
	}
}

// renderMigration 渲染一帧迁移向导。
func renderMigration(
	st *dialog.ServiceMigration, act dialog.ServiceMigrationActions,
) *mygoui.Tester {
	return mygoui.NewTester(func(c *mygoui.Context) {
		dialog.ServiceMigrationDialog(c, st, act)
	}, 900, 700)
}

func TestServiceMigration_ShowsTriggerBodyAndActions(t *testing.T) {
	cases := map[string]string{
		"versionMismatch":   locales.MigrationBodyVersionMismatch("0.0.9"),
		"protoMismatch":     locales.MigrationBodyProtoMismatch(),
		"tunWithoutService": locales.MigrationBodyTunWithoutService(),
	}
	for trigger, body := range cases {
		st := migrationState(trigger)
		tt := renderMigration(st, dialog.ServiceMigrationActions{})
		for _, want := range []string{locales.MigrationTitle(), body,
			locales.MigrationUseService(), locales.MigrationUseEmbedded(),
			locales.MigrationDontShow()} {
			if !tt.HasText(want) {
				t.Fatalf("%s: 缺少 %q；文本 %q", trigger, want, tt.Texts())
			}
		}
	}
}

func TestServiceMigration_UseServiceInvokesActionAndCloses(t *testing.T) {
	st := migrationState("versionMismatch")
	called := false
	tt := renderMigration(st, dialog.ServiceMigrationActions{UseService: func() { called = true }})
	if err := tt.Click(locales.MigrationUseService()); err != nil {
		t.Fatalf("点击切换到服务模式: %v", err)
	}
	if !called {
		t.Fatal("未调用 UseService")
	}
	if st.Open {
		t.Fatal("选择后应关闭对话框")
	}
}

func TestServiceMigration_UseEmbeddedInvokesAction(t *testing.T) {
	st := migrationState("tunWithoutService")
	called := false
	tt := renderMigration(st, dialog.ServiceMigrationActions{UseEmbedded: func() { called = true }})
	if err := tt.Click(locales.MigrationUseEmbedded()); err != nil {
		t.Fatalf("点击继续普通模式: %v", err)
	}
	if !called || st.Open {
		t.Fatalf("called=%v open=%v", called, st.Open)
	}
}

func TestServiceMigration_DismissButtonClosesWithoutAction(t *testing.T) {
	st := migrationState("versionMismatch")
	used := false
	tt := renderMigration(st, dialog.ServiceMigrationActions{
		UseService: func() { used = true }, UseEmbedded: func() { used = true },
	})
	if err := tt.Click(locales.MigrationDismiss()); err != nil {
		t.Fatalf("点击稍后处理: %v", err)
	}
	if used {
		t.Fatal("稍后处理不应触发动作")
	}
	if st.Open {
		t.Fatal("稍后处理应关闭对话框")
	}
	if !st.Dismissed {
		t.Fatal("稍后处理应标记 Dismissed")
	}
}

func TestServiceMigration_EscapeClosesWithoutDismissFlag(t *testing.T) {
	st := migrationState("versionMismatch")
	called := false
	tt := renderMigration(st, dialog.ServiceMigrationActions{UseService: func() { called = true }})
	tt.Key(0, mygoui.KeyEscape)
	if st.Open {
		t.Fatal("Esc 应关闭对话框")
	}
	if st.Dismissed {
		t.Fatal("Esc 不应标记 Dismissed（不写指纹）")
	}
	if called {
		t.Fatal("Esc 不应触发动作")
	}
}

func TestServiceMigration_BusyDisablesActions(t *testing.T) {
	st := migrationState("versionMismatch")
	st.Busy = true
	called := false
	tt := renderMigration(st, dialog.ServiceMigrationActions{UseService: func() { called = true }})
	if !tt.HasText(locales.MigrationWorking()) {
		t.Fatalf("缺少进行中状态；文本 %q", tt.Texts())
	}
	_ = tt.Click(locales.MigrationUseService())
	if called {
		t.Fatal("进行中不应触发动作")
	}
	if !st.Open {
		t.Fatal("进行中应保持打开")
	}
}

func TestServiceMigration_ErrorShownAndKeepsOpen(t *testing.T) {
	st := migrationState("versionMismatch")
	st.Error = "授权被拒绝"
	tt := renderMigration(st, dialog.ServiceMigrationActions{})
	if !tt.HasText(locales.MigrationFailed("授权被拒绝")) {
		t.Fatalf("缺少失败文案；文本 %q", tt.Texts())
	}
	if !st.Open {
		t.Fatal("失败后应保留对话框")
	}
}
