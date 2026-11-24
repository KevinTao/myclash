package ui

import (
	"time"

	mygoui "github.com/egoist/mygo/ui"

	"github.com/myclash/myclash/internal/app"
	"github.com/myclash/myclash/internal/ui/icons"
	"github.com/myclash/myclash/internal/ui/theme"
	"github.com/myclash/myclash/internal/ui/widget"
	"github.com/myclash/myclash/locales"
)

// settingsRailWidth 是设置页左侧分组栏的宽度。
const settingsRailWidth float32 = 188

// settingsHighlightDuration 是设置搜索跳转后的高亮时长。
const settingsHighlightDuration = 2 * time.Second

// settingsViewState 保存设置页纯视图状态（不持久化）。
type settingsViewState struct {
	group          string
	query          string
	searchFocus    mygoui.Handle
	highlightID    string
	highlightUntil time.Time
}

// settingsPage 绘制设置页：顶部搜索 + 左侧 7 分组栏 + 右侧分组/搜索内容。
func (s *Shell) settingsPage(c *mygoui.Context, snap app.Snapshot, p theme.Palette) {
	s.syncSettingsGroup(snap)
	w, _ := c.Size()
	narrow := w-2*theme.PagePaddingX < theme.ProxiesNarrowWidth

	s.pageShell(c, p, locales.NavSettings(), nil, func() {
		s.settingsSearchBar(c)
	}, func() {
		c.OnWindowShortcut(mygoui.Cmd, mygoui.KeyK, func() { s.settings.searchFocus.Focus(c) })
		if narrow {
			s.settingsNarrowBody(c, snap, p)
			return
		}
		mygoui.Row(c).Grow(1).AlignItems(mygoui.Stretch).Children(func() {
			s.settingsRail(c, p)
			s.settingsContentScroll(c, snap, p)
		})
	})
}

// syncSettingsGroup 仅在首次进入设置页时从持久化快照恢复活动分组。
func (s *Shell) syncSettingsGroup(snap app.Snapshot) {
	if s.settings.group != "" {
		return
	}
	if want := snap.Settings.ActiveGroup; validSettingsGroup(want) {
		s.settings.group = want
		return
	}
	s.settings.group = settingsGroupSystem
}

// settingsSearchBar 绘制顶部设置搜索框。
func (s *Shell) settingsSearchBar(c *mygoui.Context) {
	mygoui.SearchField(c, &s.settings.query).
		Bind(&s.settings.searchFocus).
		Label(locales.SettingsSearchLabel()).
		Placeholder(locales.SettingsSearchPlaceholder()).
		Width(240)
}

// settingsNarrowBody 在窄窗下把左侧分组栏折叠为顶部横向分组行。
func (s *Shell) settingsNarrowBody(c *mygoui.Context, snap app.Snapshot, p theme.Palette) {
	mygoui.Column(c).Grow(1).Children(func() {
		mygoui.Row(c).
			Padding(theme.SpaceS, theme.PagePaddingX).
			Gap(theme.SpaceXS).
			Wrap().
			Children(func() {
				for _, g := range settingsGroups {
					active := s.settings.group == g.id && s.settings.query == ""
					if widget.SmallButton(c, p, nil, g.label(), active).Clicked() {
						s.selectSettingsGroup(g.id)
					}
				}
			})
		s.settingsContentScroll(c, snap, p)
	})
}

// settingsRail 绘制左侧 7 分组导航栏。
func (s *Shell) settingsRail(c *mygoui.Context, p theme.Palette) {
	mygoui.Column(c).
		Width(settingsRailWidth).
		Padding(theme.PagePaddingY, theme.SpaceL, theme.SpaceL, theme.SpaceS).
		Gap(theme.SpaceXS).
		Children(func() {
			widget.SectionTitle(c, p, locales.SettingsGroupsTitle())
			for _, g := range settingsGroups {
				active := s.settings.group == g.id && s.settings.query == ""
				s.settingsRailItem(c, p, g, active)
			}
			mygoui.Spacer(c)
		})
}

// settingsRailItem 绘制一个可点击的分组项；active 时用浮块样式。
func (s *Shell) settingsRailItem(
	c *mygoui.Context, p theme.Palette, g settingsGroupDef, active bool,
) {
	btn := mygoui.ButtonBase(c).
		Label(g.label()).
		Height(theme.TabHeight).
		Padding(0, 12).
		Radius(theme.RadiusRow).
		AlignItems(mygoui.Center)
	fg := p.TextMuted
	if active {
		btn.Background(p.Fill).Border(1, p.CardBorder)
		fg = p.Text
	}
	btn.Children(func() {
		mygoui.Text(c, g.label()).
			FontSize(theme.TextBody).
			FontWeight(weight(active)).
			TextColor(fg).
			SingleLine()
	})
	if btn.Clicked() {
		s.selectSettingsGroup(g.id)
	}
}

// settingsContentScroll 绘制右侧滚动内容区（搜索结果或当前分组）。
func (s *Shell) settingsContentScroll(c *mygoui.Context, snap app.Snapshot, p theme.Palette) {
	mygoui.Scroll(c).
		Grow(1).
		Padding(theme.PagePaddingY, theme.SpaceXL, theme.PagePaddingBottom, theme.PagePaddingX).
		Gap(theme.SpaceL).
		Children(func() {
			if s.settings.query != "" {
				s.settingsSearchResults(c, p)
				return
			}
			s.renderSettingsGroup(c, snap, p)
		})
}

// settingsSearchResults 渲染设置搜索命中列表或空态。
func (s *Shell) settingsSearchResults(c *mygoui.Context, p theme.Palette) {
	hits := searchSettings(s.settings.query)
	if len(hits) == 0 {
		widget.EmptyState(c, p, icons.Search,
			locales.SettingsSearchEmptyTitle(),
			locales.SettingsSearchEmptyBody(),
			460,
			func() {
				if widget.SmallButton(c, p, nil, locales.SettingsSearchClear(), false).Clicked() {
					s.settings.query = ""
				}
			},
		)
		return
	}
	widget.CardTitled(c, p, locales.SettingsSearchLabel(), func() {
		for _, hit := range hits {
			s.settingsSearchHitRow(c, p, hit)
		}
	})
}

// settingsSearchHitRow 绘制一条可点击跳转的搜索命中行。
func (s *Shell) settingsSearchHitRow(
	c *mygoui.Context, p theme.Palette, hit settingSearchHit,
) {
	btn := mygoui.ButtonBase(c).
		Label(hit.title+" · "+hit.groupLabel).
		Padding(theme.SpaceS, theme.SpaceM).
		Radius(theme.RadiusRow).
		Background(p.Fill)
	btn.Children(func() {
		mygoui.Row(c).Gap(theme.SpaceS).AlignItems(mygoui.Center).Children(func() {
			mygoui.Text(c, hit.title).
				FontSize(theme.TextBody).
				TextColor(p.Text).
				SingleLine()
			mygoui.Spacer(c)
			widget.Pill(c, p, hit.groupLabel, p.AccentInk, p.AccentSoft, mygoui.Transparent)
		})
	})
	if btn.Clicked() {
		s.jumpToSetting(c, hit.item)
	}
}

// renderSettingsGroup 按当前分组 ID 渲染对应面板。
func (s *Shell) renderSettingsGroup(c *mygoui.Context, snap app.Snapshot, p theme.Palette) {
	switch s.settings.group {
	case settingsGroupSystem:
		s.settingsSystemGroup(c, snap, p)
	case settingsGroupClash:
		s.settingsClashGroup(c, snap, p)
	case settingsGroupAppearance:
		s.settingsAppearanceGroup(c, snap, p)
	case settingsGroupGeneral:
		s.settingsGeneralGroup(c, snap, p)
	case settingsGroupAdvanced:
		s.settingsAdvancedGroup(c, snap, p)
	case settingsGroupAbout:
		s.settingsAboutGroup(c, snap, p)
	case settingsGroupBackup:
		widget.EmptyState(c, p, icons.Profiles,
			locales.SettingsBackupPlaceholderTitle(),
			locales.SettingsBackupPlaceholderBody(),
			520, nil,
		)
	default:
		widget.EmptyState(c, p, icons.Settings,
			locales.SettingsGroupPendingTitle(),
			locales.SettingsGroupPendingBody(),
			520, nil,
		)
	}
}

// selectSettingsGroup 切换分组、清空搜索并持久化最近分组。
func (s *Shell) selectSettingsGroup(id string) {
	if !validSettingsGroup(id) {
		return
	}
	s.settings.group = id
	s.settings.query = ""
	if err := s.app.SaveSettingsGroup(id); err != nil {
		logUIFailure("保存设置分组失败", err)
	}
}

// jumpToSetting 从搜索结果跳转到目标分组并启动 2 秒高亮窗口。
func (s *Shell) jumpToSetting(c *mygoui.Context, item settingItemDef) {
	s.selectSettingsGroup(item.group)
	s.settings.highlightID = item.id
	s.settings.highlightUntil = c.Now().Add(settingsHighlightDuration)
	c.After(settingsHighlightDuration)
}

// settingChoice 描述设置行内的单个选项按钮。
type settingChoice struct {
	value string
	label string
}

// settingsChoiceRow 绘制「左侧标签 + 右侧选项按钮组」的通用设置行。
func settingsChoiceRow(
	c *mygoui.Context, p theme.Palette, title, current string,
	opts []settingChoice, onSelect func(string),
) {
	mygoui.Row(c).Gap(theme.SpaceS).AlignItems(mygoui.Center).Wrap().Children(func() {
		mygoui.Text(c, title).FontSize(theme.TextBody).TextColor(p.Text).SingleLine()
		mygoui.Spacer(c)
		for _, opt := range opts {
			active := current == opt.value
			if widget.SmallButton(c, p, nil, opt.label, active).Clicked() && !active {
				onSelect(opt.value)
			}
		}
	})
}

// isSettingHighlighted 报告 itemID 当前是否处于搜索跳转后的高亮窗口内。
func (s *Shell) isSettingHighlighted(c *mygoui.Context, itemID string) bool {
	if s.settings.highlightID == "" {
		return false
	}
	if !c.Now().Before(s.settings.highlightUntil) {
		s.settings.highlightID = ""
		return false
	}
	return s.settings.highlightID == itemID
}
