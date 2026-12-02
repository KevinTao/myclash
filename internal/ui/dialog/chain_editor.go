package dialog

import (
	"fmt"
	"slices"
	"strings"

	mygoui "github.com/egoist/mygo/ui"

	"github.com/myclash/myclash/internal/app"
	"github.com/myclash/myclash/internal/config/chains"
	"github.com/myclash/myclash/internal/ui/icons"
	"github.com/myclash/myclash/internal/ui/theme"
	"github.com/myclash/myclash/internal/ui/widget"
	"github.com/myclash/myclash/locales"
)

// ChainEditor 是可视化新增/编辑多跳链式代理弹窗的状态。
type ChainEditor struct {
	// Open 控制弹窗显隐。
	Open bool
	// Editing 为真表示编辑已有链路，为假表示新建链路。
	Editing bool
	// ProfileUID 是目标配置 UID；为空时使用当前生效配置。
	ProfileUID string
	// OldName 是编辑前的原链路名称。
	OldName string
	// Name 是链式节点名称草稿。
	Name string
	// Enabled 控制是否启用该链式节点。
	Enabled bool
	// Hops 是当前编排的跳点序列（本机 → Hops[0] → ... → Hops[N-1] → 目标）。
	Hops []string
	// SelectedGroups 记录勾选注入的目标策略组。
	SelectedGroups map[string]bool
	// EntryCandidates 是第 1 跳可选节点与策略组。
	EntryCandidates []chains.ProxyCandidate
	// HopCandidates 是第 2..N 跳可选具体代理节点。
	HopCandidates []chains.ProxyCandidate
	// GroupNames 是当前配置中的策略组列表。
	GroupNames []string
	// Error 是校验或保存失败的行内提示。
	Error string
}

// ChainEditorActions 是可视化链式节点编辑弹窗的保存回调。
type ChainEditorActions struct {
	// Save 提交新建或更新请求；返回错误时保持弹窗打开并显示原因。
	Save func(in app.ChainEditInput) error
}

// NewChainEditorAdd 构造新建链式代理弹窗的初始状态。
func NewChainEditorAdd(view app.ProfileChainsView) ChainEditor {
	hops := defaultInitialHops(view.EntryCandidates, view.HopCandidates)
	groups := make(map[string]bool)
	if len(view.GroupNames) > 0 && (len(hops) == 0 || view.GroupNames[0] != hops[0]) {
		groups[view.GroupNames[0]] = true
	}
	return ChainEditor{
		Open:            true,
		ProfileUID:      view.UID,
		Enabled:         true,
		Hops:            hops,
		SelectedGroups:  groups,
		EntryCandidates: view.EntryCandidates,
		HopCandidates:   view.HopCandidates,
		GroupNames:      view.GroupNames,
	}
}

// NewChainEditorEdit 构造编辑已有链式代理弹窗的初始状态。
func NewChainEditorEdit(view app.ProfileChainsView, row app.ChainRow) ChainEditor {
	groups := make(map[string]bool, len(row.Groups))
	for _, g := range row.Groups {
		groups[g] = true
	}
	hops := slices.Clone(row.Hops)
	for len(hops) < chains.MinHops {
		hops = append(hops, nextAvailableHop(hops, view.HopCandidates))
	}
	return ChainEditor{
		Open:            true,
		Editing:         true,
		ProfileUID:      view.UID,
		OldName:         row.Name,
		Name:            row.Name,
		Enabled:         row.Enabled,
		Hops:            hops,
		SelectedGroups:  groups,
		EntryCandidates: view.EntryCandidates,
		HopCandidates:   view.HopCandidates,
		GroupNames:      view.GroupNames,
	}
}

// ChainEditorDialog 绘制可视化多跳链式代理编辑弹窗。
func ChainEditorDialog(c *mygoui.Context, d *ChainEditor, act ChainEditorActions) {
	if !d.Open {
		return
	}
	p := theme.PaletteFor(c)
	title := locales.ChainsEditorAddTitle()
	if d.Editing {
		title = locales.ChainsEditorEditTitle()
	}
	mygoui.Modal(c, &d.Open, func() {
		mygoui.Column(c).Width(680).MaxHeight(640).Gap(theme.SpaceM).Children(func() {
			mygoui.Text(c, title).FontSize(theme.TextTitle).FontWeight(600).TextColor(p.Text)
			mygoui.Scroll(c).Grow(1).MinHeight(0).Children(func() {
				mygoui.Column(c).Gap(theme.SpaceM).Padding(0, 4, 0, 0).Children(func() {
					chainEditorBasics(c, p, d)
					chainEditorFlowPreview(c, p, d)
					chainEditorHopBuilder(c, p, d)
					chainEditorGroupPicker(c, p, d)
				})
			})
			if d.Error != "" {
				mygoui.Text(c, d.Error).FontSize(theme.TextSmall).TextColor(p.RedText).Lines(0, 3)
			}
			mygoui.Box(c).Height(1).Background(p.Separator)
			chainEditorFooter(c, p, d, act)
		})
	})
}

// chainEditorBasics 绘制链式节点名称输入框与立即启用复选框。
func chainEditorBasics(c *mygoui.Context, p theme.Palette, d *ChainEditor) {
	mygoui.Column(c).Gap(theme.SpaceS).Children(func() {
		mygoui.Column(c).Gap(4).Children(func() {
			mygoui.Text(c, locales.ChainsEditorName()).FontSize(theme.TextMicro).TextColor(p.TextMuted)
			glassInput(c, &d.Name, locales.ChainsEditorName(), locales.ChainsEditorNamePlaceholder())
		})
		glassCheckbox(c, &d.Enabled, locales.ChainsEditorEnabled())
	})
}

// chainEditorFlowPreview 绘制随编辑实时更新的可视化链路拓扑预览。
func chainEditorFlowPreview(c *mygoui.Context, p theme.Palette, d *ChainEditor) {
	mygoui.Column(c).Gap(4).Children(func() {
		mygoui.Text(c, locales.ChainsEditorFlowTitle()).FontSize(theme.TextMicro).TextColor(p.TextMuted)
		chainFlowStrip(c, p, d.Hops, nil)
	})
}

// chainEditorHopBuilder 绘制逐跳节点编排列表，支持添加、移除与上下调整顺序。
func chainEditorHopBuilder(c *mygoui.Context, p theme.Palette, d *ChainEditor) {
	if len(d.HopCandidates) == 0 || len(d.EntryCandidates) == 0 {
		mygoui.Row(c).
			Background(p.RedSoft).
			Radius(theme.RadiusRow).
			Padding(10, 12).
			Children(func() {
				mygoui.Text(c, locales.ChainsEditorNoCandidates()).
					FontSize(theme.TextSmall).TextColor(p.RedText).Lines(0, 2)
			})
		return
	}
	entryNames := candidateNames(d.EntryCandidates)
	hopNames := candidateNames(d.HopCandidates)
	candMeta := candidateMap(d.EntryCandidates)

	mygoui.Column(c).Gap(theme.SpaceXS).Children(func() {
		mygoui.Row(c).AlignItems(mygoui.Center).Children(func() {
			mygoui.Text(c, locales.ChainsEditorHopHint()).
				FontSize(theme.TextMicro).TextColor(p.TextMuted).Grow(1).Lines(0, 2)
			canAdd := len(d.Hops) < chains.MaxHops
			addBtn := widget.SmallButton(c, p, icons.Plus, locales.ChainsEditorAddHop(), false)
			addBtn.Disabled(!canAdd)
			if addBtn.Clicked() && canAdd {
				d.Hops = append(d.Hops, nextAvailableHop(d.Hops, d.HopCandidates))
			}
		})

		removeIdx := -1
		for i := 0; i < len(d.Hops); i++ {
			if i > 0 {
				mygoui.Row(c).Padding(0, 0, 0, 22).Children(func() {
					mygoui.Text(c, "↓").FontSize(theme.TextSmall).FontWeight(600).TextColor(p.TextFaint)
				})
			}
			options := hopNames
			if i == 0 {
				options = entryNames
			}
			options = ensureStringOption(options, d.Hops[i])
			if d.Hops[i] == "" && len(options) > 0 {
				d.Hops[i] = options[0]
			}
			role, fg, bg, border := hopVisualStyle(p, i, len(d.Hops), false)
			stepTag := fmt.Sprintf("%d · %s", i+1, role)
			meta := candMeta[d.Hops[i]]

			mygoui.Row(c).
				Background(p.CardSubtle).
				Border(1, p.CardBorder).
				Radius(theme.RadiusRow).
				Padding(8, 10).
				Gap(theme.SpaceS).
				AlignItems(mygoui.Center).
				Children(func() {
					mygoui.Row(c).
						Background(bg).
						Border(1, border).
						Radius(theme.RadiusPill).
						Padding(3, 8).
						MinWidth(82).
						Justify(mygoui.Center).
						Children(func() {
							mygoui.Text(c, stepTag).
								FontSize(theme.TextMicro).FontWeight(600).TextColor(fg).SingleLine()
						})

					mygoui.Box(c).Grow(1).MinWidth(0).Children(func() {
						glassSelect(c, &d.Hops[i], options, stepTag)
					})

					if meta.Type != "" {
						pillFg, pillBg := p.TextMuted, p.Fill
						if meta.IsGroup {
							pillFg, pillBg = p.AccentInk, p.AccentSoft
						}
						widget.Pill(c, p, strings.ToUpper(meta.Type), pillFg, pillBg, mygoui.Transparent)
					}

					canUp := i > 0 && !(i == 1 && candMeta[d.Hops[0]].IsGroup)
					upBtn := widget.SmallButton(c, p, icons.ArrowUp, "", false)
					upBtn.Tooltip(locales.ChainsEditorMoveUp()).Disabled(!canUp)
					if upBtn.Clicked() && canUp {
						d.Hops[i-1], d.Hops[i] = d.Hops[i], d.Hops[i-1]
					}

					canDown := i < len(d.Hops)-1 && !(i == 0 && candMeta[d.Hops[0]].IsGroup)
					downBtn := widget.SmallButton(c, p, icons.ArrowDown, "", false)
					downBtn.Tooltip(locales.ChainsEditorMoveDown()).Disabled(!canDown)
					if downBtn.Clicked() && canDown {
						d.Hops[i+1], d.Hops[i] = d.Hops[i], d.Hops[i+1]
					}

					canRemove := len(d.Hops) > chains.MinHops
					rmBtn := widget.SmallButton(c, p, icons.Close, "", false)
					rmBtn.Tooltip(locales.ChainsEditorRemoveHop()).Disabled(!canRemove)
					if rmBtn.Clicked() && canRemove {
						removeIdx = i
					}
				})
		}
		if removeIdx >= 0 && removeIdx < len(d.Hops) && len(d.Hops) > chains.MinHops {
			d.Hops = slices.Delete(d.Hops, removeIdx, removeIdx+1)
		}
	})
}

// chainEditorGroupPicker 绘制目标策略组复选网格，并自动屏蔽入口策略组避免循环代理。
func chainEditorGroupPicker(c *mygoui.Context, p theme.Palette, d *ChainEditor) {
	if len(d.GroupNames) == 0 {
		return
	}
	if d.SelectedGroups == nil {
		d.SelectedGroups = make(map[string]bool)
	}
	entryHop := ""
	if len(d.Hops) > 0 {
		entryHop = d.Hops[0]
	}
	// 若用户把入口跳点改成了某个已勾选的策略组，自动取消勾选避免循环代理。
	if entryHop != "" && d.SelectedGroups[entryHop] {
		delete(d.SelectedGroups, entryHop)
	}

	mygoui.Column(c).Gap(6).Children(func() {
		mygoui.Text(c, locales.ChainsEditorGroupsTitle()).
			FontSize(theme.TextMicro).FontWeight(600).TextColor(p.TextMuted)
		mygoui.Text(c, locales.ChainsEditorGroupsHint()).
			FontSize(theme.TextMicro).TextColor(p.TextFaint)
		mygoui.Column(c).
			Background(p.CardSubtle).
			Border(1, p.CardBorder).
			Radius(theme.RadiusRow).
			Padding(8, 10).
			Gap(6).
			Children(func() {
				const perRow = 3
				for start := 0; start < len(d.GroupNames); start += perRow {
					end := min(start+perRow, len(d.GroupNames))
					mygoui.Row(c).Gap(theme.SpaceM).Children(func() {
						for _, gName := range d.GroupNames[start:end] {
							checked := d.SelectedGroups[gName]
							disabled := gName == entryHop
							mygoui.Box(c).Grow(1).Basis(0).MinWidth(0).Children(func() {
								cb := glassCheckbox(c, &checked, gName)
								cb.Disabled(disabled)
							})
							if !disabled {
								if checked {
									d.SelectedGroups[gName] = true
								} else {
									delete(d.SelectedGroups, gName)
								}
							}
						}
					})
				}
			})
	})
}

// chainEditorFooter 绘制编辑弹窗底部的取消与保存按钮。
func chainEditorFooter(
	c *mygoui.Context, p theme.Palette, d *ChainEditor, act ChainEditorActions,
) {
	mygoui.Row(c).Gap(theme.SpaceS).Justify(mygoui.End).Children(func() {
		if widget.SmallButton(c, p, nil, locales.ActionCancel(), false).Clicked() {
			d.Open = false
		}
		saveDisabled := len(d.HopCandidates) == 0 || len(d.EntryCandidates) == 0
		saveBtn := widget.SmallButton(c, p, nil, locales.ChainsEditorSave(), true)
		saveBtn.Disabled(saveDisabled)
		if saveBtn.Clicked() && !saveDisabled {
			d.Error = ""
			if act.Save != nil {
				if err := act.Save(d.buildInput()); err != nil {
					d.Error = err.Error()
					return
				}
			}
			d.Open = false
		}
	})
}

// buildInput 将弹窗草稿组装为 app.ChainEditInput。
func (d *ChainEditor) buildInput() app.ChainEditInput {
	var groups []string
	for _, gName := range d.GroupNames {
		if d.SelectedGroups[gName] {
			groups = append(groups, gName)
		}
	}
	return app.ChainEditInput{
		ProfileUID: d.ProfileUID,
		OldName:    d.OldName,
		Chain: chains.Chain{
			Name:    strings.TrimSpace(d.Name),
			Enabled: d.Enabled,
			Hops:    slices.Clone(d.Hops),
			Groups:  groups,
		},
	}
}

// defaultInitialHops 为新建链式节点挑选默认的两跳初始候选。
func defaultInitialHops(entry, hops []chains.ProxyCandidate) []string {
	if len(entry) == 0 || len(hops) == 0 {
		return nil
	}
	first := entry[0].Name
	second := nextAvailableHop([]string{first}, hops)
	return []string{first, second}
}

// nextAvailableHop 从候选节点中挑选第一个未在 used 中出现的节点名。
func nextAvailableHop(used []string, hops []chains.ProxyCandidate) string {
	for _, c := range hops {
		if !slices.Contains(used, c.Name) {
			return c.Name
		}
	}
	if len(hops) > 0 {
		return hops[0].Name
	}
	return ""
}

// candidateNames 提取候选项切片中的名称列表，供下拉选择框使用。
func candidateNames(list []chains.ProxyCandidate) []string {
	out := make([]string, 0, len(list))
	for _, c := range list {
		out = append(out, c.Name)
	}
	return out
}

// candidateMap 按名称建立候选项索引，便于快速查询节点协议与策略组标记。
func candidateMap(list []chains.ProxyCandidate) map[string]chains.ProxyCandidate {
	out := make(map[string]chains.ProxyCandidate, len(list))
	for _, c := range list {
		out[c.Name] = c
	}
	return out
}

// ensureStringOption 确保当前值存在于下拉选项列表中，缺失时补到队首。
func ensureStringOption(options []string, current string) []string {
	if current == "" || slices.Contains(options, current) {
		return options
	}
	out := make([]string, 0, len(options)+1)
	out = append(out, current)
	out = append(out, options...)
	return out
}
