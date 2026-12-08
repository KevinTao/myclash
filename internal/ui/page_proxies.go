package ui

import (
	"strings"
	"time"

	mygoui "github.com/egoist/mygo/ui"
	ggbutton "github.com/kevintao/goglass/components/button"
	gginput "github.com/kevintao/goglass/components/input"
	ggsegmented "github.com/kevintao/goglass/components/segmented"
	ggseparator "github.com/kevintao/goglass/components/separator"

	"github.com/myclash/myclash/internal/app"
	"github.com/myclash/myclash/internal/config/uistate"
	"github.com/myclash/myclash/internal/ui/icons"
	"github.com/myclash/myclash/internal/ui/theme"
	"github.com/myclash/myclash/internal/ui/widget"
	"github.com/myclash/myclash/locales"
)

// proxyLocateState 记录跨页定位到达策略组后的 2 秒高亮状态。
type proxyLocateState struct {
	seq   uint64
	group string
	until time.Time
}

// proxiesViewState 是代理页的纯视图状态：组栏与每个组各自保留的滚动位置，
// 以及上一帧测得的网格宽度与列数。它们都不进入快照，也不持久化。
type proxiesViewState struct {
	rail        mygoui.ListState
	railOrder   []string
	railHeight  float32
	railFocus   mygoui.Handle
	grids       map[string]*mygoui.ListState
	gridScrolls map[string]*mygoui.ScrollState
	gridWidth   float32
	gridHeight  float32
	cols        int
	// showFlag 记录当前卡片宽度是否还放得下地区旗帜；宽度跨过阈值时
	// 请求重绘，避免首帧估计宽度留下的旧排布。
	showFlag bool
	// lastQuery、lastRegion 与 lastFilter 记录上一帧的筛选条件，变化时把活动
	// 网格的滚动位置复位，避免旧位置落到新结果集之外。
	lastQuery  string
	lastRegion string
	lastFilter string
	// searchScope、searchQuery 与 searchFilter 记录上次处理过的搜索条件，用于全部作用域
	// 下把工作台切到首个命中组（只处理一次，避免每帧重复下发命令）。
	searchScope  string
	searchQuery  string
	searchFilter string
	// nav 是嵌套组导航栈：从根到当前组的父组，只存在于会话内，不写偏好。
	// 空表示当前组是导航起点；返回时逐级弹出，上一组的网格滚动位置由
	// grids 保留。
	nav []string
	// narrow 记录上一帧是否处在窄窗降级：内容宽小于 ProxiesNarrowWidth 时
	// 组栏折叠为工作台头部的组选择下拉，节点区占满宽度。
	narrow bool
	// railSel 是组栏的键盘选择行，railActive 是它最后一次同步的活动组名。
	// 只记录两者不同，用来区分「方向键换了选择」与「活动组被外部改了」。
	railSel    int
	railActive string
	// searchFocus 绑定搜索框，供 Cmd/Ctrl+F 聚焦；headGroupFocus 绑定窄窗
	// 头部的组选择触发器，Esc 离开搜索框时把焦点交给它。
	searchFocus    mygoui.Handle
	headGroupFocus mygoui.Handle
	// searchFocused 记录搜索框是否持有键盘焦点：Esc 只在搜索框内接管焦点。
	searchFocused bool
	// cards 按组名和节点名缓存卡片焦点句柄，供方向键跨行定位。
	cards  map[proxyCardKey]*mygoui.Handle
	groups []app.GroupView
}

// proxyCardKey 以策略组与节点名唯一标识一张代理节点卡片句柄。
type proxyCardKey struct{ group, node string }

// prune 缓存随策略组投影更新，释放旧节点句柄及引用旧成员切片的回调。
func (s *proxiesViewState) prune(groups []app.GroupView) {
	if len(groups) == 0 {
		s.groups, s.grids, s.gridScrolls, s.cards = nil, nil, nil, nil
		return
	}
	if len(s.groups) == len(groups) && &s.groups[0] == &groups[0] {
		return
	}
	s.groups = groups
	for name, state := range s.grids {
		if groupIndex(groups, name) < 0 {
			delete(s.grids, name)
		} else {
			state.Key, state.Label = nil, nil
		}
	}
	for name := range s.gridScrolls {
		if groupIndex(groups, name) < 0 {
			delete(s.gridScrolls, name)
		}
	}
	if len(s.cards) == 0 {
		return
	}
	keep := make(map[proxyCardKey]*mygoui.Handle)
	for _, group := range groups {
		for _, node := range group.Nodes {
			key := proxyCardKey{group.Name, node.Name}
			if h := s.cards[key]; h != nil {
				keep[key] = h
			}
		}
	}
	s.cards = keep
}

// proxiesBreadcrumbSep 是面包屑分隔符。
const proxiesBreadcrumbSep = " › "

// proxiesPage 按状态给出空态、失败态，或双栏工作台。
func (s *Shell) proxiesPage(c *mygoui.Context, snap app.Snapshot, p theme.Palette) {
	s.proxies.prune(snap.Proxies.Groups)
	s.updateProxyNarrow(c)
	if !s.pageMotion.leaving {
		s.syncLocateState(c, snap)
		s.syncProxyNav(snap)
		s.syncAllScopeSearch(snap)
		s.proxiesShortcuts(c)
	}
	s.pageShell(c, p, locales.NavProxies(), func() {
		s.proxiesSearch(c, snap, p)
	}, func() {
		s.proxiesActions(c, snap, p)
	}, func() {
		s.proxiesBody(c, snap, p)
	})
}

// proxiesShortcuts 注册代理页自己的键盘入口。Cmd/Ctrl+F 在页面任意焦点位置
// 聚焦搜索框；页面每帧构建，所以它只在代理页生效。
func (s *Shell) proxiesShortcuts(c *mygoui.Context) {
	c.OnWindowShortcut(mygoui.Cmd, mygoui.KeyF, func() {
		s.proxies.searchFocus.Focus(c)
	})
}

// syncLocateState 监听跨页定位序号变化：切换到目标组、把组栏滚到可见，
// 并开启 2 秒高亮。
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
	// 跨页定位重新确定入口组，之前用于面包屑的会话内导航不再成立。
	s.proxies.nav = nil
	s.filter = ""
	if target == "" {
		return
	}
	if idx := groupIndex(snap.Proxies.Groups, target); idx >= 0 {
		s.proxies.rail.ScrollTo(idx, mygoui.Center)
	}
	c.After(2 * time.Second)
}

// isGroupHighlighted 报告策略组当前是否仍处于 2 秒跨页定位高亮窗口内。
func (s *Shell) isGroupHighlighted(group string, now time.Time) bool {
	return group != "" && s.locate.group == group && !now.After(s.locate.until)
}

// cancelLocate 在用户主动交互后提前熄灭跨页定位高亮。
func (s *Shell) cancelLocate() { s.locate.group = "" }

// syncAllScopeSearch 在「全部」作用域搜索且当前组没有命中时，把工作台切到
// 首个有命中的组。只在搜索词或作用域变化后的第一帧触发一次，避免每帧重复
// 下发命令（与定位一致：命令由事件驱动，绘制本身不改变 app 状态）。
func (s *Shell) syncAllScopeSearch(snap app.Snapshot) {
	prefs := snap.Proxies.Prefs
	changed := s.proxies.searchScope != prefs.Scope ||
		s.proxies.searchQuery != prefs.Query || s.proxies.searchFilter != prefs.Filter
	s.proxies.searchScope, s.proxies.searchQuery, s.proxies.searchFilter = prefs.Scope, prefs.Query, prefs.Filter
	if !changed || prefs.Scope != uistate.ProxyScopeAll ||
		strings.TrimSpace(prefs.Query) == "" {
		return
	}
	if group, ok := activeGroup(snap.Proxies); ok && len(group.Nodes) > 0 {
		return
	}
	for _, g := range snap.Proxies.Groups {
		if g.MatchCount > 0 {
			s.proxies.nav = nil
			s.app.SetProxyActiveGroup(g.Name)
			return
		}
	}
}

// syncProxyNav 丢弃已被配置移除的导航祖先：面包屑只能指向当前仍存在的组。
// 活动组本身消失时整条导航作废，等用户重新选择入口组。
func (s *Shell) syncProxyNav(snap app.Snapshot) {
	if len(s.proxies.nav) == 0 {
		return
	}
	if groupIndex(snap.Proxies.Groups, snap.Proxies.ActiveGroup) < 0 {
		s.proxies.nav = nil
		return
	}
	kept := s.proxies.nav[:0]
	for _, name := range s.proxies.nav {
		if groupIndex(snap.Proxies.Groups, name) >= 0 {
			kept = append(kept, name)
		}
	}
	s.proxies.nav = kept
}

// proxyNavHas 报告名称为 name 的组是否已在当前导航路径上。
func (s *Shell) proxyNavHas(name string) bool {
	for _, ancestor := range s.proxies.nav {
		if ancestor == name {
			return true
		}
	}
	return false
}

// proxyNavBlocks 报告从组 g 进入 child 是否会形成循环引用：进入自身，
// 或进入已经在上层路径上的组都不允许。
func (s *Shell) proxyNavBlocks(g app.GroupView, child string) bool {
	return child == "" || child == g.Name || s.proxyNavHas(child)
}

// enterNestedGroup 从父组进入嵌套子组：把父组压入会话内导航栈，再切换
// 活动组；不写视图偏好。循环引用时不切换并返回 false。
func (s *Shell) enterNestedGroup(parent, child string) bool {
	if child == "" || child == parent || s.proxyNavHas(child) {
		return false
	}
	s.proxies.nav = append(s.proxies.nav, parent)
	s.app.EnterProxyGroup(child)
	return true
}

// leaveNestedGroup 返回上一级组；各组网格滚动位置由 grids 逐组保留。
func (s *Shell) leaveNestedGroup() {
	if len(s.proxies.nav) == 0 {
		return
	}
	last := len(s.proxies.nav) - 1
	parent := s.proxies.nav[last]
	s.proxies.nav = s.proxies.nav[:last]
	s.app.EnterProxyGroup(parent)
}

// proxiesSearch 绘制搜索框与作用域 segmented；改动立即写入快照，由 app
// 层重算命中。清空由搜索框自带的清除按钮、空态入口与工具条的清除筛选承担。
// 搜索框非空时 Esc 清空；已经为空时 Esc 把焦点交给组栏或窄窗组下拉。
func (s *Shell) proxiesSearch(c *mygoui.Context, snap app.Snapshot, p theme.Palette) {
	before := s.filter
	searchW := float32(200)
	if s.proxies.narrow {
		searchW = 140
	}
	field := gginput.New(c, &s.filter,
		gginput.SM,
		inputSkin(p),
		gginput.Pill(true),
		gginput.Placeholder(locales.ProxiesFilterPlaceholder()),
		gginput.Name(locales.ProxiesSearchLabel()),
	)
	field.Width(searchW).Bind(&s.proxies.searchFocus)
	s.proxies.searchFocused = field.Focused()
	// 空态（启动中/失败/无订阅）没有组栏也没有头部下拉，Esc 不注册退出焦点，
	// 免得把焦点请求挂到一个永远不出现的控件上。
	if !s.pageMotion.leaving && s.proxies.searchFocused && len(snap.Proxies.Groups) > 0 {
		c.OnWindowShortcut(0, mygoui.KeyEscape, func() { s.leaveProxySearch(c) })
	}
	if s.filter != before {
		s.cancelLocate()
		s.app.SetProxyQuery(s.filter)
	}
	prefs := snap.Proxies.Prefs
	scopeIdx := 0
	if prefs.Scope == uistate.ProxyScopeAll {
		scopeIdx = 1
	}
	ggsegmented.New(c, scopeIdx, []ggsegmented.Item{
		{Label: locales.ProxiesScopeGroup()},
		{Label: locales.ProxiesScopeAll()},
	},
		ggsegmented.SM,
		ggsegmented.Pill(true),
		segmentedSkin(p),
		ggsegmented.Name(locales.ProxiesScopeLabel()),
		ggsegmented.OnSelect(func(i int) {
			opt := uistate.ProxyScopeGroup
			if i == 1 {
				opt = uistate.ProxyScopeAll
			}
			if prefs.Scope != opt {
				s.cancelLocate()
				s.app.SetProxyScope(opt)
			}
		}),
	)
	if !s.proxies.narrow {
		ggseparator.New(c, ggseparator.Vertical(true), ggseparator.Length(18))
	}
}

// proxiesActions 绘制模式切换、错误提示与全部测速。
func (s *Shell) proxiesActions(c *mygoui.Context, snap app.Snapshot, p theme.Palette) {
	if snap.Run.ModeRejectSeq != s.modeRejectSeen {
		s.modeRejectSeen = snap.Run.ModeRejectSeq
		s.pendingMode = ""
	}
	if s.pendingMode != "" && s.pendingMode == snap.Run.Mode {
		s.pendingMode = ""
	}
	current := modeIndex(snap.Run.Mode)
	s.modeIndex = current
	pendingIdx := -1
	if s.pendingMode != "" {
		pendingIdx = modeIndex(s.pendingMode)
	}

	if (snap.Run.Failure != "" || snap.Run.ModeError != "") && snap.Run.Phase == app.PhaseReady {
		mygoui.Text(c, locales.ProxiesModeFailed()).
			FontSize(theme.TextSmall).
			TextColor(p.RedText).
			SingleLine()
	}

	ggsegmented.New(c, current, []ggsegmented.Item{
		{Label: locales.TrayModeRule(), Tint: p.Accent},
		{Label: locales.TrayModeGlobal(), Tint: p.Purple},
		{Label: locales.TrayModeDirect(), Tint: p.Green},
	},
		ggsegmented.SM,
		ggsegmented.Pill(true),
		ggsegmented.Pending(pendingIdx),
		ggsegmented.Rejected(snap.Run.ModeRejectSeq),
		segmentedSkin(p),
		ggsegmented.Name(locales.TrayMode()),
		ggsegmented.OnSelect(func(i int) {
			next := modeAt(i)
			if next == snap.Run.Mode && s.pendingMode == "" {
				return
			}
			s.cancelLocate()
			s.pendingMode = next
			s.app.SetMode(next)
		}),
	)

	if len(snap.Proxies.Groups) > 0 {
		if !s.proxies.narrow {
			ggseparator.New(c, ggseparator.Vertical(true), ggseparator.Length(18))
		}
		if widget.CapsuleButton(c, locales.ProxiesChains(), ggbutton.Outline, ggbutton.SM,
			buttonSkin(p), ggbutton.Leading(icons.Link),
			ggbutton.Name(locales.ProxiesChains()),
		).Clicked() {
			s.cancelLocate()
			s.openChainsManager("")
		}
		s.proxiesTestAllButton(c, snap, p)
	}
}

// proxiesTestAllButton 绘制胶囊形「全部测速」按钮，进行中显示进度。
func (s *Shell) proxiesTestAllButton(
	c *mygoui.Context, snap app.Snapshot, p theme.Palette,
) {
	progress := snap.Proxies.Testing
	name := locales.ProxiesTestAll()
	label := "测速"
	if progress.Testing {
		name = locales.ProxiesTestAllProgress(progress.Done, progress.Total)
		label = name
	}
	btn := widget.CapsuleButton(c, label, ggbutton.Outline, ggbutton.SM,
		buttonSkin(p), ggbutton.Leading(icons.GroupAuto),
		ggbutton.Name(name), ggbutton.Tooltip(name), ggbutton.Loading(progress.Testing),
	)
	if btn.Clicked() && !progress.Testing {
		s.cancelLocate()
		s.app.TestAll()
	}
}

// proxiesBody 绘制提示、空态或双栏工作台。窄窗（内容宽 < ProxiesNarrowWidth）
// 不画组栏，工作台占满宽度，并从头部下拉切换组。
func (s *Shell) proxiesBody(c *mygoui.Context, snap app.Snapshot, p theme.Palette) {
	if snap.Run.Phase == app.PhaseFailed || len(snap.Proxies.Groups) == 0 {
		mygoui.Column(c).Fill().Translate(s.pageMotion.list(c), 0).Children(func() {
			s.proxiesEmpty(c, snap, p)
		})
		return
	}
	s.updateProxyNarrow(c)
	mygoui.Column(c).Grow(1).Children(func() {
		s.portFallbackNotice(c, snap, p)
		mygoui.Row(c).
			Grow(1).
			MinHeight(0).
			// 两栏必须铺满剩余高度：默认的居中会让高组网格超出窗口并被
			// 裁掉头部，网格也无法滚动。
			AlignItems(mygoui.Stretch).
			Gap(theme.SpaceL).
			Padding(0, theme.PagePaddingX, theme.SpaceM).
			Children(func() {
				if !s.proxies.narrow {
					s.proxiesRail(c, snap, p)
				}
				s.proxiesWorkbench(c, snap, p)
			})
	})
}

// updateProxyNarrow 按窗口内容宽判断是否降级为单栏。内容宽取窗口宽减去页面
// 左右内边距；窗口尺寸在构建前即可知，因此不必等一帧再测量。
func (s *Shell) updateProxyNarrow(c *mygoui.Context) {
	width, _ := c.Size()
	if width <= 0 {
		return
	}
	s.proxies.narrow = width-2*theme.PagePaddingX < theme.ProxiesNarrowWidth
}

// portFallbackNotice 提示首选端口被占用后的回退。
func (s *Shell) portFallbackNotice(c *mygoui.Context, snap app.Snapshot, p theme.Palette) {
	if !snap.Run.PortFallback {
		return
	}
	mygoui.Row(c).
		Margin(0, theme.PagePaddingX, theme.SpaceS, theme.PagePaddingX).
		Padding(theme.SpaceS, 12).
		Radius(theme.RadiusBox).
		Border(1, p.Orange.Alpha(0.35)).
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

// leaveProxySearch 把键盘焦点移出搜索框：宽窗交给组栏，窄窗交给头部的组
// 下拉，让 Esc 之后可以继续用方向键切组。两者都不存在时什么也不做。
func (s *Shell) leaveProxySearch(c *mygoui.Context) {
	if s.filter != "" {
		s.filter = ""
		s.cancelLocate()
		s.app.SetProxyQuery("")
		return
	}
	if s.proxies.narrow {
		s.proxies.headGroupFocus.Focus(c)
		return
	}
	s.proxies.railFocus.Focus(c)
}

// proxyCardHandle 返回一张卡片的焦点句柄，按组名与节点名缓存：同名节点在
// 不同组里各有一张卡片，因此键要带上组名。
func (s *Shell) proxyCardHandle(group, node string) *mygoui.Handle {
	if s.proxies.cards == nil {
		s.proxies.cards = map[proxyCardKey]*mygoui.Handle{}
	}
	key := proxyCardKey{group, node}
	h := s.proxies.cards[key]
	if h == nil {
		h = &mygoui.Handle{}
		s.proxies.cards[key] = h
	}
	return h
}

// groupIndex 返回组在组总览中的下标；找不到时返回 -1。
func groupIndex(groups []app.GroupView, name string) int {
	for i, g := range groups {
		if g.Name == name {
			return i
		}
	}
	return -1
}

// activeGroup 返回当前活动组；偏好为空或失效时回退首个组。
func activeGroup(v app.ProxiesView) (app.GroupView, bool) {
	for _, g := range v.Groups {
		if g.Name == v.ActiveGroup {
			return g, true
		}
	}
	if len(v.Groups) > 0 {
		return v.Groups[0], true
	}
	return app.GroupView{}, false
}
