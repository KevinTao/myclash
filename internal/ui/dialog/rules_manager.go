package dialog

import (
	"strconv"
	"strings"

	mygoui "github.com/egoist/mygo/ui"

	"github.com/myclash/myclash/internal/app"
	"github.com/myclash/myclash/internal/config/rules"
	"github.com/myclash/myclash/internal/ui/icons"
	"github.com/myclash/myclash/internal/ui/theme"
	"github.com/myclash/myclash/internal/ui/widget"
	"github.com/myclash/myclash/locales"
)

// RulesManager 是配置页「编辑规则」可视化管理弹窗的状态。
type RulesManager struct {
	// Open 控制弹窗显隐。
	Open bool
	// UID 是当前管理的配置 UID。
	UID string
	// ProfileName 是当前管理的配置展示名。
	ProfileName string
	// Query 是弹窗内规则搜索关键词。
	Query string
	// Rows 是该配置叠加自定义规则层后的规则列表。
	Rows []app.ProfileRuleRow
	// Policies 是可选目标策略列表。
	Policies []string
	// ListState 是弹窗内虚拟表格的滚动状态。
	ListState mygoui.ListState
	// Error 是加载或操作失败提示。
	Error string
}

// RulesManagerActions 是可视化规则管理弹窗触发的动作。
type RulesManagerActions struct {
	// Add 点击「新增规则」按钮。
	Add func(uid string, policies []string)
	// Edit 点击某行的「编辑」按钮。
	Edit func(uid string, row app.ProfileRuleRow, policies []string)
	// Delete 点击某行的「删除」按钮。
	Delete func(uid string, row app.ProfileRuleRow)
}

// NewRulesManager 用加载到的配置规则视图初始化管理弹窗状态。
func NewRulesManager(view app.ProfileRulesView) RulesManager {
	var manager RulesManager
	manager.Load(view)
	return manager
}

// Load 打开配置的规则管理弹窗，复用窗口内的列表绑定。
func (m *RulesManager) Load(view app.ProfileRulesView) {
	m.Reset()
	m.ApplyView(view)
	m.Open = true
}

// Reset 清除规则、搜索结果和滚动缓存，保留供下次打开使用的焦点绑定。
func (m *RulesManager) Reset() {
	*m = RulesManager{ListState: mygoui.ListState{Handle: m.ListState.Handle}}
}

// SuspendList 释放绘制缓存，保留仍打开的规则管理会话。
func (m *RulesManager) SuspendList(detached bool) {
	suspendList(&m.ListState, detached)
}

// ApplyView 在增删改完成后刷新弹窗内的规则与策略列表，保留搜索词与滚动位置。
func (m *RulesManager) ApplyView(view app.ProfileRulesView) {
	m.UID = view.UID
	m.ProfileName = view.Name
	m.Rows = view.Rules
	m.Policies = view.Policies
	m.Error = ""
}

// RulesManagerDialog 绘制可视化规则列表管理弹窗，支持搜索与行级新增/编辑/删除。
func RulesManagerDialog(c *mygoui.Context, d *RulesManager, act RulesManagerActions) {
	if !d.Open {
		return
	}
	p := theme.PaletteFor(c)
	filtered := filterProfileRuleRows(d.Rows, d.Query)
	mygoui.Modal(c, &d.Open, func() {
		mygoui.Column(c).Width(860).Height(600).Gap(theme.SpaceM).Children(func() {
			rulesManagerHeader(c, p, d, len(filtered), act)
			glassInput(c, &d.Query, locales.RulesSearchPlaceholder(),
				locales.RulesSearchPlaceholder())
			if d.Error != "" {
				mygoui.Text(c, d.Error).FontSize(theme.TextSmall).TextColor(p.RedText).Lines(0, 2)
			}
			rulesManagerTable(c, p, d, filtered, act)
			mygoui.Box(c).Height(1).Background(p.Separator)
			mygoui.Row(c).Justify(mygoui.End).Children(func() {
				if widget.SmallButton(c, p, nil, locales.RulesManagerClose(), false).Clicked() {
					d.Open = false
				}
			})
		})
	})
}

// rulesManagerHeader 绘制标题、配置名、条数胶囊与新增按钮。
func rulesManagerHeader(
	c *mygoui.Context, p theme.Palette, d *RulesManager, count int, act RulesManagerActions,
) {
	mygoui.Row(c).Gap(12).AlignItems(mygoui.Center).Children(func() {
		widget.IconTile(c, 36, 10, p.Accent, p.Purple, p.AccentText, icons.Rules, 18)
		mygoui.Column(c).Grow(1).Gap(theme.SpaceHair).Children(func() {
			mygoui.Text(c, locales.RulesManagerTitle()).
				FontSize(theme.TextTitle).FontWeight(600).TextColor(p.Text)
			mygoui.Text(c, d.ProfileName).FontSize(theme.TextSmall).TextColor(p.TextMuted).SingleLine()
		})
		widget.Pill(c, p, locales.RulesTotalLabel(count), p.TextMuted, p.Fill, mygoui.Transparent)
		if widget.SmallButton(c, p, icons.Plus, locales.RulesAdd(), true).Clicked() {
			if act.Add != nil {
				act.Add(d.UID, d.Policies)
			}
		}
	})
}

// rulesManagerTable 绘制带编辑/删除操作列的虚拟化规则表。
func rulesManagerTable(
	c *mygoui.Context,
	p theme.Palette,
	d *RulesManager,
	rows []app.ProfileRuleRow,
	act RulesManagerActions,
) {
	d.ListState.KeepOffset = true
	cols := []widget.TableColumn{
		{Title: locales.RulesColIndex(), Width: 56, Align: mygoui.End},
		{Title: locales.RulesColType(), Width: 136, Align: mygoui.Start},
		{Title: locales.RulesColPayload(), MinWidth: 160, Align: mygoui.Start},
		{Title: locales.RulesColPolicy(), Width: 130, Align: mygoui.Start},
		{Title: locales.RulesColActions(), Width: 132, Align: mygoui.End},
	}
	mygoui.Column(c).Grow(1).Children(func() {
		widget.Table(c, p, &d.ListState, widget.TableOptions{
			Columns:     cols,
			Rows:        len(rows),
			EmptyTitle:  locales.RulesEmptyTitle(),
			EmptyBody:   locales.RulesEmptyBody(),
			AccessLabel: locales.RulesManagerTitle(),
			Key: func(i int) any {
				if i < 0 || i >= len(rows) {
					return i
				}
				return rows[i].Index
			},
			Label: func(i int) string {
				if i < 0 || i >= len(rows) {
					return ""
				}
				return rows[i].Raw
			},
			Cell: func(i, col int) {
				if i < 0 || i >= len(rows) {
					return
				}
				rulesManagerCell(c, p, d, rows[i], col, act)
			},
		})
	})
}

// rulesManagerCell 绘制单条规则的各列内容与编辑/删除操作按钮。
func rulesManagerCell(
	c *mygoui.Context,
	p theme.Palette,
	d *RulesManager,
	row app.ProfileRuleRow,
	col int,
	act RulesManagerActions,
) {
	switch col {
	case 0:
		widget.TableNumber(c, p, strconv.Itoa(row.Index))
	case 1:
		mygoui.Row(c).Gap(4).AlignItems(mygoui.Center).Children(func() {
			widget.TableBadge(c, p, nonEmptyOrDash(row.Type))
			if row.Custom {
				widget.Pill(c, p, locales.RulesCustomTag(), p.Accent, p.AccentSoft, mygoui.Transparent)
			}
		})
	case 2:
		widget.TableMono(c, p, nonEmptyOrDash(row.Payload))
	case 3:
		policy := row.Proxy
		if policy == rules.FollowCurrentPolicy {
			policy = locales.RulesFollowCurrentProxy()
		}
		widget.TableMuted(c, p, nonEmptyOrDash(policy))
	case 4:
		mygoui.Row(c).Gap(4).AlignItems(mygoui.Center).Children(func() {
			if widget.SmallButton(c, p, nil, locales.RulesEdit(), false).Clicked() {
				if act.Edit != nil {
					act.Edit(d.UID, row, d.Policies)
				}
			}
			if widget.DangerButton(c, p, nil, locales.RulesDelete()).Clicked() {
				if act.Delete != nil {
					act.Delete(d.UID, row)
				}
			}
		})
	}
}

// filterProfileRuleRows 按类型、载荷或策略名不区分大小写过滤规则行。
func filterProfileRuleRows(rows []app.ProfileRuleRow, query string) []app.ProfileRuleRow {
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		return rows
	}
	out := make([]app.ProfileRuleRow, 0, len(rows))
	for _, r := range rows {
		if strings.Contains(strings.ToLower(r.Type), q) ||
			strings.Contains(strings.ToLower(r.Payload), q) ||
			strings.Contains(strings.ToLower(r.Proxy), q) {
			out = append(out, r)
		}
	}
	return out
}

// nonEmptyOrDash 空串时返回破折号，保持表格占位一致。
func nonEmptyOrDash(s string) string {
	if strings.TrimSpace(s) == "" {
		return "—"
	}
	return s
}
