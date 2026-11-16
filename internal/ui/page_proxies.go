package ui

import (
	"time"

	mygoui "github.com/egoist/mygo/ui"

	"github.com/myclash/myclash/internal/app"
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
}

// proxiesPage 按状态给出空态、失败态，或双栏工作台。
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

// proxiesSearch 绘制搜索框；改动立即写入快照，由 app 层重算命中。
func (s *Shell) proxiesSearch(c *mygoui.Context) {
	field := mygoui.SearchField(c, &s.filter).
		Placeholder(locales.ProxiesFilterPlaceholder()).
		Height(theme.ControlHeight).
		Width(220).
		Radius(theme.RadiusRow)
	if field.Changed() {
		s.cancelLocate()
		s.app.SetProxyQuery(s.filter)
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

	if len(snap.Proxies.Groups) > 0 {
		if widget.SmallButton(c, p, icons.Refresh, locales.ProxiesTestAll(), false).Clicked() {
			s.cancelLocate()
			s.app.TestAll()
		}
	}
}

// proxiesBody 绘制提示、空态或双栏工作台。
func (s *Shell) proxiesBody(c *mygoui.Context, snap app.Snapshot, p theme.Palette) {
	if snap.Run.Phase == app.PhaseFailed || len(snap.Proxies.Groups) == 0 {
		s.proxiesEmpty(c, snap, p)
		return
	}
	mygoui.Column(c).Grow(1).Children(func() {
		s.portFallbackNotice(c, snap, p)
		s.proxiesPath(c, snap, p)
		mygoui.Row(c).
			Grow(1).
			MinHeight(0).
			Gap(theme.SpaceL).
			Padding(0, theme.PagePaddingX, theme.PagePaddingBottom).
			Children(func() {
				s.proxiesRail(c, snap, p)
				s.proxiesWorkbench(c, snap, p)
			})
	})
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
