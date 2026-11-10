// 注意：本文件的测试不使用 t.Parallel()。ui.NewTester 共享框架内部的字形
// 图集状态，多个 tester 并行渲染会触发数据竞争（见 docs/04 §11.3）。
package dialog_test

import (
	"testing"

	mygoui "github.com/egoist/mygo/ui"

	"github.com/myclash/myclash/internal/app"
	"github.com/myclash/myclash/internal/errs"
	"github.com/myclash/myclash/internal/ui/dialog"
	"github.com/myclash/myclash/locales"
)

// render 渲染一帧对话框，返回测试器。
func render(st *dialog.Import, status app.ImportState, act dialog.ImportActions) *mygoui.Tester {
	view := func(c *mygoui.Context) {
		dialog.ImportDialog(c, st, status, act)
	}
	return mygoui.NewTester(view, 640, 480)
}

func TestImportDialog_Closed_RendersNothing(t *testing.T) {
	st := &dialog.Import{Open: false}
	tt := render(st, app.ImportState{}, dialog.ImportActions{})

	if tt.HasText(locales.ImportDialogTitle()) {
		t.Fatalf("未打开时不应渲染对话框；文本 %q", tt.Texts())
	}
}

func TestImportDialog_Open_ShowsTitleAndActions(t *testing.T) {
	st := &dialog.Import{Open: true}
	tt := render(st, app.ImportState{}, dialog.ImportActions{})

	for _, want := range []string{locales.ImportDialogTitle(), locales.ImportConfirm(), locales.ImportCancel()} {
		if !tt.HasText(want) {
			t.Fatalf("对话框缺少 %q；文本 %q", want, tt.Texts())
		}
	}
}

func TestImportDialog_EmptyURL_BlocksSubmit(t *testing.T) {
	st := &dialog.Import{Open: true}
	submitted := 0
	tt := render(st, app.ImportState{}, dialog.ImportActions{
		Submit: func(string) { submitted++ },
	})

	if err := tt.Click(locales.ImportConfirm()); err != nil {
		t.Fatalf("点击导入: %v", err)
	}
	if submitted != 0 {
		t.Fatal("地址为空时不应发起导入")
	}
	if !tt.HasText(locales.ImportUrlRequired()) {
		t.Fatalf("未提示缺少地址；文本 %q", tt.Texts())
	}
}

func TestImportDialog_Submit_PassesURL(t *testing.T) {
	st := &dialog.Import{Open: true, URL: "https://example.com/sub"}
	var got string
	tt := render(st, app.ImportState{}, dialog.ImportActions{
		Submit: func(raw string) { got = raw },
	})

	if err := tt.Click(locales.ImportConfirm()); err != nil {
		t.Fatalf("点击导入: %v", err)
	}
	if got != "https://example.com/sub" {
		t.Fatalf("提交的地址 = %q", got)
	}
}

func TestImportDialog_Busy_ShowsProgress(t *testing.T) {
	st := &dialog.Import{Open: true}
	tt := render(st, app.ImportState{Busy: true}, dialog.ImportActions{})

	if !tt.HasText(locales.ImportBusy()) {
		t.Fatalf("进行中状态未显示；文本 %q", tt.Texts())
	}
}

func TestImportDialog_Error_ShowsMappedMessage(t *testing.T) {
	cases := map[errs.Kind]string{
		errs.KindNetwork:       locales.ImportErrorNetwork(),
		errs.KindTimeout:       locales.ImportErrorTimeout(),
		errs.KindInvalidConfig: locales.ImportErrorInvalidConfig(),
		errs.KindUnknown:       locales.ImportErrorUnknown(),
	}
	for kind, want := range cases {
		st := &dialog.Import{Open: true}
		tt := render(st, app.ImportState{Kind: string(kind)}, dialog.ImportActions{})
		if !tt.HasText(want) {
			t.Fatalf("%s: 未显示对应文案；文本 %q", kind, tt.Texts())
		}
	}
}
