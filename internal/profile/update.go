package profile

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"strconv"
	"time"

	"github.com/myclash/myclash/internal/config/profiles"
	"github.com/myclash/myclash/internal/errs"
)

// 索引 extra 里与更新相关的保留键。
const (
	extraETag          = "etag"
	extraLastMod       = "last_modified"
	extraRetry         = "update_retry"
	extraNextAttempt   = "next_attempt"
	extraLocalModified = "local_modified"
)

// retryDelay 是自动更新首次失败后的重试间隔。
const retryDelay = 10 * time.Minute

// UpdateOptions 描述一次订阅更新。
type UpdateOptions struct {
	// Dir 是应用数据目录。
	Dir string
	// Item 是待更新的配置项，提供 URL、UA、超时与代理偏好。
	Item profiles.Item
	// Proxy 是本次请求的出口；nil 表示直连。
	Proxy *url.URL
	// Now 是本次更新的时间；零值表示当前时间。
	Now time.Time
	// Auto 表示由调度器发起：失败时会写入一次退避重试计划。
	Auto bool
	// Retry 表示本次是自动失败的退避重试；再失败则等到下一个间隔。
	Retry bool
	// Fetcher 是 HTTP 客户端；nil 时使用默认实现。
	Fetcher *Fetcher
	// Validate 在写盘前校验正文；失败保持旧正文。
	Validate func(context.Context, []byte) error
}

// UpdateResult 是一次更新的结果。
type UpdateResult struct {
	// Changed 表示正文已更新并落盘。
	Changed bool
	// NotModified 表示服务端返回 304。
	NotModified bool
	// OverwroteLocal 表示这次更新覆盖了用户之前解锁编辑并保存的内容。
	OverwroteLocal bool
	// ETag 与 LastModified 是响应头，供下次条件请求。
	ETag, LastModified string
	// Meta 是 subscription-userinfo 等元数据。
	Meta map[string]string
	// Body 是刚拉取到的正文；304 时为空。
	Body []byte
	// Item 是更新后的索引项。
	Item profiles.Item
}

// Update 拉取一份订阅，校验后原子替换正文并更新索引。
//
// 失败只记录 last_error / last_failed_at，旧正文与 updated 保持不变；
// 自动更新失败会额外写入退避计划，由调度器读取。
func Update(ctx context.Context, opt UpdateOptions) (UpdateResult, error) {
	if opt.Dir == "" {
		return UpdateResult{}, errs.Wrap(errs.KindUnknown, "更新订阅", errors.New("数据目录未初始化"))
	}
	now := opt.Now
	if now.IsZero() {
		now = time.Now()
	}
	item := opt.Item
	item.Normalize()

	fetcher := opt.Fetcher
	if fetcher == nil {
		fetcher = New()
	}
	fetched, err := fetchItem(ctx, fetcher, item, opt.Proxy)
	if err != nil {
		recErr := recordFailure(opt, now, err)
		return UpdateResult{}, errors.Join(err, recErr)
	}

	out := UpdateResult{
		NotModified:  fetched.NotModified,
		ETag:         fetched.ETag,
		LastModified: fetched.LastModified,
		Meta:         fetched.Meta,
		Body:         fetched.Body,
	}
	if !fetched.NotModified {
		if err := applyFetchedBody(ctx, opt, item.UID, fetched.Body); err != nil {
			recErr := recordFailure(opt, now, err)
			return UpdateResult{}, errors.Join(err, recErr)
		}
		out.Changed = true
	}

	updated, err := recordSuccess(opt.Dir, item.UID, &out, now, fetched.NotModified)
	if err != nil {
		return out, err
	}
	out.Item = updated
	return out, nil
}

// fetchItem 用配置项里的 UA/超时/证书与缓存头发起一次条件请求。
func fetchItem(
	ctx context.Context, fetcher *Fetcher, item profiles.Item, proxy *url.URL,
) (Result, error) {
	etag, lastMod := "", ""
	if item.Extra != nil {
		etag, lastMod = item.Extra[extraETag], item.Extra[extraLastMod]
	}
	return fetcher.FetchWith(ctx, Options{
		URL:          item.URL,
		UserAgent:    item.Option.UserAgent,
		Timeout:      time.Duration(item.Option.Timeout) * time.Second,
		Proxy:        proxy,
		IgnoreCert:   item.Option.IgnoreCert,
		ETag:         etag,
		LastModified: lastMod,
	})
}

// applyFetchedBody 校验并原子写入新正文；校验失败时不落盘。
func applyFetchedBody(ctx context.Context, opt UpdateOptions, uid string, body []byte) error {
	if opt.Validate != nil {
		if err := opt.Validate(ctx, body); err != nil {
			return err
		}
	}
	if err := profiles.WriteBody(opt.Dir, uid, body); err != nil {
		return errs.Wrap(errs.KindUnknown, "保存配置正文", err)
	}
	return nil
}

// recordSuccess 把成功结果写回索引：刷新时间、ETag、元数据并清除失败状态。
func recordSuccess(
	dir, uid string, res *UpdateResult, now time.Time, notModified bool,
) (profiles.Item, error) {
	idx, err := profiles.LoadIndex(profiles.IndexPath(dir))
	if err != nil {
		return profiles.Item{}, errs.Wrap(errs.KindInvalidConfig, "读取配置索引", err)
	}
	item, at := idx.Find(uid)
	if at < 0 {
		return profiles.Item{}, errs.Wrap(errs.KindInvalidConfig, "更新订阅",
			fmt.Errorf("找不到配置 %q", uid))
	}

	item.Updated = now.Unix()
	item.LastError = ""
	item.LastFailedAt = 0
	item.Status = profiles.StatusActive
	item.Extra = cloneExtra(item.Extra)
	delete(item.Extra, extraRetry)
	delete(item.Extra, extraNextAttempt)
	if !notModified && item.Extra[extraLocalModified] == "1" {
		res.OverwroteLocal = true
		delete(item.Extra, extraLocalModified)
	}

	// 304 通常不带缓存头与订阅元数据，此时保留旧值；200 才以响应为准。
	if res.ETag != "" {
		item.Extra[extraETag] = res.ETag
	} else if !notModified {
		delete(item.Extra, extraETag)
	}
	if res.LastModified != "" {
		item.Extra[extraLastMod] = res.LastModified
	} else if !notModified {
		delete(item.Extra, extraLastMod)
	}
	mergeMeta(&item, res.Meta, !notModified)
	item.Normalize()

	idx.Items[at] = item
	if err := profiles.SaveIndex(profiles.IndexPath(dir), idx); err != nil {
		return profiles.Item{}, errs.Wrap(errs.KindUnknown, "保存配置索引", err)
	}
	return item, nil
}

// recordFailure 记录失败原因与时间；正文与 updated 不改动。
func recordFailure(opt UpdateOptions, now time.Time, cause error) error {
	dir := opt.Dir
	idx, err := profiles.LoadIndex(profiles.IndexPath(dir))
	if err != nil {
		return errs.Wrap(errs.KindInvalidConfig, "读取配置索引", err)
	}
	item, at := idx.Find(opt.Item.UID)
	if at < 0 {
		return errs.Wrap(errs.KindInvalidConfig, "记录更新失败",
			fmt.Errorf("找不到配置 %q", opt.Item.UID))
	}

	item.LastError = cause.Error()
	item.LastFailedAt = now.Unix()
	if !bodyUsable(dir, item.UID) {
		item.Status = profiles.StatusFailed
	} else if item.Status != profiles.StatusFailed {
		item.Status = profiles.StatusActive
	}

	if opt.Auto {
		item.Extra = cloneExtra(item.Extra)
		retry := "1"
		delay := retryDelay
		if opt.Retry {
			retry = "2"
			delay = time.Duration(item.Option.UpdateInterval) * time.Minute
		}
		item.Extra[extraRetry] = retry
		item.Extra[extraNextAttempt] = strconv.FormatInt(now.Add(delay).Unix(), 10)
	}

	idx.Items[at] = item
	if err := profiles.SaveIndex(profiles.IndexPath(dir), idx); err != nil {
		return errs.Wrap(errs.KindUnknown, "保存配置索引", err)
	}
	return nil
}

// mergeMeta 把订阅响应里的元数据合并进 Extra 与主页。
//
// replace 为 true（200 响应）时，缺失字段表示订阅不再提供，应删除旧值；
// 为 false（304）时只更新响应里出现的字段，避免清空用户仍需要的用量信息。
func mergeMeta(item *profiles.Item, meta map[string]string, replace bool) {
	known := []string{"upload", "download", "total", "expire"}
	item.Extra = cloneExtra(item.Extra)
	for _, key := range known {
		if val, ok := meta[key]; ok && val != "" {
			item.Extra[key] = val
			continue
		}
		if replace {
			delete(item.Extra, key)
		}
	}
	if home := meta["home"]; home != "" {
		item.Home = home
	}
	if len(item.Extra) == 0 {
		item.Extra = nil
	}
}

// cloneExtra 复制 Extra，避免修改快照里的共享 map。
func cloneExtra(in map[string]string) map[string]string {
	out := make(map[string]string, len(in)+2)
	for k, v := range in {
		out[k] = v
	}
	return out
}

// bodyUsable 判断正文是否仍可用于转发。
func bodyUsable(dir, uid string) bool {
	info, err := os.Stat(profiles.BodyPath(dir, uid))
	return err == nil && info.Size() > 0
}
