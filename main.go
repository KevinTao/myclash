// Command myclash 是 MyClash 桌面应用的入口。
//
// 这里只做组装：创建应用状态、界面外壳与主窗口，然后把控制权交给 mygo。
package main

import (
	"log"
	"path/filepath"

	"github.com/egoist/mygo"
	mygoui "github.com/egoist/mygo/ui"

	"github.com/myclash/myclash/internal/app"
	"github.com/myclash/myclash/internal/net/sysproxy"
	appui "github.com/myclash/myclash/internal/ui"

	// 注册译文目录，使应用拥有 en 与 zh-Hans 两种语言。
	_ "github.com/myclash/myclash/locales"
)

// main 组装应用状态、界面外壳与主窗口，然后把控制权交给 mygo。
func main() {
	a := app.New()
	shell := appui.New(a)

	// 数据目录在窗口创建前就绪，导入与读写都依赖它。
	if dir, err := mygo.App.Path(mygo.PathUserData); err != nil {
		log.Printf("无法获取数据目录，导入功能不可用：%v", err)
	} else {
		a.SetDataDir(dir)
		log.Printf("数据目录：%s", filepath.Clean(dir))
	}

	// 系统代理：注入真实实现，并在窗口出现后读一次系统当前状态。
	a.SetSysproxy(sysproxy.Default(), app.DefaultProxyHost, app.DefaultProxyPort)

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
		a.Attach(win)
		a.RefreshSysproxy()
	})

	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
