package profile

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/myclash/myclash/internal/errs"
)

// Options 是一次订阅拉取的参数。
type Options struct {
	// URL 是订阅地址，必须是 http(s)。
	URL string
	// UserAgent 覆盖默认 UA；空表示使用默认值。
	UserAgent string
	// Timeout 是单次请求超时；0 表示默认 30 秒。
	Timeout time.Duration
	// Proxy 是更新请求使用的代理；nil 表示直连。
	Proxy *url.URL
	// IgnoreCert 为 true 时跳过证书校验。
	IgnoreCert bool
	// ETag 是上次响应的 ETag，用于条件请求。
	ETag string
	// LastModified 是上次响应的 Last-Modified，用于条件请求。
	LastModified string
}

// Result 是一次拉取的结果。
type Result struct {
	// Body 是配置正文；NotModified 时为空。
	Body []byte
	// NotModified 表示服务端返回 304。
	NotModified bool
	// ETag 是响应头，供下次条件请求。
	ETag string
	// LastModified 是响应头，供下次条件请求。
	LastModified string
	// Meta 是 subscription-userinfo 等解析结果。
	Meta map[string]string
}

// FetchWith 按 opt 拉取订阅，支持 UA、超时、代理、证书与条件请求。
func (f *Fetcher) FetchWith(ctx context.Context, opt Options) (Result, error) {
	if err := validateURL(opt.URL); err != nil {
		return Result{}, err
	}
	timeout := opt.Timeout
	if timeout <= 0 {
		timeout = f.timeout()
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	req, err := f.buildRequest(ctx, opt)
	if err != nil {
		return Result{}, err
	}
	resp, err := f.httpClient(opt, timeout).Do(req)
	if err != nil {
		safeErr := redactURLError(err)
		if errors.Is(err, context.DeadlineExceeded) {
			return Result{}, errs.Wrap(errs.KindTimeout, "拉取订阅", safeErr)
		}
		return Result{}, errs.Wrap(errs.KindNetwork, "拉取订阅", safeErr)
	}
	defer func() { _ = resp.Body.Close() }()
	return parseFetchResponse(resp)
}

// redactURLError 去除 *url.Error 中可能含 token 的查询参数、片段与用户信息，防止泄露订阅凭证。
func redactURLError(err error) error {
	var ue *url.Error
	if !errors.As(err, &ue) || ue.URL == "" {
		return err
	}
	u, parseErr := url.Parse(ue.URL)
	if parseErr != nil {
		return &url.Error{Op: ue.Op, URL: "<redacted>", Err: ue.Err}
	}
	u.User = nil
	u.RawQuery = ""
	u.Fragment = ""
	return &url.Error{Op: ue.Op, URL: u.String(), Err: ue.Err}
}

// buildRequest 构造带 UA 与条件请求头的 GET 请求。
func (f *Fetcher) buildRequest(ctx context.Context, opt Options) (*http.Request, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, opt.URL, nil)
	if err != nil {
		return nil, errs.Wrap(errs.KindInvalidConfig, "构造订阅请求", err)
	}
	ua := opt.UserAgent
	if ua == "" {
		ua = f.userAgent()
	}
	req.Header.Set("User-Agent", ua)
	req.Header.Set("Accept", "text/yaml, application/yaml, text/plain, */*")
	if opt.ETag != "" {
		req.Header.Set("If-None-Match", opt.ETag)
	}
	if opt.LastModified != "" {
		req.Header.Set("If-Modified-Since", opt.LastModified)
	}
	return req, nil
}

// httpClient 按代理与证书选项构造客户端。
func (f *Fetcher) httpClient(opt Options, timeout time.Duration) *http.Client {
	client := &http.Client{Timeout: timeout}
	if opt.Proxy != nil {
		client.Transport = &http.Transport{Proxy: http.ProxyURL(opt.Proxy)}
	}
	if !opt.IgnoreCert {
		return client
	}
	transport, _ := client.Transport.(*http.Transport)
	if transport == nil {
		transport = &http.Transport{}
	}
	transport.TLSClientConfig = &tls.Config{InsecureSkipVerify: true} //nolint:gosec // 用户显式开启
	client.Transport = transport
	return client
}

// parseFetchResponse 把响应转换为 Result，并处理 304 与错误状态码。
func parseFetchResponse(resp *http.Response) (Result, error) {
	out := Result{
		ETag:         resp.Header.Get("ETag"),
		LastModified: resp.Header.Get("Last-Modified"),
		Meta:         ParseMeta(resp.Header),
	}
	if resp.StatusCode == http.StatusNotModified {
		out.NotModified = true
		return out, nil
	}
	if err := checkStatus(resp); err != nil {
		return Result{}, err
	}
	body, err := readBody(resp)
	if err != nil {
		return Result{}, err
	}
	out.Body = body
	return out, nil
}

// ParseMeta 从响应头解析订阅元数据；缺失或非法值直接忽略。
func ParseMeta(h http.Header) map[string]string {
	out := map[string]string{}
	if raw := strings.TrimSpace(h.Get("subscription-userinfo")); raw != "" {
		for _, part := range strings.Split(raw, ";") {
			key, val, ok := strings.Cut(part, "=")
			if !ok {
				continue
			}
			key, val = strings.TrimSpace(key), strings.TrimSpace(val)
			switch key {
			case "upload", "download", "total", "expire":
				if isNumber(val) {
					out[key] = val
				}
			}
		}
	}
	if home := strings.TrimSpace(h.Get("profile-web-page-url")); home != "" {
		out["home"] = home
	}
	if interval := strings.TrimSpace(h.Get("profile-update-interval")); isNumber(interval) {
		out["update_interval"] = interval
	}
	return out
}

// isNumber 判断字符串是否全为数字（允许空值的字段不写入）。
func isNumber(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

// Fetch 保留 001 的调用方式：默认 UA、默认超时、直连。
func (f *Fetcher) Fetch(ctx context.Context, rawURL string) ([]byte, error) {
	res, err := f.FetchWith(ctx, Options{URL: rawURL})
	if err != nil {
		return nil, err
	}
	if res.NotModified {
		return nil, errs.Wrap(errs.KindInvalidConfig, "拉取订阅", fmt.Errorf("服务端返回 304 但没有缓存"))
	}
	return res.Body, nil
}

// readBody 读取正文并限制大小。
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
