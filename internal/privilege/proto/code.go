package proto

import "github.com/myclash/myclash/internal/errs"

// Code 是服务返回的结果码，取值见 contracts/helper-protocol.md §3。
type Code string

// 结果码常量。它们与 errs.Kind 一一映射，UI 只需看错误分类。
const (
	// CodeOK 表示成功。
	CodeOK Code = "ok"
	// CodePermission 表示无权限或授权被拒。
	CodePermission Code = "permission"
	// CodeNotInstalled 表示服务未安装。
	CodeNotInstalled Code = "notInstalled"
	// CodeVersionMismatch 表示服务版本与应用期望不一致。
	CodeVersionMismatch Code = "versionMismatch"
	// CodeProtoMismatch 表示协议版本不一致。
	CodeProtoMismatch Code = "protoMismatch"
	// CodeInvalidRequest 表示参数、路径或大小非法。
	CodeInvalidRequest Code = "invalidRequest"
	// CodeBusy 表示已有在途操作。
	CodeBusy Code = "busy"
	// CodeCoreStartFailed 表示内核启动失败。
	CodeCoreStartFailed Code = "coreStartFailed"
	// CodeCoreNotRunning 表示内核不在运行。
	CodeCoreNotRunning Code = "coreNotRunning"
	// CodeTimeout 表示操作超时。
	CodeTimeout Code = "timeout"
	// CodeUnsupported 表示平台不支持。
	CodeUnsupported Code = "unsupported"
	// CodeInternal 表示其它内部失败。
	CodeInternal Code = "internal"
)

// Valid 报告 code 是否是已知结果码。
func (c Code) Valid() bool {
	switch c {
	case CodeOK, CodePermission, CodeNotInstalled, CodeVersionMismatch, CodeProtoMismatch,
		CodeInvalidRequest, CodeBusy, CodeCoreStartFailed, CodeCoreNotRunning,
		CodeTimeout, CodeUnsupported, CodeInternal:
		return true
	}
	return false
}

// Kind 把结果码映射为统一的错误类别。
//
// 不新增 errs.Kind：版本不匹配与忙都归为「冲突」，界面依据 Code 与分类
// 组合出「需要修复」「稍后重试」等文案。
func (c Code) Kind() errs.Kind {
	switch c {
	case CodePermission:
		return errs.KindNoPrivilege
	case CodeNotInstalled:
		return errs.KindServiceAbsent
	case CodeVersionMismatch, CodeProtoMismatch, CodeBusy:
		return errs.KindConflict
	case CodeInvalidRequest:
		return errs.KindInvalidConfig
	case CodeCoreStartFailed, CodeCoreNotRunning:
		return errs.KindCoreNotReady
	case CodeTimeout:
		return errs.KindTimeout
	case CodeUnsupported:
		return errs.KindUnsupported
	default:
		return errs.KindUnknown
	}
}

// Error 是带结果码的错误，供客户端把服务端拒绝映射成 errs.Kind。
type Error struct {
	// Code 是服务返回的结果码。
	Code Code
	// Message 是可读原因，已由服务端脱敏。
	Message string
	// Op 是被中断的操作名。
	Op string
}

// Error 实现 error 接口。
func (e *Error) Error() string {
	if e.Op == "" {
		return string(e.Code) + ": " + e.Message
	}
	return e.Op + ": " + e.Message
}

// Kind 返回该结果码对应的错误类别。
func (e *Error) Kind() errs.Kind { return e.Code.Kind() }

// AsError 把结果码与原因包装成带分类的错误。
func AsError(op string, code Code, message string) error {
	return errs.Wrap(code.Kind(), op, &Error{Code: code, Message: message, Op: op})
}
