package enhance

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"
)

// TestMain 让测试二进制同时充当脚本沙箱与 RSS 看门狗的辅助进程。
func TestMain(m *testing.M) {
	if len(os.Args) == 2 {
		switch os.Args[1] {
		case "--script-sandbox":
			if err := RunSandbox(os.Stdin, os.Stdout); err != nil {
				os.Exit(1)
			}
			os.Exit(0)
		case "--rss-helper":
			// 被看门狗终止前一直存活，避免测试依赖真实脚本。
			time.Sleep(30 * time.Second)
			os.Exit(0)
		}
	}
	os.Exit(m.Run())
}

func TestRunSandboxProcess_ExecutesMain(t *testing.T) {
	resp, err := runSandboxProcess(context.Background(), sandboxRequest{
		Script:      `function main(c, n) { c.foo = n; return c }`,
		Config:      map[string]any{"a": float64(1)},
		ProfileName: "p",
	})
	if err != nil {
		t.Fatalf("runSandboxProcess: %v", err)
	}
	cfg, ok := resp.Config.(map[string]any)
	if !ok {
		t.Fatalf("Config 类型 = %T", resp.Config)
	}
	if cfg["foo"] != "p" {
		t.Fatalf("foo = %v, want p", cfg["foo"])
	}
}

func TestRunSandboxProcess_Timeout(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()

	_, err := runSandboxProcess(ctx, sandboxRequest{
		Script: `function main(c) { while (true) {} }`,
		Config: map[string]any{},
	})
	if err == nil {
		t.Fatal("死循环应超时")
	}
	if !strings.Contains(err.Error(), "超过") && !strings.Contains(err.Error(), "退出") {
		t.Fatalf("错误 = %v", err)
	}
}
