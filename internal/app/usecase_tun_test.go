package app

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/myclash/myclash/internal/config/verge"
	"github.com/myclash/myclash/internal/errs"
	"github.com/myclash/myclash/internal/mihomo/client"
)

// 说明：TUN 开关与回滚的用例。真实内核与网卡由 fake 引擎/核实函数替代。

// withVerifyTun 注入固定成功的核实实现。
func withVerifyTun(f *runtimeModeFixture) {
	f.app.SetTunVerifier(func(context.Context, TunSettingsView) (string, error) {
		return "utun3", nil
	})
	f.app.SetIfaceLister(func() ([]string, error) { return []string{"lo0", "utun3"}, nil })
}

// tunMarkerExists 报告 tun.active 标记是否存在。
func tunMarkerExists(t *testing.T, dir string) bool {
	t.Helper()
	_, err := os.Stat(filepath.Join(dir, "tun.active"))
	return err == nil
}

// vergeTunEnabled 读取持久化的 TUN 开关。
func vergeTunEnabled(t *testing.T, dir string) bool {
	t.Helper()
	cfg, err := verge.Load(verge.Path(dir))
	if err != nil {
		t.Fatalf("读取 verge: %v", err)
	}
	return cfg.EnableTunMode
}

func TestEnableTun_SucceedsInServiceMode(t *testing.T) {
	t.Parallel()

	f := newRuntimeModeFixture(t)
	withVerifyTun(f)
	if err := f.app.switchRuntimeMode(context.Background(), ModeService); err != nil {
		t.Fatalf("切服务模式: %v", err)
	}
	if err := f.app.enableTunBlocking(context.Background()); err != nil {
		t.Fatalf("enableTunBlocking: %v", err)
	}
	f.app.flush()
	tun := f.app.Snapshot().System.Tun
	if !tun.Enabled || !tun.Active || tun.Interface != "utun3" || tun.Starting {
		t.Fatalf("TUN 状态 = %+v", tun)
	}
	if tun.FailureKind != "" {
		t.Fatalf("成功时不应有失败分类：%+v", tun)
	}
	if !vergeTunEnabled(t, f.dir) {
		t.Fatal("TUN 偏好未持久化")
	}
	if !tunMarkerExists(t, f.dir) {
		t.Fatal("缺少 tun.active 标记")
	}
}

func TestEnableTun_SwitchesFromEmbedded(t *testing.T) {
	t.Parallel()

	f := newRuntimeModeFixture(t)
	withVerifyTun(f)
	if err := f.app.enableTunBlocking(context.Background()); err != nil {
		t.Fatalf("enableTunBlocking: %v", err)
	}
	f.app.flush()
	if got := f.app.ModeActual(); got != ModeService {
		t.Fatalf("开启 TUN 应切到服务模式，得到 %q", got)
	}
	if !f.app.Snapshot().System.Tun.Active {
		t.Fatal("TUN 未标记为接管")
	}
}

func TestEnableTun_ServiceUnavailableRollsBack(t *testing.T) {
	t.Parallel()

	f := newRuntimeModeFixture(t)
	withVerifyTun(f)
	f.priv.setPingErr(errs.Wrap(errs.KindServiceAbsent, "ping", errors.New("no service")))

	err := f.app.enableTunBlocking(context.Background())
	if err == nil {
		t.Fatal("服务不可用应返回错误")
	}
	f.app.flush()
	tun := f.app.Snapshot().System.Tun
	if tun.Enabled || tun.Active {
		t.Fatalf("回滚后应关闭：%+v", tun)
	}
	if tun.FailureKind != TunFailureService {
		t.Fatalf("FailureKind = %q", tun.FailureKind)
	}
	if vergeTunEnabled(t, f.dir) {
		t.Fatal("回滚后偏好未还原")
	}
	if tunMarkerExists(t, f.dir) {
		t.Fatal("回滚后不应有 tun.active 标记")
	}
	if got := f.app.ModeActual(); got != ModeEmbedded {
		t.Fatalf("回滚后模式 = %q", got)
	}
	// 开启 TUN 失败后应还原回进程内偏好并清除降级态，避免无 TUN 时持续重连服务。
	if got := f.app.ModePreference(); got != ModeEmbedded {
		t.Fatalf("回滚后偏好 = %q, want embedded", got)
	}
	if f.app.ModeDegraded() {
		t.Fatalf("回滚后不应保持降级态：reason=%q", f.app.ModeReason())
	}
	if len(f.app.Failures()) == 0 {
		t.Fatal("失败应写入失败项")
	}
}

func TestEnableTun_KernelRejectedRollsBack(t *testing.T) {
	t.Parallel()

	f := newRuntimeModeFixture(t)
	withVerifyTun(f)
	if err := f.app.switchRuntimeMode(context.Background(), ModeService); err != nil {
		t.Fatalf("切服务模式: %v", err)
	}
	f.service.err = errors.New("kernel rejected tun")

	err := f.app.enableTunBlocking(context.Background())
	if err == nil {
		t.Fatal("内核拒绝应返回错误")
	}
	waitRuntimeMode(t, f.app, ModeEmbedded, true)
	waitKernelReadyPhase(t, f.app)
	f.app.flush()
	tun := f.app.Snapshot().System.Tun
	if tun.Enabled || tun.Active || tun.FailureKind != TunFailureKernelRejected {
		t.Fatalf("TUN 状态 = %+v", tun)
	}
	if vergeTunEnabled(t, f.dir) {
		t.Fatal("回滚后偏好未还原")
	}
}

func TestEnableTun_VerifyTimeoutRollsBack(t *testing.T) {
	t.Parallel()

	f := newRuntimeModeFixture(t)
	f.app.SetTunVerifier(func(context.Context, TunSettingsView) (string, error) {
		return "", errs.Wrap(errs.KindTimeout, "核实 TUN", errors.New("no interface"))
	})
	if err := f.app.switchRuntimeMode(context.Background(), ModeService); err != nil {
		t.Fatalf("切服务模式: %v", err)
	}
	err := f.app.enableTunBlocking(context.Background())
	if err == nil {
		t.Fatal("核实超时应返回错误")
	}
	f.app.flush()
	tun := f.app.Snapshot().System.Tun
	if tun.FailureKind != TunFailureTimeout {
		t.Fatalf("FailureKind = %q", tun.FailureKind)
	}
	if tun.Enabled || tun.Active {
		t.Fatalf("回滚后应关闭：%+v", tun)
	}
}

func TestEnableTun_VerifyMismatchRollsBack(t *testing.T) {
	t.Parallel()

	f := newRuntimeModeFixture(t)
	f.app.SetTunVerifier(func(context.Context, TunSettingsView) (string, error) {
		return "", errors.New("no tun interface")
	})
	if err := f.app.switchRuntimeMode(context.Background(), ModeService); err != nil {
		t.Fatalf("切服务模式: %v", err)
	}
	if err := f.app.enableTunBlocking(context.Background()); err == nil {
		t.Fatal("核实失败应返回错误")
	}
	f.app.flush()
	if got := f.app.Snapshot().System.Tun.FailureKind; got != TunFailureVerify {
		t.Fatalf("FailureKind = %q", got)
	}
}

func TestDisableTun_Succeeds(t *testing.T) {
	t.Parallel()

	f := newRuntimeModeFixture(t)
	withVerifyTun(f)
	if err := f.app.switchRuntimeMode(context.Background(), ModeService); err != nil {
		t.Fatalf("切服务模式: %v", err)
	}
	if err := f.app.enableTunBlocking(context.Background()); err != nil {
		t.Fatalf("开启 TUN: %v", err)
	}
	if err := f.app.disableTunBlocking(context.Background()); err != nil {
		t.Fatalf("disableTunBlocking: %v", err)
	}
	f.app.flush()
	tun := f.app.Snapshot().System.Tun
	if tun.Enabled || tun.Active {
		t.Fatalf("关闭后状态 = %+v", tun)
	}
	if vergeTunEnabled(t, f.dir) {
		t.Fatal("关闭后偏好未持久化")
	}
	if tunMarkerExists(t, f.dir) {
		t.Fatal("关闭后标记未清理")
	}
	if got := f.app.ModeActual(); got != ModeEmbedded {
		t.Fatalf("关闭 TUN 后应自动切回进程内模式，got %q", got)
	}
	if got := f.app.ModePreference(); got != ModeEmbedded {
		t.Fatalf("关闭 TUN 后模式偏好应切回 embedded，got %q", got)
	}
}

func TestDisableTun_KernelFailureDegradesWithTunOff(t *testing.T) {
	t.Parallel()

	f := newRuntimeModeFixture(t)
	withVerifyTun(f)
	if err := f.app.switchRuntimeMode(context.Background(), ModeService); err != nil {
		t.Fatalf("切服务模式: %v", err)
	}
	if err := f.app.enableTunBlocking(context.Background()); err != nil {
		t.Fatalf("开启 TUN: %v", err)
	}
	f.embed.err = errors.New("restart failed")
	if err := f.app.disableTunBlocking(context.Background()); err == nil {
		t.Fatal("关闭失败应返回错误")
	}
	f.app.flush()
	tun := f.app.Snapshot().System.Tun
	if tun.Active {
		t.Fatalf("关闭失败后不得保留 TUN 接管：%+v", tun)
	}
	if tun.FailureKind != TunFailureKernelRejected {
		t.Fatalf("FailureKind = %q", tun.FailureKind)
	}
}

func TestDisableTun_VerifiedActiveAfterRollback(t *testing.T) {
	t.Parallel()

	f := newRuntimeModeFixture(t)
	withVerifyTun(f)
	if err := f.app.switchRuntimeMode(context.Background(), ModeService); err != nil {
		t.Fatalf("切服务模式: %v", err)
	}
	if err := f.app.enableTunBlocking(context.Background()); err != nil {
		t.Fatalf("开启 TUN: %v", err)
	}
	f.app.flush()
	f.app.mu.Lock()
	f.app.tunVerifyBudget = time.Nanosecond
	f.app.mu.Unlock()
	f.embedCli.configs = &client.Configs{Tun: client.TunConfig{Enable: true}}
	if err := f.app.disableTunBlocking(context.Background()); err == nil {
		t.Fatal("关闭核实失败应返回错误")
	}
	f.app.flush()
	tun := f.app.Snapshot().System.Tun
	if !tun.Active || tun.Interface != "utun3" || tun.Starting || tun.FailureKind != TunFailureVerify {
		t.Fatalf("回滚核实仍接管时应保留实际状态：%+v", tun)
	}
	if !tunMarkerExists(t, f.dir) {
		t.Fatal("仍接管时应保留 TUN 标记")
	}
}

func TestEnableTun_SingleFlight(t *testing.T) {
	t.Parallel()

	f := newRuntimeModeFixture(t)
	if !f.app.beginTunSwitch() {
		t.Fatal("首次应取得令牌")
	}
	if err := f.app.enableTunBlocking(context.Background()); !errors.Is(err, ErrTunBusy) {
		t.Fatalf("err = %v, want ErrTunBusy", err)
	}
	f.app.endTunSwitch()
}

func TestSaveTunSettings_PersistsAndVerifies(t *testing.T) {
	t.Parallel()

	f := newRuntimeModeFixture(t)
	verified := 0
	f.app.SetTunVerifier(func(_ context.Context, settings TunSettingsView) (string, error) {
		if settings.MTU == 1400 {
			verified++
			if settings.Stack != verge.TunStackGvisor {
				return "", errors.New("stack 未生效")
			}
		}
		return "utun9", nil
	})
	if err := f.app.switchRuntimeMode(context.Background(), ModeService); err != nil {
		t.Fatalf("切服务模式: %v", err)
	}
	if err := f.app.enableTunBlocking(context.Background()); err != nil {
		t.Fatalf("开启 TUN: %v", err)
	}
	f.app.flush()
	view := f.app.Snapshot().System.Tun.Settings
	view.Stack = verge.TunStackGvisor
	view.MTU = 1400
	if err := f.app.SaveTunSettings(view); err != nil {
		t.Fatalf("SaveTunSettings: %v", err)
	}
	if verified == 0 {
		t.Fatal("保存后应按新设置重新核实")
	}
	cfg, err := verge.Load(verge.Path(f.dir))
	if err != nil {
		t.Fatalf("读取 verge: %v", err)
	}
	if cfg.Tun.Stack != verge.TunStackGvisor || cfg.Tun.MTU != 1400 {
		t.Fatalf("持久化设置 = %+v", cfg.Tun)
	}
}

func TestSaveTunSettings_InvalidValuesNormalized(t *testing.T) {
	t.Parallel()

	f := newRuntimeModeFixture(t)
	view := TunSettingsView{Stack: "bogus", MTU: 100, DNSHijack: []string{"bad"}}
	if err := f.app.SaveTunSettings(view); err != nil {
		t.Fatalf("SaveTunSettings: %v", err)
	}
	cfg, err := verge.Load(verge.Path(f.dir))
	if err != nil {
		t.Fatalf("读取 verge: %v", err)
	}
	if cfg.Tun.Stack != verge.TunStackMips || cfg.Tun.MTU != 0 {
		t.Fatalf("非法值未归一化：%+v", cfg.Tun)
	}
}

func TestRecoverTunPreference_DisablesWhenServiceUnavailable(t *testing.T) {
	t.Parallel()

	f := newRuntimeModeFixture(t)
	cfg := verge.Default()
	cfg.EnableTunMode = true
	if err := verge.Save(verge.Path(f.dir), cfg); err != nil {
		t.Fatalf("写 verge: %v", err)
	}
	f.app.RecoverTunPreference(context.Background())
	f.app.flush()
	tun := f.app.Snapshot().System.Tun
	if tun.Enabled || tun.FailureKind != TunFailureService {
		t.Fatalf("TUN 状态 = %+v", tun)
	}
	if vergeTunEnabled(t, f.dir) {
		t.Fatal("偏好未关闭")
	}
	if len(f.notify.list()) == 0 {
		t.Fatal("自动关闭应发一次通知")
	}
	if len(f.app.Failures()) == 0 {
		t.Fatal("自动关闭应写失败项")
	}
}

func TestRecoverTunPreference_KeepsPreferenceInServiceMode(t *testing.T) {
	t.Parallel()

	f := newRuntimeModeFixture(t)
	cfg := verge.Default()
	cfg.EnableTunMode = true
	if err := verge.Save(verge.Path(f.dir), cfg); err != nil {
		t.Fatalf("写 verge: %v", err)
	}
	if err := f.app.switchRuntimeMode(context.Background(), ModeService); err != nil {
		t.Fatalf("切服务模式: %v", err)
	}
	f.app.RecoverTunPreference(context.Background())
	f.app.flush()
	if !f.app.Snapshot().System.Tun.Enabled {
		t.Fatal("服务可用时应保留偏好")
	}
	if !vergeTunEnabled(t, f.dir) {
		t.Fatal("服务可用时不应改写偏好")
	}
}

func TestRecoverTunPreference_NoopWhenDisabled(t *testing.T) {
	t.Parallel()

	f := newRuntimeModeFixture(t)
	f.app.RecoverTunPreference(context.Background())
	if len(f.notify.list()) != 0 {
		t.Fatal("偏好关闭时不应通知")
	}
}

func TestMatchTunInterface(t *testing.T) {
	t.Parallel()

	names := []string{"lo0", "en0", "utun3"}
	if iface, ok := matchTunInterface(names, ""); !ok || iface != "utun3" {
		t.Fatalf("默认前缀匹配 = %q/%v", iface, ok)
	}
	if iface, ok := matchTunInterface(names, "utun3"); !ok || iface != "utun3" {
		t.Fatalf("自定义名匹配 = %q/%v", iface, ok)
	}
	if _, ok := matchTunInterface(names, "utun9"); ok {
		t.Fatal("不存在的自定义名不应匹配")
	}
	if _, ok := matchTunInterface([]string{"en0"}, ""); ok {
		t.Fatal("没有 TUN 网卡时不应匹配")
	}
}

func TestPollTunTakeover_AcceptsNewInterfaceWithConfigsFalse(t *testing.T) {
	t.Parallel()

	f := newRuntimeModeFixture(t)
	// 基线里已有 utun0；开启后新出现 utun9，即便 /configs 仍报 false 也算接管。
	f.app.mu.Lock()
	f.app.tunIfaceBaseline = map[string]bool{"lo0": true, "utun0": true}
	f.app.mu.Unlock()
	f.svcCli.configsSeq = []client.Configs{{Tun: client.TunConfig{Enable: false}}}
	f.app.SetIfaceLister(func() ([]string, error) {
		return []string{"lo0", "utun0", "utun9"}, nil
	})

	iface, err := f.app.pollTunTakeover(context.Background(), TunSettingsView{})
	if err != nil {
		t.Fatalf("pollTunTakeover: %v", err)
	}
	if iface != "utun9" {
		t.Fatalf("网卡 = %q, want utun9", iface)
	}
}

func TestPollTunTakeover_UsesConfigsWhenInterfaceExists(t *testing.T) {
	t.Parallel()

	f := newRuntimeModeFixture(t)
	f.app.mu.Lock()
	f.app.tunIfaceBaseline = map[string]bool{"lo0": true, "utun3": true}
	f.app.mu.Unlock()
	f.embedCli.configsSeq = []client.Configs{{Tun: client.TunConfig{Enable: true}}}
	f.app.SetIfaceLister(func() ([]string, error) {
		return []string{"lo0", "utun3"}, nil
	})

	iface, err := f.app.pollTunTakeover(context.Background(), TunSettingsView{})
	if err != nil {
		t.Fatalf("pollTunTakeover: %v", err)
	}
	if iface != "utun3" {
		t.Fatalf("网卡 = %q, want utun3", iface)
	}
}

func TestPollTunTakeover_FailsWithoutInterfaceOrConfig(t *testing.T) {
	t.Parallel()

	f := newRuntimeModeFixture(t)
	f.app.mu.Lock()
	f.app.tunIfaceBaseline = map[string]bool{"lo0": true, "utun0": true}
	f.app.tunVerifyBudget = 40 * time.Millisecond
	f.app.mu.Unlock()
	f.embedCli.configsSeq = []client.Configs{{Tun: client.TunConfig{Enable: false}}}
	f.app.SetIfaceLister(func() ([]string, error) {
		return []string{"lo0", "utun0"}, nil
	})

	if _, err := f.app.pollTunTakeover(context.Background(), TunSettingsView{}); err == nil {
		t.Fatal("既无新网卡又未启用 TUN 时应失败")
	}
}

func TestVerifyTunOff_PollsUntilDisabled(t *testing.T) {
	t.Parallel()

	f := newRuntimeModeFixture(t)
	f.app.mu.Lock()
	f.app.tunVerifyBudget = 2 * time.Second
	f.app.mu.Unlock()
	f.embedCli.configsSeq = []client.Configs{
		{Tun: client.TunConfig{Enable: true}},
		{Tun: client.TunConfig{Enable: true}},
		{Tun: client.TunConfig{Enable: false}},
	}
	if err := f.app.verifyTunOff(context.Background()); err != nil {
		t.Fatalf("verifyTunOff: %v", err)
	}
	if f.embedCli.configsAt < 3 {
		t.Fatalf("应轮询到关闭，调用次数 = %d", f.embedCli.configsAt)
	}
}
