// Package sysproxy 读写操作系统层面的代理设置。
//
// 本包只负责把「用户意图」变成系统设置，并在读取时如实反映系统当前值。
// 命令执行通过 Runner 注入，测试不会真的修改系统设置。
package sysproxy

import (
	"context"
	"fmt"
	"os/exec"
	"strconv"
	"strings"

	"github.com/myclash/myclash/internal/errs"
)

// Config 是要写入的系统代理设置。
type Config struct {
	// Host 是代理主机，通常为 127.0.0.1。
	Host string
	// Port 是代理端口。
	Port int
	// PACURL 非空时启用 PAC 自动配置模式并指向该地址（ST-30）。
	PACURL string
	// Bypass 是不走代理的地址列表。
	Bypass []string
}

// Status 是系统当前实际生效的代理设置。
type Status struct {
	// Enabled 表示系统是否启用了 HTTP 代理或 PAC 自动配置。
	Enabled bool
	// Host 是系统记录的代理主机。
	Host string
	// Port 是系统记录的代理端口。
	Port int
	// PACURL 是系统当前启用的 PAC 地址；非 PAC 模式时为空。
	PACURL string
	// Bypass 是系统的绕过列表。
	Bypass []string
}

// Runner 执行一条系统命令并返回它的标准输出。
//
// 生产实现是 ExecRunner，测试注入假实现以避免改动真实系统设置。
type Runner func(ctx context.Context, name string, args ...string) ([]byte, error)

// ExecRunner 用 os/exec 执行命令。
func ExecRunner(ctx context.Context, name string, args ...string) ([]byte, error) {
	// 命令名与参数由调用方（各平台实现）以常量给出，不拼接用户输入。
	out, err := exec.CommandContext(ctx, name, args...).CombinedOutput() //nolint:gosec // 见上
	if err != nil {
		return out, fmt.Errorf("%s: %w: %s", name, err, strings.TrimSpace(string(out)))
	}
	return out, nil
}

// Manager 读写当前平台的系统代理。
type Manager interface {
	// Enable 把系统代理指向 cfg。
	Enable(ctx context.Context, cfg Config) error
	// Disable 关闭系统代理。
	Disable(ctx context.Context) error
	// Current 读取系统当前设置。
	Current(ctx context.Context) (Status, error)
}

// Default 返回当前平台的实现。不支持的平台返回不支持错误的实现。
func Default() Manager { return platformManager(ExecRunner) }

// DefaultBypass 返回系统代理默认绕过列表的副本（本机与常见内网网段）。
func DefaultBypass() []string {
	return []string{
		"localhost", "127.*", "10.*",
		"172.16.*", "172.17.*", "172.18.*", "172.19.*",
		"172.20.*", "172.21.*", "172.22.*", "172.23.*",
		"172.24.*", "172.25.*", "172.26.*", "172.27.*",
		"172.28.*", "172.29.*", "172.30.*", "172.31.*",
		"192.168.*", "<local>",
	}
}

// portString 把端口转成命令行用的字符串。
func portString(port int) string { return strconv.Itoa(port) }

// privilegeFailed 判断命令失败是否由权限不足引起。
func privilegeFailed(out []byte) bool {
	s := strings.ToLower(string(out))
	for _, marker := range []string{
		"must be root", "not authorized", "requires admin", "requires administrator",
		"operation not permitted", "permission denied", "access is denied",
	} {
		if strings.Contains(s, marker) {
			return true
		}
	}
	return false
}

// wrapCommandError 把命令失败映射成带类别的错误。
func wrapCommandError(op string, out []byte, err error) error {
	if privilegeFailed(out) {
		return errs.Wrap(errs.KindNoPrivilege, op, err)
	}
	return errs.Wrap(errs.KindUnknown, op, err)
}
