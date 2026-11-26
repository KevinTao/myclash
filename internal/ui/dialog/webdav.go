package dialog

import (
	"context"

	mygoui "github.com/egoist/mygo/ui"

	"github.com/myclash/myclash/internal/app"
	"github.com/myclash/myclash/internal/config/verge"
	"github.com/myclash/myclash/internal/ui/theme"
	"github.com/myclash/myclash/internal/ui/widget"
	"github.com/myclash/myclash/locales"
)

// WebDAV 保存 WebDAV 配置与连接测试弹窗的编辑态（ST-33）。
type WebDAV struct {
	// Open 控制弹窗是否可见。
	Open bool
	// URL 是 WebDAV 服务器目录地址草稿。
	URL string
	// Username 是认证用户名草稿。
	Username string
	// Password 是新输入的明文密码草稿（留空沿用本地密文）。
	Password string
	// Status 保存连接测试成功提示。
	Status string
	// Err 保存校验、测试或保存失败时的错误文案。
	Err string
}

// WebDAVActions 是 WebDAV 弹窗的连接测试与保存回调。
type WebDAVActions struct {
	// Test 测试当前表单填写的 WebDAV 连通性。
	Test func(ctx context.Context, in app.WebDAVSettingsInput) error
	// Save 加密保存 WebDAV 配置。
	Save func(in app.WebDAVSettingsInput) error
}

// OpenFrom 从 verge.Config 填充 WebDAV 弹窗并打开（密码框始终留空保护隐私）。
func (d *WebDAV) OpenFrom(cfg verge.Config) {
	d.Open = true
	d.URL = cfg.WebDAVURL
	d.Username = cfg.WebDAVUsername
	d.Password = ""
	d.Status = ""
	d.Err = ""
}

// WebDAVDialog 绘制 WebDAV 配置弹窗。
func WebDAVDialog(c *mygoui.Context, d *WebDAV, act WebDAVActions) {
	renderSettingsModal(c, &d.Open, 500, locales.WebdavTitle(), d.Err,
		func(p theme.Palette) {
			mygoui.TextInput(c, &d.URL).FillWidth().Label(locales.WebdavURL())
			mygoui.TextInput(c, &d.Username).FillWidth().Label(locales.WebdavUser())
			mygoui.TextInput(c, &d.Password).FillWidth().Label(locales.WebdavPass())
			if d.Status != "" {
				mygoui.Text(c, d.Status).FontSize(theme.TextSmall).TextColor(p.GreenText)
			}
		},
		func(p theme.Palette) {
			webdavFooter(c, p, d, act)
		},
	)
}

// webdavFooter 绘制测试连接、取消与保存按钮。
func webdavFooter(c *mygoui.Context, p theme.Palette, d *WebDAV, act WebDAVActions) {
	mygoui.Row(c).Gap(theme.SpaceS).Children(func() {
		if widget.SmallButton(c, p, nil, locales.WebdavTest(), false).Clicked() {
			d.Err = ""
			d.Status = ""
			if act.Test != nil {
				if err := act.Test(context.Background(), d.input()); err != nil {
					d.Err = err.Error()
				} else {
					d.Status = locales.WebdavTestOK()
				}
			}
		}
		mygoui.Spacer(c)
		if widget.SmallButton(c, p, nil, locales.ActionCancel(), false).Clicked() {
			d.Open = false
		}
		if widget.SmallButton(c, p, nil, locales.WebdavSave(), true).Clicked() {
			d.Err = ""
			if act.Save != nil {
				if err := act.Save(d.input()); err != nil {
					d.Err = err.Error()
					return
				}
			}
			d.Open = false
		}
	})
}

// input 构造提交给应用层的 WebDAVSettingsInput。
func (d *WebDAV) input() app.WebDAVSettingsInput {
	return app.WebDAVSettingsInput{
		URL:      d.URL,
		Username: d.Username,
		Password: d.Password,
	}
}
