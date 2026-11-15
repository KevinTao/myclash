// Command myclash 是 MyClash 桌面应用的入口。
//
// 这里只做组装：创建应用状态、界面外壳、托盘与主窗口，然后把控制权交给
// mygo。所有业务逻辑都在 internal/ 下。
package main

import (
	"crypto/rand"
	_ "embed"
	"encoding/hex"
	"log/slog"
	"os"
	"path/filepath"
	"sync/atomic"

	"github.com/egoist/mygo"
	mygoui "github.com/egoist/mygo/ui"

	"github.com/myclash/myclash/internal/app"
	"github.com/myclash/myclash/internal/core/logger"
	"github.com/myclash/myclash/internal/enhance"
	"github.com/myclash/myclash/internal/mihomo/client"
	"github.com/myclash/myclash/internal/mihomo/embed"
	"github.com/myclash/myclash/internal/net/sysproxy"
	appui "github.com/myclash/myclash/internal/ui"

	// 注册译文目录，使应用拥有 en 与 zh-Hans 两种语言。
	_ "github.com/myclash/myclash/locales"
)

//go:embed resources/mygo-proxy-logo.svg
var brandLogo []byte

// quitting 表示已进入退出流程，此时关闭窗口不再拦截。
var quitting atomic.Bool

// main 组装应用状态、界面外壳、托盘与主窗口，然后把控制权交给 mygo。
func main() {
	// 脚本沙箱：由配置管道拉起，不初始化 UI、托盘或内核。
	if len(os.Args) == 2 && os.Args[1] == "--script-sandbox" {
		if err := enhance.RunSandbox(os.Stdin, os.Stdout); err != nil {
			slog.Error("脚本沙箱失败", "err", err)
			os.Exit(1)
		}
		return
	}

	// 单实例：第二个实例把参数交给第一个后退出，避免出现两个内核。
	if !mygo.App.RequestSingleInstanceLock() {
		return
	}

	a := app.New()
	shell := appui.New(a)
	shell.SetLogo(mygoui.MustParseSVG(brandLogo))
	mygo.App.OnSecondInstance(func([]string, string) { shell.Show() })

	setupRuntime(a)
	wireQuit(a, shell)
	mygo.App.WhenReady(func() { setupWindow(a, shell) })

	if err := mygo.App.Run(); err != nil {
		slog.Error("应用运行失败", "err", err)
		os.Exit(1)
	}
}

// setupRuntime 准备数据目录、系统代理与内嵌内核。
func setupRuntime(a *app.App) {
	dir, err := mygo.App.Path(mygo.PathUserData)
	if err != nil {
		slog.Warn("无法获取数据目录，导入功能不可用", "err", err)
		return
	}
	a.SetDataDir(dir)
	logDir := filepath.Join(dir, "logs")
	if lg, logErr := logger.New(logger.Options{Dir: logDir}); logErr != nil {
		slog.Warn("初始化文件日志器失败", "dir", logDir, "err", logErr)
	} else {
		slog.SetDefault(slog.New(lg.Handler()))
		a.SetAppLogger(lg, logDir)
	}
	slog.Info("应用初始化完成", "dir", dir)

	a.SetSysproxy(sysproxy.Default(), app.DefaultProxyHost, app.DefaultProxyPort)

	socket := embed.SocketPath(dir)
	secret, secretErr := randomSecret()
	if secretErr != nil {
		slog.Warn("生成内核访问令牌失败", "err", secretErr)
	}
	engine := embed.New(embed.Options{SocketPath: socket, Secret: secret, HomeDir: dir})
	a.SetKernel(engine, client.NewUnix(socket, secret), app.DefaultMixedPort)
}

// setupWindow 创建主窗口、托盘，并恢复上次的配置。
func setupWindow(a *app.App, shell *appui.Shell) {
	win := mygo.NewWindow(mygo.WindowOptions{
		Title:         "MyClash",
		Width:         1180,
		Height:        760,
		MinWidth:      900,
		MinHeight:     600,
		StateKey:      "main",
		Transparent:   true,
		Vibrancy:      mygo.VibrancyGlass,
		TitleBarStyle: mygo.TitleBarHiddenInset,
		Content:       mygoui.View(shell.View),
	})
	shell.Attach(win)
	a.Attach(win)
	closeToTray(win, shell)

	startTray(a, shell)
	a.RefreshSysproxy()
	a.Restore()
	a.StartScheduler()
}

// closeToTray 让关闭窗口只隐藏，代理继续工作；编辑器有未保存修改时先询问。
func closeToTray(win *mygo.Window, shell *appui.Shell) {
	win.OnClose(func(e *mygo.CloseEvent) {
		if quitting.Load() {
			return
		}
		e.PreventDefault()
		if shell.CanCloseWindow(win.Hide) {
			win.Hide()
		}
	})
}

// wireQuit 在退出前处理未保存修改，然后停内核并还原系统代理。
func wireQuit(a *app.App, shell *appui.Shell) {
	mygo.App.OnBeforeQuit(func(e *mygo.QuitEvent) {
		if quitting.Load() {
			a.StopScheduler()
			if err := a.Shutdown(); err != nil {
				slog.Warn("退出清理失败", "err", err)
			}
			return
		}
		// 保存/放弃后由这里再次进入退出流程，避免提示期间关闭窗口。
		if !shell.CanQuit(func() {
			quitting.Store(true)
			mygo.App.Quit()
		}) {
			e.PreventDefault()
			return
		}
		quitting.Store(true)
		a.StopScheduler()
		if err := a.Shutdown(); err != nil {
			slog.Warn("退出清理失败", "err", err)
		}
	})
}

// randomSecret 生成内核 REST 接口的访问令牌。
func randomSecret() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(b[:]), nil
}
