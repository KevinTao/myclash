package profile

import (
	"bytes"
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"image"
	_ "image/jpeg" // 注册 JPEG 解码器
	_ "image/png"  // 注册 PNG 解码器
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	_ "golang.org/x/image/webp" // 注册 WebP 解码器

	"github.com/myclash/myclash/internal/config/profiles"
	"github.com/myclash/myclash/internal/config/store"
	"github.com/myclash/myclash/internal/errs"
)

// 图标缓存参数。
const (
	// MaxIconBytes 是单个图标的上限，防止异常响应占满内存。
	MaxIconBytes = 1 << 20
	// DefaultIconTimeout 是下载远程图标的上限。
	DefaultIconTimeout = 10 * time.Second
)

// 图标缓存允许的扩展名，顺序即读取优先级。
var iconExtensions = []string{".png", ".jpg", ".jpeg", ".webp"}

// IconOptions 是一次图标缓存的参数。
type IconOptions struct {
	// Dir 是应用数据目录。
	Dir string
	// UID 是配置标识，决定缓存文件名，必须是不含路径的名字。
	UID string
	// Source 是 http(s) URL 或本地图片路径。
	Source string
	// Timeout 覆盖默认的 10 秒下载超时。
	Timeout time.Duration
	// Proxy 是下载使用的代理；nil 表示直连。
	Proxy *url.URL
	// IgnoreCert 为 true 时跳过证书校验。
	IgnoreCert bool
}

// IconResult 是一次图标缓存的结果。
type IconResult struct {
	// Name 是缓存文件名，如 u1.png。
	Name string
	// Ext 是带前导点的扩展名。
	Ext string
	// Path 是缓存文件的绝对路径。
	Path string
	// Remote 表示图标来自远程 URL。
	Remote bool
}

// CacheIcon 把本地或远程图片复制到 icons/<uid>.<ext>。
//
// 只接受 png/jpeg/webp 且不超过 1 MiB；写入成功后删除同一 uid 的旧扩展名
// 文件，失败时保留旧图标。
func CacheIcon(ctx context.Context, opt IconOptions) (IconResult, error) {
	if strings.TrimSpace(opt.Dir) == "" {
		return IconResult{}, errs.Wrap(errs.KindUnknown, "缓存图标",
			errors.New("数据目录未初始化"))
	}
	if err := validateIconUID(opt.UID); err != nil {
		return IconResult{}, errs.Wrap(errs.KindInvalidConfig, "缓存图标", err)
	}
	source := strings.TrimSpace(opt.Source)
	if source == "" {
		return IconResult{}, errs.Wrap(errs.KindInvalidConfig, "缓存图标",
			errors.New("图标地址不能为空"))
	}

	data, remote, err := readIconSource(ctx, opt, source)
	if err != nil {
		return IconResult{}, err
	}
	ext, err := iconExtension(data)
	if err != nil {
		return IconResult{}, err
	}

	path := profiles.IconPath(opt.Dir, opt.UID, ext)
	if err := store.WriteFileAtomic(path, data, 0o600); err != nil {
		return IconResult{}, errs.Wrap(errs.KindUnknown, "写入图标缓存", err)
	}
	if err := removeOtherIcons(opt.Dir, opt.UID, filepath.Base(path)); err != nil {
		return IconResult{}, errs.Wrap(errs.KindUnknown, "清理旧图标", err)
	}
	return IconResult{
		Name: filepath.Base(path), Ext: ext, Path: path, Remote: remote,
	}, nil
}

// LoadIcon 读取某 uid 的缓存图标；没有缓存时返回 fs.ErrNotExist。
func LoadIcon(dir, uid string) ([]byte, string, error) {
	if err := validateIconUID(uid); err != nil {
		return nil, "", errs.Wrap(errs.KindInvalidConfig, "读取图标", err)
	}
	for _, ext := range iconExtensions {
		path := profiles.IconPath(dir, uid, ext)
		data, err := os.ReadFile(path) //nolint:gosec // 路径由数据目录与校验过的 uid 拼出
		if err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				continue
			}
			return nil, "", err
		}
		return data, filepath.Base(path), nil
	}
	return nil, "", fs.ErrNotExist
}

// RemoveIcon 删除某 uid 的全部图标缓存；没有缓存时视为成功。
func RemoveIcon(dir, uid string) error {
	if err := validateIconUID(uid); err != nil {
		return errs.Wrap(errs.KindInvalidConfig, "删除图标", err)
	}
	return removeOtherIcons(dir, uid, "")
}

// validateIconUID 保证 uid 只能是一个普通文件名，不能借路径分隔符逃出
// icons/。
func validateIconUID(uid string) error {
	switch {
	case strings.TrimSpace(uid) == "":
		return errors.New("图标缺少配置标识")
	case uid == "." || uid == "..":
		return errors.New("图标文件名不能是点目录")
	case filepath.IsAbs(uid):
		return fmt.Errorf("图标文件名不能是绝对路径 %q", uid)
	case strings.ContainsAny(uid, `/\`):
		return fmt.Errorf("图标文件名不能包含路径分隔符 %q", uid)
	case strings.ContainsRune(uid, 0):
		return errors.New("图标文件名包含非法字符")
	}
	return nil
}

// readIconSource 读取远程或本地图标内容，并执行 1 MiB 上限。
func readIconSource(ctx context.Context, opt IconOptions, source string) ([]byte, bool, error) {
	if strings.Contains(source, "://") {
		if err := validateURL(source); err != nil {
			return nil, true, err
		}
		data, err := downloadIcon(ctx, opt, source)
		return data, true, err
	}
	if err := validateLocalIconPath(source); err != nil {
		return nil, false, errs.Wrap(errs.KindInvalidConfig, "读取图标", err)
	}
	data, err := readLocalIcon(source)
	return data, false, err
}

// validateLocalIconPath 拒绝空路径与包含 .. 的相对路径，避免路径穿越。
func validateLocalIconPath(path string) error {
	if strings.TrimSpace(path) == "" {
		return errors.New("图标路径不能为空")
	}
	for _, part := range strings.FieldsFunc(path, func(r rune) bool {
		return r == '/' || r == '\\'
	}) {
		if part == ".." {
			return errors.New("图标路径不能包含上一级目录")
		}
	}
	return nil
}

// readLocalIcon 读取本地图片并检查大小与类型。
func readLocalIcon(path string) ([]byte, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, errs.Wrap(errs.KindInvalidConfig, "读取图标", err)
	}
	if !info.Mode().IsRegular() {
		return nil, errs.Wrap(errs.KindInvalidConfig, "读取图标",
			fmt.Errorf("%q 不是普通文件", filepath.Base(path)))
	}
	if info.Size() > MaxIconBytes {
		return nil, errs.Wrap(errs.KindInvalidConfig, "读取图标",
			fmt.Errorf("图标超过 %d KiB 上限", MaxIconBytes>>10))
	}
	data, err := os.ReadFile(path) //nolint:gosec // 用户显式指定的本地图片
	if err != nil {
		return nil, errs.Wrap(errs.KindInvalidConfig, "读取图标", err)
	}
	if len(data) > MaxIconBytes {
		return nil, errs.Wrap(errs.KindInvalidConfig, "读取图标",
			fmt.Errorf("图标超过 %d KiB 上限", MaxIconBytes>>10))
	}
	return data, nil
}

// downloadIcon 下载远程图标，限制超时与响应大小。
func downloadIcon(ctx context.Context, opt IconOptions, raw string) ([]byte, error) {
	timeout := opt.Timeout
	if timeout <= 0 {
		timeout = DefaultIconTimeout
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	req, err := newIconRequest(ctx, raw)
	if err != nil {
		return nil, err
	}
	client := iconClient(opt, timeout)
	resp, err := client.Do(req)
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) {
			return nil, errs.Wrap(errs.KindTimeout, "下载图标", err)
		}
		return nil, errs.Wrap(errs.KindNetwork, "下载图标", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.ContentLength > MaxIconBytes {
		return nil, errs.Wrap(errs.KindInvalidConfig, "下载图标",
			fmt.Errorf("图标超过 %d KiB 上限", MaxIconBytes>>10))
	}
	if err := checkIconStatus(resp); err != nil {
		return nil, err
	}
	return readIconBody(resp)
}

// newIconRequest 构造图标下载请求。
func newIconRequest(ctx context.Context, raw string) (*http.Request, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, raw, nil)
	if err != nil {
		return nil, errs.Wrap(errs.KindInvalidConfig, "下载图标", err)
	}
	req.Header.Set("User-Agent", DefaultUserAgent)
	req.Header.Set("Accept", "image/png, image/jpeg, image/webp, image/*")
	return req, nil
}

// iconClient 返回带代理与证书选项的 HTTP 客户端。
func iconClient(opt IconOptions, timeout time.Duration) *http.Client {
	client := &http.Client{Timeout: timeout}
	if opt.Proxy == nil && !opt.IgnoreCert {
		return client
	}
	transport := http.DefaultTransport.(*http.Transport).Clone()
	if opt.Proxy != nil {
		transport.Proxy = http.ProxyURL(opt.Proxy)
	}
	if opt.IgnoreCert {
		//nolint:gosec // 用户显式开启忽略证书
		transport.TLSClientConfig = &tls.Config{InsecureSkipVerify: true}
	}
	client.Transport = transport
	return client
}

// readIconBody 读取响应正文并执行 1 MiB 上限。
func readIconBody(resp *http.Response) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(resp.Body, MaxIconBytes+1))
	if err != nil {
		return nil, errs.Wrap(errs.KindNetwork, "读取图标", err)
	}
	if len(data) > MaxIconBytes {
		return nil, errs.Wrap(errs.KindInvalidConfig, "读取图标",
			fmt.Errorf("图标超过 %d KiB 上限", MaxIconBytes>>10))
	}
	if len(data) == 0 {
		return nil, errs.Wrap(errs.KindInvalidConfig, "读取图标", errors.New("图标内容为空"))
	}
	return data, nil
}

// checkIconStatus 把非 2xx 响应映射为错误。
func checkIconStatus(resp *http.Response) error {
	switch {
	case resp.StatusCode == http.StatusNotFound:
		return errs.Wrap(errs.KindInvalidConfig, "下载图标",
			fmt.Errorf("图标地址不存在（HTTP %d）", resp.StatusCode))
	case resp.StatusCode < 200 || resp.StatusCode >= 300:
		return errs.Wrap(errs.KindNetwork, "下载图标",
			fmt.Errorf("服务返回 HTTP %d", resp.StatusCode))
	}
	return nil
}

// iconExtension 通过图片头判断格式，只接受 png/jpeg/webp。
func iconExtension(data []byte) (string, error) {
	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return "", errs.Wrap(errs.KindInvalidConfig, "解析图标",
			fmt.Errorf("不是支持的图片格式（仅 png/jpeg/webp）: %w", err))
	}
	if cfg.Width <= 0 || cfg.Height <= 0 {
		return "", errs.Wrap(errs.KindInvalidConfig, "解析图标", errors.New("图片尺寸无效"))
	}
	switch format {
	case "png":
		return ".png", nil
	case "jpeg":
		return ".jpg", nil
	case "webp":
		return ".webp", nil
	default:
		return "", errs.Wrap(errs.KindInvalidConfig, "解析图标",
			fmt.Errorf("不支持的图片格式 %q（仅 png/jpeg/webp）", format))
	}
}

// removeOtherIcons 删除同一 uid 的缓存文件，keep 为空表示全部删除。
//
// 用目录项前缀匹配而不是 glob，避免 uid 中的通配符误删其他配置。
func removeOtherIcons(dir, uid, keep string) error {
	iconsDir := profiles.IconsDir(dir)
	entries, err := os.ReadDir(iconsDir)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		return err
	}
	prefix := uid + "."
	for _, entry := range entries {
		name := entry.Name()
		if name == keep || !strings.HasPrefix(name, prefix) {
			continue
		}
		if entry.IsDir() {
			continue
		}
		if err := os.Remove(filepath.Join(iconsDir, name)); err != nil &&
			!errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	return nil
}
