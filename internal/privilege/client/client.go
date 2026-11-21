// Package client 是应用侧访问提权服务的唯一入口。
//
// 它负责拨号、握手（ping + 协议/版本校验）、按 id 复用请求、分级超时与
// 断线重连。所有返回值要么是业务数据，要么是带 errs.Kind 的错误。
package client

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"sync"
	"time"

	"github.com/myclash/myclash/internal/errs"
	"github.com/myclash/myclash/internal/privilege/proto"
)

// 默认超时。与 contracts/helper-protocol.md §5 的表保持一致。
const (
	// DefaultDialTimeout 是建立连接的上限。
	DefaultDialTimeout = 3 * time.Second
	// DefaultRequestTimeout 是普通请求（含 status/stopCore/setProxy）的上限。
	DefaultRequestTimeout = 10 * time.Second
	// DefaultStartTimeout 是 startCore 的客户端上限。
	DefaultStartTimeout = 90 * time.Second
	// DefaultHandshakeTimeout 是 ping 握手的上限。
	DefaultHandshakeTimeout = 2 * time.Second
)

// dialFunc 建立到提权服务的连接；测试可注入 net.Pipe。
type dialFunc func(ctx context.Context, socketPath string) (net.Conn, error)

// Options 是客户端的可注入配置；零值字段使用默认值。
type Options struct {
	// SocketPath 是 unix socket 或命名管道地址；空表示使用平台默认。
	SocketPath string
	// ExpectProto 是期望的协议版本；0 表示 proto.Version。
	ExpectProto uint16
	// ExpectVersion 是期望的服务构建版本；空表示不校验版本。
	ExpectVersion string
	// DialTimeout 覆盖建立连接的默认超时。
	DialTimeout time.Duration
	// RequestTimeout 覆盖普通请求的默认超时。
	RequestTimeout time.Duration
	// StartTimeout 覆盖 startCore 的默认超时。
	StartTimeout time.Duration
	// HandshakeTimeout 覆盖 ping 握手的默认超时。
	HandshakeTimeout time.Duration
	// Dial 替换平台拨号实现，供测试使用。
	Dial dialFunc
}

// Client 是提权服务的并发安全客户端。
//
// 同一时刻只允许一个在途请求：服务端对内核操作本身是串行的，客户端也把
// 写与读成对进行，避免响应错配。
type Client struct {
	opts Options

	mu   sync.Mutex
	conn net.Conn
	// nextID 是下一帧的请求标识，单调递增。
	nextID uint64
	// closed 表示客户端已关闭，之后的调用直接失败。
	closed bool

	// version 与 protoVersion 是握手结果。
	version      string
	protoVersion uint16
	// versionMismatch 表示服务版本与期望不一致：只读操作可用，变更操作拒绝。
	versionMismatch bool
}

// New 用默认超时创建客户端。
func New(socketPath string) *Client {
	return NewWithOptions(Options{SocketPath: socketPath})
}

// NewWithOptions 创建客户端并填充默认值。
func NewWithOptions(opts Options) *Client {
	if opts.SocketPath == "" {
		opts.SocketPath = DefaultSocketPath()
	}
	if opts.ExpectProto == 0 {
		opts.ExpectProto = proto.Version
	}
	if opts.Dial == nil {
		opts.Dial = dial
	}
	if opts.DialTimeout <= 0 {
		opts.DialTimeout = DefaultDialTimeout
	}
	if opts.RequestTimeout <= 0 {
		opts.RequestTimeout = DefaultRequestTimeout
	}
	if opts.StartTimeout <= 0 {
		opts.StartTimeout = DefaultStartTimeout
	}
	if opts.HandshakeTimeout <= 0 {
		opts.HandshakeTimeout = DefaultHandshakeTimeout
	}
	return &Client{opts: opts, nextID: 1}
}

// Ping 做一次健康检查。它也用于探测服务是否在运行。
func (c *Client) Ping(ctx context.Context) (proto.PingResponse, error) {
	var out proto.PingResponse
	err := c.call(ctx, proto.OpPing, proto.PingRequest{}, &out, c.opts.HandshakeTimeout, false)
	return out, err
}

// Version 返回服务构建版本与协议版本。
func (c *Client) Version(ctx context.Context) (proto.VersionResponse, error) {
	var out proto.VersionResponse
	err := c.call(ctx, proto.OpVersion, proto.VersionRequest{}, &out, c.opts.RequestTimeout, false)
	return out, err
}

// Status 返回服务与内核状态。
func (c *Client) Status(ctx context.Context) (proto.StatusResponse, error) {
	var out proto.StatusResponse
	err := c.call(ctx, proto.OpStatus, proto.StatusRequest{}, &out, c.opts.RequestTimeout, false)
	return out, err
}

// StartCore 请求以服务模式启动内核。
func (c *Client) StartCore(
	ctx context.Context, req proto.StartCoreRequest,
) (proto.StartCoreResponse, error) {
	var out proto.StartCoreResponse
	if err := req.Validate(); err != nil {
		return out, errs.Wrap(errs.KindInvalidConfig, proto.OpStartCore, err)
	}
	err := c.call(ctx, proto.OpStartCore, req, &out, c.opts.StartTimeout, true)
	return out, err
}

// StopCore 请求停止服务模式内核；无内核时也算成功。
func (c *Client) StopCore(ctx context.Context) (proto.StopCoreResponse, error) {
	var out proto.StopCoreResponse
	err := c.call(ctx, proto.OpStopCore, proto.StopCoreRequest{}, &out, c.opts.RequestTimeout, true)
	return out, err
}

// ReplaceCore 请求内核重新加载配置。
func (c *Client) ReplaceCore(
	ctx context.Context, configPath string,
) (proto.ReplaceCoreResponse, error) {
	var out proto.ReplaceCoreResponse
	req := proto.ReplaceCoreRequest{ConfigPath: configPath}
	if err := req.Validate(); err != nil {
		return out, errs.Wrap(errs.KindInvalidConfig, proto.OpReplaceCore, err)
	}
	err := c.call(ctx, proto.OpReplaceCore, req, &out, c.opts.RequestTimeout, true)
	return out, err
}

// SetProxy 以管理员权限写入系统代理。
func (c *Client) SetProxy(
	ctx context.Context, req proto.SetProxyRequest,
) (proto.SetProxyResponse, error) {
	var out proto.SetProxyResponse
	if err := req.Validate(); err != nil {
		return out, errs.Wrap(errs.KindInvalidConfig, proto.OpSetProxy, err)
	}
	err := c.call(ctx, proto.OpSetProxy, req, &out, c.opts.RequestTimeout, true)
	return out, err
}

// ClearProxy 以管理员权限关闭系统代理。
func (c *Client) ClearProxy(ctx context.Context) (proto.ClearProxyResponse, error) {
	var out proto.ClearProxyResponse
	err := c.call(ctx, proto.OpClearProxy, proto.ClearProxyRequest{},
		&out, c.opts.RequestTimeout, true)
	return out, err
}

// Close 关闭连接；之后可重新创建客户端。
func (c *Client) Close() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.closed = true
	return c.closeConn()
}

// Negotiated 返回握手结果：服务版本、协议版本与是否已握手。
func (c *Client) Negotiated() (version string, protoVersion uint16, ok bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.version, c.protoVersion, c.conn != nil
}

// VersionMismatch 报告握手时是否发现版本不一致。
func (c *Client) VersionMismatch() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.versionMismatch
}

// call 执行一次请求：加锁、确保连接、写帧、等待响应或超时。
func (c *Client) call(
	ctx context.Context, op string, req, out any, timeout time.Duration, mutating bool,
) error {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		return errs.Wrap(errs.KindServiceAbsent, op, errors.New("客户端已关闭"))
	}
	if mutating && c.versionMismatch {
		return proto.AsError(op, proto.CodeVersionMismatch,
			fmt.Sprintf("服务版本 %s 与期望不一致，需要修复", c.version))
	}
	conn, err := c.ensureConn(ctx, op)
	if err != nil {
		return err
	}

	err = c.roundTrip(ctx, conn, op, req, out)
	if err == nil {
		return nil
	}
	// 只读操作在连接失效时重连一次：状态探测不应因为服务重启而失败。
	if !mutating && errs.KindOf(err) == errs.KindServiceAbsent {
		c.dropConn()
		conn, dialErr := c.ensureConn(ctx, op)
		if dialErr != nil {
			return dialErr
		}
		err = c.roundTrip(ctx, conn, op, req, out)
		if err == nil {
			return nil
		}
	}
	c.dropConn()
	return err
}

// roundTrip 在给定连接上写一帧并在超时前读回响应。
func (c *Client) roundTrip(ctx context.Context, conn net.Conn, op string, req, out any) error {
	id := c.nextID
	c.nextID++
	result := make(chan error, 1)
	go func() { result <- c.exchange(conn, id, op, req, out) }()

	select {
	case err := <-result:
		if err != nil {
			return classify(op, err)
		}
		return nil
	case <-ctx.Done():
		return errs.Wrap(errs.KindTimeout, op, ctx.Err())
	case <-time.After(c.requestBudget()):
		return errs.Wrap(errs.KindTimeout, op, context.DeadlineExceeded)
	}
}

// requestBudget 返回单次往返的兜底时长。
//
// 真正的超时由调用方传入的 ctx 控制；这里只防止注入的 Dial 不响应取消时
// 永久阻塞。
func (c *Client) requestBudget() time.Duration {
	if c.opts.StartTimeout > c.opts.RequestTimeout {
		return c.opts.StartTimeout
	}
	return c.opts.RequestTimeout
}

// ensureConn 返回可用连接；未连接时拨号并握手。
func (c *Client) ensureConn(ctx context.Context, op string) (net.Conn, error) {
	if c.conn != nil {
		return c.conn, nil
	}
	dialCtx, cancel := context.WithTimeout(ctx, c.opts.DialTimeout)
	defer cancel()
	conn, err := c.opts.Dial(dialCtx, c.opts.SocketPath)
	if err != nil {
		return nil, wrapDialError(op, err)
	}
	c.conn = conn
	if err := c.handshake(conn); err != nil {
		c.dropConn()
		return nil, err
	}
	return conn, nil
}

// handshake 用 ping 校验协议与版本。
func (c *Client) handshake(conn net.Conn) error {
	ctx, cancel := context.WithTimeout(context.Background(), c.opts.HandshakeTimeout)
	defer cancel()

	var ping proto.PingResponse
	result := make(chan error, 1)
	go func() { result <- c.exchange(conn, 0, proto.OpPing, proto.PingRequest{}, &ping) }()

	select {
	case err := <-result:
		if err != nil {
			return classify(proto.OpPing, err)
		}
	case <-ctx.Done():
		return errs.Wrap(errs.KindTimeout, proto.OpPing, ctx.Err())
	}
	if ping.Proto != c.opts.ExpectProto {
		return proto.AsError(proto.OpPing, proto.CodeProtoMismatch,
			fmt.Sprintf("服务协议版本 %d，期望 %d", ping.Proto, c.opts.ExpectProto))
	}
	c.version = ping.Version
	c.protoVersion = ping.Proto
	c.versionMismatch = c.opts.ExpectVersion != "" && ping.Version != c.opts.ExpectVersion
	return nil
}

// exchange 写请求并读回同 id 的响应。
func (c *Client) exchange(conn net.Conn, id uint64, op string, req, out any) error {
	if err := proto.WriteRequest(conn, id, op, req); err != nil {
		return err
	}
	gotID, resp, err := proto.ReadResponse(conn)
	if err != nil {
		return err
	}
	if gotID != id {
		return fmt.Errorf("响应 id %d 与请求 %d 不匹配", gotID, id)
	}
	return resp.Decode(out)
}

// closeConn 关闭并清空当前连接。
func (c *Client) closeConn() error {
	if c.conn == nil {
		return nil
	}
	err := c.conn.Close()
	c.conn = nil
	return err
}

// dropConn 在连接不可信时丢弃它，下一次调用重新拨号。
func (c *Client) dropConn() {
	_ = c.closeConn()
	c.version = ""
	c.protoVersion = 0
	c.versionMismatch = false
}

// wrapDialError 把拨号失败映射为「服务不可用」，保留已分类的错误。
func wrapDialError(op string, err error) error {
	if kind := errs.KindOf(err); kind != errs.KindUnknown {
		return errs.Wrap(kind, op, err)
	}
	return errs.Wrap(errs.KindServiceAbsent, op, err)
}

// classify 把帧层错误映射为带分类的对外错误。
func classify(op string, err error) error {
	var coded *proto.Error
	if errors.As(err, &coded) {
		return errs.Wrap(coded.Code.Kind(), op, coded)
	}
	var perr *proto.ProtocolError
	if errors.As(err, &perr) {
		return errs.Wrap(perr.Code.Kind(), op, perr)
	}
	if errors.Is(err, io.EOF) || errors.Is(err, net.ErrClosed) {
		return errs.Wrap(errs.KindServiceAbsent, op, errors.New("服务连接已断开"))
	}
	return errs.Wrap(errs.KindServiceAbsent, op, err)
}
