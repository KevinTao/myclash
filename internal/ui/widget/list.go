package widget

import (
	"github.com/egoist/mygo/plugins/glass"
	mygoui "github.com/egoist/mygo/ui"

	"github.com/myclash/myclash/internal/ui/theme"
)

// ListOptions 是一张原生列表的内容与行为。
type ListOptions struct {
	// Rows 是数据行数。
	Rows int
	// Row 构建第 row 行；行自己负责内容、悬停态与分隔线。
	Row func(row int)
	// Key 返回行的稳定标识，用于数据刷新时保持滚动位置与选中项。
	Key func(row int) any
	// Label 返回行的可读名称，供屏幕阅读器与首字母定位使用。
	Label func(row int) string
	// AccessLabel 是列表的读屏名称，例如「订阅」。
	AccessLabel string
	// Choose 在列表的选择变化后调用，参数是新的选中行。它需要行号，
	// 因此由列表在 Changed 之后回调，而不是让调用方自己数 Selected。
	Choose func(row int)
}

// List 返回设计稿里的 Liquid Glass 列表：一个玻璃面板，里面是可滚动的
// 虚拟数据行。它是 Table 的通用形式——Table 在同样的面板上加表头与列，
// List 则把整行交给调用方绘制，适合订阅、节点这类带图标、按钮与分组的行。
//
// 行由 Row 绘制，组件不额外包裹行容器，因此调用方现有的行高、拖动排序、
// 多选、右键菜单与无障碍角色都保持不变。列表本身是玻璃面板，按内容取高，
// 超过父容器剩余高度时才滚动；父容器需要给出高度约束，页面主体通常已经
// Fill。
//
// st 由调用方持有，跨帧保存滚动位置与选择；Key 与 Label 会写入 st。启用
// Selected/Selection 时，行内主题会切换为 theme.ListTheme，让选中行铺
// 强调色浅底而不是框架默认的实心蓝，并且不画出圆角块。
//
// 返回值是内层 List 本身（而不是套在外面的材质或主题包装），调用方可以
// 直接给它挂 OnChange 之类的动作，例如把键盘选择写回应用状态。
func List(
	c *mygoui.Context, p theme.Palette, st *mygoui.ListState, o ListOptions,
) mygoui.Element {
	applyListIdentity(st, o)
	if o.Rows <= 0 {
		return mygoui.Box(c).Height(0)
	}
	var list mygoui.Element
	build := func() {
		list = mygoui.List(c, st, o.Rows, o.Row).MaxHeightPercent(100)
		if o.AccessLabel != "" {
			list.Label(o.AccessLabel)
		}
		attachChoose(list, st, o)
		list = listSurface(c, p, list)
	}
	if st != nil && (st.Selection != nil || st.Selected != nil) {
		// Themed 只有拿到确定高度才能把 List 的 MaxHeightPercent 解出来；
		// Grow 让它在父容器里铺满，List 自己仍按内容取高或滚动。
		themed := mygoui.Themed(c, theme.ListTheme(p)).Grow(1)
		themed.Children(build)
		return list
	}
	build()
	return list
}

// applyListIdentity 把行身份与读屏名写进调用方的状态，供虚拟化与首字母
// 定位使用。
func applyListIdentity(st *mygoui.ListState, o ListOptions) {
	if st == nil {
		return
	}
	if o.Key != nil {
		st.Key = o.Key
	}
	if o.Label != nil {
		st.Label = o.Label
	}
}

// attachChoose 把选择变化回调接到列表上；回调在构帧之后运行，参数是
// 当前选中行，调用方据此把选择写回应用状态。
func attachChoose(list mygoui.Element, st *mygoui.ListState, o ListOptions) {
	if o.Choose == nil || st == nil || st.Selected == nil {
		return
	}
	list.OnChange(func() {
		if *st.Selected >= 0 && *st.Selected < o.Rows {
			o.Choose(*st.Selected)
		}
	})
}

// listSurface 给 List 本身铺上 Liquid Glass（或减少透明度时的卡片），
// 让面板高度跟随内容，而不是在短列表下留出一整块空白玻璃。
func listSurface(c *mygoui.Context, p theme.Palette, e mygoui.Element) mygoui.Element {
	e = e.Radius(theme.RadiusBox).Clip()
	if c.Preferences().ReduceTransparency {
		return e.Background(p.Card).
			Border(1, p.CardBorder).
			InsetShadow(0, 1, 0, 0, p.CardHighlight).
			Shadow(0, 1, 2, 0, p.ShadowSoft).
			Shadow(0, 10, 28, 0, p.ShadowDeep)
	}
	return e.Material(listGlass())
}

// listGlass 返回列表与表格共用的 Liquid Glass 材质。
func listGlass() glass.Glass {
	return glass.Glass{Style: glass.Regular, Clarity: theme.ListGlassClarity}
}

// listPane 返回 Table 的容器：表头与数据行装进同一块玻璃；系统要求减少
// 透明度时退回设计稿的不透明卡片。List 则把同样的材质铺在自己的滚动区上
// （listSurface），让面板高度跟随内容。
func listPane(c *mygoui.Context, p theme.Palette) mygoui.Element {
	if c.Preferences().ReduceTransparency {
		return Boxed(c, p)
	}
	return mygoui.Column(c).
		Radius(theme.RadiusBox).
		Material(listGlass())
}
