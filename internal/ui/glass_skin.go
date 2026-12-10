package ui

import (
	"github.com/egoist/mygo/plugins/glass"
	mygoui "github.com/egoist/mygo/ui"
	ggalert "github.com/kevintao/goglass/components/alert"
	ggbadge "github.com/kevintao/goglass/components/badge"
	ggbarchart "github.com/kevintao/goglass/components/barchart"
	ggbutton "github.com/kevintao/goglass/components/button"
	ggcard "github.com/kevintao/goglass/components/card"
	ggcheckbox "github.com/kevintao/goglass/components/checkbox"
	ggdropdown "github.com/kevintao/goglass/components/dropdown"
	ggempty "github.com/kevintao/goglass/components/empty"
	gggauge "github.com/kevintao/goglass/components/gauge"
	gginput "github.com/kevintao/goglass/components/input"
	gglistbox "github.com/kevintao/goglass/components/listbox"
	ggpopup "github.com/kevintao/goglass/components/popup"
	ggprogress "github.com/kevintao/goglass/components/progress"
	ggroute "github.com/kevintao/goglass/components/route"
	ggsegmented "github.com/kevintao/goglass/components/segmented"
	ggsidebar "github.com/kevintao/goglass/components/sidebar"
	ggsitecheck "github.com/kevintao/goglass/components/sitecheck"
	ggtable "github.com/kevintao/goglass/components/table"
	ggtabs "github.com/kevintao/goglass/components/tabs"
	ggtextarea "github.com/kevintao/goglass/components/textarea"
	ggtoggle "github.com/kevintao/goglass/components/toggle"
	ggliquid "github.com/kevintao/goglass/liquid"
	ggtheme "github.com/kevintao/goglass/theme"

	"github.com/myclash/myclash/internal/config/verge"
	"github.com/myclash/myclash/internal/ui/theme"
)

// effectiveGlassStyle 返回当前生效的 goglass 皮肤；开启「减少透明度」时自动回退 Solid。
func effectiveGlassStyle(p theme.Palette) string {
	if p.Card == p.CardSolid {
		return verge.GlassStyleSolid
	}
	switch p.GlassStyle {
	case verge.GlassStyleSolid, verge.GlassStyleLiquid, verge.GlassStyleLens:
		return p.GlassStyle
	default:
		return verge.GlassStyleLiquid
	}
}

// cardSkin 返回匹配当前材质风格的卡片选项。
func cardSkin(p theme.Palette) ggcard.Option {
	switch effectiveGlassStyle(p) {
	case verge.GlassStyleSolid:
		return ggcard.Solid(true)
	case verge.GlassStyleLens:
		return ggcard.Lens(true)
	default:
		return ggcard.Liquid(true)
	}
}

// proxyGroupSurface 给策略组栏及其窄窗下拉应用卡片材质，保留原有列表交互。
func proxyGroupSurface(c *mygoui.Context, p theme.Palette, e mygoui.Element, radius float32) {
	if c.Preferences().ReduceTransparency {
		e.Material(solidFillMaterial{color: p.CardSolid})
		return
	}
	// 普通窗口也可以在应用背景上绘制玻璃，只有降低透明度才禁用材质。
	switch p.GlassStyle {
	case verge.GlassStyleSolid:
		t := ggtheme.Resolve(c)
		pane := ggcard.Pane(t)
		if pane == nil {
			pane = solidFillMaterial{color: t.Card}
		}
		e.Material(pane).DrawOver(ggcard.Edge(t, radius))
	case verge.GlassStyleLens:
		e.Material(ggliquid.Material{Style: ggliquid.Regular, Refraction: 44, Bezel: 20, Specular: true})
	default:
		e.Material(glass.Glass{Style: glass.Regular, Clarity: theme.ListGlassClarity})
	}
}

// buttonSkin 返回匹配当前材质风格的按钮选项。
func buttonSkin(p theme.Palette) ggbutton.Option {
	switch effectiveGlassStyle(p) {
	case verge.GlassStyleSolid:
		return ggbutton.Solid(true)
	case verge.GlassStyleLens:
		return ggbutton.Lens(true)
	default:
		return ggbutton.Liquid(true)
	}
}

// tabsSkin 返回匹配当前材质风格的标签栏选项。
func tabsSkin(p theme.Palette) ggtabs.Option {
	switch effectiveGlassStyle(p) {
	case verge.GlassStyleSolid:
		return ggtabs.Solid(true)
	case verge.GlassStyleLens:
		return ggtabs.Lens(true)
	default:
		return ggtabs.Liquid(true)
	}
}

// badgeSkin 返回匹配当前材质风格的徽标选项。
func badgeSkin(p theme.Palette) ggbadge.Option {
	switch effectiveGlassStyle(p) {
	case verge.GlassStyleSolid:
		return ggbadge.Solid(true)
	case verge.GlassStyleLens:
		return ggbadge.Lens(true)
	default:
		return ggbadge.Liquid(true)
	}
}

// progressSkin 返回匹配当前材质风格的进度条选项。
func progressSkin(p theme.Palette) ggprogress.Option {
	switch effectiveGlassStyle(p) {
	case verge.GlassStyleSolid:
		return ggprogress.Solid(true)
	case verge.GlassStyleLens:
		return ggprogress.Lens(true)
	default:
		return ggprogress.Liquid(true)
	}
}

// popupSkin 返回匹配当前材质风格的液态浮层选项。
func popupSkin(p theme.Palette) ggpopup.Option {
	switch effectiveGlassStyle(p) {
	case verge.GlassStyleSolid:
		return ggpopup.Solid(true)
	case verge.GlassStyleLens:
		return ggpopup.Lens(true)
	default:
		return ggpopup.Liquid(true)
	}
}

// inputSkin 返回匹配当前材质风格的单行输入框选项。
func inputSkin(p theme.Palette) gginput.Option {
	switch effectiveGlassStyle(p) {
	case verge.GlassStyleSolid:
		return gginput.Solid(true)
	case verge.GlassStyleLens:
		return gginput.Lens(true)
	default:
		return gginput.Liquid(true)
	}
}

// emptySkin 返回匹配当前材质风格的空态视图选项。
func emptySkin(p theme.Palette) ggempty.Option {
	switch effectiveGlassStyle(p) {
	case verge.GlassStyleSolid:
		return ggempty.Solid(true)
	case verge.GlassStyleLens:
		return ggempty.Lens(true)
	default:
		return ggempty.Liquid(true)
	}
}

// alertSkin 返回匹配当前材质风格的提示条选项。
func alertSkin(p theme.Palette) ggalert.Option {
	switch effectiveGlassStyle(p) {
	case verge.GlassStyleSolid:
		return ggalert.Solid(true)
	case verge.GlassStyleLens:
		return ggalert.Lens(true)
	default:
		return ggalert.Liquid(true)
	}
}

// gaugeSkin 返回匹配当前材质风格的仪表盘选项。
func gaugeSkin(p theme.Palette) gggauge.Option {
	switch effectiveGlassStyle(p) {
	case verge.GlassStyleSolid:
		return gggauge.Solid(true)
	case verge.GlassStyleLens:
		return gggauge.Lens(true)
	default:
		return gggauge.Liquid(true)
	}
}

// solidFillMaterial 用纯色填充圆角区域，用于「减少透明度」或无模糊回退时替代默认凹槽底色。
type solidFillMaterial struct{ color mygoui.Color }

// PaintMaterial 以纯色圆角矩形实现 mygoui.Material 绘制接口。
func (m solidFillMaterial) PaintMaterial(pt *mygoui.Painter, r mygoui.Rect, radii [4]float32) {
	pt.FillRadii(r, radii, m.color)
}

// sidebarSkin 返回与 widget.Card 玻璃材质一致的侧边栏选项：
// - liquid：与 ggcard 相同的常规液态玻璃（glass.Glass{}）+ Clear 选中滑块
// - lens：与 ggcard 相同的折射与倒角参数（Refraction=44, Bezel=20）+ Clear 透镜滑块
// - solid：复用 ggcard.Pane(t) 毛玻璃卡片底板；开启「减少透明度」时回退不透明 p.Card
func sidebarSkin(p theme.Palette) ggsidebar.Option {
	if p.Card == p.CardSolid {
		return ggsidebar.LiquidWith(func(t ggtheme.Theme) (mygoui.Material, mygoui.Material) {
			return solidFillMaterial{color: p.Card}, solidFillMaterial{color: t.Control}
		})
	}
	switch effectiveGlassStyle(p) {
	case verge.GlassStyleSolid:
		return ggsidebar.LiquidWith(func(t ggtheme.Theme) (mygoui.Material, mygoui.Material) {
			rail := ggcard.Pane(t)
			if rail == nil {
				rail = solidFillMaterial{color: t.Card}
			}
			pane := glass.Glass{
				Style:       glass.Clear,
				Tint:        mygoui.RGB(255, 255, 255).Alpha(0.24),
				Interactive: true,
			}
			return rail, pane
		})
	case verge.GlassStyleLens:
		return ggsidebar.LiquidWith(func(_ ggtheme.Theme) (mygoui.Material, mygoui.Material) {
			return ggliquid.Material{
				Style: ggliquid.Regular, Refraction: 44, Bezel: 20, Specular: true,
			}, ggliquid.Material{
				Style: ggliquid.Clear, Refraction: 24, Bezel: 14, Specular: true,
			}
		})
	default:
		return ggsidebar.LiquidWith(func(_ ggtheme.Theme) (mygoui.Material, mygoui.Material) {
			return glass.Glass{}, glass.Glass{Style: glass.Clear}
		})
	}
}

// barchartSkin 返回匹配当前材质风格的柱状图选项。
func barchartSkin(p theme.Palette) ggbarchart.Option {
	switch effectiveGlassStyle(p) {
	case verge.GlassStyleSolid:
		return ggbarchart.Solid(true)
	case verge.GlassStyleLens:
		return ggbarchart.Lens(true)
	default:
		return ggbarchart.Liquid(true)
	}
}

// segmentedSkin 返回匹配当前材质风格的分段控件选项。
func segmentedSkin(p theme.Palette) ggsegmented.Option {
	switch effectiveGlassStyle(p) {
	case verge.GlassStyleSolid:
		return ggsegmented.Solid(true)
	case verge.GlassStyleLens:
		return ggsegmented.Lens(true)
	default:
		return ggsegmented.Liquid(true)
	}
}

// checkboxSkin 返回匹配当前材质风格的复选框选项。
func checkboxSkin(p theme.Palette) ggcheckbox.Option {
	switch effectiveGlassStyle(p) {
	case verge.GlassStyleSolid:
		return ggcheckbox.Solid(true)
	case verge.GlassStyleLens:
		return ggcheckbox.Lens(true)
	default:
		return ggcheckbox.Liquid(true)
	}
}

// dropdownSkin 返回匹配当前材质风格的下拉选择器选项。
func dropdownSkin(p theme.Palette) ggdropdown.Option {
	switch effectiveGlassStyle(p) {
	case verge.GlassStyleSolid:
		return ggdropdown.Solid(true)
	case verge.GlassStyleLens:
		return ggdropdown.Lens(true)
	default:
		return ggdropdown.Liquid(true)
	}
}

// textareaSkin 返回匹配当前材质风格的多行文本域选项。
func textareaSkin(p theme.Palette) ggtextarea.Option {
	switch effectiveGlassStyle(p) {
	case verge.GlassStyleSolid:
		return ggtextarea.Solid(true)
	case verge.GlassStyleLens:
		return ggtextarea.Lens(true)
	default:
		return ggtextarea.Liquid(true)
	}
}

// toggleSkin 返回匹配当前材质风格的开关选项。
func toggleSkin(p theme.Palette) ggtoggle.Option {
	switch effectiveGlassStyle(p) {
	case verge.GlassStyleSolid:
		return ggtoggle.Solid(true)
	case verge.GlassStyleLens:
		return ggtoggle.Lens(true)
	default:
		return ggtoggle.Liquid(true)
	}
}

// routeSkin 返回匹配当前材质风格的链路轨选项。
func routeSkin(p theme.Palette) ggroute.Option {
	switch effectiveGlassStyle(p) {
	case verge.GlassStyleSolid:
		return ggroute.Solid(true)
	case verge.GlassStyleLens:
		return ggroute.Lens(true)
	default:
		return ggroute.Liquid(true)
	}
}

// siteCheckSkin 返回匹配当前材质风格的站点检测卡片选项。
func siteCheckSkin(p theme.Palette) ggsitecheck.Option {
	switch effectiveGlassStyle(p) {
	case verge.GlassStyleSolid:
		return ggsitecheck.Solid(true)
	case verge.GlassStyleLens:
		return ggsitecheck.Lens(true)
	default:
		return ggsitecheck.Liquid(true)
	}
}

// listboxSkin 返回匹配当前材质风格的列表网格选项。
func listboxSkin(p theme.Palette) gglistbox.Option {
	switch effectiveGlassStyle(p) {
	case verge.GlassStyleSolid:
		return gglistbox.Solid(true)
	case verge.GlassStyleLens:
		return gglistbox.Lens(true)
	default:
		return gglistbox.Liquid(true)
	}
}

// tableSkin 返回匹配当前材质风格的数据表格选项。
func tableSkin(c *mygoui.Context, p theme.Palette) ggtable.Option {
	if c.Preferences().ReduceTransparency {
		return ggtable.Solid(true)
	}
	switch p.GlassStyle {
	case verge.GlassStyleSolid:
		return ggtable.Solid(true)
	case verge.GlassStyleLens:
		return ggtable.LiquidWith(ggliquid.Material{
			Style: ggliquid.Regular, Refraction: 44, Bezel: 20, Specular: true,
		})
	default:
		return ggtable.LiquidWith(glass.Glass{Style: glass.Regular, Clarity: theme.ListGlassClarity})
	}
}
