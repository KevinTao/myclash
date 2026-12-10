// Command myclash 是 MyClash 桌面应用的入口。
//
// 这里只做组装：创建应用状态、界面外壳、托盘与主窗口，然后把控制权交给
// mygo。所有业务逻辑都在 internal/ 下。
package main

import (
	"context"
	"crypto/rand"
	_ "embed"
	"encoding/hex"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo"
	mygoui "github.com/egoist/mygo/ui"

	"github.com/myclash/myclash/internal/app"
	"github.com/myclash/myclash/internal/core/logger"
	"github.com/myclash/myclash/internal/enhance"
	"github.com/myclash/myclash/internal/mihomo/chainprobe"
	"github.com/myclash/myclash/internal/mihomo/client"
	"github.com/myclash/myclash/internal/mihomo/corehost"
	"github.com/myclash/myclash/internal/mihomo/embed"
	"github.com/myclash/myclash/internal/mihomo/sidecar"
	"github.com/myclash/myclash/internal/net/sysproxy"
	privilegeclient "github.com/myclash/myclash/internal/privilege/client"
	"github.com/myclash/myclash/internal/privilege/install"
	appui "github.com/myclash/myclash/internal/ui"
	"github.com/myclash/myclash/internal/updater"

	// 注册译文目录，使应用拥有 en 与 zh-Hans 两种语言。
	_ "github.com/myclash/myclash/locales"
)

//go:embed resources/mygo-proxy-logo.svg
var brandLogo []byte

// quitting 表示已进入退出流程，此时关闭窗口不再拦截。
var quitting atomic.Bool

// main 组装应用状态、界面外壳、托盘与主窗口，然后把控制权交给 mygo。
func main() {
	if len(os.Args) == 2 && os.Args[1] == chainprobe.Command {
		if err := chainprobe.Serve(context.Background(), os.Stdin, os.Stdout); err != nil {
			os.Exit(1)
		}
		return
	}

	// 脚本沙箱：由配置管道拉起，不初始化 UI、托盘或内核。
	if len(os.Args) == 2 && os.Args[1] == "--script-sandbox" {
		if err := enhance.RunSandbox(os.Stdin, os.Stdout); err != nil {
			slog.Error("脚本沙箱失败", "err", err)
			os.Exit(1)
		}
		return
	}

	// 服务模式内核：由提权服务拉起，必须早于单实例锁与任何 UI 初始化，
	// 否则内核进程会抢锁、创建窗口，或与正经应用实例互相唤醒。
	if corehost.IsCoreCommand(os.Args[1:]) {
		runCore()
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

	mygo.Theme.SetSource(mygo.ThemeDark)
	setupRuntime(a)
	// 轻量模式会销毁主窗口，托盘仍需运行以便重新打开窗口。
	mygo.App.OnWindowAllClosed(func() {})
	wireQuit(a, shell)
	mygo.App.WhenReady(func() { setupWindow(a, shell) })

	if err := mygo.App.Run(); err != nil {
		slog.Error("应用运行失败", "err", err)
		os.Exit(1)
	}
}

// runCore 以服务模式内核身份运行，直到 stdin 收到 shutdown 或 EOF。
//
// 它不创建窗口、托盘，也不申请单实例锁；失败只写日志并以非零码退出。
func runCore() {
	args := coreArgs(os.Args)
	opts, err := corehost.ParseArgs(args)
	if err != nil {
		slog.Error("内核参数非法", "err", err)
		os.Exit(2)
	}
	if err := corehost.Run(context.Background(), opts, os.Stdin, corehost.Deps{}); err != nil {
		slog.Error("服务模式内核退出", "err", err)
		os.Exit(1)
	}
}

// coreArgs 返回 --core 之后的参数。
func coreArgs(argv []string) []string {
	for i, arg := range argv {
		if arg == "--core" {
			return argv[i+1:]
		}
	}
	return nil
}

// setupRuntime 准备数据目录、系统代理与内嵌内核。
func setupRuntime(a *app.App) {
	a.SetExpectedVersion(mygo.App.Version())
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
	a.SetAutostart(mygo.App)
	if err := a.RefreshSettings(); err != nil {
		slog.Warn("加载应用设置失败", "err", err)
	}
	a.RefreshAutoLaunch()
	if err := a.StartPACServer(); err != nil {
		slog.Warn("启动本地 PAC 服务失败", "err", err)
	}

	socket := embed.SocketPath(dir)
	secret, secretErr := randomSecret()
	if secretErr != nil {
		slog.Warn("生成内核访问令牌失败", "err", secretErr)
	}
	engine := embed.New(embed.Options{SocketPath: socket, Secret: secret, HomeDir: dir})
	a.SetKernel(engine, client.NewUnix(socket, secret), app.DefaultMixedPort)

	setupService(a, dir, socket, secret)
}

// setupService 装配提权服务客户端、服务模式引擎、安装器与周期状态探测。
func setupService(a *app.App, dir, socket, secret string) {
	exe, err := mygo.App.Path(mygo.PathExe)
	if err != nil {
		slog.Warn("无法获取应用路径，服务功能不可用", "err", err)
		return
	}
	version := mygo.App.Version()
	a.SetExpectedVersion(version)

	inst := install.NewInstaller(install.Options{
		AppPath:      exe,
		DataDir:      dir,
		HelperSource: helperSourcePath(),
		Version:      version,
	})
	privClient := privilegeclient.NewWithOptions(privilegeclient.Options{
		ExpectVersion: version,
	})
	a.SetInstaller(inst)
	a.SetServiceProber(inst)
	a.SetServiceClient(privClient)

	serviceEngine := sidecar.New(sidecar.Options{
		AppPath:         exe,
		ConfigPath:      app.RuntimeConfigPath(dir),
		SocketPath:      socket,
		LogPath:         filepath.Join(dir, "logs", "core.log"),
		Secret:          secret,
		ExpectedVersion: version,
		Service:         privClient,
	})
	a.SetServiceKernel(serviceEngine, client.NewUnix(socket, secret))
	a.StartServiceWatcher(context.Background())
}

// helperSourcePath 返回随应用分发的 helper 二进制路径。
func helperSourcePath() string {
	res, err := mygo.App.Path(mygo.PathResources)
	if err != nil {
		return ""
	}
	name := "myclash-helper"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	return filepath.Join(res, "bin", name)
}

// createMainWindow 按统一窗口参数创建主窗口并挂载焦/失焦与关闭拦截回调。
func createMainWindow(a *app.App, shell *appui.Shell, hidden bool) *mygo.Window {
	win := mygo.NewWindow(mygo.WindowOptions{
		Title:           "MyClash",
		Width:           1180,
		Height:          760,
		MinWidth:        900,
		MinHeight:       600,
		StateKey:        "main",
		Hidden:          hidden,
		BackgroundColor: "#050813",
		TitleBarStyle:   mygo.TitleBarHiddenInset,
		Content:         mygoui.View(shell.View),
	})
	shell.Attach(win)
	a.Attach(win)
	win.OnFocus(func() { a.SetWindowFocused(true) })
	win.OnBlur(func() { a.SetWindowFocused(false) })
	closeToTray(a, win, shell)
	return win
}

// wireLightweightWindow 注册轻量模式的窗口销毁与重建回调（ST-38）。
func wireLightweightWindow(a *app.App, shell *appui.Shell, current **mygo.Window) {
	a.SetLightweightHooks(app.LightweightHooks{
		DestroyWindow: func() {
			mygo.RunOnMain(func() {
				if *current == nil {
					return
				}
				w := *current
				*current = nil
				shell.Attach(nil)
				a.Attach(nil)
				w.Destroy()
			})
		},
		CreateWindow: func() {
			mygo.RunOnMain(func() {
				if *current != nil {
					(*current).Show()
					(*current).Focus()
					return
				}
				*current = createMainWindow(a, shell, false)
				(*current).Show()
				(*current).Focus()
			})
		},
	})
}

// setupWindow 创建主窗口、托盘，并恢复上次的配置。
func setupWindow(a *app.App, shell *appui.Shell) {
	currentWin := createMainWindow(a, shell, a.ShouldStartSilently())
	a.SetRelaunch(func() { mygo.App.Relaunch() })
	wireLightweightWindow(a, shell, &currentWin)

	shell.Navigate(a.ResolveStartPage())
	a.SetHotkeys(mygo.GlobalShortcut, shell.ToggleVisible)
	if err := a.ApplyHotkeys(); err != nil {
		slog.Warn("注册全局热键失败", "err", err)
	}
	a.RunStartupScript()

	startTray(a, shell)
	a.RefreshSysproxy()
	// 先按偏好确定运行模式，再恢复配置启动内核；服务不可用时退回进程内。
	a.RestoreRuntimeMode(context.Background())
	// 启动自愈：上次 TUN 偏好为开但服务不可用时关闭并通知一次（FR-021）。
	a.RecoverTunPreference(context.Background())
	// 上次强杀/崩溃的残留检测；TUN 标记与服务记录的内核 PID 分别由应用与
	// helper 清理。
	a.CleanupResidue(context.Background())
	a.Restore()
	// 守卫与网络监视在窗口就绪后启动；退出时由 Shutdown 停止。
	a.StartProxyGuard(context.Background())
	a.StartNetworkWatch(context.Background())
	// 迁移/修复向导：非阻塞，条件变化（指纹变化）后才会再次出现。
	a.CheckMigration()
	a.StartScheduler()
	a.SetUpdater(updater.NewMygoBackend())
	_ = a.RefreshLocalBackups()
	a.StartBackupScheduler()
	a.CheckUpdateOnStartup()
	// 启动后立即发起本机直连定位，避免切入系统代理或 TUN 时起点坐标尚未就绪；
	// 随后待内核就绪（最多 5 秒）执行完整网络连通性检测。
	a.EnsureLocalGeo()
	go func() {
		deadline := time.Now().Add(5 * time.Second)
		for time.Now().Before(deadline) {
			if a.Snapshot().Run.Phase == app.PhaseReady {
				break
			}
			time.Sleep(150 * time.Millisecond)
		}
		a.StartNetDiag()
	}()
}

// closeToTray 让关闭窗口只隐藏并按配置调度轻量模式；编辑器有未保存修改时先询问。
func closeToTray(a *app.App, win *mygo.Window, shell *appui.Shell) {
	hide := func() {
		win.Hide()
		a.ScheduleAutoLightweight()
	}
	win.OnClose(func(e *mygo.CloseEvent) {
		if quitting.Load() {
			return
		}
		e.PreventDefault()
		if shell.CanCloseWindow(hide) {
			hide()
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
