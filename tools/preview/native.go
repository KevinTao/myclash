package main

import (
	"log"
	"os"
	"path/filepath"
	"runtime"
	"time"

	"github.com/egoist/mygo"
	mygoui "github.com/egoist/mygo/ui"

	"github.com/myclash/myclash/internal/app"
	appui "github.com/myclash/myclash/internal/ui"
)

// nativePreviewTask 描述原生 GPU 窗口下的一次截图任务。
type nativePreviewTask struct {
	page         string
	name         string
	disconnected bool
}

// renderNative 用真实原生 GPU 窗口逐页截图，使 2K 太阳系贴图与 3D 地球着色器生效。
func renderNative(opts previewOptions) {
	runtime.LockOSThread()
	mygo.App.OnWindowAllClosed(func() {})

	tasks := nativePreviewTasks(opts)
	mygo.App.WhenReady(func() {
		go func() {
			defer mygo.RunOnMain(mygo.App.Quit)
			for _, task := range tasks {
				captureNativeTask(opts, task)
			}
		}()
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatalf("原生预览运行失败: %v", err)
	}
}

// nativePreviewTasks 返回需要截取的页面清单；page=="all" 时一次覆盖全部九张预览图。
func nativePreviewTasks(opts previewOptions) []nativePreviewTask {
	if opts.page != "all" {
		return []nativePreviewTask{{
			page:         opts.page,
			name:         outputName(opts.page, opts.name),
			disconnected: opts.disconnected,
		}}
	}
	return []nativePreviewTask{
		{page: "home", name: "home-dark"},
		{page: "home", name: "home-standby-dark", disconnected: true},
		{page: "proxies", name: "proxies-dark"},
		{page: "profiles", name: "profiles-dark"},
		{page: "connections", name: "connections-dark"},
		{page: "rules", name: "rules-dark"},
		{page: "logs", name: "logs-dark"},
		{page: "unlock", name: "unlock-dark"},
		{page: "settings", name: "settings-dark"},
	}
}

// captureNativeTask 为单个页面创建原生窗口，等待 2K 贴图加载定格后写出 PNG。
func captureNativeTask(opts previewOptions, task nativePreviewTask) {
	snap := sampleSnapshot()
	if task.page == "settings" {
		snap = sampleSettingsSnapshot()
	}
	snap.Settings.Config.ReduceMotion = true
	if task.disconnected {
		snap.Sysproxy.Enabled = false
		snap.System.Tun.Enabled = false
		snap.System.Tun.Active = false
	}

	var win *mygo.Window
	done := make(chan struct{})
	mygo.RunOnMain(func() {
		a := app.NewWithState(snap)
		shell := appui.New(a)
		shell.Navigate(pagePath(task.page))
		win = mygo.NewWindow(mygo.WindowOptions{
			Title:           "MyClash",
			Width:           opts.width,
			Height:          opts.height,
			MinWidth:        900,
			MinHeight:       600,
			BackgroundColor: "#050813",
			TitleBarStyle:   mygo.TitleBarHiddenInset,
			Content:         mygoui.View(shell.View),
		})
		shell.Attach(win)
		a.Attach(win)
		win.Focus()
		close(done)
	})
	<-done

	// 等待异步 2K 天体贴图解码、GPU 上传并定格。
	time.Sleep(700 * time.Millisecond)

	data, err := win.CapturePage()
	if err != nil {
		log.Fatalf("截取 %s 失败: %v", task.name, err)
	}
	outPath := filepath.Join(opts.out, task.name+".png")
	if err := os.WriteFile(outPath, data, 0o644); err != nil {
		log.Fatalf("写出 %s 失败: %v", outPath, err)
	}
	log.Printf("已原生渲染 %s (%d KB)", outPath, len(data)/1024)

	closed := make(chan struct{})
	mygo.RunOnMain(func() {
		win.Close()
		close(closed)
	})
	<-closed
	time.Sleep(100 * time.Millisecond)
}
