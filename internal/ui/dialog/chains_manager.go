package dialog

import (
	"slices"
	"strconv"
	"strings"

	mygoui "github.com/egoist/mygo/ui"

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
	Error string
}

// ChainsManagerActions 是可视化链式节点管理弹窗触发的动作。
type ChainsManagerActions struct {
	// Add 点击「新建链路」。
	Add func(view app.ProfileChainsView)
	// Edit 点击某条链路的「编辑」。
	Edit func(view app.ProfileChainsView, row app.ChainRow)
	// Toggle 切换某条链路的启用/停用状态。
	Toggle func(uid, name string, enabled bool) error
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

// ChainsManagerDialog 绘制可视化链式节点管理弹窗。
func ChainsManagerDialog(c *mygoui.Context, d *ChainsManager, act ChainsManagerActions) {
	if !d.Open {
		return
	}
	p := theme.PaletteFor(c)
	mygoui.Modal(c, &d.Open, func() {
		mygoui.Column(c).Width(860).Height(600).Gap(theme.SpaceM).Children(func() {
			chainsManagerHeader(c, p, d, act)
			if d.Error != "" {
				mygoui.Text(c, d.Error).FontSize(theme.TextSmall).TextColor(p.RedText).Lines(0, 2)
			}
			chainsManagerList(c, p, d, act)
			mygoui.Box(c).Height(1).Background(p.Separator)
			mygoui.Row(c).Justify(mygoui.End).Children(func() {
				if widget.SmallButton(c, p, nil, locales.RulesManagerClose(), false).Clicked() {
					d.Open = false
				}
			})
		})
	})
}

// chainsManagerHeader 绘制链式管理弹窗顶部标题、计数胶囊与新建按钮。
func chainsManagerHeader(
	c *mygoui.Context, p theme.Palette, d *ChainsManager, act ChainsManagerActions,
) {
	mygoui.Row(c).Gap(12).AlignItems(mygoui.Center).Children(func() {
		widget.IconTile(c, 36, 10, p.Accent, p.Purple, p.AccentText, icons.Link, 18)
		mygoui.Column(c).Grow(1).Gap(theme.SpaceHair).Children(func() {
			mygoui.Text(c, locales.ChainsManagerTitle()).
				FontSize(theme.TextTitle).FontWeight(600).TextColor(p.Text)
			subtitle := locales.ChainsManagerSubtitle()
			if d.ProfileName != "" {
				subtitle = d.ProfileName + " · " + subtitle
			}
			mygoui.Text(c, subtitle).FontSize(theme.TextSmall).TextColor(p.TextMuted).SingleLine()
		})
		widget.Pill(c, p, locales.ChainsTotalLabel(strconv.Itoa(len(d.Rows))), p.TextMuted, p.Fill, mygoui.Transparent)
		if widget.SmallButton(c, p, icons.Plus, locales.ChainsAdd(), true).Clicked() {
			if act.Add != nil {
				act.Add(d.snapshotView())
			}
		}
	})
}

// chainsManagerList 绘制链式代理卡片列表或空态引导。
func chainsManagerList(
	c *mygoui.Context, p theme.Palette, d *ChainsManager, act ChainsManagerActions,
) {
	if len(d.Rows) == 0 {
		mygoui.Column(c).Grow(1).Center().Children(func() {
			widget.EmptyState(c, p, icons.Link,
				locales.ChainsEmptyTitle(),
				locales.ChainsEmptyBody(),
				460, func() {
					if widget.SmallButton(c, p, icons.Plus, locales.ChainsAdd(), true).Clicked() {
						if act.Add != nil {
							act.Add(d.snapshotView())
						}
					}
				})
		})
		return
	}
	mygoui.Scroll(c).Grow(1).MinHeight(0).Children(func() {
		mygoui.Column(c).Gap(theme.SpaceS).Padding(0, 4, 0, 0).Children(func() {
			for i := range d.Rows {
				chainManagerCard(c, p, d, d.Rows[i], act)
			}
		})
	})
}

// chainManagerCard 绘制单条链式代理卡片，包含开关、流向图与策略组摘要。
func chainManagerCard(
	c *mygoui.Context, p theme.Palette, d *ChainsManager, row app.ChainRow, act ChainsManagerActions,
) {
	mygoui.Column(c).
		Background(p.Card).
		Border(1, p.CardBorder).
		Radius(theme.RadiusBox).
		Padding(theme.SpaceM).
		Gap(theme.SpaceS).
		Children(func() {
			// 顶栏：启用开关、链路名、状态标签与编辑/删除操作。
			mygoui.Row(c).Gap(theme.SpaceS).AlignItems(mygoui.Center).Children(func() {
				enabled := row.Enabled
				glassToggle(c, &enabled, "")
				if enabled != row.Enabled && act.Toggle != nil {
					if err := act.Toggle(d.UID, row.Name, enabled); err != nil {
						d.Error = err.Error()
					}
				}
				mygoui.Text(c, row.Name).
					FontSize(theme.TextBody).FontWeight(600).TextColor(p.Text).SingleLine()
				if row.Enabled {
					widget.Pill(c, p, locales.ChainsEnabled(), p.GreenText, p.GreenSoft, mygoui.Transparent)
				} else {
					widget.Pill(c, p, locales.ChainsDisabled(), p.TextMuted, p.Fill, mygoui.Transparent)
				}
				if len(row.MissingHops) > 0 {
					widget.Pill(c, p,
						locales.ChainsMissingHops(strings.Join(row.MissingHops, ", ")),
						p.RedText, p.RedSoft, mygoui.Transparent)
				}
				mygoui.Spacer(c)
				if widget.SmallButton(c, p, nil, locales.ChainsEdit(), false).Clicked() {
					if act.Edit != nil {
						act.Edit(d.snapshotView(), row)
					}
				}
				if widget.SmallButton(c, p, nil, locales.ChainsDelete(), false).Clicked() {
					if act.Delete != nil {
						act.Delete(d.UID, row.Name)
					}
				}
			})

			// 中部：可视化链路流向图（本机 → 入口 → 中转... → 落地 → 目标）。
			chainFlowStrip(c, p, row.Hops, row.MissingHops)

			// 底部：注入策略组摘要。
			groupSummary := locales.ChainsGlobalOnly()
			if len(row.Groups) > 0 {
				groupSummary = locales.ChainsGroupsPrefix(strings.Join(row.Groups, ", "))
			}
			mygoui.Text(c, groupSummary).FontSize(theme.TextMicro).TextColor(p.TextMuted).SingleLine()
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
				chainFlowArrow(c, p)
				role, fg, bg, border := hopVisualStyle(p, i, len(hops), slices.Contains(missing, hop))
				chainHopChip(c, role, hop, fg, bg, border)
			}
			chainFlowArrow(c, p)
			chainEndpointChip(c, p, locales.ChainsEditorTargetNode())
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
		name = "—"
	}
	mygoui.Row(c).
		Background(bg).
		Border(1, border).
		Radius(theme.RadiusRow).
		Padding(4, 9).
		Gap(5).
		AlignItems(mygoui.Center).
		Children(func() {
			mygoui.Text(c, role).FontSize(theme.TextMicro).FontWeight(600).TextColor(fg).SingleLine()
			mygoui.Text(c, name).FontSize(theme.TextSmall).FontWeight(500).TextColor(fg).SingleLine()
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
