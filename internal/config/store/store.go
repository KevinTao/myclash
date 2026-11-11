// Package store 是配置文件读写的唯一入口。
//
// 写入一律「临时文件 → fsync → rename」，并在替换前保留一份 .bak；读取
// 解析失败时返回错误而不改动磁盘内容。业务代码不得直接调用 os.WriteFile。
package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"gopkg.in/yaml.v3"
)

// beforeRename 是测试注入点：替换文件前的失败会留下原文件不变。
var beforeRename = func() error { return nil }

// ReadYAML 解析 path 到 v。文件不存在时返回 os.ErrNotExist 包装后的错误。
func ReadYAML(path string, v any) error {
	data, err := os.ReadFile(path) //nolint:gosec // 路径由应用决定，调用方已限定数据目录
	if err != nil {
		return fmt.Errorf("读取 %s: %w", filepath.Base(path), err)
	}
	if err := yaml.Unmarshal(data, v); err != nil {
		return fmt.Errorf("解析 %s: %w", filepath.Base(path), err)
	}
	return nil
}

// WriteYAML 原子写入 v 到 path，权限 0600。
func WriteYAML(path string, v any) error {
	data, err := yaml.Marshal(v)
	if err != nil {
		return fmt.Errorf("编码 %s: %w", filepath.Base(path), err)
	}
	return WriteFileAtomic(path, data, 0o600)
}

// ReadJSON 解析 path 到 v。
func ReadJSON(path string, v any) error {
	data, err := os.ReadFile(path) //nolint:gosec // 路径由应用决定，调用方已限定数据目录
	if err != nil {
		return fmt.Errorf("读取 %s: %w", filepath.Base(path), err)
	}
	if err := json.Unmarshal(data, v); err != nil {
		return fmt.Errorf("解析 %s: %w", filepath.Base(path), err)
	}
	return nil
}

// WriteJSON 原子写入 v 到 path，权限 0600。
func WriteJSON(path string, v any) error {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return fmt.Errorf("编码 %s: %w", filepath.Base(path), err)
	}
	data = append(data, '\n')
	return WriteFileAtomic(path, data, 0o600)
}

// WriteFileAtomic 把 data 写到 path：先写同目录临时文件并 fsync，再替换，
// 替换前把原文件复制为 path+".bak"。
func WriteFileAtomic(path string, data []byte, perm os.FileMode) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("创建目录 %s: %w", dir, err)
	}

	tmp, err := os.CreateTemp(dir, "."+filepath.Base(path)+".tmp*")
	if err != nil {
		return fmt.Errorf("创建临时文件: %w", err)
	}
	tmpName := tmp.Name()
	// 失败路径上清理临时文件；成功路径上 rename 后该名字已不存在。
	defer func() { _ = os.Remove(tmpName) }()

	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("写入临时文件: %w", err)
	}
	if err := tmp.Chmod(perm); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("设置权限: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("同步临时文件: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("关闭临时文件: %w", err)
	}

	if err := beforeRename(); err != nil {
		return err
	}

	if backupErr := backup(path); backupErr != nil {
		return backupErr
	}
	if err := os.Rename(tmpName, path); err != nil {
		return fmt.Errorf("替换 %s: %w", filepath.Base(path), err)
	}
	return nil
}

// backup 把已存在的 path 复制为 path+".bak"；path 不存在时什么也不做。
func backup(path string) error {
	data, err := os.ReadFile(path) //nolint:gosec // 路径由应用决定，调用方已限定数据目录
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return fmt.Errorf("读取旧文件 %s: %w", filepath.Base(path), err)
	}
	// path 由应用决定，后缀固定，不存在用户可控的拼接。
	if err := os.WriteFile(path+".bak", data, 0o600); err != nil { //nolint:gosec // 见上
		return fmt.Errorf("备份 %s: %w", filepath.Base(path), err)
	}
	return nil
}

// MergeYAMLKeepingUnknown 把 v 的字段写入 path，同时保留文件中 v 没有的键。
//
// 用于「结构体只描述已知字段、但不得丢弃用户手写字段」的配置（需求 DM-01）。
func MergeYAMLKeepingUnknown(path string, v any) error {
	newNode, err := encodeMapping(v)
	if err != nil {
		return fmt.Errorf("编码 %s: %w", filepath.Base(path), err)
	}
	oldNode, err := loadMapping(path)
	if err != nil {
		return err
	}

	merged := mergeMappings(oldNode, newNode)
	data, err := yaml.Marshal(merged)
	if err != nil {
		return fmt.Errorf("序列化 %s: %w", filepath.Base(path), err)
	}
	return WriteFileAtomic(path, data, 0o600)
}

// encodeMapping 把 v 编码成映射节点。
func encodeMapping(v any) (*yaml.Node, error) {
	node := &yaml.Node{}
	if err := node.Encode(v); err != nil {
		return nil, err
	}
	if node.Kind == yaml.DocumentNode && len(node.Content) > 0 {
		node = node.Content[0]
	}
	if node.Kind != yaml.MappingNode {
		return nil, errNotMapping
	}
	return node, nil
}

// loadMapping 读取 path 的映射节点；文件不存在时返回空映射。
func loadMapping(path string) (*yaml.Node, error) {
	data, err := os.ReadFile(path) //nolint:gosec // 路径由应用决定，调用方已限定数据目录
	if err != nil {
		if os.IsNotExist(err) {
			return &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}, nil
		}
		return nil, fmt.Errorf("读取 %s: %w", filepath.Base(path), err)
	}

	node := &yaml.Node{}
	if err := yaml.Unmarshal(data, node); err != nil {
		return nil, fmt.Errorf("解析 %s: %w", filepath.Base(path), err)
	}
	if node.Kind == yaml.DocumentNode && len(node.Content) > 0 {
		node = node.Content[0]
	}
	if node.Kind != yaml.MappingNode {
		return nil, fmt.Errorf("解析 %s: %w", filepath.Base(path), errNotMapping)
	}
	return node, nil
}

// mergeMappings 用 newNode 的键值覆盖 oldNode，并保留 oldNode 独有的键。
func mergeMappings(oldNode, newNode *yaml.Node) *yaml.Node {
	merged := &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
	merged.Content = append(merged.Content, oldNode.Content...)

	for i := 0; i+1 < len(newNode.Content); i += 2 {
		key, val := newNode.Content[i], newNode.Content[i+1]
		if at := indexOfKey(merged, key.Value); at >= 0 {
			merged.Content[at+1] = val
			continue
		}
		merged.Content = append(merged.Content, key, val)
	}
	return merged
}

// errNotMapping 表示配置顶层不是映射。
var errNotMapping = errors.New("顶层不是映射")

// indexOfKey 返回映射节点中键为 key 的键下标；不存在时为 -1。
func indexOfKey(m *yaml.Node, key string) int {
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value == key {
			return i
		}
	}
	return -1
}
