package enhance

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/metacubex/mihomo/constant"
	"gopkg.in/yaml.v3"
)

func mustRun(t *testing.T, in Input) Output {
	t.Helper()
	out, err := Run(context.Background(), in)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	return out
}

func decode(t *testing.T, data []byte) map[string]any {
	t.Helper()
	var m map[string]any
	if err := yaml.Unmarshal(data, &m); err != nil {
		t.Fatalf("解析输出: %v\n%s", err, data)
	}
	return m
}

func TestRun_DefaultsForcePortAndTunOff(t *testing.T) {
	body := []byte("port: 1\nsocks-port: 2\nexternal-controller: 0.0.0.0:9090\ntun:\n  enable: true\nproxies: []\n")
	out := mustRun(t, Input{Body: body, MixedPort: 7897})
	m := decode(t, out.YAML)

	if m["mixed-port"] != 7897 {
		t.Fatalf("mixed-port = %v, want 7897", m["mixed-port"])
	}
	for _, key := range []string{"port", "socks-port", "external-controller"} {
		if _, ok := m[key]; ok {
			t.Fatalf("应删除 %s，输出：\n%s", key, out.YAML)
		}
	}
	tun, _ := m["tun"].(map[string]any)
	if tun["enable"] != false {
		t.Fatalf("tun.enable = %v, want false", tun["enable"])
	}
	if _, ok := m["geox-url"]; !ok {
		t.Fatal("缺少 geox-url 默认值")
	}
}

func TestRun_MergeRecursesAndAuthoritativeRestores(t *testing.T) {
	body := []byte("dns:\n  enable: false\n  nameserver: [1.1.1.1]\nproxies: []\n")
	out := mustRun(t, Input{
		Body:        body,
		MixedPort:   7897,
		GlobalMerge: []byte("mixed-port: 9999\nlog-level: debug\ndns:\n  enable: true\n"),
	})
	m := decode(t, out.YAML)

	if m["mixed-port"] != 7897 {
		t.Fatalf("mixed-port = %v, want 7897（权威回填）", m["mixed-port"])
	}
	if m["log-level"] != "info" {
		t.Fatalf("log-level = %v, want info（权威回填）", m["log-level"])
	}
	dns, _ := m["dns"].(map[string]any)
	if dns["enable"] != true {
		t.Fatalf("dns.enable = %v, want true", dns["enable"])
	}
	nss, _ := dns["nameserver"].([]any)
	if len(nss) != 1 || nss[0] != "1.1.1.1" {
		t.Fatalf("递归合并丢失 nameserver：%v", dns["nameserver"])
	}
	want := []string{"log-level", "mixed-port"}
	if strings.Join(out.Discarded, ",") != strings.Join(want, ",") {
		t.Fatalf("Discarded = %v, want %v", out.Discarded, want)
	}
}

func TestRun_ProfileMergeAppliesAfterGlobal(t *testing.T) {
	body := []byte("proxies: []\n")
	out := mustRun(t, Input{
		Body:         body,
		MixedPort:    7897,
		GlobalMerge:  []byte("dns:\n  enable: true\n"),
		ProfileMerge: []byte("dns:\n  nameserver: [9.9.9.9]\n"),
	})
	m := decode(t, out.YAML)
	dns, _ := m["dns"].(map[string]any)
	if dns["enable"] != true {
		t.Fatalf("全局 merge 被覆盖：%v", dns)
	}
	nss, _ := dns["nameserver"].([]any)
	if len(nss) != 1 || nss[0] != "9.9.9.9" {
		t.Fatalf("配置级 merge 未生效：%v", dns["nameserver"])
	}
}

func TestRun_ScriptMutatesConfig(t *testing.T) {
	old := execSandbox
	t.Cleanup(func() { execSandbox = old })
	execSandbox = func(_ context.Context, req sandboxRequest) (sandboxResponse, error) {
		cfg := req.Config.(map[string]any)
		cfg["log-level"] = "warn"
		cfg["profile-name"] = req.ProfileName
		cfg["custom"] = "from-script"
		return sandboxResponse{Config: cfg}, nil
	}

	out := mustRun(t, Input{Body: []byte("proxies: []\n"), MixedPort: 7897, ProfileName: "机场", ProfileScript: []byte("main")})
	m := decode(t, out.YAML)

	if m["log-level"] != "info" {
		t.Fatalf("log-level = %v, want info（回填）", m["log-level"])
	}
	if m["profile-name"] != "机场" {
		t.Fatalf("profile-name = %v", m["profile-name"])
	}
	if m["custom"] != "from-script" {
		t.Fatalf("脚本字段丢失：%v", m["custom"])
	}
	if strings.Join(out.Discarded, ",") != "log-level" {
		t.Fatalf("Discarded = %v, want [log-level]", out.Discarded)
	}
}

func TestRun_ScriptErrorIsClassified(t *testing.T) {
	old := execSandbox
	t.Cleanup(func() { execSandbox = old })
	execSandbox = func(context.Context, sandboxRequest) (sandboxResponse, error) {
		return sandboxResponse{}, context.DeadlineExceeded
	}

	_, err := Run(context.Background(), Input{
		Body:         []byte("proxies: []\n"),
		MixedPort:    7897,
		GlobalScript: []byte("main"),
	})
	if err == nil {
		t.Fatal("脚本失败应返回错误")
	}
	var pe *Error
	if !errors.As(err, &pe) {
		t.Fatalf("错误类型 = %T, want *Error", err)
	}
	if pe.Stage != "global-script" {
		t.Fatalf("Stage = %q, want global-script", pe.Stage)
	}
}

func TestRun_InvalidYAML_PointsLine(t *testing.T) {
	_, err := Run(context.Background(), Input{Body: []byte("a: 1\n  b: 2\n"), MixedPort: 7897})
	if err == nil {
		t.Fatal("非法 YAML 应报错")
	}
	var pe *Error
	if !errors.As(err, &pe) || pe.Line == 0 {
		t.Fatalf("应带行号，得到 %#v", err)
	}
}

func TestRun_EmptyMergeSkipped(t *testing.T) {
	out := mustRun(t, Input{Body: []byte("proxies: []\n"), MixedPort: 7897})
	if !strings.Contains(string(out.YAML), "mixed-port: 7897") {
		t.Fatalf("输出：\n%s", out.YAML)
	}
}

func TestRunSandbox_ExecutesMain(t *testing.T) {
	req := sandboxRequest{
		Script:      `function main(config, name) { config.foo = name; return config }`,
		Config:      map[string]any{"a": 1},
		ProfileName: "p",
	}
	var stdin, stdout bytes.Buffer
	if err := json.NewEncoder(&stdin).Encode(req); err != nil {
		t.Fatal(err)
	}
	if err := RunSandbox(&stdin, &stdout); err != nil {
		t.Fatalf("RunSandbox: %v", err)
	}
	var resp sandboxResponse
	if err := json.Unmarshal(stdout.Bytes(), &resp); err != nil {
		t.Fatalf("响应不是 JSON: %v\n%s", err, stdout.String())
	}
	if resp.Error != "" {
		t.Fatalf("子进程报错: %s", resp.Error)
	}
	cfg, _ := resp.Config.(map[string]any)
	if cfg["foo"] != "p" || cfg["a"] != float64(1) {
		t.Fatalf("结果 = %#v", resp.Config)
	}
}

func TestRunSandbox_MissingMain(t *testing.T) {
	req := sandboxRequest{Script: "var x = 1", Config: map[string]any{}}
	var stdin, stdout bytes.Buffer
	if err := json.NewEncoder(&stdin).Encode(req); err != nil {
		t.Fatal(err)
	}
	if err := RunSandbox(&stdin, &stdout); err != nil {
		t.Fatalf("RunSandbox: %v", err)
	}
	var resp sandboxResponse
	if err := json.Unmarshal(stdout.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(resp.Error, "main") {
		t.Fatalf("Error = %q, want 提到 main", resp.Error)
	}
}

func TestRun_KernelRejectsInvalidConfig(t *testing.T) {
	_, err := Run(context.Background(), Input{
		Body:      []byte("proxies: not-a-list\n"),
		MixedPort: 7897,
	})
	if err == nil {
		t.Fatal("内核拒绝的配置应报错")
	}
	var pe *Error
	if !errors.As(err, &pe) || pe.Stage != "validate" {
		t.Fatalf("错误 = %#v, want validate 阶段", err)
	}
}

func TestRun_ValidationUsesHomeDir(t *testing.T) {
	home := t.TempDir()
	mustRun(t, Input{Body: []byte("proxies: []\n"), MixedPort: 7897, HomeDir: home})
	if got := constant.Path.HomeDir(); got != home {
		t.Fatalf("校验后内核工作目录 = %q, want %q", got, home)
	}
}

func TestRun_NormalizesScalarALPN(t *testing.T) {
	body := []byte(strings.TrimSpace(`
proxies:
  - name: hy2-node
    type: hysteria2
    server: 1.2.3.4
    port: 443
    password: secret
    alpn: h3
proxy-groups:
  - name: Proxy
    type: select
    proxies: [hy2-node]
`))
	out := mustRun(t, Input{Body: body, MixedPort: 7897})
	cfg := decode(t, out.YAML)
	proxies := cfg["proxies"].([]any)
	first := proxies[0].(map[string]any)
	alpn, ok := first["alpn"].([]any)
	if !ok || len(alpn) != 1 || alpn[0] != "h3" {
		t.Fatalf("alpn = %#v, want [h3]", first["alpn"])
	}
}

func TestRun_CascadeCleansEmptyGroupReferences(t *testing.T) {
	body := []byte(strings.TrimSpace(`
proxy-groups:
  - name: EmptyLeaf
    type: select
    proxies: []
  - name: EmptyMid
    type: select
    proxies: [EmptyLeaf]
  - name: Keep
    type: select
    proxies: [EmptyMid, DIRECT]
`))
	out := mustRun(t, Input{Body: body, MixedPort: 7897})
	cfg := decode(t, out.YAML)
	groups := cfg["proxy-groups"].([]any)
	if len(groups) != 1 {
		t.Fatalf("剩余策略组 = %#v, want 仅剩 Keep", groups)
	}
	keep := groups[0].(map[string]any)
	if keep["name"] != "Keep" {
		t.Fatalf("剩余组 = %#v, want Keep", keep)
	}
	refs := keep["proxies"].([]any)
	if len(refs) != 1 || refs[0] != "DIRECT" {
		t.Fatalf("Keep.proxies = %#v, want [DIRECT]", refs)
	}
}
