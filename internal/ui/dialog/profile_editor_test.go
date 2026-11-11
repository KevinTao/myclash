package dialog_test

import (
	"errors"
	"strings"
	"testing"

	mygoui "github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"github.com/myclash/myclash/internal/app"
	"github.com/myclash/myclash/internal/ui/dialog"
	"github.com/myclash/myclash/locales"
)

// newEditorState 返回一个可用于对话框的 YAML 编辑器状态。
func newEditorState(text string) *editor.State {
	st := &editor.State{Buffer: editor.NewBuffer(text), LineNumbers: editor.LineNumbersOn}
	st.Buffer.SetLanguage(editor.LanguageFor("config.yaml"))
	return st
}

// renderEditor 渲染一帧配置编辑器。
func renderEditor(st *dialog.ProfileEditor, act dialog.ProfileEditorActions) *mygoui.Tester {
	view := func(c *mygoui.Context) {
		dialog.ProfileEditorDialog(c, st, act)
	}
	return mygoui.NewTester(view, 1180, 760)
}

func TestProfileEditor_Closed_RendersNothing(t *testing.T) {
	st := &dialog.ProfileEditor{Open: false}
	tt := renderEditor(st, dialog.ProfileEditorActions{})

	if tt.HasText(locales.ProfileEditorTitle()) {
		t.Fatalf("未打开时不应渲染；文本 %q", tt.Texts())
	}
}

func TestProfileEditor_Open_ShowsActionsAndContent(t *testing.T) {
	st := &dialog.ProfileEditor{
		Open: true, UID: "u1", Title: "机场 A", Remote: true, ReadOnly: true,
		State: newEditorState("mixed-port: 7897\n# keep\nmode: rule\n"),
	}
	tt := renderEditor(st, dialog.ProfileEditorActions{})

	for _, want := range []string{
		locales.ProfileEditorTitle(), "机场 A",
		locales.ProfileEditorReadOnly(),
		locales.ProfileEditorFormat(), locales.ProfileEditorSave(),
		locales.ProfileEditorClose(), locales.ProfileEditorUnlock(),
	} {
		if !tt.HasText(want) {
			t.Fatalf("缺少 %q；文本 %q", want, tt.Texts())
		}
	}
	if !st.State.ReadOnly {
		t.Fatal("只读状态未传给编辑器")
	}
}

func TestProfileEditor_Unlock_EnablesEditing(t *testing.T) {
	st := &dialog.ProfileEditor{
		Open: true, UID: "u1", Title: "机场 A", Remote: true, ReadOnly: true,
		State: newEditorState("mode: rule\n"),
	}
	unlocked := 0
	tt := renderEditor(st, dialog.ProfileEditorActions{
		Unlock: func() error { unlocked++; return nil },
	})

	if err := tt.Click(locales.ProfileEditorUnlock()); err != nil {
		t.Fatalf("点击解锁: %v", err)
	}
	if unlocked != 1 {
		t.Fatalf("解锁回调次数 = %d, want 1", unlocked)
	}
	if st.ReadOnly || st.State.ReadOnly {
		t.Fatal("解锁后编辑器应可编辑")
	}
	if !st.Editable {
		t.Fatal("解锁后 Editable 应为 true")
	}
}

func TestProfileEditor_UnlockFailure_StaysReadOnly(t *testing.T) {
	st := &dialog.ProfileEditor{
		Open: true, UID: "u1", Title: "机场 A", Remote: true, ReadOnly: true,
		State: newEditorState("mode: rule\n"),
	}
	tt := renderEditor(st, dialog.ProfileEditorActions{
		Unlock: func() error { return errors.New("索引写入失败") },
	})

	if err := tt.Click(locales.ProfileEditorUnlock()); err != nil {
		t.Fatalf("点击解锁: %v", err)
	}
	if !st.ReadOnly || !st.State.ReadOnly {
		t.Fatal("解锁失败应保持只读")
	}
	if !tt.HasText("索引写入失败") {
		t.Fatalf("未显示失败原因；文本 %q", tt.Texts())
	}
}

func TestProfileEditor_Save_SuccessMarksClean(t *testing.T) {
	st := &dialog.ProfileEditor{
		Open: true, UID: "u1", Title: "本地", State: newEditorState("mode: rule\n"),
	}
	st.State.Buffer.Set("mode: global\n")
	var saved string
	tt := renderEditor(st, dialog.ProfileEditorActions{
		Save: func(text string) error { saved = text; return nil },
	})

	if err := tt.Click(locales.ProfileEditorSave()); err != nil {
		t.Fatalf("点击保存: %v", err)
	}
	if saved != "mode: global\n" {
		t.Fatalf("保存内容 = %q", saved)
	}
	if st.State.Buffer.Modified() {
		t.Fatal("保存成功后应标记为已保存")
	}
	if st.Error != "" {
		t.Fatalf("保存成功后不应显示错误：%q", st.Error)
	}
}

func TestProfileEditor_SaveFailure_ShowsDiagnosticAndStaysDirty(t *testing.T) {
	st := &dialog.ProfileEditor{
		Open: true, UID: "u1", Title: "本地", State: newEditorState("mode: rule\n"),
	}
	st.State.Buffer.Set("mode: [\n")
	tt := renderEditor(st, dialog.ProfileEditorActions{
		Save: func(string) error { return errors.New("解析配置: 第 2 行") },
		Validate: func(string) []app.Diagnostic {
			return []app.Diagnostic{{Line: 2, Column: 1, Message: "did not find expected node content"}}
		},
	})

	if err := tt.Click(locales.ProfileEditorSave()); err != nil {
		t.Fatalf("点击保存: %v", err)
	}
	if !st.State.Buffer.Modified() {
		t.Fatal("保存失败应保持未保存状态")
	}
	if st.Error == "" {
		t.Fatal("保存失败应显示原因")
	}
	if len(st.Diagnostics) != 1 || st.Diagnostics[0].Line != 2 {
		t.Fatalf("诊断 = %+v", st.Diagnostics)
	}
	if len(st.State.Diagnostics()) != 1 {
		t.Fatalf("编辑器的诊断数量 = %d, want 1", len(st.State.Diagnostics()))
	}
	if !tt.HasText(locales.ProfileEditorLine(2)) {
		t.Fatalf("诊断列表未显示行号；文本 %q", tt.Texts())
	}
	if !tt.HasText("did not find expected node content") {
		t.Fatalf("诊断列表未显示原因；文本 %q", tt.Texts())
	}
}

func TestProfileEditor_Format_ReplacesBuffer(t *testing.T) {
	st := &dialog.ProfileEditor{
		Open: true, UID: "u1", Title: "本地",
		State: newEditorState("mixed-port: 7897\n# 注释\nmode: rule\n"),
	}
	tt := renderEditor(st, dialog.ProfileEditorActions{
		Format: func(string) (string, error) { return "# 注释\nmixed-port: 7897\nmode: rule\n", nil },
	})

	if err := tt.Click(locales.ProfileEditorFormat()); err != nil {
		t.Fatalf("点击格式化: %v", err)
	}
	if got := st.State.Buffer.String(); !strings.HasPrefix(got, "# 注释\n") {
		t.Fatalf("格式化后缓冲 = %q", got)
	}
}

func TestProfileEditor_Close_CallsAction(t *testing.T) {
	st := &dialog.ProfileEditor{
		Open: true, UID: "u1", Title: "本地", State: newEditorState("mode: rule\n"),
	}
	closed := 0
	tt := renderEditor(st, dialog.ProfileEditorActions{Close: func() { closed++ }})

	if err := tt.Click(locales.ProfileEditorClose()); err != nil {
		t.Fatalf("点击关闭: %v", err)
	}
	if closed != 1 {
		t.Fatalf("关闭回调次数 = %d, want 1", closed)
	}
}

func TestUnsavedDialog_Actions(t *testing.T) {
	t.Run("save", func(t *testing.T) {
		st := &dialog.Unsaved{Open: true}
		saved, discarded, canceled := 0, 0, 0
		tt := mygoui.NewTester(func(c *mygoui.Context) {
			dialog.UnsavedDialog(c, st, dialog.UnsavedActions{
				Save:    func() error { saved++; return nil },
				Discard: func() { discarded++ },
				Cancel:  func() { canceled++ },
			})
		}, 1180, 760)
		if err := tt.Click(locales.UnsavedSave()); err != nil {
			t.Fatal(err)
		}
		if saved != 1 || discarded != 0 || canceled != 0 {
			t.Fatalf("save=%d discard=%d cancel=%d", saved, discarded, canceled)
		}
	})
	t.Run("discard and cancel", func(t *testing.T) {
		st := &dialog.Unsaved{Open: true}
		discarded, canceled := 0, 0
		tt := mygoui.NewTester(func(c *mygoui.Context) {
			dialog.UnsavedDialog(c, st, dialog.UnsavedActions{
				Discard: func() { discarded++ },
				Cancel:  func() { canceled++ },
			})
		}, 1180, 760)
		if err := tt.Click(locales.UnsavedDiscard()); err != nil {
			t.Fatal(err)
		}
		if discarded != 1 {
			t.Fatalf("discard = %d", discarded)
		}
		st.Open = true
		tt.Frame()
		if err := tt.Click(locales.UnsavedCancel()); err != nil {
			t.Fatal(err)
		}
		if canceled != 1 {
			t.Fatalf("cancel = %d", canceled)
		}
	})
	t.Run("save failure stays open", func(t *testing.T) {
		st := &dialog.Unsaved{Open: true}
		tt := mygoui.NewTester(func(c *mygoui.Context) {
			dialog.UnsavedDialog(c, st, dialog.UnsavedActions{
				Save: func() error { return errors.New("保存失败") },
			})
		}, 1180, 760)
		if err := tt.Click(locales.UnsavedSave()); err != nil {
			t.Fatal(err)
		}
		if !st.Open {
			t.Fatal("保存失败应保持提示")
		}
		if !tt.HasText("保存失败") {
			t.Fatalf("未显示失败原因；文本 %q", tt.Texts())
		}
	})
}

// BenchmarkProfileEditor_3000Lines 记录 3000 行配置的打开、输入与格式化开销。
func BenchmarkProfileEditor_3000Lines(b *testing.B) {
	var sb strings.Builder
	for i := 0; i < 3000; i++ {
		sb.WriteString("# line\n")
	}
	sb.WriteString("mixed-port: 7897\nmode: rule\nproxies: []\nproxy-groups: []\nrules:\n  - MATCH,DIRECT\n")
	text := sb.String()
	a := app.New()

	b.Run("open", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			st := &dialog.ProfileEditor{
				Open: true, UID: "u1", Title: "3000 行", State: newEditorState(text),
			}
			tt := renderEditor(st, dialog.ProfileEditorActions{})
			tt.Frame()
		}
	})

	b.Run("input", func(b *testing.B) {
		st := &dialog.ProfileEditor{
			Open: true, UID: "u1", Title: "3000 行", State: newEditorState(text),
		}
		tt := renderEditor(st, dialog.ProfileEditorActions{})
		tt.Frame()
		b.ReportAllocs()
		for b.Loop() {
			tt.Type("x")
			tt.Key(0, mygoui.KeyBackspace)
		}
	})

	b.Run("format", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			if _, err := a.FormatProfileBody(text); err != nil {
				b.Fatal(err)
			}
		}
	})
}
