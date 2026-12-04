package main

import (
	_ "embed"
	"log/slog"
	"runtime"
	"sync"
	"time"

	"github.com/egoist/mygo"
	mygoui "github.com/egoist/mygo/ui"

	"github.com/myclash/myclash/internal/app"
	"github.com/myclash/myclash/internal/config/verge"
	"github.com/myclash/myclash/internal/core/tray"
	appui "github.com/myclash/myclash/internal/ui"
	"github.com/myclash/myclash/locales"
)

//go:embed resources/tray-template.png
var trayOnTemplate []byte

//go:embed resources/tray-off-template.png
var trayOffTemplate []byte

//go:embed resources/tray.png
var trayOnColor []byte

//go:embed resources/tray-off.png
var trayOffColor []byte

// startTray 创建托盘图标，并在快照变化时刷新快捷面板与托盘菜单。
//
// macOS / Windows 左键按「托盘左键点击」设置弹出快捷面板、显示主窗口、
// 弹出原生菜单或不执行操作；右键始终弹出原有菜单。Linux 的 AppIndicator
// 只支持菜单，保留原生菜单作为唯一入口。
func startTray(a *app.App, shell *appui.Shell) {
	actions := trayActions(a, shell)
	initial := a.Snapshot()
	active := trayProxyActive(initial)
	linux := runtime.GOOS != "darwin" && runtime.GOOS != "windows"
	icon, template := trayIcon(active, linux)

	opts := mygo.TrayOptions{
		ID:             "main",
		Icon:           icon,
		IconIsTemplate: template,
		ToolTip:        trayToolTip(active),
	}
	if linux {
		opts.Menu = tray.Build(toTrayState(initial), actions)
	}
	tr, err := mygo.NewTray(opts)
	if err != nil {
		slog.Warn("托盘创建失败，应用继续运行", "err", err)
		return
	}

	togglePanel, closePanel, refreshPanel := newTrayFlyout(tr, shell)
	shell.SetPopoverDismiss(closePanel)

	// showMenu 只为这一次点击安装原生菜单，随后移除，让左键继续走 OnClick。
	showMenu := func() {
		tr.SetMenu(tray.Build(toTrayState(a.Snapshot()), actions))
		defer tr.SetMenu(nil)
		tr.PopUpMenu()
	}
	panelActions := trayPanel{toggle: togglePanel, close: closePanel, menu: showMenu}
	if linux {
		// AppIndicator 不汇报左键点击；保留菜单，点击回调若触发则按
		// 「显示主窗口」降级。
		tr.OnClick(func() { handleTrayLinuxClick(a, shell) })
		tr.OnRightClick(showMenu)
	} else {
		tr.OnClick(func() { handleTrayLeftClick(a, shell, panelActions) })
		tr.OnRightClick(func() {
			closePanel()
			showMenu()
		})
	}

	installTraySnapshotHook(a, tr, actions, linux, initial, refreshPanel)

	mygo.App.OnWillQuit(func(*mygo.QuitEvent) {
		closePanel()
	})
}

// installTraySnapshotHook 在快照变化时同步状态图标、快捷面板与 Linux 菜单。
func installTraySnapshotHook(
	a *app.App, tr *mygo.Tray, actions tray.Actions, linux bool, initial app.Snapshot, refresh func(),
) {
	lastActive := trayProxyActive(initial)
	lastMenu := ""
	if linux {
		lastMenu = menuSignature(initial)
	}
	update := func() {
		// 轻量模式没有主窗口，快照回调可能来自后台。切回主线程后再读最新状态。
		s := a.Snapshot()
		if active := trayProxyActive(s); active != lastActive {
			icon, template := trayIcon(active, linux)
			if err := tr.SetIcon(icon, template); err != nil {
				slog.Warn("更新托盘图标失败", "err", err)
			} else {
				lastActive = active
				tr.SetToolTip(trayToolTip(active))
			}
		}
		refresh()
		if linux {
			if sig := menuSignature(s); sig != lastMenu {
				lastMenu = sig
				tr.SetMenu(tray.Build(toTrayState(s), actions))
			}
		}
	}
	a.SetSnapshotHook(func(app.Snapshot) { mygo.RunOnMain(update) })
	update()
}

// trayActions 组装托盘菜单与快捷面板共用的应用动作。
func trayActions(a *app.App, shell *appui.Shell) tray.Actions {
	return tray.Actions{
		ShowWindow:     shell.Show,
		SetMode:        a.SetMode,
		SelectNode:     a.SelectProxy,
		ToggleSysproxy: a.ApplySysproxy,
		RestartCore:    a.RestartKernel,
		Quit: func() {
			mygo.App.Quit()
		},
	}
}

// trayProxyActive 要求内核就绪，且系统代理或 TUN 已实际开启。
func trayProxyActive(s app.Snapshot) bool {
	return s.Run.Phase == app.PhaseReady && (s.Sysproxy.Enabled || s.System.Tun.Active)
}

// trayIcon 为 macOS 和 Windows 返回系统着色模板，为 Linux 返回带深色描边的彩色图标。
func trayIcon(active, linux bool) (icon []byte, template bool) {
	if linux {
		if active {
			return trayOnColor, false
		}
		return trayOffColor, false
	}
	if active {
		return trayOnTemplate, true
	}
	return trayOffTemplate, true
}

func trayToolTip(active bool) string {
	if active {
		return locales.TrayProxyActive()
	}
	return locales.TrayProxyInactive()
}

// trayFlyoutReopenDebounce 抑制 Windows 托盘点击先触发失焦关闭、随后又打开面板。
const trayFlyoutReopenDebounce = 220 * time.Millisecond

// trayFlyoutWindow 抽象快捷面板窗口生命周期，便于并发安全控制与单元测试。
type trayFlyoutWindow interface {
	// Close 关闭快捷面板窗口。
	Close()
	// Invalidate 标记快捷面板需要重绘。
	Invalidate()
}

// trayFlyoutController 线程安全地管理托盘快捷面板的开关、防重弹与跨线程刷新。
type trayFlyoutController struct {
	mu             sync.Mutex
	panel          *trayFlyoutSession
	lastClosedAt   time.Time
	reopenDebounce time.Duration
	now            func() time.Time
	open           func(onClosed func()) trayFlyoutWindow
	onClosed       func()
	runOnMain      func(func())
}

type trayFlyoutSession struct{ window trayFlyoutWindow }

// toggle 在弹出与收起之间切换；若面板刚在防抖窗口内失焦关闭，则视为本次点击已收起。
func (c *trayFlyoutController) toggle() {
	c.mu.Lock()
	if c.panel != nil {
		p := c.detach()
		c.mu.Unlock()
		if p != nil {
			p.Close()
		}
		return
	}
	if c.reopenDebounce > 0 && !c.lastClosedAt.IsZero() && c.now().Sub(c.lastClosedAt) < c.reopenDebounce {
		c.mu.Unlock()
		return
	}
	session := &trayFlyoutSession{}
	c.panel = session
	c.mu.Unlock()

	w := c.open(func() {
		c.mu.Lock()
		if c.panel == session {
			c.detach()
			c.lastClosedAt = c.now()
		}
		c.mu.Unlock()
	})
	c.mu.Lock()
	if c.panel == session {
		session.window = w
		c.mu.Unlock()
		return
	}
	c.mu.Unlock()
	if w != nil {
		w.Close()
	}
}

// detach 清理当前弹层的视图状态并移交窗口；调用方持有 mu。
func (c *trayFlyoutController) detach() trayFlyoutWindow {
	if c.panel == nil {
		return nil
	}
	w := c.panel.window
	c.panel = nil
	if c.onClosed != nil {
		c.onClosed()
	}
	return w
}

// close 关闭当前已打开的快捷面板；未打开时无操作。
func (c *trayFlyoutController) close() {
	c.mu.Lock()
	p := c.detach()
	c.mu.Unlock()
	if p != nil {
		p.Close()
	}
}

// refresh 在主线程触发已打开面板重绘，避免快照回调跨 goroutine 直接访问窗口。
func (c *trayFlyoutController) refresh() {
	c.mu.Lock()
	hasPanel := c.panel != nil && c.panel.window != nil
	c.mu.Unlock()
	if !hasPanel {
		return
	}
	dispatch := func() {
		c.mu.Lock()
		var p trayFlyoutWindow
		if c.panel != nil {
			p = c.panel.window
		}
		c.mu.Unlock()
		if p != nil {
			p.Invalidate()
		}
	}
	if c.runOnMain != nil {
		c.runOnMain(dispatch)
		return
	}
	dispatch()
}

// newTrayFlyout 创建快捷面板的开关、关闭与刷新动作。
//
// 面板是托盘图标下方的 Flyout：Focusable 让它获得键盘焦点，并在再次点击
// 托盘图标、点击外部或按 Esc 时自动收起；控制器保证防重弹、并发安全与关闭清理。
func newTrayFlyout(tr *mygo.Tray, shell *appui.Shell) (toggle, close, refresh func()) {
	ctrl := &trayFlyoutController{
		now: time.Now,
		open: func(onClosed func()) trayFlyoutWindow {
			w := mygo.NewFlyout(mygo.FlyoutOptions{
				Tray:      tr,
				Placement: mygo.PlacementBottom,
				Gap:       6,
				Width:     appui.QuickPanelWidth,
				Height:    appui.QuickPanelHeight,
				Focusable: true,
				Popover:   true,
				Shadow:    true,
				Content:   mygoui.View(shell.QuickPanel),
			})
			w.OnClosed(onClosed)
			return w
		},
		onClosed:  shell.ResetPopoverTransient,
		runOnMain: mygo.RunOnMain,
	}
	if runtime.GOOS == "windows" {
		ctrl.reopenDebounce = trayFlyoutReopenDebounce
	}
	return ctrl.toggle, ctrl.close, ctrl.refresh
}

// trayPanel 把快捷面板的开关、关闭与菜单动作打包，供左键分发按设置调用。
type trayPanel struct {
	// toggle 在快捷面板与隐藏之间切换。
	toggle func()
	// close 关闭已打开的面板；未打开时无操作。
	close func()
	// menu 弹出原生托盘菜单。
	menu func()
}

// handleTrayLeftClick 按当前「托盘左键点击」设置分发 macOS / Windows 的左键动作。
//
// 未识别的值回落到快捷面板，避免设置损坏后左键完全失效。
func handleTrayLeftClick(a *app.App, shell *appui.Shell, panel trayPanel) {
	switch a.Snapshot().Settings.Config.TrayClick {
	case verge.TrayPopover:
		panel.toggle()
	case verge.TrayShowWindow:
		panel.close()
		shell.Show()
	case verge.TrayMenu:
		panel.close()
		panel.menu()
	case verge.TrayNone:
	default:
		panel.toggle()
	}
}

// handleTrayLinuxClick 在只支持菜单的 Linux 托盘上按「显示主窗口」降级。
func handleTrayLinuxClick(a *app.App, shell *appui.Shell) {
	switch a.Snapshot().Settings.Config.TrayClick {
	case verge.TrayNone, verge.TrayMenu:
		return
	default:
		shell.Show()
	}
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
