package dialog

import (
	mygoui "github.com/egoist/mygo/ui"

	"github.com/myclash/myclash/internal/app"
	"github.com/myclash/myclash/internal/config/uistate"
	"github.com/myclash/myclash/internal/ui/icons"
	"github.com/myclash/myclash/internal/ui/theme"
	"github.com/myclash/myclash/internal/ui/widget"
	"github.com/myclash/myclash/locales"
)

// ConnColumnItem 保存列管理弹窗中单列的标识、显示标题与勾选状态。
type ConnColumnItem struct {
	// ID 对应连接表的 13 个内置列常量之一。
	ID string
	// Label 为界面本地化展示名称。
	Label string
	// Visible 表示该列在表格中是否可见。
	Visible bool
}

// ConnColumns 保存连接表列管理弹窗的开关状态、编辑副本与列表滚动状态。
type ConnColumns struct {
	// Open 控制列管理弹窗是否显示。
	Open bool
	// Columns 为按当前调整顺序排列的列配置切片。
	Columns []ConnColumnItem
	// labelFn 把列 ID 映射为当前语言标题。
	labelFn func(string) string
	// list 保存列清单的滚动位置与状态。
	list mygoui.ListState
}

// ConnColumnsActions 汇总列管理弹窗的保存与重置默认回调。
type ConnColumnsActions struct {
	// Save 在点击完成时传回最新列顺序与显隐切片。
	Save func([]app.ConnColumnVM)
	// Reset 在点击恢复默认时触发应用层持久化重置。
	Reset func()
}

// Load 载入当前列配置与标题映射函数并打开弹窗。
func (st *ConnColumns) Load(cols []app.ConnColumnVM, labelFn func(string) string) {
	st.labelFn = labelFn
	st.Columns = make([]ConnColumnItem, len(cols))
	for i, c := range cols {
		st.Columns[i] = ConnColumnItem{
			ID:      c.ID,
			Label:   resolveColLabel(c.ID, labelFn),
			Visible: c.Visible,
		}
	}
	st.list = mygoui.ListState{Handle: st.list.Handle, KeepOffset: true}
	st.Open = true
}

// Reset 丢弃关闭后的列草稿与行回调，复用列表焦点绑定。
func (st *ConnColumns) Reset() {
	*st = ConnColumns{list: mygoui.ListState{Handle: st.list.Handle}}
}

// SuspendList 释放绘制缓存，保留仍打开的列编辑草稿。
func (st *ConnColumns) SuspendList(detached bool) {
	suspendList(&st.list, detached)
}

// resetDefaults 使用默认 13 列配置刷新弹窗中的编辑列表并保持弹窗打开。
func (st *ConnColumns) resetDefaults() {
	def := uistate.Default().Connections.Columns
	st.Columns = make([]ConnColumnItem, len(def))
	for i, c := range def {
		st.Columns[i] = ConnColumnItem{
			ID:      c.ID,
			Label:   resolveColLabel(c.ID, st.labelFn),
			Visible: c.Visible,
		}
	}
}

// visibleCount 统计弹窗中当前处于勾选可见状态的列数。
func (st *ConnColumns) visibleCount() int {
	n := 0
	for _, col := range st.Columns {
		if col.Visible {
			n++
		}
	}
	return n
}

// toVMs 将弹窗中的列列表转换回应用层 ConnColumnVM 切片。
func (st *ConnColumns) toVMs() []app.ConnColumnVM {
	out := make([]app.ConnColumnVM, len(st.Columns))
	for i, col := range st.Columns {
		out[i] = app.ConnColumnVM{ID: col.ID, Visible: col.Visible}
	}
	return out
}

// resolveColLabel 调用外部标题解析函数；为空或无函数时回退列 ID。
func resolveColLabel(id string, fn func(string) string) string {
	if fn != nil {
		if lbl := fn(id); lbl != "" {
			return lbl
		}
	}
	return id
}

// ConnColumnsDialog 渲染连接表列显隐与排序管理弹窗，强制至少保留 1 列可见。
func ConnColumnsDialog(c *mygoui.Context, st *ConnColumns, act ConnColumnsActions) {
	if !st.Open {
		return
	}
	p := theme.PaletteFor(c)

	mygoui.Modal(c, &st.Open, func() {
		mygoui.Column(c).Width(420).Gap(theme.SpaceM).Children(func() {
			connColsHeader(c, p)
			connColsList(c, p, st)
			mygoui.Box(c).Height(1).Background(p.Separator)
			connColsButtons(c, p, st, act)
		})
	})
}

// connColsHeader 绘制列管理弹窗的图标、标题与保底规则说明。
func connColsHeader(c *mygoui.Context, p theme.Palette) {
	mygoui.Row(c).Gap(12).AlignItems(mygoui.Center).Children(func() {
		widget.IconTile(c, 36, 10, p.Accent, p.Purple, p.AccentText, icons.Columns, 18)
		mygoui.Column(c).Grow(1).Gap(2).Children(func() {
			mygoui.Text(c, locales.ConnColsDialogTitle()).
				FontSize(15).
				FontWeight(600).
				TextColor(p.Text)
			mygoui.Text(c, locales.ConnColsDialogHint()).
				FontSize(theme.TextSmall).
				TextColor(p.TextMuted).
				Lines(0, 2)
		})
	})
}

// connColsList 渲染可滚动作序的列显隐勾选框与上移/下移按钮行。
func connColsList(c *mygoui.Context, p theme.Palette, st *ConnColumns) {
	visCount := st.visibleCount()
	moveIdx, moveDelta := -1, 0
	listH := min(float32(max(len(st.Columns), 1))*theme.ControlHeight+4, 380)

	mygoui.Box(c).FillWidth().Height(listH).Children(func() {
		widget.List(c, p, &st.list, widget.ListOptions{
			Rows:        len(st.Columns),
			AccessLabel: locales.ConnColsDialogTitle(),
			Key: func(i int) any {
				if i < 0 || i >= len(st.Columns) {
					return i
				}
				return st.Columns[i].ID
			},
			Row: func(i int) {
				if i < 0 || i >= len(st.Columns) {
					return
				}
				if delta := connColsRow(c, p, st, i, visCount); delta != 0 {
					moveIdx = i
					moveDelta = delta
				}
			},
		})
	})

	if target := moveIdx + moveDelta; moveIdx >= 0 && target >= 0 && target < len(st.Columns) {
		st.Columns[moveIdx], st.Columns[target] = st.Columns[target], st.Columns[moveIdx]
	}
}

// connColsRow 绘制单列配置行并返回用户触发的位移动作方向（-1 上移、+1 下移、0 无）。
func connColsRow(c *mygoui.Context, p theme.Palette, st *ConnColumns, idx, visCount int) int {
	col := &st.Columns[idx]
	delta := 0
	mygoui.Row(c).
		FillWidth().
		Height(theme.ControlHeight).
		Padding(0, theme.SpaceXS).
		Gap(theme.SpaceS).
		AlignItems(mygoui.Center).
		Children(func() {
			chk := glassCheckbox(c, &col.Visible, col.Label)
			if visCount <= 1 && col.Visible {
				chk.Disabled(true)
			}
			mygoui.Spacer(c)
			up := widget.IconButton(c, p, icons.ArrowUp, locales.ConnColsMoveUp()+" "+col.Label, false)
			if idx == 0 {
				up.Disabled(true)
			}
			if up.Clicked() {
				delta = -1
			}
			down := widget.IconButton(c, p, icons.ArrowDown, locales.ConnColsMoveDown()+" "+col.Label, false)
			if idx == len(st.Columns)-1 {
				down.Disabled(true)
			}
			if down.Clicked() {
				delta = 1
			}
		})
	return delta
}

// connColsButtons 绘制恢复默认、取消与完成保存按钮栏。
func connColsButtons(c *mygoui.Context, p theme.Palette, st *ConnColumns, act ConnColumnsActions) {
	mygoui.Row(c).FillWidth().Gap(theme.SpaceS).AlignItems(mygoui.Center).Children(func() {
		if widget.SmallButton(c, p, icons.Refresh, locales.ConnColsReset(), false).Clicked() {
			st.resetDefaults()
			if act.Reset != nil {
				act.Reset()
			}
		}
		mygoui.Spacer(c)
		if widget.SmallButton(c, p, nil, locales.ActionCancel(), false).Clicked() {
			st.Open = false
		}
		if widget.SmallButton(c, p, nil, locales.ConnColsSave(), true).Clicked() {
			out := st.toVMs()
			st.Open = false
			if act.Save != nil {
				act.Save(out)
			}
		}
	})
}
