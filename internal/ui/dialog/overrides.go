package dialog

import (
	mygoui "github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"github.com/myclash/myclash/internal/app"
	"github.com/myclash/myclash/internal/ui/icons"
	"github.com/myclash/myclash/internal/ui/theme"
	"github.com/myclash/myclash/internal/ui/widget"
	"github.com/myclash/myclash/locales"
)

// 覆写对话框的两个页签。
const (
	overrideTabGlobal = iota
	overrideTabProfile
)

// DefaultScriptPlaceholder 是新建空白脚本覆写时的示例注释模板。
const DefaultScriptPlaceholder = "// function main(config, profileName) {\n" +
	"//   return config;\n// }\n"

// OverridesLayer 是一层覆写在对话框里的编辑状态。
type OverridesLayer struct {
	// Merge 与 Script 是编辑器缓冲区；打开时由 NewOverrides 创建。
	Merge, Script string
	// MergeEnabled 与 ScriptEnabled 是启用开关。
	MergeEnabled, ScriptEnabled bool
	// MergeState 与 ScriptState 是两个编辑器的状态。
	MergeState, ScriptState *editor.State
}

// Overrides 是覆写对话框的界面状态。
type Overrides struct {
	// Open 控制对话框显示。
	Open bool
	// Tab 是当前页签：0 全局，1 当前配置。
	Tab int
	// UID 与 ProfileName 是配置级覆写的目标；没有当前配置时为空。
	UID, ProfileName string
	// Global 与 Profile 是两层的编辑状态。
	Global, Profile OverridesLayer
	// Error 是最近一次保存失败的可读原因，含阶段与行号。
	Error string
	// Saved 表示上次保存成功且之后没有改动。
	Saved bool
}

// OverridesValues 是保存时提交的两层内容与开关。
type OverridesValues struct {
	// UID 是配置级覆写的目标。
	UID string
	// Global 与 Profile 是两层的值。
	Global, Profile app.OverrideLayer
}

// OverridesActions 是覆写对话框触发的动作。
type OverridesActions struct {
	// Save 保存两层覆写；返回错误时保持打开并显示阶段与行号。
	Save func(OverridesValues) error
	// Close 请求关闭。
	Close func()
}

// NewOverrides 用已读取的数据创建对话框状态。
func NewOverrides(vm app.OverridesEdit) *Overrides {
	return &Overrides{
		Open: true, Tab: overrideTabGlobal,
		UID: vm.UID, ProfileName: vm.ProfileName,
		Global:  newOverridesLayer(vm.Global),
		Profile: newOverridesLayer(vm.Profile),
	}
}

// newOverridesLayer 创建一层覆写的编辑状态。
func newOverridesLayer(v app.OverrideLayer) OverridesLayer {
	return OverridesLayer{
		Merge: v.Merge, Script: v.Script,
		MergeEnabled: v.MergeEnabled, ScriptEnabled: v.ScriptEnabled,
		MergeState:  newMergeEditor(v.Merge),
		ScriptState: newScriptEditor(v.Script),
	}
}

// newMergeEditor 创建一个带行号与 YAML 高亮的编辑器。
func newMergeEditor(text string) *editor.State {
	st := &editor.State{Buffer: editor.NewBuffer(text), LineNumbers: editor.LineNumbersOn}
	st.Buffer.SetLanguage(editor.LanguageFor("config.yaml"))
	return st
}

// newScriptEditor 创建一个带行号与 JS 高亮的脚本编辑器；空白时预填模板。
func newScriptEditor(text string) *editor.State {
	initial := text
	if initial == "" {
		initial = DefaultScriptPlaceholder
	}
	st := &editor.State{Buffer: editor.NewBuffer(initial), LineNumbers: editor.LineNumbersOn}
	st.Buffer.SetLanguage(editor.LanguageFor("script.js"))
	return st
}

// OverridesDialog 渲染全局/配置级两层覆写的编辑对话框。
func OverridesDialog(c *mygoui.Context, st *Overrides, act OverridesActions) {
	if !st.Open {
		return
	}
	st.ensureStates()
	p := theme.PaletteFor(c)

	open := st.Open
	mygoui.Modal(c, &open, func() {
		mygoui.Column(c).Width(980).Height(680).Gap(10).Children(func() {
			overridesHeader(c, p, st)
			mygoui.Tabs(c, &st.Tab, locales.OverridesGlobal(), locales.OverridesProfile())
			if st.Tab == overrideTabProfile && st.UID == "" {
				mygoui.Text(c, locales.OverridesNoProfile()).
					FontSize(11.5).TextColor(p.TextMuted).Lines(0, 2)
			} else {
				overridesLayerView(c, p, st.activeLayer())
			}
			if st.Error != "" {
				mygoui.Text(c, st.Error).FontSize(theme.TextBody).TextColor(p.RedText).Lines(0, 3)
			} else if st.Saved && !st.isDirty() {
				mygoui.Text(c, locales.OverridesSaved()).FontSize(theme.TextBody).TextColor(p.GreenText)
			}
			mygoui.Box(c).Height(1).Background(p.Separator)
			overridesButtons(c, p, st, act)
		})
	})
	if st.Open && !open {
		closeOverrides(st, act)
	}
}

// activeLayer 返回当前页签对应的层。
func (st *Overrides) activeLayer() *OverridesLayer {
	if st.Tab == overrideTabProfile {
		return &st.Profile
	}
	return &st.Global
}

// ensureStates 在状态缺失时创建空编辑器，避免视图因 nil 崩溃。
func (st *Overrides) ensureStates() {
	if st.Tab != overrideTabProfile {
		st.Tab = overrideTabGlobal
	}
	if st.Global.MergeState == nil {
		st.Global.MergeState = newMergeEditor(st.Global.Merge)
	}
	if st.Global.ScriptState == nil {
		st.Global.ScriptState = newScriptEditor(st.Global.Script)
	}
	if st.Profile.MergeState == nil {
		st.Profile.MergeState = newMergeEditor(st.Profile.Merge)
	}
	if st.Profile.ScriptState == nil {
		st.Profile.ScriptState = newScriptEditor(st.Profile.Script)
	}
}

// overridesHeader 绘制标题、目标配置与层级说明。
func overridesHeader(c *mygoui.Context, p theme.Palette, st *Overrides) {
	mygoui.Row(c).Gap(12).AlignItems(mygoui.Center).Children(func() {
		widget.IconTile(c, 40, 12, p.Accent, p.Purple, p.AccentText, icons.File, 20)
		mygoui.Column(c).Grow(1).Gap(theme.SpaceHair).Children(func() {
			mygoui.Text(c, locales.OverridesTitle()).
				FontSize(theme.TextTitle).
				FontWeight(600).
				TextColor(p.Text)
			subtitle := locales.OverridesGlobalHint()
			if st.ProfileName != "" {
				subtitle = locales.OverridesProfileHint(st.ProfileName)
			}
			mygoui.Text(c, subtitle).FontSize(theme.TextBody).TextColor(p.TextMuted).SingleLine()
		})
	})
}

// overridesLayerView 绘制一层覆写的 Merge 与 Script 两个编辑器。
func overridesLayerView(c *mygoui.Context, p theme.Palette, layer *OverridesLayer) {
	overridesEditorLabel(
		c, p, locales.OverridesMerge(), locales.OverridesEnableMerge(), &layer.MergeEnabled,
	)
	editor.View(c, layer.MergeState).FillWidth().Height(200)
	mygoui.Box(c).Height(1).Background(p.Separator)
	overridesEditorLabel(
		c, p, locales.OverridesScript(), locales.OverridesEnableScript(), &layer.ScriptEnabled,
	)
	editor.View(c, layer.ScriptState).FillWidth().Height(200)
}

// overridesEditorLabel 绘制编辑器标题与启用开关。
func overridesEditorLabel(
	c *mygoui.Context, p theme.Palette, label, toggle string, on *bool,
) {
	mygoui.Row(c).Gap(10).AlignItems(mygoui.Center).Children(func() {
		mygoui.Text(c, label).FontSize(theme.TextBody).FontWeight(600).TextColor(p.Text)
		mygoui.Spacer(c)
		mygoui.Checkbox(c, on, toggle)
	})
}

// overridesButtons 绘制关闭与保存。
func overridesButtons(c *mygoui.Context, p theme.Palette, st *Overrides, act OverridesActions) {
	mygoui.Row(c).Gap(8).AlignItems(mygoui.Center).Children(func() {
		mygoui.Spacer(c)
		if widget.SmallButton(c, p, nil, locales.OverridesClose(), false).Clicked() {
			closeOverrides(st, act)
		}
		if widget.SmallButton(c, p, icons.Check, locales.OverridesSave(), true).Clicked() {
			saveOverrides(st, act)
		}
	})
}

// Save 收集两层内容并尝试保存；保存成功返回 true，失败留在对话框显示错误。
func (st *Overrides) Save(act OverridesActions) bool {
	return saveOverrides(st, act)
}

// Dirty 报告两层覆写编辑器是否存在未保存修改。
func (st *Overrides) Dirty() bool {
	return st.isDirty()
}

// saveOverrides 收集两层内容并调用应用用例；失败保留编辑状态。
func saveOverrides(st *Overrides, act OverridesActions) bool {
	st.Error = ""
	st.Saved = false
	if act.Save == nil {
		return true
	}
	values := OverridesValues{
		UID:     st.UID,
		Global:  st.Global.values(),
		Profile: st.Profile.values(),
	}
	if err := act.Save(values); err != nil {
		st.Error = err.Error()
		return false
	}
	st.Global.markSaved()
	st.Profile.markSaved()
	st.Saved = true
	return true
}

// values 把编辑状态转成应用层的数据。
func (l OverridesLayer) values() app.OverrideLayer {
	return app.OverrideLayer{
		Merge:         l.text(l.Merge, l.MergeState, false),
		Script:        l.text(l.Script, l.ScriptState, true),
		MergeEnabled:  l.MergeEnabled,
		ScriptEnabled: l.ScriptEnabled,
	}
}

// text 优先取编辑器缓冲，其次用打开时的内容；未修改的空白脚本占位符视为空串。
func (l OverridesLayer) text(fallback string, st *editor.State, isScript bool) string {
	if st == nil {
		return fallback
	}
	body := st.Buffer.String()
	if isScript && !st.Buffer.Modified() && body == DefaultScriptPlaceholder {
		return fallback
	}
	return body
}

// markSaved 清除两个缓冲的未保存标记。
func (l *OverridesLayer) markSaved() {
	if l.MergeState != nil {
		l.MergeState.Buffer.MarkSaved()
	}
	if l.ScriptState != nil {
		l.ScriptState.Buffer.MarkSaved()
	}
}

// isDirty 判断任一层是否有未保存修改。
func (st *Overrides) isDirty() bool {
	for _, l := range []*OverridesLayer{&st.Global, &st.Profile} {
		if l.MergeState != nil && l.MergeState.Buffer.Modified() {
			return true
		}
		if l.ScriptState != nil && l.ScriptState.Buffer.Modified() {
			return true
		}
	}
	return false
}

// closeOverrides 把关闭交给调用方；没有回调时直接关闭。
func closeOverrides(st *Overrides, act OverridesActions) {
	if act.Close != nil {
		act.Close()
		return
	}
	st.Open = false
}
