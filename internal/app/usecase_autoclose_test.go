package app

import (
	"context"
	"errors"
	"log/slog"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/myclash/myclash/internal/config/profiles"
	"github.com/myclash/myclash/internal/config/verge"
	"github.com/myclash/myclash/internal/core/logger"
	"github.com/myclash/myclash/internal/mihomo/client"
)

// autocloseFakeClient 模拟实现 connSource 与 kernelClient 的测试桩并记录全部断开次数。
type autocloseFakeClient struct {
	fakeKernelClient
	closeAllCount atomic.Int32
	closeAllErr   atomic.Pointer[error]
}

func (f *autocloseFakeClient) ConnectionsDetail(_ context.Context) (client.ConnectionSnapshot, error) {
	return client.ConnectionSnapshot{}, nil
}

func (f *autocloseFakeClient) CloseConnection(_ context.Context, _ string) error {
	return nil
}

func (f *autocloseFakeClient) CloseAllConnections(_ context.Context) error {
	var err error
	if p := f.closeAllErr.Load(); p != nil {
		err = *p
	}
	f.closeAllCount.Add(1)
	return err
}

func setupAutocloseApp(t *testing.T, autoClose *bool) (*App, *autocloseFakeClient, *fakeProxy, string, *logger.Logger) {
	t.Helper()
	dir := t.TempDir()
	logDir := filepath.Join(dir, "logs")
	lg, err := logger.New(logger.Options{Dir: logDir})
	if err != nil {
		t.Fatalf("创建测试日志器失败: %v", err)
	}
	prevDefault := slog.Default()
	slog.SetDefault(slog.New(lg.Handler()))
	t.Cleanup(func() {
		slog.SetDefault(prevDefault)
		_ = lg.Close()
	})

	if autoClose != nil {
		if err := verge.Save(verge.Path(dir), verge.Config{AutoCloseConnection: autoClose}); err != nil {
			t.Fatalf("写入 verge.yaml 失败: %v", err)
		}
	}

	a := New()
	a.SetNotifyFunc(nil)
	a.SetDataDir(dir)
	a.SetAppLogger(lg, logDir)
	a.CreateLocalProfile("p1")
	a.CreateLocalProfile("p2")
	idx, err := profiles.LoadIndex(profiles.IndexPath(dir))
	if err != nil || len(idx.Items) < 2 {
		t.Fatalf("准备两份测试配置失败: idx=%+v err=%v", idx, err)
	}
	for _, it := range idx.Items {
		_ = profiles.WriteItemBody(dir, it, []byte("mixed-port: 7897\nmode: rule\n"))
	}

	cli := &autocloseFakeClient{
		fakeKernelClient: fakeKernelClient{proxies: sampleProxies()},
	}
	eng := &fakeEngine{}
	proxy := &fakeProxy{done: make(chan struct{}, 8)}
	a.SetKernel(eng, cli, 7897)
	a.SetSysproxy(proxy, DefaultProxyHost, DefaultProxyPort)
	return a, cli, proxy, idx.Items[1].UID, lg
}

func waitCountAtLeast(t *testing.T, counter *atomic.Int32, want int32, label string) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if counter.Load() >= want {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("%s 未触发自动断连：got=%d, want>=%d", label, counter.Load(), want)
}

func TestAutoClose_DefaultEnabledTriggersOnAll4EntrypointsAndFailureOnlyWarns(t *testing.T) {
	a, cli, proxy, secondUID, lg := setupAutocloseApp(t, nil)
	t.Cleanup(func() { waitAppIdle(t, a) })
	if !a.Snapshot().Verge.AutoCloseConnection {
		t.Fatal("未显式关闭时默认 AutoCloseConnection 应为 true")
	}

	// 1. SelectProxy 触发一次。
	a.SelectProxy("GLOBAL", "JP 01")
	waitCountAtLeast(t, &cli.closeAllCount, 1, "SelectProxy")

	// 2. SetMode 触发一次。
	a.SetMode("global")
	waitCountAtLeast(t, &cli.closeAllCount, 2, "SetMode")
	a.FlushForTest()
	if a.Snapshot().Run.Mode != "global" {
		t.Fatalf("SetMode 状态未更新: %q", a.Snapshot().Run.Mode)
	}

	// 3. ActivateProfile 触发一次。
	a.ActivateProfile(secondUID)
	waitCountAtLeast(t, &cli.closeAllCount, 3, "ActivateProfile")

	// 4. ApplySysproxy 失败后也应仅记录日志不阻断；首先验证成功触发。
	a.ApplySysproxy(true)
	<-proxy.done
	waitCountAtLeast(t, &cli.closeAllCount, 4, "ApplySysproxy")
	a.FlushForTest()
	if !a.Snapshot().Sysproxy.Enabled {
		t.Fatal("ApplySysproxy 开启状态应正常生效")
	}

	// 5. 当 CloseAllConnections 返回含敏感信息报错时：主动作依然成功且日志脱敏告警。
	closeErr := errors.New(
		"close failed https://user:acpass88@127.0.0.1:9090?token=actok88",
	)
	cli.closeAllErr.Store(&closeErr)
	a.SetMode("direct")
	waitCountAtLeast(t, &cli.closeAllCount, 5, "SetMode(err)")
	a.FlushForTest()
	if a.Snapshot().Run.Mode != "direct" || a.Snapshot().Run.Failure != "" {
		t.Fatalf("自动断连报错不应阻断主流程：%+v", a.Snapshot().Run)
	}

	entries, _, _ := lg.SnapshotEntries()
	joined := ""
	for _, e := range entries {
		joined += e.Message + "\n"
	}
	if !strings.Contains(joined, "自动关闭旧连接失败") {
		t.Fatalf("未记录自动断连失败告警：%s", joined)
	}
	if strings.Contains(joined, "acpass88") || strings.Contains(joined, "actok88") {
		t.Fatalf("自动断连失败告警泄露敏感凭据：%s", joined)
	}
}

func TestAutoClose_ExplicitFalseSkipsAll4Entrypoints(t *testing.T) {
	disabled := false
	a, cli, proxy, secondUID, _ := setupAutocloseApp(t, &disabled)
	if a.Snapshot().Verge.AutoCloseConnection {
		t.Fatal("显式设置 false 后快照 Verge.AutoCloseConnection 应为 false")
	}

	a.SelectProxy("GLOBAL", "JP 01")
	a.SetMode("global")
	a.ActivateProfile(secondUID)
	a.ApplySysproxy(true)
	<-proxy.done

	time.Sleep(80 * time.Millisecond)
	a.FlushForTest()
	if got := cli.closeAllCount.Load(); got != 0 {
		t.Fatalf("AutoCloseConnection == false 时仍调用 CloseAllConnections %d 次, want 0", got)
	}
}
