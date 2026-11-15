package embed_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/myclash/myclash/internal/mihomo/client"
	"github.com/myclash/myclash/internal/mihomo/embed"
)

// testConfig 是一份最小的运行配置：不监听任何端口，只定义一个策略组与两个
// 节点，用于验证「启动内核 → 读取策略组」这条链路。
const testConfig = `
mixed-port: 0
mode: rule
log-level: silent
proxies:
  - {name: N1, type: socks5, server: 127.0.0.1, port: 1080}
  - {name: N2, type: socks5, server: 127.0.0.1, port: 1081}
proxy-groups:
  - {name: GROUP, type: select, proxies: [N1, N2]}
rules:
  - MATCH,GROUP
`

func TestEmbed_StartAndReadGroups(t *testing.T) {
	if testing.Short() {
		t.Skip("启动真实内核，-short 下跳过")
	}

	// 用短路径：unix socket 的 sun_path 有长度上限，t.TempDir 往往超限。
	dir, mkErr := os.MkdirTemp("", "mc")
	if mkErr != nil {
		t.Fatalf("创建临时目录: %v", mkErr)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	socket := embed.SocketPath(dir)

	// 模拟上一次运行被强杀后残留的 socket 文件：启动必须照样能起来，
	// 否则界面会永远读不到节点。
	if err := os.WriteFile(socket, nil, 0o600); err != nil {
		t.Fatalf("伪造残留 socket: %v", err)
	}

	engine := embed.New(embed.Options{SocketPath: socket, Secret: "test-secret", HomeDir: dir})
	cli := client.NewUnix(socket, "test-secret")

	ctx := context.Background()
	if err := engine.Start(ctx, []byte(testConfig)); err != nil {
		t.Fatalf("启动内核: %v", err)
	}
	t.Cleanup(func() { _ = engine.Stop(context.Background()) })

	// 接口在后台 goroutine 里启动，这里做有上限的就绪探测；
	// 上限只用于把「起不来」变成失败，不用于衡量性能。
	var (
		proxies map[string]client.Proxy
		err     error
	)
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if proxies, err = cli.Proxies(ctx); err == nil {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if err != nil {
		t.Fatalf("读取策略组: %v", err)
	}

	group, ok := proxies["GROUP"]
	if !ok {
		t.Fatalf("未找到策略组 GROUP，实际有 %d 项：%v", len(proxies), keys(proxies))
	}
	if len(group.All) != 2 {
		t.Fatalf("成员数 = %d, want 2：%+v", len(group.All), group.All)
	}
	if group.Now == "" {
		t.Fatal("策略组没有当前选择")
	}
	if !engine.Started() {
		t.Fatal("启动后 Started() 应为 true")
	}
	if err := engine.SetMode("global"); err != nil {
		t.Fatalf("SetMode(global): %v", err)
	}
	if got := engine.Mode(); got != "global" {
		t.Fatalf("Mode() = %q, want global", got)
	}
	if err := engine.SetMode("bad-mode"); err == nil {
		t.Fatal("未知模式 SetMode 应报错")
	}
	canceled, cancel := context.WithCancel(context.Background())
	cancel()
	if err := engine.Stop(canceled); err == nil {
		t.Fatal("已取消 context Stop 应报超时错误")
	}
	if err := engine.Stop(context.Background()); err != nil {
		t.Fatalf("Stop: %v", err)
	}
	if engine.Started() {
		t.Fatal("停止后 Started() 应为 false")
	}
}

func TestSocketPath_AndOversizePathError(t *testing.T) {
	t.Parallel()

	if got := embed.SocketPath(""); got != "" {
		t.Fatalf("空路径 SocketPath = %q, want empty", got)
	}
	longDir := strings.Repeat("dir-", 30)
	shortSock := embed.SocketPath(longDir)
	if !strings.HasPrefix(shortSock, filepath.Clean(os.TempDir())) ||
		!strings.HasSuffix(shortSock, ".sock") {
		t.Fatalf("超长目录未回退临时短路径：%q", shortSock)
	}

	eng := embed.New(embed.Options{SocketPath: strings.Repeat("/ab", 40)})
	if err := eng.Start(context.Background(), []byte(testConfig)); err == nil ||
		!strings.Contains(err.Error(), "unix socket") {
		t.Fatalf("超长 socket 路径 Start 应报错，got %v", err)
	}
}

func keys(m map[string]client.Proxy) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}
