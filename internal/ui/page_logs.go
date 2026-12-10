package ui

import (
	"strings"

	mygoui "github.com/egoist/mygo/ui"
	gginput "github.com/kevintao/goglass/components/input"
	ggsegmented "github.com/kevintao/goglass/components/segmented"

	"github.com/myclash/myclash/internal/app"
	"github.com/myclash/myclash/internal/ui/icons"
	"github.com/myclash/myclash/internal/ui/theme"
	"github.com/myclash/myclash/internal/ui/widget"
	"github.com/myclash/myclash/locales"
)

// logLevelOption 描述日志级别分段按钮的键值与多语言标签映射。
type logLevelOption struct {
	level string
	label func() string
}

// logLevelOptions 列出全部、Debug、Info、Warning 与 Error 五档级别筛选项。
var logLevelOptions = []logLevelOption{
	{level: app.LogLevelAll, label: locales.LogsLevelAll},
	{level: app.LogLevelDebug, label: locales.LogsLevelDebug},
	{level: app.LogLevelInfo, label: locales.LogsLevelInfo},
	{level: app.LogLevelWarning, label: locales.LogsLevelWarning},
	{level: app.LogLevelError, label: locales.LogsLevelError},
}

// logsPage 渲染内核/应用实时日志页：来源切换、级别过滤、全文检索、流状态提示与虚拟化日志流。
func (s *Shell) logsPage(c *mygoui.Context, snap app.Snapshot, p theme.Palette) {
	s.pageShell(c, p, locales.LogsTitle(), func() {
		s.logsToolbarLeft(c, snap.Logs, p)
	}, func() {
		s.logsToolbarRight(c, snap.Logs, p)
	}, func() {
		s.logsBody(c, snap, p)
	})
}

// logsToolbarLeft 使用 goglass/segmented 渲染日志来源（内核/应用）与五档级别筛选分段控件。
func (s *Shell) logsToolbarLeft(c *mygoui.Context, vm app.LogsVM, p theme.Palette) {
	sourceIdx := 0
	if vm.Source == app.LogSourceApp {
		sourceIdx = 1
	}
	ggsegmented.New(c, sourceIdx, []ggsegmented.Item{
		{Label: locales.LogsSourceKernel()},
		{Label: locales.LogsSourceApp()},
	},
		ggsegmented.SM,
		segmentedSkin(p),
		ggsegmented.Name(locales.NavLogs()),
		ggsegmented.OnSelect(func(i int) {
			if i == 0 && sourceIdx != 0 {
				s.app.SetLogsSource(app.LogSourceKernel)
			} else if i == 1 && sourceIdx != 1 {
				s.app.SetLogsSource(app.LogSourceApp)
			}
		}),
	)

	activeLevel := vm.Level
	if activeLevel == "" {
		activeLevel = app.LogLevelInfo
	}
	levelIdx := 0
	levelItems := make([]ggsegmented.Item, len(logLevelOptions))
	for i, opt := range logLevelOptions {
		levelItems[i] = ggsegmented.Item{Label: opt.label()}
		if activeLevel == opt.level {
			levelIdx = i
		}
	}
	ggsegmented.New(c, levelIdx, levelItems,
		ggsegmented.SM,
		segmentedSkin(p),
		ggsegmented.Name(locales.LogsTitle()),
		ggsegmented.OnSelect(func(i int) {
			if i >= 0 && i < len(logLevelOptions) && i != levelIdx {
				s.app.SetLogsLevel(logLevelOptions[i].level)
			}
		}),
	)
}

// logsToolbarRight 渲染日志搜索框、暂停/继续、正倒序切换、清空与打开日志目录按钮。
func (s *Shell) logsToolbarRight(c *mygoui.Context, vm app.LogsVM, p theme.Palette) {
	query := mygoui.Local(c.Root(), "logs.query", func() string { return vm.Query })
	field := gginput.New(c, query,
		gginput.SM,
		inputSkin(p),
		gginput.Leading(icons.Search),
		gginput.Placeholder(locales.LogsSearchPlaceholder()),
		gginput.Clearable(true),
	).Width(168)
	if field.Changed() {
		s.app.SetLogsSearch(*query)
	}

	s.logsPauseButton(c, vm.Paused, p)
	s.logsOrderButton(c, vm.Descending, p)

	if widget.SmallButton(c, p, icons.Trash, locales.LogsClear(), false).Clicked() {
		s.app.ClearLogs()
	}
	if widget.SmallButton(c, p, icons.Folder, locales.LogsOpenDir(), false).Clicked() {
		_ = s.app.OpenLogDir()
	}
}

// logsPauseButton 渲染暂停或恢复流滚动的控制按钮。
func (s *Shell) logsPauseButton(c *mygoui.Context, paused bool, p theme.Palette) {
	label, icon := locales.LogsPause(), icons.Pause
	if paused {
		label, icon = locales.LogsResume(), icons.Play
	}
	if widget.SmallButton(c, p, icon, label, paused).Clicked() {
		s.app.SetLogsPaused(!paused)
	}
}

// logsOrderButton 渲染正序（最旧在上）与倒序（最新在上）的切换按钮。
func (s *Shell) logsOrderButton(c *mygoui.Context, desc bool, p theme.Palette) {
	label, icon := locales.LogsOrderAsc(), icons.ArrowUp
	if desc {
		label, icon = locales.LogsOrderDesc(), icons.ArrowDown
	}
	if widget.SmallButton(c, p, icon, label, false).Clicked() {
		s.app.SetLogsDescending(!desc)
	}
}

// logsBody 在内核未就绪且来源为内核日志时渲染空态，其余情况展示横幅提示与虚拟化日志表。
func (s *Shell) logsBody(c *mygoui.Context, snap app.Snapshot, p theme.Palette) {
	if snap.Logs.Source != app.LogSourceApp &&
		(!snap.Home.Profile.HasProfile || snap.Run.Phase != app.PhaseReady) {
		s.logsList.release()
		s.obsNotReadyEmpty(c, snap, p, icons.Logs, func() {
			s.app.SetLogsSource(app.LogSourceApp)
		})
		return
	}

	mygoui.Column(c).
		Fill().
		Padding(theme.SpaceM, theme.PagePaddingX, theme.PagePaddingBottom).
		Gap(theme.SpaceS).
		Translate(s.pageMotion.list(c), 0).
		Children(func() {
			if snap.Logs.Source != app.LogSourceApp &&
				(snap.Logs.StreamError != "" || snap.Logs.Reconnecting) {
				s.logsStreamBanner(c, snap.Logs, p)
			}
			if snap.Logs.DroppedErr > 0 {
				s.logsDroppedBanner(c, snap.Logs.DroppedErr, p)
			}
			s.logsListWrap(c, snap.Logs, p)
		})
}

// logsStreamBanner 在内核日志长连接断开或重连中时展示错误提示与手动重连按钮。
func (s *Shell) logsStreamBanner(c *mygoui.Context, vm app.LogsVM, p theme.Palette) {
	msg := vm.StreamError
	if msg == "" {
		msg = locales.LogsReconnecting()
	} else if vm.Reconnecting {
		msg = msg + " · " + locales.LogsReconnecting()
	}
	mygoui.Row(c).
		Padding(theme.SpaceS, theme.SpaceM).
		Radius(theme.RadiusRow).
		Gap(theme.SpaceS).
		AlignItems(mygoui.Center).
		Background(p.RedSoft).
		Children(func() {
			mygoui.Icon(c, icons.Warning).FontSize(14).TextColor(p.RedText)
			mygoui.Text(c, msg).FontSize(theme.TextSmall).TextColor(p.RedText).Grow(1).SingleLine()
			if widget.SmallButton(c, p, icons.Refresh, locales.LogsReconnect(), false).Clicked() {
				s.app.ReconnectCoreLogs()
			}
		})
}

// logsDroppedBanner 在错误风暴淘汰了最早 error 条目后展示降级警告横幅。
func (s *Shell) logsDroppedBanner(c *mygoui.Context, dropped int, p theme.Palette) {
	mygoui.Row(c).
		Padding(theme.SpaceS, theme.SpaceM).
		Radius(theme.RadiusRow).
		Gap(theme.SpaceS).
		AlignItems(mygoui.Center).
		Background(p.OrangeSoft).
		Children(func() {
			mygoui.Icon(c, icons.Warning).FontSize(14).TextColor(p.OrangeText)
			mygoui.Text(c, locales.LogsDroppedErrorsWarning(dropped)).
				FontSize(theme.TextSmall).
				TextColor(p.OrangeText).
				Grow(1).
				SingleLine()
		})
}

// logsListWrap 渲染带空表占位与序列键锚定的虚拟化等宽日志列表。
func (s *Shell) logsListWrap(c *mygoui.Context, vm app.LogsVM, p theme.Palette) {
	if len(vm.Entries) == 0 {
		s.logsList.release()
		title, body := logsEmptyCopy(vm.Query)
		mygoui.Column(c).Grow(1).Center().Children(func() {
			widget.EmptyState(c, p, icons.Logs, title, body, 420, nil)
		})
		return
	}

	listState := &s.logsList
	listState.FollowEnd = !vm.Paused && !vm.Descending
	listState.KeepOffset = vm.Paused || vm.Descending

	mygoui.Column(c).Grow(1).Children(func() {
		options := widget.ListOptions{
			Rows:        len(vm.Entries),
			AccessLabel: locales.LogsTitle(),
			Key: func(row int) any {
				if row < 0 || row >= len(vm.Entries) {
					return row
				}
				return vm.Entries[row].Seq
			},
			Label: func(row int) string {
				if row < 0 || row >= len(vm.Entries) {
					return ""
				}
				return vm.Entries[row].Message
			},
			Row: func(row int) {
				if row < 0 || row >= len(vm.Entries) {
					return
				}
				logEntryRow(c, p, vm.Entries[row], row)
			},
		}
		widget.List(c, p, listState.restore(options.Rows, options.Key), options)
	})
}

// logEntryRow 绘制固定行高的单条日志，保证 5,000 行滚动与首屏渲染高帧率稳定。
func logEntryRow(c *mygoui.Context, p theme.Palette, item app.LogEntryVM, rowIdx int) {
	row := mygoui.Row(c).
		Height(28).
		Padding(0, theme.TablePaddingX).
		Gap(theme.SpaceS).
		AlignItems(mygoui.Center).
		Clip()
	if rowIdx > 0 {
		row.Draw(func(pt *mygoui.Painter, r mygoui.Rect) {
			pt.Line(r.X, r.Y+0.5, r.X+r.W, r.Y+0.5, 1, p.Separator)
		})
	}
	fg, bg := logLevelPalette(p, item.Level)
	row.Children(func() {
		mygoui.Box(c).Width(74).Children(func() {
			mygoui.Text(c, firstOrDash(item.Time)).
				Font(theme.FontMono).
				FontSize(theme.TextMicro).
				TextColor(p.TextFaint).
				SingleLine()
		})
		mygoui.Row(c).
			Width(64).
			Height(18).
			Radius(theme.RadiusButton).
			Background(bg).
			Center().
			Children(func() {
				mygoui.Text(c, strings.ToUpper(logLevelShort(item.Level))).
					Font(theme.FontMono).
					FontSize(theme.TextEyebrow).
					FontWeight(600).
					TextColor(fg).
					SingleLine()
			})
		mygoui.Text(c, item.Message).
			Font(theme.FontMono).
			FontSize(theme.TextSmall).
			TextColor(p.Text).
			SingleLine().
			Grow(1)
	})
}

// logsEmptyCopy 根据检索关键词是否为空返回匹配为空或暂无日志的文案。
func logsEmptyCopy(query string) (string, string) {
	if query != "" {
		return locales.LogsEmptyMatchTitle(), locales.LogsEmptyMatchBody()
	}
	return locales.LogsEmptyTitle(), locales.LogsEmptyBody()
}

// logLevelShort 返回对齐等宽徽标的四字级别短标签。
func logLevelShort(level string) string {
	switch level {
	case app.LogLevelDebug:
		return "DEBUG"
	case app.LogLevelWarning:
		return "WARN"
	case app.LogLevelError:
		return "ERROR"
	default:
		return "INFO"
	}
}

// logLevelPalette 为四档日志级别返回前景色与柔和底色搭配。
func logLevelPalette(p theme.Palette, level string) (mygoui.Color, mygoui.Color) {
	switch level {
	case app.LogLevelDebug:
		return p.TextMuted, p.Fill
	case app.LogLevelWarning:
		return p.OrangeText, p.OrangeSoft
	case app.LogLevelError:
		return p.RedText, p.RedSoft
	default:
		return p.AccentInk, p.AccentSoft
	}
}
