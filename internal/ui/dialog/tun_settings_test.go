package dialog_test

import (
	"testing"

	mygoui "github.com/egoist/mygo/ui"

	"github.com/myclash/myclash/internal/app"
	"github.com/myclash/myclash/internal/ui/dialog"
	"github.com/myclash/myclash/locales"
)

// 注意：本文件的测试不使用 t.Parallel()。ui.NewTester 共享框架内部的字形
// 图集状态，多个 tester 并行渲染会触发数据竞争（见 docs/04 §11.3）。

// validTunView 返回一份合法的 TUN 设置快照值。
func validTunView() app.TunSettingsView {
	return app.TunSettingsView{
		Stack: "mips", AutoRoute: true, AutoDetectInterface: true,
		DNSHijack: []string{"any:53"}, MTU: 1500,
	}
}

// renderTun 渲染一帧 TUN 设置对话框。
func renderTun(st *dialog.TunSettings, act dialog.TunSettingsActions) *mygoui.Tester {
	return mygoui.NewTester(func(c *mygoui.Context) {
		dialog.TunSettingsDialog(c, st, act)
	}, 900, 700)
}

func TestTunSettings_ValidateAcceptsValidValues(t *testing.T) {
	st := dialog.NewTunSettings(validTunView())
	if !st.Validate() {
		t.Fatalf("合法值被拒：%+v", st.Errors)
	}
	values := st.Values()
	if values.MTU != 1500 || values.Stack != "mips" || len(values.DNSHijack) != 1 {
		t.Fatalf("解析结果 = %+v", values)
	}
}

func TestTunSettings_ValidateRejectsIllegalValues(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*dialog.TunSettings)
		field  string
	}{
		{"MTU 越界", func(s *dialog.TunSettings) { s.MTU = "100" }, "mtu"},
		{"MTU 非数字", func(s *dialog.TunSettings) { s.MTU = "abc" }, "mtu"},
		{"非法协议栈", func(s *dialog.TunSettings) { s.Stack = "bogus" }, "stack"},
		{"非法 DNS 劫持", func(s *dialog.TunSettings) { s.DNSHijack = "any:53\nbad" }, "dns"},
		{"非法 CIDR", func(s *dialog.TunSettings) { s.RouteExclude = "10.0.0.0/8\nnope" }, "cidr"},
	}
	for _, c := range cases {
		st := dialog.NewTunSettings(validTunView())
		c.mutate(&st)
		if st.Validate() {
			t.Fatalf("%s: 应拒绝", c.name)
		}
		if st.Errors[c.field] == "" {
			t.Fatalf("%s: 缺少字段错误 %q（%+v）", c.name, c.field, st.Errors)
		}
	}
}

func TestTunSettings_AllowsEmptyMTUAndEmptyLists(t *testing.T) {
	st := dialog.NewTunSettings(app.TunSettingsView{Stack: "gvisor"})
	st.DNSHijack = ""
	st.RouteExclude = "\n\n"
	if !st.Validate() {
		t.Fatalf("空值应合法：%+v", st.Errors)
	}
	values := st.Values()
	if values.MTU != 0 || len(values.DNSHijack) != 0 || len(values.RouteExclude) != 0 {
		t.Fatalf("空值解析 = %+v", values)
	}
}

func TestTunSettings_AcceptsSchemePrefixedDNS(t *testing.T) {
	st := dialog.NewTunSettings(validTunView())
	st.DNSHijack = "any:53\ntcp://any:53\nudp://1.1.1.1:53"
	if !st.Validate() {
		t.Fatalf("带协议的 DNS 劫持应合法：%+v", st.Errors)
	}
	if got := st.Values().DNSHijack; len(got) != 3 {
		t.Fatalf("DNS 列表 = %v", got)
	}
}

func TestTunSettingsDialog_ShowsInlineErrorsAndBlocksSave(t *testing.T) {
	st := dialog.NewTunSettings(validTunView())
	st.Open = true
	st.MTU = "100"

	saved := false
	tt := renderTun(&st, dialog.TunSettingsActions{Save: func(dialog.TunSettingsValues) error {
		saved = true
		return nil
	}})
	if !tt.HasText(locales.TunErrorMTU()) {
		t.Fatalf("缺少 MTU 行内错误；文本 %q", tt.Texts())
	}
	_ = tt.Click(locales.TunSave())
	if saved {
		t.Fatal("校验失败时保存按钮应被禁用")
	}
	if !st.Open {
		t.Fatal("校验失败时对话框应保持打开")
	}
}

func TestTunSettingsDialog_SavesValidValues(t *testing.T) {
	st := dialog.NewTunSettings(validTunView())
	st.Open = true

	var got dialog.TunSettingsValues
	tt := renderTun(&st, dialog.TunSettingsActions{Save: func(v dialog.TunSettingsValues) error {
		got = v
		return nil
	}})
	if err := tt.Click(locales.TunSave()); err != nil {
		t.Fatalf("点击保存: %v", err)
	}
	if got.Stack != "mips" || got.MTU != 1500 || !got.AutoRoute {
		t.Fatalf("保存值 = %+v", got)
	}
	if st.Open {
		t.Fatal("保存成功后应关闭对话框")
	}
}

func TestTunSettingsDialog_KeepsOpenOnSaveError(t *testing.T) {
	st := dialog.NewTunSettings(validTunView())
	st.Open = true

	tt := renderTun(&st, dialog.TunSettingsActions{Save: func(dialog.TunSettingsValues) error {
		return errSaveFailed
	}})
	if err := tt.Click(locales.TunSave()); err != nil {
		t.Fatalf("点击保存: %v", err)
	}
	if !st.Open {
		t.Fatal("保存失败应保留对话框")
	}
}

// errSaveFailed 是保存失败的测试错误。
var errSaveFailed = testError("save failed")

// testError 是最小的 error 实现。
type testError string

// Error 实现 error 接口。
func (e testError) Error() string { return string(e) }
