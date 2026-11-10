// Command myclash 是 MyClash 桌面应用的入口。
//
// 这里只做组装：创建应用状态、界面外壳与主窗口，然后把控制权交给 mygo。
package main

import (
	"log"

	"github.com/egoist/mygo"
	mygoui "github.com/egoist/mygo/ui"

	"github.com/myclash/myclash/internal/app"
	appui "github.com/myclash/myclash/internal/ui"

	// 注册译文目录，使应用拥有 en 与 zh-Hans 两种语言。
	_ "github.com/myclash/myclash/locales"
)

func main() {
	a := app.New()
	shell := appui.New(a)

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
	})

	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
