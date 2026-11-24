package main

import (
	_ "embed"
	"log/slog"
	"runtime"

	"github.com/egoist/mygo"

	"github.com/myclash/myclash/internal/app"
	"github.com/myclash/myclash/internal/config/verge"
	"github.com/myclash/myclash/internal/core/tray"
	appui "github.com/myclash/myclash/internal/ui"
)

//go:embed resources/tray-template.png
var trayTemplate []byte

//go:embed resources/tray.png
var trayColor []byte

// startTray 创建托盘图标，并在快照变化时重建菜单。
func startTray(a *app.App, shell *appui.Shell) {
	actions := tray.Actions{
		ShowWindow:     shell.Show,
		SetMode:        a.SetMode,
		SelectNode:     a.SelectProxy,
		ToggleSysproxy: a.ApplySysproxy,
		RestartCore:    a.RestartKernel,
		Quit: func() {
			mygo.App.Quit()
		},
	}

	// macOS / Windows 用黑透明模板，由系统菜单栏着色；Linux 面板不套用
	// 模板，保留彩色标志以免在深色面板上不可见。
	icon, template := trayTemplate, true
	if runtime.GOOS != "darwin" && runtime.GOOS != "windows" {
		icon, template = trayColor, false
	}
	tr, err := mygo.NewTray(mygo.TrayOptions{
		ID:             "main",
		Icon:           icon,
		IconIsTemplate: template,
		ToolTip:        "MyClash",
		Menu:           tray.Build(toTrayState(a.Snapshot()), actions),
	})
	if err != nil {
		slog.Warn("托盘创建失败，应用继续运行", "err", err)
		return
	}
	tr.OnClick(func() {
		switch a.Snapshot().Settings.Config.TrayClick {
		case verge.TrayNone, verge.TrayMenu:
			return
		default:
			shell.Show()
		}
	})

	// 只在菜单内容真的变化时重建，避免测速时每次刷新都重建菜单。
	last := ""
	a.SetSnapshotHook(func(s app.Snapshot) {
		sig := menuSignature(s)
		if sig == last {
			return
		}
		last = sig
		tr.SetMenu(tray.Build(toTrayState(s), actions))
	})
}

// toTrayState 把快照转换成托盘需要的展示状态。
func toTrayState(s app.Snapshot) tray.State {
	st := tray.State{
		Mode:     s.Run.Mode,
		Sysproxy: s.Sysproxy.Enabled,
		HasCore:  s.Run.Phase == app.PhaseReady,
	}
	for _, g := range s.Proxies.Groups {
		group := tray.Group{Name: g.Name}
		for _, n := range g.Nodes {
			group.Nodes = append(group.Nodes, tray.Node{Name: n.Name, Selected: n.Name == g.Now})
		}
		st.Groups = append(st.Groups, group)
	}
	return st
}

// menuSignature 概括菜单内容；变化时才需要重建。
func menuSignature(s app.Snapshot) string {
	sig := s.Run.Mode + "|" + string(s.Run.Phase)
	if s.Sysproxy.Enabled {
		sig += "|proxy"
	}
	for _, g := range s.Proxies.Groups {
		sig += "|" + g.Name + "=" + g.Now + ":" + itoa(len(g.Nodes))
	}
	return sig
}

// itoa 把非负整数转成十进制字符串。
func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var buf [8]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	return string(buf[i:])
}
