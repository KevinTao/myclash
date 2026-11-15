package widget

import (
	mygoui "github.com/egoist/mygo/ui"

	"github.com/myclash/myclash/internal/ui/icons"
	"github.com/myclash/myclash/internal/ui/theme"
	"github.com/myclash/myclash/locales"
)

// DocRowData 是订阅行要展示的文本与状态。
type DocRowData struct {
	// Name 是配置名。
	Name string
	// Desc 是来源、更新时间、用量等一行说明。
	Desc string
	// Error 是最近失败原因；空表示没有。
	Error string
	// Icon 是解码后的订阅图标；nil 时用内置图标。
	Icon mygoui.ImageSource
	// Kind 决定图标配色：remote 用蓝紫渐变，local 用灰色。
	Local bool
	// Index 让同一类型的图标在两个渐变色之间轮换，和设计稿一致。
	Index int
	// Current 表示当前生效项。
	Current bool
	// Paused 表示自动更新已暂停。
	Paused bool
	// Updating 表示正在更新。
	Updating bool
	// Selected 表示被多选。
	Selected bool
	// CanUpdate 表示这一行现在可以更新；false 时更新按钮置灰。
	CanUpdate bool
}

// DocRowActions 是订阅行上的动作。
type DocRowActions struct {
	// Update 更新这一份订阅；nil 表示不显示更新按钮。
	Update func()
	// Switch 切换为当前配置；nil 表示不显示切换按钮。
	Switch func()
	// Menu 打开这一行的更多动作。
	Menu func(m *mygoui.Menu)
}

// DocRow 返回订阅列表里的一行：图标、名称与说明，右侧是一组动作。
//
// 行本身不响应点击——动作都落在明确的按钮与菜单上，避免与多选冲突。
// 行的底色、边框与圆角由外层 Liquid Glass 列表提供，这里只画行底分隔线；
// 减少透明度时外层退回不透明卡片，这一行仍然正确。
func DocRow(
	c *mygoui.Context, p theme.Palette, data DocRowData, act DocRowActions,
) mygoui.Element {
	row := mygoui.Row(c).
		Padding(12, 15).
		Gap(13).
		AlignItems(mygoui.Center)
	row.Draw(func(pt *mygoui.Painter, r mygoui.Rect) {
		pt.Line(r.X+15, r.Y+r.H-0.5, r.X+r.W-15, r.Y+r.H-0.5, 1, p.Separator)
	})
	row.Children(func() {
		docRowIcon(c, p, data)
		docRowMain(c, p, data)
		docRowActions(c, p, data, act)
	})
	return row
}

// docRowMain 绘制名称、徽标与说明。
func docRowMain(c *mygoui.Context, p theme.Palette, data DocRowData) {
	mygoui.Column(c).Grow(1).Children(func() {
		mygoui.Row(c).Gap(7).AlignItems(mygoui.Center).Children(func() {
			if data.Current {
				ActiveDot(c, p)
			}
			mygoui.Text(c, data.Name).
				FontSize(theme.TextRow).
				FontWeight(500).
				TextColor(p.Text).
				SingleLine()
			docRowBadges(c, p, data)
		})
		if data.Error != "" {
			mygoui.Text(c, data.Error).
				FontSize(theme.TextSmall).
				TextColor(p.RedText).
				SingleLine().
				Padding(0, 0, 2, 0)
		}
		if data.Desc != "" {
			mygoui.Text(c, data.Desc).
				FontSize(theme.TextSmall).
				TextColor(p.TextMuted).
				SingleLine()
		}
	})
}

// docRowActions 绘制切换、更新与更多动作。
func docRowActions(
	c *mygoui.Context, p theme.Palette, data DocRowData, act DocRowActions,
) {
	if act.Switch != nil {
		if SmallButton(c, p, nil, locales.ProfilesSwitch(), false).Clicked() {
			act.Switch()
		}
	}
	if act.Update != nil {
		update := SmallButton(c, p, nil, locales.ProfilesUpdate(), false)
		update.Disabled(!data.CanUpdate)
		if update.Clicked() {
			act.Update()
		}
	}
	if act.Menu != nil {
		more := IconButton(c, p, icons.More, locales.ProfilesMoreActions(), false)
		more.Menu(act.Menu)
	}
}

// docRowIcon 绘制订阅图标；没有图标时按来源使用蓝紫或灰色渐变。
func docRowIcon(c *mygoui.Context, p theme.Palette, data DocRowData) {
	if data.Icon != nil {
		mygoui.Image(c, data.Icon).Size(34, 34).Radius(theme.RadiusTile).Label(data.Name)
		return
	}
	from, to := p.DocBlueFrom, p.DocBlueTo
	switch {
	case data.Error != "":
		// 最近一次更新失败的订阅用橙色图标，扫列表时先看到问题项。
		from, to = p.DocOrangeFrom, p.DocOrangeTo
	case data.Local:
		from, to = p.DocGrayFrom, p.DocGrayTo
	case data.Index%2 == 1:
		from, to = p.DocPurpleFrom, p.DocPurpleTo
	}
	IconTile(c, 34, theme.RadiusTile, from, to, p.AccentText, icons.Profiles, 17)
}

// docRowBadges 绘制当前、暂停与更新中的徽标。
func docRowBadges(c *mygoui.Context, p theme.Palette, data DocRowData) {
	if data.Current {
		Pill(c, p, locales.ProfilesCurrent(), p.GreenText, p.GreenSoft, p.Green)
	}
	if data.Paused {
		Pill(c, p, locales.ProfilesPaused(), p.OrangeText, p.OrangeSoft, p.Orange)
	}
	if data.Updating {
		Pill(c, p, locales.ProfilesUpdating(), p.AccentInk, p.AccentSoft, p.Accent)
	}
	if data.Selected {
		Pill(c, p, locales.ProfilesSelectedMark(), p.AccentInk, p.AccentSoft, mygoui.Transparent)
	}
}

// AddRow 返回「添加订阅或本地文件」行：强调色文字加一枚加号。
//
// 它是列表的最后一行，上方由前一行画出的分隔线断开；悬停底色铺满整行，
// 底部圆角由外层列表裁切。
func AddRow(c *mygoui.Context, p theme.Palette, label string) mygoui.Element {
	b := mygoui.ButtonBase(c).
		Height(44).
		Padding(12, 15).
		Gap(10).
		Justify(mygoui.Start).
		AlignItems(mygoui.Center)
	b.Draw(func(pt *mygoui.Painter, r mygoui.Rect) {
		if b.Hovered() {
			pt.Fill(r, p.Fill, 0)
		}
	})
	b.Children(func() {
		mygoui.Icon(c, icons.Plus).FontSize(16).TextColor(p.Accent)
		mygoui.Text(c, label).
			FontSize(theme.TextRow).
			FontWeight(500).
			TextColor(p.Accent)
	})
	return b
}
