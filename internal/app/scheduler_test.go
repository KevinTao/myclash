package app

import (
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/myclash/myclash/internal/config/profiles"
)

// startTestScheduler 用测试通道启动调度器，避免真实 30s/5s 计时。
func startTestScheduler(t *testing.T, a *App) (tick, startup chan time.Time) {
	t.Helper()
	tick = make(chan time.Time)
	startup = make(chan time.Time)
	a.startScheduler(schedulerConfig{tick: tick, startup: startup})
	t.Cleanup(a.StopScheduler)
	return tick, startup
}

// stepScheduler 发送一个 tick，并用第二个 tick 作为「上一轮已处理完」的屏障。
func stepScheduler(t *testing.T, tick chan time.Time, now time.Time) {
	t.Helper()
	for range 2 {
		select {
		case tick <- now:
		case <-time.After(time.Second):
			t.Fatal("调度器未接收 tick")
		}
	}
}

func TestScheduler_UpdatesDueProfile(t *testing.T) {
	dir := t.TempDir()
	clock := &testClock{t: time.Unix(1_800_000_000, 0)}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("proxies: []\nlog-level: debug\n"))
	}))
	defer srv.Close()
	seedItem(t, dir, profiles.Item{
		UID: "u1", Name: "A", Type: profiles.SourceRemote, URL: srv.URL,
		Status: profiles.StatusActive, Updated: clock.Now().Add(-25 * time.Hour).Unix(),
	}, "proxies: []\n")

	a := New()
	a.schedule = func(*App) {}
	a.now = clock.Now
	a.SetDataDir(dir)
	t.Cleanup(a.StopScheduler)

	tick, _ := startTestScheduler(t, a)
	stepScheduler(t, tick, clock.Now())

	idx := waitIndex(t, dir, func(idx profiles.Index) bool {
		return len(idx.Items) == 1 && idx.Items[0].Updated == clock.Now().Unix()
	})
	if idx.Items[0].LastError != "" {
		t.Fatalf("成功后仍有错误: %+v", idx.Items[0])
	}
	body, _ := profiles.ReadBody(dir, "u1")
	if string(body) != "proxies: []\nlog-level: debug\n" {
		t.Fatalf("正文 = %q", body)
	}
	a.flush()
	if rows := a.Snapshot().Profiles.Rows; len(rows) != 1 || rows[0].Updating {
		t.Fatalf("更新结束后仍标记进行中: %+v", rows)
	}
}

func TestScheduler_RetriesFailedUpdateOnce(t *testing.T) {
	dir := t.TempDir()
	clock := &testClock{t: time.Unix(1_800_000_000, 0)}
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if calls.Add(1) == 1 {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		_, _ = w.Write([]byte("proxies: []\nlog-level: error\n"))
	}))
	defer srv.Close()
	seedItem(t, dir, profiles.Item{
		UID: "u1", Name: "A", Type: profiles.SourceRemote, URL: srv.URL,
		Status: profiles.StatusActive, Updated: clock.Now().Add(-25 * time.Hour).Unix(),
	}, "proxies: []\n")

	a := New()
	a.schedule = func(*App) {}
	a.now = clock.Now
	a.SetDataDir(dir)
	t.Cleanup(a.StopScheduler)

	tick, _ := startTestScheduler(t, a)
	stepScheduler(t, tick, clock.Now())
	waitIndex(t, dir, func(idx profiles.Index) bool {
		return idx.Items[0].LastFailedAt == clock.Now().Unix()
	})
	if got := calls.Load(); got != 1 {
		t.Fatalf("首次失败后请求数 = %d, want 1", got)
	}

	// 未到 10 分钟，不应重试。
	stepScheduler(t, tick, clock.Now())
	if got := calls.Load(); got != 1 {
		t.Fatalf("重试退避期间请求数 = %d, want 1", got)
	}

	clock.Advance(10 * time.Minute)
	stepScheduler(t, tick, clock.Now())
	waitIndex(t, dir, func(idx profiles.Index) bool {
		return idx.Items[0].Updated == clock.Now().Unix()
	})
	if got := calls.Load(); got != 2 {
		t.Fatalf("重试后请求数 = %d, want 2", got)
	}

	stepScheduler(t, tick, clock.Now())
	if got := calls.Load(); got != 2 {
		t.Fatalf("成功后不应再请求，请求数 = %d", got)
	}
}

func TestScheduler_SkipsPausedAndAutoDisabled(t *testing.T) {
	dir := t.TempDir()
	clock := &testClock{t: time.Unix(1_800_000_000, 0)}
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		_, _ = w.Write([]byte("proxies: []\n"))
	}))
	defer srv.Close()
	old := clock.Now().Add(-25 * time.Hour).Unix()
	seedItem(t, dir, profiles.Item{
		UID: "paused", Name: "Paused", Type: profiles.SourceRemote, URL: srv.URL,
		Status: profiles.StatusActive, Updated: old, Editable: true,
	}, "proxies: []\n")
	seedItem(t, dir, profiles.Item{
		UID: "off", Name: "Off", Type: profiles.SourceRemote, URL: srv.URL,
		Status: profiles.StatusActive, Updated: old,
		Option: profiles.Option{AllowAutoUpdate: profiles.Bool(false)},
	}, "proxies: []\n")

	a := New()
	a.schedule = func(*App) {}
	a.now = clock.Now
	a.SetDataDir(dir)
	t.Cleanup(a.StopScheduler)

	tick, _ := startTestScheduler(t, a)
	stepScheduler(t, tick, clock.Now())
	if got := calls.Load(); got != 0 {
		t.Fatalf("暂停/关闭自动更新的项不应请求，请求数 = %d", got)
	}
}

func TestScheduler_StartupCatchUp(t *testing.T) {
	dir := t.TempDir()
	clock := &testClock{t: time.Unix(1_800_000_000, 0)}
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		_, _ = w.Write([]byte("proxies: []\n"))
	}))
	defer srv.Close()
	seedItem(t, dir, profiles.Item{
		UID: "u1", Name: "A", Type: profiles.SourceRemote, URL: srv.URL,
		Status: profiles.StatusActive, Updated: clock.Now().Add(-25 * time.Hour).Unix(),
	}, "proxies: []\n")

	a := New()
	a.schedule = func(*App) {}
	a.now = clock.Now
	a.SetDataDir(dir)
	t.Cleanup(a.StopScheduler)

	tick, startup := startTestScheduler(t, a)
	select {
	case startup <- clock.Now():
	case <-time.After(time.Second):
		t.Fatal("调度器未接收启动信号")
	}
	// tick 作为屏障，确保启动补更新已处理。
	stepScheduler(t, tick, clock.Now())

	waitIndex(t, dir, func(idx profiles.Index) bool {
		return idx.Items[0].Updated == clock.Now().Unix()
	})
	if got := calls.Load(); got != 1 {
		t.Fatalf("启动补更新请求数 = %d, want 1", got)
	}
}

func TestScheduler_ManualSuccess_ResetsNextSchedule(t *testing.T) {
	dir := t.TempDir()
	clock := &testClock{t: time.Unix(1_800_000_000, 0)}
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		_, _ = w.Write([]byte("proxies: []\nlog-level: info\n"))
	}))
	defer srv.Close()
	seedItem(t, dir, profiles.Item{
		UID: "u1", Name: "A", Type: profiles.SourceRemote, URL: srv.URL,
		Status: profiles.StatusActive, Updated: clock.Now().Add(-25 * time.Hour).Unix(),
	}, "proxies: []\n")

	a := New()
	a.schedule = func(*App) {}
	a.now = clock.Now
	a.SetDataDir(dir)
	t.Cleanup(a.StopScheduler)
	tick, _ := startTestScheduler(t, a)

	if err := a.UpdateProfile("u1"); err != nil {
		t.Fatalf("手动更新: %v", err)
	}
	stepScheduler(t, tick, clock.Now())
	if got := calls.Load(); got != 1 {
		t.Fatalf("手动成功重置计划后不应再自动更新，请求数 = %d", got)
	}
}
