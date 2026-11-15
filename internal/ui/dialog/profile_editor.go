package dialog

import (
	"strings"

	mygoui "github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"github.com/myclash/myclash/internal/app"
	"github.com/myclash/myclash/internal/ui/icons"
	"github.com/myclash/myclash/internal/ui/theme"
	"github.com/myclash/myclash/internal/ui/widget"
	"github.com/myclash/myclash/locales"
)

// ProfileEditor 是配置 YAML 编辑器的界面状态；文本缓冲由这里持有。
type ProfileEditor struct {
	// Open 控制对话框显示。
	Open bool
	// UID 与 Title 是正在编辑的配置。
	UID, Title string
	// State 是 MyGo 编辑器的缓冲、选择与诊断；由 Shell 持有。
	State *editor.State
	// ReadOnly 表示当前不可编辑。
	ReadOnly bool
	// Editable 表示远程配置已解锁。
	Editable bool
	// Remote 表示这是远程订阅。
	Remote bool
	// Diagnostics 是最近一次校验失败的位置。
	Diagnostics []app.Diagnostic
	// Error 是最近一次失败的可读原因。
	Error string
	// Saved 表示上次保存成功且之后没有改动。
	Saved bool
}

// ProfileEditorActions 是编辑器触发的动作。
type ProfileEditorActions struct {
	// Save 保存正文；返回错误时保持打开并显示原因。
	Save func(text string) error
	// Validate 返回正文诊断；为空表示可保存。
	Validate func(text string) []app.Diagnostic
	// Format 返回格式化后的正文。
	Format func(text string) (string, error)
	// Unlock 解锁远程订阅的编辑。
	Unlock func() error
	// Lock 恢复远程订阅的只读状态。
	Lock func() error
	// Close 请求关闭；Shell 可先拦截未保存修改。
	Close func()
}

// ProfileEditorDialog 渲染 YAML 编辑器与保存、格式化、解锁入口。
func ProfileEditorDialog(c *mygoui.Context, st *ProfileEditor, act ProfileEditorActions) {
	if !st.Open {
		return
	}
	st.ensureState()
	p := theme.PaletteFor(c)

	// Modal 在 Esc/点击遮罩时会关闭局部变量；把它转成关闭请求，交给 Shell 决定
	// 是否先提示未保存修改。
	open := st.Open
	mygoui.Modal(c, &open, func() {
		mygoui.Column(c).Width(880).Height(620).Gap(10).Children(func() {
			profileEditorHeader(c, p, st)
			profileEditorBanners(c, p, st, act)
			editor.View(c, st.State).
				FillWidth().
				Grow(1).
				AutoFocus()
			profileEditorDiagnostics(c, p, st)
			if st.Error != "" {
				mygoui.Text(c, st.Error).FontSize(theme.TextBody).TextColor(p.RedText).Lines(0, 3)
			} else if st.Saved && !st.State.Buffer.Modified() {
				mygoui.Text(c, locales.ProfileEditorSaved()).FontSize(theme.TextBody).TextColor(p.GreenText)
			}
			mygoui.Box(c).Height(1).Background(p.Separator)
			profileEditorButtons(c, p, st, act)
		})
	})
	if st.Open && !open {
		closeProfileEditor(st, act)
	}
}

// ensureState 在首次打开时创建空缓冲，保证视图不会因 nil 状态崩溃。
func (st *ProfileEditor) ensureState() {
	if st.State == nil {
		state := &editor.State{Buffer: editor.NewBuffer(""), LineNumbers: editor.LineNumbersOn}
		state.Buffer.SetLanguage(editor.LanguageFor("config.yaml"))
		st.State = state
	}
	st.State.ReadOnly = st.ReadOnly
}

// profileEditorHeader 绘制标题、脏标记与只读状态。
func profileEditorHeader(c *mygoui.Context, p theme.Palette, st *ProfileEditor) {
	mygoui.Row(c).Gap(12).AlignItems(mygoui.Center).Children(func() {
		widget.IconTile(c, 40, 12, p.Accent, p.Purple, p.AccentText, icons.File, 20)
		mygoui.Column(c).Grow(1).Gap(theme.SpaceHair).Children(func() {
			mygoui.Text(c, locales.ProfileEditorTitle()).
				FontSize(theme.TextTitle).
				FontWeight(600).
				TextColor(p.Text)
			mygoui.Text(c, st.Title).FontSize(theme.TextBody).TextColor(p.TextMuted).SingleLine()
		})
		switch {
		case st.State.Buffer.Modified():
			widget.Pill(c, p, locales.ProfileEditorDirty(), p.OrangeText, p.OrangeSoft, p.Orange)
		case st.ReadOnly:
			widget.Pill(c, p, locales.ProfileEditorReadOnly(), p.TextMuted, p.Fill, mygoui.Transparent)
		}
	})
}

// profileEditorBanners 绘制只读原因、解锁提示与更新覆盖提醒。
func profileEditorBanners(
	c *mygoui.Context, p theme.Palette, st *ProfileEditor, act ProfileEditorActions,
) {
	if st.ReadOnly {
		mygoui.Row(c).Gap(8).AlignItems(mygoui.Center).Padding(8, 10).Radius(8).
			Background(p.Fill).Children(func() {
			mygoui.Text(c, locales.ProfileEditorReadOnly()).FontSize(theme.TextBody).
				TextColor(p.TextMuted).Grow(1).Lines(0, 2)
			if st.Remote {
				if widget.SmallButton(c, p, icons.Unlock, locales.ProfileEditorUnlock(), false).Clicked() {
					unlockProfileEditor(st, act)
				}
			}
		})
		return
	}
	if st.Remote {
		mygoui.Row(c).Gap(8).AlignItems(mygoui.Center).Padding(8, 10).Radius(8).
			Background(p.OrangeSoft).Children(func() {
			mygoui.Text(c, locales.ProfileEditorOverwriteHint()).FontSize(theme.TextBody).
				TextColor(p.OrangeText).Grow(1).Lines(0, 2)
			if widget.SmallButton(c, p, icons.Check, locales.ProfileEditorLock(), false).Clicked() {
				lockProfileEditor(st, act)
			}
		})
	}
	if st.Editable {
		mygoui.Text(c, locales.ProfileEditorUnlocked()).FontSize(theme.TextBody).TextColor(p.OrangeText)
	}
}

// profileEditorDiagnostics 绘制诊断列表；没有诊断时什么也不画。
func profileEditorDiagnostics(c *mygoui.Context, p theme.Palette, st *ProfileEditor) {
	if len(st.Diagnostics) == 0 {
		return
	}
	mygoui.Column(c).Gap(theme.SpaceHair).Children(func() {
		mygoui.Text(c, locales.ProfileEditorDiagnostics()).
			FontSize(11).FontWeight(600).TextColor(p.RedText)
		for i, d := range st.Diagnostics {
			if i >= 4 {
				break
			}
			line := d.Line
			if line <= 0 {
				line = 1
			}
			mygoui.Text(c, locales.ProfileEditorLine(line)+"："+d.Message).
				FontSize(11).TextColor(p.RedText).SingleLine()
		}
	})
}

// profileEditorButtons 绘制格式化、保存、锁定与关闭。
func profileEditorButtons(
	c *mygoui.Context, p theme.Palette, st *ProfileEditor, act ProfileEditorActions,
) {
	mygoui.Row(c).Gap(8).AlignItems(mygoui.Center).Children(func() {
		format := widget.SmallButton(c, p, icons.Sparkle, locales.ProfileEditorFormat(), false)
		format.Disabled(st.ReadOnly)
		if format.Clicked() {
			formatProfileEditor(st, act)
		}
		mygoui.Spacer(c)
		save := widget.SmallButton(c, p, icons.Check, locales.ProfileEditorSave(), true)
		save.Disabled(st.ReadOnly)
		if save.Clicked() {
			saveProfileEditor(st, act)
		}
		if widget.SmallButton(c, p, nil, locales.ProfileEditorClose(), false).Clicked() {
			closeProfileEditor(st, act)
		}
	})
}

// saveProfileEditor 调用应用用例保存；成功后才标记缓冲已保存。
func saveProfileEditor(st *ProfileEditor, act ProfileEditorActions) {
	st.Error = ""
	st.Saved = false
	text := st.State.Buffer.String()
	if act.Save == nil {
		return
	}
	if err := act.Save(text); err != nil {
		diags := st.Diagnostics
		if act.Validate != nil {
			diags = act.Validate(text)
		}
		st.SetFailure(err, diags)
		return
	}
	st.Diagnostics = nil
	st.Saved = true
	st.Editable = false
	if st.Remote {
		st.ReadOnly = true
		st.State.ReadOnly = true
	}
	st.State.Buffer.MarkSaved()
	st.State.SetDiagnostics(st.State.Buffer.Version(), nil)
}

// SetFailure 记录保存失败原因与诊断，并在编辑器中高亮错误位置。
func (st *ProfileEditor) SetFailure(err error, diags []app.Diagnostic) {
	st.Error = ""
	if err != nil {
		st.Error = err.Error()
	}
	st.Diagnostics = diags
	if len(diags) > 0 && diags[0].Message != "" {
		st.Error = diags[0].Message
	}
	setEditorDiagnostics(st)
}

// formatProfileEditor 用应用用例格式化正文；失败时保留原文。
func formatProfileEditor(st *ProfileEditor, act ProfileEditorActions) {
	if st.ReadOnly {
		return
	}
	st.Error = ""
	text := st.State.Buffer.String()
	if act.Format == nil {
		return
	}
	formatted, err := act.Format(text)
	if err != nil {
		st.Error = locales.ProfileEditorFormatFailed(err.Error())
		return
	}
	st.State.Buffer.Set(formatted)
	st.Saved = false
	st.Diagnostics = nil
	st.State.SetDiagnostics(st.State.Buffer.Version(), nil)
}

// unlockProfileEditor 解除只读；失败时保持只读并显示原因。
func unlockProfileEditor(st *ProfileEditor, act ProfileEditorActions) {
	st.Error = ""
	if act.Unlock == nil {
		return
	}
	if err := act.Unlock(); err != nil {
		st.Error = err.Error()
		return
	}
	st.ReadOnly = false
	st.Editable = true
	st.State.ReadOnly = false
}

// lockProfileEditor 恢复只读；有未保存修改时先要求保存或放弃。
func lockProfileEditor(st *ProfileEditor, act ProfileEditorActions) {
	st.Error = ""
	if st.State.Buffer.Modified() {
		st.Error = locales.ProfileEditorLockDirty()
		return
	}
	if act.Lock == nil {
		return
	}
	if err := act.Lock(); err != nil {
		st.Error = err.Error()
		return
	}
	st.ReadOnly = true
	st.Editable = false
	st.State.ReadOnly = true
}

// closeProfileEditor 把关闭交给 Shell；没有拦截时直接关闭。
func closeProfileEditor(st *ProfileEditor, act ProfileEditorActions) {
	if act.Close != nil {
		act.Close()
		return
	}
	st.Open = false
}

// setEditorDiagnostics 把行列转换为字节范围后交给编辑器高亮。
func setEditorDiagnostics(st *ProfileEditor) {
	text := st.State.Buffer.String()
	out := make([]editor.Diagnostic, 0, len(st.Diagnostics))
	for _, d := range st.Diagnostics {
		start, end := diagnosticRange(text, d.Line, d.Column)
		out = append(out, editor.Diagnostic{Start: start, End: end, Message: d.Message})
	}
	st.State.SetDiagnostics(st.State.Buffer.Version(), out)
}

// diagnosticRange 返回诊断所在行的字节范围；位置未知时退化为文件开头。
func diagnosticRange(text string, line, column int) (start, end int) {
	if line <= 0 {
		line = 1
	}
	start = 0
	for i := 0; i < line-1; i++ {
		at := strings.IndexByte(text[start:], '\n')
		if at < 0 {
			start = len(text)
			return start, start
		}
		start += at + 1
	}
	end = len(text)
	if at := strings.IndexByte(text[start:], '\n'); at >= 0 {
		end = start + at
	}
	if column > 0 {
		start += column - 1
		if start > end {
			start = end
		}
	}
	if start > end {
		start = end
	}
	return start, end
}

// Unsaved 是「有未保存修改」提示的状态。
type Unsaved struct {
	// Open 控制显示。
	Open bool
	// Error 是保存失败的原因。
	Error string
	// SaveLabel 覆盖保存按钮文案；空时用默认文案。
	SaveLabel string
}

// UnsavedActions 是未保存提示的三个选择。
type UnsavedActions struct {
	// Save 保存并继续；返回错误时提示保持打开。
	Save func() error
	// Discard 放弃修改并继续。
	Discard func()
	// Cancel 留在编辑器。
	Cancel func()
}

// unsavedButtons 绘制取消、放弃与保存三个选择。
func unsavedButtons(c *mygoui.Context, p theme.Palette, st *Unsaved, act UnsavedActions) {
	mygoui.Row(c).Gap(8).Justify(mygoui.End).Children(func() {
		if widget.SmallButton(c, p, nil, locales.UnsavedCancel(), false).Clicked() {
			st.Open = false
			if act.Cancel != nil {
				act.Cancel()
			}
		}
		if widget.SmallButton(c, p, nil, locales.UnsavedDiscard(), false).Clicked() {
			st.Open = false
			if act.Discard != nil {
				act.Discard()
			}
		}
		label := st.SaveLabel
		if label == "" {
			label = locales.UnsavedSave()
		}
		if widget.SmallButton(c, p, icons.Check, label, true).Clicked() {
			st.Error = ""
			if act.Save == nil {
				st.Open = false
				return
			}
			if err := act.Save(); err != nil {
				st.Error = err.Error()
				return
			}
			st.Open = false
		}
	})
}

// UnsavedDialog 渲染保存/放弃/取消提示。
func UnsavedDialog(c *mygoui.Context, st *Unsaved, act UnsavedActions) {
	if !st.Open {
		return
	}
	p := theme.PaletteFor(c)
	open := st.Open
	mygoui.Modal(c, &open, func() {
		mygoui.Column(c).Width(440).Gap(theme.SpaceM).Children(func() {
			mygoui.Text(c, locales.UnsavedTitle()).
				FontSize(theme.TextTitle).
				FontWeight(600).
				TextColor(p.Text)
			mygoui.Text(c, locales.UnsavedBody()).FontSize(theme.TextBody).TextColor(p.TextMuted).Lines(0, 4)
			if st.Error != "" {
				mygoui.Text(c, st.Error).FontSize(theme.TextBody).TextColor(p.RedText).Lines(0, 3)
			}
			unsavedButtons(c, p, st, act)
		})
	})
	if st.Open && !open {
		st.Open = false
		if act.Cancel != nil {
			act.Cancel()
		}
	}
}
