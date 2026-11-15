package app

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/myclash/myclash/internal/core/logger"
	"github.com/myclash/myclash/internal/mihomo/client"
)

// fakeLogStreamer 模拟支持多次重连与按通道推送内核日志的 StreamLogs 客户端。
type fakeLogStreamer struct {
	fakeKernelClient
	mu        sync.Mutex
	attempts  int
	activeCtx int32
	handlers  []func(ctx context.Context, onLine func(client.LogLine)) error
}

func (f *fakeLogStreamer) StreamLogs(ctx context.Context, _ string, onLine func(client.LogLine)) error {
	atomic.AddInt32(&f.activeCtx, 1)
	defer atomic.AddInt32(&f.activeCtx, -1)

	f.mu.Lock()
	idx := f.attempts
	f.attempts++
	var h func(context.Context, func(client.LogLine)) error
	if idx < len(f.handlers) {
		h = f.handlers[idx]
	}
	f.mu.Unlock()

	if h != nil {
		return h(ctx, onLine)
	}
	<-ctx.Done()
	return nil
}

func TestLogs_KernelStreamSanitizationBackoffReconnectAndRestart(t *testing.T) {
	t.Parallel()

	var streamSeq atomic.Int32
	readyCh := make(chan struct{})
	cli := &fakeLogStreamer{
		handlers: []func(context.Context, func(client.LogLine)) error{
			// 第 1 次流推送含 4 类敏感信息的行，随后意外断开触发退避重连。
			func(_ context.Context, onLine func(client.LogLine)) error {
				onLine(client.LogLine{Time: "10:00:01", Level: "info", Message: "fetch https://user:pass123@sub.example.com/sub?token=tok999&auth=sec888"})
				onLine(client.LogLine{Time: "10:00:02", Level: "warn", Message: "Authorization: Bearer sk-super-secret-abc, password: rawpassword123"})
				return errors.New("unexpected EOF")
			},
			// 第 2 次重连成功并保持活跃。
			func(ctx context.Context, onLine func(client.LogLine)) error {
				onLine(client.LogLine{Time: "10:00:03", Level: "info", Message: "reconnected clean line"})
				if streamSeq.Add(1) == 1 {
					close(readyCh)
				}
				<-ctx.Done()
				return nil
			},
			// 第 3 次手动重连或内核重启流。
			func(ctx context.Context, onLine func(client.LogLine)) error {
				onLine(client.LogLine{Time: "10:00:04", Level: "info", Message: "fresh restarted stream"})
				<-ctx.Done()
				return nil
			},
		},
	}

	a := New()
	a.SetLogsBatchIntervalForTest(20 * time.Millisecond)
	a.SetLogsBackoffForTest(15*time.Millisecond, 30*time.Millisecond)
	a.SetKernel(&fakeEngine{}, cli, 7897)
	a.publish(func(s *Snapshot) { s.Run.Phase = PhaseReady })
	a.flush()
	a.SetLogsLevel(LogLevelAll)
	a.onKernelReady(cli)

	<-readyCh
	waitSnapshot(t, a, func(s Snapshot) bool {
		return s.Logs.StreamConnected && !s.Logs.Reconnecting && s.Logs.StreamError == "" && len(s.Logs.Entries) >= 3
	})

	snap := a.Snapshot()
	joined := ""
	for _, e := range snap.Logs.Entries {
		joined += e.Message + "\n"
	}
	for _, leak := range []string{"pass123", "tok999", "sec888", "sk-super-secret-abc", "rawpassword123"} {
		if strings.Contains(joined, leak) {
			t.Fatalf("内核日志未在入 Ring 前脱敏！发现明文 %q：%s", leak, joined)
		}
	}
	if !strings.Contains(joined, "reconnected clean line") {
		t.Fatalf("退避重连后未收到新流日志：%s", joined)
	}

	// 手动 ReconnectCoreLogs 与再次 onKernelReady 都应安全切换而不泄漏旧流。
	a.ReconnectCoreLogs()
	waitSnapshot(t, a, func(s Snapshot) bool {
		for _, e := range s.Logs.Entries {
			if strings.Contains(e.Message, "fresh restarted stream") {
				return true
			}
		}
		return false
	})
	a.onKernelReady(cli)
	time.Sleep(40 * time.Millisecond)
	if active := atomic.LoadInt32(&cli.activeCtx); active > 1 {
		t.Fatalf("内核重启后旧流未取消，同时存在 %d 条活跃流", active)
	}
	a.stopKernelLogStream()
}

func TestLogs_RingEvictionMixedZeroErrorLossAndAllErrorStorm(t *testing.T) {
	t.Parallel()

	lineCh := make(chan client.LogLine, 12000)
	cli := &fakeLogStreamer{
		handlers: []func(context.Context, func(client.LogLine)) error{
			func(ctx context.Context, onLine func(client.LogLine)) error {
				for {
					select {
					case <-ctx.Done():
						return nil
					case ln := <-lineCh:
						onLine(ln)
					}
				}
			},
		},
	}

	a := New()
	a.SetLogsBatchIntervalForTest(20 * time.Millisecond)
	a.SetKernel(&fakeEngine{}, cli, 7897)
	a.publish(func(s *Snapshot) { s.Run.Phase = PhaseReady })
	a.flush()
	a.SetLogsLevel(LogLevelAll)
	a.onKernelReady(cli)
	defer a.stopKernelLogStream()

	// 先发 100 条 error + 5400 条 info，混合总计 5500 条：仅非 error 被淘汰，error 丢失 0%。
	for i := range 100 {
		lineCh <- client.LogLine{Time: "10:01:00", Level: "error", Message: fmt.Sprintf("err-keep-%03d", i)}
	}
	for i := range 5400 {
		lineCh <- client.LogLine{Time: "10:01:01", Level: "info", Message: fmt.Sprintf("info-noise-%04d", i)}
	}

	waitSnapshot(t, a, func(s Snapshot) bool {
		return len(s.Logs.Entries) == 5000 && s.Logs.DroppedNonErr >= 500
	})
	snapMixed := a.Snapshot()
	if snapMixed.Logs.DroppedErr != 0 {
		t.Fatalf("混合负载不应淘汰任何 error：DroppedErr = %d", snapMixed.Logs.DroppedErr)
	}
	errCount := 0
	for _, e := range snapMixed.Logs.Entries {
		if e.Level == LogLevelError {
			errCount++
		}
	}
	if errCount != 100 {
		t.Fatalf("混合负载 error 保留数量 = %d, want 100 (0 丢失)", errCount)
	}

	// 再发 5050 条纯 error 风暴：全部非 error 耗尽后应按 FIFO 淘汰旧 error 并累计 DroppedErr。
	for i := range 5050 {
		lineCh <- client.LogLine{Time: "10:02:00", Level: "error", Message: fmt.Sprintf("storm-err-%04d", i)}
	}
	waitSnapshot(t, a, func(s Snapshot) bool {
		return s.Logs.DroppedErr >= 150
	})
	snapStorm := a.Snapshot()
	if len(snapStorm.Logs.Entries) > 5000 {
		t.Fatalf("全错风暴后缓冲超容：%d > 5000", len(snapStorm.Logs.Entries))
	}
}

func TestLogs_PauseClearDebounceOrderAndAppPreloadOpenDir(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	// 预先落盘一条应用日志，模拟重启后预载尾部。
	preLog := filepath.Join(dir, "myclash.log")
	if err := os.WriteFile(preLog, []byte("2026-05-01T09:00:00Z INFO prev_boot_event\n"), 0o600); err != nil {
		t.Fatalf("写预置日志文件: %v", err)
	}
	l, err := logger.New(logger.Options{Dir: dir})
	if err != nil {
		t.Fatalf("初始化 logger: %v", err)
	}
	defer func() { _ = l.Close() }()

	lineCh := make(chan client.LogLine, 16)
	cli := &fakeLogStreamer{
		handlers: []func(context.Context, func(client.LogLine)) error{
			func(ctx context.Context, onLine func(client.LogLine)) error {
				for {
					select {
					case <-ctx.Done():
						return nil
					case ln := <-lineCh:
						onLine(ln)
					}
				}
			},
		},
	}

	var openedPath string
	a := New()
	a.SetLogsBatchIntervalForTest(15 * time.Millisecond)
	a.SetAppLogger(l, dir)
	a.SetOpenPathFunc(func(p string) error {
		openedPath = p
		return nil
	})
	a.SetKernel(&fakeEngine{}, cli, 7897)
	a.publish(func(s *Snapshot) { s.Run.Phase = PhaseReady })
	a.flush()
	a.onKernelReady(cli)
	defer a.stopKernelLogStream()

	lineCh <- client.LogLine{Time: "10:00:01", Level: "debug", Message: "debug_hidden_by_info"}
	lineCh <- client.LogLine{Time: "10:00:02", Level: "info", Message: "alpha_event"}
	lineCh <- client.LogLine{Time: "10:00:03", Level: "error", Message: "beta_failure"}

	// 默认 Level 为 info，debug 应被过滤。
	waitSnapshot(t, a, func(s Snapshot) bool { return len(s.Logs.Entries) == 2 })

	// 倒序切换。
	a.SetLogsDescending(true)
	waitSnapshot(t, a, func(s Snapshot) bool {
		return s.Logs.Descending && len(s.Logs.Entries) == 2 && strings.Contains(s.Logs.Entries[0].Message, "beta_failure")
	})

	// 80ms 防抖搜索。
	a.SetLogsSearch("alpha")
	time.Sleep(110 * time.Millisecond)
	waitSnapshot(t, a, func(s Snapshot) bool {
		return s.Logs.Query == "alpha" && len(s.Logs.Entries) == 1
	})
	a.SetLogsSearch("")
	time.Sleep(110 * time.Millisecond)

	// 暂停 + 清空组合语义：新写入不刷新 UI，清空后缓冲归空但仍保留 Paused == true。
	a.SetLogsPaused(true)
	waitSnapshot(t, a, func(s Snapshot) bool { return s.Logs.Paused })
	lineCh <- client.LogLine{Time: "10:00:04", Level: "info", Message: "while_paused"}
	time.Sleep(45 * time.Millisecond)
	if len(a.Snapshot().Logs.Entries) != 2 {
		t.Fatalf("暂停态不应向界面追加新行：len = %d, want 2", len(a.Snapshot().Logs.Entries))
	}
	a.ClearLogs()
	waitSnapshot(t, a, func(s Snapshot) bool { return len(s.Logs.Entries) == 0 })
	if !a.Snapshot().Logs.Paused {
		t.Fatal("暂停状态下点击清空后应保留 Paused == true")
	}

	// 恢复后新消息恢复流向视图。
	a.SetLogsPaused(false)
	lineCh <- client.LogLine{Time: "10:00:05", Level: "warning", Message: "resumed_warn"}
	waitSnapshot(t, a, func(s Snapshot) bool { return len(s.Logs.Entries) == 1 })

	// 切换到应用日志应包含启动预载的磁盘尾部记录；OpenLogDir 调入 fake。
	a.SetLogsSource(LogSourceApp)
	waitSnapshot(t, a, func(s Snapshot) bool {
		return s.Logs.Source == LogSourceApp && len(s.Logs.Entries) >= 1
	})
	if !strings.Contains(a.Snapshot().Logs.Entries[0].Message, "prev_boot_event") {
		t.Fatalf("应用日志未包含启动预载磁盘记录：%v", a.Snapshot().Logs.Entries)
	}
	if err := a.OpenLogDir(); err != nil {
		t.Fatalf("OpenLogDir: %v", err)
	}
	if openedPath != dir {
		t.Fatalf("OpenLogDir 传入目录 = %q, want %q", openedPath, dir)
	}
}
