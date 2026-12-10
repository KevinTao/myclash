package ui

import (
	"strconv"

	mygoui "github.com/egoist/mygo/ui"
	ggdropdown "github.com/kevintao/goglass/components/dropdown"
	gginput "github.com/kevintao/goglass/components/input"
	ggsegmented "github.com/kevintao/goglass/components/segmented"

	"github.com/myclash/myclash/internal/app"
	"github.com/myclash/myclash/internal/config/uistate"
	"github.com/myclash/myclash/internal/ui/icons"
	"github.com/myclash/myclash/internal/ui/theme"
	"github.com/myclash/myclash/internal/ui/widget"
	"github.com/myclash/myclash/locales"
)

// connColumnSpec 描述单列连接字段的标题、固定/弹性宽度、对齐与单元格绘制逻辑。
type connColumnSpec struct {
	title  func() string
	width  float32
	minW   float32
	align  mygoui.Align
	render func(c *mygoui.Context, p theme.Palette, item app.ConnectionItem)
}

// connColumnRegistry 按列 ID 集中映射全部 13 列，避免渲染函数产生高圈复杂度。
var connColumnRegistry = map[string]connColumnSpec{
	uistate.ColHost: {
		title: locales.ColHost, minW: 160, align: mygoui.Start,
		render: func(c *mygoui.Context, p theme.Palette, item app.ConnectionItem) {
			widget.TableText(c, p, firstOrDash(item.Host))
		},
	},
	uistate.ColProcess: {
		title: locales.ColProcess, width: 108, align: mygoui.Start,
		render: func(c *mygoui.Context, p theme.Palette, item app.ConnectionItem) {
			widget.TableMuted(c, p, firstOrDash(item.Process))
		},
	},
	uistate.ColRule: {
		title: locales.ColRule, width: 168, align: mygoui.Start,
		render: func(c *mygoui.Context, p theme.Palette, item app.ConnectionItem) {
			widget.TableMuted(c, p, firstOrDash(item.MatchedRuleText))
		},
	},
	uistate.ColChains: {
		title: locales.ColChains, width: 170, align: mygoui.Start,
		render: func(c *mygoui.Context, p theme.Palette, item app.ConnectionItem) {
			widget.TableBadge(c, p, firstOrDash(item.ChainsText))
		},
	},
	uistate.ColDlSpeed: {
		title: locales.ColDlSpeed, width: 92, align: mygoui.End,
		render: func(c *mygoui.Context, p theme.Palette, item app.ConnectionItem) {
			widget.TableNumber(c, p, firstOrDash(item.DownloadSpeedText))
		},
	},
	uistate.ColUlSpeed: {
		title: locales.ColUlSpeed, width: 92, align: mygoui.End,
		render: func(c *mygoui.Context, p theme.Palette, item app.ConnectionItem) {
			widget.TableNumber(c, p, firstOrDash(item.UploadSpeedText))
		},
	},
	uistate.ColTime: {
		title: locales.ColTime, width: 72, align: mygoui.End,
		render: func(c *mygoui.Context, p theme.Palette, item app.ConnectionItem) {
			widget.TableNumber(c, p, firstOrDash(item.ElapsedText))
		},
	},
	uistate.ColType: {
		title: locales.ColType, width: 112, align: mygoui.Start,
		render: func(c *mygoui.Context, p theme.Palette, item app.ConnectionItem) {
			widget.TableMuted(c, p, firstOrDash(item.Type))
		},
	},
	uistate.ColSrc: {
		title: locales.ColSrc, width: 142, align: mygoui.Start,
		render: func(c *mygoui.Context, p theme.Palette, item app.ConnectionItem) {
			widget.TableMono(c, p, firstOrDash(item.Source))
		},
	},
	uistate.ColDst: {
		title: locales.ColDst, width: 128, align: mygoui.Start,
		render: func(c *mygoui.Context, p theme.Palette, item app.ConnectionItem) {
			widget.TableMono(c, p, firstOrDash(item.DestinationIP))
		},
	},
	uistate.ColDstPort: {
		title: locales.ColDstPort, width: 74, align: mygoui.End,
		render: func(c *mygoui.Context, p theme.Palette, item app.ConnectionItem) {
			widget.TableMono(c, p, firstOrDash(item.DestinationPort))
		},
	},
	uistate.ColDlTotal: {
		title: locales.ColDlTotal, width: 92, align: mygoui.End,
		render: func(c *mygoui.Context, p theme.Palette, item app.ConnectionItem) {
			widget.TableNumber(c, p, firstOrDash(item.DownloadTotalText))
		},
	},
	uistate.ColUlTotal: {
		title: locales.ColUlTotal, width: 92, align: mygoui.End,
		render: func(c *mygoui.Context, p theme.Palette, item app.ConnectionItem) {
			widget.TableNumber(c, p, firstOrDash(item.UploadTotalText))
		},
	},
}

// connectionsPage 渲染连接观测页面：工具栏、全局 4 统计卡、错误条及虚拟化动态列表。
func (s *Shell) connectionsPage(c *mygoui.Context, snap app.Snapshot, p theme.Palette) {
	s.pageShell(c, p, locales.ConnsTitle(), func() {
		s.connsToolbarLeft(c, snap, p)
	}, func() {
		s.connsToolbarRight(c, snap, p)
	}, func() {
		s.connsBody(c, snap, p)
	})
}

// connsToolbarLeft 渲染搜索框与排序选择器，输入变更即防抖刷新过滤行。
func (s *Shell) connsToolbarLeft(c *mygoui.Context, snap app.Snapshot, p theme.Palette) {
	query := mygoui.Local(c.Root(), "conns.query", func() string { return snap.Conns.Query })
	field := gginput.New(c, query,
		gginput.SM,
		inputSkin(p),
		gginput.Leading(icons.Search),
		gginput.Placeholder(locales.ConnsSearchPlaceholder()),
		gginput.Clearable(true),
	).Width(180)
	if field.Changed() {
		s.app.SetConnectionsSearch(*query)
	}

	opts := []string{app.ConnSortDefault, app.ConnSortDlSpeed, app.ConnSortUlSpeed}
	items := make([]ggdropdown.Item, len(opts))
	idx := 0
	for i, opt := range opts {
		items[i] = ggdropdown.Item{Label: connSortLabel(opt)}
		if opt == snap.Conns.Sort {
			idx = i
		}
	}
	dd := ggdropdown.New(c, &idx, items,
		ggdropdown.SM,
		dropdownSkin(p),
		ggdropdown.Name(connSortLabel(snap.Conns.Sort)),
	)
	dd.Width(138)
	if idx >= 0 && idx < len(opts) && opts[idx] != snap.Conns.Sort {
		s.app.SetConnectionsSort(opts[idx])
	}
}

// connsToolbarRight 渲染活动/已关闭视图分段、关闭全部/清空已关闭及列设置入口。
func (s *Shell) connsToolbarRight(c *mygoui.Context, snap app.Snapshot, p theme.Palette) {
	viewIdx := 0
	if snap.Conns.View == app.ConnViewClosed {
		viewIdx = 1
	}
	ggsegmented.New(c, viewIdx, []ggsegmented.Item{
		{Label: locales.ConnsTabActive(snap.Conns.ActiveTotal)},
		{Label: locales.ConnsTabClosed(snap.Conns.ClosedTotal)},
	},
		ggsegmented.SM,
		segmentedSkin(p),
		ggsegmented.Name(locales.ConnsTitle()),
		ggsegmented.OnSelect(func(i int) {
			if i == 0 && viewIdx != 0 {
				s.app.SetConnectionsView(app.ConnViewActive)
			} else if i == 1 && viewIdx != 1 {
				s.app.SetConnectionsView(app.ConnViewClosed)
			}
		}),
	)

	if snap.Conns.View == app.ConnViewClosed {
		btn := widget.SmallButton(c, p, icons.Trash, locales.ConnsClearClosed(), false)
		btn.Disabled(snap.Conns.ClosedTotal == 0)
		if btn.Clicked() {
			s.app.ClearClosedConnections()
		}
	} else {
		btn := widget.DangerButton(c, p, icons.Close, locales.ConnsCloseAll())
		btn.Disabled(snap.Conns.ActiveTotal == 0)
		if btn.Clicked() {
			s.app.CloseAllConnections()
		}
	}

	if widget.SmallButton(c, p, icons.Columns, locales.ConnsColumns(), false).Clicked() {
		s.openConnColumnsDialog(snap.Conns.Columns)
	}
}

// connsBody 按运行阶段决定展示 4 种未就绪空态或完整的观测面板。
func (s *Shell) connsBody(c *mygoui.Context, snap app.Snapshot, p theme.Palette) {
	if !snap.Home.Profile.HasProfile || snap.Run.Phase != app.PhaseReady {
		s.connsList.release()
		s.obsNotReadyEmpty(c, snap, p, icons.Connections, func() {
			s.app.SetLogsSource(app.LogSourceApp)
			s.Navigate("/logs")
		})
		return
	}

	mygoui.Column(c).
		Fill().
		Padding(theme.SpaceM, theme.PagePaddingX, theme.PagePaddingBottom).
		Gap(theme.SpaceM).
		Children(func() {
			connsStatsStrip(c, snap.Conns.Stats, p, s.pageMotion.side(c))
			if snap.Conns.Error != "" {
				s.connsErrorBanner(c, snap.Conns.Error, p)
			}
			s.connsTableWrap(c, snap.Conns, p)
		})
}

// connsStatsStrip 绘制全球唯一 4 项汇总统计卡，不受筛选词或已关闭切换影响。
func connsStatsStrip(c *mygoui.Context, st app.ConnectionStats, p theme.Palette, offset float32) {
	mygoui.Row(c).Gap(theme.SpaceM).Children(func() {
		connStatCard(c, p, locales.ConnsStatActive(), strconv.Itoa(st.ActiveCount), -offset)
		connStatCard(c, p, locales.ConnsStatDownSpeed(), firstOrDash(st.DownloadSpeedText), -offset)
		connStatCard(c, p, locales.ConnsStatUpSpeed(), firstOrDash(st.UploadSpeedText), offset)
		connStatCard(c, p, locales.ConnsStatMemory(), firstOrDash(st.MemoryText), offset)
	})
}

// connStatCard 渲染连接统计栏中的单个数值摘要卡片。
func connStatCard(c *mygoui.Context, p theme.Palette, label, value string, offset float32) {
	widget.Card(c, p).
		Grow(1).
		Padding(theme.SpaceS+2, theme.SpaceM).
		Gap(theme.SpaceHair).
		Translate(offset, 0).
		Children(func() {
			mygoui.Text(c, label).
				FontSize(theme.TextMicro).
				TextColor(p.TextMuted).
				SingleLine()
			mygoui.Text(c, value).
				FontSize(theme.TextValue).
				FontWeight(600).
				TextColor(p.Text).
				SingleLine()
		})
}

// connsErrorBanner 保留现有表格的同时在就绪态轮询/关闭失败时提供重试横幅。
func (s *Shell) connsErrorBanner(c *mygoui.Context, msg string, p theme.Palette) {
	mygoui.Row(c).
		Padding(theme.SpaceS, theme.SpaceM).
		Radius(theme.RadiusRow).
		Gap(theme.SpaceS).
		AlignItems(mygoui.Center).
		Background(p.RedSoft).
		Children(func() {
			mygoui.Icon(c, icons.Warning).FontSize(14).TextColor(p.RedText)
			mygoui.Text(c, msg).
				FontSize(theme.TextSmall).
				TextColor(p.RedText).
				Grow(1).
				SingleLine()
			if widget.SmallButton(c, p, icons.Refresh, locales.ObsRetry(), false).Clicked() {
				s.app.RefreshConnections()
			}
		})
}

// connsTableWrap 根据当前可见列顺序映射表格列，交由虚拟化 Table 渲染视口可见行。
func (s *Shell) connsTableWrap(c *mygoui.Context, vm app.ConnectionsVM, p theme.Palette) {
	colIDs, cols := visibleConnColumns(vm)
	isClosed := vm.View == app.ConnViewClosed
	if !isClosed {
		cols = append(cols, widget.TableColumn{Title: "", Width: 44, Align: mygoui.End})
	}
	emptyTitle, emptyBody := connsEmptyCopy(vm)

	listState := &s.connsList
	listState.KeepOffset = true

	mygoui.Column(c).Grow(1).Translate(s.pageMotion.list(c), 0).Children(func() {
		options := widget.TableOptions{
			Columns:     cols,
			Rows:        len(vm.Rows),
			EmptyTitle:  emptyTitle,
			EmptyBody:   emptyBody,
			AccessLabel: locales.ConnsTitle(),
			OnContextMenu: func(row int, m *mygoui.Menu) {
				if row >= 0 && row < len(vm.Rows) {
					s.connRowContextMenu(vm.Rows[row], m)
				}
			},
			Key: func(row int) any {
				if row < 0 || row >= len(vm.Rows) {
					return row
				}
				return vm.Rows[row].ID
			},
			Label: func(row int) string {
				if row < 0 || row >= len(vm.Rows) {
					return ""
				}
				return vm.Rows[row].Host
			},
			Cell: func(row, col int) {
				s.connsTableCell(c, p, colIDs, vm.Rows, row, col)
			},
		}
		widget.Table(c, p, listState.restore(options.Rows, options.Key), options)
	})
}

// connsTableCell 绘制连接表中第 row 行第 col 列的单元格或行末尾单条关闭按钮。
func (s *Shell) connsTableCell(
	c *mygoui.Context, p theme.Palette, colIDs []string, rows []app.ConnectionItem, row, col int,
) {
	if row < 0 || row >= len(rows) {
		return
	}
	item := rows[row]
	if col < len(colIDs) {
		if spec, ok := connColumnRegistry[colIDs[col]]; ok {
			spec.render(c, p, item)
		}
		return
	}
	if widget.IconButton(c, p, icons.Close, locales.ConnsCloseOne(), false).Clicked() {
		s.app.CloseConnection(item.ID)
	}
}

// visibleConnColumns 把偏好配置中处于可见状态的列按顺序转换为 TableColumn 切片。
func visibleConnColumns(vm app.ConnectionsVM) ([]string, []widget.TableColumn) {
	ids := make([]string, 0, len(vm.Columns))
	cols := make([]widget.TableColumn, 0, len(vm.Columns))
	for _, pref := range vm.Columns {
		if !pref.Visible {
			continue
		}
		spec, ok := connColumnRegistry[pref.ID]
		if !ok {
			continue
		}
		ids = append(ids, pref.ID)
		cols = append(cols, widget.TableColumn{
			Title:    spec.title(),
			Width:    spec.width,
			MinWidth: spec.minW,
			Align:    spec.align,
		})
	}
	return ids, cols
}

// connsEmptyCopy 根据检索条件与活动/已关闭视图返回对应空表提示文案。
func connsEmptyCopy(vm app.ConnectionsVM) (string, string) {
	if vm.Query != "" {
		return locales.ConnsEmptyMatchTitle(), locales.ConnsEmptyMatchBody()
	}
	if vm.View == app.ConnViewClosed {
		return locales.ConnsEmptyClosedTitle(), locales.ConnsEmptyClosedBody()
	}
	return locales.ConnsEmptyActiveTitle(), locales.ConnsEmptyActiveBody()
}

// connSortLabel 返回排序键值对应的本地化展示标签。
func connSortLabel(sortKey string) string {
	switch sortKey {
	case app.ConnSortDlSpeed:
		return locales.ConnsSortDlSpeed()
	case app.ConnSortUlSpeed:
		return locales.ConnsSortUlSpeed()
	default:
		return locales.ConnsSortDefault()
	}
}

// firstOrDash 在字符串为空时返回直观短横线，避免空白单元格坍塌。
func firstOrDash(s string) string {
	if s == "" {
		return "—"
	}
	return s
}
