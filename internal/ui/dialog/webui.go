package dialog

import (
	"strings"

	mygoui "github.com/egoist/mygo/ui"

	"github.com/myclash/myclash/internal/ui/theme"
	"github.com/myclash/myclash/internal/ui/widget"
	"github.com/myclash/myclash/locales"
)

// WebUI 是 Web UI 面板列表对话框的状态（ST-14）。
type WebUI struct {
	// Open 控制对话框显隐。
	Open bool
	// Text 是每行一个面板 URL 模板的编辑缓冲。
	Text string
	// Error 是保存或打开失败的行内提示。
	Error string
}

// WebUIActions 是 Web UI 列表对话框的保存与打开回调。
type WebUIActions struct {
	// Save 保存编辑后的模板列表。
	Save func([]string) error
	// Open 通过系统浏览器打开单条模板。
	Open func(string) error
}

// NewWebUI 用当前模板列表初始化对话框草稿。
func NewWebUI(urls []string) WebUI {
	return WebUI{
		Open: true,
		Text: strings.Join(urls, "\n"),
	}
}

// WebUIDialog 绘制 Web UI 面板模板列表与快速打开按钮。
func WebUIDialog(c *mygoui.Context, d *WebUI, act WebUIActions) {
	if !d.Open {
		return
	}
	p := theme.PaletteFor(c)
	mygoui.Modal(c, &d.Open, func() {
		mygoui.Column(c).Width(520).Gap(theme.SpaceM).Children(func() {
			mygoui.Text(c, locales.ClashWebUITitle()).
				FontSize(theme.TextTitle).FontWeight(600).TextColor(p.Text)
			mygoui.Text(c, locales.ClashWebUIHint()).
				FontSize(theme.TextMicro).TextColor(p.TextMuted).Lines(0, 2)
			mygoui.TextArea(c, &d.Text).Height(110).Label(locales.ClashWebUITitle())
			webUIQuickOpenList(c, p, d, act)
			if d.Error != "" {
				mygoui.Text(c, d.Error).FontSize(theme.TextSmall).TextColor(p.RedText).Lines(0, 2)
			}
			webUIFooter(c, p, d, act)
		})
	})
}

// webUIQuickOpenList 为前 5 条非空模板绘制快捷打开行。
func webUIQuickOpenList(c *mygoui.Context, p theme.Palette, d *WebUI, act WebUIActions) {
	items := splitLines(d.Text)
	if len(items) > 5 {
		items = items[:5]
	}
	for _, tmpl := range items {
		row := tmpl
		mygoui.Row(c).Gap(theme.SpaceS).AlignItems(mygoui.Center).Children(func() {
			mygoui.Text(c, row).FontSize(theme.TextMicro).TextColor(p.TextMuted).SingleLine().Grow(1)
			if widget.SmallButton(c, p, nil, locales.ClashWebUIOpen(), false).Clicked() && act.Open != nil {
				d.Error = ""
				if err := act.Open(row); err != nil {
					d.Error = err.Error()
				}
			}
		})
	}
}

// webUIFooter 绘制取消与保存按钮。
func webUIFooter(c *mygoui.Context, p theme.Palette, d *WebUI, act WebUIActions) {
	mygoui.Row(c).Gap(theme.SpaceS).Justify(mygoui.End).Children(func() {
		if widget.SmallButton(c, p, nil, locales.ActionCancel(), false).Clicked() {
			d.Open = false
		}
		if widget.SmallButton(c, p, nil, locales.ClashWebUISave(), true).Clicked() {
			d.Error = ""
			if act.Save != nil {
				if err := act.Save(splitLines(d.Text)); err != nil {
					d.Error = err.Error()
					return
				}
			}
			d.Open = false
		}
	})
}
