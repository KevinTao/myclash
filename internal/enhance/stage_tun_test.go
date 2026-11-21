package enhance

import (
	"runtime"
	"testing"

	"gopkg.in/yaml.v3"
)

// tunMap 从管道输出里取出 tun 映射。
func tunMap(t *testing.T, yamlText []byte) map[string]any {
	t.Helper()
	m := decode(t, yamlText)
	tun, _ := m["tun"].(map[string]any)
	return tun
}

func TestStageTun_DisabledWithoutBlock_DoesNotCreateTun(t *testing.T) {
	t.Parallel()

	out := mustRun(t, Input{Body: []byte("proxies: []\n"), MixedPort: 7897})
	m := decode(t, out.YAML)
	if _, ok := m["tun"]; ok {
		t.Fatalf("TUN 关闭且配置无 tun 块时不应创建：\n%s", out.YAML)
	}
}

func TestStageTun_DisabledWithBlock_OnlyForcesEnableOff(t *testing.T) {
	t.Parallel()

	out := mustRun(t, Input{
		Body:      []byte("tun:\n  enable: true\n  stack: gvisor\n  udp: true\nproxies: []\n"),
		MixedPort: 7897,
	})
	tun := tunMap(t, out.YAML)
	if tun["enable"] != false {
		t.Fatalf("tun.enable = %v, want false", tun["enable"])
	}
	if tun["stack"] != "gvisor" {
		t.Fatalf("关闭 TUN 时不应改写用户 stack，得到 %v", tun["stack"])
	}
	if tun["udp"] != true {
		t.Fatalf("非白名单键应保留，得到 %v", tun["udp"])
	}
}

func TestStageTun_EnabledWritesWhitelist(t *testing.T) {
	t.Parallel()

	out := mustRun(t, Input{
		Body:       []byte("tun:\n  udp: true\n  gso: false\nproxies: []\n"),
		MixedPort:  7897,
		TUNEnabled: true,
		Tun: TunSettings{
			Stack:               "mixed",
			Device:              "",
			AutoRoute:           true,
			StrictRoute:         true,
			AutoDetectInterface: true,
			DNSHijack:           []string{"any:53", "tcp://any:53"},
			MTU:                 1500,
		},
	})
	tun := tunMap(t, out.YAML)
	cases := map[string]any{
		"enable":                true,
		"stack":                 "mixed",
		"auto-route":            true,
		"strict-route":          true,
		"auto-detect-interface": true,
		"mtu":                   1500,
	}
	for key, want := range cases {
		if tun[key] != want {
			t.Fatalf("tun.%s = %v, want %v（%s）", key, tun[key], want, out.YAML)
		}
	}
	if _, ok := tun["device"]; ok {
		t.Fatalf("空 device 不应写入：%s", out.YAML)
	}
	hijack, _ := tun["dns-hijack"].([]any)
	if len(hijack) != 2 {
		t.Fatalf("dns-hijack = %v", tun["dns-hijack"])
	}
	// 非白名单键保留，用户的 TUN 高级设置不被覆盖。
	if tun["udp"] != true || tun["gso"] != false {
		t.Fatalf("非白名单键被改写：%v", tun)
	}
}

func TestStageTun_EnabledNormalizesIllegalValues(t *testing.T) {
	t.Parallel()

	out := mustRun(t, Input{
		Body:       []byte("proxies: []\n"),
		MixedPort:  7897,
		TUNEnabled: true,
		Tun: TunSettings{
			Stack:     "bogus",
			MTU:       100,
			AutoRoute: true,
		},
	})
	tun := tunMap(t, out.YAML)
	if tun["stack"] != "mips" {
		t.Fatalf("stack = %v, want mips", tun["stack"])
	}
	if _, ok := tun["mtu"]; ok {
		t.Fatalf("非法 MTU 不应写入：%v", tun["mtu"])
	}
	hijack, _ := tun["dns-hijack"].([]any)
	if len(hijack) != 1 || hijack[0] != "any:53" {
		t.Fatalf("默认 dns-hijack 未生效：%v", tun["dns-hijack"])
	}
}

func TestStageTun_MergeCannotOverrideWhitelist(t *testing.T) {
	t.Parallel()

	out := mustRun(t, Input{
		Body:        []byte("proxies: []\n"),
		MixedPort:   7897,
		TUNEnabled:  true,
		Tun:         TunSettings{Stack: "system", AutoRoute: true, DNSHijack: []string{"any:53"}},
		GlobalMerge: []byte("tun:\n  stack: gvisor\n  enable: false\n  udp: true\n"),
	})
	tun := tunMap(t, out.YAML)
	if tun["stack"] != "system" {
		t.Fatalf("白名单键未被回填：%v", tun["stack"])
	}
	if tun["enable"] != true {
		t.Fatalf("enable 应以界面为准：%v", tun["enable"])
	}
	if tun["udp"] != true {
		t.Fatalf("非白名单键应来自 Merge：%v", tun["udp"])
	}
	found := false
	for _, path := range out.Discarded {
		if path == "tun.stack" {
			found = true
		}
	}
	if !found {
		t.Fatalf("discarded = %v, want 含 tun.stack", out.Discarded)
	}
}

func TestStageTun_AutoRedirectOnlyOnLinux(t *testing.T) {
	t.Parallel()

	out := mustRun(t, Input{
		Body:       []byte("proxies: []\n"),
		MixedPort:  7897,
		TUNEnabled: true,
		Tun:        TunSettings{Stack: "mips", AutoRedirect: true, DNSHijack: []string{"any:53"}},
	})
	tun := tunMap(t, out.YAML)
	_, ok := tun["auto-redirect"]
	if runtime.GOOS == "linux" {
		if !ok || tun["auto-redirect"] != true {
			t.Fatalf("Linux 应写入 auto-redirect：%v", tun)
		}
		return
	}
	if ok {
		t.Fatalf("非 Linux 平台不应写入 auto-redirect：%v", tun)
	}
}

func TestStageTun_ScriptRemovingTunBlockIsRestored(t *testing.T) {
	t.Parallel()

	out := mustRun(t, Input{
		Body:       []byte("proxies: []\n"),
		MixedPort:  7897,
		TUNEnabled: true,
		Tun:        TunSettings{Stack: "mips", AutoRoute: true, DNSHijack: []string{"any:53"}},
		// 脚本把整个 tun 块删掉：权威回填要能重建。
		GlobalScript: []byte("function main(config) { delete config.tun; return config; }\n"),
	})
	tun := tunMap(t, out.YAML)
	if tun["enable"] != true || tun["stack"] != "mips" {
		t.Fatalf("脚本删除 tun 后应回填：%v", out.YAML)
	}
}

func TestStageTun_WhitelistIsSubsetOfVergeKeys(t *testing.T) {
	t.Parallel()

	// 防止文档/实现漂移：白名单键必须能被 YAML 解析为 tun 的子键。
	body := []byte("proxies: []\n")
	out := mustRun(t, Input{
		Body: body, MixedPort: 7897, TUNEnabled: true,
		Tun: TunSettings{
			Stack: "gvisor", Device: "utun9", AutoRoute: true, StrictRoute: true,
			AutoDetectInterface: true, DNSMode: "fake-ip", MTU: 1400,
			RouteExcludeAddress: []string{"10.0.0.0/8"}, DNSHijack: []string{"any:53"},
		},
	})
	tun := tunMap(t, out.YAML)
	for _, key := range []string{"stack", "device", "auto-route", "strict-route",
		"auto-detect-interface", "dns-mode", "mtu", "route-exclude-address"} {
		if _, ok := tun[key]; !ok {
			t.Fatalf("缺少白名单键 %s：%s", key, out.YAML)
		}
	}
	var doc yaml.Node
	if err := yaml.Unmarshal(out.YAML, &doc); err != nil {
		t.Fatalf("输出不是合法 YAML: %v", err)
	}
}
