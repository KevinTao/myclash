package app

import (
	"context"
	"os"
	"testing"

	"github.com/myclash/myclash/internal/enhance"
	"github.com/myclash/myclash/internal/mihomo/chainprobe"
)

// TestMain 让测试二进制执行真实脚本和链式测速子进程。
func TestMain(m *testing.M) {
	if len(os.Args) == 2 && os.Args[1] == chainprobe.Command {
		if err := chainprobe.Serve(context.Background(), os.Stdin, os.Stdout); err != nil {
			os.Exit(1)
		}
		os.Exit(0)
	}
	if len(os.Args) == 2 && os.Args[1] == "--script-sandbox" {
		if err := enhance.RunSandbox(os.Stdin, os.Stdout); err != nil {
			os.Exit(1)
		}
		os.Exit(0)
	}
	os.Exit(m.Run())
}
