// Package profiles 读写订阅索引（profiles.yaml）与单份配置内容。
//
// 结构与 Clash Verge 的 profiles.yaml 对齐：current 指向生效项的 uid，
// items 保存全部订阅的元数据；正文另存为 profiles/<uid>.yaml。
package profiles

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"slices"
	"strings"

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
	// LastFailedAt 是最近一次失败的时间（Unix 秒）；0 表示没有失败记录。
	LastFailedAt int64 `yaml:"last_failed_at,omitempty"`
	// Selected 记住各策略组上次选择的节点，供重启后回放。
	Selected map[string]string `yaml:"selected,omitempty"`
	// FollowProxy 记住本订阅上一次确认成功的手动出口。
	FollowProxy ProxySelection `yaml:"follow_proxy,omitempty"`
	// Desc 是描述，可为空。
	Desc string `yaml:"desc,omitempty"`
	// Home 是订阅主页，可为空。
	Home string `yaml:"home,omitempty"`
	// Icon 是图标 URL 或缓存文件名，可为空。
	Icon string `yaml:"icon,omitempty"`
	// Editable 表示远程配置是否解锁编辑；解锁期间自动更新暂停。
	Editable bool `yaml:"editable,omitempty"`
	// Option 是订阅的获取与更新偏好。
	Option Option `yaml:"option,omitempty"`
	// Extra 保存 subscription-userinfo 等元数据，键值均为字符串。
	Extra map[string]string `yaml:"extra,omitempty"`
}

// ProxySelection 表示一次确认成功的策略组成员选择。
type ProxySelection struct {
	// Group 是该成员所在的策略组。
	Group string `yaml:"group"`
	// Node 是实际选择的成员名。
	Node string `yaml:"node"`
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

// FindByURL 返回 URL 与 raw 相同的项与下标；不存在时下标为 -1。
func (idx Index) FindByURL(raw string) (Item, int) {
	raw = strings.TrimSpace(raw)
	for i, it := range idx.Items {
		if strings.TrimSpace(it.URL) == raw {
			return it, i
		}
	}
	return Item{}, -1
}

// Normalize 为旧数据补默认值，并清理悬空的 Current。
//
// 它只改内存中的副本；调用方决定何时写回，避免加载时产生写盘。
func (idx *Index) Normalize() {
	for i := range idx.Items {
		idx.Items[i].Normalize()
	}
	if idx.Current != "" {
		if _, at := idx.Find(idx.Current); at < 0 {
			idx.Current = ""
		}
	}
}

// Move 把 from 处的项移动到 to（移动后下标）；越界时返回错误且不改动。
func (idx *Index) Move(from, to int) error {
	if from < 0 || from >= len(idx.Items) {
		return fmt.Errorf("源下标 %d 越界", from)
	}
	if to < 0 || to >= len(idx.Items) {
		return fmt.Errorf("目标下标 %d 越界", to)
	}
	if from == to {
		return nil
	}
	it := idx.Items[from]
	if from < to {
		copy(idx.Items[from:to], idx.Items[from+1:to+1])
	} else {
		copy(idx.Items[to+1:from+1], idx.Items[to:from])
	}
	idx.Items[to] = it
	return nil
}

// MoveMany 把 rows 指定的项按原顺序移动到 to 之前（to 为移动前的下标，
// len(Items) 表示末尾）；任一下标越界或重复时返回错误且不改动。
func (idx *Index) MoveMany(rows []int, to int) error {
	n := len(idx.Items)
	if to < 0 || to > n {
		return fmt.Errorf("目标下标 %d 越界", to)
	}
	if len(rows) == 0 {
		return errors.New("未指定要移动的配置")
	}
	drop := make([]bool, n)
	for _, r := range rows {
		if r < 0 || r >= n {
			return fmt.Errorf("源下标 %d 越界", r)
		}
		if drop[r] {
			return fmt.Errorf("源下标 %d 重复", r)
		}
		drop[r] = true
	}
	moved := make([]Item, 0, len(rows))
	rest := make([]Item, 0, n-len(rows))
	at := 0
	for i, it := range idx.Items {
		if i == to {
			at = len(rest)
		}
		if drop[i] {
			moved = append(moved, it)
			continue
		}
		rest = append(rest, it)
	}
	if to == n {
		at = len(rest)
	}
	idx.Items = slices.Insert(rest, at, moved...)
	return nil
}

// RemoveMany 删除给定 uid 的项，返回实际删除的项；当前项被删时清空 Current。
func (idx *Index) RemoveMany(uids []string) []Item {
	drop := make(map[string]bool, len(uids))
	for _, uid := range uids {
		drop[uid] = true
	}
	kept := idx.Items[:0]
	var removed []Item
	for _, it := range idx.Items {
		if drop[it.UID] {
			removed = append(removed, it)
			continue
		}
		kept = append(kept, it)
	}
	idx.Items = kept
	if drop[idx.Current] {
		idx.Current = ""
	}
	return removed
}

// Normalize 补默认文件名、状态与订阅字段。
func (it *Item) Normalize() {
	it.Name = strings.TrimSpace(it.Name)
	if it.File == "" && it.UID != "" {
		it.File = it.UID + ".yaml"
	}
	if it.Status == "" {
		it.Status = StatusActive
	}
	it.Option.Normalize()
	if it.Option.AllowAutoUpdate == nil {
		it.Option.AllowAutoUpdate = Bool(it.Type == SourceRemote)
	}
}

// Validate 检查配置项是否可保存。
func (it Item) Validate() error {
	if strings.TrimSpace(it.UID) == "" {
		return errors.New("配置缺少 uid")
	}
	if !IsSafeName(it.UID) {
		return fmt.Errorf("配置标识 %q 包含非法路径字符", it.UID)
	}
	if it.File != "" && !IsSafeName(it.File) {
		return fmt.Errorf("配置文件名 %q 包含非法路径字符", it.File)
	}
	if it.Name == "" {
		return errors.New("配置名称不能为空")
	}
	if len([]rune(it.Name)) > MaxNameLength {
		return fmt.Errorf("配置名称不能超过 %d 个字符", MaxNameLength)
	}
	switch it.Type {
	case SourceRemote:
		if err := ValidateURL(it.URL); err != nil {
			return err
		}
	case SourceLocal:
		if strings.TrimSpace(it.URL) == "" {
			return errors.New("本地配置缺少来源路径")
		}
	default:
		return fmt.Errorf("未知配置来源 %q", it.Type)
	}
	return it.Option.Validate()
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

// LoadIndex 读取索引文件；文件不存在时返回空索引且不报错。
func LoadIndex(path string) (Index, error) {
	var idx Index
	if err := store.ReadYAML(path, &idx); err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return Index{}, nil
		}
		return Index{}, err
	}
	idx.Normalize()
	return idx, nil
}

// ReadBody 读取某 uid 的配置正文。
func ReadBody(dir, uid string) ([]byte, error) {
	data, err := os.ReadFile(BodyPath(dir, uid))
	if err != nil {
		return nil, err
	}
	return data, nil
}

// ReadItemBody 按 Item.File（若安全有效）或回退到 uid 读取配置正文。
func ReadItemBody(dir string, it Item) ([]byte, error) {
	path := ItemBodyPath(dir, it)
	data, err := os.ReadFile(path) //nolint:gosec // 路径经过 IsSafeName 校验
	if err != nil {
		return nil, err
	}
	return data, nil
}

// WriteBody 原子写入某 uid 的配置正文。
func WriteBody(dir, uid string, data []byte) error {
	return store.WriteFileAtomic(BodyPath(dir, uid), data, 0o600)
}

// WriteItemBody 按 Item.File（若安全有效）或回退到 uid 原子写入配置正文。
func WriteItemBody(dir string, it Item, data []byte) error {
	return store.WriteFileAtomic(ItemBodyPath(dir, it), data, 0o600)
}
