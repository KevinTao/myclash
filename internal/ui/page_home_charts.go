package ui

import (
	"fmt"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	mygoui "github.com/egoist/mygo/ui"
	ggbarchart "github.com/kevintao/goglass/components/barchart"
	ggcard "github.com/kevintao/goglass/components/card"
	gglinechart "github.com/kevintao/goglass/components/linechart"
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

// homeVolumeCard 绘制停靠在窗口底部的 60 分钟流量柱状图。
func (s *Shell) homeVolumeCard(c *mygoui.Context, snap app.Snapshot, p theme.Palette) ggcard.Card {
	tv := snap.Traffic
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

	return homeCard(c, p, p.Purple, ggcard.Small(true), ggcard.Content(func() {
		mygoui.Column(c).Gap(6).Children(func() {
			homeVolumeHeading(c, tv, p)
			ggbarchart.New(c, series,
				ggbarchart.Frameless(true),
				barchartSkin(p),
				ggbarchart.BarMode(ggbarchart.Stacked),
				ggbarchart.Height(72),
				ggbarchart.Small(true),
				ggbarchart.BarRadius(2),
				ggbarchart.CategoryGap(0.24),
				ggbarchart.ShowLegend(false),
				ggbarchart.Ticks(3),
				ggbarchart.ValueMin(0),
				ggbarchart.ValueFormatter(formatTrafficVolumeAxis),
				ggbarchart.Categories(categories),
				ggbarchart.CategoryFormatter(func(index int, text string) string {
					return volumeChartTick(index, len(categories), text)
				}),
				ggbarchart.TooltipFormatter(func(_ int, text string, _ []ggbarchart.TooltipItem) string {
					return text
				}),
				ggbarchart.Animated(false),
				ggbarchart.EmptyText(locales.HomeVolumeWaiting()),
				ggbarchart.Name(locales.HomeVolumeChartSummary()),
			)
		})
	}))
}

// volumeChartTick 只标注当前时刻、每 15 分钟的刻度及间隔足够的起始刻度。
func volumeChartTick(index, count int, text string) string {
	if age := count - 1 - index; age%15 == 0 || index == 0 && age%15 >= 5 {
		return text
	}
	return ""
}

// homeVolumeHeading 在图表标题旁集中显示本次总量、活动连接和单分钟峰值。
func homeVolumeHeading(c *mygoui.Context, tv app.TrafficView, p theme.Palette) {
	gt := ggtheme.Resolve(c)
	down, up, active, peak := "—", "—", "—", "—"
	if tv.Ready {
		down = trafficRateText(tv.TotalDownValue, tv.TotalDownUnit)
		up = trafficRateText(tv.TotalUpValue, tv.TotalUpUnit)
		if tv.TotalDownValue == "" {
			down, up = tv.TotalDownText, tv.TotalUpText
		}
		active = strconv.Itoa(tv.Active)
		if tv.MinutePeakText != "" && tv.MinutePeakText != "—" {
			peak = tv.MinutePeakText + " " + locales.HomePerMinute()
		}
	}

	w, _ := c.Size()
	mygoui.Row(c).Gap(10).AlignItems(mygoui.Center).Children(func() {
		mygoui.Text(c, locales.HomeVolumeTitle()).FontSize(theme.TextRow).
			FontWeight(600).TextColor(gt.Foreground).SingleLine().
			Tooltip(locales.HomeVolumeSubtitle())
		if w >= 900 {
			mygoui.Text(c, locales.HomeVolumeSubtitle()).FontSize(theme.TextMicro).
				TextColor(gt.MutedText).SingleLine()
		}
		mygoui.Spacer(c)
		homeVolumeMetric(c, locales.HomeSessionDown(), down, p.ChartDown, gt)
		homeVolumeMetric(c, locales.HomeSessionUp(), up, p.ChartUp, gt)
		mygoui.Row(c).Gap(4).AlignItems(mygoui.Baseline).Children(func() {
			mygoui.Text(c, active).FontSize(theme.TextSmall).
				FontWeight(600).TextColor(gt.Foreground).SingleLine()
			mygoui.Text(c, locales.HomeActiveConnectionsSuffix()).FontSize(theme.TextMicro).
				TextColor(gt.MutedText).SingleLine()
		})
		homeVolumeMetric(c, locales.HomeVolumePeak(), peak, mygoui.Transparent, gt)
	})
}

// homeVolumeMetric 绘制单项流量总量或峰值。
func homeVolumeMetric(
	c *mygoui.Context, label, total string, accent mygoui.Color, gt ggtheme.Theme,
) {
	mygoui.Row(c).Gap(5).AlignItems(mygoui.Center).Children(func() {
		if accent.A != 0 {
			mygoui.Box(c).Size(6, 6).Radius(3).Background(accent)
		}
		mygoui.Text(c, label).FontSize(theme.TextMicro).TextColor(gt.MutedText).SingleLine()
		mygoui.Text(c, total).FontSize(theme.TextSmall).
			FontWeight(600).TextColor(gt.Foreground).SingleLine()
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

// homeNodeChoose 把节点下拉里的新选择提交给内核；自动组由内核选节点，不提交。
func (s *Shell) homeNodeChoose(group app.GroupView, readonly bool, node string) {
	if readonly || node == "" {
		return
	}
	if node == s.homeNodeName(group) {
		return
	}
	if seq := s.app.SelectProxyRequest(group.Name, node); seq != 0 {
		s.homePendingGroup, s.homePendingNode, s.homePendingSeq = group.Name, node, seq
	}
}

// homeNodeName 返回节点字段当前显示的节点：优先用等待内核确认的选择。
func (s *Shell) homeNodeName(group app.GroupView) string {
	if s.homePendingNode != "" && s.homePendingGroup == group.Name {
		return s.homePendingNode
	}
	return group.Now
}

// syncHomeNodeSelection 清理已经终止或被取代的本地预览。
func (s *Shell) syncHomeNodeSelection(selection app.ProxySelectionView) {
	if s.homePendingSeq != 0 && (selection.Seq > s.homePendingSeq ||
		selection.Seq == s.homePendingSeq && !selection.Pending) {
		s.clearHomeNodeSelection()
	}
}

// clearHomeNodeSelection discards a local preview without changing the selected proxy.
func (s *Shell) clearHomeNodeSelection() {
	s.homePendingGroup, s.homePendingNode, s.homePendingSeq = "", "", 0
}

// earthNodePreview 只在首页预览当页当前策略组的未确认选择。
func (s *Shell) earthNodePreview(onHome bool) string {
	if onHome && s.homePendingGroup == s.homeGroup {
		return s.homePendingNode
	}
	return ""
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
