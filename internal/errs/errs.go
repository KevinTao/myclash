// Package errs 定义全项目统一的错误分类。
//
// 预期内的失败都带一个 Kind，界面在唯一的出口把它翻译成用户能据此行动的
// 文案；调用方用 KindOf 判断类别，而不是比较错误字符串。
package errs

import "errors"

// Kind 是失败的类别，界面据此选择文案与建议动作。
type Kind string

// 错误类别。新增类别时同步更新 internal/ui 的文案映射与译文目录。
const (
	KindUnknown       Kind = "unknown"
	KindNoPrivilege   Kind = "noPrivilege"
	KindPortInUse     Kind = "portInUse"
	KindCoreNotReady  Kind = "coreNotReady"
	KindServiceAbsent Kind = "serviceAbsent"
	KindInvalidConfig Kind = "invalidConfig"
	KindNetwork       Kind = "network"
	KindTimeout       Kind = "timeout"
	KindUnsupported   Kind = "unsupported"
	KindScript        Kind = "script"
	KindConflict      Kind = "conflict"
)

// Error 是带类别的错误。Op 是被中断的动作，供日志与展示使用。
type Error struct {
	// Kind 是失败类别，界面据此选择文案。
	Kind Kind
	// Op 是被中断的动作，如「启用系统代理」。
	Op string
	// Err 是底层原因，供 errors.Is/As 与日志使用。
	Err error
}

// Error 实现 error 接口。
func (e *Error) Error() string {
	if e.Op == "" {
		return e.Err.Error()
	}
	return e.Op + ": " + e.Err.Error()
}

// Unwrap 让 errors.Is/As 能穿透到原因。
func (e *Error) Unwrap() error { return e.Err }

// Wrap 用 kind 与 op 包裹 err。err 为 nil 时返回 nil，便于直接 return。
func Wrap(kind Kind, op string, err error) error {
	if err == nil {
		return nil
	}
	return &Error{Kind: kind, Op: op, Err: err}
}

// KindOf 返回 err 的最外层类别；未分类的错误为 KindUnknown。
func KindOf(err error) Kind {
	var e *Error
	if errors.As(err, &e) {
		return e.Kind
	}
	return KindUnknown
}
