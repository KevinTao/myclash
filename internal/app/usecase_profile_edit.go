package app

import (
	"errors"
	"strings"

	"github.com/myclash/myclash/internal/config/profiles"
	"github.com/myclash/myclash/internal/errs"
)

// ProfileEdit 是订阅字段表单提交的全部可编辑字段。
type ProfileEdit struct {
	// Name 与 Desc 是展示名和描述。
	Name, Desc string
	// URL 是订阅地址或本地来源记录。
	URL string
	// Icon 是图标地址或缓存名，可为空。
	Icon string
	// Option 是获取与更新偏好。
	Option profiles.Option
}

// LoadProfileEdit 读取一份配置的可编辑字段，供表单回填。
func (a *App) LoadProfileEdit(uid string) (ProfileEdit, error) {
	item, err := a.profileItem(uid)
	if err != nil {
		return ProfileEdit{}, err
	}
	return ProfileEdit{
		Name: item.Name, Desc: item.Desc, URL: item.URL, Icon: item.Icon,
		Option: item.Option,
	}, nil
}

// SaveProfileOption 校验并持久化订阅字段；影响获取的字段变更会立即拉取。
func (a *App) SaveProfileOption(uid string, edit ProfileEdit) error {
	dir := a.DataDir()
	if dir == "" {
		return errs.Wrap(errs.KindUnknown, "保存订阅字段", errors.New("数据目录未初始化"))
	}

	a.writeMu.Lock()
	idx, err := profiles.LoadIndex(profiles.IndexPath(dir))
	if err != nil {
		a.writeMu.Unlock()
		return errs.Wrap(errs.KindInvalidConfig, "读取配置索引", err)
	}
	item, at := idx.Find(uid)
	if at < 0 {
		a.writeMu.Unlock()
		return errs.Wrap(errs.KindInvalidConfig, "保存订阅字段",
			errors.New("找不到要保存的配置"))
	}

	old := item
	item.Name = strings.TrimSpace(edit.Name)
	item.Desc = strings.TrimSpace(edit.Desc)
	item.URL = strings.TrimSpace(edit.URL)
	item.Icon = strings.TrimSpace(edit.Icon)
	item.Option = edit.Option
	if err := item.Validate(); err != nil {
		a.writeMu.Unlock()
		return errs.Wrap(errs.KindInvalidConfig, "保存订阅字段", err)
	}
	if old.URL != item.URL {
		// 地址变了，旧地址的缓存校验头不能带到新地址。
		item.Extra = cloneExtraMap(item.Extra)
		delete(item.Extra, "etag")
		delete(item.Extra, "last_modified")
	}

	idx.Items[at] = item
	if err := profiles.SaveIndex(profiles.IndexPath(dir), idx); err != nil {
		a.writeMu.Unlock()
		return errs.Wrap(errs.KindUnknown, "保存配置索引", err)
	}
	a.writeMu.Unlock()

	a.RefreshProfiles()
	a.WakeScheduler()
	if item.Type == profiles.SourceRemote && fetchFieldsChanged(old, item) {
		a.startUpdate(uid)
	}
	return nil
}

// fetchFieldsChanged 判断这次保存是否改变了影响订阅获取的字段。
func fetchFieldsChanged(old, item profiles.Item) bool {
	return old.URL != item.URL ||
		old.Option.UserAgent != item.Option.UserAgent ||
		old.Option.Timeout != item.Option.Timeout ||
		old.Option.WithProxy != item.Option.WithProxy ||
		old.Option.SelfProxy != item.Option.SelfProxy ||
		old.Option.IgnoreCert != item.Option.IgnoreCert
}

// cloneExtraMap 复制 Extra，避免改写索引里的共享 map。
func cloneExtraMap(in map[string]string) map[string]string {
	if in == nil {
		return nil
	}
	out := make(map[string]string, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}
