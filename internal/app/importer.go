package app

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/myclash/myclash/internal/config/profiles"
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
	body, err := im.fetcher.Fetch(ctx, rawURL)
	if err != nil {
		return profiles.Item{}, err
	}
	idx, err := profiles.LoadIndex(im.indexFile())
	if err != nil {
		return profiles.Item{}, errs.Wrap(errs.KindInvalidConfig, "读取配置索引", err)
	}
	if old, at := idx.FindByURL(rawURL); at >= 0 {
		return im.updateExisting(idx, old, body, addOnly)
	}
	return im.store(profiles.Item{
		Type: profiles.SourceRemote,
		Name: nameFromURL(rawURL),
		URL:  rawURL,
	}, body, addOnly)
}

// ImportURLNew 强制新建一项，即使同一 URL 已存在。
func (im *Importer) ImportURLNew(ctx context.Context, rawURL string) (profiles.Item, error) {
	body, err := im.fetcher.Fetch(ctx, rawURL)
	if err != nil {
		return profiles.Item{}, err
	}
	return im.store(profiles.Item{
		Type: profiles.SourceRemote,
		Name: nameFromURL(rawURL),
		URL:  rawURL,
	}, body, false)
}

// updateExisting 用新正文更新已有项，保留 uid、名称与顺序。
func (im *Importer) updateExisting(
	idx profiles.Index, old profiles.Item, body []byte, addOnly bool,
) (profiles.Item, error) {
	if err := profiles.WriteBody(im.dir, old.UID, body); err != nil {
		return profiles.Item{}, errs.Wrap(errs.KindUnknown, "保存配置正文", err)
	}
	old.URL = strings.TrimSpace(old.URL)
	old.Status = profiles.StatusActive
	old.Updated = im.now().Unix()
	old.LastError = ""
	old.LastFailedAt = 0
	// 这次是完整拉取，旧的条件请求头与调度重试计划已失效，必须清掉；
	// 否则下一次更新会带着过期 ETag 或立刻触发补更新。
	old.Extra = cloneExtraMap(old.Extra)
	delete(old.Extra, "etag")
	delete(old.Extra, "last_modified")
	delete(old.Extra, "update_retry")
	delete(old.Extra, "next_attempt")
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

// ImportFile 从本地文件导入并使其生效。
func (im *Importer) ImportFile(ctx context.Context, path string) (profiles.Item, error) {
	if err := ctx.Err(); err != nil {
		return profiles.Item{}, errs.Wrap(errs.KindTimeout, "导入本地配置", err)
	}
	// 路径来自系统文件选择器，由用户显式指定，读取是预期行为。
	body, err := os.ReadFile(path) //nolint:gosec // 用户选择的本地文件
	if err != nil {
		return profiles.Item{}, errs.Wrap(errs.KindInvalidConfig, "读取本地配置", err)
	}
	if err := profile.Validate(body); err != nil {
		return profiles.Item{}, err
	}
	return im.store(profiles.Item{
		Type: profiles.SourceLocal,
		Name: nameFromFile(path),
		URL:  path,
	}, body, false)
}

// store 写入正文并更新索引，把该项设为当前生效项。
func (im *Importer) store(it profiles.Item, body []byte, addOnly bool) (profiles.Item, error) {
	uid, err := newUID()
	if err != nil {
		return profiles.Item{}, errs.Wrap(errs.KindUnknown, "生成配置标识", err)
	}
	it.UID = uid
	it.File = uid + ".yaml"
	it.Status = profiles.StatusActive
	it.Updated = im.now().Unix()
	it.LastError = ""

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
	return it, nil
}

// Activate 切换当前生效项；uid 不存在时报错且不改变现状。
func (im *Importer) Activate(uid string) error {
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
