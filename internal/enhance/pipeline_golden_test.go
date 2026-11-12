package enhance

import (
	"context"
	"errors"
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/myclash/myclash/internal/errs"
)

// updateGolden 控制是否重写 testdata 下的 golden 文件。
var updateGolden = flag.Bool("update-golden", false, "更新 enhance golden 文件")

// readTestdata 读取一个管道测试样本。
func readTestdata(t *testing.T, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatalf("读取 testdata/%s: %v", name, err)
	}
	return data
}

// useInProcessSandbox 用进程内 goja 执行脚本，避免 golden 用例依赖子进程调度。
func useInProcessSandbox(t *testing.T) {
	t.Helper()
	old := execSandbox
	t.Cleanup(func() { execSandbox = old })
	execSandbox = func(_ context.Context, req sandboxRequest) (sandboxResponse, error) {
		cfg, err := executeScript(req)
		return sandboxResponse{Config: cfg}, err
	}
}

// TestRun_Golden 覆盖无覆写、全局/配置级 Merge 与 Script、执行顺序与权威回填。
func TestRun_Golden(t *testing.T) {
	body := readTestdata(t, "body.yaml")
	globalMerge := readTestdata(t, "global-merge.yaml")
	profileMerge := readTestdata(t, "profile-merge.yaml")
	globalScript := readTestdata(t, "global-script.js")
	profileScript := readTestdata(t, "profile-script.js")

	cases := []struct {
		name   string
		in     Input
		script bool
	}{
		{
			name: "no-override",
			in:   Input{Body: body, MixedPort: 7897},
		},
		{
			name: "global-merge",
			in:   Input{Body: body, MixedPort: 7897, GlobalMerge: globalMerge},
		},
		{
			name: "global-script",
			in: Input{
				Body: body, MixedPort: 7897, ProfileName: "机场 A",
				GlobalScript: globalScript,
			},
			script: true,
		},
		{
			name: "profile-merge",
			in: Input{
				Body: body, MixedPort: 7897,
				GlobalMerge: globalMerge, ProfileMerge: profileMerge,
			},
		},
		{
			name: "profile-script",
			in: Input{
				Body: body, MixedPort: 7897, ProfileName: "机场 A",
				ProfileScript: profileScript,
			},
			script: true,
		},
		{
			name: "order",
			in: Input{
				Body: body, MixedPort: 7897, ProfileName: "机场 A",
				GlobalMerge: globalMerge, GlobalScript: globalScript,
				ProfileMerge: profileMerge, ProfileScript: profileScript,
			},
			script: true,
		},
		{
			name: "authoritative",
			in: Input{
				Body: readTestdata(t, "authoritative.yaml"), MixedPort: 7897,
				GlobalMerge: readTestdata(t, "authoritative-merge.yaml"),
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if tc.script {
				useInProcessSandbox(t)
			}
			out, err := Run(context.Background(), tc.in)
			if err != nil {
				t.Fatalf("Run: %v", err)
			}
			if tc.name == "authoritative" {
				want := "allow-lan,log-level,mixed-port,mode"
				if got := joinDiscarded(out.Discarded); got != want {
					t.Fatalf("Discarded = %s, want %s", got, want)
				}
			}

			path := filepath.Join("testdata", tc.name+".golden.yaml")
			if *updateGolden {
				if err := os.WriteFile(path, out.YAML, 0o600); err != nil {
					t.Fatalf("写入 golden: %v", err)
				}
				return
			}
			want, err := os.ReadFile(path)
			if err != nil {
				t.Fatalf("读取 golden: %v（可用 -update-golden 生成）", err)
			}
			if string(out.YAML) != string(want) {
				t.Fatalf("输出与 golden 不一致\n--- got ---\n%s\n--- want ---\n%s", out.YAML, want)
			}
		})
	}
}

// TestRun_ScriptMemoryLimitIsClassified 验证脚本超内存会被归为 script 类别。
func TestRun_ScriptMemoryLimitIsClassified(t *testing.T) {
	old := execSandbox
	t.Cleanup(func() { execSandbox = old })
	execSandbox = func(context.Context, sandboxRequest) (sandboxResponse, error) {
		return sandboxResponse{}, &sandboxMemoryError{}
	}

	_, err := Run(context.Background(), Input{
		Body:         []byte("proxies: []\n"),
		MixedPort:    7897,
		GlobalScript: []byte("function main(c) { return c }"),
	})
	if err == nil {
		t.Fatal("脚本超内存应返回错误")
	}
	var pe *Error
	if !errors.As(err, &pe) || pe.Stage != "global-script" {
		t.Fatalf("错误 = %#v, want global-script 阶段", err)
	}
	if got := errs.KindOf(err); got != errs.KindScript {
		t.Fatalf("KindOf = %q, want %q", got, errs.KindScript)
	}
}

// joinDiscarded 把丢弃键拼成稳定字符串，便于断言。
func joinDiscarded(items []string) string { return strings.Join(items, ",") }

// sandboxMemoryError 模拟子进程因 RSS 超限被终止。
type sandboxMemoryError struct{}

// Error 实现 error 接口。
func (*sandboxMemoryError) Error() string { return "脚本内存超过 128MiB" }
