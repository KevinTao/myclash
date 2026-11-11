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
			seq.Content = append(seq.Content, mergeNode(node, encodeNode(idx.Items[i])))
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

// mergeNode 用新节点覆盖旧节点：映射递归合并、其他类型整体替换。
func mergeNode(oldNode, newNode *yaml.Node) *yaml.Node {
	if oldNode == nil || oldNode.Kind != yaml.MappingNode || newNode.Kind != yaml.MappingNode {
		return newNode
	}
	for i := 0; i+1 < len(newNode.Content); i += 2 {
		key, val := newNode.Content[i], newNode.Content[i+1]
		replaced := false
		for j := 0; j+1 < len(oldNode.Content); j += 2 {
			if oldNode.Content[j].Value != key.Value {
				continue
			}
			oldNode.Content[j+1] = mergeNode(oldNode.Content[j+1], val)
			replaced = true
			break
		}
		if !replaced {
			oldNode.Content = append(oldNode.Content, key, val)
		}
	}
	return oldNode
}
