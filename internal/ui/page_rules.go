package ui

import (
	"strconv"

	mygoui "github.com/egoist/mygo/ui"
	ggbutton "github.com/kevintao/goglass/components/button"
	gginput "github.com/kevintao/goglass/components/input"

	"github.com/myclash/myclash/internal/app"
	"github.com/myclash/myclash/internal/config/rules"
	"github.com/myclash/myclash/internal/ui/icons"
	"github.com/myclash/myclash/internal/ui/theme"
	"github.com/myclash/myclash/internal/ui/widget"
	"github.com/myclash/myclash/locales"
)

// rulesPage 渲染规则与规则集管理页面，支持万行检索、批量刷新及跨页策略组定位。
func (s *Shell) rulesPage(c *mygoui.Context, snap app.Snapshot, p theme.Palette) {
	s.pageShell(c, p, locales.RulesTitle(), func() {
		s.rulesToolbarLeft(c, snap, p)
	}, func() {
		s.rulesToolbarRight(c, snap, p)
	}, func() {
		s.rulesBody(c, snap, p)
	})
}

// rulesToolbarLeft 渲染规则检索框与生效规则总数胶囊。
func (s *Shell) rulesToolbarLeft(c *mygoui.Context, snap app.Snapshot, p theme.Palette) {
	query := mygoui.Local(c.Root(), "rules.query", func() string { return snap.Rules.Query })
	before := *query
	gginput.New(c, query,
		gginput.SM,
		inputSkin(p),
		gginput.Leading(icons.Search),
		gginput.Placeholder(locales.RulesSearchPlaceholder()),
		gginput.Name(locales.RulesSearchPlaceholder()),
	).Width(220)
	if *query != before {
		s.app.SetRulesSearch(*query)
	}
	widget.Pill(
		c, p, locales.RulesTotalLabel(snap.Rules.Total),
		p.TextMuted, p.Fill, mygoui.Transparent,
	)
}

// rulesToolbarRight 渲染新增规则与全部更新可刷新规则集的操作按钮。
func (s *Shell) rulesToolbarRight(c *mygoui.Context, snap app.Snapshot, p theme.Palette) {
	if !snap.Home.Profile.HasProfile {
		return
	}
	if widget.SmallButton(c, p, icons.Plus, locales.RulesAdd(), true).Clicked() {
		s.openRuleAdd("", nil)
	}
	if snap.Run.Phase != app.PhaseReady {
		return
	}
	hasUpdatable := false
	for _, prov := range snap.Rules.Providers {
		if prov.CanUpdate {
			hasUpdatable = true
			break
		}
	}
	if !hasUpdatable {
		return
	}
	label := locales.RulesUpdateAll()
	if snap.Rules.UpdatingAll {
		label = locales.RulesUpdating()
	}
	btn := widget.SmallButton(c, p, icons.Refresh, label, false)
	btn.Disabled(snap.Rules.UpdatingAll)
	if btn.Clicked() {
		s.app.UpdateAllRuleProviders()
	}
}

// rulesBody 按内核阶段渲染 4 种未就绪空态或规则集卡片 + 虚拟化规则表。
func (s *Shell) rulesBody(c *mygoui.Context, snap app.Snapshot, p theme.Palette) {
	if !snap.Home.Profile.HasProfile || snap.Run.Phase != app.PhaseReady {
		s.rulesList.release()
		s.obsNotReadyEmpty(c, snap, p, icons.Rules, func() {
			s.app.SetLogsSource(app.LogSourceApp)
			s.Navigate("/logs")
		})
		return
	}

	mygoui.Column(c).
		Fill().
		Padding(theme.SpaceM, theme.PagePaddingX, theme.PagePaddingBottom).
		Gap(theme.SpaceM).
		Translate(s.pageMotion.list(c), 0).
		Children(func() {
			if snap.Rules.Error != "" {
				s.rulesErrorBanner(c, snap.Rules.Error, p)
			}
			if len(snap.Rules.Providers) > 0 {
				s.rulesProvidersBar(c, snap.Rules, p)
			}
			s.rulesTableWrap(c, snap.Rules, p)
		})
}

// rulesErrorBanner 保留已有规则表格的同时提供就绪态拉取失败重试横幅。
func (s *Shell) rulesErrorBanner(c *mygoui.Context, msg string, p theme.Palette) {
	mygoui.Row(c).
		Padding(theme.SpaceS, theme.SpaceM).
		Radius(theme.RadiusRow).
		Gap(theme.SpaceS).
		AlignItems(mygoui.Center).
		Background(p.RedSoft).
		Children(func() {
			mygoui.Icon(c, icons.Warning).FontSize(14).TextColor(p.RedText)
			mygoui.Text(c, msg).FontSize(theme.TextSmall).TextColor(p.RedText).Grow(1).SingleLine()
			if widget.SmallButton(c, p, icons.Refresh, locales.ObsRetry(), false).Clicked() {
				s.app.RefreshRules()
			}
		})
}

// rulesProvidersBar 横向排布各规则集卡片，呈现行为、条目数、更新时间与跳过/更新控制。
func (s *Shell) rulesProvidersBar(c *mygoui.Context, vm app.RulesVM, p theme.Palette) {
	mygoui.Column(c).Gap(theme.SpaceS).Children(func() {
		mygoui.Text(c, locales.RulesProvidersSection()).
			FontSize(theme.TextMicro).FontWeight(600).TextColor(p.TextMuted)
		mygoui.Row(c).Gap(theme.SpaceM).Wrap().Children(func() {
			for _, prov := range vm.Providers {
				s.ruleProviderCard(c, prov, p)
			}
		})
	})
}

// ruleProviderCard 渲染单个规则集的状态信息、内联跳过提示或刷新动作按钮。
func (s *Shell) ruleProviderCard(c *mygoui.Context, prov app.RuleProviderItem, p theme.Palette) {
	widget.Card(c, p).
		MinWidth(240).
		Padding(theme.SpaceS+2, theme.SpaceM).
		Gap(theme.SpaceXS).
		Children(func() {
			s.ruleProviderCardHead(c, prov, p)
			s.ruleProviderCardMeta(c, prov, p)
			if prov.LastError != "" {
				mygoui.Text(c, prov.LastError).
					FontSize(theme.TextMicro).TextColor(p.RedText).MaxWidth(260).Lines(0, 2)
			}
		})
}

// ruleProviderCardHead 绘制规则集名称及内联/可刷新操作栏。
func (s *Shell) ruleProviderCardHead(
	c *mygoui.Context, prov app.RuleProviderItem, p theme.Palette,
) {
	mygoui.Row(c).Gap(theme.SpaceS).AlignItems(mygoui.Center).Children(func() {
		mygoui.Text(c, prov.Name).
			FontSize(theme.TextBody).FontWeight(600).TextColor(p.Text).SingleLine().Grow(1)
		if !prov.CanUpdate {
			widget.Pill(c, p, locales.RulesProviderBuiltin(), p.TextMuted, p.Fill, mygoui.Transparent)
			return
		}
		label := locales.RulesProviderUpdate()
		if prov.Updating {
			label = locales.RulesUpdating()
		}
		btn := widget.SmallButton(c, p, icons.Refresh, label, false)
		btn.Disabled(prov.Updating)
		if btn.Clicked() {
			s.app.UpdateRuleProvider(prov.Name)
		}
	})
}

// ruleProviderCardMeta 展示规则集的向量载体、格式、条数与最近更新时间。
func (s *Shell) ruleProviderCardMeta(
	c *mygoui.Context, prov app.RuleProviderItem, p theme.Palette,
) {
	meta := prov.Behavior + " · " + prov.VehicleType + " · " + firstOrDash(prov.Format)
	mygoui.Text(c, meta).FontSize(theme.TextMicro).TextColor(p.TextMuted).SingleLine()
	stat := locales.RulesProviderCount(prov.RuleCount) + " · " +
		locales.RulesProviderUpdatedAt(prov.UpdatedAtText)
	mygoui.Text(c, stat).FontSize(theme.TextMicro).TextColor(p.TextFaint).SingleLine()
}

// rulesTableWrap 渲染保留 1-based 原始序号的虚拟化万级规则列表。
func (s *Shell) rulesTableWrap(c *mygoui.Context, vm app.RulesVM, p theme.Palette) {
	listState := &s.rulesList
	listState.KeepOffset = true
	emptyTitle, emptyBody := locales.RulesEmptyTitle(), locales.RulesEmptyBody()
	if vm.Query != "" {
		emptyTitle, emptyBody = locales.RulesEmptyMatchTitle(), locales.RulesEmptyMatchBody()
	}

	cols := []widget.TableColumn{
		{Title: locales.RulesColIndex(), Width: 56, Align: mygoui.End},
		{Title: locales.RulesColType(), Width: 148, Align: mygoui.Start},
		{Title: locales.RulesColPayload(), MinWidth: 180, Align: mygoui.Start},
		{Title: locales.RulesColPolicy(), Width: 148, Align: mygoui.Start},
		{Title: locales.RulesColSize(), Width: 76, Align: mygoui.End},
		{Title: locales.RulesColActions(), Width: 128, Align: mygoui.End},
	}

	mygoui.Column(c).Grow(1).Children(func() {
		options := widget.TableOptions{
			Columns:     cols,
			Rows:        len(vm.Rules),
			EmptyTitle:  emptyTitle,
			EmptyBody:   emptyBody,
			AccessLabel: locales.RulesTableSection(),
			Key: func(row int) any {
				if row < 0 || row >= len(vm.Rules) {
					return row
				}
				return vm.Rules[row].Index
			},
			Label: func(row int) string {
				if row < 0 || row >= len(vm.Rules) {
					return ""
				}
				return vm.Rules[row].Payload
			},
			Cell: func(row, col int) {
				if row < 0 || row >= len(vm.Rules) {
					return
				}
				s.ruleCell(c, p, vm.Rules[row], col)
			},
		}
		widget.Table(c, p, listState.restore(options.Rows, options.Key), options)
	})
}

// ruleCell 根据列下标绘制单条规则的序号、类型、参数、可点击策略组、词库大小或操作按钮。
func (s *Shell) ruleCell(c *mygoui.Context, p theme.Palette, item app.RuleItem, col int) {
	switch col {
	case 0:
		widget.TableNumber(c, p, strconv.Itoa(item.Index))
	case 1:
		mygoui.Row(c).Gap(4).AlignItems(mygoui.Center).Children(func() {
			widget.TableBadge(c, p, firstOrDash(item.Type))
			if item.Custom {
				widget.Pill(c, p, locales.RulesCustomTag(), p.Accent, p.AccentSoft, mygoui.Transparent)
			}
		})
	case 2:
		widget.TableMono(c, p, firstOrDash(item.Payload))
	case 3:
		s.rulePolicyCell(c, p, item)
	case 4:
		widget.TableNumber(c, p, firstOrDash(item.SizeText))
	case 5:
		s.ruleActionsCell(c, p, item)
	}
}

// ruleActionsCell 绘制单条规则的编辑与删除操作按钮。
func (s *Shell) ruleActionsCell(c *mygoui.Context, p theme.Palette, item app.RuleItem) {
	mygoui.Row(c).Gap(4).AlignItems(mygoui.Center).Children(func() {
		if widget.SmallButton(c, p, nil, locales.RulesEdit(), false).Clicked() {
			s.openRuleEdit("", ruleItemRaw(item), item.Custom, nil)
		}
		if widget.DangerButton(c, p, nil, locales.RulesDelete()).Clicked() {
			s.openRuleDelete("", ruleItemRaw(item))
		}
	})
}

// rulePolicyCell 绘制策略列：内置策略纯文本展示，常规策略组提供点击跨页定位按钮。
func (s *Shell) rulePolicyCell(c *mygoui.Context, p theme.Palette, item app.RuleItem) {
	if item.Proxy == rules.FollowCurrentPolicy {
		if s.app.Snapshot().FollowProxy.Node == "" {
			widget.TableMuted(c, p, locales.RulesFollowWaiting()).
				TextColor(p.OrangeText).Tooltip(locales.RulesFollowWaitingHint())
		} else {
			widget.TableMuted(c, p, locales.RulesFollowCurrentProxy())
		}
		return
	}
	if !item.CanLocate {
		widget.TableMuted(c, p, firstOrDash(item.Proxy))
		return
	}
	if widget.CapsuleButton(c, item.Proxy, ggbutton.Link, ggbutton.XS, buttonSkin(p)).Clicked() {
		s.app.LocateProxyGroup(item.Proxy)
		s.Navigate("/proxies")
	}
}
