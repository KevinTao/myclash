package ui

import (
	"testing"

	mygoui "github.com/egoist/mygo/ui"

	"github.com/myclash/myclash/internal/app"
	"github.com/myclash/myclash/internal/config/uistate"
	"github.com/myclash/myclash/locales"
)

func TestProxyFavoritesCanBeSearchedAndSelected(t *testing.T) {
	for _, surface := range []string{"detailed", "compact", "home", "tray"} {
		t.Run(surface, func(t *testing.T) {
			const target = "JP 01"
			const original = "HK 01"
			const unfavorited = "JP 02"
			snap := popoverReadySnapshot()
			snap.Home.Profile = app.ProfileView{HasProfile: true, Usable: true}
			snap.Proxies.Groups[0].Nodes = append(snap.Proxies.Groups[0].Nodes, app.NodeView{Name: unfavorited, Available: true})
			snap.Proxies.Prefs.Density = surface
			shell := New(app.NewWithState(snap))
			cli := &uiSelectClient{}
			shell.app.SetKernel(&uiFakeEngine{}, cli, 7897)
			var tt *mygoui.Tester
			var search string
			switch surface {
			case "home":
				tt = newTesterFor(t, shell, 1180, 760)
				tt.SetPreferences(mygoui.Preferences{ReduceMotion: true})
				clickFavoriteTest(t, tt, locales.HomeNodeSelect())
				search = locales.QuickPanelSearchNodes()
			case "tray":
				tt = mygoui.NewTester(shell.QuickPanel, QuickPanelWidth, QuickPanelHeight)
				search = locales.QuickPanelSearchNodes()
			default:
				shell.Navigate("/proxies")
				tt = mygoui.NewTester(shell.View, proxiesWidth, proxiesHeight)
				search = locales.ProxiesSearchLabel()
			}

			for _, name := range []string{target, original} {
				clickFavoriteTest(t, tt, locales.ProxiesAddFavorite(name))
				settleProxies(shell, tt)
				if button, ok := tt.AccessByRole(mygoui.RoleButton, locales.ProxiesRemoveFavorite(name)); !ok || !button.Checked {
					t.Fatalf("节点 %q 未显示收藏状态：%+v", name, button)
				}
			}
			if calls := cli.selected(); len(calls) != 0 {
				t.Fatalf("收藏触发了节点切换：%+v", calls)
			}
			if surface == uistate.ProxyDensityDetailed || surface == uistate.ProxyDensityCompact {
				clickFavoriteTest(t, tt, locales.ProxiesFilterLabel())
			}
			clickFavoriteTest(t, tt, locales.ProxiesFilterFavorite())
			settleProxies(shell, tt)
			if _, ok := tt.Access(locales.ProxiesAddFavorite(unfavorited)); ok {
				t.Fatalf("未收藏节点 %q 仍在收藏筛选结果中", unfavorited)
			}
			clickFavoriteTest(t, tt, search)
			tt.Type("JP")
			settleProxies(shell, tt)
			if _, ok := tt.Access(locales.ProxiesRemoveFavorite(original)); ok {
				t.Fatal("收藏筛选中的搜索应隐藏不匹配的收藏节点")
			}
			if _, ok := tt.Access(locales.ProxiesRemoveFavorite(target)); !ok {
				t.Fatalf("未找到匹配的收藏节点 %q", target)
			}
			if surface == uistate.ProxyDensityDetailed {
				label := proxyCardA11y(shell.app.Snapshot(), "GLOBAL", target)
				card, ok := tt.AccessByRole(mygoui.RoleOption, label)
				if !ok {
					t.Fatalf("找不到目标节点行：%q", label)
				}
				r := card.Bounds
				tt.ClickAt(r.X+r.W/4, r.Y+r.H/2)
			} else if surface == uistate.ProxyDensityCompact {
				card, ok := tt.AccessByRole(mygoui.RoleOption, target)
				if !ok {
					t.Fatalf("紧凑模式找不到目标节点项：%q", target)
				}
				r := card.Bounds
				tt.ClickAt(r.X+r.W/4, r.Y+r.H/2)
			} else {
				clickFavoriteTest(t, tt, target)
			}
			if calls := waitSelectCalls(t, cli, 1); calls[0] != [2]string{"GLOBAL", target} {
				t.Fatalf("搜索后选择节点发往错误的组：%+v", calls)
			}
		})
	}
}

// clickFavoriteTest 以可读标签操作收藏流程中的按钮与输入框。
func clickFavoriteTest(t *testing.T, tt *mygoui.Tester, label string) {
	t.Helper()
	if err := tt.Click(label); err != nil {
		t.Fatal(err)
	}
}
