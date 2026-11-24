package dialog

import (
	"errors"
	"strconv"
	"strings"

	mygoui "github.com/egoist/mygo/ui"

	"github.com/myclash/myclash/internal/app"
	"github.com/myclash/myclash/internal/config/verge"
	"github.com/myclash/myclash/internal/ui/theme"
	"github.com/myclash/myclash/internal/ui/widget"
	"github.com/myclash/myclash/locales"
)

// Ports 是端口配置对话框的编辑状态（ST-10）。
type Ports struct {
	// Open 控制对话框显隐。
	Open bool
	// Mixed 是混合端口文本值。
	Mixed string
	// Socks 是 SOCKS 端口文本值。
	Socks string
	// HTTP 是 HTTP 端口文本值。
	HTTP string
	// Redir 是 Redir 端口文本值。
	Redir string
	// TProxy 是 TProxy 端口文本值。
	TProxy string
	// Random 控制启动时是否随机挑选混合端口。
	Random bool
	// Error 是校验或端口冲突时的行内提示。
	Error string
}

// PortsActions 是端口配置对话框的保存回调。
type PortsActions struct {
	// Save 保存端口配置；冲突或非法时返回错误。
	Save func(app.PortsInput) error
}

// NewPorts 从 verge.Config 初始化端口配置对话框草稿。
func NewPorts(cfg verge.Config) Ports {
	return Ports{
		Open:   true,
		Mixed:  strconv.Itoa(cfg.MixedPort),
		Socks:  app.FormatPortNumber(cfg.SocksPort),
		HTTP:   app.FormatPortNumber(cfg.HTTPPort),
		Redir:  app.FormatPortNumber(cfg.RedirPort),
		TProxy: app.FormatPortNumber(cfg.TProxyPort),
		Random: cfg.EnableRandomPort,
	}
}

// PortsDialog 绘制端口配置对话框。
func PortsDialog(c *mygoui.Context, d *Ports, act PortsActions) {
	if !d.Open {
		return
	}
	p := theme.PaletteFor(c)
	mygoui.Modal(c, &d.Open, func() {
		mygoui.Column(c).Width(460).Gap(theme.SpaceM).Children(func() {
			mygoui.Text(c, locales.ClashPortsTitle()).
				FontSize(theme.TextTitle).FontWeight(600).TextColor(p.Text)
			portInputRow(c, p, locales.ClashMixedPort(), &d.Mixed)
			portInputRow(c, p, locales.ClashSocksPort(), &d.Socks)
			portInputRow(c, p, locales.ClashHTTPPort(), &d.HTTP)
			portInputRow(c, p, locales.ClashRedirPort(), &d.Redir)
			portInputRow(c, p, locales.ClashTProxyPort(), &d.TProxy)
			mygoui.Checkbox(c, &d.Random, locales.ClashRandomPort())
			if d.Error != "" {
				mygoui.Text(c, d.Error).FontSize(theme.TextSmall).TextColor(p.RedText).Lines(0, 3)
			}
			portsFooter(c, p, d, act)
		})
	})
}

// portInputRow 绘制单个端口输入项。
func portInputRow(c *mygoui.Context, p theme.Palette, label string, value *string) {
	mygoui.Column(c).Gap(4).Children(func() {
		mygoui.Text(c, label).FontSize(theme.TextMicro).TextColor(p.TextMuted).SingleLine()
		mygoui.TextInput(c, value).FillWidth().Label(label)
	})
}

// portsFooter 绘制端口对话框底部动作按钮。
func portsFooter(c *mygoui.Context, p theme.Palette, d *Ports, act PortsActions) {
	mygoui.Row(c).Gap(theme.SpaceS).Justify(mygoui.End).Children(func() {
		if widget.SmallButton(c, p, nil, locales.ActionCancel(), false).Clicked() {
			d.Open = false
		}
		if widget.SmallButton(c, p, nil, locales.ClashPortsSave(), true).Clicked() {
			submitPorts(d, act)
		}
	})
}

// submitPorts 解析文本端口并调用保存回调。
func submitPorts(d *Ports, act PortsActions) {
	d.Error = ""
	in, err := parsePortsDraft(*d)
	if err != nil {
		d.Error = err.Error()
		return
	}
	if act.Save != nil {
		if saveErr := act.Save(in); saveErr != nil {
			d.Error = saveErr.Error()
			return
		}
	}
	d.Open = false
}

// parsePortsDraft 将表单字符串解析为 PortsInput。
func parsePortsDraft(d Ports) (app.PortsInput, error) {
	mixed, err := parsePortString(d.Mixed, false)
	if err != nil {
		return app.PortsInput{}, errors.New("混合端口必须为 1024–65535 的数字")
	}
	socks, err := parsePortString(d.Socks, true)
	if err != nil {
		return app.PortsInput{}, errors.New("SOCKS 端口格式非法")
	}
	httpP, err := parsePortString(d.HTTP, true)
	if err != nil {
		return app.PortsInput{}, errors.New("HTTP 端口格式非法")
	}
	redir, err := parsePortString(d.Redir, true)
	if err != nil {
		return app.PortsInput{}, errors.New("redir 端口格式非法")
	}
	tproxy, err := parsePortString(d.TProxy, true)
	if err != nil {
		return app.PortsInput{}, errors.New("tproxy 端口格式非法")
	}
	return app.PortsInput{
		MixedPort: mixed, SocksPort: socks, HTTPPort: httpP,
		RedirPort: redir, TProxyPort: tproxy, RandomPort: d.Random,
	}, nil
}

// renderSettingsModal 绘制通用设置表单模态框壳层（标题 + 内容 + 行内错误 + 底部按钮）。
func renderSettingsModal(
	c *mygoui.Context, open *bool, width float32,
	title, errText string, body, footer func(theme.Palette),
) {
	if !*open {
		return
	}
	p := theme.PaletteFor(c)
	mygoui.Modal(c, open, func() {
		mygoui.Column(c).Width(width).Gap(theme.SpaceM).Children(func() {
			mygoui.Text(c, title).
				FontSize(theme.TextTitle).FontWeight(600).TextColor(p.Text)
			if body != nil {
				body(p)
			}
			if errText != "" {
				mygoui.Text(c, errText).
					FontSize(theme.TextSmall).TextColor(p.RedText).Lines(0, 3)
			}
			if footer != nil {
				footer(p)
			}
		})
	})
}

// parsePortString 解析单个端口字符串；allowZero 为真时允许空串或 0。
func parsePortString(raw string, allowZero bool) (int, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		if allowZero {
			return 0, nil
		}
		return 0, strconv.ErrSyntax
	}
	n, err := strconv.Atoi(s)
	if err != nil {
		return 0, err
	}
	if allowZero && n == 0 {
		return 0, nil
	}
	if !verge.ValidPort(n) {
		return 0, strconv.ErrRange
	}
	return n, nil
}
