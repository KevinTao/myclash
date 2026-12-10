package ui

import (
	"testing"
	"time"

	mygoui "github.com/egoist/mygo/ui"

	"github.com/myclash/myclash/internal/app"
	"github.com/myclash/myclash/locales"
)

func TestHomePage_NodeListReusesFocusBindingAcrossNavigation(t *testing.T) {
	snap := layoutSnapshot()
	snap.Settings.Config.ReduceMotion = true
	shell := New(app.NewWithState(snap))
	tt := mygoui.NewTester(shell.View, 1180, 760)
	var binding mygoui.Handle
	for i := range 3 {
		if err := tt.Click(locales.HomeNodeSelect()); err != nil {
			t.Fatal(err)
		}
		if shell.homeNodeList.Key == nil || shell.homeNodeList.Handle == (mygoui.Handle{}) {
			t.Fatal("节点列表应绑定行数据与焦点")
		}
		if i == 0 {
			binding = shell.homeNodeList.Handle
		} else if shell.homeNodeList.Handle != binding {
			t.Fatal("重新打开节点浮层时应复用同一个焦点绑定")
		}
		shell.Navigate("/settings")
		tt.Frame()
		tt.Advance(pageFadeDuration + time.Second/60)
		if shell.homeNodeList.Key != nil || shell.homeNodePopoverOpen {
			t.Fatal("离开首页后应释放节点列表")
		}
		shell.Navigate("/")
		tt.Frame()
		tt.Advance(pageFadeDuration + time.Second/60)
	}
}

func TestShell_ClosedRulesManagerReleasesRowsAndReusesBinding(t *testing.T) {
	shell := New(app.NewWithState(layoutSnapshot()))
	shell.Navigate("/profiles")
	tt := mygoui.NewTester(shell.View, 1180, 760)
	view := app.ProfileRulesView{
		UID: "audit", Name: "订阅",
		Rules:    []app.ProfileRuleRow{{Index: 1, Raw: "DOMAIN,audit.example,DIRECT"}},
		Policies: []string{"DIRECT"},
	}
	var binding mygoui.Handle
	for i := range 3 {
		shell.rulesManagerDlg.Load(view)
		tt.Frame()
		if !tt.HasText(locales.RulesManagerTitle()) || shell.rulesManagerDlg.ListState.Key == nil {
			t.Fatal("规则管理弹窗应显示并绑定规则")
		}
		if i == 0 {
			binding = shell.rulesManagerDlg.ListState.Handle
			tt.SetWindowHidden(true)
			if !shell.rulesManagerDlg.Open || len(shell.rulesManagerDlg.Rows) != 1 ||
				shell.rulesManagerDlg.ListState.Key != nil {
				t.Fatal("隐藏窗口时应释放弹窗的绘制缓存并保留已打开的会话")
			}
			tt.SetWindowHidden(false)
			if !tt.HasText(locales.RulesManagerTitle()) || shell.rulesManagerDlg.ListState.Handle != binding {
				t.Fatal("恢复窗口时应重建弹窗并复用焦点绑定")
			}
		} else if shell.rulesManagerDlg.ListState.Handle != binding {
			t.Fatal("规则管理弹窗应复用列表焦点绑定")
		}
		tt.Key(0, mygoui.KeyEscape)
		manager := &shell.rulesManagerDlg
		if manager.Open || manager.Rows != nil || manager.Policies != nil || manager.ListState.Key != nil {
			t.Fatal("关闭规则管理弹窗后应释放规则、候选策略和列表回调")
		}
	}
}
