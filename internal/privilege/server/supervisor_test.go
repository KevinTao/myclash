package server

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/myclash/myclash/internal/config/store"
	"github.com/myclash/myclash/internal/errs"
	"github.com/myclash/myclash/internal/privilege/proto"
)

// writeStateForTest 写入内核状态文件。
func writeStateForTest(path string, rec StateRecord) error {
	return store.WriteJSON(path, rec)
}

// fakeChild 是可控的假内核进程。
type fakeChild struct {
	pid      int
	mu       sync.Mutex
	cmds     []string
	killed   bool
	done     chan struct{}
	err      error
	writeErr error
	// ignoreShutdown 表示收到 shutdown 也不退出，用于超时强杀用例。
	ignoreShutdown bool
}

// PID 返回进程号。
func (c *fakeChild) PID() int { return c.pid }

// WriteCommand 记录收到的控制命令。
func (c *fakeChild) WriteCommand(line string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.writeErr != nil {
		return c.writeErr
	}
	c.cmds = append(c.cmds, line)
	if line == "shutdown" && !c.ignoreShutdown {
		c.finish(nil)
	}
	return nil
}

// Kill 记录强杀。
func (c *fakeChild) Kill() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.killed = true
	c.finish(errors.New("killed"))
	return nil
}

// Done 在进程退出后关闭。
func (c *fakeChild) Done() <-chan struct{} { return c.done }

// ExitErr 返回退出原因。
func (c *fakeChild) ExitErr() error {
	<-c.done
	return c.err
}

// finish 模拟进程退出；调用方必须持有锁。
func (c *fakeChild) finish(err error) {
	select {
	case <-c.done:
	default:
		c.err = err
		close(c.done)
	}
}

// commands 返回收到的命令副本。
func (c *fakeChild) commands() []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]string(nil), c.cmds...)
}

// fakeProcs 是可控的进程查询。
type fakeProcs struct {
	alive     map[int]bool
	cmdline   map[int]string
	terminate []int
	kills     []int
}

// Alive 报告进程是否存在。
func (p *fakeProcs) Alive(pid int) bool { return p.alive[pid] }

// CommandLine 返回命令行。
func (p *fakeProcs) CommandLine(pid int) (string, error) {
	if line, ok := p.cmdline[pid]; ok {
		return line, nil
	}
	return "", errors.New("no such process")
}

// Terminate 记录温和终止。
func (p *fakeProcs) Terminate(pid int) error {
	p.terminate = append(p.terminate, pid)
	p.alive[pid] = false
	return nil
}

// Kill 记录强杀。
func (p *fakeProcs) Kill(pid int) error {
	p.kills = append(p.kills, pid)
	p.alive[pid] = false
	return nil
}

// supervisorFixture 组装注入依赖的监督器。
type supervisorFixture struct {
	sup      *Supervisor
	children []*fakeChild
	procs    *fakeProcs
	probeErr error
	state    string
	rec      InstallRecord
	mu       sync.Mutex
}

// newFixture 创建监督器与假依赖。
func newFixture(t *testing.T) *supervisorFixture {
	t.Helper()

	dataDir := t.TempDir()
	f := &supervisorFixture{
		procs: &fakeProcs{alive: map[int]bool{}, cmdline: map[int]string{}},
		state: filepath.Join(dataDir, "state.json"),
		rec:   testRecord(t, dataDir),
	}
	spawn := func(_ context.Context, spec LaunchSpec) (child, error) {
		f.mu.Lock()
		defer f.mu.Unlock()
		ch := &fakeChild{pid: 1000 + len(f.children), done: make(chan struct{})}
		f.children = append(f.children, ch)
		// 生产实现由 execSpawner 写第一行 secret；假实现同样遵守协议。
		_ = ch.WriteCommand("secret " + spec.Secret)
		return ch, nil
	}
	f.sup = NewSupervisor(f.rec, SupervisorOptions{
		Spawn:       spawn,
		Probe:       func(context.Context, string) error { return f.probeErr },
		Procs:       f.procs,
		StatePath:   f.state,
		StopTimeout: 100 * time.Millisecond,
		OrphanGrace: 10 * time.Millisecond,
	})
	return f
}

// startRequest 构造一次合法的启动请求。
func (f *supervisorFixture) startRequest() proto.StartCoreRequest {
	return proto.StartCoreRequest{
		AppPath:    f.rec.AppPath,
		ConfigPath: filepath.Join(f.rec.DataDir, "clash-verge.yaml"),
		SocketPath: filepath.Join(f.rec.DataDir, "core.sock"),
		LogPath:    filepath.Join(f.rec.DataDir, "logs", "core.log"),
		Secret:     "0123456789abcdef",
		Mode:       "service",
	}
}

func TestSupervisor_StartAndStatus(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	resp, err := f.sup.Start(context.Background(), f.startRequest())
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	if resp.PID != 1000 {
		t.Fatalf("PID = %d, want 1000", resp.PID)
	}
	info := f.sup.CoreInfo()
	if !info.Running || info.PID != 1000 {
		t.Fatalf("CoreInfo = %+v", info)
	}
	// 状态文件应被写入，供 helper 重启后识别。
	if _, err := os.Stat(f.state); err != nil {
		t.Fatalf("未写入 state.json: %v", err)
	}
	cmds := f.children[0].commands()
	if len(cmds) == 0 || !strings.HasPrefix(cmds[0], "secret ") {
		t.Fatalf("首个命令应是 secret，得到 %v", cmds)
	}
}

func TestSupervisor_StartIsIdempotent(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	req := f.startRequest()
	if _, err := f.sup.Start(context.Background(), req); err != nil {
		t.Fatalf("首次 Start: %v", err)
	}
	resp, err := f.sup.Start(context.Background(), req)
	if err != nil {
		t.Fatalf("重复 Start: %v", err)
	}
	if resp.PID != 1000 {
		t.Fatalf("重复启动 PID = %d, want 复用 1000", resp.PID)
	}
	if len(f.children) != 1 {
		t.Fatalf("进程数 = %d, want 1（不应重复拉起）", len(f.children))
	}
	cmds := f.children[0].commands()
	if cmds[len(cmds)-1] != "reload" {
		t.Fatalf("同配置重复启动应发 reload，得到 %v", cmds)
	}
}

func TestSupervisor_StartWithNewConfigReplacesCore(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	req := f.startRequest()
	if _, err := f.sup.Start(context.Background(), req); err != nil {
		t.Fatalf("首次 Start: %v", err)
	}
	next := req
	next.ConfigPath = filepath.Join(f.rec.DataDir, "clash-verge-new.yaml")
	if _, err := f.sup.Start(context.Background(), next); err != nil {
		t.Fatalf("换配置 Start: %v", err)
	}
	if len(f.children) != 2 {
		t.Fatalf("进程数 = %d, want 2", len(f.children))
	}
	if got := f.children[0].commands(); got[len(got)-1] != "shutdown" {
		t.Fatalf("旧内核应被 shutdown，得到 %v", got)
	}
}

func TestSupervisor_StartRejectsPathsOutsideDataDir(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	req := f.startRequest()
	req.AppPath = "/usr/local/bin/evil"
	if _, err := f.sup.Start(context.Background(), req); errs.KindOf(err) != errs.KindInvalidConfig {
		t.Fatalf("appPath 不一致 KindOf = %q（%v）", errs.KindOf(err), err)
	}

	req = f.startRequest()
	req.ConfigPath = "/tmp/clash-verge.yaml"
	if _, err := f.sup.Start(context.Background(), req); errs.KindOf(err) != errs.KindInvalidConfig {
		t.Fatalf("配置逃逸 KindOf = %q（%v）", errs.KindOf(err), err)
	}
}

func TestSupervisor_StartTimeoutRollsBack(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	f.probeErr = errors.New("socket never ready")
	_, err := f.sup.Start(context.Background(), f.startRequest())
	if errs.KindOf(err) != errs.KindCoreNotReady {
		t.Fatalf("KindOf = %q, want %q（%v）", errs.KindOf(err), errs.KindCoreNotReady, err)
	}
	if len(f.children) != 1 || len(f.children[0].commands()) == 0 {
		t.Fatalf("应先拉起再回滚：%+v", f.children)
	}
	if got := f.children[0].commands(); got[len(got)-1] != "shutdown" {
		t.Fatalf("回滚应 shutdown，得到 %v", got)
	}
	if info := f.sup.CoreInfo(); info.Running {
		t.Fatalf("回滚后不应报告运行中：%+v", info)
	}
}

func TestSupervisor_StopWithoutCore(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	resp, err := f.sup.Stop(context.Background())
	if err != nil {
		t.Fatalf("Stop: %v", err)
	}
	if resp.Stopped {
		t.Fatal("无内核时 Stopped 应为 false")
	}
}

func TestSupervisor_StopSendsShutdown(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	if _, err := f.sup.Start(context.Background(), f.startRequest()); err != nil {
		t.Fatalf("Start: %v", err)
	}
	resp, err := f.sup.Stop(context.Background())
	if err != nil {
		t.Fatalf("Stop: %v", err)
	}
	if !resp.Stopped {
		t.Fatal("Stopped 应为 true")
	}
	if got := f.children[0].commands(); got[len(got)-1] != "shutdown" {
		t.Fatalf("应发 shutdown，得到 %v", got)
	}
	if _, err := os.Stat(f.state); !os.IsNotExist(err) {
		t.Fatalf("停止后应清理 state.json: %v", err)
	}
}

func TestSupervisor_StopKillsAfterTimeout(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	// 用不会自动退出的 child：shutdown 命令不关闭 done。
	stubborn := &fakeChild{pid: 2000, done: make(chan struct{}), ignoreShutdown: true}
	f.sup.opts.Spawn = func(context.Context, LaunchSpec) (child, error) {
		return stubborn, nil
	}
	if _, err := f.sup.Start(context.Background(), f.startRequest()); err != nil {
		t.Fatalf("Start: %v", err)
	}
	if _, err := f.sup.Stop(context.Background()); err != nil {
		t.Fatalf("Stop: %v", err)
	}
	if !stubborn.killed {
		t.Fatal("超时后应强杀内核")
	}
}

func TestSupervisor_Reload(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	req := f.startRequest()
	if _, err := f.sup.Reload(context.Background(), req.ConfigPath); errs.KindOf(err) != errs.KindCoreNotReady {
		t.Fatalf("无内核 KindOf = %q（%v）", errs.KindOf(err), err)
	}
	if _, err := f.sup.Start(context.Background(), req); err != nil {
		t.Fatalf("Start: %v", err)
	}
	if _, err := f.sup.Reload(context.Background(), req.ConfigPath); err != nil {
		t.Fatalf("Reload: %v", err)
	}
	if got := f.children[0].commands(); got[len(got)-1] != "reload" {
		t.Fatalf("应发 reload，得到 %v", got)
	}
	if _, err := f.sup.Reload(context.Background(), "/etc/other.yaml"); errs.KindOf(err) != errs.KindInvalidConfig {
		t.Fatalf("越权路径 KindOf = %q（%v）", errs.KindOf(err), err)
	}
}

func TestSupervisor_ReclaimOrphans(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	rec := StateRecord{
		PID: 5000, StartTime: "2026-11-17T01:00:00Z",
		AppPath: f.rec.AppPath, UpdatedAt: "2026-11-17T01:00:00Z",
	}
	if err := writeStateForTest(f.state, rec); err != nil {
		t.Fatalf("写入状态: %v", err)
	}
	f.procs.alive[5000] = true
	f.procs.cmdline[5000] = f.rec.AppPath + " --core --config /x"

	if err := f.sup.ReclaimOrphans(context.Background()); err != nil {
		t.Fatalf("ReclaimOrphans: %v", err)
	}
	if len(f.procs.terminate) != 1 || f.procs.terminate[0] != 5000 {
		t.Fatalf("应终止孤儿 5000，得到 %v", f.procs.terminate)
	}
	if _, err := os.Stat(f.state); !os.IsNotExist(err) {
		t.Fatalf("回收后应清理状态：%v", err)
	}
}

func TestSupervisor_ReclaimOrphansSkipsReusedPID(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	rec := StateRecord{PID: 6000, AppPath: f.rec.AppPath}
	if err := writeStateForTest(f.state, rec); err != nil {
		t.Fatalf("写入状态: %v", err)
	}
	f.procs.alive[6000] = true
	f.procs.cmdline[6000] = "/usr/bin/other-daemon"

	if err := f.sup.ReclaimOrphans(context.Background()); err != nil {
		t.Fatalf("ReclaimOrphans: %v", err)
	}
	if len(f.procs.terminate) != 0 || len(f.procs.kills) != 0 {
		t.Fatalf("PID 已复用时不应杀进程：%v %v", f.procs.terminate, f.procs.kills)
	}
	if _, err := os.Stat(f.state); !os.IsNotExist(err) {
		t.Fatalf("应清理过期状态：%v", err)
	}
}

func TestSupervisor_ReclaimOrphansIgnoresMissingProcess(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	if err := writeStateForTest(f.state, StateRecord{PID: 7000, AppPath: f.rec.AppPath}); err != nil {
		t.Fatalf("写入状态: %v", err)
	}
	if err := f.sup.ReclaimOrphans(context.Background()); err != nil {
		t.Fatalf("ReclaimOrphans: %v", err)
	}
	if len(f.procs.terminate) != 0 {
		t.Fatalf("进程不存在时不应终止：%v", f.procs.terminate)
	}
}

func TestSupervisor_ReclaimOrphansRespectsContext(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	if err := writeStateForTest(f.state, StateRecord{PID: 8000, AppPath: f.rec.AppPath}); err != nil {
		t.Fatalf("写入状态: %v", err)
	}
	f.procs.alive[8000] = true
	f.procs.cmdline[8000] = f.rec.AppPath + " --core"
	f.sup.opts.OrphanGrace = time.Hour

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := f.sup.ReclaimOrphans(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want context.Canceled", err)
	}
	if len(f.procs.terminate) != 0 {
		t.Fatalf("上下文取消时不应终止：%v", f.procs.terminate)
	}
}
