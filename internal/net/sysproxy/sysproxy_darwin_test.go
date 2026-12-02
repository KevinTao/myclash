package sysproxy

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/myclash/myclash/internal/errs"
)

// recorder 记录收到的命令，并按预设返回输出。
type recorder struct {
	calls [][]string
	out   map[string]string
	fail  map[string]error
}

func (r *recorder) run(_ context.Context, name string, args ...string) ([]byte, error) {
	call := append([]string{name}, args...)
	r.calls = append(r.calls, call)
	key := strings.Join(call, " ")
	if err, ok := r.fail[key]; ok {
		return []byte(r.out[key]), err
	}
	return []byte(r.out[key]), nil
}

func newManager(r *recorder) Manager { return platformManager(r.run) }

func servicesOutput() string {
	return "An asterisk (*) denotes that a network service is disabled.\nWi-Fi\nEthernet\n"
}

func TestDarwinEnable_SetsProxyForEveryService(t *testing.T) {
	t.Parallel()

	r := &recorder{out: map[string]string{
		"networksetup -listallnetworkservices": servicesOutput(),
	}}
	m := newManager(r)

	cfg := Config{Host: "127.0.0.1", Port: 7897, Bypass: []string{"*.local", "192.168.0.0/16"}}
	if err := m.Enable(context.Background(), cfg); err != nil {
		t.Fatalf("Enable: %v", err)
	}

	want := []string{
		"networksetup -setautoproxystate Wi-Fi off",
		"networksetup -setwebproxy Wi-Fi 127.0.0.1 7897",
		"networksetup -setsecurewebproxy Wi-Fi 127.0.0.1 7897",
		"networksetup -setproxybypassdomains Wi-Fi *.local 192.168.0.0/16",
		"networksetup -setautoproxystate Ethernet off",
		"networksetup -setwebproxy Ethernet 127.0.0.1 7897",
		"networksetup -setsecurewebproxy Ethernet 127.0.0.1 7897",
		"networksetup -setproxybypassdomains Ethernet *.local 192.168.0.0/16",
	}
	if len(r.calls) != len(want)+1 {
		t.Fatalf("命令数 = %d, want %d：%v", len(r.calls), len(want)+1, r.calls)
	}
	for i, w := range want {
		if got := strings.Join(r.calls[i+1], " "); got != w {
			t.Fatalf("第 %d 条命令 = %q, want %q", i+1, got, w)
		}
	}
}

func TestDarwinEnable_AllServicesDenied_IsNoPrivilege(t *testing.T) {
	t.Parallel()

	// 每个服务都因权限失败，整体才算失败。
	const rootErr = "** Error: You must be root to run this command."
	out := map[string]string{
		"networksetup -listallnetworkservices":                    servicesOutput(),
		"networksetup -setwebproxy Wi-Fi 127.0.0.1 7897":          rootErr,
		"networksetup -setwebproxy Ethernet 127.0.0.1 7897":       rootErr,
		"networksetup -setsecurewebproxy Wi-Fi 127.0.0.1 7897":    rootErr,
		"networksetup -setsecurewebproxy Ethernet 127.0.0.1 7897": rootErr,
	}
	fail := map[string]error{}
	for key := range out {
		if strings.Contains(key, "setwebproxy") || strings.Contains(key, "setsecurewebproxy") {
			fail[key] = errors.New("exit status 1")
		}
	}

	err := newManager(&recorder{out: out, fail: fail}).
		Enable(context.Background(), Config{Host: "127.0.0.1", Port: 7897})
	if got := errs.KindOf(err); got != errs.KindNoPrivilege {
		t.Fatalf("KindOf = %q, want %q（err=%v）", got, errs.KindNoPrivilege, err)
	}
}

func TestDarwinEnable_PartialFailure_StillSucceeds(t *testing.T) {
	t.Parallel()

	// 只有 Wi-Fi 失败、Ethernet 成功：整体视为成功，不阻塞其余服务。
	const rootErr = "** Error: You must be root to run this command."
	r := &recorder{
		out: map[string]string{
			"networksetup -listallnetworkservices":           servicesOutput(),
			"networksetup -setwebproxy Wi-Fi 127.0.0.1 7897": rootErr,
		},
		fail: map[string]error{
			"networksetup -setwebproxy Wi-Fi 127.0.0.1 7897": errors.New("exit status 1"),
		},
	}

	if err := newManager(r).Enable(context.Background(), Config{Host: "127.0.0.1", Port: 7897}); err != nil {
		t.Fatalf("部分服务失败不应整体失败：%v", err)
	}
}

func TestDarwinDisable_TurnsBothProxiesOff(t *testing.T) {
	t.Parallel()

	r := &recorder{out: map[string]string{
		"networksetup -listallnetworkservices": servicesOutput(),
	}}
	if err := newManager(r).Disable(context.Background()); err != nil {
		t.Fatalf("Disable: %v", err)
	}

	got := make([]string, 0, len(r.calls))
	for _, c := range r.calls[1:] {
		got = append(got, strings.Join(c, " "))
	}
	want := []string{
		"networksetup -setwebproxystate Wi-Fi off",
		"networksetup -setsecurewebproxystate Wi-Fi off",
		"networksetup -setautoproxystate Wi-Fi off",
		"networksetup -setwebproxystate Ethernet off",
		"networksetup -setsecurewebproxystate Ethernet off",
		"networksetup -setautoproxystate Ethernet off",
	}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("命令 = %v, want %v", got, want)
	}
}

func TestDarwinEnablePAC_AndCurrent(t *testing.T) {
	t.Parallel()

	const pacURL = "http://127.0.0.1:17890/commands/pac"
	r := &recorder{out: map[string]string{
		"networksetup -listallnetworkservices": servicesOutput(),
		"networksetup -getwebproxy Wi-Fi":      "Enabled: No\nServer: \nPort: 0\n",
		"networksetup -getautoproxyurl Wi-Fi":  "URL: " + pacURL + "\nEnabled: Yes\n",
	}}
	m := newManager(r)
	if err := m.Enable(context.Background(), Config{PACURL: pacURL}); err != nil {
		t.Fatalf("Enable PAC: %v", err)
	}
	st, err := m.Current(context.Background())
	if err != nil {
		t.Fatalf("Current PAC: %v", err)
	}
	if !st.Enabled || st.PACURL != pacURL {
		t.Fatalf("PAC 状态异常：%+v", st)
	}
}

func TestDarwinCurrent_ParsesEnabledProxy(t *testing.T) {
	t.Parallel()

	r := &recorder{out: map[string]string{
		"networksetup -listallnetworkservices":      servicesOutput(),
		"networksetup -getwebproxy Wi-Fi":           "Enabled: Yes\nServer: 127.0.0.1\nPort: 7897\nAuthenticated Proxy Enabled: 0\n",
		"networksetup -getproxybypassdomains Wi-Fi": "*.local\n192.168.0.0/16\n",
	}}

	st, err := newManager(r).Current(context.Background())
	if err != nil {
		t.Fatalf("Current: %v", err)
	}
	if !st.Enabled || st.Host != "127.0.0.1" || st.Port != 7897 {
		t.Fatalf("解析结果 = %+v", st)
	}
	if len(st.Bypass) != 2 || st.Bypass[0] != "*.local" {
		t.Fatalf("绕过列表 = %v", st.Bypass)
	}
}

func TestDarwinCurrent_NoProxy_ReportsDisabled(t *testing.T) {
	t.Parallel()

	r := &recorder{out: map[string]string{
		"networksetup -listallnetworkservices": servicesOutput(),
		"networksetup -getwebproxy Wi-Fi":      "Enabled: No\nServer: \nPort: 0\n",
		"networksetup -getwebproxy Ethernet":   "Enabled: No\nServer: \nPort: 0\n",
	}}

	st, err := newManager(r).Current(context.Background())
	if err != nil {
		t.Fatalf("Current: %v", err)
	}
	if st.Enabled {
		t.Fatalf("应报告未启用：%+v", st)
	}
}

func TestDarwinDisable_PartialFailureReportedAfterAllServices(t *testing.T) {
	r := &recorder{
		out:  map[string]string{"networksetup -listallnetworkservices": servicesOutput()},
		fail: map[string]error{"networksetup -setsecurewebproxystate Wi-Fi off": errors.New("failed")},
	}
	if err := newManager(r).Disable(context.Background()); err == nil {
		t.Fatal("任一服务仍可能保留代理时不应报告清理成功")
	}
	if got := strings.Join(r.calls[len(r.calls)-1], " "); got != "networksetup -setautoproxystate Ethernet off" {
		t.Fatalf("应继续清理其余服务，最后执行了 %q", got)
	}
}

func TestDefaultBypass_ReturnsCopy(t *testing.T) {
	t.Parallel()

	a := DefaultBypass()
	if len(a) == 0 {
		t.Fatal("DefaultBypass 不应为空")
	}
	a[0] = "mutated"
	b := DefaultBypass()
	if b[0] == "mutated" {
		t.Fatal("DefaultBypass 应返回独立副本")
	}
}
