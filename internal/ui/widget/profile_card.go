package widget

import (
	mygoui "github.com/egoist/mygo/ui"

	"github.com/myclash/myclash/internal/ui/icons"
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
	// Icon 是解码后的订阅图标；nil 时回退内置图标。
	Icon mygoui.ImageSource
	// Current 表示当前生效项。
	Current bool
	// Paused 表示自动更新已暂停。
	Paused bool
	// Updating 表示该配置正在更新。
	Updating bool
	// Selected 表示该配置被多选，用于批量删除。
	Selected bool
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
	card := Card(c, p)
	if data.Selected {
		card = card.Border(1, p.AccentBorder)
	}
	card.Padding(14).Gap(6).Children(func() {
		profileCardHeader(c, p, data, act)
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

// profileCardHeader 绘制名称、状态徽标与切换/删除按钮。
func profileCardHeader(
	c *mygoui.Context, p theme.Palette, data ProfileCardData, act ProfileCardActions,
) {
	mygoui.Row(c).Gap(8).AlignItems(mygoui.Center).Children(func() {
		profileCardIcon(c, p, data)
		if data.Selected {
			mygoui.Icon(c, icons.Check).FontSize(13).TextColor(p.Accent)
		}
		mygoui.Text(c, data.Name).FontSize(14).FontWeight(600).TextColor(p.Text).SingleLine()
		profileCardBadges(c, p, data)
		mygoui.Spacer(c)
		if !data.Current {
			switchBtn := SmallButton(c, p, nil, locales.ProfilesSwitch(), false)
			if switchBtn.Clicked() && act.Switch != nil {
				act.Switch()
			}
		}
		deleteBtn := SmallButton(c, p, nil, locales.ProfilesDelete(), false)
		if deleteBtn.Clicked() && act.Delete != nil {
			act.Delete()
		}
	})
}

// profileCardIcon 绘制订阅图标；没有图标或解码失败时使用内置图标。
func profileCardIcon(c *mygoui.Context, p theme.Palette, data ProfileCardData) {
	if data.Icon == nil {
		IconTile(c, 28, 8, p.Accent, p.Purple, p.AccentText, icons.Profiles, 15)
		return
	}
	mygoui.Image(c, data.Icon).Size(28, 28).Radius(8).Label(data.Name)
}

// profileCardBadges 绘制当前/暂停/更新中徽标。
func profileCardBadges(c *mygoui.Context, p theme.Palette, data ProfileCardData) {
	if data.Current {
		Pill(c, p, locales.ProfilesCurrent(), p.GreenText, p.GreenSoft, p.Green)
	}
	if data.Paused {
		Pill(c, p, locales.ProfilesPaused(), p.OrangeText, p.OrangeSoft, p.Orange)
	}
	if data.Updating {
		Pill(c, p, locales.ProfilesUpdating(), p.Accent, p.AccentSoft, p.Accent)
	}
}
