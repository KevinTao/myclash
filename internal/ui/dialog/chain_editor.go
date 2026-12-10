package dialog

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"

	mygoui "github.com/egoist/mygo/ui"
	ggdropdown "github.com/kevintao/goglass/components/dropdown"

	"github.com/myclash/myclash/internal/app"
	"github.com/myclash/myclash/internal/config/chains"
	"github.com/myclash/myclash/internal/ui/icons"
	"github.com/myclash/myclash/internal/ui/theme"
	"github.com/myclash/myclash/internal/ui/widget"
	"github.com/myclash/myclash/locales"
)

// ChainEditor 保存新增或编辑多跳代理链路的草稿。
type ChainEditor struct {
	// Open 控制弹窗显隐。
	Open bool
	// ProfileUID 标识候选节点所属的订阅。
	ProfileUID string
	// OldName 是编辑前的名称，新建时为空。
	OldName string
	// Name 是链路名称草稿。
	Name string
	// Enabled 控制链路是否可用于运行配置。
	Enabled bool
	// Hops 是按流量方向排列的跳点。
	Hops []string
	// SelectedGroups 是允许选用该链路的策略组。
	SelectedGroups map[string]bool
	// EntryCandidates 是入口可选的节点与策略组。
	EntryCandidates []chains.ProxyCandidate
	// HopCandidates 是中转和出口可选的具体节点。
	HopCandidates []chains.ProxyCandidate
	// GroupNames 是订阅中存在的策略组。
	GroupNames []string
	// Error 是保存失败时返回的诊断。
	Error string

	candidates map[string]chains.ProxyCandidate
	savedNames map[string]bool
	test       *chainEditorTest
}

// ChainEditorActions 是链路编辑弹窗的保存与测试回调。
type ChainEditorActions struct {
	// Save 提交草稿，失败时保留弹窗与草稿。
	Save func(in app.ChainEditInput) error
	// Test 从后台测试当前草稿，关闭弹窗或更改跳点时取消。
	Test func(context.Context, app.ChainEditInput) (app.ChainTestResult, error)
}

// Reset 取消探测并释放编辑草稿与候选节点。
func (d *ChainEditor) Reset() {
	d.stopTest()
	*d = ChainEditor{}
}

// NewChainEditorAdd 构造需要用户明确选择入口和出口的新草稿。
func NewChainEditorAdd(view app.ProfileChainsView) ChainEditor {
	return NewChainEditorEdit(view, app.ChainRow{Enabled: true})
}

// NewChainEditorEdit 从已保存链路还原草稿，保留当前订阅中缺失的引用。
func NewChainEditorEdit(view app.ProfileChainsView, row app.ChainRow) ChainEditor {
	d := ChainEditor{
		Open: true, ProfileUID: view.UID, OldName: row.Name, Name: row.Name, Enabled: row.Enabled,
		Hops: slices.Clone(row.Hops), SelectedGroups: make(map[string]bool, len(row.Groups)),
		EntryCandidates: slices.Clone(view.EntryCandidates), HopCandidates: view.HopCandidates,
		GroupNames: view.GroupNames, candidates: make(map[string]chains.ProxyCandidate),
		savedNames: make(map[string]bool, len(view.Chains)),
	}
	for len(d.Hops) < chains.MinHops {
		d.Hops = append(d.Hops, "")
	}
	for _, group := range row.Groups {
		d.SelectedGroups[group] = true
	}
	d.addEarlierChains(view.Chains)
	return d
}

// addEarlierChains 补上注入顺序中已经可见的链路与它们的依赖。
func (d *ChainEditor) addEarlierChains(rows []app.ChainRow) {
	for _, candidate := range d.EntryCandidates {
		d.candidates[candidate.Name] = candidate
	}
	earlier := true
	for _, row := range rows {
		d.savedNames[row.Name] = true
		if row.Name == d.OldName {
			earlier = false
		}
		if !earlier || !row.Enabled || len(row.Hops) < chains.MinHops || len(row.MissingHops) > 0 ||
			row.ConflictGroup != "" || d.candidates[row.Name].Name != "" {
			continue
		}
		candidate := chains.ProxyCandidate{Name: row.Name, Type: "chain", References: []string{row.Hops[0]}}
		d.EntryCandidates = append(d.EntryCandidates, candidate)
		d.candidates[row.Name] = candidate
		for _, group := range row.Groups {
			if candidate := d.candidates[group]; candidate.IsGroup {
				candidate.References = append(slices.Clone(candidate.References), row.Name)
				d.candidates[group] = candidate
			}
		}
	}
}

// ChainEditorDialog 展示流向预览、跳点表单和可选策略组。
func ChainEditorDialog(c *mygoui.Context, d *ChainEditor, act ChainEditorActions) {
	if !d.Open {
		d.stopTest()
		return
	}
	title := locales.ChainsEditorAddTitle()
	if d.OldName != "" {
		title = locales.ChainsEditorEditTitle()
	}
	renderSettingsModal(c, &d.Open, 690, title, d.Error, func(p theme.Palette) {
		_, height := c.Size()
		bodyHeight := height - 184
		if d.test != nil {
			bodyHeight -= 56
		}
		mygoui.Scroll(c).FillWidth().MaxHeight(max(120, bodyHeight)).Gap(theme.SpaceM).Children(func() {
			mygoui.Column(c).FillWidth().Gap(theme.SpaceM).Children(func() {
				chainEditorName(c, p, d)
				mygoui.Column(c).Gap(theme.SpaceXS).Children(func() {
					chainSectionTitle(c, p, locales.ChainsEditorFlowTitle())
					chainFlowStrip(c, p, d.Hops, d.unavailableHops())
				})
				chainEditorHopBuilder(c, p, d)
				chainEditorGroupPicker(c, p, d)
			})
		})
	}, func(p theme.Palette) {
		chainEditorFooter(c, p, d, act)
	})
	if !d.Open {
		d.stopTest()
	}
}

// chainSectionTitle 标记链路表单的主区域。
func chainSectionTitle(c *mygoui.Context, p theme.Palette, label string) {
	mygoui.Text(c, label).FontSize(theme.TextBody).FontWeight(600).TextColor(p.Text)
}

// chainEditorName 绘制链路名称输入及重名提示。
func chainEditorName(c *mygoui.Context, p theme.Palette, d *ChainEditor) {
	mygoui.Column(c).Gap(theme.SpaceXS).Children(func() {
		mygoui.Row(c).Wrap().Gap(theme.SpaceS).AlignItems(mygoui.Center).Children(func() {
			mygoui.Box(c).Grow(1).Children(func() { chainSectionTitle(c, p, locales.ChainsEditorName()) })
			glassCheckbox(c, &d.Enabled, locales.ChainsEditorEnabled()).Tooltip(locales.ChainsEditorEnabledHint())
		})
		glassInput(c, &d.Name, locales.ChainsEditorName(), locales.ChainsEditorNamePlaceholder())
		if name := strings.TrimSpace(d.Name); d.nameTaken(name) {
			chainEditorHint(c, p.RedText, locales.ChainsEditorNameTaken(name))
		}
	})
}

// nameTaken 检查名称是否碰撞即将写入的节点或已保存链路。
func (d *ChainEditor) nameTaken(name string) bool {
	return name != "" && ((name != d.OldName && d.savedNames[name]) ||
		(d.Enabled && d.candidates[name].Name != ""))
}

// chainEditorHopBuilder 按流向展示跳点，新增中转时保留当前出口。
func chainEditorHopBuilder(c *mygoui.Context, p theme.Palette, d *ChainEditor) {
	mygoui.Column(c).Gap(theme.SpaceS).Children(func() {
		chainSectionTitle(c, p, locales.ChainsEditorHopsTitle())
		chainEditorHint(c, p.TextMuted, locales.ChainsEditorHopHint())
		for i := range d.Hops {
			if i == len(d.Hops)-1 {
				add := false
				mygoui.Row(c).Children(func() {
					allowed := d.canAddRelay()
					btn := widget.SmallButton(c, p, icons.Plus, locales.ChainsEditorAddHop(), false)
					btn.Disabled(!allowed)
					if !allowed {
						btn.Opacity(0.55)
					}
					add = allowed && btn.Clicked()
				})
				if add {
					d.Hops = slices.Insert(d.Hops, i, "")
					d.Error = ""
					return
				}
			}
			if !chainEditorHopRow(c.Key(i), p, d, i) {
				return
			}
		}
	})
}

// canAddRelay 判断还有没有可用于新中转的节点及跳数。
func (d *ChainEditor) canAddRelay() bool {
	if len(d.Hops) >= chains.MaxHops {
		return false
	}
	available := 0
	for _, candidate := range d.HopCandidates {
		if candidate.Name != strings.TrimSpace(d.Name) && !slices.Contains(d.Hops, candidate.Name) {
			available++
		}
	}
	needed := 1
	for i, hop := range d.Hops {
		if i > 0 && hop == "" {
			needed++
		}
	}
	return available >= needed
}

// chainEditorHopRow 绘制一跳及其调整动作。删除后停止绘制旧顺序。
func chainEditorHopRow(c *mygoui.Context, p theme.Palette, d *ChainEditor, index int) bool {
	role, fg, bg, border := hopVisualStyle(p, index, len(d.Hops), false)
	remove := false
	mygoui.Column(c).Background(p.CardSubtle).Border(1, p.CardBorder).
		Radius(theme.RadiusRow).Padding(8, 10).Gap(theme.SpaceXS).Children(func() {
		mygoui.Row(c).Gap(theme.SpaceS).AlignItems(mygoui.Center).Children(func() {
			mygoui.Box(c).Width(74).Shrink(0).Children(func() { widget.Pill(c, p, role, fg, bg, border) })
			mygoui.Box(c).Grow(1).MinWidth(0).Children(func() { chainEditorHopSelect(c, p, d, index, role) })
			up := chainHopButton(c, p, icons.ArrowUp, locales.ChainsEditorMoveUp(), d.canMoveHop(index, index-1))
			down := chainHopButton(c, p, icons.ArrowDown, locales.ChainsEditorMoveDown(), d.canMoveHop(index, index+1))
			switch {
			case up:
				d.Hops[index], d.Hops[index-1] = d.Hops[index-1], d.Hops[index]
				d.Error = ""
			case down:
				d.Hops[index], d.Hops[index+1] = d.Hops[index+1], d.Hops[index]
				d.Error = ""
			}
			if len(d.Hops) > chains.MinHops {
				remove = chainHopButton(c, p, icons.Close, locales.ChainsEditorRemoveHop(), index > 0 && index < len(d.Hops)-1)
			}
		})
	})
	if remove {
		d.Hops = slices.Delete(d.Hops, index, index+1)
		d.Error = ""
	}
	return !remove
}

// chainHopButton 绘制带辅助功能名称的跳点操作按钮。
func chainHopButton(c *mygoui.Context, p theme.Palette, icon *mygoui.SVG, label string, enabled bool) bool {
	b := widget.IconButton(c, p, icon, label, false).Disabled(!enabled)
	if !enabled {
		b.Opacity(0.32)
	}
	return enabled && b.Clicked()
}

// canMoveHop 约束策略组或已有链路留在入口，并支持在节点之间调整顺序。
func (d *ChainEditor) canMoveHop(from, to int) bool {
	if to < 0 || to >= len(d.Hops) || d.Hops[from] == d.Hops[to] {
		return false
	}
	if from == 0 {
		return d.canLeaveEntry(d.Hops[from])
	}
	if to == 0 {
		return d.canLeaveEntry(d.Hops[to])
	}
	return true
}

// canLeaveEntry 让新编排中的已有链路和策略组保留在入口位置。
func (d *ChainEditor) canLeaveEntry(name string) bool {
	return name == "" || (d.validHop(1, name) && d.candidates[name].Type != "chain")
}

// validHop 判断当前名称能否用于指定跳点。
func (d *ChainEditor) validHop(index int, name string) bool {
	candidate, ok := d.candidates[name]
	return ok && (index == 0 || !candidate.IsGroup)
}

// unavailableHops 标记当前订阅无法解析的跳点。
func (d *ChainEditor) unavailableHops() []string {
	var missing []string
	for i, hop := range d.Hops {
		if hop != "" && !d.validHop(i, hop) {
			missing = append(missing, hop)
		}
	}
	return missing
}

// hopOptions 保留已选择的值，并排除其他跳点已占用的候选项。
func (d *ChainEditor) hopOptions(index int) ([]string, []ggdropdown.Item) {
	options := d.HopCandidates
	if index == 0 {
		options = d.EntryCandidates
	}
	current := d.Hops[index]
	blocked := make(map[string]bool, len(d.Hops))
	for i, hop := range d.Hops {
		if i != index {
			blocked[hop] = true
		}
	}
	names := make([]string, 0, len(options)+1)
	items := make([]ggdropdown.Item, 0, len(options)+1)
	if current != "" && (!d.validHop(index, current) || (index > 0 && d.candidates[current].Type == "chain")) {
		names = append(names, current)
		items = append(items, ggdropdown.Item{Label: current})
	}
	for _, candidate := range options {
		if candidate.Name != current && (blocked[candidate.Name] || candidate.Name == strings.TrimSpace(d.Name)) {
			continue
		}
		section := locales.ChainsEditorProxyOptions()
		switch {
		case candidate.IsGroup:
			section = locales.ChainsEditorGroupsOptions()
		case candidate.Type == "chain":
			section = locales.ChainsManagerTitle()
		}
		names = append(names, candidate.Name)
		items = append(items, ggdropdown.Item{Label: candidate.Name, Group: section})
	}
	return names, items
}

// chainEditorHopSelect 绘制可搜索的跳点选择器及现有无效引用提示。
func chainEditorHopSelect(c *mygoui.Context, p theme.Palette, d *ChainEditor, index int, role string) {
	names, items := d.hopOptions(index)
	selected := slices.Index(names, d.Hops[index])
	unavailable := d.Hops[index] != "" && !d.validHop(index, d.Hops[index])
	placeholder := locales.ChainsEditorSelectHop()
	if len(names) == 0 {
		placeholder = locales.ChainsEditorNoCandidates()
	}
	ggdropdown.New(c, &selected, items, ggdropdown.SM, ggdropdown.Searchable(true),
		ggdropdown.Name(fmt.Sprintf("%d · %s", index+1, role)), ggdropdown.Placeholder(placeholder),
		ggdropdown.Invalid(d.Enabled && unavailable), ggdropdown.Disabled(len(names) == 0),
		ggdropdown.MaxHeight(240)).FillWidth()
	if selected >= 0 && selected < len(names) && d.Hops[index] != names[selected] {
		d.Hops[index] = names[selected]
		d.Error = ""
	}
	if d.Hops[index] != "" && !d.validHop(index, d.Hops[index]) {
		chainEditorHint(c, p.OrangeText, locales.ChainsEditorUnavailableHop(d.Hops[index]))
	}
}

// chainEditorGroupPicker 显示可选的使用范围，以及回环和缺失组提示。
func chainEditorGroupPicker(c *mygoui.Context, p theme.Palette, d *ChainEditor) {
	groups := d.groupOptions()
	reachable := d.entryDependencies()
	mygoui.Column(c).Gap(theme.SpaceXS).Children(func() {
		chainSectionTitle(c, p, locales.ChainsEditorGroupsTitle())
		if len(groups) == 0 {
			chainEditorHint(c, p.TextMuted, locales.ChainsGlobalOnly())
			return
		}
		chainEditorHint(c, p.TextMuted, locales.ChainsEditorGroupsHint())
		for _, group := range groups {
			checked := d.SelectedGroups[group]
			missing := !slices.Contains(d.GroupNames, group)
			loop := reachable[group]
			mygoui.Row(c.Key(group)).Wrap().Gap(theme.SpaceXS).AlignItems(mygoui.Center).Children(func() {
				cb := glassCheckbox(c, &checked, group)
				cb.Disabled(!checked && (missing || loop))
				if checked != d.SelectedGroups[group] {
					if checked {
						d.SelectedGroups[group] = true
					} else {
						delete(d.SelectedGroups, group)
					}
					d.Error = ""
				}
				switch {
				case missing:
					chainEditorHint(c, p.OrangeText, locales.ChainsEditorUnavailableGroup())
				case loop:
					chainEditorHint(c, p.OrangeText, locales.ChainsEditorLoopGroup())
				}
			})
		}
	})
}

// entryDependencies 返回入口能够拨号到的节点和策略组。
func (d *ChainEditor) entryDependencies() map[string]bool {
	return chains.ReachableFrom(d.Hops[0], func(name string) []string { return d.candidates[name].References })
}

// groupOptions 保留候选顺序，并补上当前订阅缺失的既有目标组。
func (d *ChainEditor) groupOptions() []string {
	groups := slices.Clone(d.GroupNames)
	for _, group := range slices.Sorted(maps.Keys(d.SelectedGroups)) {
		if d.SelectedGroups[group] && !slices.Contains(groups, group) {
			groups = append(groups, group)
		}
	}
	return groups
}

// chainEditorHint 绘制能随弹窗宽度换行的提示。
func chainEditorHint(c *mygoui.Context, color mygoui.Color, label string) {
	mygoui.Text(c, label).MinWidth(0).Shrink(1).Lines(0, 3).FontSize(theme.TextSmall).TextColor(color)
}

// validation 返回必须修正后才能提交的第一项问题。
func (d *ChainEditor) validation() string {
	name := strings.TrimSpace(d.Name)
	if name == "" {
		return locales.ChainsEditorNameRequired()
	}
	if d.nameTaken(name) {
		return locales.ChainsEditorNameTaken(name)
	}
	if slices.Contains(d.Hops, "") {
		return locales.ChainsEditorHopsRequired()
	}
	if err := chains.ValidateChain(d.buildInput().Chain); err != nil {
		return err.Error()
	}
	if d.Enabled {
		if missing := d.unavailableHops(); len(missing) > 0 {
			return locales.ChainsEditorUnavailableHop(missing[0])
		}
		reachable := d.entryDependencies()
		for _, group := range d.groupOptions() {
			if !d.SelectedGroups[group] {
				continue
			}
			if !slices.Contains(d.GroupNames, group) {
				return locales.ChainsEditorFixMissingGroup(group)
			}
			if reachable[group] {
				return locales.ChainsEditorFixLoopGroup(group)
			}
		}
	}
	return ""
}

// chainEditorFooter 固定显示保存动作与尚未通过的校验。
func chainEditorFooter(c *mygoui.Context, p theme.Palette, d *ChainEditor, act ChainEditorActions) {
	d.updateTest(c)
	issue := d.validation()
	mygoui.Column(c).FillWidth().Gap(theme.SpaceXS).Children(func() {
		chainTestStatus(c, p, d.test)
		mygoui.Row(c).Wrap().Gap(theme.SpaceS).AlignItems(mygoui.Center).Justify(mygoui.End).Children(func() {
			chainTestButton(c, p, d, act)
			chainEditorSaveActions(c, p, d, act, issue)
		})
	})
}

// chainEditorSaveActions 保持保存与关闭动作独立于测试结果。
func chainEditorSaveActions(c *mygoui.Context, p theme.Palette, d *ChainEditor, act ChainEditorActions, issue string) {
	if issue != "" {
		mygoui.Box(c).Grow(1).MinWidth(0).Children(func() { chainEditorHint(c, p.TextMuted, issue) })
	}
	if widget.SmallButton(c, p, nil, locales.ActionCancel(), false).Clicked() {
		d.Open = false
	}
	save := widget.SmallButton(c, p, nil, locales.ChainsEditorSave(), issue == "")
	save.Disabled(issue != "")
	if issue != "" {
		save.Opacity(0.55)
	}
	if save.Clicked() && issue == "" && act.Save != nil {
		if d.test != nil && d.test.waiting != nil {
			d.stopTest()
		}
		if err := act.Save(d.buildInput()); err != nil {
			d.Error = err.Error()
			return
		}
		d.Open = false
	}
}

// buildInput 将有效跳点及用户选中的组写入提交结构。
func (d *ChainEditor) buildInput() app.ChainEditInput {
	groups := slices.DeleteFunc(d.groupOptions(), func(group string) bool { return !d.SelectedGroups[group] })
	return app.ChainEditInput{
		ProfileUID: d.ProfileUID, OldName: d.OldName,
		Chain: chains.Chain{Name: strings.TrimSpace(d.Name), Enabled: d.Enabled, Hops: slices.Clone(d.Hops), Groups: groups},
	}
}
