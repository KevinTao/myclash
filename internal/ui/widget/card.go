// Package widget 提供跨页面复用的视觉控件。
//
// 控件只负责画；状态由调用方从 app.Snapshot 读出后传入。颜色一律来自
// theme.Palette，不出现颜色字面量。
package widget

import (
	mygoui "github.com/egoist/mygo/ui"

	"github.com/myclash/myclash/internal/ui/theme"
)

// Card 返回一张带圆角、细边与柔和阴影的卡片容器。
func Card(c *mygoui.Context, p theme.Palette) mygoui.Element {
	return mygoui.Column(c).
		Padding(16).
		Gap(12).
		Radius(16).
		Background(p.Card).
		Border(1, p.CardBorder).
		Shadow(0, 1, 3, 0, p.Shadow)
}

// CardTitled 返回带小标题的卡片。
func CardTitled(c *mygoui.Context, p theme.Palette, title string, fn func()) mygoui.Element {
	return Card(c, p).Children(func() {
		if title != "" {
			SectionLabel(c, p, title)
		}
		fn()
	})
}

// SectionLabel 返回卡片内的小节标题。
func SectionLabel(c *mygoui.Context, p theme.Palette, text string) mygoui.Element {
	return mygoui.Text(c, text).
		FontSize(11.5).
		FontWeight(600).
		TextColor(p.TextMuted).
		LetterSpacing(0.3).
		SingleLine()
}
