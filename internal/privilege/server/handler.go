package server

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"

	"github.com/myclash/myclash/internal/core/logger"
	"github.com/myclash/myclash/internal/errs"
	"github.com/myclash/myclash/internal/net/sysproxy"
	"github.com/myclash/myclash/internal/privilege/proto"
)

// handler 分发白名单操作。它不做鉴权（连接建立时已完成），只做参数校验。
type handler struct {
	rec   InstallRecord
	sup   *Supervisor
	proxy sysproxy.Manager
	opsMu *kernelOps
}

// dispatch 处理一次请求并返回响应信封。
func (h *handler) dispatch(ctx context.Context, op string, body json.RawMessage) proto.Response {
	if !proto.KnownOp(op) {
		return proto.Failure(proto.CodeInvalidRequest, "未知操作")
	}
	switch op {
	case proto.OpPing:
		return proto.Success(proto.PingResponse{Version: h.rec.Version, Proto: proto.Version})
	case proto.OpVersion:
		return proto.Success(proto.VersionResponse{
			Version: h.rec.Version, Proto: proto.Version, InstalledAt: h.rec.InstalledAt,
		})
	case proto.OpStatus:
		core := h.sup.CoreInfo()
		return proto.Success(proto.StatusResponse{
			Service: proto.ServiceInfo{Running: true, Version: h.rec.Version, Proto: proto.Version},
			Core:    core,
		})
	case proto.OpStartCore:
		return h.startCore(ctx, body)
	case proto.OpStopCore:
		return h.stopCore(ctx)
	case proto.OpReplaceCore:
		return h.replaceCore(ctx, body)
	case proto.OpSetProxy:
		return h.setProxy(ctx, body)
	case proto.OpClearProxy:
		return h.clearProxy(ctx)
	default:
		return proto.Failure(proto.CodeInvalidRequest, "未知操作")
	}
}

// startCore 启动服务模式内核。
func (h *handler) startCore(ctx context.Context, body json.RawMessage) proto.Response {
	var req proto.StartCoreRequest
	if err := proto.DecodeRequest(body, &req); err != nil {
		return failureOf(err)
	}
	if err := req.Validate(); err != nil {
		return failureOf(err)
	}
	if !h.opsMu.tryLock() {
		return proto.Failure(proto.CodeBusy, "已有内核操作在进行")
	}
	defer h.opsMu.unlock()
	resp, err := h.sup.Start(ctx, req)
	if err != nil {
		return failureOf(err)
	}
	return proto.Success(resp)
}

// stopCore 停止内核。
func (h *handler) stopCore(ctx context.Context) proto.Response {
	if !h.opsMu.tryLock() {
		return proto.Failure(proto.CodeBusy, "已有内核操作在进行")
	}
	defer h.opsMu.unlock()
	resp, err := h.sup.Stop(ctx)
	if err != nil {
		return failureOf(err)
	}
	return proto.Success(resp)
}

// replaceCore 让内核重载配置。
func (h *handler) replaceCore(ctx context.Context, body json.RawMessage) proto.Response {
	var req proto.ReplaceCoreRequest
	if err := proto.DecodeRequest(body, &req); err != nil {
		return failureOf(err)
	}
	if err := req.Validate(); err != nil {
		return failureOf(err)
	}
	if !h.opsMu.tryLock() {
		return proto.Failure(proto.CodeBusy, "已有内核操作在进行")
	}
	defer h.opsMu.unlock()
	resp, err := h.sup.Reload(ctx, req.ConfigPath)
	if err != nil {
		return failureOf(err)
	}
	return proto.Success(resp)
}

// setProxy 以管理员权限写入系统代理。
func (h *handler) setProxy(ctx context.Context, body json.RawMessage) proto.Response {
	var req proto.SetProxyRequest
	if err := proto.DecodeRequest(body, &req); err != nil {
		return failureOf(err)
	}
	if err := req.Validate(); err != nil {
		return failureOf(err)
	}
	if req.PAC != "" {
		return proto.Failure(proto.CodeUnsupported, "PAC 服务将在后续版本提供")
	}
	cfg := sysproxy.Config{Host: req.Host, Port: req.Port, Bypass: req.Bypass}
	if err := h.proxy.Enable(ctx, cfg); err != nil {
		return failureOf(err)
	}
	return proto.Success(proto.SetProxyResponse{Applied: true})
}

// clearProxy 关闭系统代理。
func (h *handler) clearProxy(ctx context.Context) proto.Response {
	if err := h.proxy.Disable(ctx); err != nil {
		return failureOf(err)
	}
	return proto.Success(proto.ClearProxyResponse{Cleared: true})
}

// failureOf 把错误映射成失败信封，保留结果码并脱敏原因。
func failureOf(err error) proto.Response {
	var coded *proto.Error
	if errors.As(err, &coded) {
		return proto.Failure(coded.Code, coded.Message)
	}
	var perr *proto.ProtocolError
	if errors.As(err, &perr) {
		return proto.Failure(perr.Code, perr.Reason)
	}
	switch errs.KindOf(err) {
	case errs.KindUnsupported:
		return proto.Failure(proto.CodeUnsupported, "当前平台不支持该操作")
	case errs.KindNoPrivilege:
		return proto.Failure(proto.CodePermission, "权限不足")
	case errs.KindInvalidConfig:
		return proto.Failure(proto.CodeInvalidRequest, "参数不合法")
	case errs.KindTimeout:
		return proto.Failure(proto.CodeTimeout, "操作超时")
	case errs.KindCoreNotReady:
		return proto.Failure(proto.CodeCoreStartFailed, "内核未能就绪")
	case errs.KindConflict:
		return proto.Failure(proto.CodeBusy, "操作冲突，请稍后重试")
	case errs.KindServiceAbsent:
		return proto.Failure(proto.CodeCoreNotRunning, "目标未在运行")
	default:
		return proto.Failure(proto.CodeInternal, logger.Sanitize(err.Error()))
	}
}

// kernelOps 串行化内核变更操作；忙时由分发层返回 busy。
type kernelOps struct {
	ch chan struct{}
}

// newKernelOps 创建容量为 1 的串行令牌。
func newKernelOps() *kernelOps { return &kernelOps{ch: make(chan struct{}, 1)} }

// tryLock 尝试取得令牌。
func (k *kernelOps) tryLock() bool {
	select {
	case k.ch <- struct{}{}:
		return true
	default:
		return false
	}
}

// unlock 释放令牌。
func (k *kernelOps) unlock() { <-k.ch }

// logWarn 记录一条脱敏告警日志。
func logWarn(msg string, err error) {
	if err == nil {
		return
	}
	slog.Warn(msg, "err", logger.Sanitize(err.Error()))
}
