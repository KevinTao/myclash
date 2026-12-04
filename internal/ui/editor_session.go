package ui

import (
	"github.com/egoist/mygo/ui/editor"

	"github.com/myclash/myclash/internal/app"
	"github.com/myclash/myclash/internal/ui/dialog"
)

// Navigate 切换到 path；离开配置页且编辑器有未保存修改时先询问。
func (s *Shell) Navigate(path string) {
	if path == s.router.Path() {
		return
	}
	apply := func() {
		previous := routeFor(s.router.Path()).Path
		s.router.Push(path)
		resolved := routeFor(path).Path
		_ = s.app.SaveLastPage(resolved)
		if s.win != nil && routeFor(s.router.Path()).Path != previous {
			s.app.SchedulePageMemoryReclaim()
		}
	}
	if path != "/profiles" && s.editor.Open {
		s.leaveEditor(apply)
		return
	}
	apply()
}

// CanCloseWindow 判断能否隐藏到托盘；有未保存修改时先提示并返回 false。
//
// after 在用户保存或放弃后执行，通常用于隐藏窗口。
func (s *Shell) CanCloseWindow(after func()) bool {
	if s.hasUnsavedWork() {
		s.pendingAction = after
		s.unsaved = dialog.Unsaved{Open: true}
		return false
	}
	s.closeEditorNow()
	s.closeOverridesNow()
	return true
}

// CanQuit 判断能否退出应用；有未保存修改时先提示并返回 false。
func (s *Shell) CanQuit(after func()) bool {
	if s.hasUnsavedWork() {
		s.pendingAction = after
		s.unsaved = dialog.Unsaved{Open: true}
		return false
	}
	s.closeEditorNow()
	s.closeOverridesNow()
	return true
}

// hasUnsavedWork 判断编辑器或覆写对话框是否有未保存修改。
func (s *Shell) hasUnsavedWork() bool {
	return s.editorDirty() || s.overridesDirty()
}

// openProfileEditor 从应用用例读入正文并创建编辑器会话。
func (s *Shell) openProfileEditor(uid string) {
	vm, err := s.app.LoadProfileEditor(uid)
	if err != nil {
		return
	}
	state := &editor.State{
		Buffer:      editor.NewBuffer(vm.Text),
		ReadOnly:    vm.ReadOnly,
		LineNumbers: editor.LineNumbersOn,
		Label:       "YAML",
	}
	state.Buffer.SetLanguage(editor.LanguageFor("config.yaml"))
	s.editor = dialog.ProfileEditor{
		Open: true, UID: vm.UID, Title: vm.Title, State: state,
		ReadOnly: vm.ReadOnly, Editable: vm.Editable,
		Remote: vm.ReadOnly || vm.Editable,
	}
}

// profileEditorActions 把编辑器动作接到应用用例。
func (s *Shell) profileEditorActions() dialog.ProfileEditorActions {
	return dialog.ProfileEditorActions{
		Save: func(text string) error {
			return s.app.SaveProfileBody(s.editor.UID, text)
		},
		Validate: func(text string) []app.Diagnostic {
			return s.app.ValidateProfileBody(s.editor.UID, text)
		},
		Format: s.app.FormatProfileBody,
		Unlock: func() error {
			return s.app.SetProfileEditable(s.editor.UID, true)
		},
		Lock: func() error {
			return s.app.SetProfileEditable(s.editor.UID, false)
		},
		Close: s.requestCloseEditor,
	}
}

// requestCloseEditor 处理关闭按钮：有未保存修改时先提示。
func (s *Shell) requestCloseEditor() {
	if !s.editor.Open {
		return
	}
	if !s.editorDirty() {
		s.closeEditorNow()
		return
	}
	s.pendingAction = nil
	s.unsaved = dialog.Unsaved{Open: true}
}

// activateProfile 切换配置；若编辑器开着，先处理未保存修改。
func (s *Shell) activateProfile(uid string) {
	if s.editor.Open {
		s.leaveEditor(func() { s.app.ActivateProfile(uid) })
		return
	}
	s.app.ActivateProfile(uid)
}

// leaveEditor 在编辑器存在时关闭它；有未保存修改时询问后再执行 after。
func (s *Shell) leaveEditor(after func()) {
	if !s.editor.Open || !s.editorDirty() {
		s.closeEditorNow()
		if after != nil {
			after()
		}
		return
	}
	s.pendingAction = after
	s.unsaved = dialog.Unsaved{Open: true}
}

// saveEditor 把编辑器缓冲交给应用用例保存，并同步只读与脏状态。
func (s *Shell) saveEditor() error {
	if !s.editor.Open || s.editor.State == nil {
		return nil
	}
	text := s.editor.State.Buffer.String()
	if err := s.app.SaveProfileBody(s.editor.UID, text); err != nil {
		s.editor.SetFailure(err, s.app.ValidateProfileBody(s.editor.UID, text))
		return err
	}
	s.editor.Error = ""
	s.editor.Saved = true
	s.editor.Diagnostics = nil
	s.editor.State.Buffer.MarkSaved()
	if s.editor.Remote {
		s.editor.ReadOnly = true
		s.editor.Editable = false
		s.editor.State.ReadOnly = true
	}
	return nil
}

// saveUnsavedDialogs 保存当前打开且已修改的编辑器与覆写对话框。
func (s *Shell) saveUnsavedDialogs() error {
	if s.editorDirty() {
		if err := s.saveEditor(); err != nil {
			return err
		}
	}
	if s.overridesDirty() {
		if err := s.saveOverridesDialog(); err != nil {
			return err
		}
	}
	return nil
}

// runPendingAction 关闭编辑器与覆写框并执行等待中的操作（离开页面、隐藏或退出）。
func (s *Shell) runPendingAction() {
	action := s.pendingAction
	s.pendingAction = nil
	s.closeEditorNow()
	s.closeOverridesNow()
	if action != nil {
		action()
	}
}

// closeEditorNow 立即丢弃编辑器会话，不询问。
func (s *Shell) closeEditorNow() {
	s.editor = dialog.ProfileEditor{}
}

// editorDirty 判断编辑器是否有未保存修改。
func (s *Shell) editorDirty() bool {
	return s.editor.Open && s.editor.State != nil && s.editor.State.Buffer.Modified()
}
