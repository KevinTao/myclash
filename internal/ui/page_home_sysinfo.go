package ui

import (
	mygoui "github.com/egoist/mygo/ui"
	ggcard "github.com/kevintao/goglass/components/card"
	ggseparator "github.com/kevintao/goglass/components/separator"
	ggsitecheck "github.com/kevintao/goglass/components/sitecheck"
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
	coreVer := info.CoreVersion
	if coreVer == "" {
		coreVer = "Mihomo"
	}
	face := siteCheckSkin(p)

	return homeCard(c, p, p.Purple,
		ggcard.Small(true),
		ggcard.Content(func() {
			mygoui.Column(c).Gap(5).Children(func() {
				homeInfoHeading(c, "系统信息", gt, nil)
				mygoui.Row(c).Gap(8).AlignItems(mygoui.Center).Children(func() {
					homeInfoField(c, "系统版本", info.OSVersion, gt, nil).Grow(3)
					ggseparator.New(c, ggseparator.Vertical(true), ggseparator.Length(26))
					homeInfoField(c, "内核版本", coreVer, gt, nil).Grow(2)
				})
				ggseparator.New(c)
				mygoui.Column(c).Gap(4).Children(func() {
					homeInfoCaption(c, "进程资源", gt)
					mygoui.Row(c).Gap(4).AlignItems(mygoui.Stretch).Children(func() {
						sysInfoMetricTile(c, cpuLabel, info.CPUText, face, gt)
						sysInfoMetricTile(c, gpuLabel, info.GPUText, face, gt)
						sysInfoMetricTile(c, memLabel, info.MemoryText, face, gt)
					})
				})
			})
		}),
	)
}

// sysInfoMetricTile 在中性站点卡片表面显示进程资源读数。
func sysInfoMetricTile(c *mygoui.Context, label, value string, face ggsitecheck.Option, gt ggtheme.Theme) {
	if value == "" {
		value = "—"
	}
	homeInfoTile(c, label+" · "+value, homeInfoNeutralStatus, face).Children(func() {
		homeInfoTileText(c, label, 600, gt.Foreground)
		homeInfoTileText(c, value, 500, gt.Foreground)
	})
}
