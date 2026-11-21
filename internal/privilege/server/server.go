package server

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"sync"
	"time"

	"github.com/myclash/myclash/internal/core/logger"
	"github.com/myclash/myclash/internal/errs"
	"github.com/myclash/myclash/internal/net/sysproxy"
	"github.com/myclash/myclash/internal/privilege/proto"
)

// idleTimeout 是连接空闲上限；超时由服务端主动关闭，客户端重连即可。
const idleTimeout = 60 * time.Second

// Options 是提权服务的构造参数。
type Options struct {
	// Record 是安装记录：路径白名单与调用方身份的唯一来源。
	Record InstallRecord
	// SocketPath 是监听地址；空表示平台默认。
	SocketPath string
	// Supervisor 覆盖监督器依赖，测试可注入。
	Supervisor SupervisorOptions
	// Proxy 是系统代理写入实现；空表示平台默认。
	Proxy sysproxy.Manager
}

// Service 是提权服务运行时：监听、鉴权、分发。
type Service struct {
	rec        InstallRecord
	socketPath string
	sup        *Supervisor
	handler    *handler
	proxy      sysproxy.Manager

	mu     sync.Mutex
	ln     net.Listener
	conns  map[net.Conn]struct{}
	closed bool
	wg     sync.WaitGroup
}

// NewService 创建服务。
func NewService(opts Options) *Service {
	rec := opts.Record
	socketPath := opts.SocketPath
	if socketPath == "" {
		socketPath = SocketPath()
	}
	proxy := opts.Proxy
	if proxy == nil {
		proxy = sysproxy.Default()
	}
	sup := NewSupervisor(rec, opts.Supervisor)
	s := &Service{
		rec:        rec,
		socketPath: socketPath,
		sup:        sup,
		proxy:      proxy,
		conns:      map[net.Conn]struct{}{},
	}
	s.handler = &handler{rec: rec, sup: sup, proxy: proxy, opsMu: newKernelOps()}
	return s
}

// Supervisor 返回内核监督器，供退出清理与状态查询使用。
func (s *Service) Supervisor() *Supervisor { return s.sup }

// SocketPath 返回实际监听地址。
func (s *Service) SocketPath() string { return s.socketPath }

// Serve 监听并处理连接，直到上下文结束或 Close。
func (s *Service) Serve(ctx context.Context) error {
	ln, err := listen(s.socketPath, s.rec.GID)
	if err != nil {
		return errs.Wrap(errs.KindUnsupported, "监听提权服务", err)
	}
	s.mu.Lock()
	s.ln = ln
	s.mu.Unlock()

	go func() {
		<-ctx.Done()
		_ = s.Close()
	}()

	for {
		conn, acceptErr := ln.Accept()
		if acceptErr != nil {
			if s.isClosed() {
				return nil
			}
			slog.Warn("接受提权连接失败", "err", logger.Sanitize(acceptErr.Error()))
			time.Sleep(100 * time.Millisecond)
			continue
		}
		s.track(conn, true)
		s.wg.Add(1)
		go func() {
			defer s.wg.Done()
			defer s.track(conn, false)
			s.handleConn(conn)
		}()
	}
}

// Close 停止监听并关闭现有连接。
func (s *Service) Close() error {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return nil
	}
	s.closed = true
	ln := s.ln
	conns := make([]net.Conn, 0, len(s.conns))
	for conn := range s.conns {
		conns = append(conns, conn)
	}
	s.mu.Unlock()

	if ln != nil {
		_ = ln.Close()
	}
	for _, conn := range conns {
		_ = conn.Close()
	}
	return nil
}

// handleConn 校验身份后循环处理请求。
func (s *Service) handleConn(conn net.Conn) {
	defer func() { _ = conn.Close() }()
	if err := CheckPeer(conn, s.rec); err != nil {
		slog.Warn("拒绝提权服务调用", "err", logger.Sanitize(err.Error()))
		_ = proto.WriteResponse(conn, 0, proto.Failure(proto.CodePermission, "调用方身份不被允许"))
		return
	}
	for {
		_ = conn.SetReadDeadline(time.Now().Add(idleTimeout))
		id, op, body, err := proto.ReadRequest(conn)
		if err != nil {
			var perr *proto.ProtocolError
			if errors.As(err, &perr) {
				_ = proto.WriteResponse(conn, id, proto.Failure(perr.Code, perr.Reason))
			}
			return
		}
		started := time.Now()
		ctx, cancel := context.WithTimeout(context.Background(), timeoutFor(op))
		resp := s.handler.dispatch(ctx, op, body)
		cancel()
		slog.Info("提权操作", "op", op, "code", resp.Code,
			"ms", time.Since(started).Milliseconds())
		if err := proto.WriteResponse(conn, id, resp); err != nil {
			return
		}
	}
}

// isClosed 报告服务是否已关闭。
func (s *Service) isClosed() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.closed
}

// track 登记或移除连接。
func (s *Service) track(conn net.Conn, add bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if add {
		s.conns[conn] = struct{}{}
		return
	}
	delete(s.conns, conn)
}

// timeoutFor 返回各操作的上下文超时，与服务端 deadline 表一致。
func timeoutFor(op string) time.Duration {
	switch op {
	case proto.OpPing, proto.OpVersion, proto.OpStatus:
		return 2 * time.Second
	case proto.OpStartCore:
		return 95 * time.Second
	case proto.OpStopCore, proto.OpReplaceCore:
		return 15 * time.Second
	default:
		return 10 * time.Second
	}
}
