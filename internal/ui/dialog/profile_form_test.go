package dialog_test

import (
	"errors"
	"testing"

	mygoui "github.com/egoist/mygo/ui"

	"github.com/myclash/myclash/internal/ui/dialog"
	"github.com/myclash/myclash/locales"
)

// renderForm 渲染一帧订阅字段表单。
func renderForm(st *dialog.ProfileForm, act dialog.ProfileFormActions) *mygoui.Tester {
	view := func(c *mygoui.Context) {
		dialog.ProfileFormDialog(c, st, act)
	}
	return mygoui.NewTester(view, 720, 720)
}

func TestProfileForm_Closed_RendersNothing(t *testing.T) {
	st := &dialog.ProfileForm{Open: false}
	tt := renderForm(st, dialog.ProfileFormActions{})

	if tt.HasText(locales.ProfileFormTitle()) {
		t.Fatalf("未打开时不应渲染；文本 %q", tt.Texts())
	}
}

func TestProfileForm_Open_ShowsFieldsAndValues(t *testing.T) {
	st := &dialog.ProfileForm{
		Open: true, UID: "u1", Name: "机场 A", URL: "https://example.com/sub",
		Timeout: "30", Interval: "1440",
	}
	tt := renderForm(st, dialog.ProfileFormActions{})

	for _, want := range []string{
		locales.ProfileFormTitle(), locales.ProfileFormName(), locales.ProfileFormURL(),
		locales.ProfileFormTimeout(), locales.ProfileFormInterval(), locales.ProfileFormSave(),
		locales.ProfileFormCancel(), locales.ProfilesEditFields(),
	} {
		if !tt.HasText(want) {
			t.Fatalf("缺少 %q；文本 %q", want, tt.Texts())
		}
	}
}

func TestProfileForm_InvalidInterval_BlocksSave(t *testing.T) {
	st := &dialog.ProfileForm{
		Open: true, UID: "u1", Name: "A", URL: "https://example.com/sub",
		Timeout: "30", Interval: "60",
	}
	saved := 0
	tt := renderForm(st, dialog.ProfileFormActions{
		Save: func(dialog.ProfileFormValues) error { saved++; return nil },
	})

	if err := tt.Click(locales.ProfileFormSave()); err != nil {
		t.Fatalf("点击保存: %v", err)
	}
	if saved != 0 {
		t.Fatal("非法间隔不应发起保存")
	}
	if st.Error == "" || !tt.HasText(st.Error) {
		t.Fatalf("未显示校验原因；文本 %q", tt.Texts())
	}
	if !st.Open {
		t.Fatal("校验失败不应关闭表单")
	}
}

func TestProfileForm_ValidSubmit_PassesValues(t *testing.T) {
	st := &dialog.ProfileForm{
		Open: true, UID: "u1", Name: "A", Desc: "demo", URL: "https://example.com/sub",
		UserAgent: "ua", Icon: "https://example.com/i.png",
		Timeout: "45", Interval: "2880",
		WithProxy: true, IgnoreCert: true, AutoUpdate: true,
	}
	var got dialog.ProfileFormValues
	tt := renderForm(st, dialog.ProfileFormActions{
		Save: func(v dialog.ProfileFormValues) error { got = v; return nil },
	})

	if err := tt.Click(locales.ProfileFormSave()); err != nil {
		t.Fatalf("点击保存: %v", err)
	}
	if got.Name != "A" || got.Desc != "demo" || got.URL != "https://example.com/sub" {
		t.Fatalf("提交值 = %+v", got)
	}
	if got.Timeout != 45 || got.Interval != 2880 {
		t.Fatalf("数值 = %+v", got)
	}
	if !got.WithProxy || !got.IgnoreCert || !got.AutoUpdate || got.SelfProxy {
		t.Fatalf("开关 = %+v", got)
	}
	if st.Open {
		t.Fatal("保存成功后应关闭表单")
	}
}

func TestProfileForm_SaveError_StaysOpen(t *testing.T) {
	st := &dialog.ProfileForm{
		Open: true, UID: "u1", Name: "A", URL: "https://example.com/sub",
		Timeout: "30", Interval: "1440",
	}
	tt := renderForm(st, dialog.ProfileFormActions{
		Save: func(dialog.ProfileFormValues) error { return errors.New("磁盘写入失败") },
	})

	if err := tt.Click(locales.ProfileFormSave()); err != nil {
		t.Fatalf("点击保存: %v", err)
	}
	if st.Open != true {
		t.Fatal("保存失败应保持打开")
	}
	if !tt.HasText("磁盘写入失败") {
		t.Fatalf("未显示保存失败原因；文本 %q", tt.Texts())
	}
}
