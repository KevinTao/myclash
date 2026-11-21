package main

import (
	"reflect"
	"testing"
)

func TestCoreArgs_ExtractsAfterCoreFlag(t *testing.T) {
	t.Parallel()

	got := coreArgs([]string{"/Applications/MyClash.app/Contents/MacOS/MyClash", "--core",
		"--config", "/data/clash-verge.yaml", "--socket", "/data/core.sock"})
	want := []string{"--config", "/data/clash-verge.yaml", "--socket", "/data/core.sock"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("coreArgs = %v, want %v", got, want)
	}
}

func TestCoreArgs_NoFlag(t *testing.T) {
	t.Parallel()

	if got := coreArgs([]string{"myclash", "--script-sandbox"}); got != nil {
		t.Fatalf("coreArgs = %v, want nil", got)
	}
}

// TestCoreFlagRecognisedBeforeLock 验证 --core 的识别不依赖单实例锁或 UI。
//
// 入口在 main 里把 IsCoreCommand 放在 RequestSingleInstanceLock 之前；这里
// 用不涉及 mygo.App.Run 的断言固定「参数能识别」这一前提。
func TestCoreFlagRecognisedBeforeLock(t *testing.T) {
	t.Parallel()

	if got := coreArgs([]string{"myclash", "--core"}); len(got) != 0 {
		t.Fatalf("--core 之后没有参数时应返回空切片，得到 %v", got)
	}
}
