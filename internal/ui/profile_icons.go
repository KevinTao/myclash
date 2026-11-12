package ui

import (
	"crypto/sha256"
	"encoding/hex"

	mygoui "github.com/egoist/mygo/ui"

	"github.com/myclash/myclash/internal/app"
)

// profileIconEntry 是一份已解码的配置图标。
type profileIconEntry struct {
	// hash 是图标内容的摘要；变化时重新解码。
	hash string
	// src 是解码结果；nil 表示内容无法解码。
	src mygoui.ImageSource
}

// profileIconCache 按 uid+hash 缓存解码后的图标，避免每帧重复解码。
type profileIconCache struct {
	entries map[string]profileIconEntry
}

// image 返回 uid 的图标；内容变化时重新解码，失败返回 nil 以回退内置
// 图标。
func (c *profileIconCache) image(uid, hash string, data []byte) mygoui.ImageSource {
	if uid == "" {
		return nil
	}
	if len(data) == 0 {
		if c.entries != nil {
			delete(c.entries, uid)
		}
		return nil
	}
	if hash == "" {
		sum := sha256.Sum256(data)
		hash = hex.EncodeToString(sum[:])
	}
	if entry, ok := c.entries[uid]; ok && entry.hash == hash {
		return entry.src
	}
	src, err := mygoui.DecodeImage(data)
	if err != nil {
		src = nil
	}
	if c.entries == nil {
		c.entries = map[string]profileIconEntry{}
	}
	c.entries[uid] = profileIconEntry{hash: hash, src: src}
	return src
}

// prune 清掉已不在列表中的配置图标，避免缓存随删除/刷新无限增长。
func (c *profileIconCache) prune(rows []app.ProfileRow) {
	if len(c.entries) == 0 {
		return
	}
	keep := make(map[string]bool, len(rows))
	for _, row := range rows {
		keep[row.UID] = true
	}
	for uid := range c.entries {
		if !keep[uid] {
			delete(c.entries, uid)
		}
	}
}
