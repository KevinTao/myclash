package dialog

import (
	"slices"
	"strconv"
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

// ChainsManager 是可视化链式节点管理弹窗的状态。
type ChainsManager struct {
	// Open 控制弹窗显隐。
	Open bool
	// UID 是当前管理的配置 UID。
	UID string
	// ProfileName 是当前管理的配置展示名。
	ProfileName string
	// Rows 是当前已保存的所有链式代理视图。
	Rows []app.ChainRow
	// EntryCandidates 是第 1 跳（入口）可选节点与策略组。
	EntryCandidates []chains.ProxyCandidate
	// HopCandidates 是第 2..N 跳（中转/落地）可选具体节点。
	HopCandidates []chains.ProxyCandidate
	// GroupNames 是当前配置可注入的目标策略组列表。
	GroupNames []string
	// Error 是加载或切换操作失败时的行内提示。
	Error     string
	useGroups map[string]string
}

// ChainsManagerActions 是可视化链式节点管理弹窗触发的动作。
type ChainsManagerActions struct {
	// Add 点击「新建链路」。
	Add func(view app.ProfileChainsView)
	// Edit 点击某条链路的「编辑」。
	Edit func(view app.ProfileChainsView, row app.ChainRow)
	// Toggle 切换某条链路的启用/停用状态。
	Toggle func(uid, name string, enabled bool) error
	// Use 在选定的手动策略组切换到该链路。
	Use func(uid, group, name string) bool
	// Delete 点击某条链路的「删除」。
	Delete func(uid, name string)
}

// NewChainsManager 用加载到的链式代理视图初始化管理弹窗状态。
func NewChainsManager(view app.ProfileChainsView) ChainsManager {
	return ChainsManager{
		Open:            true,
		UID:             view.UID,
		ProfileName:     view.Name,
		Rows:            view.Chains,
		EntryCandidates: view.EntryCandidates,
		HopCandidates:   view.HopCandidates,
		GroupNames:      view.GroupNames,
		useGroups:       make(map[string]string),
	}
}

// ApplyView 在增删改或切换启用后同步刷新弹窗数据。
func (m *ChainsManager) ApplyView(view app.ProfileChainsView) {
	m.UID = view.UID
	m.ProfileName = view.Name
	m.Rows = view.Chains
	m.EntryCandidates = view.EntryCandidates
	m.HopCandidates = view.HopCandidates
	m.GroupNames = view.GroupNames
	m.Error = ""
}

// snapshotView 还原供编辑弹窗使用的当前候选与配置元数据视图。
func (m *ChainsManager) snapshotView() app.ProfileChainsView {
	return app.ProfileChainsView{
		UID:             m.UID,
		Name:            m.ProfileName,
		Chains:          m.Rows,
		EntryCandidates: m.EntryCandidates,
		HopCandidates:   m.HopCandidates,
		GroupNames:      m.GroupNames,
	}
}

// ChainsManagerDialog 展示已保存的链路和可用的运行时操作。
func ChainsManagerDialog(c *mygoui.Context, d *ChainsManager, snap app.Snapshot, act ChainsManagerActions) {
	renderSettingsModal(c, &d.Open, 740, locales.ChainsManagerTitle(), d.Error, func(p theme.Palette) {
		if d.ProfileName != "" {
			mygoui.Column(c).Gap(theme.SpaceXS).Children(func() {
				chainEditorHint(c, p.Text, locales.ChainsManagerProfile(d.ProfileName))
				chainEditorHint(c, p.TextMuted, locales.ChainsManagerSubtitle())
			})
		}
		chainsManagerList(c, p, d, snap, act)
	}, func(p theme.Palette) {
		mygoui.Row(c).Gap(theme.SpaceS).Justify(mygoui.End).Children(func() {
			if widget.SmallButton(c, p, nil, locales.RulesManagerClose(), false).Clicked() {
				d.Open = false
			}
			add := widget.SmallButton(c, p, icons.Plus, locales.ChainsAdd(), true)
			add.Disabled(d.UID == "")
			if add.Clicked() && act.Add != nil && d.UID != "" {
				act.Add(d.snapshotView())
			}
		})
	})
}

// chainsManagerList 绘制链路卡片列表或新建引导。
func chainsManagerList(c *mygoui.Context, p theme.Palette, d *ChainsManager, snap app.Snapshot, act ChainsManagerActions) {
	if len(d.Rows) == 0 {
		if d.UID != "" {
			mygoui.Column(c).Gap(theme.SpaceXS).Children(func() {
				chainSectionTitle(c, p, locales.ChainsEmptyTitle())
				chainEditorHint(c, p.TextMuted, locales.ChainsEmptyBody())
			})
		}
		return
	}
	_, height := c.Size()
	mygoui.Scroll(c).FillWidth().MaxHeight(max(100, height-220)).Children(func() {
		mygoui.Column(c).FillWidth().Gap(theme.SpaceS).Children(func() {
			for _, row := range d.Rows {
				chainManagerCard(c.Key(row.Name), p, d, row, snap, act)
			}
		})
	})
}

// chainManagerCard 绘制单条链路的状态、转发顺序和使用范围。
func chainManagerCard(c *mygoui.Context, p theme.Palette, d *ChainsManager, row app.ChainRow, snap app.Snapshot, act ChainsManagerActions) {
	mygoui.Column(c).Background(p.Card).Border(1, p.CardBorder).Radius(theme.RadiusBox).
		Padding(theme.SpaceM).Gap(theme.SpaceS).Children(func() {
		mygoui.Row(c).Wrap().Gap(theme.SpaceS).AlignItems(mygoui.Center).Children(func() {
			mygoui.Text(c, row.Name).Grow(1).MinWidth(0).Shrink(1).
				FontSize(theme.TextBody).FontWeight(600).TextColor(p.Text).SingleLine().Ellipsis("…").Tooltip(row.Name)
			enabled := row.Enabled
			glassToggle(c, &enabled, locales.ChainsEditorEnabled())
			if enabled {
				widget.Pill(c, p, locales.ChainsEnabled(), p.GreenText, p.GreenSoft, mygoui.Transparent)
			} else {
				widget.Pill(c, p, locales.ChainsDisabled(), p.TextMuted, p.Fill, mygoui.Transparent)
			}
			if enabled != row.Enabled && act.Toggle != nil {
				if err := act.Toggle(d.UID, row.Name, enabled); err != nil {
					d.Error = err.Error()
				}
			}
			if widget.SmallButton(c, p, nil, locales.ChainsEdit(), false).Clicked() && act.Edit != nil {
				act.Edit(d.snapshotView(), row)
			}
			if widget.SmallButton(c, p, nil, locales.ChainsDelete(), false).Clicked() && act.Delete != nil {
				act.Delete(d.UID, row.Name)
			}
		})
		chainFlowStrip(c, p, row.Hops, row.MissingHops)
		if len(row.MissingHops) > 0 {
			chainEditorHint(c, p.OrangeText, locales.ChainsMissingHops(strings.Join(row.MissingHops, ", ")))
		}
		if row.ConflictGroup != "" {
			chainEditorHint(c, p.OrangeText, locales.ChainsManagerLoop(row.ConflictGroup))
		}
		if row.NameConflict {
			chainEditorHint(c, p.OrangeText, locales.ChainsEditorNameTaken(row.Name))
		}
		groupSummary := locales.ChainsGlobalOnly()
		if len(row.Groups) > 0 {
			groupSummary = locales.ChainsGroupsPrefix(strings.Join(row.Groups, ", "))
		}
		chainEditorHint(c, p.TextMuted, groupSummary)
		chainManagerUse(c, p, d, row, snap, act.Use)
	})
}

// chainManagerUse 只为当前可用且包含该链路的手动组提供切换动作。
func chainManagerUse(c *mygoui.Context, p theme.Palette, d *ChainsManager, row app.ChainRow, snap app.Snapshot, use func(uid, group, name string) bool) {
	if !row.Enabled || len(row.MissingHops) > 0 || row.ConflictGroup != "" || row.NameConflict {
		return
	}
	if snap.FollowProxy.ProfileUID != d.UID || snap.Run.Phase != app.PhaseReady {
		chainEditorHint(c, p.TextMuted, locales.ChainsUseNeedsActiveProfile())
		return
	}
	groups := make([]string, 0, len(row.Groups)+1)
	for _, group := range snap.Proxies.AllGroups {
		if (group.Name == "GLOBAL" || slices.Contains(row.Groups, group.Name)) &&
			snap.CanSelectChain(group.Name, row.Name) {
			groups = append(groups, group.Name)
		}
	}
	if len(groups) == 0 {
		if len(row.Groups) > 0 {
			chainEditorHint(c, p.TextMuted, locales.ChainsUseNoManualGroups())
		}
		return
	}
	index := slices.Index(groups, d.useGroups[row.Name])
	if len(groups) == 1 {
		index = 0
	}
	mygoui.Row(c).Wrap().Gap(theme.SpaceS).AlignItems(mygoui.Center).Children(func() {
		mygoui.Box(c).MinWidth(0).Grow(1).Children(func() {
			ggdropdown.New(c, &index, ggdropdown.Labels(groups...), ggdropdown.SM,
				ggdropdown.Name(locales.ChainsUseGroup()), ggdropdown.Placeholder(locales.ChainsUseGroup())).FillWidth()
		})
		group := ""
		if index >= 0 && index < len(groups) {
			group = groups[index]
			d.useGroups[row.Name] = group
		}
		selection := snap.Proxies.Selection
		pending := selection.Pending && selection.Group == group && selection.Node == row.Name
		inUse := slices.ContainsFunc(snap.Proxies.AllGroups, func(g app.GroupView) bool {
			return g.Name == group && g.Now == row.Name
		})
		label := locales.ChainsUse()
		switch {
		case pending:
			label = locales.ChainsUsePending()
		case inUse:
			label = locales.ChainsInUse()
		}
		disabled := group == "" || pending || inUse
		btn := widget.SmallButton(c, p, nil, label, !disabled)
		btn.Disabled(disabled)
		if group == "" {
			btn.Opacity(0.55)
		}
		if btn.Clicked() && !disabled && use != nil {
			d.Error = ""
			if !use(d.UID, group, row.Name) {
				d.Error = locales.ChainsUseUnavailable()
			}
		}
		if selection.Failed && selection.Group == group && selection.Node == row.Name {
			chainEditorHint(c, p.RedText, locales.ChainsUseFailed())
		}
	})
}

// chainFlowStrip 绘制水平可视化节点链路流向图，跳点较多时自动换行完整展示。
func chainFlowStrip(c *mygoui.Context, p theme.Palette, hops, missing []string) {
	mygoui.Row(c).
		Wrap().
		Background(p.CardSubtle).
		Border(1, p.Separator).
		Radius(theme.RadiusRow).
		Padding(8, 10).
		Gap(6).
		AlignItems(mygoui.Center).
		Children(func() {
			chainEndpointChip(c, p, locales.ChainsEditorLocalNode())
			for i, hop := range hops {
				mygoui.Row(c).MaxWidth(268).MinWidth(0).Gap(6).AlignItems(mygoui.Center).Children(func() {
					chainFlowArrow(c, p)
					role, fg, bg, border := hopVisualStyle(p, i, len(hops), slices.Contains(missing, hop))
					chainHopChip(c, role, hop, fg, bg, border)
				})
			}
			mygoui.Row(c).Gap(6).AlignItems(mygoui.Center).Children(func() {
				chainFlowArrow(c, p)
				chainEndpointChip(c, p, locales.ChainsEditorTargetNode())
			})
		})
}

// chainEndpointChip 绘制链路起终点（本机/目标）胶囊标签。
func chainEndpointChip(c *mygoui.Context, p theme.Palette, label string) {
	mygoui.Row(c).
		Background(p.Fill).
		Radius(theme.RadiusPill).
		Padding(3, 8).
		AlignItems(mygoui.Center).
		Children(func() {
			mygoui.Text(c, label).FontSize(theme.TextMicro).FontWeight(500).TextColor(p.TextMuted).SingleLine()
		})
}

// chainFlowArrow 绘制链路节点之间的流向箭头。
func chainFlowArrow(c *mygoui.Context, p theme.Palette) {
	mygoui.Text(c, "→").FontSize(theme.TextSmall).FontWeight(600).TextColor(p.TextFaint).SingleLine()
}

// chainHopChip 绘制单个代理跳点的角色与名称徽标。
func chainHopChip(
	c *mygoui.Context, role, name string, fg, bg, border mygoui.Color,
) {
	if strings.TrimSpace(name) == "" {
		name = locales.ChainsEditorUnselected()
	}
	mygoui.Row(c).
		MinWidth(0).
		Shrink(1).
		Background(bg).
		Border(1, border).
		Radius(theme.RadiusRow).
		Padding(4, 9).
		Gap(5).
		AlignItems(mygoui.Center).
		Children(func() {
			mygoui.Text(c, role).FontSize(theme.TextMicro).FontWeight(600).TextColor(fg).SingleLine()
			mygoui.Text(c, name).FontSize(theme.TextSmall).FontWeight(500).TextColor(fg).
				MinWidth(0).Shrink(1).SingleLine().Ellipsis("…").Tooltip(name)
		})
}

// hopVisualStyle 根据跳点位置与缺失状态返回角色文案与语义配色。
func hopVisualStyle(
	p theme.Palette, index, total int, missing bool,
) (role string, fg, bg, border mygoui.Color) {
	switch {
	case index == 0:
		role = locales.ChainsEditorHopEntry()
		fg, bg, border = p.AccentInk, p.AccentSoft, p.AccentBorder
	case index == total-1:
		role = locales.ChainsEditorHopExit()
		fg, bg, border = p.GreenText, p.GreenSoft, p.Green
	default:
		role = locales.ChainsEditorHopRelay(strconv.Itoa(index))
		fg, bg, border = p.PurpleText, p.PurpleSoft, p.Purple
	}
	if missing {
		fg, bg, border = p.RedText, p.RedSoft, p.Red
	}
	return role, fg, bg, border
}
