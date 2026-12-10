package app

import (
	"context"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/myclash/myclash/internal/config/profiles"
	"github.com/myclash/myclash/internal/mihomo/client"
)

// newTestApp 建一个不依赖墙钟时间的应用：提交由测试显式触发。
func newTestApp() *App {
	a := New()
	a.schedule = func(*App) {} // 不注册定时器，测试手动 flush
	a.SetNotifyFunc(nil)       // 无头测试没有主线程事件循环。
	return a
}

// newProfilesTestApp 建一个带临时数据目录、不启动内核的应用。
func newProfilesTestApp(t *testing.T) (*App, string) {
	t.Helper()
	dir := t.TempDir()
	a := newTestApp()
	a.SetDataDir(dir)
	// 这些用例只断言索引与正文；不注入内核，避免后台启动与临时目录清理竞争。
	a.SetKernel(nil, nil, 0)
	return a, dir
}

// sampleProxies 返回固定的代理表，供快照与列表用例复用。
func sampleProxies() map[string]client.Proxy {
	return map[string]client.Proxy{
		"GLOBAL": {Type: "Selector", Now: "HK 01", All: []string{"HK 01", "JP 01", "DIRECT"}},
		"HK 01":  {Type: "Shadowsocks", History: []client.DelayHistory{{Delay: 120}}},
		"JP 01":  {Type: "Shadowsocks", Alive: true},
		"DIRECT": {Type: "Direct", Alive: true},
	}
}

// fakeEngine 记录启动配置与模式切换。
type fakeEngine struct {
	started bool
	stops   int
	err     error
	mode    string
	config  []byte
}

// SetMode 实现内核能力。
func (f *fakeEngine) SetMode(mode string) error {
	if f.err != nil {
		return f.err
	}
	f.mode = mode
	return nil
}

// Mode 实现内核能力；未设置时返回 rule。
func (f *fakeEngine) Mode() string {
	if f.mode == "" {
		return "rule"
	}
	return f.mode
}

// Start 记录内核收到的配置字节。
func (f *fakeEngine) Start(_ context.Context, cfg []byte) error {
	f.started = true
	f.config = append([]byte(nil), cfg...)
	return f.err
}

// Stop 实现内核能力并记录调用次数。
func (f *fakeEngine) Stop(context.Context) error {
	f.stops++
	f.started = false
	return nil
}

// fakeKernelClient 返回固定的代理表。
type fakeKernelClient struct {
	proxies map[string]client.Proxy
	selects []string
	configs *client.Configs
	// configsSeq 按调用顺序返回 /configs，耗尽后沿用末项。
	configsSeq []client.Configs
	configsAt  int
}

// Proxies 返回固定代理表。
func (f *fakeKernelClient) Proxies(context.Context) (map[string]client.Proxy, error) {
	return f.proxies, nil
}

// Select 记录节点切换。
func (f *fakeKernelClient) Select(_ context.Context, group, node string) error {
	f.selects = append(f.selects, group+"/"+node)
	return nil
}

// Delay 返回固定延迟。
func (f *fakeKernelClient) Delay(context.Context, string, string, int) (int, error) {
	return 0, nil
}

// Configs 返回固定的运行配置（默认 TUN 关闭）；配置了序列时按序返回。
func (f *fakeKernelClient) Configs(context.Context) (client.Configs, error) {
	if len(f.configsSeq) > 0 {
		at := f.configsAt
		if at >= len(f.configsSeq) {
			at = len(f.configsSeq) - 1
		}
		f.configsAt++
		return f.configsSeq[at], nil
	}
	if f.configs == nil {
		return client.Configs{}, nil
	}
	return *f.configs, nil
}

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
	a := newTestApp()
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

// seedProfiles 写入按 uids 顺序的本地配置与索引，并设置当前项。
func seedProfiles(t *testing.T, dir, current string, uids ...string) {
	t.Helper()
	idx := profiles.Index{Current: current}
	for _, uid := range uids {
		it := profiles.Item{
			UID: uid, Name: uid, Type: profiles.SourceLocal, URL: uid,
			File: uid + ".yaml", Status: profiles.StatusActive,
		}
		if err := profiles.WriteBody(dir, uid, []byte("proxies: []\n")); err != nil {
			t.Fatalf("WriteBody(%s): %v", uid, err)
		}
		idx.Items = append(idx.Items, it)
	}
	if err := profiles.SaveIndex(profiles.IndexPath(dir), idx); err != nil {
		t.Fatalf("SaveIndex: %v", err)
	}
}

// writeTestFile 创建父目录并写入测试文件。
func writeTestFile(t *testing.T, path string, data []byte) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
}

// loadTestIndex 读取索引并在失败时终止用例。
func loadTestIndex(t *testing.T, dir string) profiles.Index {
	t.Helper()
	idx, err := profiles.LoadIndex(profiles.IndexPath(dir))
	if err != nil {
		t.Fatalf("LoadIndex: %v", err)
	}
	return idx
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

// waitSnapshot 驱动 flush 直到快照满足条件；用于等待后台用例落定。
func waitSnapshot(t *testing.T, a *App, cond func(Snapshot) bool) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for {
		a.flush()
		if cond(a.Snapshot()) {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("等待快照超时：%+v", a.Snapshot())
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// waitKernelSettled 等待后台内核启动流程结束（Ready、Failed 或未运行）。
//
// 内核启动在 goroutine 里完成；测试结束前等它落定，避免临时目录清理与
// 后台写文件（失败项持久化）竞争。
func waitKernelSettled(t *testing.T, a *App) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	lastCommit := a.Commits()
	quietSince := time.Now()
	for {
		a.flush()
		phase := a.Snapshot().Run.Phase
		if commits := a.Commits(); commits != lastCommit {
			lastCommit = commits
			quietSince = time.Now()
		}
		terminal := phase == PhaseReady || phase == PhaseFailed || phase == PhaseNotRunning
		if terminal && time.Since(quietSince) > 30*time.Millisecond {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("等待内核流程结束超时：%+v", a.Snapshot().Run)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// waitAppIdle 等待后台提交静默一段时间（测试收尾用，避免与临时目录清理竞争）。
func waitAppIdle(t *testing.T, a *App) {
	t.Helper()
	last := a.Commits()
	since := time.Now()
	deadline := time.Now().Add(3 * time.Second)
	for {
		a.flush()
		if commits := a.Commits(); commits != last {
			last = commits
			since = time.Now()
		}
		if time.Since(since) > 40*time.Millisecond {
			return
		}
		if time.Now().After(deadline) {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
}
