// Package profile 负责订阅内容的获取与校验。
//
// 网络、超时、认证与内容格式的失败都映射为 errs.Kind，界面据此给出可操作
// 的提示；本包不写磁盘，落盘由调用方经 config/store 完成。
package profile

import (
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"gopkg.in/yaml.v3"

	"github.com/myclash/myclash/internal/errs"
)

// 默认参数。
const (
	// DefaultTimeout 是单次拉取的上限。
	DefaultTimeout = 30 * time.Second
	// MaxBodyBytes 是配置正文的上限，防止异常响应占满内存。
	MaxBodyBytes = 8 << 20
	// DefaultUserAgent 是拉取订阅时使用的 UA。
	DefaultUserAgent = "MyClash/0.1.0 (clash-verge compatible)"
)

// Fetcher 拉取订阅正文。
type Fetcher struct {
	// Client 是 HTTP 客户端；为 nil 时使用带超时的默认客户端。
	Client *http.Client
	// UserAgent 覆盖默认 UA。
	UserAgent string
	// Timeout 覆盖默认超时。
	Timeout time.Duration
}

// New 返回使用默认参数的 Fetcher。
func New() *Fetcher { return &Fetcher{} }

// timeout 返回本次请求的超时。
func (f *Fetcher) timeout() time.Duration {
	if f.Timeout > 0 {
		return f.Timeout
	}
	return DefaultTimeout
}

// userAgent 返回本次请求使用的 UA。
func (f *Fetcher) userAgent() string {
	if f.UserAgent != "" {
		return f.UserAgent
	}
	return DefaultUserAgent
}

// checkStatus 把非 2xx 响应映射为错误。
func checkStatus(resp *http.Response) error {
	switch {
	case resp.StatusCode == http.StatusUnauthorized:
		return errs.Wrap(errs.KindNetwork, "拉取订阅",
			fmt.Errorf("订阅需要认证（HTTP %d）：地址可能缺少令牌或令牌已失效", resp.StatusCode))
	case resp.StatusCode == http.StatusForbidden:
		return errs.Wrap(errs.KindNetwork, "拉取订阅",
			fmt.Errorf("订阅被服务器拒绝（HTTP %d）：地址可能已过期、被限流，或需要与客户端一致的 User-Agent；稍后重试", resp.StatusCode))
	case resp.StatusCode == http.StatusNotFound:
		return errs.Wrap(errs.KindInvalidConfig, "拉取订阅",
			fmt.Errorf("订阅地址不存在（HTTP %d）", resp.StatusCode))
	case resp.StatusCode < 200 || resp.StatusCode >= 300:
		return errs.Wrap(errs.KindNetwork, "拉取订阅", fmt.Errorf("服务返回 HTTP %d", resp.StatusCode))
	}
	return nil
}

// Validate 检查正文是否有配置的样子：非空且为合法的 YAML 顶层映射。
func Validate(body []byte) error {
	trimmed := strings.TrimSpace(string(body))
	if trimmed == "" {
		return errs.Wrap(errs.KindInvalidConfig, "校验订阅内容", errors.New("内容为空"))
	}
	if !strings.Contains(trimmed, ":") {
		return errs.Wrap(errs.KindInvalidConfig, "校验订阅内容", errors.New("内容不是 YAML 配置"))
	}
	var top map[string]any
	if err := yaml.Unmarshal(body, &top); err != nil || len(top) == 0 {
		return errs.Wrap(errs.KindInvalidConfig, "校验订阅内容", errors.New("内容不是有效的 YAML 配置"))
	}
	return nil
}

// validateURL 只接受 http/https 且带主机名。
func validateURL(raw string) error {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return errs.Wrap(errs.KindInvalidConfig, "解析订阅地址", err)
	}
	switch u.Scheme {
	case "http", "https":
	default:
		return errs.Wrap(errs.KindInvalidConfig, "解析订阅地址", fmt.Errorf("不支持的协议 %q", u.Scheme))
	}
	if u.Host == "" {
		return errs.Wrap(errs.KindInvalidConfig, "解析订阅地址", errors.New("缺少主机名"))
	}
	return nil
}
