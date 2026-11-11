// Command myclash 是 MyClash 桌面应用的入口。
//
// 这里只做组装：创建应用状态、界面外壳、托盘与主窗口，然后把控制权交给
// mygo。所有业务逻辑都在 internal/ 下。
package main

import (
	"crypto/rand"
	_ "embed"
	"encoding/hex"
	"log"

	"github.com/egoist/mygo"
	mygoui "github.com/egoist/mygo/ui"

	"github.com/myclash/myclash/internal/app"
	"github.com/myclash/myclash/internal/core/tray"
	"github.com/myclash/myclash/internal/mihomo/client"
	"github.com/myclash/myclash/internal/mihomo/embed"
	"github.com/myclash/myclash/internal/net/sysproxy"
	appui "github.com/myclash/myclash/internal/ui"

	// 注册译文目录，使应用拥有 en 与 zh-Hans 两种语言。
	_ "github.com/myclash/myclash/locales"
)

//go:embed resources/icon.png
var appIcon []byte

// randomSecret 生成内核 REST 接口的访问令牌。
func randomSecret() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(b[:]), nil
}

// main 组装应用状态、界面外壳、托盘与主窗口，然后把控制权交给 mygo。
func main() {
	// 单实例：第二个实例把参数交给第一个后退出，避免出现两个内核。
	if !mygo.App.RequestSingleInstanceLock() {
		return
	}

	a := app.New()
	shell := appui.New(a)

	mygo.App.OnSecondInstance(func([]string, string) {
		shell.Show()
	})

	// 数据目录在窗口创建前就绪，导入与读写都依赖它。
	if dir, err := mygo.App.Path(mygo.PathUserData); err != nil {
		log.Printf("无法获取数据目录，导入功能不可用：%v", err)
	} else {
		a.SetDataDir(dir)
		log.Printf("数据目录：%s", dir)
	}

	// 系统代理：注入真实实现，并在窗口出现后读一次系统当前状态。
	a.SetSysproxy(sysproxy.Default(), app.DefaultProxyHost, app.DefaultProxyPort)

	// 内嵌内核：REST 接口只挂在数据目录下的 unix socket 上，不监听 TCP。
	dir := a.DataDir()
	if dir != "" {
		socket := embed.SocketPath(dir)
		secret, secretErr := randomSecret()
		if secretErr != nil {
			log.Printf("生成内核访问令牌失败：%v", secretErr)
		}
		engine := embed.New(embed.Options{SocketPath: socket, Secret: secret, HomeDir: dir})
		a.SetKernel(engine, client.NewUnix(socket, secret), app.DefaultMixedPort)
	}

	var quitting bool

	mygo.App.WhenReady(func() {
		win := mygo.NewWindow(mygo.WindowOptions{
			Title:           "MyClash",
			Width:           1180,
			Height:          760,
			MinWidth:        900,
			MinHeight:       600,
			StateKey:        "main",
			BackgroundColor: "light-dark(#f6f7f9, #0f1115)",
			Content:         mygoui.View(shell.View),
		})
		shell.Attach(win)
		a.Attach(win)

		// 关闭窗口只是隐藏：代理继续工作，托盘可以再打开。
		win.OnClose(func(e *mygo.CloseEvent) {
			if quitting {
				return
			}
			e.PreventDefault()
			win.Hide()
		})

		startTray(a, shell)

		a.RefreshSysproxy()
		a.Restore()
	})

	mygo.App.OnBeforeQuit(func(*mygo.QuitEvent) {
		quitting = true
		if err := a.Shutdown(); err != nil {
			log.Printf("退出清理失败：%v", err)
		}
	})

	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}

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

	icon := appIcon
	tr, err := mygo.NewTray(mygo.TrayOptions{
		ID:      "main",
		Icon:    icon,
		ToolTip: "MyClash",
		Menu:    tray.Build(toTrayState(a.Snapshot()), actions),
	})
	if err != nil {
		log.Printf("托盘创建失败，应用继续运行：%v", err)
		return
	}
	tr.OnClick(shell.Show)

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
	sig := string(s.Run.Mode) + "|" + string(s.Run.Phase)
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
