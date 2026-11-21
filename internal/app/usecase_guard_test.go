package app

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/myclash/myclash/internal/config/store"
	"github.com/myclash/myclash/internal/config/uistate"
	"github.com/myclash/myclash/internal/config/verge"
	"github.com/myclash/myclash/internal/errs"
	"github.com/myclash/myclash/internal/net/guard"
	"github.com/myclash/myclash/internal/net/sysproxy"
)

// guardProxy 是并发安全的系统代理替身。
type guardProxy struct {
	mu        sync.Mutex
	status    sysproxy.Status
	enableErr error
	curErr    error
	enables   []sysproxy.Config
}

// Enable 记录写入。
func (p *guardProxy) Enable(_ context.Context, cfg sysproxy.Config) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.enables = append(p.enables, cfg)
	return p.enableErr
}

// Disable 记录关闭。
func (p *guardProxy) Disable(context.Context) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.status = sysproxy.Status{}
	return p.enableErr
}

// Current 返回当前状态。
func (p *guardProxy) Current(context.Context) (sysproxy.Status, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.status, p.curErr
}

// enableCount 返回写入次数。
func (p *guardProxy) enableCount() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return len(p.enables)
}

// guardApp 创建带守卫依赖的应用。
func guardApp(t *testing.T, proxy *guardProxy) (*App, string) {
	t.Helper()
	dir := t.TempDir()
	a := newTestApp()
	a.SetDataDir(dir)
	a.SetSysproxy(proxy, DefaultProxyHost, DefaultProxyPort)
	t.Cleanup(func() { waitAppIdle(t, a) })
	return a, dir
}

// saveGuardPrefs 写入守卫偏好。
func saveGuardPrefs(t *testing.T, dir string, enabled bool) {
	t.Helper()
	cfg, err := verge.Load(verge.Path(dir))
	if err != nil {
		t.Fatalf("读取 verge: %v", err)
	}
	cfg.EnableProxyGuard = verge.Bool(enabled)
	cfg.ProxyGuardDuration = 30
	if err := verge.Save(verge.Path(dir), cfg); err != nil {
		t.Fatalf("写 verge: %v", err)
	}
}

func TestStartProxyGuard_RewritesMismatch(t *testing.T) {
	t.Parallel()

	proxy := &guardProxy{status: sysproxy.Status{Enabled: false}}
	a, dir := guardApp(t, proxy)
	saveGuardPrefs(t, dir, true)
	a.proxyDesired.Store(true)

	a.StartProxyGuard(context.Background())
	t.Cleanup(func() { a.StopProxyGuard("") })
	if err := a.CheckProxyGuardOnce(context.Background()); err != nil {
		t.Fatalf("CheckProxyGuardOnce: %v", err)
	}
	if proxy.enableCount() != 1 {
		t.Fatalf("未重写系统代理：%d", proxy.enableCount())
	}
	if _, err := os.Stat(filepath.Join(dir, "sysproxy.active")); err != nil {
		t.Fatalf("守卫恢复后未写入 sysproxy.active 标记：%v", err)
	}
	a.flush()
	gd := a.Snapshot().System.Guard
	if !gd.Enabled || gd.IntervalSeconds != 30 {
		t.Fatalf("守卫状态 = %+v", gd)
	}
}

func TestStartProxyGuard_SkipsWhenSysproxyNotEnabled(t *testing.T) {
	t.Parallel()

	proxy := &guardProxy{status: sysproxy.Status{Enabled: false}}
	a, dir := guardApp(t, proxy)
	saveGuardPrefs(t, dir, true)

	a.StartProxyGuard(context.Background())
	t.Cleanup(func() { a.StopProxyGuard("") })
	if err := a.CheckProxyGuardOnce(context.Background()); err != nil {
		t.Fatalf("CheckProxyGuardOnce: %v", err)
	}
	if proxy.enableCount() != 0 {
		t.Fatalf("未主动开启系统代理时守卫不应自动开启：%d", proxy.enableCount())
	}
	if _, err := os.Stat(filepath.Join(dir, "sysproxy.active")); !os.IsNotExist(err) {
		t.Fatalf("未开启系统代理时不应写入标记：%v", err)
	}
}

func TestProxyGuard_DisableSysproxyStopsGuardRestore(t *testing.T) {
	t.Parallel()

	proxy := &guardProxy{status: sysproxy.Status{Enabled: false}}
	a, dir := guardApp(t, proxy)
	saveGuardPrefs(t, dir, true)
	a.StartProxyGuard(context.Background())
	t.Cleanup(func() { a.StopProxyGuard("") })

	a.ApplySysproxy(true)
	waitSnapshot(t, a, func(s Snapshot) bool { return !s.Sysproxy.Busy && s.Sysproxy.Enabled })

	// 模拟外部清空系统代理并删掉标记，守卫应自动恢复并重写标记。
	proxy.mu.Lock()
	proxy.status = sysproxy.Status{Enabled: false}
	proxy.mu.Unlock()
	_ = os.Remove(filepath.Join(dir, "sysproxy.active"))

	if err := a.CheckProxyGuardOnce(context.Background()); err != nil {
		t.Fatalf("外部改写后 CheckProxyGuardOnce: %v", err)
	}
	if proxy.enableCount() != 2 {
		t.Fatalf("外部改写后未恢复系统代理：enableCount = %d, want 2", proxy.enableCount())
	}
	if _, err := os.Stat(filepath.Join(dir, "sysproxy.active")); err != nil {
		t.Fatalf("守卫恢复后缺少退出清理标记：%v", err)
	}

	// 用户主动关闭系统代理后，守卫不得再次自动开启。
	a.ApplySysproxy(false)
	waitSnapshot(t, a, func(s Snapshot) bool { return !s.Sysproxy.Busy && !s.Sysproxy.Enabled })

	if err := a.CheckProxyGuardOnce(context.Background()); err != nil {
		t.Fatalf("用户关闭后 CheckProxyGuardOnce: %v", err)
	}
	if proxy.enableCount() != 2 {
		t.Fatalf("用户关闭系统代理后守卫不应再次开启：enableCount = %d, want 2", proxy.enableCount())
	}
}

func TestStartProxyGuard_MatchesNoWrite(t *testing.T) {
	t.Parallel()

	proxy := &guardProxy{status: sysproxy.Status{
		Enabled: true, Host: DefaultProxyHost, Port: DefaultProxyPort,
	}}
	a, dir := guardApp(t, proxy)
	saveGuardPrefs(t, dir, true)
	a.proxyDesired.Store(true)
	a.StartProxyGuard(context.Background())
	t.Cleanup(func() { a.StopProxyGuard("") })

	if err := a.CheckProxyGuardOnce(context.Background()); err != nil {
		t.Fatalf("CheckOnce: %v", err)
	}
	if proxy.enableCount() != 0 {
		t.Fatal("一致时不应重写")
	}
}

func TestStartProxyGuard_DisabledPreference(t *testing.T) {
	t.Parallel()

	proxy := &guardProxy{}
	a, dir := guardApp(t, proxy)
	saveGuardPrefs(t, dir, false)

	a.StartProxyGuard(context.Background())
	if err := a.CheckProxyGuardOnce(context.Background()); err != nil {
		t.Fatalf("关闭时不应报错：%v", err)
	}
	if proxy.enableCount() != 0 {
		t.Fatal("关闭时不应写入")
	}
	a.flush()
	if a.Snapshot().System.Guard.Enabled {
		t.Fatalf("关闭时 Guard.Enabled 应为 false：%+v", a.Snapshot().System.Guard)
	}
}

func TestStopProxyGuard_PersistsStopped(t *testing.T) {
	t.Parallel()

	proxy := &guardProxy{status: sysproxy.Status{Enabled: true, Host: DefaultProxyHost, Port: DefaultProxyPort}}
	a, dir := guardApp(t, proxy)
	saveGuardPrefs(t, dir, true)
	a.StartProxyGuard(context.Background())

	a.StopProxyGuard(guard.StopReasonDisabled)
	a.flush()
	gd := a.Snapshot().System.Guard
	if !gd.Stopped || gd.StopReason != guard.StopReasonDisabled {
		t.Fatalf("守卫状态 = %+v", gd)
	}
	st, err := uistate.Load(uistate.Path(dir))
	if err != nil {
		t.Fatalf("读取 ui_state: %v", err)
	}
	if !st.System.GuardStopped {
		t.Fatal("停止原因未持久化")
	}
}

func TestProxyGuard_RepeatedFailuresStopAndNotifyOnce(t *testing.T) {
	t.Parallel()

	proxy := &guardProxy{
		status:    sysproxy.Status{Enabled: false},
		enableErr: errors.New("no permission"),
	}
	a, dir := guardApp(t, proxy)
	saveGuardPrefs(t, dir, true)
	a.proxyDesired.Store(true)
	rec := &notificationRecorder{}
	a.SetNotifyFunc(rec.record)
	a.StartProxyGuard(context.Background())

	for i := 0; i < 3; i++ {
		_ = a.CheckProxyGuardOnce(context.Background())
	}
	a.flush()
	gd := a.Snapshot().System.Guard
	if !gd.Stopped || gd.StopReason != guard.StopReasonRepeatedFailure {
		t.Fatalf("守卫状态 = %+v", gd)
	}
	if len(rec.list()) != 1 {
		t.Fatalf("通知次数 = %d, want 1", len(rec.list()))
	}
	found := false
	for _, f := range a.Failures() {
		if f.ID == failureGuardStopped && f.Action == uistate.FailureActionReenableGuard {
			found = true
		}
	}
	if !found {
		t.Fatalf("缺少守卫失败项：%+v", a.Failures())
	}
}

func TestReenableProxyGuard_ClearsStopped(t *testing.T) {
	t.Parallel()

	proxy := &guardProxy{status: sysproxy.Status{Enabled: true, Host: DefaultProxyHost, Port: DefaultProxyPort}}
	a, dir := guardApp(t, proxy)
	rec := &notificationRecorder{}
	a.SetNotifyFunc(rec.record)
	saveGuardPrefs(t, dir, true)
	a.StartProxyGuard(context.Background())
	a.handleGuardStopped(guard.StopReasonRepeatedFailure)

	if err := a.ReenableProxyGuard(); err != nil {
		t.Fatalf("ReenableProxyGuard: %v", err)
	}
	a.flush()
	gd := a.Snapshot().System.Guard
	if gd.Stopped || gd.StopReason != "" {
		t.Fatalf("守卫状态 = %+v", gd)
	}
	for _, f := range a.Failures() {
		if f.ID == failureGuardStopped {
			t.Fatalf("失败项未解决：%+v", f)
		}
	}
	st, err := uistate.Load(uistate.Path(dir))
	if err != nil {
		t.Fatalf("读取 ui_state: %v", err)
	}
	if st.System.GuardStopped {
		t.Fatal("GuardStopped 未清零")
	}
	a.StopProxyGuard("")
}

func TestSetProxyGuardEnabled_TogglesPreference(t *testing.T) {
	t.Parallel()

	proxy := &guardProxy{status: sysproxy.Status{Enabled: true, Host: DefaultProxyHost, Port: DefaultProxyPort}}
	a, dir := guardApp(t, proxy)
	saveGuardPrefs(t, dir, false)

	if err := a.SetProxyGuardEnabled(false); err != nil {
		t.Fatalf("关闭守卫: %v", err)
	}
	cfg, err := verge.Load(verge.Path(dir))
	if err != nil {
		t.Fatalf("读取 verge: %v", err)
	}
	if cfg.ProxyGuardEnabled() {
		t.Fatal("关闭后偏好仍为开启")
	}
	if err := a.SetProxyGuardEnabled(true); err != nil {
		t.Fatalf("启用守卫: %v", err)
	}
	cfg, err = verge.Load(verge.Path(dir))
	if err != nil {
		t.Fatalf("读取 verge: %v", err)
	}
	if !cfg.ProxyGuardEnabled() {
		t.Fatal("启用后偏好未写入")
	}
	a.StopProxyGuard("")
}

func TestSetProxyGuardInterval_ClampsAndPersists(t *testing.T) {
	t.Parallel()

	proxy := &guardProxy{status: sysproxy.Status{Enabled: true, Host: DefaultProxyHost, Port: DefaultProxyPort}}
	a, dir := guardApp(t, proxy)
	saveGuardPrefs(t, dir, true)

	if err := a.SetProxyGuardInterval(1); err != nil {
		t.Fatalf("设置周期: %v", err)
	}
	cfg, _ := verge.Load(verge.Path(dir))
	if cfg.ProxyGuardDuration != 5 {
		t.Fatalf("下限 = %d, want 5", cfg.ProxyGuardDuration)
	}
	if err := a.SetProxyGuardInterval(1000); err != nil {
		t.Fatalf("设置周期: %v", err)
	}
	cfg, _ = verge.Load(verge.Path(dir))
	if cfg.ProxyGuardDuration != 300 {
		t.Fatalf("上限 = %d, want 300", cfg.ProxyGuardDuration)
	}
	a.StopProxyGuard("")
}

func TestApplySysproxy_NoPrivilegeFallsBackToService(t *testing.T) {
	t.Parallel()

	proxy := &guardProxy{enableErr: errs.Wrap(errs.KindNoPrivilege, "写入系统代理",
		errors.New("permission denied"))}
	a, _ := guardApp(t, proxy)
	svc := &fakePrivilege{version: "0.1.0", protoVersion: 1}
	a.SetServiceClient(svc)

	a.ApplySysproxy(true)
	waitSnapshot(t, a, func(s Snapshot) bool { return !s.Sysproxy.Busy })
	if svc.setProxyCount() != 1 {
		t.Fatalf("经服务重试次数 = %d, want 1", svc.setProxyCount())
	}
	if !a.Snapshot().Sysproxy.Enabled {
		t.Fatalf("回退成功后应回显开启：%+v", a.Snapshot().Sysproxy)
	}
}

func TestApplySysproxy_OtherErrorDoesNotFallBack(t *testing.T) {
	t.Parallel()

	proxy := &guardProxy{enableErr: errs.Wrap(errs.KindTimeout, "写入系统代理",
		errors.New("timeout"))}
	a, _ := guardApp(t, proxy)
	svc := &fakePrivilege{version: "0.1.0", protoVersion: 1}
	a.SetServiceClient(svc)

	a.ApplySysproxy(true)
	waitSnapshot(t, a, func(s Snapshot) bool { return !s.Sysproxy.Busy })
	if svc.setProxyCount() != 0 {
		t.Fatalf("非权限错误不应转投服务：%d", svc.setProxyCount())
	}
	if a.Snapshot().Sysproxy.Kind != string(errs.KindTimeout) {
		t.Fatalf("Kind = %q", a.Snapshot().Sysproxy.Kind)
	}
}

func TestApplySysproxy_NoPrivilegeWithoutServiceKeepsFailure(t *testing.T) {
	t.Parallel()

	proxy := &guardProxy{enableErr: errs.Wrap(errs.KindNoPrivilege, "写入系统代理",
		errors.New("denied"))}
	a, _ := guardApp(t, proxy)
	a.ApplySysproxy(true)
	waitSnapshot(t, a, func(s Snapshot) bool { return !s.Sysproxy.Busy })
	if a.Snapshot().Sysproxy.Kind != string(errs.KindNoPrivilege) {
		t.Fatalf("Kind = %q", a.Snapshot().Sysproxy.Kind)
	}
	if len(a.Failures()) == 0 {
		t.Fatal("权限失败应写入失败项")
	}
}

func TestRetryFailure_ReenableGuard(t *testing.T) {
	t.Parallel()

	proxy := &guardProxy{status: sysproxy.Status{Enabled: true, Host: DefaultProxyHost, Port: DefaultProxyPort}}
	a, dir := guardApp(t, proxy)
	a.SetNotifyFunc((&notificationRecorder{}).record)
	saveGuardPrefs(t, dir, true)
	a.StartProxyGuard(context.Background())
	a.handleGuardStopped(guard.StopReasonRepeatedFailure)

	if err := a.RetryFailure(failureGuardStopped); err != nil {
		t.Fatalf("RetryFailure: %v", err)
	}
	a.flush()
	if a.Snapshot().System.Guard.Stopped {
		t.Fatal("重试后守卫仍在停止状态")
	}
	if err := a.RetryFailure("absent"); err == nil {
		t.Fatal("不存在的失败项应报错")
	}
	a.StopProxyGuard("")
}

func TestRetryFailure_UnknownAction(t *testing.T) {
	t.Parallel()

	a := newTestApp()
	a.AddFailure(PendingFailure{ID: "custom", Kind: "tun", Message: "x", Action: "runCommand"})
	if err := a.RetryFailure("custom"); err == nil {
		t.Fatal("未知动作应报错")
	} else if errs.KindOf(err) != errs.KindUnsupported {
		t.Fatalf("KindOf = %q", errs.KindOf(err))
	}
}

func TestSysproxyMarker_AndDataDir(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	path := filepath.Join(dir, "sysproxy.active")
	if err := store.WriteFileAtomic(path, []byte("1\n"), 0o600); err != nil {
		t.Fatalf("写标记: %v", err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("标记不存在：%v", err)
	}
	a := newTestApp()
	a.SetDataDir(dir)
	a.writeSysproxyMarker(false)
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("标记未删除")
	}
}

func TestProxyGuardState_WithoutGuard(t *testing.T) {
	t.Parallel()

	a := newTestApp()
	if state := a.ProxyGuardState(); state.Enabled {
		t.Fatalf("未启动时应为空状态：%+v", state)
	}
	if err := a.CheckProxyGuardOnce(context.Background()); err != nil {
		t.Fatalf("未启动时 CheckOnce 应安全：%v", err)
	}
}

func TestAppendNote_DedupesAndCaps(t *testing.T) {
	t.Parallel()

	notes := appendNote(nil, "a")
	notes = appendNote(notes, "a")
	if len(notes) != 1 {
		t.Fatalf("去重失败：%v", notes)
	}
	for i := 0; i < 10; i++ {
		notes = appendNote(notes, "note"+string(rune('a'+i)))
	}
	if len(notes) != 5 {
		t.Fatalf("提示上限 = %d, want 5", len(notes))
	}
	if notes[len(notes)-1] != "notej" {
		t.Fatalf("应保留最新提示：%v", notes)
	}
}
