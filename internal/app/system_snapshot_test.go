package app

import (
	"strings"
	"testing"
	"time"

	"github.com/myclash/myclash/internal/config/uistate"
	"github.com/myclash/myclash/internal/config/verge"
)

func TestDefaultSnapshot_SystemDefaults(t *testing.T) {
	t.Parallel()

	sys := DefaultSnapshot().System
	if sys.Mode.Preference != ModeEmbedded || sys.Mode.Actual != ModeEmbedded {
		t.Fatalf("默认模式 = %+v", sys.Mode)
	}
	if !sys.Guard.Enabled || sys.Guard.IntervalSeconds != verge.DefaultProxyGuardDuration {
		t.Fatalf("默认守卫 = %+v", sys.Guard)
	}
	if sys.Tun.Settings.Stack != verge.DefaultTunStack || len(sys.Tun.Settings.DNSHijack) != 1 {
		t.Fatalf("默认 TUN = %+v", sys.Tun.Settings)
	}
	if sys.Service.State() != ServiceNotInstalled {
		t.Fatalf("默认服务状态 = %q", sys.Service.State())
	}
}

func TestServiceView_State(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name string
		view ServiceView
		want string
	}{
		{"未安装", ServiceView{}, ServiceNotInstalled},
		{"已安装未运行", ServiceView{Installed: true}, ServiceInstalledNotRunning},
		{"版本不匹配", ServiceView{Installed: true, Running: true, VersionMatch: false}, ServiceNeedsRepair},
		{"运行中", ServiceView{Installed: true, Running: true, VersionMatch: true}, ServiceRunning},
		{"动作中", ServiceView{Installed: true, Running: true, VersionMatch: true, Busy: true}, ServiceBusy},
		{"失败但仍未安装", ServiceView{Installed: false, ErrorKind: "noPrivilege"}, ServiceNotInstalled},
	}
	for _, c := range cases {
		if got := c.view.State(); got != c.want {
			t.Fatalf("%s: State() = %q, want %q", c.name, got, c.want)
		}
	}
	if !(ServiceView{Installed: true, Running: true, VersionMatch: true}).Usable() {
		t.Fatal("运行中且版本一致应可用")
	}
	if (ServiceView{Installed: true, Running: true}).Usable() {
		t.Fatal("版本不匹配不应可用")
	}
}

func TestAddFailure_DedupAndCap(t *testing.T) {
	t.Parallel()

	a := New()
	a.AddFailure(PendingFailure{ID: "core:start", Kind: uistate.FailureKindCore, Message: "第一次", At: 100})
	a.AddFailure(PendingFailure{ID: "core:start", Kind: uistate.FailureKindCore, Message: "第二次", At: 200})
	list := a.Failures()
	if len(list) != 1 || list[0].Message != "第二次" || list[0].At != 200 {
		t.Fatalf("去重失败：%+v", list)
	}

	for i := 0; i < maxCoreFailures+3; i++ {
		a.AddFailure(PendingFailure{
			ID: string(rune('a' + i)), Kind: uistate.FailureKindCore, Message: "core", At: int64(1000 + i),
		})
	}
	count := 0
	for _, f := range a.Failures() {
		if f.Kind == uistate.FailureKindCore {
			count++
		}
	}
	if count != maxCoreFailures {
		t.Fatalf("core 类失败项 = %d, want %d", count, maxCoreFailures)
	}

	for i := 0; i < maxPendingFailures+10; i++ {
		a.AddFailure(PendingFailure{
			ID:   "net:" + strings.Repeat("x", i%3) + string(rune('A'+i%26)) + string(rune('0'+i%10)),
			Kind: uistate.FailureKindNetwork, Message: "net", At: int64(2000 + i),
		})
	}
	if got := len(a.Failures()); got > maxPendingFailures {
		t.Fatalf("失败项 = %d, want ≤ %d", got, maxPendingFailures)
	}
}

func TestResolveFailure_HidesAndPersists(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	a := New()
	a.SetDataDir(dir)
	a.AddFailure(PendingFailure{ID: "tun:enable", Kind: uistate.FailureKindTun, Message: "无法接管"})
	if len(a.Failures()) != 1 {
		t.Fatalf("失败项未记录：%+v", a.Failures())
	}
	a.ResolveFailure("tun:enable")
	if len(a.Failures()) != 0 {
		t.Fatalf("已解决项不应展示：%+v", a.Failures())
	}

	st, err := uistate.Load(uistate.Path(dir))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if len(st.System.Failures) != 1 || !st.System.Failures[0].Resolved {
		t.Fatalf("持久化未记录解决状态：%+v", st.System.Failures)
	}

	// 新实例读取同一数据目录：已解决项应被跳过。
	b := New()
	b.SetDataDir(dir)
	if len(b.Failures()) != 0 {
		t.Fatalf("已解决项被重新载入：%+v", b.Failures())
	}
}

func TestLoadFailures_SkipsResolvedAndInvalid(t *testing.T) {
	t.Parallel()

	a := newTestApp()
	a.LoadFailures([]uistate.FailureRecord{
		{ID: "core:start", Kind: uistate.FailureKindCore, Message: "崩溃"},
		{ID: "old", Kind: uistate.FailureKindGuard, Resolved: true},
		{ID: "", Kind: uistate.FailureKindTun},
	})
	list := a.Failures()
	if len(list) != 1 || list[0].ID != "core:start" {
		t.Fatalf("载入结果 = %+v", list)
	}
	a.flush()
	if got := a.Snapshot().System.Failures; len(got) != 1 {
		t.Fatalf("快照未同步：%+v", got)
	}
}

func TestSetDataDir_LoadsModeAndTunPreferences(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	cfg := verge.Default()
	cfg.EnableTunMode = true
	cfg.Tun.Stack = verge.TunStackGvisor
	cfg.ProxyGuardDuration = 45
	cfg.EnableProxyGuard = verge.Bool(false)
	if err := verge.Save(verge.Path(dir), cfg); err != nil {
		t.Fatalf("Save verge: %v", err)
	}
	state := uistate.Default()
	state.System.Mode = uistate.SystemModeService
	if err := uistate.Save(uistate.Path(dir), state); err != nil {
		t.Fatalf("Save uistate: %v", err)
	}

	a := newTestApp()
	a.SetDataDir(dir)
	a.flush()
	snap := a.Snapshot().System
	if snap.Mode.Preference != ModeService {
		t.Fatalf("模式偏好 = %q", snap.Mode.Preference)
	}
	if snap.Mode.Actual != ModeEmbedded {
		t.Fatalf("首次启动的实际模式应为进程内，得到 %q", snap.Mode.Actual)
	}
	if !snap.Tun.Enabled || snap.Tun.Settings.Stack != verge.TunStackGvisor {
		t.Fatalf("TUN 偏好未载入：%+v", snap.Tun)
	}
	if snap.Guard.Enabled || snap.Guard.IntervalSeconds != 45 {
		t.Fatalf("守卫偏好未载入：%+v", snap.Guard)
	}
}

func TestNotifyEvent_DedupWindow(t *testing.T) {
	t.Parallel()

	a := New()
	rec := &notificationRecorder{}
	a.SetNotifyFunc(rec.record)
	now := time.Unix(1_700_000_000, 0)
	a.now = func() time.Time { return now }

	a.notifyEvent("tun:autoOff", "TUN 已关闭", "服务不可用")
	a.notifyEvent("tun:autoOff", "TUN 已关闭", "服务不可用")
	if got := len(rec.list()); got != 1 {
		t.Fatalf("10 分钟内重复通知 = %d, want 1", got)
	}

	now = now.Add(notificationDedupWindow + time.Second)
	a.notifyEvent("tun:autoOff", "TUN 已关闭", "服务不可用")
	if got := len(rec.list()); got != 2 {
		t.Fatalf("去重窗口过后应再通知，得到 %d", got)
	}

	a.notifyEvent("guard:stopped", "守卫已停止", "连续失败")
	if got := len(rec.list()); got != 3 {
		t.Fatalf("不同事件键应各自通知，得到 %d", got)
	}

	a.resetNotification("tun:autoOff")
	a.notifyEvent("tun:autoOff", "TUN 已关闭", "服务不可用")
	if got := len(rec.list()); got != 4 {
		t.Fatalf("重置后应再次通知，得到 %d", got)
	}
}

func TestNotifyEvent_NilSenderIsSafe(t *testing.T) {
	t.Parallel()

	a := New()
	a.SetNotifyFunc(nil)
	a.notifyEvent("core:crash", "内核崩溃", "已降级")
	a.SetNotifyFunc(func(string, string) {})
	a.SetIfaceLister(func() ([]string, error) { return []string{"utun3"}, nil })
	names, err := a.ifaceLister()
	if err != nil || len(names) != 1 || names[0] != "utun3" {
		t.Fatalf("ifaceLister = %v, %v", names, err)
	}
}

func TestTunSettingsView_RoundTrip(t *testing.T) {
	t.Parallel()

	in := verge.TunSettings{
		Stack: "mixed", Device: "utun9", AutoRoute: true,
		RouteExcludeAddress: []string{"10.0.0.0/8"}, StrictRoute: true,
		AutoDetectInterface: true, DNSHijack: []string{"any:53"}, DNSMode: "fake-ip",
		MTU: 1400, AutoRedirect: true,
	}
	view := tunSettingsView(in)
	back := vergeTunSettings(view)
	if back.Stack != in.Stack || back.Device != in.Device || back.MTU != in.MTU ||
		back.AutoRedirect != in.AutoRedirect || len(back.DNSHijack) != 1 {
		t.Fatalf("往返不一致：%+v vs %+v", back, in)
	}
	// 切片必须深拷贝，界面改草稿不能污染配置。
	view.DNSHijack[0] = "1.1.1.1:53"
	if in.DNSHijack[0] != "any:53" {
		t.Fatal("DNSHijack 与源数据共享底层数组")
	}
}
