// Package profiles 读写订阅索引（profiles.yaml）与单份配置内容。
//
// 结构与 Clash Verge 的 profiles.yaml 对齐：current 指向生效项的 uid，
// items 保存全部订阅的元数据；正文另存为 profiles/<uid>.yaml。
package profiles

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/myclash/myclash/internal/config/store"
)

// Source 说明配置从哪里来。
type Source string

// 配置来源。
const (
	SourceRemote Source = "remote"
	SourceLocal  Source = "local"
)

// Status 是配置的导入与可用状态。
type Status string

// 配置状态。
const (
	StatusPending   Status = "pending"
	StatusImporting Status = "importing"
	StatusActive    Status = "active"
	StatusFailed    Status = "failed"
	StatusDisabled  Status = "disabled"
)

// Item 是一份订阅的元数据。字段名与上游 PrfItem 对齐。
type Item struct {
	// UID 是稳定标识，创建后不变；同时是正文文件名。
	UID string `yaml:"uid"`
	// Name 是展示名，非空。
	Name string `yaml:"name"`
	// Type 是来源类型：remote 或 local。
	Type Source `yaml:"type"`
	// URL 是订阅地址（remote）或原始文件路径（local）。
	URL string `yaml:"url,omitempty"`
	// File 是正文相对 profiles/ 的文件名。
	File string `yaml:"file,omitempty"`
	// Status 是当前状态。
	Status Status `yaml:"status,omitempty"`
	// LastError 是最近一次失败原因，仅 failed 时有值。
	LastError string `yaml:"last_error,omitempty"`
	// Updated 是最近一次成功获取的 Unix 秒；0 表示从未成功。
	Updated int64 `yaml:"updated,omitempty"`
	// Selected 记住各策略组上次选择的节点，供重启后回放。
	Selected map[string]string `yaml:"selected,omitempty"`
}

// Index 是 profiles.yaml 的全部内容。
type Index struct {
	// Current 是当前生效项的 uid；空表示没有生效配置。
	Current string `yaml:"current,omitempty"`
	// Items 是全部订阅，顺序即界面顺序。
	Items []Item `yaml:"items"`
}

// Find 返回 uid 对应的项与下标；不存在时下标为 -1。
func (idx Index) Find(uid string) (Item, int) {
	for i, it := range idx.Items {
		if it.UID == uid {
			return it, i
		}
	}
	return Item{}, -1
}

// CurrentItem 返回当前生效项；没有时返回 false。
func (idx Index) CurrentItem() (Item, bool) {
	if idx.Current == "" {
		return Item{}, false
	}
	it, at := idx.Find(idx.Current)
	return it, at >= 0
}

// Upsert 插入或替换一项（按 uid）。替换时保留原顺序。
func (idx *Index) Upsert(it Item) {
	if _, at := idx.Find(it.UID); at >= 0 {
		idx.Items[at] = it
		return
	}
	idx.Items = append(idx.Items, it)
}

// Remove 删除 uid 对应的项；若删的是当前项，Current 清空。
func (idx *Index) Remove(uid string) {
	_, i := idx.Find(uid)
	if i < 0 {
		return
	}
	idx.Items = append(idx.Items[:i], idx.Items[i+1:]...)
	if idx.Current == uid {
		idx.Current = ""
	}
}

// BodyPath 返回某 uid 的正文路径。
func BodyPath(dir, uid string) string {
	return filepath.Join(dir, "profiles", uid+".yaml")
}

// LoadIndex 读取索引文件；文件不存在时返回空索引且不报错。
func LoadIndex(path string) (Index, error) {
	var idx Index
	if err := store.ReadYAML(path, &idx); err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return Index{}, nil
		}
		return Index{}, err
	}
	return idx, nil
}

// SaveIndex 写入索引文件。
func SaveIndex(path string, idx Index) error {
	return store.WriteYAML(path, idx)
}

// ReadBody 读取某 uid 的配置正文。
func ReadBody(dir, uid string) ([]byte, error) {
	data, err := os.ReadFile(BodyPath(dir, uid))
	if err != nil {
		return nil, err
	}
	return data, nil
}

// WriteBody 原子写入某 uid 的配置正文。
func WriteBody(dir, uid string, data []byte) error {
	return store.WriteFileAtomic(BodyPath(dir, uid), data, 0o600)
}
