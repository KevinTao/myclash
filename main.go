// Command myclash 是 MyClash 桌面应用的入口。
//
// 这里只做组装：创建应用状态、界面外壳与主窗口，然后把控制权交给 mygo。
package main

import (
	"crypto/rand"
	"encoding/hex"
	"log"
	"path/filepath"

	"github.com/egoist/mygo"
	mygoui "github.com/egoist/mygo/ui"

	"github.com/myclash/myclash/internal/app"
	"github.com/myclash/myclash/internal/mihomo/client"
	"github.com/myclash/myclash/internal/mihomo/embed"
	"github.com/myclash/myclash/internal/net/sysproxy"
	appui "github.com/myclash/myclash/internal/ui"

	// 注册译文目录，使应用拥有 en 与 zh-Hans 两种语言。
	_ "github.com/myclash/myclash/locales"
)

// randomSecret 生成内核 REST 接口的访问令牌。
func randomSecret() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(b[:]), nil
}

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

	// 内嵌内核：REST 接口只挂在数据目录下的 unix socket 上，不监听 TCP。
	if dir := a.DataDir(); dir != "" {
		socket := filepath.Join(dir, "kernel.sock")
		secret, secretErr := randomSecret()
		if secretErr != nil {
			log.Printf("生成内核访问令牌失败：%v", secretErr)
		}
		engine := embed.New(embed.Options{SocketPath: socket, Secret: secret, HomeDir: dir})
		a.SetKernel(engine, client.NewUnix(socket, secret), app.DefaultMixedPort)
	}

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
		a.Restore() // 恢复上次的配置并启动内核
	})

	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
