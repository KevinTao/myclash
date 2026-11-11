package widget

import (
	mygoui "github.com/egoist/mygo/ui"

	"github.com/myclash/myclash/internal/ui/theme"
	"github.com/myclash/myclash/locales"
)

// ProfileCardData 是配置卡要展示的文本。
type ProfileCardData struct {
	// Name 是配置名。
	Name string
	// Meta 是来源/更新时间/下次更新。
	Meta string
	// Error 是最近失败原因；空表示没有。
	Error string
	// Usage 是用量/到期文本；空表示不展示。
	Usage string
	// Current 表示当前生效项。
	Current bool
	// Paused 表示自动更新已暂停。
	Paused bool
	// Updating 表示该配置正在更新。
	Updating bool
}

// ProfileCardActions 是配置卡上的动作。
type ProfileCardActions struct {
	// Switch 切换为当前配置。
	Switch func()
	// Delete 打开删除确认。
	Delete func()
}

// ProfileCard 绘制一张配置卡。
func ProfileCard(c *mygoui.Context, p theme.Palette, data ProfileCardData, act ProfileCardActions) {
	Card(c, p).Padding(14).Gap(6).Children(func() {
		mygoui.Row(c).Gap(8).AlignItems(mygoui.Center).Children(func() {
			mygoui.Text(c, data.Name).FontSize(14).FontWeight(600).TextColor(p.Text).SingleLine()
			if data.Current {
				Pill(c, p, locales.ProfilesCurrent(), p.GreenText, p.GreenSoft, p.Green)
			}
			if data.Paused {
				Pill(c, p, locales.ProfilesPaused(), p.OrangeText, p.OrangeSoft, p.Orange)
			}
			if data.Updating {
				Pill(c, p, locales.ProfilesUpdating(), p.Accent, p.AccentSoft, p.Accent)
			}
			mygoui.Spacer(c)
			if !data.Current {
				if SmallButton(c, p, nil, locales.ProfilesSwitch(), false).Clicked() {
					if act.Switch != nil {
						act.Switch()
					}
				}
			}
			if SmallButton(c, p, nil, locales.ProfilesDelete(), false).Clicked() {
				if act.Delete != nil {
					act.Delete()
				}
			}
		})
		if data.Meta != "" {
			mygoui.Text(c, data.Meta).FontSize(11).TextColor(p.TextMuted).SingleLine()
		}
		if data.Error != "" {
			mygoui.Text(c, data.Error).FontSize(11).TextColor(p.RedText).Lines(0, 2)
		}
		if data.Usage != "" {
			mygoui.Text(c, data.Usage).FontSize(11).TextColor(p.TextMuted).SingleLine()
		}
	})
}
