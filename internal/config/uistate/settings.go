package uistate

import "encoding/json"

// DefaultSettingsGroup 是默认的设置分组标识。
const DefaultSettingsGroup = "system"

// SettingsState 保存启动页记忆（上次页面）与上次打开的设置分组。
type SettingsState struct {
	// LastPage 是上次访问的主路由（供启动页「记住上次」恢复，ST-25）。
	LastPage string `json:"lastPage,omitempty"`
	// Group 是上次打开的设置分组 ID，默认 system。
	Group string `json:"group,omitempty"`
	// Unknown 保存 settings 段内的未知扩展键。
	Unknown map[string]json.RawMessage `json:"-"`
}

// DefaultSettings 返回默认的设置界面状态。
func DefaultSettings() SettingsState {
	return SettingsState{Group: DefaultSettingsGroup}
}

// Normalize 清洗分组 ID 并深拷贝未知键。
func (s SettingsState) Normalize() SettingsState {
	out := SettingsState{
		LastPage: s.LastPage,
		Group:    s.Group,
		Unknown:  cloneRawMap(s.Unknown),
	}
	if out.Group == "" {
		out.Group = DefaultSettingsGroup
	}
	return out
}

// UnmarshalJSON 解析已知字段并保留段内未知字段。
func (s *SettingsState) UnmarshalJSON(data []byte) error {
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	if raw == nil {
		return nil
	}
	for key, dst := range map[string]*string{
		"lastPage": &s.LastPage,
		"group":    &s.Group,
	} {
		value, ok := raw[key]
		if !ok {
			continue
		}
		if err := json.Unmarshal(value, dst); err != nil {
			return err
		}
		delete(raw, key)
	}
	if len(raw) > 0 {
		s.Unknown = make(map[string]json.RawMessage, len(raw))
		for k, v := range raw {
			s.Unknown[k] = append([]byte(nil), v...)
		}
	}
	return nil
}

// MarshalJSON 写回已知字段并附加保留下来的未知字段。
func (s SettingsState) MarshalJSON() ([]byte, error) {
	out := make(map[string]json.RawMessage, len(s.Unknown)+2)
	for k, v := range s.Unknown {
		out[k] = v
	}
	for k, v := range map[string]string{
		"lastPage": s.LastPage,
		"group":    s.Group,
	} {
		if v == "" {
			continue
		}
		enc, err := json.Marshal(v)
		if err != nil {
			return nil, err
		}
		out[k] = enc
	}
	return json.Marshal(out)
}
