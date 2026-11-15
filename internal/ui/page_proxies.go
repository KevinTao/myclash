package ui

import (
	"strconv"
	"time"

	mygoui "github.com/egoist/mygo/ui"

	"github.com/myclash/myclash/internal/app"
	"github.com/myclash/myclash/internal/ui/icons"
	"github.com/myclash/myclash/internal/ui/theme"
	"github.com/myclash/myclash/internal/ui/widget"
	"github.com/myclash/myclash/locales"
)

// collapsedNodes 是策略组默认显示的行数；超出的节点收进「显示全部」。
const collapsedNodes = 6

// proxyRowKind 是代理列表一行的种类。
type proxyRowKind uint8

const (
	// rowGroup 是策略组头。
	rowGroup proxyRowKind = iota
	// rowNode 是一个可选节点。
	rowNode
	// rowExpand 是组尾的「显示全部 / 收起」按钮。
	rowExpand
)

// proxyRowView 是代理列表的一行：由快照的扁平行派生，带上卡片分组需要的
// 边界标记。
type proxyRowView struct {
	kind  proxyRowKind
	group string
	name  string
	nodes int
	now   string

	delay     int
	available bool
	selected  bool
	testing   bool

	// hidden 是折叠时未显示的节点数，仅 rowExpand 使用。
	hidden    int
	collapsed bool
}

// proxyLocateState 记录跨页定位到达策略组后的 2 秒高亮状态。
type proxyLocateState struct {
	seq   uint64
	group string
	until time.Time
}

// proxiesPage 按状态给出空态、失败态，或用虚拟化列表渲染策略组卡片。
func (s *Shell) proxiesPage(c *mygoui.Context, snap app.Snapshot, p theme.Palette) {
	s.syncLocateState(c, snap)
	s.pageShell(c, p, locales.NavProxies(), func() {
		s.proxiesSearch(c)
	}, func() {
		s.proxiesActions(c, snap, p)
	}, func() {
		s.proxiesBody(c, snap, p)
	})
}

// syncLocateState 监听跨页定位序号变化，自动清过滤、展开组、滚动到位并开启 2 秒高亮。
func (s *Shell) syncLocateState(c *mygoui.Context, snap app.Snapshot) {
	now := c.Now()
	if s.locate.group != "" && now.After(s.locate.until) {
		s.locate.group = ""
	}
	if snap.Proxies.LocateSeq == 0 || snap.Proxies.LocateSeq == s.locate.seq {
		return
	}
	target := snap.Proxies.LocatedGroup
	s.locate.seq = snap.Proxies.LocateSeq
	s.locate.group = target
	s.locate.until = now.Add(2 * time.Second)
	s.filter = snap.Proxies.Filter
	if target == "" {
		return
	}
	if s.expanded == nil {
		s.expanded = map[string]bool{}
	}
	s.expanded[target] = true
	rows := s.proxyRows(snap.Proxies.Rows)
	for i, r := range rows {
		if r.kind == rowGroup && r.group == target {
			s.proxyList.ScrollTo(i, mygoui.Start)
			break
		}
	}
	c.After(2 * time.Second)
}

// isGroupHighlighted 报告策略组当前是否仍处于 2 秒跨页定位高亮窗口内。
func (s *Shell) isGroupHighlighted(group string, now time.Time) bool {
	return group != "" && s.locate.group == group && !now.After(s.locate.until)
}

// cancelLocate 在用户主动交互后提前熄灭跨页定位高亮。
func (s *Shell) cancelLocate() { s.locate.group = "" }

// proxiesSearch 绘制节点搜索框。
func (s *Shell) proxiesSearch(c *mygoui.Context) {
	field := mygoui.SearchField(c, &s.filter).
		Placeholder(locales.ProxiesFilterPlaceholder()).
		Height(theme.ControlHeight).
		Width(200).
		Radius(theme.RadiusRow)
	if field.Changed() {
		s.cancelLocate()
		s.app.SetFilter(s.filter)
	}
}

// proxiesActions 绘制模式切换、错误提示与全部测速。
func (s *Shell) proxiesActions(c *mygoui.Context, snap app.Snapshot, p theme.Palette) {
	if s.pendingMode != "" && s.pendingMode == snap.Run.Mode {
		s.pendingMode = ""
	}
	if s.pendingMode == "" {
		s.modeIndex = modeIndex(snap.Run.Mode)
	}

	if snap.Run.Failure != "" && snap.Run.Phase == app.PhaseReady {
		mygoui.Text(c, locales.ProxiesModeFailed()).
			FontSize(theme.TextSmall).
			TextColor(p.RedText).
			SingleLine()
	}

	// 模式切换用与设计稿一致的分段控件：外槽浅底内阴影，选中段是白色浮块。
	track := widget.SegmentTrack(c, p)
	track.Label(locales.TrayMode())
	track.Children(func() {
		for i, label := range []string{
			locales.TrayModeRule(), locales.TrayModeGlobal(), locales.TrayModeDirect(),
		} {
			seg := widget.Segment(c, p, label, i == s.modeIndex)
			if seg.Clicked() && i != s.modeIndex {
				s.cancelLocate()
				s.modeIndex = i
				s.pendingMode = modeAt(i)
				s.app.SetMode(s.pendingMode)
			}
		}
	})

	if len(snap.Proxies.Rows) > 0 {
		if widget.SmallButton(c, p, icons.Refresh, locales.ProxiesTestAll(), false).Clicked() {
			s.cancelLocate()
			s.app.TestAll()
		}
	}
}

// proxiesBody 绘制提示、空态或代理列表。
func (s *Shell) proxiesBody(c *mygoui.Context, snap app.Snapshot, p theme.Palette) {
	if snap.Run.Phase == app.PhaseFailed {
		s.proxiesEmpty(c, snap, p)
		return
	}
	if len(snap.Proxies.Rows) == 0 {
		s.proxiesEmpty(c, snap, p)
		return
	}

	mygoui.Column(c).Fill().Children(func() {
		if snap.Run.PortFallback {
			mygoui.Row(c).
				Padding(theme.SpaceS, theme.SpaceXL).
				Gap(theme.SpaceS).
				AlignItems(mygoui.Center).
				Background(p.OrangeSoft).
				Children(func() {
					mygoui.Icon(c, icons.Warning).FontSize(14).TextColor(p.OrangeText)
					mygoui.Text(c, locales.PortFallbackNotice(
						snap.Run.PreferredPort, snap.Run.MixedPort)).
						FontSize(theme.TextSmall).
						TextColor(p.OrangeText).
						Grow(1).
						Wrap()
				})
		}
		s.proxiesList(c, snap, p)
	})
}

// proxiesList 用虚拟化列表绘制策略组与组内节点。
//
// 整个列表是一块 Liquid Glass 面板，组头是面板内的分区带，组与组之间、
// 节点与节点之间用细分隔线断开；减少透明度时面板退回不透明卡片。
func (s *Shell) proxiesList(c *mygoui.Context, snap app.Snapshot, p theme.Palette) {
	rows := s.proxyRows(snap.Proxies.Rows)
	mygoui.Column(c).
		Grow(1).
		Padding(theme.SpaceM, theme.PagePaddingX, theme.PagePaddingBottom).
		Children(func() {
			widget.List(c, p, &s.proxyList, widget.ListOptions{
				Rows:        len(rows),
				AccessLabel: locales.NavProxies(),
				Key: func(i int) any {
					if i < 0 || i >= len(rows) {
						return i
					}
					r := rows[i]
					return strconv.Itoa(int(r.kind)) + "|" + r.group + "|" + r.name
				},
				Label: func(i int) string {
					if i < 0 || i >= len(rows) {
						return ""
					}
					return rows[i].name
				},
				Row: func(i int) {
					switch rows[i].kind {
					case rowGroup:
						s.groupRow(c, rows[i], p, i == 0)
					case rowExpand:
						s.expandRow(c, rows[i], p)
					default:
						s.nodeRow(c, rows[i], p)
					}
				},
			})
		})
}

// proxyRows 把快照的扁平行整理成卡片用的行序列：组头、可见节点、折叠按钮。
//
// 折叠只影响展示，快照里的行与选择状态不受影响；展开状态按组名记在外壳里。
func (s *Shell) proxyRows(flat []app.ProxyRow) []proxyRowView {
	if s.expanded == nil {
		s.expanded = map[string]bool{}
	}
	out := make([]proxyRowView, 0, len(flat))
	for i := 0; i < len(flat); {
		if flat[i].Kind != app.RowGroup {
			i++
			continue
		}
		j := i + 1
		for j < len(flat) && flat[j].Kind == app.RowNode {
			j++
		}
		out = append(out, s.groupRows(flat[i], flat[i+1:j])...)
		i = j
	}
	return out
}

// groupRows 返回一个策略组占用的行：组头、可见节点，必要时加折叠按钮。
func (s *Shell) groupRows(head app.ProxyRow, nodes []app.ProxyRow) []proxyRowView {
	expanded := s.expanded[head.Group]
	visible := nodes
	if !expanded && len(nodes) > collapsedNodes {
		visible = nodes[:collapsedNodes]
	}
	rows := make([]proxyRowView, 0, len(visible)+2)
	rows = append(rows, proxyRowView{
		kind: rowGroup, group: head.Group, name: head.Name,
		nodes: len(nodes), now: head.Now,
	})
	for _, n := range visible {
		rows = append(rows, proxyRowView{
			kind: rowNode, group: n.Group, name: n.Name,
			delay: n.Delay, available: n.Available, selected: n.Selected,
			testing: n.Testing,
		})
	}
	if len(nodes) > collapsedNodes {
		rows = append(rows, proxyRowView{
			kind: rowExpand, group: head.Group, name: head.Group,
			hidden: len(nodes) - collapsedNodes, collapsed: !expanded,
		})
	}
	return rows
}

// groupRow 绘制策略组头：名称、计数、当前项与组测速。
//
// 组头是玻璃面板里的分区带：铺一层很浅的填充色，顶部加一条高光；
// first 为真时贴着面板上沿，不再画分隔线。
func (s *Shell) groupRow(
	c *mygoui.Context, row proxyRowView, p theme.Palette, first bool,
) {
	head := mygoui.Row(c).
		Padding(11, theme.SpaceM).
		Gap(theme.SpaceS).
		AlignItems(mygoui.Center)
	highlighted := s.isGroupHighlighted(row.group, c.Now())
	head.Draw(func(pt *mygoui.Painter, r mygoui.Rect) {
		pt.Fill(r, p.Fill.Alpha(0.55), 0)
		pt.FillGradient(r, mygoui.LinearGradient{
			Angle: 180,
			Stops: []mygoui.GradientStop{
				{Color: p.GroupHeadFrom, At: 0},
				{Color: mygoui.Transparent, At: 1},
			},
		}, 0)
		if highlighted {
			pt.Fill(r, p.Accent.Alpha(0.16), 0)
		}
		if !first {
			pt.Line(r.X+theme.SpaceM, r.Y+0.5, r.X+r.W-theme.SpaceM, r.Y+0.5,
				1, p.Separator)
		}
	})
	head.Children(func() {
		mygoui.Text(c, row.name).
			FontSize(theme.TextRow).
			FontWeight(600).
			TextColor(p.Text).
			SingleLine().
			MaxWidth(420)
		widget.Badge(c, p, strconv.Itoa(row.nodes))
		mygoui.Spacer(c)
		if row.now != "" {
			mygoui.Text(c, locales.ProxiesGroupNow(row.now)).
				FontSize(theme.TextSmall).
				TextColor(p.TextMuted).
				SingleLine().
				MaxWidth(200)
		}
		// 组内筛选在当前版本没有数据支持：保留位置并置灰，避免功能与界面不符。
		filter := widget.IconButton(c, p, icons.Search, locales.ProxiesGroupFilter(), false)
		filter.Disabled(true)
		filter.Tooltip(locales.ProxiesGroupFilterUnavailable())
		if widget.SmallButton(c, p, icons.Refresh, locales.ProxiesTestGroup(), false).Clicked() {
			s.cancelLocate()
			s.app.TestGroup(row.group)
		}
	})
}
