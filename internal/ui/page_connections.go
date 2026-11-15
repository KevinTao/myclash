package ui

import (
	"strconv"

	mygoui "github.com/egoist/mygo/ui"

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
	field := mygoui.SearchField(c, query).
		Placeholder(locales.ConnsSearchPlaceholder()).
		Height(theme.ControlHeight).
		Width(180).
		Radius(theme.RadiusRow)
	if field.Changed() {
		s.app.SetConnectionsSearch(*query)
	}

	sortSel := mygoui.Local(c.Root(), "conns.sort", func() string { return snap.Conns.Sort })
	*sortSel = snap.Conns.Sort
	mygoui.Box(c).Width(138).Children(func() {
		sel := widget.FieldSelect(c, p, sortSel)
		sel.Trigger.Label(connSortLabel(snap.Conns.Sort))
		sel.Trigger.Children(func() {
			mygoui.Text(c, connSortLabel(snap.Conns.Sort)).
				FontSize(theme.TextBody).TextColor(p.Text).SingleLine().Grow(1)
			mygoui.Icon(c, icons.Chevron).FontSize(10).TextColor(p.TextFaint)
		})
		sel.Popup(func(panel mygoui.Element) {
			s.connsSortMenu(c, snap.Conns.Sort, p, sel, panel)
		})
	})
}

// connsSortMenu 填充排序模式下拉选项并在选择后持久化至应用状态。
func (s *Shell) connsSortMenu(
	c *mygoui.Context, current string, p theme.Palette,
	sel mygoui.SelectParts[string], panel mygoui.Element,
) {
	widget.SelectPanel(panel, p, 160)
	opts := []string{app.ConnSortDefault, app.ConnSortDlSpeed, app.ConnSortUlSpeed}
	for _, opt := range opts {
		item := sel.Item(opt).
			Padding(7, 8).Radius(theme.RadiusButton).Gap(theme.SpaceS).AlignItems(mygoui.Center)
		if item.Highlighted() {
			item.Background(p.Fill)
		}
		if item.Clicked() {
			s.app.SetConnectionsSort(opt)
		}
		item.Children(func() {
			mygoui.Text(c, connSortLabel(opt)).
				FontSize(theme.TextBody).TextColor(p.Text).Grow(1)
			if opt == current {
				mygoui.Icon(c, icons.Check).FontSize(12).TextColor(p.Accent)
			}
		})
	}
}

// connsToolbarRight 渲染活动/已关闭视图分段、关闭全部/清空已关闭及列设置入口。
func (s *Shell) connsToolbarRight(c *mygoui.Context, snap app.Snapshot, p theme.Palette) {
	widget.SegmentTrack(c, p).Children(func() {
		active := snap.Conns.View != app.ConnViewClosed
		actSeg := widget.Segment(c, p, locales.ConnsTabActive(snap.Conns.ActiveTotal), active)
		if actSeg.Clicked() && !active {
			s.app.SetConnectionsView(app.ConnViewActive)
		}
		clsSeg := widget.Segment(c, p, locales.ConnsTabClosed(snap.Conns.ClosedTotal), !active)
		if clsSeg.Clicked() && active {
			s.app.SetConnectionsView(app.ConnViewClosed)
		}
	})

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
			connsStatsStrip(c, snap.Conns.Stats, p)
			if snap.Conns.Error != "" {
				s.connsErrorBanner(c, snap.Conns.Error, p)
			}
			s.connsTableWrap(c, snap.Conns, p)
		})
}

// connsStatsStrip 绘制全球唯一 4 项汇总统计卡，不受筛选词或已关闭切换影响。
func connsStatsStrip(c *mygoui.Context, st app.ConnectionStats, p theme.Palette) {
	mygoui.Row(c).Gap(theme.SpaceM).Children(func() {
		connStatCard(c, p, locales.ConnsStatActive(), strconv.Itoa(st.ActiveCount))
		connStatCard(c, p, locales.ConnsStatDownSpeed(), firstOrDash(st.DownloadSpeedText))
		connStatCard(c, p, locales.ConnsStatUpSpeed(), firstOrDash(st.UploadSpeedText))
		connStatCard(c, p, locales.ConnsStatMemory(), firstOrDash(st.MemoryText))
	})
}

// connStatCard 渲染连接统计栏中的单个数值摘要卡片。
func connStatCard(c *mygoui.Context, p theme.Palette, label, value string) {
	widget.Card(c, p).
		Grow(1).
		Padding(theme.SpaceS+2, theme.SpaceM).
		Gap(theme.SpaceHair).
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

	listState := mygoui.Local(c.Root(), "conns.list", func() mygoui.ListState {
		return mygoui.ListState{KeepOffset: true}
	})

	mygoui.Column(c).Grow(1).Children(func() {
		widget.Table(c, p, listState, widget.TableOptions{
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
		})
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
