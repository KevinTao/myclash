package widget

import (
	"fmt"
	"testing"

	mygoui "github.com/egoist/mygo/ui"

	"github.com/myclash/myclash/internal/ui/theme"
)

// tableFixture 构造一张三列表格，覆盖主文本、次要文本、数值与行点击。
func tableFixture(t *testing.T, clicks *[]int) *mygoui.Tester {
	t.Helper()
	st := &mygoui.ListState{}
	names := []string{"alpha", "beta", "gamma"}
	return mygoui.NewTester(func(c *mygoui.Context) {
		theme.Apply(c, theme.ModeLight)
		p := theme.PaletteFor(c)
		mygoui.Column(c).Fill().Padding(20).Children(func() {
			Table(c, p, st, TableOptions{
				Columns: []TableColumn{
					{Title: "Host"},
					{Title: "Process", Width: 100},
					{Title: "Rate", Width: 80, Align: mygoui.End},
				},
				Rows:        3,
				AccessLabel: "Connections",
				Label:       func(row int) string { return names[row%len(names)] },
				Cell: func(row, col int) {
					name := names[row%len(names)]
					switch col {
					case 0:
						TableText(c, p, name)
					case 1:
						TableMuted(c, p, "Chrome")
					case 2:
						TableNumber(c, p, "42 KB/s")
					}
				},
				OnActivate: func(row int) {
					if clicks != nil {
						*clicks = append(*clicks, row)
					}
				},
			})
		})
	}, 640, 360)
}

func TestTable_RendersHeaderRowsAndCells(t *testing.T) {
	tt := tableFixture(t, nil)
	for _, want := range []string{
		"HOST", "PROCESS", "RATE",
		"alpha", "beta", "gamma", "Chrome", "42 KB/s",
	} {
		if !tt.HasText(want) {
			t.Fatalf("缺少文本 %q；文本 %q", want, tt.Texts())
		}
	}
	if _, ok := tt.AccessByRole(mygoui.RoleTable, "Connections"); !ok {
		t.Fatalf("表格没有 RoleTable 或读屏名称；%v", tt.Texts())
	}
	if _, ok := tt.AccessByRole(mygoui.RoleRow, "beta"); !ok {
		t.Fatalf("行没有 RoleRow 或读屏名称；%v", tt.Texts())
	}
}

func TestTable_ClickActivatesRow(t *testing.T) {
	var clicks []int
	tt := tableFixture(t, &clicks)
	if err := tt.Click("beta"); err != nil {
		t.Fatalf("点击第二行: %v", err)
	}
	if len(clicks) != 1 || clicks[0] != 1 {
		t.Fatalf("点击回调 %v，期望 [1]", clicks)
	}
}

func TestTable_EmptyShowsHeaderAndHint(t *testing.T) {
	st := &mygoui.ListState{}
	tt := mygoui.NewTester(func(c *mygoui.Context) {
		theme.Apply(c, theme.ModeDark)
		p := theme.PaletteFor(c)
		mygoui.Column(c).Fill().Children(func() {
			Table(c, p, st, TableOptions{
				Columns:    []TableColumn{{Title: "Host"}, {Title: "Rate", Width: 90}},
				Rows:       0,
				EmptyTitle: "没有匹配的连接",
				EmptyBody:  "换一个关键词，或清空搜索。",
			})
		})
	}, 640, 360)

	for _, want := range []string{
		"HOST", "RATE", "没有匹配的连接", "换一个关键词，或清空搜索。",
	} {
		if !tt.HasText(want) {
			t.Fatalf("缺少文本 %q；文本 %q", want, tt.Texts())
		}
	}
}

// TestTable_BuildsOnlyVisibleRows 断言一万行时只有视口内的行进入文本树；
// 这既是虚拟化的回归检查，也防止未来把 List 换成普通循环。
func TestTable_BuildsOnlyVisibleRows(t *testing.T) {
	const rows = 10000
	st := &mygoui.ListState{}
	tt := mygoui.NewTester(func(c *mygoui.Context) {
		theme.Apply(c, theme.ModeLight)
		p := theme.PaletteFor(c)
		mygoui.Column(c).Fill().Children(func() {
			Table(c, p, st, TableOptions{
				Columns: []TableColumn{{Title: "Name"}},
				Rows:    rows,
				Cell: func(row, col int) {
					TableText(c, p, fmt.Sprintf("row %d", row))
				},
			})
		})
	}, 640, 360)

	if !tt.HasText("row 0") {
		t.Fatalf("首行没有渲染；文本 %q", tt.Texts())
	}
	if tt.HasText(fmt.Sprintf("row %d", rows-1)) {
		t.Fatal("最后一行也被构建，表格没有虚拟化")
	}

	// 向下滚动 100 行：表头留在原处，行按需构建。
	r, ok := tt.Find("row 0")
	if !ok {
		t.Fatal("找不到首行")
	}
	tt.Scroll(r.X+r.W/2, r.Y+r.H/2, 0, 100*theme.TableRowHeight)
	tt.Frame()
	if !tt.HasText("NAME") {
		t.Fatalf("滚动后表头消失；文本 %q", tt.Texts())
	}
	if !tt.HasText("row 100") {
		t.Fatalf("滚动后没有构建第 100 行；文本 %q", tt.Texts())
	}
	if tt.HasText("row 0") {
		t.Fatal("滚动后首行仍在文本树里")
	}
}

// TestTable_HoverPaintsRow 验证可点击行在指针下会铺悬停底色；
// 取行内边距上的一个像素，避开文字与分隔线。
func TestTable_HoverPaintsRow(t *testing.T) {
	tt := tableFixture(t, nil)
	info, ok := tt.AccessByRole(mygoui.RoleRow, "beta")
	if !ok {
		t.Fatal("找不到 beta 行")
	}
	x := info.Bounds.X + 8
	y := info.Bounds.Y + info.Bounds.H/2
	before := tt.Image().At(int(x), int(y))

	tt.Move(x, y)
	tt.Frame()
	after := tt.Image().At(int(x), int(y))

	br, bg, bb, _ := before.RGBA()
	ar, ag, ab, _ := after.RGBA()
	if br == ar && bg == ag && bb == ab {
		t.Fatalf("悬停后像素没有变化：%v → %v", before, after)
	}
}

// TestTable_ActivePaintsAccentBar 验证当前行左侧的强调竖条，
// 它让「当前连接」在密集表格里仍能被一眼找到。
func TestTable_ActivePaintsAccentBar(t *testing.T) {
	st := &mygoui.ListState{}
	names := []string{"alpha", "beta", "gamma"}
	tt := mygoui.NewTester(func(c *mygoui.Context) {
		theme.Apply(c, theme.ModeLight)
		p := theme.PaletteFor(c)
		mygoui.Column(c).Fill().Padding(20).Children(func() {
			Table(c, p, st, TableOptions{
				Columns: []TableColumn{{Title: "Name"}},
				Rows:    3,
				Label:   func(row int) string { return names[row] },
				Cell:    func(row, col int) { TableText(c, p, names[row]) },
				Active:  func(row int) bool { return row == 1 },
			})
		})
	}, 640, 360)

	info, ok := tt.AccessByRole(mygoui.RoleRow, "beta")
	if !ok {
		t.Fatal("找不到 beta 行")
	}
	x := info.Bounds.X + 1
	y := info.Bounds.Y + info.Bounds.H/2
	r, g, b, _ := tt.Image().At(int(x), int(y)).RGBA()
	if r >= g || b <= g {
		t.Fatalf("当前行左侧不是强调蓝：r=%d g=%d b=%d", r>>8, g>>8, b>>8)
	}
}

// TestTable_NilStateUsesElementLocalScroll 验证可以不传 ListState：
// 组件把滚动状态挂在元素上，重建时仍能滚到后面的行。
func TestTable_NilStateUsesElementLocalScroll(t *testing.T) {
	const rows = 1000
	tt := mygoui.NewTester(func(c *mygoui.Context) {
		theme.Apply(c, theme.ModeLight)
		p := theme.PaletteFor(c)
		mygoui.Column(c).Fill().Children(func() {
			Table(c, p, nil, TableOptions{
				Columns: []TableColumn{{Title: "Name"}},
				Rows:    rows,
				Cell: func(row, col int) {
					TableText(c, p, fmt.Sprintf("row %d", row))
				},
			})
		})
	}, 640, 360)

	r, ok := tt.Find("row 0")
	if !ok {
		t.Fatal("找不到首行")
	}
	tt.Scroll(r.X+r.W/2, r.Y+r.H/2, 0, 100*theme.TableRowHeight)
	tt.Frame()
	if !tt.HasText("row 100") {
		t.Fatalf("局部状态没有保存滚动位置；文本 %q", tt.Texts())
	}
}

// TestTable_ReduceTransparencyFallsBackToCard 验证无障碍开关：系统要求
// 减少透明度时，表格退回不透明卡片，而不是继续用玻璃材质。
func TestTable_ReduceTransparencyFallsBackToCard(t *testing.T) {
	tt := tableFixture(t, nil)
	info, ok := tt.AccessByRole(mygoui.RoleRow, "beta")
	if !ok {
		t.Fatal("找不到 beta 行")
	}
	x := info.Bounds.X + 8
	y := info.Bounds.Y + info.Bounds.H/2

	tt.SetPreferences(mygoui.Preferences{ReduceTransparency: true})
	pixel := tt.Image().At(int(x), int(y))
	r, g, b, _ := pixel.RGBA()
	if r>>8 != 255 || g>>8 != 255 || b>>8 != 255 {
		t.Fatalf("减少透明度后表格不是不透明卡片：%v", pixel)
	}
}

func TestTable_RightClickOpensContextMenuCallback(t *testing.T) {
	st := &mygoui.ListState{}
	names := []string{"alpha", "beta", "gamma"}
	var chosenRow = -1
	var chosenAction string
	tt := mygoui.NewTester(func(c *mygoui.Context) {
		theme.Apply(c, theme.ModeLight)
		p := theme.PaletteFor(c)
		mygoui.Column(c).Fill().Padding(20).Children(func() {
			Table(c, p, st, TableOptions{
				Columns: []TableColumn{{Title: "Host"}},
				Rows:    3,
				Label:   func(row int) string { return names[row] },
				Cell:    func(row, col int) { TableText(c, p, names[row]) },
				OnContextMenu: func(row int, m *mygoui.Menu) {
					if m.Item("复制域名").Chosen() {
						chosenRow = row
						chosenAction = "copy"
					}
					if m.Item("关闭连接").Chosen() {
						chosenRow = row
						chosenAction = "close"
					}
				},
			})
		})
	}, 640, 360)

	if err := tt.RightClick("beta"); err != nil {
		t.Fatalf("右键点击 beta 行: %v", err)
	}
	tt.Frame()
	if err := tt.ChooseMenuItem("关闭连接"); err != nil {
		t.Fatalf("选择右键菜单项失败 (menu=%v): %v", tt.Menu(), err)
	}
	tt.Frame()
	if chosenRow != 1 || chosenAction != "close" {
		t.Fatalf("右键回调结果 = (row=%d, action=%q), want (1, close)", chosenRow, chosenAction)
	}
}
