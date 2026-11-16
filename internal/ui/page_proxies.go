package ui

import (
	"strings"
	"time"

	mygoui "github.com/egoist/mygo/ui"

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
	rail      mygoui.ListState
	grids     map[string]*mygoui.ListState
	gridWidth float32
	cols      int
	// showFlag 记录当前卡片宽度是否还放得下地区旗帜；宽度跨过阈值时
	// 请求重绘，避免首帧估计宽度留下的旧排布。
	showFlag bool
	// lastQuery 与 lastRegion 记录上一帧的搜索词与地区筛选，变化时把活动
	// 网格的滚动位置复位，避免旧位置落到新结果集之外。
	lastQuery  string
	lastRegion string
	// searchScope 记录上一次已经处理过的搜索作用域与搜索词，用于全部作用域
	// 下把工作台切到首个命中组（只处理一次，避免每帧重复下发命令）。
	searchScope string
	searchQuery string
	// nav 是嵌套组导航栈：从根到当前组的父组，只存在于会话内，不写偏好。
	// 空表示当前组是导航起点；返回时逐级弹出，上一组的网格滚动位置由
	// grids 保留。
	nav []string
	// narrow 记录上一帧是否处在窄窗降级：内容宽小于 ProxiesNarrowWidth 时
	// 组栏折叠为工作台头部的组选择下拉，节点区占满宽度。
	narrow bool
}

// proxiesBreadcrumbSep 是面包屑分隔符。
const proxiesBreadcrumbSep = " › "

// proxiesPage 按状态给出空态、失败态，或双栏工作台。
func (s *Shell) proxiesPage(c *mygoui.Context, snap app.Snapshot, p theme.Palette) {
	s.syncLocateState(c, snap)
	s.syncProxyNav(snap)
	s.syncAllScopeSearch(snap)
	s.pageShell(c, p, locales.NavProxies(), func() {
		s.proxiesSearch(c, snap, p)
	}, func() {
		s.proxiesActions(c, snap, p)
	}, func() {
		s.proxiesBody(c, snap, p)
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
		s.proxies.searchQuery != prefs.Query
	s.proxies.searchScope, s.proxies.searchQuery = prefs.Scope, prefs.Query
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
func (s *Shell) proxiesSearch(c *mygoui.Context, snap app.Snapshot, p theme.Palette) {
	field := mygoui.SearchField(c, &s.filter).
		Placeholder(locales.ProxiesFilterPlaceholder()).
		Label(locales.ProxiesSearchLabel()).
		Height(theme.ControlHeight).
		Width(200).
		Radius(theme.RadiusRow)
	if field.Changed() {
		s.cancelLocate()
		s.app.SetProxyQuery(s.filter)
	}
	prefs := snap.Proxies.Prefs
	track := widget.SegmentTrack(c, p)
	track.Label(locales.ProxiesScopeLabel())
	track.Children(func() {
		for _, opt := range []string{uistate.ProxyScopeGroup, uistate.ProxyScopeAll} {
			label := locales.ProxiesScopeGroup()
			if opt == uistate.ProxyScopeAll {
				label = locales.ProxiesScopeAll()
			}
			seg := widget.Segment(c, p, label, prefs.Scope == opt)
			if seg.Clicked() && prefs.Scope != opt {
				s.cancelLocate()
				s.app.SetProxyScope(opt)
			}
		}
	})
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

	if len(snap.Proxies.Groups) > 0 {
		s.proxiesTestAllButton(c, snap, p)
	}
}

// proxiesTestAllButton 绘制「全部测速」：进行中显示 完成/总数 并禁用，
// 避免重复触发去重测速。
func (s *Shell) proxiesTestAllButton(
	c *mygoui.Context, snap app.Snapshot, p theme.Palette,
) {
	progress := snap.Proxies.Testing
	label := locales.ProxiesTestAll()
	if progress.Testing {
		label = locales.ProxiesTestAllProgress(progress.Done, progress.Total)
	}
	btn := widget.SmallButton(c, p, icons.Refresh, label, false)
	btn.Disabled(progress.Testing)
	if btn.Clicked() && !progress.Testing {
		s.cancelLocate()
		s.app.TestAll()
	}
}

// proxiesBody 绘制提示、空态或双栏工作台。窄窗（内容宽 < ProxiesNarrowWidth）
// 不画组栏，工作台占满宽度，并从头部下拉切换组。
func (s *Shell) proxiesBody(c *mygoui.Context, snap app.Snapshot, p theme.Palette) {
	if snap.Run.Phase == app.PhaseFailed || len(snap.Proxies.Groups) == 0 {
		s.proxiesEmpty(c, snap, p)
		return
	}
	s.updateProxyNarrow(c)
	mygoui.Column(c).Grow(1).Children(func() {
		s.portFallbackNotice(c, snap, p)
		s.proxiesPath(c, snap, p)
		mygoui.Row(c).
			Grow(1).
			MinHeight(0).
			// 两栏必须铺满剩余高度：默认的居中会让高组网格超出窗口并被
			// 裁掉头部，网格也无法滚动。
			AlignItems(mygoui.Stretch).
			Gap(theme.SpaceL).
			Padding(0, theme.PagePaddingX, theme.PagePaddingBottom).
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
		Padding(theme.SpaceS, theme.PagePaddingX).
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
