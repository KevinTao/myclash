package tray_test

import (
	"testing"

	"github.com/egoist/mygo"

	"github.com/myclash/myclash/internal/core/tray"
	"github.com/myclash/myclash/locales"
)

func sampleState() tray.State {
	return tray.State{
		Mode:     tray.ModeRule,
		Sysproxy: true,
		HasCore:  true,
		Groups: []tray.Group{{
			Name: "GLOBAL",
			Nodes: []tray.Node{
				{Name: "HK 01", Selected: true},
				{Name: "JP 01"},
			},
		}},
	}
}

// find 在菜单项中按标签查找。
func find(items []*mygo.MenuItem, label string) *mygo.MenuItem {
	for _, it := range items {
		if it.Label == label {
			return it
		}
	}
	return nil
}

func TestBuild_HasExpectedTopLevelItems(t *testing.T) {
	t.Parallel()

	menu := tray.Build(sampleState(), tray.Actions{})
	items := menu.Items()

	for _, want := range []string{
		locales.TrayShowWindow(), locales.TrayMode(), locales.TrayGroups(),
		locales.TraySysproxy(), locales.TrayRestartCore(), locales.TrayQuit(),
	} {
		if find(items, want) == nil {
			t.Fatalf("缺少菜单项 %q", want)
		}
	}
}

func TestBuild_ModeItemsReflectCurrentMode(t *testing.T) {
	t.Parallel()

	st := sampleState()
	st.Mode = tray.ModeDirect

	menu := tray.Build(st, tray.Actions{})
	mode := find(menu.Items(), locales.TrayMode())
	if mode == nil || len(mode.Submenu) != 3 {
		t.Fatalf("模式子菜单异常：%+v", mode)
	}

	checked := 0
	for _, item := range mode.Submenu {
		if !item.Checked {
			continue
		}
		checked++
		if item.Label != locales.TrayModeDirect() {
			t.Fatalf("选中的是 %q，want 直连", item.Label)
		}
	}
	if checked != 1 {
		t.Fatalf("单选应只有一个选中，实际 %d", checked)
	}
}

func TestBuild_GroupItemsCarrySelectionAndCallback(t *testing.T) {
	t.Parallel()

	var gotGroup, gotNode string
	menu := tray.Build(sampleState(), tray.Actions{
		SelectNode: func(group, node string) { gotGroup, gotNode = group, node },
	})

	groups := find(menu.Items(), locales.TrayGroups())
	if groups == nil || len(groups.Submenu) != 1 {
		t.Fatalf("策略组子菜单异常：%+v", groups)
	}
	members := groups.Submenu[0]
	if members.Label != "GLOBAL" || len(members.Submenu) != 2 {
		t.Fatalf("组成员异常：%+v", members)
	}

	// 当前节点应被勾选。
	if !members.Submenu[0].Checked {
		t.Fatal("HK 01 应为当前选择")
	}

	// 点击第二个节点应回调。
	members.Submenu[1].Click(members.Submenu[1], nil)
	if gotGroup != "GLOBAL" || gotNode != "JP 01" {
		t.Fatalf("回调参数 = %q/%q", gotGroup, gotNode)
	}
}

func TestBuild_SysproxyCheckboxTogglesOnClick(t *testing.T) {
	t.Parallel()

	var got bool
	menu := tray.Build(sampleState(), tray.Actions{
		ToggleSysproxy: func(on bool) { got = on },
	})

	item := find(menu.Items(), locales.TraySysproxy())
	if item == nil {
		t.Fatal("缺少系统代理项")
	}
	if !item.Checked {
		t.Fatal("系统代理开启时复选框应为勾选")
	}

	item.Checked = false // 模拟用户点击后框架翻转状态
	item.Click(item, nil)
	if got {
		t.Fatal("取消勾选后应回调 false")
	}
}

func TestBuild_WithoutCore_DisablesGroupMenu(t *testing.T) {
	t.Parallel()

	st := sampleState()
	st.HasCore = false

	menu := tray.Build(st, tray.Actions{})
	groups := find(menu.Items(), locales.TrayGroups())
	if groups == nil {
		t.Fatal("缺少策略组项")
	}
	if !groups.Disabled {
		t.Fatal("内核未就绪时策略组菜单应禁用")
	}
}
