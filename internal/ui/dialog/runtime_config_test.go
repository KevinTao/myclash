package dialog_test

import (
	"errors"
	"strings"
	"testing"

	mygoui "github.com/egoist/mygo/ui"

	"github.com/myclash/myclash/internal/app"
	"github.com/myclash/myclash/internal/ui/dialog"
	"github.com/myclash/myclash/locales"
)

// renderRuntime 渲染一帧运行时配置对话框。
func renderRuntime(
	st *dialog.RuntimeConfig, vm app.RuntimeVM, act dialog.RuntimeConfigActions,
) *mygoui.Tester {
	return mygoui.NewTester(func(c *mygoui.Context) {
		dialog.RuntimeConfigDialog(c, st, vm, act)
	}, 1180, 760)
}

func TestRuntimeConfig_Closed_RendersNothing(t *testing.T) {
	st := &dialog.RuntimeConfig{Open: false}
	tt := renderRuntime(st, app.RuntimeVM{}, dialog.RuntimeConfigActions{})
	if tt.HasText(locales.RuntimeTitle()) {
		t.Fatalf("未打开时不应渲染；文本 %q", tt.Texts())
	}
}

func TestRuntimeConfig_Open_ShowsContentAndMetadata(t *testing.T) {
	vm := app.RuntimeVM{
		Available: true, Text: "mixed-port: 7897\nmode: rule\n",
		Hash: "abcdef0123456789abcdef0123456789", GeneratedAt: 1_800_000_000,
		Discarded: []string{"mixed-port", "log-level"},
	}
	st := &dialog.RuntimeConfig{Open: true}
	tt := renderRuntime(st, vm, dialog.RuntimeConfigActions{})

	for _, want := range []string{
		locales.RuntimeTitle(), locales.RuntimeCopy(), locales.RuntimeClose(),
		locales.RuntimeHash(), locales.RuntimeDiscarded(),
		"mixed-port", "log-level",
	} {
		if !tt.HasText(want) {
			t.Fatalf("缺少 %q；文本 %q", want, tt.Texts())
		}
	}
	if st.State == nil || !st.State.ReadOnly {
		t.Fatal("运行时配置编辑器应只读")
	}
	if got := st.State.Buffer.String(); got != vm.Text {
		t.Fatalf("编辑内容 = %q", got)
	}
}

func TestRuntimeConfig_Copy_PassesFullText(t *testing.T) {
	vm := app.RuntimeVM{Available: true, Text: "mixed-port: 7897\n", Hash: "abc", GeneratedAt: 1_800_000_000}
	st := &dialog.RuntimeConfig{Open: true}
	var copied string
	tt := renderRuntime(st, vm, dialog.RuntimeConfigActions{
		Copy: func(text string) error { copied = text; return nil },
	})
	if err := tt.Click(locales.RuntimeCopy()); err != nil {
		t.Fatalf("点击复制: %v", err)
	}
	if copied != vm.Text {
		t.Fatalf("复制内容 = %q", copied)
	}
	if !tt.HasText(locales.RuntimeCopied()) {
		t.Fatalf("未提示已复制；文本 %q", tt.Texts())
	}
}

func TestRuntimeConfig_CopyFailure_ShowsReason(t *testing.T) {
	vm := app.RuntimeVM{Available: true, Text: "a: 1\n"}
	st := &dialog.RuntimeConfig{Open: true}
	tt := renderRuntime(st, vm, dialog.RuntimeConfigActions{
		Copy: func(string) error { return errors.New("剪贴板不可用") },
	})
	if err := tt.Click(locales.RuntimeCopy()); err != nil {
		t.Fatalf("点击复制: %v", err)
	}
	if !tt.HasText("剪贴板不可用") {
		t.Fatalf("未显示失败原因；文本 %q", tt.Texts())
	}
}

func TestRuntimeConfig_Unavailable_ShowsEmptyState(t *testing.T) {
	st := &dialog.RuntimeConfig{Open: true}
	tt := renderRuntime(st, app.RuntimeVM{}, dialog.RuntimeConfigActions{})
	if !tt.HasText(locales.RuntimeEmpty()) {
		t.Fatalf("缺少空态文案；文本 %q", tt.Texts())
	}
	if strings.Contains(strings.Join(tt.Texts(), "|"), locales.RuntimeCopy()) {
		t.Fatal("没有内容时不应显示复制入口")
	}
}
