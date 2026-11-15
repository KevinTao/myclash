package client

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"
)

func TestStreamLogs_LongStreamOutlivesShortRequestTimeoutAndNormalizesWarn(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	var (
		gotPath  string
		gotQuery string
		mu       sync.Mutex
		lines    []LogLine
	)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotQuery = r.URL.RawQuery
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		flusher, _ := w.(http.Flusher)

		send := func(line string) {
			_, _ = fmt.Fprintln(w, line)
			if flusher != nil {
				flusher.Flush()
			}
		}

		// 首条 structured warning（mihomo 输出为 "warn"）。
		send(`{"time":"12:00:01","level":"warn","message":"dns slow","fields":[{"key":"cost","value":"20ms"}]}`)
		time.Sleep(30 * time.Millisecond)
		// 越过 20ms 常规请求超时后仍可继续收到兼容 {type,payload} 行。
		send(`{"type":"error","payload":"dial upstream failed"}`)
		time.Sleep(30 * time.Millisecond)
		send(`{"time":"12:00:02","level":"info","message":"recovered","fields":[]}`)

		<-r.Context().Done()
	}))
	defer srv.Close()

	// 故意将常规请求客户端超时设为 20ms，验证总耗时 60ms+ 的 StreamLogs 不受其约束。
	c := NewHTTP(srv.URL, "")
	c.http.Timeout = 20 * time.Millisecond

	errCh := make(chan error, 1)
	go func() {
		errCh <- c.StreamLogs(ctx, "debug", func(line LogLine) {
			mu.Lock()
			lines = append(lines, line)
			n := len(lines)
			mu.Unlock()
			if n >= 3 {
				cancel()
			}
		})
	}()

	select {
	case err := <-errCh:
		if err != nil {
			t.Fatalf("ctx 主动取消时 StreamLogs 不应报错，got %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("StreamLogs 未在 ctx 取消后及时退出")
	}

	if gotPath != "/logs" || gotQuery != "level=debug&format=structured" {
		t.Fatalf("流路径与查询参数 = %s?%s, want /logs?level=debug&format=structured", gotPath, gotQuery)
	}

	mu.Lock()
	defer mu.Unlock()
	if len(lines) != 3 {
		t.Fatalf("收到日志条数 = %d, want 3", len(lines))
	}
	if lines[0].Level != "warning" {
		t.Fatalf("warn 未归一为 warning：got %q", lines[0].Level)
	}
	if lines[0].Message != "dns slow cost=20ms" {
		t.Fatalf("structured fields 拼接不对：got %q", lines[0].Message)
	}
	if lines[1].Level != "error" || lines[1].Message != "dial upstream failed" {
		t.Fatalf("兼容旧格式解析异常：%+v", lines[1])
	}
	if lines[2].Level != "info" || lines[2].Message != "recovered" {
		t.Fatalf("第三条日志异常：%+v", lines[2])
	}
}
