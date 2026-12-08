package dialog

import (
	mygoui "github.com/egoist/mygo/ui"

	"github.com/myclash/myclash/internal/ui/icons"
	"github.com/myclash/myclash/internal/ui/theme"
	"github.com/myclash/myclash/internal/ui/widget"
	"github.com/myclash/myclash/locales"
)

// CustomSite 是「添加自定义站点」对话框的界面状态。
type CustomSite struct {
	// Open 控制对话框显示；关闭时由框架或确认动作置为 false。
	Open bool
	// Name 是站点名称输入框绑定的值。
	Name string
	// URL 是站点探测地址输入框绑定的值。
	URL string
	// Error 保存最近一次校验或提交失败的错误提示。
	Error string
}

// Reset 清空输入并打开对话框。
func (s *CustomSite) Reset() {
	s.Name = ""
	s.URL = ""
	s.Error = ""
	s.Open = true
}

// CustomSiteActions 定义添加自定义站点对话框的提交回调。
type CustomSiteActions struct {
	// Submit 添加自定义站点；返回非 nil 错误时保留弹窗并展示错误文案。
	Submit func(name, rawURL string) error
}

// CustomSiteDialog 渲染添加自定义站点弹窗。
func CustomSiteDialog(c *mygoui.Context, st *CustomSite, act CustomSiteActions) {
	if !st.Open {
		return
	}
	p := theme.PaletteFor(c)
	mygoui.Modal(c, &st.Open, func() {
		mygoui.Column(c).Width(420).Gap(theme.SpaceM).Children(func() {
			mygoui.Row(c).Gap(12).AlignItems(mygoui.Center).Children(func() {
				widget.IconTile(c, 40, 12, p.Accent, p.Purple, p.AccentText, icons.Globe, 20)
				mygoui.Column(c).Grow(1).Gap(2).Children(func() {
					mygoui.Text(c, locales.UnlockAddDialogTitle()).
						FontSize(16).FontWeight(600).TextColor(p.Text)
					mygoui.Text(c, locales.UnlockAddDialogBody()).
						FontSize(11.5).TextColor(p.TextMuted).Lines(0, 2)
				})
			})

			mygoui.Column(c).Gap(6).Children(func() {
				mygoui.Text(c, locales.UnlockSiteName()).
					FontSize(theme.TextSmall).FontWeight(500).TextColor(p.TextMuted)
				glassInput(c, &st.Name, locales.UnlockSiteName(), locales.UnlockSiteNamePlaceholder()).AutoFocus()
			})

			mygoui.Column(c).Gap(6).Children(func() {
				mygoui.Text(c, locales.UnlockSiteUrl()).
					FontSize(theme.TextSmall).FontWeight(500).TextColor(p.TextMuted)
				glassInput(c, &st.URL, locales.UnlockSiteUrl(), locales.UnlockSiteUrlPlaceholder())
			})

			if st.Error != "" {
				mygoui.Text(c, st.Error).FontSize(theme.TextBody).TextColor(p.RedText).Lines(0, 2)
			}

			mygoui.Box(c).Height(1).Background(p.Separator)

			mygoui.Row(c).Gap(8).AlignItems(mygoui.Center).Children(func() {
				mygoui.Spacer(c)
				if widget.SmallButton(c, p, nil, locales.ImportCancel(), false).Clicked() {
					st.Open = false
				}
				if widget.SmallButton(c, p, icons.Plus, locales.UnlockAddConfirm(), true).Clicked() {
					if act.Submit != nil {
						if err := act.Submit(st.Name, st.URL); err != nil {
							st.Error = err.Error()
						} else {
							st.Error = ""
							st.Open = false
						}
					} else {
						st.Open = false
					}
				}
			})
		})
	})
}
