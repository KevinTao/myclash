package ui

import (
	mygoui "github.com/egoist/mygo/ui"
	ggcard "github.com/kevintao/goglass/components/card"
	ggseparator "github.com/kevintao/goglass/components/separator"
	ggtheme "github.com/kevintao/goglass/theme"

	"github.com/myclash/myclash/internal/app"
	"github.com/myclash/myclash/internal/ui/theme"
)

// homeSystemInfoCard 绘制「系统信息」卡片：当前程序 CPU、GPU 与内存占用、系统版本及内核版本。
func (s *Shell) homeSystemInfoCard(c *mygoui.Context, snap app.Snapshot, p theme.Palette) ggcard.Card {
	gt := ggtheme.Resolve(c)
	info := snap.SysInfo
	width, _ := c.Size()
	cpuLabel, gpuLabel, memLabel := "CPU 占用", "GPU 占用", "内存占用"
	if width < homeNarrowWidth {
		cpuLabel, gpuLabel, memLabel = "CPU", "GPU", "内存"
	}
	cpuText := info.CPUText
	if cpuText == "" {
		cpuText = "—"
	}
	gpuText := info.GPUText
	if gpuText == "" {
		gpuText = "—"
	}
	memText := info.MemoryText
	if memText == "" {
		memText = "—"
	}
	osVer := info.OSVersion
	if osVer == "" {
		osVer = "—"
	}
	coreVer := info.CoreVersion
	if coreVer == "" {
		coreVer = "Mihomo"
	}

	return homeCard(c, p, p.Purple,
		ggcard.Small(true),
		ggcard.Content(func() {
			mygoui.Column(c).Gap(7).Children(func() {
				homeInfoHeading(c, "系统信息", gt, nil)
				// 顶部三格：CPU、GPU 与内存实时占用。
				mygoui.Row(c).Gap(theme.SpaceS).Children(func() {
					sysInfoMetricTile(c, cpuLabel, cpuText, p.ChartDown, gt)
					sysInfoMetricTile(c, gpuLabel, gpuText, p.Green, gt)
					sysInfoMetricTile(c, memLabel, memText, p.Purple, gt)
				})
				ggseparator.New(c)
				// 底部键值行：系统版本与内核版本。
				mygoui.Column(c).Gap(3).Children(func() {
					sysInfoMetaRow(c, "系统版本", osVer, gt)
					sysInfoMetaRow(c, "内核版本", coreVer, gt)
				})
			})
		}),
	)
}

// sysInfoMetricTile 绘制单个资源占用指标卡片块（色点、标签与主数值）。
func sysInfoMetricTile(c *mygoui.Context, label, value string, accent mygoui.Color, gt ggtheme.Theme) {
	mygoui.Column(c).
		Grow(1).
		Basis(0).
		MinWidth(0).
		Padding(5, 5).
		Radius(10).
		Background(accent.Alpha(0.11)).
		Border(gt.Hairline, accent.Alpha(0.26)).
		Gap(2).
		Children(func() {
			mygoui.Row(c).Gap(6).AlignItems(mygoui.Center).Children(func() {
				mygoui.Box(c).Size(7, 7).Radius(4).Background(accent)
				mygoui.Text(c, label).
					FontSize(theme.TextMicro).
					FontWeight(500).
					TextColor(gt.MutedText).
					SingleLine()
			})
			mygoui.Text(c, value).
				FontSize(13.5).
				FontWeight(700).
				LetterSpacing(-0.2).
				TextColor(gt.Foreground).
				SingleLine().Tooltip(value)
		})
}

// sysInfoMetaRow 绘制单行版本键值信息。
func sysInfoMetaRow(c *mygoui.Context, label, value string, gt ggtheme.Theme) {
	mygoui.Row(c).AlignItems(mygoui.Center).Gap(theme.SpaceS).Children(func() {
		mygoui.Text(c, label).
			FontSize(theme.TextSmall).
			TextColor(gt.MutedText).
			SingleLine()
		mygoui.Text(c, value).
			FontSize(theme.TextSmall).
			FontWeight(500).
			TextColor(gt.Foreground).
			SingleLine().Grow(1).Shrink(1).MinWidth(0).
			TextAlign(mygoui.End).Tooltip(value)
	})
}
