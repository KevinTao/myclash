//go:build !darwin && !linux && !windows

package sysproxy

import (
	"context"

	"github.com/myclash/myclash/internal/errs"
)

// platformManager 在不受支持的平台上返回总是报错的实现。
func platformManager(Runner) Manager { return unsupportedManager{} }

// unsupportedManager 在不受支持的平台上报告不支持。
type unsupportedManager struct{}

// Enable 实现 Manager。
func (unsupportedManager) Enable(context.Context, Config) error {
	return errs.Wrap(errs.KindUnsupported, "设置系统代理", errUnsupported)
}

// Disable 实现 Manager。
func (unsupportedManager) Disable(context.Context) error {
	return errs.Wrap(errs.KindUnsupported, "关闭系统代理", errUnsupported)
}

// Current 实现 Manager。
func (unsupportedManager) Current(context.Context) (Status, error) {
	return Status{}, errs.Wrap(errs.KindUnsupported, "读取系统代理", errUnsupported)
}

// errUnsupported 表示当前平台不属于支持范围。
var errUnsupported = errStr("当前平台不支持自动设置系统代理")
