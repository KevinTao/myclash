// Package profile 负责订阅内容的获取与校验。
//
// 网络、超时、认证与内容格式的失败都映射为 errs.Kind，界面据此给出可操作
// 的提示；本包不写磁盘，落盘由调用方经 config/store 完成。
package profile

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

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

// client 返回注入的客户端，未注入时按超时新建一个。
func (f *Fetcher) client() *http.Client {
	if f.Client != nil {
		return f.Client
	}
	return &http.Client{Timeout: f.timeout()}
}

// timeout 返回本次请求的超时。
func (f *Fetcher) timeout() time.Duration {
	if f.Timeout > 0 {
		return f.Timeout
	}
	return DefaultTimeout
}

// Fetch 拉取 rawURL 的正文并做基本校验。
//
// 返回的错误可能是 errs.KindInvalidConfig（地址或内容不合法）、
// errs.KindTimeout（超时）或 errs.KindNetwork（其余网络与状态码问题）。
func (f *Fetcher) Fetch(ctx context.Context, rawURL string) ([]byte, error) {
	if err := validateURL(rawURL); err != nil {
		return nil, err
	}

	ctx, cancel := context.WithTimeout(ctx, f.timeout())
	defer cancel()

	resp, err := f.do(ctx, rawURL)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()

	if err := checkStatus(resp); err != nil {
		return nil, err
	}
	return readBody(resp)
}

// do 发起请求并把传输层错误归类。
func (f *Fetcher) do(ctx context.Context, rawURL string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, errs.Wrap(errs.KindInvalidConfig, "构造订阅请求", err)
	}
	req.Header.Set("User-Agent", f.userAgent())
	req.Header.Set("Accept", "text/yaml, application/yaml, text/plain, */*")

	resp, err := f.client().Do(req)
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) {
			return nil, errs.Wrap(errs.KindTimeout, "拉取订阅", err)
		}
		return nil, errs.Wrap(errs.KindNetwork, "拉取订阅", err)
	}
	return resp, nil
}

// checkStatus 把非 2xx 响应映射为错误。
func checkStatus(resp *http.Response) error {
	switch {
	case resp.StatusCode == http.StatusUnauthorized, resp.StatusCode == http.StatusForbidden:
		return errs.Wrap(errs.KindNetwork, "拉取订阅",
			fmt.Errorf("订阅需要认证（HTTP %d）", resp.StatusCode))
	case resp.StatusCode == http.StatusNotFound:
		return errs.Wrap(errs.KindInvalidConfig, "拉取订阅",
			fmt.Errorf("订阅地址不存在（HTTP %d）", resp.StatusCode))
	case resp.StatusCode < 200 || resp.StatusCode >= 300:
		return errs.Wrap(errs.KindNetwork, "拉取订阅", fmt.Errorf("服务返回 HTTP %d", resp.StatusCode))
	}
	return nil
}

// readBody 读取正文，限制大小并做基本校验。
func readBody(resp *http.Response) ([]byte, error) {
	body, err := io.ReadAll(io.LimitReader(resp.Body, MaxBodyBytes+1))
	if err != nil {
		return nil, errs.Wrap(errs.KindNetwork, "读取订阅内容", err)
	}
	if len(body) > MaxBodyBytes {
		return nil, errs.Wrap(errs.KindInvalidConfig, "读取订阅内容",
			fmt.Errorf("内容超过 %d MiB 上限", MaxBodyBytes>>20))
	}
	if err := Validate(body); err != nil {
		return nil, err
	}
	return body, nil
}

// userAgent 返回本次请求使用的 UA。
func (f *Fetcher) userAgent() string {
	if f.UserAgent != "" {
		return f.UserAgent
	}
	return DefaultUserAgent
}

// Validate 检查正文是否有配置的样子：非空且含顶层映射。
func Validate(body []byte) error {
	trimmed := strings.TrimSpace(string(body))
	if trimmed == "" {
		return errs.Wrap(errs.KindInvalidConfig, "校验订阅内容", errors.New("内容为空"))
	}
	if !strings.Contains(trimmed, ":") {
		return errs.Wrap(errs.KindInvalidConfig, "校验订阅内容", errors.New("内容不是 YAML 配置"))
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
