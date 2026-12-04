package profiles

import (
	"errors"
	"io/fs"
	"os"

	"gopkg.in/yaml.v3"

	"github.com/myclash/myclash/internal/config/store"
)

// SaveIndex 写入索引文件，并保留条目上的未知字段与注释。
//
// 直接序列化结构体会丢掉上游未来字段与用户注释，因此这里在 yaml.Node 上
// 按 uid 更新：已知键用新值替换，未知键与注释原样保留。
func SaveIndex(path string, idx Index) error {
	root, err := loadIndexNode(path)
	if err != nil {
		return err
	}

	setMappingValue(root, "current", scalarNode(idx.Current))

	seq := &yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq"}
	old := itemNodes(root)
	for i := range idx.Items {
		if node, ok := old[idx.Items[i].UID]; ok {
			seq.Content = append(seq.Content, mergeItemNode(node, encodeNode(idx.Items[i])))
			continue
		}
		seq.Content = append(seq.Content, encodeNode(idx.Items[i]))
	}
	setMappingValue(root, "items", seq)

	data, err := yaml.Marshal(root)
	if err != nil {
		return err
	}
	return store.WriteFileAtomic(path, data, 0o600)
}

// loadIndexNode 读取索引的映射节点；文件不存在时返回空映射。
func loadIndexNode(path string) (*yaml.Node, error) {
	data, err := os.ReadFile(path) //nolint:gosec // 路径由应用决定，调用方已限定数据目录
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}, nil
		}
		return nil, err
	}
	var doc yaml.Node
	if err := yaml.Unmarshal(data, &doc); err != nil {
		return nil, err
	}
	if doc.Kind == yaml.DocumentNode && len(doc.Content) > 0 {
		doc = *doc.Content[0]
	}
	if doc.Kind != yaml.MappingNode {
		return nil, errors.New("profiles.yaml 顶层不是映射")
	}
	return &doc, nil
}

// encodeNode 把 v 编码成节点（结构体得到映射节点）。
func encodeNode(v any) *yaml.Node {
	n := &yaml.Node{}
	if err := n.Encode(v); err != nil {
		return &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
	}
	if n.Kind == yaml.DocumentNode && len(n.Content) > 0 {
		return n.Content[0]
	}
	return n
}

// scalarNode 返回字符串标量节点。
func scalarNode(v string) *yaml.Node {
	return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: v}
}

// setMappingValue 设置映射中 key 的值；不存在时追加。
func setMappingValue(m *yaml.Node, key string, val *yaml.Node) {
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value == key {
			m.Content[i+1] = val
			return
		}
	}
	m.Content = append(m.Content, scalarNode(key), val)
}

// itemNodes 返回旧 items 中按 uid 索引的节点。
func itemNodes(root *yaml.Node) map[string]*yaml.Node {
	out := map[string]*yaml.Node{}
	for i := 0; i+1 < len(root.Content); i += 2 {
		if root.Content[i].Value != "items" {
			continue
		}
		seq := root.Content[i+1]
		if seq.Kind != yaml.SequenceNode {
			return out
		}
		for _, it := range seq.Content {
			if it.Kind != yaml.MappingNode {
				continue
			}
			for j := 0; j+1 < len(it.Content); j += 2 {
				if it.Content[j].Value == "uid" {
					out[it.Content[j+1].Value] = it
					break
				}
			}
		}
	}
	return out
}

// itemManagedKeys 是 Item 结构体拥有的键。保存时这些键若在新值里缺失，
// 表示字段被清空，必须从旧节点删除；只有不在此集合里的未知键才原样保留。
var itemManagedKeys = keySet(
	"uid", "name", "type", "url", "file", "status", "last_error", "updated",
	"last_failed_at", "selected", "follow_proxy", "desc", "home", "icon", "editable", "option", "extra",
)

// optionManagedKeys 是 Option 结构体拥有的键。
var optionManagedKeys = keySet(
	"update_interval", "user_agent", "timeout", "with_proxy", "self_proxy",
	"ignore_cert", "allow_auto_update", "enable_merge", "enable_script",
)

// keySet 把键列表转成集合。
func keySet(keys ...string) map[string]bool {
	out := make(map[string]bool, len(keys))
	for _, k := range keys {
		out[k] = true
	}
	return out
}

// mergeItemNode 合并一条配置节点：已知键以新值为准（缺失即删除），未知键保留。
func mergeItemNode(oldNode, newNode *yaml.Node) *yaml.Node {
	if oldNode == nil || oldNode.Kind != yaml.MappingNode || newNode.Kind != yaml.MappingNode {
		return newNode
	}
	removeManagedMissing(oldNode, newNode, itemManagedKeys)
	for i := 0; i+1 < len(newNode.Content); i += 2 {
		key, val := newNode.Content[i], newNode.Content[i+1]
		replaced := false
		for j := 0; j+1 < len(oldNode.Content); j += 2 {
			if oldNode.Content[j].Value != key.Value {
				continue
			}
			switch key.Value {
			case "option":
				oldNode.Content[j+1] = mergeOptionNode(oldNode.Content[j+1], val)
			default:
				oldNode.Content[j+1] = val
			}
			replaced = true
			break
		}
		if !replaced {
			oldNode.Content = append(oldNode.Content, key, val)
		}
	}
	return oldNode
}

// mergeOptionNode 合并订阅字段节点：已知键缺失即删除，未知键保留。
func mergeOptionNode(oldNode, newNode *yaml.Node) *yaml.Node {
	if oldNode == nil || oldNode.Kind != yaml.MappingNode || newNode.Kind != yaml.MappingNode {
		return newNode
	}
	removeManagedMissing(oldNode, newNode, optionManagedKeys)
	for i := 0; i+1 < len(newNode.Content); i += 2 {
		key, val := newNode.Content[i], newNode.Content[i+1]
		replaced := false
		for j := 0; j+1 < len(oldNode.Content); j += 2 {
			if oldNode.Content[j].Value == key.Value {
				oldNode.Content[j+1] = val
				replaced = true
				break
			}
		}
		if !replaced {
			oldNode.Content = append(oldNode.Content, key, val)
		}
	}
	return oldNode
}

// removeManagedMissing 删除旧映射里「受结构体管理但新值未提供」的键。
func removeManagedMissing(oldNode, newNode *yaml.Node, managed map[string]bool) {
	kept := oldNode.Content[:0]
	for i := 0; i+1 < len(oldNode.Content); i += 2 {
		key := oldNode.Content[i]
		if managed[key.Value] && !hasMappingKey(newNode, key.Value) {
			continue
		}
		kept = append(kept, key, oldNode.Content[i+1])
	}
	oldNode.Content = kept
}

// hasMappingKey 判断映射节点是否包含某个键。
func hasMappingKey(node *yaml.Node, key string) bool {
	for i := 0; i+1 < len(node.Content); i += 2 {
		if node.Content[i].Value == key {
			return true
		}
	}
	return false
}
