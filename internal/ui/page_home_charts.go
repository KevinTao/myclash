package ui

import (
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	mygoui "github.com/egoist/mygo/ui"

	"github.com/myclash/myclash/internal/app"
	"github.com/myclash/myclash/internal/ui/icons"
	"github.com/myclash/myclash/internal/ui/theme"
	"github.com/myclash/myclash/internal/ui/widget"
	"github.com/myclash/myclash/locales"
)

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

// readonlyNote 返回自动组不能手动选节点的说明。
func readonlyNote(kind string) string {
	if kind == "auto" {
		return locales.HomeAutoGroupNote()
	}
	return locales.HomeAutoGroupPolicyNote()
}

// homeCharts 并排绘制实时网速与流量统计两张卡。
func (s *Shell) homeCharts(c *mygoui.Context, snap app.Snapshot, p theme.Palette) {
	mygoui.Row(c).Gap(theme.SpaceL).AlignItems(mygoui.Stretch).Children(func() {
		s.homeLiveCard(c, snap, p)
		s.homeVolumeCard(c, snap, p)
	})
}

// chartCardHead 绘制图表卡顶部：标题、副标题与右侧指标。
func chartCardHead(
	c *mygoui.Context, p theme.Palette, title, subtitle string, metrics func(),
) {
	mygoui.Row(c).Gap(14).AlignItems(mygoui.Start).Children(func() {
		mygoui.Column(c).Children(func() {
			mygoui.Text(c, title).
				FontSize(theme.TextRow).
				FontWeight(600).
				LetterSpacing(-0.13).
				TextColor(p.Text).
				SingleLine()
			mygoui.Text(c, subtitle).
				FontSize(theme.TextMicro).
				TextColor(p.TextFaint).
				SingleLine()
		})
		mygoui.Spacer(c)
		mygoui.Row(c).Gap(22).AlignItems(mygoui.Start).Children(metrics)
	})
}

// homeLiveCard 是实时网速卡：当前速率、60 秒折线与峰值/均值。
func (s *Shell) homeLiveCard(c *mygoui.Context, snap app.Snapshot, p theme.Palette) {
	tv := snap.Traffic
	downValue, downUnit := tv.DownValue, tv.DownUnit
	upValue, upUnit := tv.UpValue, tv.UpUnit
	if !tv.Ready {
		downValue, downUnit = "—", ""
		upValue, upUnit = "—", ""
	}

	card := widget.Card(c, p).
		Grow(1.15).
		Padding(14, theme.SpaceL, 10, theme.SpaceL).
		Gap(0)
	card.Children(func() {
		chartCardHead(c, p, locales.TrafficTitle(), locales.TrafficSubtitle(), func() {
			trafficMetric(c, p, locales.TrafficDown(), downValue, downUnit, p.ChartDown)
			trafficMetric(c, p, locales.TrafficUp(), upValue, upUnit, p.ChartUp)
		})
		widget.TrafficChart(c, p, widget.TrafficData{
			Down:       tv.DownHistory[:],
			Up:         tv.UpHistory[:],
			Count:      tv.Count,
			YMax:       tv.YMax,
			YLabels:    tv.YLabels,
			AxisLabels: trafficAxisLabels(),
			Summary: locales.TrafficChartSummary(
				trafficRateText(downValue, downUnit), trafficRateText(upValue, upUnit)),
		}, theme.ChartHeight, locales.TrafficWaiting())
		mygoui.Spacer(c)
		mygoui.Row(c).Gap(20).AlignItems(mygoui.Baseline).Wrap().
			Padding(8, 2, 0, 2).Children(func() {
			summaryItem(c, p, locales.HomePeakDown(), summaryText(tv.PeakDownText))
			summaryItem(c, p, locales.HomePeakUp(), summaryText(tv.PeakUpText))
			summaryItem(c, p, locales.HomeAvgDown(), summaryText(tv.AvgDownText))
			summaryItem(c, p, locales.HomeAvgUp(), summaryText(tv.AvgUpText))
		})
	})
}

// homeVolumeCard 是流量统计卡：本次总量、60 分钟柱状图与活动连接。
func (s *Shell) homeVolumeCard(c *mygoui.Context, snap app.Snapshot, p theme.Palette) {
	tv := snap.Traffic
	downValue, downUnit := tv.TotalDownValue, tv.TotalDownUnit
	upValue, upUnit := tv.TotalUpValue, tv.TotalUpUnit
	switch {
	case !tv.Ready:
		downValue, downUnit = "—", ""
		upValue, upUnit = "—", ""
	case downValue == "":
		// 老快照只有拼好的整串文本，退回整串显示。
		downValue = tv.TotalDownText
		upValue = tv.TotalUpText
	}
	active := strconv.Itoa(tv.Active)
	if !tv.Ready {
		active = "—"
	}

	card := widget.Card(c, p).
		Grow(1).
		Padding(14, theme.SpaceL, 10, theme.SpaceL).
		Gap(0)
	card.Children(func() {
		chartCardHead(c, p, locales.HomeVolumeTitle(), locales.HomeVolumeSubtitle(), func() {
			trafficMetric(c, p, locales.HomeSessionDown(), downValue, downUnit, p.ChartDown)
			trafficMetric(c, p, locales.HomeSessionUp(), upValue, upUnit, p.ChartUp)
		})
		widget.VolumeChart(c, p, widget.VolumeData{
			Down:       tv.MinuteDown[:],
			Up:         tv.MinuteUp[:],
			Count:      tv.MinuteCount,
			YMax:       tv.MinuteYMax,
			YLabels:    tv.MinuteYLabels,
			AxisLabels: volumeAxisLabels(),
			Summary:    locales.HomeVolumeChartSummary(),
		}, theme.ChartHeight, locales.HomeVolumeWaiting())
		mygoui.Spacer(c)
		volumeSummary(c, p, tv, active)
	})
}

// volumeSummary 绘制流量统计卡底部：活动连接数与单分钟峰值。
func volumeSummary(c *mygoui.Context, p theme.Palette, tv app.TrafficView, active string) {
	peak := summaryText(tv.MinutePeakText)
	if tv.MinutePeakText != "" && tv.MinutePeakText != "—" {
		peak += " " + locales.HomePerMinute()
	}
	mygoui.Row(c).Gap(20).AlignItems(mygoui.Baseline).Wrap().
		Padding(8, 2, 0, 2).Children(func() {
		mygoui.Text(c, active).
			FontSize(theme.TextSmall).
			FontWeight(600).
			TextColor(p.Text).
			SingleLine()
		mygoui.Text(c, locales.HomeActiveConnectionsSuffix()).
			FontSize(theme.TextSmall).
			TextColor(p.TextMuted).
			SingleLine()
		summaryItem(c, p, locales.HomeVolumePeak(), peak)
	})
}

// summaryItem 绘制摘要里的一项：说明用弱化色，数值用主文本色与半粗体。
func summaryItem(c *mygoui.Context, p theme.Palette, label, value string) {
	mygoui.Row(c).Gap(theme.SpaceXS).AlignItems(mygoui.Baseline).Children(func() {
		mygoui.Text(c, label).
			FontSize(theme.TextSmall).
			TextColor(p.TextMuted).
			SingleLine()
		mygoui.Text(c, value).
			FontSize(theme.TextSmall).
			FontWeight(600).
			TextColor(p.Text).
			SingleLine()
	})
}

// trafficRateText 把数值与单位拼成一句速率文本，单位为空时只留数值。
func trafficRateText(value, unit string) string {
	if unit == "" {
		return value
	}
	return value + " " + unit
}

// summaryText 在快照还没给出数值时退回破折号。
func summaryText(text string) string {
	if text == "" {
		return "—"
	}
	return text
}

// trafficMetric 绘制下载/上传的实时数值与单位。
func trafficMetric(
	c *mygoui.Context, p theme.Palette, label, value, unit string, color mygoui.Color,
) {
	mygoui.Column(c).AlignItems(mygoui.End).Children(func() {
		mygoui.Row(c).Gap(5).AlignItems(mygoui.Center).Children(func() {
			mygoui.Box(c).Size(7, 7).Radius(4).Background(color).
				Shadow(0, 0, 6, 0, color.Alpha(0.65))
			mygoui.Text(c, label).
				FontSize(theme.TextMicro).
				FontWeight(500).
				TextColor(p.TextMuted).
				SingleLine()
		})
		mygoui.Row(c).Gap(theme.SpaceHair).AlignItems(mygoui.Baseline).Children(func() {
			mygoui.Text(c, value).
				FontSize(theme.TextMetric).
				FontWeight(600).
				LetterSpacing(-0.6).
				TextColor(p.Text).
				SingleLine()
			mygoui.Text(c, unit).
				FontSize(theme.TextMicro).
				FontWeight(500).
				TextColor(p.TextMuted).
				SingleLine()
		})
	})
}

// trafficAxisLabels 返回实时网速图底部的时间刻度。
func trafficAxisLabels() [5]string {
	return [5]string{
		locales.TrafficSecondsAgo(60),
		locales.TrafficSecondsAgo(45),
		locales.TrafficSecondsAgo(30),
		locales.TrafficSecondsAgo(15),
		locales.TrafficNow(),
	}
}

// volumeAxisLabels 返回流量统计图底部的时间刻度。
func volumeAxisLabels() [5]string {
	return [5]string{
		locales.HomeMinutesAgo(60),
		locales.HomeMinutesAgo(45),
		locales.HomeMinutesAgo(30),
		locales.HomeMinutesAgo(15),
		locales.TrafficNow(),
	}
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

// groupGlyph 绘制组名开头的表情符号；组名没有符号时退回通用图标。
func groupGlyph(c *mygoui.Context, p theme.Palette, name string) {
	if glyph := leadingGlyph(name); glyph != "" {
		mygoui.Text(c, glyph).
			FontSize(theme.TextBody).
			TextColor(p.Text).
			SingleLine()
		return
	}
	mygoui.Icon(c, icons.Proxies).FontSize(13).TextColor(p.TextMuted)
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

// nodeDelayText 把延迟写成下拉菜单里的紧凑文本。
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

// delayValue 返回 Hero 环形中央的延迟文本。
func delayValue(delay int) string {
	if delay > 0 {
		return strconv.Itoa(delay)
	}
	return "—"
}

// delayFraction 把延迟换算成环形进度：越低越满。
func delayFraction(delay int) float32 {
	if delay <= 0 {
		return 0
	}
	return max(0.06, min(1, 1-float32(delay)/400))
}

// delayColor 按延迟等级返回环形颜色。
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

// homeEmpty 是无配置时的导入引导。
func (s *Shell) homeEmpty(c *mygoui.Context, snap app.Snapshot, p theme.Palette) {
	mygoui.Column(c).AlignItems(mygoui.Center).Padding(theme.SpaceS, 0).Children(func() {
		widget.EmptyState(c, p, icons.Sparkle, locales.HomeEmptyTitle(),
			locales.HomeEmptyBody(), 600, func() {
				if widget.SmallButton(c, p, icons.Link, locales.HomeImportUrl(), true).Clicked() {
					s.importDlg.Open = true
				}
				if widget.SmallButton(c, p, icons.File, locales.HomeImportFile(), false).Clicked() {
					s.pickAndImport()
				}
			})
	})
	if msg := statusText(snap.Home.Import); msg != "" {
		mygoui.Text(c, msg).FontSize(theme.TextBody).TextColor(p.RedText).AlignSelf(mygoui.Center)
	}
}

// coreBanner 在首页顶部提示内核失败，并给出重试入口。
func (s *Shell) coreBanner(c *mygoui.Context, snap app.Snapshot, p theme.Palette) {
	card := widget.Card(c, p).Padding(theme.SpaceM, theme.SpaceL).
		Background(p.RedSoft).Border(1, p.Red.Alpha(0.24))
	card.Children(func() {
		mygoui.Row(c).Gap(theme.SpaceM).AlignItems(mygoui.Start).Children(func() {
			mygoui.Box(c).Size(30, 30).Radius(9).Center().
				Background(p.Red.Alpha(0.16)).Children(func() {
				mygoui.Icon(c, icons.Warning).FontSize(16).TextColor(p.RedText)
			})
			mygoui.Column(c).Grow(1).Children(func() {
				mygoui.Text(c, locales.CoreFailedTitle()).
					FontSize(theme.TextRow).
					FontWeight(600).
					TextColor(p.RedText)
				mygoui.Text(c, locales.CoreFailedHint()).
					FontSize(theme.TextMicro).
					TextColor(p.TextMuted).
					Lines(0, 2)
				if snap.Run.FailureDetail != "" {
					mygoui.Text(c, snap.Run.FailureDetail).
						FontSize(theme.TextMicro).
						TextColor(p.RedText).
						Lines(0, 2)
				}
			})
			if widget.SmallButton(c, p, icons.Refresh, locales.CoreRetry(), false).Clicked() {
				s.app.Restore()
			}
		})
	})
}
