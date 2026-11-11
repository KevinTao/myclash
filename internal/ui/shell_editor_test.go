package ui

import (
	"testing"

	mygoui "github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"github.com/myclash/myclash/internal/app"
	"github.com/myclash/myclash/internal/ui/dialog"
	"github.com/myclash/myclash/locales"
)

// dirtyEditor 返回一个打开且有未保存修改的编辑器会话。
func dirtyEditor() dialog.ProfileEditor {
	st := &editor.State{Buffer: editor.NewBuffer("mode: rule\n"), LineNumbers: editor.LineNumbersOn}
	st.Buffer.SetLanguage(editor.LanguageFor("config.yaml"))
	st.Buffer.Set("mode: global\n")
	return dialog.ProfileEditor{
		Open: true, UID: "u1", Title: "本地", State: st,
	}
}

// editorTester 渲染外壳，并停在配置页。
func editorTester(t *testing.T, shell *Shell) *mygoui.Tester {
	t.Helper()
	shell.router.Push("/profiles")
	return mygoui.NewTester(shell.View, 1180, 760)
}

func TestShell_CanCloseWindow_Dirty_AsksBeforeHiding(t *testing.T) {
	shell := New(app.NewWithState(app.DefaultSnapshot()))
	shell.editor = dirtyEditor()
	tt := editorTester(t, shell)

	hidden := false
	if shell.CanCloseWindow(func() { hidden = true }) {
		t.Fatal("有未保存修改时不应直接关闭")
	}
	tt.Frame()
	if !tt.HasText(locales.UnsavedTitle()) {
		t.Fatalf("未弹出未保存提示；文本 %q", tt.Texts())
	}

	if err := tt.Click(locales.UnsavedCancel()); err != nil {
		t.Fatalf("点击取消: %v", err)
	}
	if hidden {
		t.Fatal("取消后不应隐藏窗口")
	}
	if !shell.editor.Open {
		t.Fatal("取消后应保留编辑器")
	}

	if shell.CanCloseWindow(func() { hidden = true }) {
		t.Fatal("再次关闭仍应先提示")
	}
	tt.Frame()
	if err := tt.Click(locales.UnsavedDiscard()); err != nil {
		t.Fatalf("点击放弃: %v", err)
	}
	if !hidden {
		t.Fatal("放弃修改后应执行隐藏")
	}
	if shell.editor.Open {
		t.Fatal("放弃修改后应关闭编辑器")
	}
}

func TestShell_Navigate_Dirty_InterceptsLeavingProfiles(t *testing.T) {
	shell := New(app.NewWithState(app.DefaultSnapshot()))
	shell.editor = dirtyEditor()
	tt := editorTester(t, shell)

	shell.Navigate("/")
	tt.Frame()
	if shell.router.Path() != "/profiles" {
		t.Fatalf("提示期间不应离开配置页，当前 %q", shell.router.Path())
	}
	if !tt.HasText(locales.UnsavedTitle()) {
		t.Fatalf("未弹出未保存提示；文本 %q", tt.Texts())
	}
	if err := tt.Click(locales.UnsavedCancel()); err != nil {
		t.Fatalf("点击取消: %v", err)
	}
	if !shell.editor.Open || shell.router.Path() != "/profiles" {
		t.Fatal("取消后应留在配置页与编辑器")
	}

	shell.Navigate("/")
	tt.Frame()
	if err := tt.Click(locales.UnsavedDiscard()); err != nil {
		t.Fatalf("点击放弃: %v", err)
	}
	if shell.router.Path() != "/" {
		t.Fatalf("放弃修改后应进入首页，当前 %q", shell.router.Path())
	}
	if shell.editor.Open {
		t.Fatal("离开配置页后应关闭编辑器")
	}
}

func TestShell_Navigate_Clean_ClosesEditor(t *testing.T) {
	shell := New(app.NewWithState(app.DefaultSnapshot()))
	st := &editor.State{Buffer: editor.NewBuffer("mode: rule\n")}
	shell.editor = dialog.ProfileEditor{Open: true, UID: "u1", Title: "本地", State: st}
	shell.router.Push("/profiles")

	shell.Navigate("/")
	if shell.router.Path() != "/" {
		t.Fatalf("无未保存修改时应直接离开，当前 %q", shell.router.Path())
	}
	if shell.editor.Open {
		t.Fatal("离开配置页后应关闭编辑器")
	}
}

func TestShell_CanQuit_Dirty_AsksFirst(t *testing.T) {
	shell := New(app.NewWithState(app.DefaultSnapshot()))
	shell.editor = dirtyEditor()
	tt := editorTester(t, shell)

	quit := false
	if shell.CanQuit(func() { quit = true }) {
		t.Fatal("有未保存修改时不应直接退出")
	}
	tt.Frame()
	if !tt.HasText(locales.UnsavedTitle()) {
		t.Fatalf("未弹出未保存提示；文本 %q", tt.Texts())
	}
	if err := tt.Click(locales.UnsavedCancel()); err != nil {
		t.Fatal(err)
	}
	if quit {
		t.Fatal("取消后不应退出")
	}
}

func TestProfilesPage_ContextMenu_OffersEditYAML(t *testing.T) {
	snap := app.DefaultSnapshot()
	snap.Profiles = app.ProfilesVM{
		Rows: []app.ProfileRow{{UID: "a", Name: "机场 A", Type: "remote", Status: "active"}},
	}
	tt := newTester(t, snap)
	if err := tt.Click(locales.NavProfiles()); err != nil {
		t.Fatalf("点击配置导航: %v", err)
	}
	if err := tt.RightClick("机场 A"); err != nil {
		t.Fatalf("右键配置卡: %v", err)
	}
	menu := tt.Menu()
	for _, item := range menu {
		if item == locales.ProfilesEditYaml() {
			return
		}
	}
	t.Fatalf("菜单缺少「编辑 YAML」；菜单 %q", menu)
}

func TestShell_ActivateProfile_Dirty_AsksFirst(t *testing.T) {
	shell := New(app.NewWithState(app.DefaultSnapshot()))
	shell.editor = dirtyEditor()
	tt := editorTester(t, shell)

	shell.activateProfile("other")
	tt.Frame()
	if !tt.HasText(locales.UnsavedTitle()) {
		t.Fatalf("切换配置前未提示未保存修改；文本 %q", tt.Texts())
	}
	if err := tt.Click(locales.UnsavedCancel()); err != nil {
		t.Fatal(err)
	}
	if !shell.editor.Open {
		t.Fatal("取消后应保留编辑器")
	}
}

func TestShell_CanCloseWindow_Clean_ClosesEditor(t *testing.T) {
	shell := New(app.NewWithState(app.DefaultSnapshot()))
	st := &editor.State{Buffer: editor.NewBuffer("mode: rule\n")}
	shell.editor = dialog.ProfileEditor{Open: true, UID: "u1", Title: "本地", State: st}

	if !shell.CanCloseWindow(nil) {
		t.Fatal("无未保存修改时应允许关闭")
	}
	if shell.editor.Open {
		t.Fatal("关闭窗口时应结束编辑器会话")
	}
}
