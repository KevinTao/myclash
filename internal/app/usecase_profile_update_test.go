package app

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/myclash/myclash/internal/config/profiles"
	"github.com/myclash/myclash/internal/errs"
	"github.com/myclash/myclash/internal/net/sysproxy"
)

// testClock 是可手动推进的时钟，避免测试依赖墙钟时间。
type testClock struct {
	mu sync.Mutex
	t  time.Time
}

// Now 返回当前测试时间。
func (c *testClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.t
}

// Advance 把测试时间向前推进 d。
func (c *testClock) Advance(d time.Duration) {
	c.mu.Lock()
	c.t = c.t.Add(d)
	c.mu.Unlock()
}

// newUpdateTestApp 建一个使用注入时钟、不启动内核的应用。
func newUpdateTestApp(t *testing.T) (*App, string, *testClock) {
	t.Helper()
	dir := t.TempDir()
	clock := &testClock{t: time.Unix(1_800_000_000, 0)}
	a := New()
	a.schedule = func(*App) {}
	a.now = clock.Now
	a.SetDataDir(dir)
	t.Cleanup(a.StopScheduler)
	return a, dir, clock
}

// seedItem 在数据目录写入一份配置与正文。
func seedItem(t *testing.T, dir string, item profiles.Item, body string) profiles.Item {
	t.Helper()
	item.Normalize()
	if err := profiles.WriteBody(dir, item.UID, []byte(body)); err != nil {
		t.Fatalf("WriteBody: %v", err)
	}
	idx, err := profiles.LoadIndex(profiles.IndexPath(dir))
	if err != nil {
		t.Fatalf("LoadIndex: %v", err)
	}
	idx.Upsert(item)
	idx.Current = item.UID
	if err := profiles.SaveIndex(profiles.IndexPath(dir), idx); err != nil {
		t.Fatalf("SaveIndex: %v", err)
	}
	return item
}

// waitBody 轮询配置正文直到等于 want，用于等待后台更新落盘。
func waitBody(t *testing.T, dir, uid, want string) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for {
		body, err := profiles.ReadBody(dir, uid)
		if err == nil && string(body) == want {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("等待正文超时；最后正文 = %q (err=%v)", body, err)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// waitIndex 轮询索引直到条件成立，用于等待后台更新落盘。
func waitIndex(t *testing.T, dir string, cond func(profiles.Index) bool) profiles.Index {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for {
		idx, err := profiles.LoadIndex(profiles.IndexPath(dir))
		if err == nil && cond(idx) {
			return idx
		}
		if time.Now().After(deadline) {
			t.Fatalf("等待索引超时；最后索引 = %+v (err=%v)", idx, err)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func TestUpdateAllProfiles_Summarizes(t *testing.T) {
	dir := t.TempDir()
	clock := &testClock{t: time.Unix(1_800_000_000, 0)}
	okSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("proxies: []\nlog-level: error\n"))
	}))
	defer okSrv.Close()
	badSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	}))
	defer badSrv.Close()
	old := clock.Now().Add(-25 * time.Hour).Unix()
	seedItem(t, dir, profiles.Item{
		UID: "ok", Name: "OK", Type: profiles.SourceRemote, URL: okSrv.URL,
		Status: profiles.StatusActive, Updated: old,
	}, "proxies: []\n")
	seedItem(t, dir, profiles.Item{
		UID: "bad", Name: "Bad", Type: profiles.SourceRemote, URL: badSrv.URL,
		Status: profiles.StatusActive, Updated: old,
	}, "proxies: []\n")

	a := New()
	a.schedule = func(*App) {}
	a.now = clock.Now
	a.SetDataDir(dir)
	t.Cleanup(a.StopScheduler)

	summary := a.UpdateAllProfiles()
	if summary.Succeeded != 1 || summary.Failed != 1 {
		idx, _ := profiles.LoadIndex(profiles.IndexPath(dir))
		t.Fatalf("汇总 = %+v, want 1 成功 1 失败；索引 = %+v", summary, idx)
	}
	okBody, _ := profiles.ReadBody(dir, "ok")
	if string(okBody) != "proxies: []\nlog-level: error\n" {
		t.Fatalf("成功项正文 = %q", okBody)
	}
	badBody, _ := profiles.ReadBody(dir, "bad")
	if string(badBody) != "proxies: []\n" {
		t.Fatalf("失败项正文被覆盖 = %q", badBody)
	}
	a.flush()
	var found bool
	for _, n := range a.Snapshot().Notices {
		if strings.Contains(n.Title, "全部更新") {
			found = true
		}
	}
	if !found {
		t.Fatalf("缺少全部更新汇总通知: %+v", a.Snapshot().Notices)
	}
}

func TestUpdateProfile_ConcurrentCalls_Coalesced(t *testing.T) {
	dir := t.TempDir()
	clock := &testClock{t: time.Unix(1_800_000_000, 0)}
	var calls atomic.Int32
	started := make(chan struct{}, 1)
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		started <- struct{}{}
		<-release
		_, _ = w.Write([]byte("proxies: []\nlog-level: debug\n"))
	}))
	defer srv.Close()
	seedItem(t, dir, profiles.Item{
		UID: "u1", Name: "A", Type: profiles.SourceRemote, URL: srv.URL,
		Status: profiles.StatusActive, Updated: clock.Now().Unix(),
	}, "proxies: []\n")

	a := New()
	a.schedule = func(*App) {}
	a.now = clock.Now
	a.SetDataDir(dir)
	t.Cleanup(a.StopScheduler)

	var wg sync.WaitGroup
	errsOut := make([]error, 2)
	wg.Add(2)
	go func() { defer wg.Done(); errsOut[0] = a.UpdateProfile("u1") }()
	<-started
	go func() { defer wg.Done(); errsOut[1] = a.UpdateProfile("u1") }()
	// 等第二个调用加入在途请求。
	deadline := time.Now().Add(time.Second)
	for a.updateWaiterCount("u1") == 0 {
		if time.Now().After(deadline) {
			t.Fatal("第二个调用未加入在途更新")
		}
		time.Sleep(2 * time.Millisecond)
	}
	close(release)
	wg.Wait()

	if got := calls.Load(); got != 1 {
		t.Fatalf("并发更新请求数 = %d, want 1", got)
	}
	for i, err := range errsOut {
		if err != nil {
			t.Fatalf("第 %d 个调用失败: %v", i, err)
		}
	}
}

func TestSaveProfileOption_PersistsAndValidates(t *testing.T) {
	t.Run("saves", func(t *testing.T) {
		a, dir, _ := newUpdateTestApp(t)
		item := seedItem(t, dir, profiles.Item{
			UID: "u1", Name: "A", Type: profiles.SourceRemote, URL: "https://example.com/sub",
			Status: profiles.StatusActive, Updated: time.Now().Unix(),
		}, "proxies: []\n")
		opt := item.Option
		opt.UpdateInterval = 2880
		edit := ProfileEdit{
			Name: "Renamed", Desc: "desc", URL: item.URL,
			Option: opt,
		}
		if err := a.SaveProfileOption("u1", edit); err != nil {
			t.Fatalf("SaveProfileOption: %v", err)
		}
		idx, _ := profiles.LoadIndex(profiles.IndexPath(dir))
		if idx.Items[0].Name != "Renamed" || idx.Items[0].Desc != "desc" {
			t.Fatalf("字段未持久化: %+v", idx.Items[0])
		}
		if idx.Items[0].Option.UpdateInterval != 2880 {
			t.Fatalf("间隔 = %d", idx.Items[0].Option.UpdateInterval)
		}
		a.flush()
		if row := a.Snapshot().Profiles.Rows[0]; row.Name != "Renamed" {
			t.Fatalf("快照未刷新: %+v", row)
		}
	})

	cases := map[string]ProfileEdit{
		"interval too small": {Name: "A", URL: "https://example.com/sub", Option: profiles.Option{UpdateInterval: 60, Timeout: 30}},
		"timeout too small":  {Name: "A", URL: "https://example.com/sub", Option: profiles.Option{UpdateInterval: 1440, Timeout: 1}},
		"bad url":            {Name: "A", URL: "ftp://example.com/sub", Option: profiles.Option{UpdateInterval: 1440, Timeout: 30}},
		"empty name":         {Name: "  ", URL: "https://example.com/sub", Option: profiles.Option{UpdateInterval: 1440, Timeout: 30}},
	}
	for name, edit := range cases {
		t.Run(name, func(t *testing.T) {
			a, dir, _ := newUpdateTestApp(t)
			seedItem(t, dir, profiles.Item{
				UID: "u1", Name: "A", Type: profiles.SourceRemote, URL: "https://example.com/sub",
				Status: profiles.StatusActive, Updated: time.Now().Unix(),
			}, "proxies: []\n")
			if err := a.SaveProfileOption("u1", edit); err == nil {
				t.Fatal("非法字段应被拒绝")
			}
			idx, _ := profiles.LoadIndex(profiles.IndexPath(dir))
			if idx.Items[0].Name != "A" || idx.Items[0].Option.UpdateInterval != 1440 {
				t.Fatalf("校验失败仍写入了字段: %+v", idx.Items[0])
			}
		})
	}
}

func TestSaveProfileOption_FetchFieldChange_TriggersUpdate(t *testing.T) {
	a, dir, _ := newUpdateTestApp(t)
	okSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("proxies: []\nlog-level: debug\n"))
	}))
	defer okSrv.Close()
	item := seedItem(t, dir, profiles.Item{
		UID: "u1", Name: "A", Type: profiles.SourceRemote, URL: "https://example.com/old",
		Status: profiles.StatusActive, Updated: a.now().Unix(),
	}, "proxies: []\n")

	edit := ProfileEdit{Name: item.Name, URL: okSrv.URL, Option: item.Option}
	if err := a.SaveProfileOption("u1", edit); err != nil {
		t.Fatalf("SaveProfileOption: %v", err)
	}
	waitBody(t, dir, "u1", "proxies: []\nlog-level: debug\n")
}

func TestUpdateProxy_SelfProxyRequiresCore(t *testing.T) {
	a, _, _ := newUpdateTestApp(t)
	a.SetKernel(&fakeEngine{}, &fakeKernelClient{}, 7898)
	item := profiles.Item{UID: "u1", Type: profiles.SourceRemote, URL: "https://example.com/sub"}
	item.Option.SelfProxy = true

	if _, err := a.updateProxy(context.Background(), item); err == nil {
		t.Fatal("内核未就绪时应返回错误")
	} else if got := errs.KindOf(err); got != errs.KindCoreNotReady {
		t.Fatalf("KindOf = %q, want %q", got, errs.KindCoreNotReady)
	}

	a.publish(func(s *Snapshot) { s.Run.Phase = PhaseReady })
	a.flush()
	proxy, err := a.updateProxy(context.Background(), item)
	if err != nil {
		t.Fatalf("内核就绪后仍失败: %v", err)
	}
	if proxy == nil || proxy.String() != "http://127.0.0.1:7898" {
		t.Fatalf("内核代理 = %v", proxy)
	}
}

func TestUpdateProxy_SystemProxy(t *testing.T) {
	a, _, _ := newUpdateTestApp(t)
	f := &fakeProxy{
		done:   make(chan struct{}, 4),
		status: sysproxy.Status{Enabled: true, Host: "127.0.0.1", Port: 7890},
	}
	a.SetSysproxy(f, "127.0.0.1", 7897)
	item := profiles.Item{UID: "u1", Type: profiles.SourceRemote, URL: "https://example.com/sub"}
	item.Option.WithProxy = true

	proxy, err := a.updateProxy(context.Background(), item)
	if err != nil {
		t.Fatalf("updateProxy: %v", err)
	}
	if proxy == nil || proxy.String() != "http://127.0.0.1:7890" {
		t.Fatalf("系统代理 = %v", proxy)
	}

	f.status = sysproxy.Status{Enabled: false}
	if _, err := a.updateProxy(context.Background(), item); err == nil {
		t.Fatal("系统代理关闭时应返回可读错误")
	}
}

func TestUpdateProfile_FailureKeepsOldBodyAndRuntime(t *testing.T) {
	a, dir, clock := newUpdateTestApp(t)
	badSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer badSrv.Close()
	oldBody := "proxies: []\nlog-level: info\n"
	seedItem(t, dir, profiles.Item{
		UID: "u1", Name: "A", Type: profiles.SourceRemote, URL: badSrv.URL,
		Status: profiles.StatusActive, Updated: clock.Now().Add(-25 * time.Hour).Unix(),
	}, oldBody)
	seedItem(t, dir, profiles.Item{
		UID: "u2", Name: "B", Type: profiles.SourceLocal, URL: "B",
		Status: profiles.StatusActive,
	}, "proxies: []\n")
	runtimePath := filepath.Join(dir, runtimeConfigFile)
	if err := os.WriteFile(runtimePath, []byte("sentinel: true\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	if err := a.UpdateProfile("u1"); err == nil {
		t.Fatal("更新失败应返回错误")
	}
	body, _ := profiles.ReadBody(dir, "u1")
	if string(body) != oldBody {
		t.Fatalf("失败后正文被覆盖: %q", body)
	}
	runtime, _ := os.ReadFile(runtimePath)
	if string(runtime) != "sentinel: true\n" {
		t.Fatalf("失败后运行时配置被改写: %q", runtime)
	}
	// 失败后旧正文仍可切换为当前配置。
	a.ActivateProfile("u1")
	a.flush()
	idx, _ := profiles.LoadIndex(profiles.IndexPath(dir))
	if idx.Current != "u1" || idx.Items[0].Status != profiles.StatusActive {
		t.Fatalf("失败破坏了当前项: %+v", idx)
	}
	body, _ = profiles.ReadBody(dir, "u1")
	if string(body) != oldBody {
		t.Fatalf("切换后正文 = %q", body)
	}
	runtime, _ = os.ReadFile(runtimePath)
	if string(runtime) != "sentinel: true\n" {
		t.Fatalf("切换失败项时改写了运行时配置: %q", runtime)
	}
}

// updateWaiterCount 读取某个 uid 在途更新的等待者数量。
func (a *App) updateWaiterCount(uid string) int {
	a.updMu.Lock()
	defer a.updMu.Unlock()
	call := a.updating[uid]
	if call == nil {
		return 0
	}
	return int(call.waiters.Load())
}
