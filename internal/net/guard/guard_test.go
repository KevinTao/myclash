package guard

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/myclash/myclash/internal/net/sysproxy"
)

// fakeController 记录守卫的读写调用。
type fakeController struct {
	mu          sync.Mutex
	current     sysproxy.Status
	currentErr  error
	enableErr   error
	enabled     []sysproxy.Config
	currentCall int
}

// Current 返回预设状态。
func (f *fakeController) Current(context.Context) (sysproxy.Status, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.currentCall++
	return f.current, f.currentErr
}

// Enable 记录写入的配置。
func (f *fakeController) Enable(_ context.Context, cfg sysproxy.Config) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.enabled = append(f.enabled, cfg)
	return f.enableErr
}

// enableCount 返回写入次数。
func (f *fakeController) enableCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.enabled)
}

// testClock 是可手动推进的时钟。
type testClock struct {
	mu sync.Mutex
	t  time.Time
}

// Now 返回当前时间。
func (c *testClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.t
}

// Advance 推进时间。
func (c *testClock) Advance(d time.Duration) {
	c.mu.Lock()
	c.t = c.t.Add(d)
	c.mu.Unlock()
}

// expectedConfig 返回测试用的期望代理。
func expectedConfig() sysproxy.Config {
	return sysproxy.Config{Host: "127.0.0.1", Port: 7897, Bypass: []string{"localhost"}}
}

// newGuard 创建带假控制器与测试时钟的守卫。
func newGuard(t *testing.T, ctrl *fakeController, clock *testClock) *Guard {
	t.Helper()
	return New(Options{
		Controller: ctrl,
		Expected:   expectedConfig,
		Interval:   time.Hour,
		Now:        clock.Now,
	})
}

func TestCheckOnce_MismatchRewrites(t *testing.T) {
	t.Parallel()

	ctrl := &fakeController{current: sysproxy.Status{Enabled: false}}
	clock := &testClock{t: time.Unix(1_700_000_000, 0)}
	g := newGuard(t, ctrl, clock)

	if err := g.CheckOnce(context.Background()); err != nil {
		t.Fatalf("CheckOnce: %v", err)
	}
	if ctrl.enableCount() != 1 {
		t.Fatalf("未重写系统代理：%d", ctrl.enableCount())
	}
	cfg := ctrl.enabled[0]
	if cfg.Host != "127.0.0.1" || cfg.Port != 7897 || len(cfg.Bypass) != 1 {
		t.Fatalf("写入配置 = %+v", cfg)
	}
	state := g.State()
	if state.Failures != 0 || state.LastRestore.IsZero() || state.LastCheck.IsZero() {
		t.Fatalf("状态 = %+v", state)
	}
}

func TestCheckOnce_MatchDoesNothing(t *testing.T) {
	t.Parallel()

	ctrl := &fakeController{current: sysproxy.Status{Enabled: true, Host: "127.0.0.1", Port: 7897}}
	clock := &testClock{t: time.Unix(1_700_000_000, 0)}
	g := newGuard(t, ctrl, clock)

	if err := g.CheckOnce(context.Background()); err != nil {
		t.Fatalf("CheckOnce: %v", err)
	}
	if ctrl.enableCount() != 0 {
		t.Fatal("一致时不应重写")
	}
	if g.State().LastCheck.IsZero() {
		t.Fatal("一致时也应更新 LastCheck")
	}
}

func TestCheckOnce_WrongPortRewrites(t *testing.T) {
	t.Parallel()

	ctrl := &fakeController{current: sysproxy.Status{Enabled: true, Host: "127.0.0.1", Port: 1080}}
	clock := &testClock{t: time.Unix(1_700_000_000, 0)}
	g := newGuard(t, ctrl, clock)
	if err := g.CheckOnce(context.Background()); err != nil {
		t.Fatalf("CheckOnce: %v", err)
	}
	if ctrl.enableCount() != 1 {
		t.Fatal("端口不一致应重写")
	}
}

func TestCheckOnce_OfflineSkips(t *testing.T) {
	t.Parallel()

	ctrl := &fakeController{current: sysproxy.Status{Enabled: false}}
	clock := &testClock{t: time.Unix(1_700_000_000, 0)}
	g := New(Options{
		Controller: ctrl, Expected: expectedConfig, Interval: time.Hour,
		Online: func() bool { return false }, Now: clock.Now,
	})
	if err := g.CheckOnce(context.Background()); !errors.Is(err, ErrOffline) {
		t.Fatalf("err = %v, want ErrOffline", err)
	}
	if ctrl.enableCount() != 0 || ctrl.currentCall != 0 {
		t.Fatal("离线时不应读写系统代理")
	}
	if !g.State().LastCheck.IsZero() {
		t.Fatal("离线时不应更新 LastCheck")
	}
	if g.State().Failures != 0 {
		t.Fatal("离线不应计入失败")
	}
}

func TestCheckOnce_ShouldGuardFalseSkipsAndResumes(t *testing.T) {
	t.Parallel()

	ctrl := &fakeController{current: sysproxy.Status{Enabled: false}}
	clock := &testClock{t: time.Unix(1_700_000_000, 0)}
	shouldGuard := false
	g := New(Options{
		Controller:  ctrl,
		Expected:    expectedConfig,
		Interval:    time.Hour,
		ShouldGuard: func() bool { return shouldGuard },
		Now:         clock.Now,
	})
	if err := g.CheckOnce(context.Background()); err != nil {
		t.Fatalf("未期望开启时 CheckOnce 不应报错：%v", err)
	}
	if ctrl.enableCount() != 0 || ctrl.currentCall != 0 {
		t.Fatal("未期望开启时不应读写系统代理")
	}
	if !g.State().LastCheck.IsZero() || g.State().Failures != 0 {
		t.Fatalf("跳过后状态异常：%+v", g.State())
	}

	shouldGuard = true
	if err := g.CheckOnce(context.Background()); err != nil {
		t.Fatalf("恢复守护后 CheckOnce: %v", err)
	}
	if ctrl.enableCount() != 1 {
		t.Fatalf("恢复守护后未重写系统代理：%d", ctrl.enableCount())
	}
}

func TestCheckOnce_ConsecutiveFailuresStop(t *testing.T) {
	t.Parallel()

	ctrl := &fakeController{
		current:   sysproxy.Status{Enabled: false},
		enableErr: errors.New("no permission"),
	}
	clock := &testClock{t: time.Unix(1_700_000_000, 0)}
	stops := 0
	var stopReason string
	g := New(Options{
		Controller: ctrl, Expected: expectedConfig, Interval: time.Hour,
		FailureThreshold: 3, Now: clock.Now,
		OnStop: func(reason string) {
			stops++
			stopReason = reason
		},
	})
	for i := 0; i < 3; i++ {
		_ = g.CheckOnce(context.Background())
	}
	state := g.State()
	if !state.Stopped || state.StopReason != StopReasonRepeatedFailure {
		t.Fatalf("状态 = %+v", state)
	}
	if stops != 1 || stopReason != StopReasonRepeatedFailure {
		t.Fatalf("OnStop 调用 = %d/%q", stops, stopReason)
	}
	// 停止后不再尝试写入。
	before := ctrl.enableCount()
	_ = g.CheckOnce(context.Background())
	if ctrl.enableCount() != before {
		t.Fatal("停止后不应继续重写")
	}
}

func TestCheckOnce_CurrentErrorCountsFailure(t *testing.T) {
	t.Parallel()

	ctrl := &fakeController{currentErr: errors.New("cannot read")}
	clock := &testClock{t: time.Unix(1_700_000_000, 0)}
	g := newGuard(t, ctrl, clock)
	_ = g.CheckOnce(context.Background())
	if g.State().Failures != 1 {
		t.Fatalf("Failures = %d, want 1", g.State().Failures)
	}
}

func TestStop_RecordsReasonOnce(t *testing.T) {
	t.Parallel()

	ctrl := &fakeController{}
	clock := &testClock{t: time.Unix(1_700_000_000, 0)}
	var reasons []string
	g := New(Options{
		Controller: ctrl, Expected: expectedConfig, Interval: time.Hour, Now: clock.Now,
		OnStop: func(reason string) { reasons = append(reasons, reason) },
	})
	g.Stop(StopReasonPermission)
	g.Stop(StopReasonDisabled)
	state := g.State()
	if state.StopReason != StopReasonPermission {
		t.Fatalf("StopReason = %q", state.StopReason)
	}
	if len(reasons) != 2 {
		t.Fatalf("OnStop 调用次数 = %d", len(reasons))
	}
}

func TestReenable_ClearsStopped(t *testing.T) {
	t.Parallel()

	ctrl := &fakeController{current: sysproxy.Status{Enabled: false}}
	clock := &testClock{t: time.Unix(1_700_000_000, 0)}
	g := newGuard(t, ctrl, clock)
	g.Stop(StopReasonRepeatedFailure)
	g.Reenable()
	if state := g.State(); state.Stopped || state.StopReason != "" || state.Failures != 0 {
		t.Fatalf("重启用后状态 = %+v", state)
	}
	if err := g.CheckOnce(context.Background()); err != nil {
		t.Fatalf("重启用后 CheckOnce: %v", err)
	}
}

func TestClampInterval(t *testing.T) {
	t.Parallel()

	cases := map[int]time.Duration{
		0: 30 * time.Second, 1: 5 * time.Second, 5: 5 * time.Second,
		30: 30 * time.Second, 300: 300 * time.Second, 1000: 300 * time.Second,
	}
	for in, want := range cases {
		if got := ClampInterval(in); got != want {
			t.Fatalf("ClampInterval(%d) = %v, want %v", in, got, want)
		}
	}
}

func TestStart_LoopRunsPeriodically(t *testing.T) {
	t.Parallel()

	ctrl := &fakeController{current: sysproxy.Status{Enabled: false}}
	clock := &testClock{t: time.Unix(1_700_000_000, 0)}
	g := New(Options{
		Controller: ctrl, Expected: expectedConfig, Now: clock.Now,
	})
	g.opts.Interval = 10 * time.Millisecond
	g.Start(context.Background())
	defer g.Stop(StopReasonDisabled)
	deadline := time.Now().Add(2 * time.Second)
	for ctrl.enableCount() == 0 {
		if time.Now().After(deadline) {
			t.Fatalf("守卫未按周期运行：%+v", g.State())
		}
		time.Sleep(5 * time.Millisecond)
	}
}
