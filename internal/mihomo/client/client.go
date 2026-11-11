// Package client 通过内核的 REST 接口读取与修改运行状态。
//
// 默认走 unix socket（Windows 为命名管道），不监听 TCP；测试可通过 NewHTTP
// 指向任意 HTTP 服务。
package client

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/myclash/myclash/internal/errs"
)

// 请求超时。
const (
	defaultTimeout = 5 * time.Second
	maxBodyBytes   = 8 << 20
)

// Proxy 是一个代理或策略组的运行状态。
type Proxy struct {
	// Type 是内核给出的类型名，如 Selector、URLTest、Direct。
	Type string `json:"type"`
	// Now 是策略组当前选中的节点名。
	Now string `json:"now"`
	// All 是策略组的全部成员名。
	All []string `json:"all"`
	// Alive 是节点最近一次健康检查是否可用。
	Alive bool `json:"alive"`
	// History 是最近的延迟记录，最后一条为最新。
	History []DelayHistory `json:"history"`
}

// DelayHistory 是一条延迟记录。
type DelayHistory struct {
	// Time 是记录时间，RFC 3339。
	Time string `json:"time"`
	// Delay 是延迟毫秒数；0 表示失败。
	Delay uint16 `json:"delay"`
}

// LastDelay 返回最近一次延迟；没有记录时为 0。
func (p Proxy) LastDelay() int {
	if len(p.History) == 0 {
		return 0
	}
	return int(p.History[len(p.History)-1].Delay)
}

// Client 是本机内核的 REST 客户端。
type Client struct {
	http   *http.Client
	base   string
	secret string
}

// NewUnix 返回经 unix socket 访问内核的客户端。
func NewUnix(socketPath, secret string) *Client {
	transport := &http.Transport{
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			var d net.Dialer
			return d.DialContext(ctx, "unix", socketPath)
		},
	}
	return &Client{
		http:   &http.Client{Transport: transport, Timeout: defaultTimeout},
		base:   "http://unix",
		secret: secret,
	}
}

// NewHTTP 返回指向 base 的客户端，供测试与 TCP 模式使用。
func NewHTTP(base, secret string) *Client {
	return &Client{
		http:   &http.Client{Timeout: defaultTimeout},
		base:   strings.TrimSuffix(base, "/"),
		secret: secret,
	}
}

// Proxies 返回全部代理与策略组，键为名称。
func (c *Client) Proxies(ctx context.Context) (map[string]Proxy, error) {
	var out struct {
		Proxies map[string]Proxy `json:"proxies"`
	}
	if err := c.do(ctx, http.MethodGet, "/proxies", nil, &out); err != nil {
		return nil, err
	}
	return out.Proxies, nil
}

// Select 在策略组 group 中选择节点 node。
func (c *Client) Select(ctx context.Context, group, node string) error {
	body := map[string]string{"name": node}
	return c.do(ctx, http.MethodPut, "/proxies/"+url.PathEscape(group), body, nil)
}

// SetMode 切换代理模式：rule、global 或 direct。
func (c *Client) SetMode(ctx context.Context, mode string) error {
	return c.do(ctx, http.MethodPatch, "/configs", map[string]string{"mode": mode}, nil)
}

// Delay 测试节点对 testURL 的延迟，返回毫秒数。
func (c *Client) Delay(ctx context.Context, name, testURL string, timeoutMS int) (int, error) {
	path := fmt.Sprintf("/proxies/%s/delay?url=%s&timeout=%d",
		url.PathEscape(name), url.QueryEscape(testURL), timeoutMS)

	var out struct {
		Delay int `json:"delay"`
	}
	if err := c.do(ctx, http.MethodGet, path, nil, &out); err != nil {
		return 0, err
	}
	return out.Delay, nil
}

// do 发起一次请求并解析 JSON 响应。
func (c *Client) do(ctx context.Context, method, path string, body any, out any) error {
	var reader io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return errs.Wrap(errs.KindUnknown, "编码请求", err)
		}
		reader = strings.NewReader(string(data))
	}

	req, err := http.NewRequestWithContext(ctx, method, c.base+path, reader)
	if err != nil {
		return errs.Wrap(errs.KindUnknown, "构造内核请求", err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if c.secret != "" {
		req.Header.Set("Authorization", "Bearer "+c.secret)
	}

	resp, err := c.http.Do(req)
	if err != nil {
		return errs.Wrap(errs.KindCoreNotReady, "访问内核", err)
	}
	defer func() { _ = resp.Body.Close() }()

	data, err := io.ReadAll(io.LimitReader(resp.Body, maxBodyBytes))
	if err != nil {
		return errs.Wrap(errs.KindCoreNotReady, "读取内核响应", err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return errs.Wrap(errs.KindCoreNotReady, "内核返回错误",
			fmt.Errorf("HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(data))))
	}
	if out == nil {
		return nil
	}
	if err := json.Unmarshal(data, out); err != nil {
		return errs.Wrap(errs.KindCoreNotReady, "解析内核响应", err)
	}
	return nil
}
