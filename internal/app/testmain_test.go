package app

import (
	"os"
	"testing"

	"github.com/myclash/myclash/internal/enhance"
)

// TestMain 让测试二进制同时充当脚本沙箱子进程，使覆写用例能执行真实脚本。
func TestMain(m *testing.M) {
	if len(os.Args) == 2 && os.Args[1] == "--script-sandbox" {
		if err := enhance.RunSandbox(os.Stdin, os.Stdout); err != nil {
			os.Exit(1)
		}
		os.Exit(0)
	}
	os.Exit(m.Run())
}
