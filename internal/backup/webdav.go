package backup

import (
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"strconv"
	"strings"
	"time"

	"github.com/myclash/myclash/internal/config/store"
)

const webdavDefaultTimeout = 30 * time.Second

// WebDAVConfig 描述 WebDAV 服务器连接与 Basic Auth 认证信息（ST-33）。
type WebDAVConfig struct {
	// URL 是远端备份目录地址（仅允许 http/https）。
	URL string
	// Username 是 Basic Auth 用户名。
	Username string
	// Password 是解密后的明文密码（仅驻留内存，绝不落盘或写日志）。
	Password string
}

// WebDAVClient 是基于标准库 net/http 的轻量级 WebDAV 客户端。
type WebDAVClient struct {
	baseURL string
	user    string
	pass    string
	http    *http.Client
}

// NewWebDAVClient 校验地址并创建 WebDAV 客户端；httpClient 为 nil 时使用默认超时客户端。
func NewWebDAVClient(cfg WebDAVConfig, httpClient *http.Client) (*WebDAVClient, error) {
	raw := strings.TrimSpace(cfg.URL)
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, errors.New("WebDAV 地址必须为合法的 http/https URL")
	}
	base := strings.TrimRight(u.String(), "/")
	if httpClient == nil {
		httpClient = &http.Client{Timeout: webdavDefaultTimeout}
	}
	return &WebDAVClient{
		baseURL: base,
		user:    strings.TrimSpace(cfg.Username),
		pass:    cfg.Password,
		http:    httpClient,
	}, nil
}

// Test 测试 WebDAV 目录连通性与认证凭据；404 时尝试自动创建目录。
func (c *WebDAVClient) Test(ctx context.Context) error {
	status, _, err := c.do(ctx, "PROPFIND", c.baseURL+"/", nil, map[string]string{"Depth": "0"})
	if err != nil {
		return err
	}
	if status == http.StatusNotFound {
		return c.EnsureDir(ctx)
	}
	if status >= 200 && status < 300 {
		return nil
	}
	return webdavStatusError("连接测试", status)
}

// EnsureDir 确保远端备份目录存在（MKCOL 返回 201/200/405 均视为就绪）。
func (c *WebDAVClient) EnsureDir(ctx context.Context) error {
	status, _, err := c.do(ctx, "MKCOL", c.baseURL+"/", nil, nil)
	if err != nil {
		return err
	}
	if status == http.StatusCreated || status == http.StatusOK ||
		status == http.StatusMethodNotAllowed || status == http.StatusMovedPermanently {
		return nil
	}
	return webdavStatusError("创建远端目录", status)
}

// List 通过 PROPFIND Depth=1 列出远端目录中的所有 .zip 备份并按时间倒序排列。
func (c *WebDAVClient) List(ctx context.Context) ([]Entry, error) {
	status, body, err := c.do(ctx, "PROPFIND", c.baseURL+"/", nil, map[string]string{"Depth": "1"})
	if err != nil {
		return nil, err
	}
	if status == http.StatusNotFound {
		return nil, nil
	}
	if status < 200 || status >= 300 {
		return nil, webdavStatusError("拉取远端列表", status)
	}
	entries, err := parsePropfindXML(body)
	if err != nil {
		return nil, fmt.Errorf("解析 WebDAV 响应: %w", err)
	}
	sortEntriesDesc(entries)
	return entries, nil
}

// Upload 将本地备份 ZIP 文件上传至远端 WebDAV 目录。
func (c *WebDAVClient) Upload(ctx context.Context, name, localPath string) error {
	clean, err := safeBackupFileName(name)
	if err != nil {
		return err
	}
	// #nosec G304 -- localPath 来自应用本地备份目录。
	data, err := os.ReadFile(localPath)
	if err != nil {
		return fmt.Errorf("读取待上传备份: %w", err)
	}
	if err := c.EnsureDir(ctx); err != nil {
		return err
	}
	target := c.baseURL + "/" + url.PathEscape(clean)
	status, _, err := c.do(ctx, http.MethodPut, target, bytes.NewReader(data), map[string]string{
		"Content-Type": "application/zip",
	})
	if err != nil {
		return err
	}
	if status < 200 || status >= 300 {
		return webdavStatusError("上传备份", status)
	}
	return nil
}

// Download 从远端下载指定备份文件并原子写入 destPath。
func (c *WebDAVClient) Download(ctx context.Context, name, destPath string) error {
	clean, err := safeBackupFileName(name)
	if err != nil {
		return err
	}
	target := c.baseURL + "/" + url.PathEscape(clean)
	status, body, err := c.do(ctx, http.MethodGet, target, nil, nil)
	if err != nil {
		return err
	}
	if status < 200 || status >= 300 {
		return webdavStatusError("下载备份", status)
	}
	return store.WriteFileAtomic(destPath, body, 0o600)
}

// Delete 删除远端指定备份文件。
func (c *WebDAVClient) Delete(ctx context.Context, name string) error {
	clean, err := safeBackupFileName(name)
	if err != nil {
		return err
	}
	target := c.baseURL + "/" + url.PathEscape(clean)
	status, _, err := c.do(ctx, http.MethodDelete, target, nil, nil)
	if err != nil {
		return err
	}
	if status == http.StatusNotFound || (status >= 200 && status < 300) {
		return nil
	}
	return webdavStatusError("删除远端备份", status)
}

// do 构造并发送单次带 Basic Auth 的 WebDAV HTTP 请求。
func (c *WebDAVClient) do(
	ctx context.Context, method, target string, body io.Reader, headers map[string]string,
) (int, []byte, error) {
	req, err := http.NewRequestWithContext(ctx, method, target, body)
	if err != nil {
		return 0, nil, fmt.Errorf("构造 WebDAV 请求: %w", err)
	}
	if c.user != "" || c.pass != "" {
		req.SetBasicAuth(c.user, c.pass)
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return 0, nil, fmt.Errorf("请求 WebDAV 失败: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxZipFileBytes))
	if err != nil {
		return resp.StatusCode, nil, fmt.Errorf("读取 WebDAV 响应: %w", err)
	}
	return resp.StatusCode, data, nil
}

// propfindParser 跟踪流式解析 WebDAV multistatus XML 的当前状态。
type propfindParser struct {
	out    []Entry
	inResp bool
	curTag string
	href   string
	length string
	mod    string
}

// parsePropfindXML 按本地标签名解析多命名空间 WebDAV multistatus 响应，只保留 .zip 文件。
func parsePropfindXML(raw []byte) ([]Entry, error) {
	dec := xml.NewDecoder(bytes.NewReader(raw))
	var p propfindParser
	for {
		tok, err := dec.Token()
		if errors.Is(err, io.EOF) {
			return p.out, nil
		}
		if err != nil {
			return nil, err
		}
		p.feed(tok)
	}
}

// feed 处理单个 XML token 并更新解析器状态。
func (p *propfindParser) feed(tok xml.Token) {
	switch t := tok.(type) {
	case xml.StartElement:
		name := strings.ToLower(t.Name.Local)
		if name == "response" {
			p.inResp, p.href, p.length, p.mod = true, "", "", ""
		} else if p.inResp {
			p.curTag = name
		}
	case xml.CharData:
		p.appendText(strings.TrimSpace(string(t)))
	case xml.EndElement:
		p.finishTag(strings.ToLower(t.Name.Local))
	}
}

// appendText 将字符数据追加到当前正在读取的字段。
func (p *propfindParser) appendText(val string) {
	if !p.inResp || val == "" {
		return
	}
	switch p.curTag {
	case "href":
		p.href += val
	case "getcontentlength":
		p.length += val
	case "getlastmodified":
		p.mod += val
	}
}

// finishTag 结束当前标签，遇到 response 闭合时产出一条 Entry。
func (p *propfindParser) finishTag(name string) {
	if name == p.curTag {
		p.curTag = ""
	}
	if name == "response" && p.inResp {
		p.inResp = false
		if e, ok := buildWebDAVEntry(p.href, p.length, p.mod); ok {
			p.out = append(p.out, e)
		}
	}
}

// buildWebDAVEntry 从单条 WebDAV response 属性构造 Entry；非 .zip 条目返回 false。
func buildWebDAVEntry(href, lengthStr, modStr string) (Entry, bool) {
	decoded, err := url.PathUnescape(strings.TrimSpace(href))
	if err != nil {
		decoded = strings.TrimSpace(href)
	}
	base := path.Base(strings.TrimRight(decoded, "/"))
	if !strings.HasSuffix(strings.ToLower(base), ".zip") {
		return Entry{}, false
	}
	size, _ := strconv.ParseInt(strings.TrimSpace(lengthStr), 10, 64)
	mod := parseHTTPTime(strings.TrimSpace(modStr))
	return entryFromMeta(base, SourceWebDAV, size, mod), true
}

// parseHTTPTime 兼容 RFC1123、RFC1123Z 与 RFC3339 时间格式。
func parseHTTPTime(s string) time.Time {
	for _, layout := range []string{time.RFC1123, time.RFC1123Z, time.RFC3339} {
		if t, err := time.Parse(layout, s); err == nil {
			return t.UTC()
		}
	}
	return time.Time{}
}

// webdavStatusError 把常见 HTTP 状态码映射为清晰可读的中文错误提示。
func webdavStatusError(op string, status int) error {
	switch status {
	case http.StatusUnauthorized:
		return fmt.Errorf("%s失败：用户名或密码错误 (HTTP 401)", op)
	case http.StatusForbidden:
		return fmt.Errorf("%s失败：服务器拒绝访问 (HTTP 403)", op)
	case http.StatusNotFound:
		return fmt.Errorf("%s失败：远端路径不存在 (HTTP 404)", op)
	default:
		return fmt.Errorf("%s失败：服务器返回 HTTP %d", op, status)
	}
}
