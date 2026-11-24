package dialog

import (
	"strings"

	mygoui "github.com/egoist/mygo/ui"

	"github.com/myclash/myclash/internal/app"
	"github.com/myclash/myclash/internal/config/verge"
	"github.com/myclash/myclash/internal/ui/theme"
	"github.com/myclash/myclash/internal/ui/widget"
	"github.com/myclash/myclash/locales"
)

// Controller 是外部控制器与 CORS 对话框的编辑状态（ST-12、ST-13）。
type Controller struct {
	// Open 控制对话框显隐。
	Open bool
	// Enable 控制是否启用外部 TCP 控制器。
	Enable bool
	// Addr 是监听地址输入值。
	Addr string
	// Secret 是密钥输入值。
	Secret string
	// AllowOrigins 是每行一个来源的文本输入。
	AllowOrigins string
	// AllowPrivateNetwork 控制是否允许私有网络预检请求。
	AllowPrivateNetwork bool
	// Error 是校验或保存失败的行内提示。
	Error string
}

// ControllerActions 是外部控制器对话框的保存回调。
type ControllerActions struct {
	// Save 保存配置并返回错误。
	Save func(app.ControllerInput) error
}

// NewController 从 verge.Config 初始化外部控制器对话框草稿。
func NewController(cfg verge.Config) Controller {
	return Controller{
		Open:                true,
		Enable:              cfg.EnableExternalController,
		Addr:                cfg.ExternalController,
		Secret:              cfg.ExternalSecret,
		AllowOrigins:        strings.Join(cfg.ExternalCORS.AllowOrigins, "\n"),
		AllowPrivateNetwork: cfg.ExternalCORS.AllowPrivateNetwork,
	}
}

// ControllerDialog 绘制外部控制器与 CORS 设置对话框。
func ControllerDialog(c *mygoui.Context, d *Controller, act ControllerActions) {
	renderSettingsModal(c, &d.Open, 480, locales.ClashControllerTitle(), d.Error,
		func(p theme.Palette) {
			mygoui.Checkbox(c, &d.Enable, locales.ClashControllerEnable())
			controllerAddrAndSecret(c, p, d)
			controllerCORSSection(c, p, d)
		},
		func(p theme.Palette) {
			controllerFooter(c, p, d, act)
		},
	)
}

// controllerAddrAndSecret 绘制监听地址与密钥输入行。
func controllerAddrAndSecret(c *mygoui.Context, p theme.Palette, d *Controller) {
	mygoui.Column(c).Gap(4).Children(func() {
		mygoui.Text(c, locales.ClashControllerAddr()).
			FontSize(theme.TextMicro).TextColor(p.TextMuted).SingleLine()
		mygoui.TextInput(c, &d.Addr).FillWidth().Label(locales.ClashControllerAddr())
	})
	mygoui.Column(c).Gap(4).Children(func() {
		mygoui.Row(c).AlignItems(mygoui.Center).Children(func() {
			mygoui.Text(c, locales.ClashControllerSecret()).
				FontSize(theme.TextMicro).TextColor(p.TextMuted).SingleLine()
			mygoui.Spacer(c)
			if widget.SmallButton(c, p, nil, locales.ClashControllerGenSecret(), false).Clicked() {
				if sec, err := app.GenerateSecret(); err == nil {
					d.Secret = sec
				}
			}
		})
		mygoui.TextInput(c, &d.Secret).FillWidth().Label(locales.ClashControllerSecret())
	})
}

// controllerCORSSection 绘制 CORS 允许来源与私有网络开关。
func controllerCORSSection(c *mygoui.Context, p theme.Palette, d *Controller) {
	mygoui.Column(c).Gap(4).Children(func() {
		mygoui.Text(c, locales.ClashControllerCORSOrigins()).
			FontSize(theme.TextMicro).TextColor(p.TextMuted).SingleLine()
		mygoui.TextArea(c, &d.AllowOrigins).Height(64).Label(locales.ClashControllerCORSOrigins())
		mygoui.Checkbox(c, &d.AllowPrivateNetwork, locales.ClashControllerCORSPrivate())
	})
}

// controllerFooter 绘制取消与保存按钮。
func controllerFooter(c *mygoui.Context, p theme.Palette, d *Controller, act ControllerActions) {
	mygoui.Row(c).Gap(theme.SpaceS).Justify(mygoui.End).Children(func() {
		if widget.SmallButton(c, p, nil, locales.ActionCancel(), false).Clicked() {
			d.Open = false
		}
		if widget.SmallButton(c, p, nil, locales.ClashControllerSave(), true).Clicked() {
			d.Error = ""
			if act.Save != nil {
				err := act.Save(app.ControllerInput{
					Enable:              d.Enable,
					Addr:                d.Addr,
					Secret:              d.Secret,
					AllowOrigins:        splitLines(d.AllowOrigins),
					AllowPrivateNetwork: d.AllowPrivateNetwork,
				})
				if err != nil {
					d.Error = err.Error()
					return
				}
			}
			d.Open = false
		}
	})
}
