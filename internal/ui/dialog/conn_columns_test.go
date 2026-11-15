package dialog_test

import (
	"testing"

	mygoui "github.com/egoist/mygo/ui"

	"github.com/myclash/myclash/internal/app"
	"github.com/myclash/myclash/internal/config/uistate"
	"github.com/myclash/myclash/internal/ui/dialog"
	"github.com/myclash/myclash/internal/ui/theme"
	"github.com/myclash/myclash/locales"
)

func renderColsDialog(st *dialog.ConnColumns, act dialog.ConnColumnsActions) *mygoui.Tester {
	return mygoui.NewTester(func(c *mygoui.Context) {
		theme.Apply(c, theme.ModeLight)
		dialog.ConnColumnsDialog(c, st, act)
	}, 640, 560)
}

func testColLabel(id string) string {
	switch id {
	case uistate.ColHost:
		return locales.ColHost()
	case uistate.ColProcess:
		return locales.ColProcess()
	case uistate.ColRule:
		return locales.ColRule()
	default:
		return id
	}
}

func TestConnColumnsDialog_Closed_RendersNothing(t *testing.T) {
	st := &dialog.ConnColumns{Open: false}
	tt := renderColsDialog(st, dialog.ConnColumnsActions{})
	if tt.HasText(locales.ConnColsDialogTitle()) {
		t.Fatalf("关闭状态不应渲染列管理弹窗；文本 %q", tt.Texts())
	}
}

func TestConnColumnsDialog_MinOneColumnGuardReorderResetAndSave(t *testing.T) {
	st := &dialog.ConnColumns{}
	st.Load([]app.ConnColumnVM{
		{ID: uistate.ColHost, Visible: true},
		{ID: uistate.ColProcess, Visible: true},
		{ID: uistate.ColRule, Visible: false},
	}, testColLabel)

	var saved []app.ConnColumnVM
	var resetCalls int
	tt := renderColsDialog(st, dialog.ConnColumnsActions{
		Save:  func(cols []app.ConnColumnVM) { saved = cols },
		Reset: func() { resetCalls++ },
	})

	for _, want := range []string{
		locales.ConnColsDialogTitle(),
		locales.ColHost(),
		locales.ColProcess(),
		locales.ConnColsReset(),
		locales.ConnColsSave(),
	} {
		if !tt.HasText(want) {
			t.Fatalf("列管理弹窗缺少 %q；文本 %q", want, tt.Texts())
		}
	}

	// 取消勾选 Process 后仅剩 Host 1 列可见：Host 复选框必须被禁用。
	if err := tt.Click(locales.ColProcess()); err != nil {
		t.Fatalf("取消勾选 Process 列: %v", err)
	}
	hostAcc, ok := tt.Access(locales.ColHost())
	if !ok {
		t.Fatalf("未找到 Host 复选框无障碍节点")
	}
	if !hostAcc.Disabled {
		t.Fatal("仅剩 1 列可见时应禁用取消勾选保护")
	}

	// 上移 Process 到首行，然后保存，验证回调顺序与可见状态。
	if err := tt.Click(locales.ConnColsMoveUp() + " " + locales.ColProcess()); err != nil {
		t.Fatalf("上移 Process 列: %v", err)
	}
	if err := tt.Click(locales.ConnColsSave()); err != nil {
		t.Fatalf("保存列配置: %v", err)
	}
	if len(saved) != 3 || saved[0].ID != uistate.ColProcess || saved[1].ID != uistate.ColHost || !saved[1].Visible || saved[0].Visible {
		t.Fatalf("保存列顺序或显隐不符合预期: %+v", saved)
	}
	if st.Open {
		t.Fatal("保存后弹窗应关闭")
	}

	// 重新打开后点击恢复默认，确认 Reset 回调触发并恢复默认 7/13 列。
	st.Open = true
	tt.Frame()
	if err := tt.Click(locales.ConnColsReset()); err != nil {
		t.Fatalf("点击恢复默认: %v", err)
	}
	if resetCalls != 1 {
		t.Fatalf("Reset 回调次数 = %d, want 1", resetCalls)
	}
	if len(st.Columns) != 13 {
		t.Fatalf("恢复默认后列数 = %d, want 13", len(st.Columns))
	}
}
