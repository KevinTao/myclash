package main

import (
	"bytes"
	"image/png"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/myclash/myclash/internal/app"
	"github.com/myclash/myclash/internal/config/verge"
	appui "github.com/myclash/myclash/internal/ui"
)

func TestTrayProxyActive(t *testing.T) {
	ready := app.DefaultSnapshot()
	ready.Run.Phase = app.PhaseReady
	preference := ready
	preference.System.Tun.Enabled = true
	system := ready
	system.Sysproxy.Enabled = true
	tun := ready
	tun.System.Tun.Active = true
	starting := system
	starting.Run.Phase = app.PhaseStarting
	for _, tt := range []struct {
		name string
		snap app.Snapshot
		want bool
	}{
		{name: "off", snap: ready},
		{name: "TUN preference only", snap: preference},
		{name: "system proxy", snap: system, want: true},
		{name: "verified TUN", snap: tun, want: true},
		{name: "core starting", snap: starting},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if got := trayProxyActive(tt.snap); got != tt.want {
				t.Errorf("trayProxyActive = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestTrayIconsPreserveRouteGap(t *testing.T) {
	for _, linux := range []bool{false, true} {
		for _, active := range []bool{false, true} {
			data, template := trayIcon(active, linux)
			if template != !linux {
				t.Errorf("template = %v for Linux=%v", template, linux)
			}
			img, err := png.Decode(bytes.NewReader(data))
			if err != nil {
				t.Fatal(err)
			}
			if img.Bounds().Dx() != 64 || img.Bounds().Dy() != 64 {
				t.Fatalf("unexpected tray icon size: %v", img.Bounds())
			}
			// 线路中点在关闭时留空，系统模板着色后也能区分两个状态。
			r, g, b, alpha := img.At(37, 30).RGBA()
			if (alpha > 0) != active {
				t.Errorf("route alpha = %d for active=%v, Linux=%v", alpha, active, linux)
			}
			if template && (r != 0 || g != 0 || b != 0) {
				t.Errorf("template route color = %d/%d/%d, want black", r, g, b)
			}
		}
	}
}

// fakeFlyoutWindow 在单元测试中模拟托盘快捷面板窗口。
type fakeFlyoutWindow struct {
	closeCount      atomic.Int32
	invalidateCount atomic.Int32
	onClosed        func()
}

// Close 记录窗口关闭次数。
func (f *fakeFlyoutWindow) Close() {
	f.closeCount.Add(1)
}

// Invalidate 记录窗口重绘次数。
func (f *fakeFlyoutWindow) Invalidate() {
	f.invalidateCount.Add(1)
}

// triggerBlurClose 模拟用户点击面板外部导致系统自动关闭 Flyout。
func (f *fakeFlyoutWindow) triggerBlurClose() {
	if f.onClosed != nil {
		f.onClosed()
	}
}

func TestTrayFlyoutController_ToggleAndReopenDebounce(t *testing.T) {
	now := time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC)
	var opened []*fakeFlyoutWindow
	closedCallbackCount := 0

	ctrl := &trayFlyoutController{
		now:            func() time.Time { return now },
		reopenDebounce: trayFlyoutReopenDebounce,
		open: func(onClosed func()) trayFlyoutWindow {
			w := &fakeFlyoutWindow{onClosed: onClosed}
			opened = append(opened, w)
			return w
		},
		onClosed: func() { closedCallbackCount++ },
	}

	// 1. 首次左键点击打开面板。
	ctrl.toggle()
	if len(opened) != 1 {
		t.Fatalf("opened = %d, want 1", len(opened))
	}

	// 2. 模拟点击托盘图标时面板先因失焦关闭，紧接着 50ms 内收到 OnClick。
	opened[0].triggerBlurClose()
	if closedCallbackCount != 1 {
		t.Fatalf("closedCallbackCount = %d, want 1", closedCallbackCount)
	}
	now = now.Add(50 * time.Millisecond)
	ctrl.toggle()
	if len(opened) != 1 {
		t.Fatalf("防抖窗口内不应重新弹出面板，opened = %d", len(opened))
	}

	// 3. 超过防抖窗口后再次点击应正常重新弹出。
	now = now.Add(trayFlyoutReopenDebounce)
	ctrl.toggle()
	if len(opened) != 2 {
		t.Fatalf("防抖窗口过期后应重新弹出，opened = %d", len(opened))
	}

	// 4. 面板已打开时再次点击应主动关闭。
	ctrl.toggle()
	if got := opened[1].closeCount.Load(); got != 1 {
		t.Fatalf("再次点击应关闭面板，closeCount = %d", got)
	}
}

func TestTrayFlyoutController_LateCloseDoesNotResetNewPanel(t *testing.T) {
	var opened []*fakeFlyoutWindow
	resets := 0
	ctrl := &trayFlyoutController{
		now: time.Now,
		open: func(onClosed func()) trayFlyoutWindow {
			w := &fakeFlyoutWindow{onClosed: onClosed}
			opened = append(opened, w)
			return w
		},
		onClosed: func() { resets++ },
	}
	ctrl.toggle()
	ctrl.close()
	ctrl.toggle()
	opened[0].triggerBlurClose()
	ctrl.refresh()
	if got := opened[1].invalidateCount.Load(); got != 1 || resets != 1 {
		t.Fatalf("旧弹层的关闭回调影响了新弹层，刷新 %d 次，重置 %d 次", got, resets)
	}
}

func TestTrayFlyoutController_RefreshDispatchesOnMainAndHandlesRace(t *testing.T) {
	var mainCalls atomic.Int32
	var current *fakeFlyoutWindow

	ctrl := &trayFlyoutController{
		now: time.Now,
		open: func(onClosed func()) trayFlyoutWindow {
			current = &fakeFlyoutWindow{onClosed: onClosed}
			return current
		},
		runOnMain: func(fn func()) {
			mainCalls.Add(1)
			fn()
		},
	}

	// 面板未打开时 refresh 不应派发到主线程。
	ctrl.refresh()
	if mainCalls.Load() != 0 {
		t.Fatalf("面板未打开时不应派发主线程重绘，mainCalls = %d", mainCalls.Load())
	}

	// 打开后 refresh 应经由 runOnMain 触发 Invalidate。
	ctrl.toggle()
	ctrl.refresh()
	if mainCalls.Load() != 1 || current.invalidateCount.Load() != 1 {
		t.Fatalf("mainCalls=%d invalidate=%d, want 1/1", mainCalls.Load(), current.invalidateCount.Load())
	}

	// 并发 refresh 与 close 不得触发数据竞争或空指针异常。
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		for range 50 {
			ctrl.refresh()
		}
	}()
	go func() {
		defer wg.Done()
		for range 50 {
			ctrl.close()
		}
	}()
	wg.Wait()
}

func TestHandleTrayLeftClick_DispatchesBySetting(t *testing.T) {
	tests := []struct {
		name       string
		setting    string
		wantToggle int
		wantClose  int
		wantMenu   int
	}{
		{name: "popover", setting: verge.TrayPopover, wantToggle: 1},
		{name: "showWindow", setting: verge.TrayShowWindow, wantClose: 1},
		{name: "menu", setting: verge.TrayMenu, wantClose: 1, wantMenu: 1},
		{name: "none", setting: verge.TrayNone},
		{name: "unknown_fallback", setting: "unexpected", wantToggle: 1},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			snap := app.DefaultSnapshot()
			snap.Settings.Config.TrayClick = tc.setting
			a := app.NewWithState(snap)
			shell := appui.New(a)

			var toggles, closes, menus int
			panel := trayPanel{
				toggle: func() { toggles++ },
				close:  func() { closes++ },
				menu:   func() { menus++ },
			}
			handleTrayLeftClick(a, shell, panel)

			if toggles != tc.wantToggle || closes != tc.wantClose || menus != tc.wantMenu {
				t.Fatalf("setting=%q: got toggle=%d close=%d menu=%d, want %d/%d/%d",
					tc.setting, toggles, closes, menus, tc.wantToggle, tc.wantClose, tc.wantMenu)
			}
		})
	}
}

func TestHandleTrayLinuxClick_DegradesSafely(t *testing.T) {
	for _, setting := range []string{verge.TrayNone, verge.TrayMenu, verge.TrayPopover, verge.TrayShowWindow} {
		snap := app.DefaultSnapshot()
		snap.Settings.Config.TrayClick = setting
		a := app.NewWithState(snap)
		shell := appui.New(a)
		// 主窗口未挂载时调用 Show 也必须安全无 panic。
		handleTrayLinuxClick(a, shell)
	}
}

func TestMenuSignature_DetectsRelevantChanges(t *testing.T) {
	base := app.DefaultSnapshot()
	base.Run.Mode = "rule"
	base.Run.Phase = app.PhaseReady
	base.Proxies.Groups = []app.GroupView{
		{Name: "GLOBAL", Now: "HK 01", Nodes: []app.NodeView{{Name: "HK 01"}, {Name: "JP 01"}}},
	}
	sigBase := menuSignature(base)

	// 流量变化不影响菜单签名。
	trafficChanged := base
	trafficChanged.Traffic.DownValue = "9.9"
	if got := menuSignature(trafficChanged); got != sigBase {
		t.Fatalf("流量变化不应改变菜单签名：got %q want %q", got, sigBase)
	}

	// 模式、系统代理或当前节点变化应改变签名。
	modeChanged := base
	modeChanged.Run.Mode = "global"
	if menuSignature(modeChanged) == sigBase {
		t.Fatal("模式变化应改变菜单签名")
	}

	proxyChanged := base
	proxyChanged.Sysproxy.Enabled = true
	if menuSignature(proxyChanged) == sigBase {
		t.Fatal("系统代理变化应改变菜单签名")
	}

	nodeChanged := base
	nodeChanged.Proxies.Groups = []app.GroupView{
		{Name: "GLOBAL", Now: "JP 01", Nodes: []app.NodeView{{Name: "HK 01"}, {Name: "JP 01"}}},
	}
	if menuSignature(nodeChanged) == sigBase {
		t.Fatal("选中节点变化应改变菜单签名")
	}
}
