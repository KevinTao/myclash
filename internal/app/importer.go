package app

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"log/slog"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/myclash/myclash/internal/config/profiles"
	"github.com/myclash/myclash/internal/core/logger"
	"github.com/myclash/myclash/internal/errs"
	"github.com/myclash/myclash/internal/profile"
)

// Importer 把订阅导入为本应用管理的配置。
//
// 顺序固定：先取回并校验正文，再写正文，最后更新索引；任一步失败都不改动
// 当前的生效项（需求 FR-010）。
type Importer struct {
	dir     string
	fetcher *profile.Fetcher
	now     func() time.Time
	writeMu *sync.Mutex
}

// NewImporter 创建导入器，dir 是应用数据目录。
func NewImporter(dir string) *Importer {
	return &Importer{dir: dir, fetcher: profile.New(), now: time.Now}
}

// indexFile 返回索引文件的路径。
func (im *Importer) indexFile() string { return filepath.Join(im.dir, "profiles.yaml") }

// ImportURL 从订阅地址导入并使其生效，返回新项。
func (im *Importer) ImportURL(ctx context.Context, rawURL string) (profiles.Item, error) {
	return im.ImportURLWith(ctx, rawURL, false)
}

// ImportURLWith 导入订阅；addOnly 为 true 时只加入列表，不切换当前项。
//
// 同一 URL 已存在时更新原项，而不是制造重复条目。
func (im *Importer) ImportURLWith(
	ctx context.Context, rawURL string, addOnly bool,
) (profiles.Item, error) {
	res, err := im.fetchRemote(ctx, rawURL)
	if err != nil {
		return profiles.Item{}, err
	}
	return im.commitRemote(rawURL, res, addOnly, false)
}

// ImportURLNew 强制新建一项，即使同一 URL 已存在。
func (im *Importer) ImportURLNew(ctx context.Context, rawURL string) (profiles.Item, error) {
	return im.ImportURLNewWith(ctx, rawURL, false)
}

// ImportURLNewWith 强制新建一项；addOnly 为 true 时只加入列表，不设为当前项。
func (im *Importer) ImportURLNewWith(
	ctx context.Context, rawURL string, addOnly bool,
) (profiles.Item, error) {
	res, err := im.fetchRemote(ctx, rawURL)
	if err != nil {
		return profiles.Item{}, err
	}
	return im.commitRemote(rawURL, res, addOnly, true)
}

// fetchRemote 完整拉取远程订阅及其响应头元数据。
func (im *Importer) fetchRemote(ctx context.Context, rawURL string) (profile.Result, error) {
	res, err := im.fetcher.FetchWith(ctx, profile.Options{URL: rawURL})
	if err != nil {
		slog.Warn("拉取远程订阅失败", "url", logger.Sanitize(rawURL), "err", logger.Sanitize(err.Error()))
		return profile.Result{}, err
	}
	if res.NotModified {
		return profile.Result{}, errs.Wrap(
			errs.KindInvalidConfig, "拉取订阅", fmt.Errorf("服务端返回 304 但没有缓存"),
		)
	}
	return res, nil
}

// commitRemote 在写锁保护下把远程订阅正文与元数据写入磁盘和索引。
func (im *Importer) commitRemote(
	rawURL string, res profile.Result, addOnly, forceNew bool,
) (profiles.Item, error) {
	im.lockWrite()
	defer im.unlockWrite()

	if !forceNew {
		idx, err := profiles.LoadIndex(im.indexFile())
		if err != nil {
			return profiles.Item{}, errs.Wrap(errs.KindInvalidConfig, "读取配置索引", err)
		}
		if old, at := idx.FindByURL(rawURL); at >= 0 {
			return im.updateExisting(idx, old, res, addOnly)
		}
	}
	it := profiles.Item{
		Type: profiles.SourceRemote,
		Name: nameFromURL(rawURL),
		URL:  rawURL,
	}
	applyImportMeta(&it, res)
	return im.storeLocked(it, res.Body, addOnly)
}

// updateExisting 用新正文与响应头元数据更新已有项，保留 uid、名称与顺序。
func (im *Importer) updateExisting(
	idx profiles.Index, old profiles.Item, res profile.Result, addOnly bool,
) (profiles.Item, error) {
	if err := profiles.WriteBody(im.dir, old.UID, res.Body); err != nil {
		return profiles.Item{}, errs.Wrap(errs.KindUnknown, "保存配置正文", err)
	}
	old.URL = strings.TrimSpace(old.URL)
	old.Status = profiles.StatusActive
	old.Updated = im.now().Unix()
	old.LastError = ""
	old.LastFailedAt = 0
	applyImportMeta(&old, res)
	old.Normalize()
	idx.Upsert(old)
	if !addOnly {
		idx.Current = old.UID
	}
	if err := profiles.SaveIndex(im.indexFile(), idx); err != nil {
		return profiles.Item{}, errs.Wrap(errs.KindUnknown, "保存配置索引", err)
	}
	return old, nil
}

// applyImportMeta 把订阅响应头里的主页、更新间隔、缓存头与用量写入 Extra。
func applyImportMeta(item *profiles.Item, res profile.Result) {
	if home := res.Meta["home"]; home != "" {
		item.Home = home
	}
	if hrs, err := strconv.Atoi(res.Meta["update_interval"]); err == nil && hrs > 0 {
		mins := hrs * 60
		if mins >= profiles.MinUpdateInterval && mins <= profiles.MaxUpdateInterval {
			item.Option.UpdateInterval = mins
		}
	}
	item.Extra = mergeImportExtra(item.Extra, res)
}

// mergeImportExtra 用本次响应的缓存头与用量更新 Extra，并清理陈旧失败记录。
func mergeImportExtra(prev map[string]string, res profile.Result) map[string]string {
	extra := cloneExtraMap(prev)
	if extra == nil {
		extra = map[string]string{}
	}
	for _, k := range []string{
		"etag", "last_modified", "update_retry", "next_attempt",
		"upload", "download", "total", "expire",
	} {
		delete(extra, k)
	}
	if res.ETag != "" {
		extra["etag"] = res.ETag
	}
	if res.LastModified != "" {
		extra["last_modified"] = res.LastModified
	}
	for _, k := range []string{"upload", "download", "total", "expire"} {
		if v := res.Meta[k]; v != "" {
			extra[k] = v
		}
	}
	if len(extra) == 0 {
		return nil
	}
	return extra
}

// ImportFile 从本地文件导入并使其生效。
func (im *Importer) ImportFile(ctx context.Context, path string) (profiles.Item, error) {
	if err := ctx.Err(); err != nil {
		return profiles.Item{}, errs.Wrap(errs.KindTimeout, "导入本地配置", err)
	}
	info, err := os.Stat(path)
	if err != nil {
		return profiles.Item{}, errs.Wrap(errs.KindInvalidConfig, "读取本地配置", err)
	}
	if !info.Mode().IsRegular() {
		return profiles.Item{}, errs.Wrap(
			errs.KindInvalidConfig, "读取本地配置", fmt.Errorf("%q 不是普通文件", filepath.Base(path)),
		)
	}
	if info.Size() > profile.MaxBodyBytes {
		return profiles.Item{}, errs.Wrap(
			errs.KindInvalidConfig, "读取本地配置",
			fmt.Errorf("文件超过 %d MiB 上限", profile.MaxBodyBytes>>20),
		)
	}
	// 路径来自系统文件选择器，由用户显式指定，读取是预期行为。
	body, err := os.ReadFile(path) //nolint:gosec // 用户选择的本地文件
	if err != nil {
		return profiles.Item{}, errs.Wrap(errs.KindInvalidConfig, "读取本地配置", err)
	}
	if err := profile.Validate(body); err != nil {
		return profiles.Item{}, err
	}
	im.lockWrite()
	defer im.unlockWrite()
	return im.storeLocked(profiles.Item{
		Type: profiles.SourceLocal,
		Name: nameFromFile(path),
		URL:  path,
	}, body, false)
}

// storeLocked 写入正文并更新索引，在写锁内把该项写入列表。
func (im *Importer) storeLocked(
	it profiles.Item, body []byte, addOnly bool,
) (profiles.Item, error) {
	uid, err := newUID()
	if err != nil {
		return profiles.Item{}, errs.Wrap(errs.KindUnknown, "生成配置标识", err)
	}
	it.UID = uid
	it.File = uid + ".yaml"
	it.Status = profiles.StatusActive
	it.Updated = im.now().Unix()
	it.LastError = ""
	it.Normalize()

	if err := profiles.WriteBody(im.dir, uid, body); err != nil {
		return profiles.Item{}, errs.Wrap(errs.KindUnknown, "保存配置正文", err)
	}

	idx, err := profiles.LoadIndex(im.indexFile())
	if err != nil {
		return profiles.Item{}, errs.Wrap(errs.KindInvalidConfig, "读取配置索引", err)
	}
	idx.Upsert(it)
	if !addOnly {
		idx.Current = uid
	}
	if err := profiles.SaveIndex(im.indexFile(), idx); err != nil {
		return profiles.Item{}, errs.Wrap(errs.KindUnknown, "保存配置索引", err)
	}
	slog.Info("导入配置成功", "uid", it.UID, "name", it.Name, "type", it.Type)
	return it, nil
}

// lockWrite 在注入写锁时加锁。
func (im *Importer) lockWrite() {
	if im.writeMu != nil {
		im.writeMu.Lock()
	}
}

// unlockWrite 在注入写锁时解锁。
func (im *Importer) unlockWrite() {
	if im.writeMu != nil {
		im.writeMu.Unlock()
	}
}

// Activate 切换当前生效项；uid 不存在时报错且不改变现状。
func (im *Importer) Activate(uid string) error {
	im.lockWrite()
	defer im.unlockWrite()
	idx, err := profiles.LoadIndex(im.indexFile())
	if err != nil {
		return errs.Wrap(errs.KindInvalidConfig, "读取配置索引", err)
	}
	it, at := idx.Find(uid)
	if at < 0 {
		return errs.Wrap(errs.KindInvalidConfig, "切换配置", fmt.Errorf("找不到配置 %q", uid))
	}
	if it.Status != profiles.StatusActive {
		return errs.Wrap(errs.KindInvalidConfig, "切换配置", fmt.Errorf("配置 %q 当前不可用", it.Name))
	}
	idx.Current = uid
	if err := profiles.SaveIndex(im.indexFile(), idx); err != nil {
		return errs.Wrap(errs.KindUnknown, "保存配置索引", err)
	}
	return nil
}

// newUID 生成 12 位十六进制标识，冲突概率可以忽略。
func newUID() (string, error) {
	var b [6]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(b[:]), nil
}

// nameFromURL 用主机名作为默认名称；主机为空时退回整串。
func nameFromURL(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return filepath.Base(strings.TrimSpace(raw))
	}
	return u.Host
}

// nameFromFile 用去掉扩展名的文件名作为默认名称。
func nameFromFile(path string) string {
	base := filepath.Base(path)
	return strings.TrimSuffix(base, filepath.Ext(base))
}
