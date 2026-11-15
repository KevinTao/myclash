package widget

import (
	"strings"

	mygoui "github.com/egoist/mygo/ui"

	"github.com/myclash/myclash/internal/ui/theme"
)

// 玻璃表格的文字不透明度。玻璃会压暗部分背景，设计稿的 --label-3 与
// TextMuted 在玻璃上低于 4.5:1；表头与次要列因此从正文色按比例减淡，
// 而不是直接使用固定灰。
const (
	tableHeaderOpacity    = 0.86
	tableSecondaryOpacity = 0.80
)

// TableColumn 描述表格的一列。
type TableColumn struct {
	// Title 是表头文字；组件按设计稿统一转为大写，中文标题不受影响。
	Title string
	// Width 是列宽，单位 DIP；0 表示占用其余列留下的空间。
	Width float32
	// MinWidth 是弹性列的最小宽度，单位 DIP；0 表示不额外限制。
	MinWidth float32
	// Align 是表头与单元格内容的水平对齐方式。
	Align mygoui.Align
}

// TableOptions 是一张表的内容与行为。
type TableOptions struct {
	// Columns 是列的固定顺序。
	Columns []TableColumn
	// Rows 是数据行数。
	Rows int
	// Cell 构建第 row 行第 col 列的单元格；col 是 Columns 的下标。
	Cell func(row, col int)
	// Key 返回行的稳定标识，用于数据刷新时保持滚动位置与选中项。
	Key func(row int) any
	// Label 返回行的可读名称，供屏幕阅读器与首字母定位使用。
	Label func(row int) string
	// Active 标记当前行；它会得到强调色底与左侧竖条，像设计稿的选中节点。
	Active func(row int) bool
	// OnActivate 在点击行时调用；nil 表示只读表格，不显示悬停底色。
	OnActivate func(row int)
	// OnContextMenu 在右键或键盘上下文菜单键触发某行时调用，由调用方填充菜单项。
	OnContextMenu func(row int, m *mygoui.Menu)
	// EmptyTitle 是空表标题；为空时显示一个短横线。
	EmptyTitle string
	// EmptyBody 是空表的一句说明，教用户下一步做什么。
	EmptyBody string
	// AccessLabel 是表格的读屏名称，例如「活动连接」。
	AccessLabel string
}

// Table 返回设计稿里的分区表格：Liquid Glass 容器、固定表头、可滚动的
// 虚拟数据行。玻璃会模糊并折射表格背后的内容，边缘带镜面高光与透镜弯曲；
// 系统开启「减少透明度」时退回不透明的分区卡片。
//
// 表头固定在容器顶部，数据行在下方滚动；组件只构建进入视口的行，适合连接、
// 规则这类上万行的列表。表格按内容取高，超过父容器剩余高度时才滚动；父容器
// 需要给出高度约束，页面主体通常已经 Fill。
//
// st 由调用方持有，跨帧保存滚动位置；Key 与 Label 会写入 st，让框架按稳定
// 标识保持行状态。表体字号与颜色由 TableText 等辅助函数统一：页面不应在
// Cell 里另选字号，否则同一张表内会出现两种行高节奏。
func Table(
	c *mygoui.Context, p theme.Palette, st *mygoui.ListState, o TableOptions,
) mygoui.Element {
	box := listPane(c, p).Clip()
	if st == nil {
		st = mygoui.Local(box, "table", func() mygoui.ListState { return mygoui.ListState{} })
	}
	if o.Key != nil {
		st.Key = o.Key
	}
	if o.Label != nil {
		st.Label = o.Label
	}

	box.Role(mygoui.RoleTable)
	if o.AccessLabel != "" {
		box.Label(o.AccessLabel)
	}
	box.Children(func() {
		tracks := tableTracks(o.Columns)
		tableHead(c, p, o.Columns, tracks)
		if o.Rows <= 0 {
			Divider(c, p)
			tableEmpty(c, p, o)
			return
		}
		mygoui.List(c, st, o.Rows, func(row int) {
			tableRow(c, p, o, tracks, row)
		}).MaxHeightPercent(100).Role(mygoui.RoleNone)
	})
	return box
}

// tableTracks 把列定义翻译成网格轨道：定宽列用 Fixed，其余列平分剩余空间。
func tableTracks(cols []TableColumn) []mygoui.Track {
	tracks := make([]mygoui.Track, len(cols))
	for i, col := range cols {
		if col.Width > 0 {
			tracks[i] = mygoui.Fixed(col.Width)
			continue
		}
		tracks[i] = mygoui.Fr(1)
		if col.MinWidth > 0 {
			tracks[i] = tracks[i].Min(col.MinWidth)
		}
	}
	return tracks
}

// tableHead 绘制表头：小号大写字、字距加宽、弱化颜色。
func tableHead(
	c *mygoui.Context, p theme.Palette, cols []TableColumn, tracks []mygoui.Track,
) {
	if len(cols) == 0 {
		return
	}
	head := mygoui.Grid(c).
		ColumnTracks(tracks...).
		Height(theme.TableHeaderHeight).
		Padding(0, theme.TablePaddingX).
		Gap(theme.TableColumnGap).
		AlignItems(mygoui.Center).
		Role(mygoui.RoleRow)
	head.Children(func() {
		for i := range cols {
			cell := tableCell(c, cols[i])
			cell.Role(mygoui.RoleColumnHeader)
			cell.Children(func() {
				if cols[i].Title == "" {
					return
				}
				mygoui.Text(c, strings.ToUpper(cols[i].Title)).
					FontSize(theme.TextMicro).
					FontWeight(600).
					LetterSpacing(theme.TableHeaderTracking).
					TextColor(tableHeaderColor(p)).
					SingleLine()
			})
		}
	})
}

// tableRow 绘制一行数据：顶部细分隔线、悬停底色、当前行强调底色。
//
// 边框画在行顶而不是行底，第一行才会紧贴表头出现分隔线，与设计稿一致；
// 容器裁掉圆角，最后一行悬停时不会在卡片圆角外露出方角。
func tableRow(
	c *mygoui.Context, p theme.Palette, o TableOptions, tracks []mygoui.Track, i int,
) {
	row := mygoui.Grid(c).
		ColumnTracks(tracks...).
		Height(theme.TableRowHeight).
		Padding(0, theme.TablePaddingX).
		Gap(theme.TableColumnGap).
		AlignItems(mygoui.Center).
		Clip().
		Role(mygoui.RoleRow)
	if o.Label != nil {
		row.Label(o.Label(i))
	}

	paintTableRowBg(row, p, o.Active != nil && o.Active(i), o.OnActivate != nil)
	if o.OnActivate != nil {
		row.OnClick(func() { o.OnActivate(i) }).Cursor(mygoui.CursorPointer)
	}
	if o.OnContextMenu != nil {
		row.ContextMenu(func(m *mygoui.Menu) { o.OnContextMenu(i, m) })
	}

	row.Children(func() {
		for col := range o.Columns {
			cell := tableCell(c, o.Columns[col])
			cell.Role(mygoui.RoleCell)
			cell.Children(func() {
				if o.Cell != nil {
					o.Cell(i, col)
				}
			})
		}
	})
}

// paintTableRowBg 绘制单行表格的背景渐变、左缘强调条、悬停底色与顶部分隔线。
func paintTableRowBg(row mygoui.Element, p theme.Palette, active, clickable bool) {
	row.Draw(func(pt *mygoui.Painter, r mygoui.Rect) {
		switch {
		case active:
			pt.FillGradient(r, mygoui.LinearGradient{
				Angle: 90,
				Stops: []mygoui.GradientStop{
					{Color: p.RowFrom, At: 0},
					{Color: p.RowTo, At: 0.6},
					{Color: mygoui.Transparent, At: 1},
				},
			}, 0)
			bar := mygoui.Rect{X: r.X, Y: r.Y + (r.H-18)/2, W: 3, H: 18}
			pt.Fill(bar, p.Accent, 1.5)
		case clickable && row.Hovered():
			pt.Fill(r, p.Fill, 0)
		}
		pt.Line(r.X, r.Y+0.5, r.X+r.W, r.Y+0.5, 1, p.Separator)
	})
}

// tableCell 返回一个与列轨道对齐的单元格容器：定宽列显式给宽，弹性列
// 吃掉剩余空间并允许收缩，长文本由 Clip 截断。
func tableCell(c *mygoui.Context, col TableColumn) mygoui.Element {
	cell := mygoui.Row(c).AlignItems(mygoui.Center).Clip()
	if col.Width > 0 {
		cell.Width(col.Width).Shrink(0)
	} else {
		cell.Grow(1).Shrink(1)
		if col.MinWidth > 0 {
			cell.MinWidth(col.MinWidth)
		}
	}
	switch col.Align {
	case mygoui.Center:
		cell.Justify(mygoui.Center)
	case mygoui.End:
		cell.Justify(mygoui.End)
	}
	return cell
}

// tableEmpty 在无数据时给出居中的说明；它不是一张卡片，避免卡片套卡片。
func tableEmpty(c *mygoui.Context, p theme.Palette, o TableOptions) {
	mygoui.Column(c).
		Grow(1).
		Center().
		Gap(theme.SpaceXS).
		Padding(theme.Space3XL, theme.SpaceL).
		Children(func() {
			title := o.EmptyTitle
			if title == "" {
				title = "—"
			}
			mygoui.Text(c, title).
				FontSize(theme.TextRow).
				FontWeight(500).
				TextColor(p.Text).
				TextAlign(mygoui.Center)
			if o.EmptyBody != "" {
				mygoui.Text(c, o.EmptyBody).
					FontSize(theme.TextSmall).
					TextColor(tableSecondaryColor(p)).
					TextAlign(mygoui.Center).
					MaxWidth(360).
					Lines(0, 2)
			}
		})
}

// tableHeaderColor 返回玻璃上的表头色：正文色减淡一档，保证小字对比度。
func tableHeaderColor(p theme.Palette) mygoui.Color {
	return p.Text.Alpha(tableHeaderOpacity)
}

// tableSecondaryColor 返回玻璃上的次要文字色，用于辅助列与空态说明。
func tableSecondaryColor(p theme.Palette) mygoui.Color {
	return p.Text.Alpha(tableSecondaryOpacity)
}

// TableText 返回表体主文本：单行省略，使用正文色。
func TableText(c *mygoui.Context, p theme.Palette, text string) mygoui.Element {
	return mygoui.Text(c, text).
		FontSize(theme.TextBody).
		TextColor(p.Text).
		SingleLine()
}

// TableMuted 返回表体次要文本，用于进程、规则、策略这类辅助列。
func TableMuted(c *mygoui.Context, p theme.Palette, text string) mygoui.Element {
	return mygoui.Text(c, text).
		FontSize(theme.TextSmall).
		TextColor(tableSecondaryColor(p)).
		SingleLine()
}

// TableMono 返回表体里的等宽文本，用于规则匹配内容与地址。
func TableMono(c *mygoui.Context, p theme.Palette, text string) mygoui.Element {
	return mygoui.Text(c, text).
		Font(theme.FontMono).
		FontSize(theme.TextSmall).
		TextColor(tableSecondaryColor(p)).
		SingleLine()
}

// TableNumber 返回表体里的数值文本：等宽数字，刷新时列宽不跳。
func TableNumber(c *mygoui.Context, p theme.Palette, text string) mygoui.Element {
	return mygoui.Text(c, text).
		FontSize(theme.TextSmall).
		FontFeatures("tnum").
		TextColor(tableSecondaryColor(p)).
		SingleLine()
}

// TableBadge 返回规则类型标签：等宽小字、强调色浅底、紧凑圆角。
func TableBadge(c *mygoui.Context, p theme.Palette, text string) mygoui.Element {
	return mygoui.Row(c).
		Padding(2, 7).
		Radius(theme.RadiusTag).
		Background(p.AccentSoft).
		AlignItems(mygoui.Center).
		Children(func() {
			mygoui.Text(c, text).
				Font(theme.FontMono).
				FontSize(theme.TextEyebrow).
				FontWeight(600).
				TextColor(p.AccentInk).
				SingleLine()
		})
}
