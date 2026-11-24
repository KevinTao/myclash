package dialog

import (
	"errors"
	"strings"

	mygoui "github.com/egoist/mygo/ui"

	"github.com/myclash/myclash/internal/config/verge"
	"github.com/myclash/myclash/internal/ui/theme"
	"github.com/myclash/myclash/internal/ui/widget"
	"github.com/myclash/myclash/locales"
)

// Tunnels 是内核隧道规则对话框的状态（ST-17）。
type Tunnels struct {
	// Open 控制对话框显隐。
	Open bool
	// Text 是每行一条「network,address,target,proxy」的编辑文本。
	Text string
	// Error 是解析或保存失败的行内提示。
	Error string
}

// TunnelsActions 是隧道配置对话框的保存回调。
type TunnelsActions struct {
	// Save 保存隧道规则列表。
	Save func([]verge.TunnelRule) error
}

// NewTunnels 将现有隧道规则序列化为多行草稿。
func NewTunnels(rules []verge.TunnelRule) Tunnels {
	lines := make([]string, 0, len(rules))
	for _, r := range rules {
		lines = append(lines, strings.Join([]string{r.Network, r.Address, r.Target, r.Proxy}, ","))
	}
	return Tunnels{
		Open: true,
		Text: strings.Join(lines, "\n"),
	}
}

// TunnelsDialog 绘制内核隧道规则编辑对话框。
func TunnelsDialog(c *mygoui.Context, d *Tunnels, act TunnelsActions) {
	if !d.Open {
		return
	}
	p := theme.PaletteFor(c)
	mygoui.Modal(c, &d.Open, func() {
		mygoui.Column(c).Width(520).Gap(theme.SpaceM).Children(func() {
			mygoui.Text(c, locales.ClashTunnelsTitle()).
				FontSize(theme.TextTitle).FontWeight(600).TextColor(p.Text)
			mygoui.Text(c, locales.ClashTunnelsHint()).
				FontSize(theme.TextMicro).TextColor(p.TextMuted).Lines(0, 2)
			mygoui.TextArea(c, &d.Text).Height(130).Label(locales.ClashTunnelsTitle())
			if d.Error != "" {
				mygoui.Text(c, d.Error).FontSize(theme.TextSmall).TextColor(p.RedText).Lines(0, 3)
			}
			mygoui.Row(c).Gap(theme.SpaceS).Justify(mygoui.End).Children(func() {
				if widget.SmallButton(c, p, nil, locales.ActionCancel(), false).Clicked() {
					d.Open = false
				}
				if widget.SmallButton(c, p, nil, locales.ClashTunnelsSave(), true).Clicked() {
					submitTunnels(d, act)
				}
			})
		})
	})
}

// submitTunnels 解析多行隧道文本并调用保存回调。
func submitTunnels(d *Tunnels, act TunnelsActions) {
	d.Error = ""
	rules, err := parseTunnelsText(d.Text)
	if err != nil {
		d.Error = err.Error()
		return
	}
	if act.Save != nil {
		if saveErr := act.Save(rules); saveErr != nil {
			d.Error = saveErr.Error()
			return
		}
	}
	d.Open = false
}

// parseTunnelsText 解析每行「network,address,target,proxy」格式文本。
func parseTunnelsText(raw string) ([]verge.TunnelRule, error) {
	lines := splitLines(raw)
	rules := make([]verge.TunnelRule, 0, len(lines))
	for _, line := range lines {
		parts := strings.Split(line, ",")
		if len(parts) < 3 {
			return nil, errors.New("每行至少包含「协议,本地地址:端口,目标地址:端口」")
		}
		rule := verge.TunnelRule{
			Network: strings.TrimSpace(parts[0]),
			Address: strings.TrimSpace(parts[1]),
			Target:  strings.TrimSpace(parts[2]),
		}
		if len(parts) >= 4 {
			rule.Proxy = strings.TrimSpace(parts[3])
		}
		rules = append(rules, rule)
	}
	return rules, nil
}
