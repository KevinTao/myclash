package verge_test

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/myclash/myclash/internal/config/verge"
)

func TestDefaultTun_MatchesWhitelistDefaults(t *testing.T) {
	t.Parallel()

	tun := verge.Default().Tun
	if tun.Stack != verge.TunStackMips {
		t.Fatalf("Stack = %q, want %q", tun.Stack, verge.TunStackMips)
	}
	if !tun.AutoRoute || !tun.AutoDetectInterface {
		t.Fatalf("默认应启用自动路由与自动探测网卡：%+v", tun)
	}
	if !reflect.DeepEqual(tun.DNSHijack, []string{"any:53"}) {
		t.Fatalf("DNSHijack = %v, want [any:53]", tun.DNSHijack)
	}
	if tun.MTU != 0 {
		t.Fatalf("MTU = %d, want 0（内核默认）", tun.MTU)
	}
}

func TestTunNormalize_ClampsIllegalValues(t *testing.T) {
	t.Parallel()

	in := verge.TunSettings{
		Stack:               "bogus",
		Device:              "utun with space",
		MTU:                 100,
		RouteExcludeAddress: []string{"10.0.0.0/8", "not-a-cidr", "192.168.0.0/16"},
		DNSHijack:           []string{"any:53", "tcp://any:53", "bad", "1.1.1.1:5353"},
	}
	got := in.Normalize()

	if got.Stack != verge.TunStackMips {
		t.Fatalf("Stack = %q, want %q", got.Stack, verge.TunStackMips)
	}
	if got.Device != "" {
		t.Fatalf("Device = %q, want 空（非法名回落到内核分配）", got.Device)
	}
	if got.MTU != 0 {
		t.Fatalf("MTU = %d, want 0", got.MTU)
	}
	wantCIDR := []string{"10.0.0.0/8", "192.168.0.0/16"}
	if !reflect.DeepEqual(got.RouteExcludeAddress, wantCIDR) {
		t.Fatalf("RouteExcludeAddress = %v, want %v", got.RouteExcludeAddress, wantCIDR)
	}
	wantDNS := []string{"any:53", "tcp://any:53", "1.1.1.1:5353"}
	if !reflect.DeepEqual(got.DNSHijack, wantDNS) {
		t.Fatalf("DNSHijack = %v, want %v", got.DNSHijack, wantDNS)
	}
}

func TestTunNormalize_KeepsValidValuesAndEmptyExplicitHijack(t *testing.T) {
	t.Parallel()

	in := verge.TunSettings{
		Stack:     verge.TunStackGvisor,
		Device:    "utun10",
		MTU:       1400,
		DNSHijack: []string{},
	}
	got := in.Normalize()
	if got.Stack != verge.TunStackGvisor || got.Device != "utun10" || got.MTU != 1400 {
		t.Fatalf("合法值被改写：%+v", got)
	}
	if got.DNSHijack == nil || len(got.DNSHijack) != 0 {
		t.Fatalf("显式空 DNSHijack 应保留为空切片，得到 %v", got.DNSHijack)
	}
}

func TestValidTunMTU(t *testing.T) {
	t.Parallel()

	cases := map[int]bool{
		-1: false, 0: true, 575: false, 576: true, 1500: true, 9000: true, 9001: false,
	}
	for mtu, want := range cases {
		if got := verge.ValidTunMTU(mtu); got != want {
			t.Fatalf("ValidTunMTU(%d) = %v, want %v", mtu, got, want)
		}
	}
}

func TestClampGuardDuration(t *testing.T) {
	t.Parallel()

	cases := map[int]int{0: 30, 1: 5, 5: 5, 30: 30, 300: 300, 1000: 300}
	for in, want := range cases {
		if got := verge.ClampGuardDuration(in); got != want {
			t.Fatalf("ClampGuardDuration(%d) = %d, want %d", in, got, want)
		}
	}
}

func TestProxyGuard_DefaultsToEnabledAndClamps(t *testing.T) {
	t.Parallel()

	if !verge.Default().ProxyGuardEnabled() {
		t.Fatal("默认应启用代理守卫")
	}
	cfg := verge.Default()
	cfg.EnableProxyGuard = verge.Bool(false)
	if cfg.ProxyGuardEnabled() {
		t.Fatal("显式关闭后 ProxyGuardEnabled() 仍为 true")
	}
	cfg.ProxyGuardDuration = 900
	if got := cfg.Normalize().GuardIntervalSeconds(); got != verge.MaxProxyGuardDuration {
		t.Fatalf("GuardIntervalSeconds = %d, want %d", got, verge.MaxProxyGuardDuration)
	}
}

func TestSaveTun_RoundTripsWhitelistKeys(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "verge.yaml")
	cfg := verge.Default()
	cfg.EnableTunMode = true
	cfg.Tun.Stack = verge.TunStackMixed
	cfg.Tun.MTU = 1500
	cfg.Tun.RouteExcludeAddress = []string{"10.0.0.0/8"}
	cfg.Tun.AutoRedirect = true
	if err := verge.Save(path, cfg); err != nil {
		t.Fatalf("Save: %v", err)
	}

	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("读取: %v", err)
	}
	for _, key := range []string{"enable_tun_mode: true", "stack: mixed", "mtu: 1500", "auto-redirect: true"} {
		if !strings.Contains(string(raw), key) {
			t.Fatalf("缺少 %q：\n%s", key, raw)
		}
	}

	got, err := verge.Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if !got.EnableTunMode || got.Tun.Stack != verge.TunStackMixed || got.Tun.MTU != 1500 {
		t.Fatalf("读回 %+v，与写入不一致", got.Tun)
	}
}
