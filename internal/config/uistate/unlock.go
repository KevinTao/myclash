package uistate

import (
	"encoding/json"
	"strings"
)

// CustomSite 保存用户添加的自定义连通性检测站点。
type CustomSite struct {
	// ID 是站点的稳定唯一标识。
	ID string `json:"id"`
	// Name 是站点展示名称。
	Name string `json:"name"`
	// URL 是站点探测地址。
	URL string `json:"url"`
}

// UnlockState 保存站点检测页的自定义站点与固定到首页检测的站点列表。
type UnlockState struct {
	// CustomSites 保存用户添加的自定义站点列表。
	CustomSites []CustomSite `json:"customSites,omitempty"`
	// PinnedIDs 保存固定到首页「站点连通性」的站点 ID（按固定顺序）。
	PinnedIDs []string `json:"pinnedIds,omitempty"`
	// Unknown 保存来自未来版本或外部修改的 unlock 段内字段。
	Unknown map[string]json.RawMessage `json:"-"`
}

// DefaultPinnedUnlockIDs 是首次启动时默认固定到首页站点检测的内置站点 ID。
var DefaultPinnedUnlockIDs = []string{"youtube", "netflix"}

// DefaultUnlock 返回默认的站点检测持久化状态。
func DefaultUnlock() UnlockState {
	return UnlockState{
		PinnedIDs: append([]string(nil), DefaultPinnedUnlockIDs...),
	}
}

// UnmarshalJSON 解析已知字段并保留 unlock 段内的未知字段。
func (u *UnlockState) UnmarshalJSON(data []byte) error {
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	if raw == nil {
		return nil
	}
	if value, ok := raw["customSites"]; ok {
		if err := json.Unmarshal(value, &u.CustomSites); err != nil {
			return err
		}
		delete(raw, "customSites")
	}
	if value, ok := raw["pinnedIds"]; ok {
		if err := json.Unmarshal(value, &u.PinnedIDs); err != nil {
			return err
		}
		delete(raw, "pinnedIds")
	}
	if len(raw) > 0 {
		u.Unknown = make(map[string]json.RawMessage, len(raw))
		for key, value := range raw {
			u.Unknown[key] = append([]byte(nil), value...)
		}
	}
	return nil
}

// MarshalJSON 写回已知字段并保留段内未知字段。
func (u UnlockState) MarshalJSON() ([]byte, error) {
	out := make(map[string]json.RawMessage, len(u.Unknown)+2)
	for key, value := range u.Unknown {
		out[key] = value
	}
	if len(u.CustomSites) > 0 {
		encoded, err := json.Marshal(u.CustomSites)
		if err != nil {
			return nil, err
		}
		out["customSites"] = encoded
	}
	if len(u.PinnedIDs) > 0 {
		encoded, err := json.Marshal(u.PinnedIDs)
		if err != nil {
			return nil, err
		}
		out["pinnedIds"] = encoded
	}
	return json.Marshal(out)
}

// Normalize 清洗自定义站点和固定列表（去空、去重），并深拷贝未知字段。
func (u UnlockState) Normalize() UnlockState {
	seenSite := make(map[string]bool, len(u.CustomSites))
	var sites []CustomSite
	for _, s := range u.CustomSites {
		id := strings.TrimSpace(s.ID)
		name := strings.TrimSpace(s.Name)
		rawURL := strings.TrimSpace(s.URL)
		if id == "" || name == "" || rawURL == "" || seenSite[id] {
			continue
		}
		seenSite[id] = true
		sites = append(sites, CustomSite{ID: id, Name: name, URL: rawURL})
	}

	seenPin := make(map[string]bool, len(u.PinnedIDs))
	var pins []string
	for _, id := range u.PinnedIDs {
		id = strings.TrimSpace(id)
		if id == "" || seenPin[id] {
			continue
		}
		seenPin[id] = true
		pins = append(pins, id)
	}

	return UnlockState{
		CustomSites: sites,
		PinnedIDs:   pins,
		Unknown:     cloneRawMap(u.Unknown),
	}
}
