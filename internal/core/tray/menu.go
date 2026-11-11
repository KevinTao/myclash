// Package tray 构造托盘菜单。
//
// 它只依赖一个中立的展示状态（State）与回调（Actions），不引用 app 包，
// 因此菜单逻辑可以在没有应用实例的情况下测试。
package tray

import (
	"github.com/egoist/mygo"

	"github.com/myclash/myclash/locales"
)

// Node 是一个可选的节点。
type Node struct {
	// Name 是节点名，同时是菜单项的标识。
	Name string
	// Selected 表示它是所在组当前的选择。
	Selected bool
}

// Group 是一个策略组及其成员。
type Group struct {
	// Name 是组名。
	Name string
	// Nodes 是组内成员。
	Nodes []Node
}

// State 是构造菜单所需的全部状态。
type State struct {
	// Groups 是策略组，按界面顺序。
	Groups []Group
	// Mode 是当前代理模式：rule、global 或 direct。
	Mode string
	// Sysproxy 表示系统代理是否已开启。
	Sysproxy bool
	// HasCore 表示内核已就绪；未就绪时节点菜单不可用。
	HasCore bool
}

// Actions 是菜单触发的动作。
type Actions struct {
	// ShowWindow 显示主窗口。
	ShowWindow func()
	// SetMode 切换代理模式。
	SetMode func(mode string)
	// SelectNode 在策略组中选择节点。
	SelectNode func(group, node string)
	// ToggleSysproxy 开关系统代理。
	ToggleSysproxy func(on bool)
	// RestartCore 重新启动内核。
	RestartCore func()
	// Quit 退出应用。
	Quit func()
}

// 代理模式的取值，与内核一致。
const (
	ModeRule   = "rule"
	ModeGlobal = "global"
	ModeDirect = "direct"
)

// Build 按当前状态构造菜单。每次状态变化都应重新构造并 SetMenu。
func Build(st State, act Actions) *mygo.Menu {
	items := []*mygo.MenuItem{
		{
			Label: locales.TrayShowWindow(),
			Click: func(*mygo.MenuItem, *mygo.Window) { call(act.ShowWindow) },
		},
		mygo.Separator(),
		{
			Label:   locales.TrayMode(),
			Submenu: modeItems(st.Mode, act),
		},
	}
	if len(st.Groups) > 0 {
		items = append(items, &mygo.MenuItem{
			Label:    locales.TrayGroups(),
			Disabled: !st.HasCore,
			Submenu:  groupItems(st.Groups, act),
		})
	}
	items = append(items,
		&mygo.MenuItem{
			Label:   locales.TraySysproxy(),
			Type:    mygo.MenuItemCheckbox,
			Checked: st.Sysproxy,
			Click: func(item *mygo.MenuItem, _ *mygo.Window) {
				if act.ToggleSysproxy != nil {
					act.ToggleSysproxy(item.Checked)
				}
			},
		},
		mygo.Separator(),
		&mygo.MenuItem{
			Label: locales.TrayRestartCore(),
			Click: func(*mygo.MenuItem, *mygo.Window) { call(act.RestartCore) },
		},
		mygo.Separator(),
		&mygo.MenuItem{
			Label: locales.TrayQuit(),
			Role:  mygo.RoleQuit,
			Click: func(*mygo.MenuItem, *mygo.Window) { call(act.Quit) },
		},
	)
	return mygo.NewMenu(items)
}

// modeItems 构造三种代理模式的单选菜单。
func modeItems(current string, act Actions) []*mygo.MenuItem {
	modes := []struct {
		value string
		label func() string
	}{
		{ModeRule, locales.TrayModeRule},
		{ModeGlobal, locales.TrayModeGlobal},
		{ModeDirect, locales.TrayModeDirect},
	}

	out := make([]*mygo.MenuItem, 0, len(modes))
	for _, m := range modes {
		mode := m.value
		out = append(out, &mygo.MenuItem{
			Label:   m.label(),
			Type:    mygo.MenuItemRadio,
			Checked: current == mode,
			Click: func(*mygo.MenuItem, *mygo.Window) {
				if act.SetMode != nil {
					act.SetMode(mode)
				}
			},
		})
	}
	return out
}

// groupItems 构造「策略组 → 成员」的二级菜单。
func groupItems(groups []Group, act Actions) []*mygo.MenuItem {
	out := make([]*mygo.MenuItem, 0, len(groups))
	for _, g := range groups {
		group := g.Name
		members := make([]*mygo.MenuItem, 0, len(g.Nodes))
		for _, n := range g.Nodes {
			name := n.Name
			members = append(members, &mygo.MenuItem{
				Label:   name,
				Type:    mygo.MenuItemRadio,
				Checked: n.Selected,
				Click: func(*mygo.MenuItem, *mygo.Window) {
					if act.SelectNode != nil {
						act.SelectNode(group, name)
					}
				},
			})
		}
		out = append(out, &mygo.MenuItem{Label: group, Submenu: members})
	}
	return out
}

// call 调用可能为空的回调。
func call(fn func()) {
	if fn != nil {
		fn()
	}
}
