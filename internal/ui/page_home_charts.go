package ui

import (
	"fmt"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	mygoui "github.com/egoist/mygo/ui"
	ggbadge "github.com/kevintao/goglass/badge"
	ggbarchart "github.com/kevintao/goglass/barchart"
	ggbutton "github.com/kevintao/goglass/button"
	ggcard "github.com/kevintao/goglass/card"
	gglinechart "github.com/kevintao/goglass/linechart"
	ggseparator "github.com/kevintao/goglass/separator"
	ggtheme "github.com/kevintao/goglass/theme"

	"github.com/myclash/myclash/internal/app"
	"github.com/myclash/myclash/internal/ui/icons"
	"github.com/myclash/myclash/internal/ui/theme"
	"github.com/myclash/myclash/locales"
)

// homeTrafficCard 绘制左下「实时流量」卡片：下载/上传速率指标与 goglass LineChart 折线面积图。
func (s *Shell) homeTrafficCard(c *mygoui.Context, snap app.Snapshot, p theme.Palette) ggcard.Card {
	gt := ggtheme.Resolve(c)
	tv := snap.Traffic
	downValue, downUnit := tv.DownValue, tv.DownUnit
	upValue, upUnit := tv.UpValue, tv.UpUnit
	if !tv.Ready {
		downValue, downUnit = "—", ""
		upValue, upUnit = "—", ""
	}

	var series []gglinechart.Series
	var labels []string
	if tv.Ready && tv.Count > 0 {
		n := min(tv.Count, len(tv.DownHistory))
		series = []gglinechart.Series{
			{Name: locales.TrafficDown(), Data: tv.DownHistory[:n], Color: p.ChartDown},
			{Name: locales.TrafficUp(), Data: tv.UpHistory[:n], Color: p.ChartUp},
		}
		labels = trafficChartLabels(n)
	}

	return homeCard(c, p, p.ChartDown,
		ggcard.Title(locales.TrafficTitle()),
		ggcard.Content(func() {
			mygoui.Column(c).Gap(10).Children(func() {
				mygoui.Row(c).Gap(24).AlignItems(mygoui.Center).Children(func() {
					homeSpeedMetric(c, icons.ArrowDown, locales.TrafficDown(),
						trafficRateText(downValue, downUnit), p.ChartDown, gt)
					homeSpeedMetric(c, icons.ArrowUp, locales.TrafficUp(),
						trafficRateText(upValue, upUnit), p.ChartUp, gt)
				})
				gglinechart.New(c, series,
					gglinechart.Frameless(true),
					gglinechart.Height(150),
					gglinechart.Small(true),
					gglinechart.Smooth(true),
					gglinechart.AreaFill(true),
					gglinechart.AreaGradient(true),
					gglinechart.AreaOpacity(0.28),
					gglinechart.ShowPoints(false),
					gglinechart.ShowLegend(false),
					gglinechart.LineWidth(2),
					gglinechart.YTicks(4),
					gglinechart.YMin(0),
					gglinechart.YLabelFormatter(formatTrafficRateAxis),
					gglinechart.Labels(labels),
					gglinechart.Animated(false),
					gglinechart.EmptyText(locales.TrafficWaiting()),
					gglinechart.Name(locales.TrafficTitle()),
				)
			})
		}),
	)
}

// homeSpeedMetric 绘制下载或上传的图标块、标题与实时速率。
func homeSpeedMetric(
	c *mygoui.Context, svg *mygoui.SVG, label, rate string, accent mygoui.Color, gt ggtheme.Theme,
) {
	mygoui.Row(c).Gap(10).AlignItems(mygoui.Center).Children(func() {
		mygoui.Box(c).
			Size(34, 34).
			Radius(9).
			Center().
			Background(accent.Alpha(0.20)).
			Border(1, accent.Alpha(0.38)).
			Children(func() {
				mygoui.Icon(c, svg).Size(16, 16).TextColor(accent)
			})
		mygoui.Column(c).Gap(1).Children(func() {
			mygoui.Text(c, label).
				FontSize(theme.TextMicro).
				TextColor(gt.MutedText).
				SingleLine()
			mygoui.Text(c, rate).
				FontSize(17).
				FontWeight(600).
				TextColor(gt.Foreground).
				SingleLine()
		})
	})
}

// trafficChartLabels 为实时流量折线图生成横轴刻度标签。
func trafficChartLabels(n int) []string {
	labels := make([]string, n)
	for i := 0; i < n; i++ {
		ago := n - 1 - i
		if ago == 0 {
			labels[i] = locales.TrafficNow()
		} else {
			labels[i] = locales.TrafficSecondsAgo(ago)
		}
	}
	return labels
}

// formatTrafficRateAxis 把字节/秒格式化为折线图纵轴刻度文本。
func formatTrafficRateAxis(v float64) string {
	if v <= 0 {
		return "0 MB/s"
	}
	switch {
	case v >= 1024*1024:
		return fmt.Sprintf("%.0f MB/s", v/(1024*1024))
	case v >= 1024:
		return fmt.Sprintf("%.0f KB/s", v/1024)
	default:
		return fmt.Sprintf("%.0f B/s", v)
	}
}

// homeVolumeCard 绘制「流量统计」卡片：本次下载/上传总量、60 分钟堆叠柱状图（goglass/barchart）
// 以及活动连接数与单分钟峰值摘要。
func (s *Shell) homeVolumeCard(c *mygoui.Context, snap app.Snapshot, p theme.Palette) ggcard.Card {
	gt := ggtheme.Resolve(c)
	tv := snap.Traffic
	downValue, downUnit := tv.TotalDownValue, tv.TotalDownUnit
	upValue, upUnit := tv.TotalUpValue, tv.TotalUpUnit
	switch {
	case !tv.Ready:
		downValue, downUnit = "—", ""
		upValue, upUnit = "—", ""
	case downValue == "":
		downValue = tv.TotalDownText
		upValue = tv.TotalUpText
	}
	activeText := "—"
	if tv.Ready {
		activeText = strconv.Itoa(tv.Active)
	}
	peakText := "—"
	if tv.MinutePeakText != "" && tv.MinutePeakText != "—" {
		peakText = tv.MinutePeakText + " " + locales.HomePerMinute()
	}

	var series []ggbarchart.Series
	var categories []string
	if tv.Ready && tv.MinuteCount > 0 {
		n := min(tv.MinuteCount, len(tv.MinuteDown))
		series = []ggbarchart.Series{
			{Name: locales.HomeSessionDown(), Values: tv.MinuteDown[:n], Color: p.ChartDown},
			{Name: locales.HomeSessionUp(), Values: tv.MinuteUp[:n], Color: p.ChartUp},
		}
		categories = volumeChartCategories(n)
	}

	return homeCard(c, p, p.Purple,
		ggcard.Title(locales.HomeVolumeTitle()),
		ggcard.Description(locales.HomeVolumeSubtitle()),
		ggcard.Action(func() {
			mygoui.Row(c).Gap(20).AlignItems(mygoui.Center).Wrap().Children(func() {
				homeVolumeMetric(c, locales.HomeSessionDown(),
					trafficRateText(downValue, downUnit), p.ChartDown, gt)
				homeVolumeMetric(c, locales.HomeSessionUp(),
					trafficRateText(upValue, upUnit), p.ChartUp, gt)
			})
		}),
		ggcard.Content(func() {
			mygoui.Column(c).Gap(10).Children(func() {
				ggbarchart.New(c, series,
					ggbarchart.Frameless(true),
					barchartSkin(p),
					ggbarchart.BarMode(ggbarchart.Stacked),
					ggbarchart.Height(150),
					ggbarchart.Small(true),
					ggbarchart.BarRadius(3),
					ggbarchart.CategoryGap(0.24),
					ggbarchart.ShowLegend(false),
					ggbarchart.Ticks(4),
					ggbarchart.ValueMin(0),
					ggbarchart.ValueFormatter(formatTrafficVolumeAxis),
					ggbarchart.Categories(categories),
					ggbarchart.Animated(false),
					ggbarchart.EmptyText(locales.HomeVolumeWaiting()),
					ggbarchart.Name(locales.HomeVolumeChartSummary()),
				)
				ggseparator.New(c)
				mygoui.Row(c).Gap(18).AlignItems(mygoui.Center).Wrap().Children(func() {
					mygoui.Row(c).Gap(6).AlignItems(mygoui.Baseline).Children(func() {
						mygoui.Text(c, activeText).
							FontSize(theme.TextBody).
							FontWeight(600).
							TextColor(gt.Foreground).
							SingleLine()
						mygoui.Text(c, locales.HomeActiveConnectionsSuffix()).
							FontSize(theme.TextSmall).
							TextColor(gt.MutedText).
							SingleLine()
					})
					mygoui.Row(c).Gap(6).AlignItems(mygoui.Baseline).Children(func() {
						mygoui.Text(c, locales.HomeVolumePeak()).
							FontSize(theme.TextSmall).
							TextColor(gt.MutedText).
							SingleLine()
						mygoui.Text(c, peakText).
							FontSize(theme.TextBody).
							FontWeight(600).
							TextColor(gt.Foreground).
							SingleLine()
					})
				})
			})
		}),
	)
}

// homeVolumeMetric 绘制流量统计卡片右上角的本次下载/上传总量指标。
func homeVolumeMetric(
	c *mygoui.Context, label, total string, accent mygoui.Color, gt ggtheme.Theme,
) {
	mygoui.Row(c).Gap(8).AlignItems(mygoui.Center).Children(func() {
		mygoui.Box(c).Size(8, 8).Radius(4).Background(accent).
			Shadow(0, 0, 6, 0, accent.Alpha(0.55))
		mygoui.Text(c, label).
			FontSize(theme.TextMicro).
			TextColor(gt.MutedText).
			SingleLine()
		mygoui.Text(c, total).
			FontSize(theme.TextRow).
			FontWeight(600).
			TextColor(gt.Foreground).
			SingleLine()
	})
}

// volumeChartCategories 为 60 分钟柱状图生成横轴分类标签。
func volumeChartCategories(n int) []string {
	cats := make([]string, n)
	for i := 0; i < n; i++ {
		ago := n - 1 - i
		if ago == 0 {
			cats[i] = locales.TrafficNow()
		} else {
			cats[i] = locales.HomeMinutesAgo(ago)
		}
	}
	return cats
}

// formatTrafficVolumeAxis 把字节数格式化为柱状图纵轴刻度文本。
func formatTrafficVolumeAxis(v float64) string {
	if v <= 0 {
		return "0 B"
	}
	switch {
	case v >= 1024*1024*1024:
		return fmt.Sprintf("%.1f GB", v/(1024*1024*1024))
	case v >= 1024*1024:
		return fmt.Sprintf("%.0f MB", v/(1024*1024))
	case v >= 1024:
		return fmt.Sprintf("%.0f KB", v/1024)
	default:
		return fmt.Sprintf("%.0f B", v)
	}
}

// homeNetDiagCard 绘制右下「网络诊断」卡片：公网出口 IP、归属地与站点连通性列表。
func (s *Shell) homeNetDiagCard(c *mygoui.Context, snap app.Snapshot, p theme.Palette) ggcard.Card {
	gt := ggtheme.Resolve(c)
	diag := snap.NetDiag

	return homeCard(c, p, p.Green,
		ggcard.Title("网络诊断"),
		ggcard.Action(func() {
			if ggbutton.New(c, "重新检测", ggbutton.Outline, ggbutton.SM,
				buttonSkin(p),
				ggbutton.Leading(icons.Refresh),
				ggbutton.Loading(diag.Running),
			).Clicked() {
				s.app.StartNetDiag()
			}
		}),
		ggcard.Content(func() {
			mygoui.Column(c).Gap(12).Children(func() {
				// 公网出口 IP 与归属地。
				mygoui.Row(c).Gap(16).AlignItems(mygoui.Start).Children(func() {
					mygoui.Column(c).Grow(1).Gap(3).Children(func() {
						mygoui.Text(c, "公网出口 IP").
							FontSize(theme.TextMicro).
							TextColor(gt.MutedText).
							SingleLine()
						mygoui.Row(c).Gap(6).AlignItems(mygoui.Center).Children(func() {
							ipText := diag.PublicIP
							if ipText == "" {
								ipText = "—"
							}
							mygoui.Text(c, ipText).
								FontSize(15).
								FontWeight(600).
								TextColor(gt.Foreground).
								SingleLine()
							if diag.PublicIP != "" {
								if ggbutton.New(c, "", ggbutton.Ghost, ggbutton.IconXS,
									ggbutton.Leading(icons.Clipboard),
									ggbutton.Name("复制公网 IP"),
									ggbutton.Tooltip("复制公网 IP"),
								).Clicked() {
									logUIFailure("复制公网 IP 失败", s.app.CopyText(diag.PublicIP))
								}
							}
						})
					})
					mygoui.Column(c).Gap(3).AlignItems(mygoui.Start).Children(func() {
						mygoui.Text(c, "归属地").
							FontSize(theme.TextMicro).
							TextColor(gt.MutedText).
							SingleLine()
						locText := diag.Location
						if locText == "" {
							locText = "—"
						}
						mygoui.Text(c, locText).
							FontSize(15).
							FontWeight(600).
							TextColor(gt.Foreground).
							SingleLine()
					})
				})

				ggseparator.New(c)

				// 站点连通性标题与列表。
				mygoui.Column(c).Gap(6).Children(func() {
					mygoui.Row(c).AlignItems(mygoui.Center).Gap(8).Children(func() {
						mygoui.Text(c, "站点连通性").
							FontSize(theme.TextSmall).
							FontWeight(500).
							TextColor(gt.MutedText).
							SingleLine()
						mygoui.Spacer(c)
						checked := "未检测"
						if diag.Running {
							checked = "检测中…"
						} else if diag.CheckedAt != "" {
							checked = diag.CheckedAt + " 检测"
						}
						mygoui.Text(c, checked).
							FontSize(theme.TextMicro).
							TextColor(gt.MutedText).
							SingleLine()
					})
					for _, site := range diag.Sites {
						homeNetDiagSiteRow(c, site, p, gt)
					}
				})
			})
		}),
	)
}

// homeNetDiagSiteRow 绘制单个站点的名称、状态徽标与延迟。
func homeNetDiagSiteRow(c *mygoui.Context, site app.NetDiagSite, p theme.Palette, gt ggtheme.Theme) {
	mygoui.Row(c).AlignItems(mygoui.Center).Gap(8).Padding(2, 0).Children(func() {
		mygoui.Text(c, site.Name).
			FontSize(theme.TextBody).
			FontWeight(500).
			TextColor(gt.Foreground).
			SingleLine().
			Grow(1)

		switch site.Status {
		case app.NetDiagReachable:
			ggbadge.New(c, "可达", ggbadge.Success, ggbadge.SM, badgeSkin(p), ggbadge.Leading(icons.Check))
		case app.NetDiagTimeout:
			ggbadge.New(c, "超时", ggbadge.Warning, ggbadge.SM, badgeSkin(p), ggbadge.Leading(icons.Warning))
		case app.NetDiagChecking:
			ggbadge.New(c, "检测中", ggbadge.Secondary, ggbadge.SM, badgeSkin(p))
		default:
			ggbadge.New(c, "未检测", ggbadge.Outline, ggbadge.SM, badgeSkin(p))
		}

		delayText := "—"
		if site.Status == app.NetDiagReachable && site.DelayMs > 0 {
			delayText = fmt.Sprintf("%d ms", site.DelayMs)
		}
		mygoui.Text(c, delayText).
			FontSize(theme.TextSmall).
			FontWeight(500).
			TextColor(gt.MutedText).
			SingleLine().
			Width(56).
			TextAlign(mygoui.End)
	})
}

// homeNodeChoose 把节点下拉里的新选择提交给内核；自动组由内核选节点，不提交。
func (s *Shell) homeNodeChoose(group app.GroupView, readonly bool, node string) {
	if readonly || node == "" || node == group.Now {
		return
	}
	if s.homePendingGroup == group.Name && s.homePendingNode == node {
		return
	}
	s.homePendingGroup, s.homePendingNode = group.Name, node
	s.app.SelectProxy(group.Name, node)
}

// homeNodeName 返回节点字段当前显示的节点：优先用等待内核确认的选择。
func (s *Shell) homeNodeName(group app.GroupView) string {
	if s.homePendingNode != "" && s.homePendingGroup == group.Name {
		if group.Now != s.homePendingNode {
			return s.homePendingNode
		}
		s.homePendingGroup, s.homePendingNode = "", ""
	}
	return group.Now
}

// trafficRateText 把数值与单位拼成一句速率文本，单位为空时只留数值。
func trafficRateText(value, unit string) string {
	if unit == "" {
		return value
	}
	return value + " " + unit
}

// groupKind 把内核的组类型映射为展示分类，并说明是否只读。
func groupKind(kernelType string) (kind string, readonly bool) {
	switch strings.ToLower(kernelType) {
	case "urltest":
		return "auto", true
	case "fallback":
		return "fallback", true
	case "loadbalance":
		return "balance", true
	case "relay":
		return "relay", true
	default:
		return "manual", false
	}
}

// groupKindText 返回组类型分类的展示名。
func groupKindText(kind string) string {
	switch kind {
	case "auto":
		return locales.HomeGroupAuto()
	case "fallback":
		return locales.HomeGroupFallback()
	case "balance":
		return locales.HomeGroupBalance()
	case "relay":
		return locales.ProxiesGroupRelay()
	default:
		return locales.HomeGroupManual()
	}
}

// groupBadge 返回分类徽标的文字与配色。
func groupBadge(kind string, p theme.Palette) (text string, fg, bg mygoui.Color) {
	text = groupKindText(kind)
	switch kind {
	case "auto":
		return text, p.AccentInk, p.AccentSoft
	case "fallback":
		return text, p.OrangeText, p.OrangeSoft
	case "balance":
		return text, p.PurpleText, p.PurpleSoft
	case "relay":
		return text, p.Blue, p.Fill
	default:
		return text, p.AccentInk, p.AccentSoft
	}
}

// leadingGlyph 返回名字开头的非字母符号（国旗、表情），没有时返回空串。
func leadingGlyph(name string) string {
	r, size := utf8.DecodeRuneInString(name)
	if r == utf8.RuneError || size == 0 ||
		unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.IsSpace(r) || unicode.IsPunct(r) {
		return ""
	}
	glyph := name[:size]
	if strings.HasPrefix(name[size:], "\uFE0F") {
		glyph += "\uFE0F"
	}
	return glyph
}

// nodeDelay 返回节点最近一次延迟（毫秒）；找不到节点时为 0。
func nodeDelay(group app.GroupView, name string) int {
	for _, n := range group.Nodes {
		if n.Name == name {
			return n.Delay
		}
	}
	return 0
}

// nodeAvailable 返回节点最近一次检查是否可用。
func nodeAvailable(group app.GroupView, name string) bool {
	for _, n := range group.Nodes {
		if n.Name == name {
			return n.Available
		}
	}
	return false
}

// nodeGroupType 返回节点作为策略组嵌套在组里时的类型；普通节点返回空串。
func nodeGroupType(group app.GroupView, name string) string {
	for _, n := range group.Nodes {
		if n.Name == name {
			return n.GroupType
		}
	}
	return ""
}

// nodeDelayText 把延迟写成紧凑文本。
//
// 嵌套的策略组没有自己的延迟记录，未测时显示破折号而不是「超时」。
func nodeDelayText(delay int, available bool, groupType string) string {
	switch {
	case delay > 0:
		return locales.HomeDelayMs(delay)
	case groupType != "":
		return "—"
	case !available:
		return locales.HomeDelayTimeout()
	default:
		return "—"
	}
}

// delayColor 按延迟等级返回颜色。
func delayColor(delay int, p theme.Palette) mygoui.Color {
	switch {
	case delay <= 0:
		return p.TextFaint
	case delay <= 150:
		return p.Green
	case delay <= 300:
		return p.Orange
	default:
		return p.Red
	}
}
