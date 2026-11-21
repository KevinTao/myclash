package server

import (
	"context"
	"errors"
	"net"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/myclash/myclash/internal/config/store"
	"github.com/myclash/myclash/internal/errs"
	"github.com/myclash/myclash/internal/privilege/proto"
)

// 内核监督的默认时长。
const (
	// defaultStopTimeout 是 shutdown 后等待内核退出的上限，超时强杀。
	defaultStopTimeout = 5 * time.Second
	// defaultOrphanGrace 是回收孤儿内核前的宽限时间。
	defaultOrphanGrace = 10 * time.Second
	// reloadGrace 是 replaceCore 判定成功前的观察窗口。
	reloadGrace = 300 * time.Millisecond
)

// StateRecord 是服务侧记录的内核进程状态（state.json）。
//
// 它用于 helper 重启后识别仍然存在（或已成孤儿）的内核进程；写入 0600。
type StateRecord struct {
	// PID 是内核进程号。
	PID int `json:"pid"`
	// StartTime 是内核启动时间（RFC 3339）。
	StartTime string `json:"start_time"`
	// AppPath 是内核可执行文件路径，用于防止 PID 复用误杀。
	AppPath string `json:"app_path"`
	// ConfigPath 是内核使用的配置路径。
	ConfigPath string `json:"config_path,omitempty"`
	// SocketPath 是内核 REST socket 路径。
	SocketPath string `json:"socket_path,omitempty"`
	// UpdatedAt 是记录写入时间。
	UpdatedAt string `json:"updated_at"`
}

// SupervisorOptions 是监督器的可注入依赖；零值使用生产实现。
type SupervisorOptions struct {
	// Spawn 启动内核进程。
	Spawn spawner
	// Probe 等待内核 socket 就绪。
	Probe func(ctx context.Context, socketPath string) error
	// Procs 查询与终止进程。
	Procs ProcQuery
	// StatePath 是 state.json 路径。
	StatePath string
	// StopTimeout 是优雅停止的上限。
	StopTimeout time.Duration
	// OrphanGrace 是回收孤儿的宽限时间。
	OrphanGrace time.Duration
	// Now 返回当前时间，测试可注入。
	Now func() time.Time
}

// Supervisor 监督服务模式的内核进程：启动、重载、停止、孤儿回收。
type Supervisor struct {
	rec  InstallRecord
	opts SupervisorOptions

	mu sync.Mutex
	// current 是当前内核；进程退出后置空。
	current *coreProc
}

// coreProc 是一次内核运行。
type coreProc struct {
	child      child
	configPath string
	socketPath string
	startedAt  time.Time
}

// exited 报告内核是否已退出。
func (p *coreProc) exited() bool {
	select {
	case <-p.child.Done():
		return true
	default:
		return false
	}
}

// NewSupervisor 创建监督器并补齐默认依赖。
func NewSupervisor(rec InstallRecord, opts SupervisorOptions) *Supervisor {
	if opts.Spawn == nil {
		opts.Spawn = execSpawner
	}
	if opts.Probe == nil {
		opts.Probe = probeSocket
	}
	if opts.Procs == nil {
		opts.Procs = systemProc{}
	}
	if opts.StatePath == "" {
		opts.StatePath = StatePath()
	}
	if opts.StopTimeout <= 0 {
		opts.StopTimeout = defaultStopTimeout
	}
	if opts.OrphanGrace <= 0 {
		opts.OrphanGrace = defaultOrphanGrace
	}
	if opts.Now == nil {
		opts.Now = time.Now
	}
	return &Supervisor{rec: rec, opts: opts}
}

// Start 启动内核；同配置重复调用等价于 reload。
func (s *Supervisor) Start(
	ctx context.Context, req proto.StartCoreRequest,
) (proto.StartCoreResponse, error) {
	if err := s.validateRequest(req); err != nil {
		return proto.StartCoreResponse{}, err
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if s.current != nil && !s.current.exited() {
		if s.current.configPath == req.ConfigPath && s.current.socketPath == req.SocketPath {
			if err := s.current.child.WriteCommand("reload"); err == nil {
				s.persistState(s.current)
				return proto.StartCoreResponse{
					PID: s.current.child.PID(), Version: s.rec.Version,
				}, nil
			}
		}
		s.stopLocked()
	}

	spec := LaunchSpec{
		AppPath: req.AppPath, ConfigPath: req.ConfigPath,
		SocketPath: req.SocketPath, LogPath: req.LogPath, Secret: req.Secret,
	}
	ch, err := s.opts.Spawn(ctx, spec)
	if err != nil {
		return proto.StartCoreResponse{}, errs.Wrap(errs.KindCoreNotReady, proto.OpStartCore, err)
	}
	proc := &coreProc{
		child: ch, configPath: req.ConfigPath,
		socketPath: req.SocketPath, startedAt: s.opts.Now(),
	}
	s.current = proc
	s.persistState(proc)

	if err := s.opts.Probe(ctx, req.SocketPath); err != nil {
		s.stopLocked()
		return proto.StartCoreResponse{}, proto.AsError(
			proto.OpStartCore, proto.CodeCoreStartFailed, "内核未在期限内就绪")
	}
	return proto.StartCoreResponse{PID: ch.PID(), Version: s.rec.Version}, nil
}

// Stop 停止内核；无内核时返回成功且 Stopped=false。
func (s *Supervisor) Stop(context.Context) (proto.StopCoreResponse, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.stopLocked(), nil
}

// Reload 让内核重新加载配置。
func (s *Supervisor) Reload(
	_ context.Context, configPath string,
) (proto.ReplaceCoreResponse, error) {
	if !s.rec.AllowsConfigPath(configPath) {
		return proto.ReplaceCoreResponse{}, proto.AsError(
			proto.OpReplaceCore, proto.CodeInvalidRequest, "配置路径不在数据目录内")
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	proc := s.current
	if proc == nil || proc.exited() {
		s.current = nil
		s.removeState()
		return proto.ReplaceCoreResponse{}, proto.AsError(
			proto.OpReplaceCore, proto.CodeCoreNotRunning, "内核不在运行")
	}
	if err := proc.child.WriteCommand("reload"); err != nil {
		return proto.ReplaceCoreResponse{}, proto.AsError(
			proto.OpReplaceCore, proto.CodeCoreNotRunning, "无法向内核下达重载命令")
	}
	select {
	case <-proc.child.Done():
		s.current = nil
		s.removeState()
		return proto.ReplaceCoreResponse{}, proto.AsError(
			proto.OpReplaceCore, proto.CodeCoreStartFailed, "内核在重载后退出")
	case <-time.After(reloadGrace):
		proc.configPath = configPath
		s.persistState(proc)
		return proto.ReplaceCoreResponse{Reloaded: true}, nil
	}
}

// CoreInfo 返回内核状态；helper 重启后也能从 state.json 还原。
func (s *Supervisor) CoreInfo() proto.CoreInfo {
	s.mu.Lock()
	defer s.mu.Unlock()

	if proc := s.current; proc != nil {
		if !proc.exited() {
			return proto.CoreInfo{
				Running: true, PID: proc.child.PID(),
				Config: proc.configPath, StartedAt: proc.startedAt.Format(time.RFC3339),
			}
		}
		s.current = nil
	}
	rec, err := loadState(s.opts.StatePath)
	if err != nil || rec.PID <= 0 {
		return proto.CoreInfo{}
	}
	if !s.opts.Procs.Alive(rec.PID) {
		s.removeState()
		return proto.CoreInfo{}
	}
	return proto.CoreInfo{
		Running: true, PID: rec.PID, Config: rec.ConfigPath, StartedAt: rec.StartTime,
	}
}

// ReclaimOrphans 回收上次遗留的内核进程；宽限期后才动手。
func (s *Supervisor) ReclaimOrphans(ctx context.Context) error {
	rec, err := loadState(s.opts.StatePath)
	if err != nil {
		// 没有状态文件就没有孤儿可回收，这不是失败。
		s.removeState()
		return nil //nolint:nilerr // 见上：无状态即可无孤儿
	}
	if rec.PID <= 0 || rec.AppPath == "" {
		s.removeState()
		return nil
	}
	if !s.opts.Procs.Alive(rec.PID) {
		s.removeState()
		return nil
	}
	// PID 可能已被复用：命令行里必须还能看到安装记录里的应用路径。
	cmdline, cmdErr := s.opts.Procs.CommandLine(rec.PID)
	if cmdErr != nil || !strings.Contains(cmdline, rec.AppPath) {
		s.removeState()
		return nil //nolint:nilerr // 读不到命令行或 PID 已复用：只清理状态，不杀进程
	}

	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(s.opts.OrphanGrace):
	}
	if !s.opts.Procs.Alive(rec.PID) {
		s.removeState()
		return nil
	}
	_ = s.opts.Procs.Terminate(rec.PID)
	if !s.waitGone(rec.PID, s.opts.StopTimeout) {
		_ = s.opts.Procs.Kill(rec.PID)
	}
	s.removeState()
	return nil
}

// Shutdown 停止当前内核，供服务退出时调用。
func (s *Supervisor) Shutdown(context.Context) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.stopLocked()
}

// stopLocked 停止当前内核并清理状态；调用方必须持有锁。
func (s *Supervisor) stopLocked() proto.StopCoreResponse {
	proc := s.current
	if proc == nil {
		s.removeState()
		return proto.StopCoreResponse{Stopped: false}
	}
	_ = proc.child.WriteCommand("shutdown")
	timer := time.NewTimer(s.opts.StopTimeout)
	defer timer.Stop()
	select {
	case <-proc.child.Done():
	case <-timer.C:
		_ = proc.child.Kill()
		select {
		case <-proc.child.Done():
		case <-time.After(2 * time.Second):
		}
	}
	// 上一次被强杀时 socket 文件会留下；内核正常退出也可能来不及删。
	if proc.socketPath != "" {
		_ = os.Remove(proc.socketPath)
	}
	s.current = nil
	s.removeState()
	return proto.StopCoreResponse{Stopped: true}
}

// waitGone 等待进程消失，超时返回 false。
func (s *Supervisor) waitGone(pid int, timeout time.Duration) bool {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if !s.opts.Procs.Alive(pid) {
			return true
		}
		time.Sleep(50 * time.Millisecond)
	}
	return !s.opts.Procs.Alive(pid)
}

// validateRequest 校验启动请求是否落在安装记录的路径白名单内。
func (s *Supervisor) validateRequest(req proto.StartCoreRequest) error {
	if !s.rec.AllowsApp(req.AppPath) {
		return proto.AsError(proto.OpStartCore, proto.CodeInvalidRequest,
			"appPath 与安装记录不一致")
	}
	if !s.rec.AllowsConfigPath(req.ConfigPath) {
		return proto.AsError(proto.OpStartCore, proto.CodeInvalidRequest,
			"配置路径不在数据目录内或文件名不合法")
	}
	if !s.rec.AllowsPath(req.SocketPath) {
		return proto.AsError(proto.OpStartCore, proto.CodeInvalidRequest,
			"socket 路径不在数据目录内")
	}
	if !s.rec.AllowsPath(req.LogPath) {
		return proto.AsError(proto.OpStartCore, proto.CodeInvalidRequest,
			"日志路径不在数据目录内")
	}
	return nil
}

// persistState 原子写入内核状态文件；失败只记日志，不影响启动结果。
func (s *Supervisor) persistState(proc *coreProc) {
	rec := StateRecord{
		PID:        proc.child.PID(),
		StartTime:  proc.startedAt.Format(time.RFC3339),
		AppPath:    s.rec.AppPath,
		ConfigPath: proc.configPath,
		SocketPath: proc.socketPath,
		UpdatedAt:  s.opts.Now().Format(time.RFC3339),
	}
	if err := store.WriteJSON(s.opts.StatePath, rec); err != nil {
		s.logWarn("写入内核状态失败", err)
	}
}

// removeState 删除状态文件；文件不存在不算错误。
func (s *Supervisor) removeState() {
	if err := os.Remove(s.opts.StatePath); err != nil && !errors.Is(err, os.ErrNotExist) {
		s.logWarn("清理内核状态失败", err)
	}
}

// logWarn 记录一条脱敏告警。
func (s *Supervisor) logWarn(msg string, err error) {
	logWarn(msg, err)
}

// loadState 读取内核状态文件。
func loadState(path string) (StateRecord, error) {
	var rec StateRecord
	if err := store.ReadJSON(path, &rec); err != nil {
		return StateRecord{}, err
	}
	return rec, nil
}

// probeSocket 轮询直到 socket 可连接或上下文结束。
func probeSocket(ctx context.Context, socketPath string) error {
	if socketPath == "" {
		return errString("socket 路径为空")
	}
	var lastErr error
	for {
		conn, err := net.DialTimeout("unix", socketPath, 500*time.Millisecond)
		if err == nil {
			_ = conn.Close()
			return nil
		}
		lastErr = err
		select {
		case <-ctx.Done():
			return lastErr
		case <-time.After(100 * time.Millisecond):
		}
	}
}

// errString 是最小的 error 实现。
type errString string

// Error 实现 error 接口。
func (e errString) Error() string { return string(e) }
