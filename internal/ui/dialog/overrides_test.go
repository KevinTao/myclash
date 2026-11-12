package dialog_test

import (
	"errors"
	"strings"
	"testing"

	mygoui "github.com/egoist/mygo/ui"

	"github.com/myclash/myclash/internal/app"
	"github.com/myclash/myclash/internal/ui/dialog"
	"github.com/myclash/myclash/locales"
)

// newOverrides 返回一份已填好内容的覆写对话框状态。
func newOverrides() *dialog.Overrides {
	return dialog.NewOverrides(app.OverridesEdit{
		UID: "u1", ProfileName: "机场 A",
		Global: app.OverrideLayer{
			Merge: "dns:\n  enable: true\n", Script: "function main(c) { return c }\n",
			MergeEnabled: true, ScriptEnabled: false,
		},
		Profile: app.OverrideLayer{
			Merge: "dns:\n  nameserver: [9.9.9.9]\n", Script: "function main(c) { return c }\n",
			MergeEnabled: false, ScriptEnabled: true,
		},
	})
}

// renderOverrides 渲染一帧覆写对话框。
func renderOverrides(
	st *dialog.Overrides, act dialog.OverridesActions,
) *mygoui.Tester {
	return mygoui.NewTester(func(c *mygoui.Context) {
		dialog.OverridesDialog(c, st, act)
	}, 1180, 760)
}

func TestOverrides_Closed_RendersNothing(t *testing.T) {
	st := &dialog.Overrides{Open: false}
	tt := renderOverrides(st, dialog.OverridesActions{})
	if tt.HasText(locales.OverridesTitle()) {
		t.Fatalf("未打开时不应渲染；文本 %q", tt.Texts())
	}
}

func TestOverrides_Open_ShowsScopesEditorsAndSwitches(t *testing.T) {
	st := newOverrides()
	st.Open = true
	tt := renderOverrides(st, dialog.OverridesActions{})

	for _, want := range []string{
		locales.OverridesTitle(), "机场 A",
		locales.OverridesGlobal(), locales.OverridesProfile(),
		locales.OverridesMerge(), locales.OverridesScript(),
		locales.OverridesEnableMerge(), locales.OverridesEnableScript(),
		locales.OverridesSave(), locales.OverridesClose(),
	} {
		if !tt.HasText(want) {
			t.Fatalf("缺少 %q；文本 %q", want, tt.Texts())
		}
	}
	if st.Global.MergeState == nil || st.Global.ScriptState == nil {
		t.Fatal("全局覆写编辑器未初始化")
	}
	if got := st.Global.MergeState.Buffer.String(); !strings.Contains(got, "enable: true") {
		t.Fatalf("全局 Merge 缓冲 = %q", got)
	}
	if st.Global.MergeState.ReadOnly || st.Global.ScriptState.ReadOnly {
		t.Fatal("覆写编辑器应可编辑")
	}
}

func TestOverrides_TabSwitch_ShowsProfileScope(t *testing.T) {
	st := newOverrides()
	st.Open = true
	tt := renderOverrides(st, dialog.OverridesActions{})

	if err := tt.Click(locales.OverridesProfile()); err != nil {
		t.Fatalf("切换到配置级: %v", err)
	}
	if st.Tab != 1 {
		t.Fatalf("Tab = %d, want 1", st.Tab)
	}
	if got := st.Profile.MergeState.Buffer.String(); !strings.Contains(got, "9.9.9.9") {
		t.Fatalf("配置级 Merge 缓冲 = %q", got)
	}
}

func TestOverrides_Save_PassesBothScopes(t *testing.T) {
	st := newOverrides()
	st.Open = true
	st.Global.MergeState.Buffer.Set("dns:\n  enable: false\n")
	st.Profile.ScriptState.Buffer.Set("function main(c) { c.ipv6 = false; return c }\n")
	st.Global.MergeEnabled = false
	st.Profile.ScriptEnabled = false

	var got dialog.OverridesValues
	tt := renderOverrides(st, dialog.OverridesActions{
		Save: func(v dialog.OverridesValues) error { got = v; return nil },
	})
	if err := tt.Click(locales.OverridesSave()); err != nil {
		t.Fatalf("点击保存: %v", err)
	}
	if got.UID != "u1" {
		t.Fatalf("UID = %q", got.UID)
	}
	if got.Global.Merge != "dns:\n  enable: false\n" || got.Global.MergeEnabled {
		t.Fatalf("全局值 = %+v", got.Global)
	}
	if !strings.Contains(got.Profile.Script, "ipv6") || got.Profile.ScriptEnabled {
		t.Fatalf("配置级值 = %+v", got.Profile)
	}
	if !st.Saved || st.Error != "" {
		t.Fatalf("保存成功后状态 = %+v", st)
	}
	if st.Global.MergeState.Buffer.Modified() || st.Profile.ScriptState.Buffer.Modified() {
		t.Fatal("保存成功后应标记为已保存")
	}
}

func TestOverrides_SaveError_ShowsStageAndLine(t *testing.T) {
	st := newOverrides()
	st.Open = true
	st.Global.MergeState.Buffer.Set("dns: [\n")
	tt := renderOverrides(st, dialog.OverridesActions{
		Save: func(dialog.OverridesValues) error {
			return errors.New("global-merge（第 2 行）: did not find expected node content")
		},
	})
	if err := tt.Click(locales.OverridesSave()); err != nil {
		t.Fatalf("点击保存: %v", err)
	}
	if !st.Open {
		t.Fatal("保存失败应保持打开")
	}
	if !strings.Contains(st.Error, "global-merge") || !strings.Contains(st.Error, "第 2 行") {
		t.Fatalf("Error = %q", st.Error)
	}
	if !tt.HasText(st.Error) {
		t.Fatalf("未显示错误；文本 %q", tt.Texts())
	}
	if !st.Global.MergeState.Buffer.Modified() {
		t.Fatal("保存失败应保持未保存状态")
	}
}

func TestOverrides_Toggles_UpdateFlags(t *testing.T) {
	st := newOverrides()
	st.Open = true
	tt := renderOverrides(st, dialog.OverridesActions{})

	if err := tt.Click(locales.OverridesEnableMerge()); err != nil {
		t.Fatalf("点击启用 Merge: %v", err)
	}
	if st.Global.MergeEnabled {
		t.Fatal("全局 Merge 开关应被关闭")
	}
	if err := tt.Click(locales.OverridesEnableScript()); err != nil {
		t.Fatalf("点击启用 Script: %v", err)
	}
	if !st.Global.ScriptEnabled {
		t.Fatal("全局 Script 开关应被打开")
	}
}

func TestOverrides_Close_CallsAction(t *testing.T) {
	st := newOverrides()
	st.Open = true
	closed := 0
	tt := renderOverrides(st, dialog.OverridesActions{Close: func() { closed++ }})
	if err := tt.Click(locales.OverridesClose()); err != nil {
		t.Fatalf("点击关闭: %v", err)
	}
	if closed != 1 {
		t.Fatalf("关闭回调次数 = %d, want 1", closed)
	}
}
