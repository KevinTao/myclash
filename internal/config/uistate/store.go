package uistate

import (
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"

	"github.com/myclash/myclash/internal/config/store"
)

const fileName = "ui_state.json"

// Path 返回数据目录下 ui_state.json 的完整路径。
func Path(dir string) string {
	return filepath.Join(dir, fileName)
}

// Load 读取并归一化界面持久状态。
//
// 文件不存在时返回默认配置且不报错；读取或 JSON 解析失败时记录警告日志、
// 保留磁盘原文件不动，并返回默认状态及错误供调用方感知。
func Load(path string) (State, error) {
	data, err := os.ReadFile(path) //nolint:gosec // 路径由应用数据目录决定
	if errors.Is(err, os.ErrNotExist) {
		return Default(), nil
	}
	if err != nil {
		slog.Warn("读取界面状态失败，回退默认配置", "path", path, "err", err)
		return Default(), fmt.Errorf("读取 %s: %w", filepath.Base(path), err)
	}
	return decodeState(path, data)
}

// decodeState 解析 ui_state.json 原始字节并抽取已知结构与未知扩展键。
func decodeState(path string, data []byte) (State, error) {
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil || raw == nil {
		if err == nil {
			err = errors.New("顶层不是 JSON 对象")
		}
		slog.Warn("解析界面状态失败，回退默认配置", "path", path, "err", err)
		return Default(), fmt.Errorf("解析 %s: %w", filepath.Base(path), err)
	}

	var conn ConnectionsState
	if connRaw, ok := raw["connections"]; ok {
		if err := json.Unmarshal(connRaw, &conn); err != nil {
			slog.Warn("解析连接列偏好失败，回退默认配置", "path", path, "err", err)
			return Default(), fmt.Errorf("解析 %s connections: %w", filepath.Base(path), err)
		}
	}

	var proxies ProxiesState
	if proxiesRaw, ok := raw["proxies"]; ok {
		if err := json.Unmarshal(proxiesRaw, &proxies); err != nil {
			slog.Warn("解析代理页偏好失败，回退默认配置", "path", path, "err", err)
			return Default(), fmt.Errorf("解析 %s proxies: %w", filepath.Base(path), err)
		}
	}

	system, err := decodeSystem(path, raw["system"])
	if err != nil {
		return Default(), err
	}

	settings, err := decodeSettings(path, raw["settings"])
	if err != nil {
		return Default(), err
	}

	unlockSt, err := decodeUnlock(path, raw["unlock"])
	if err != nil {
		return Default(), err
	}

	unknown := splitUnknown(raw)

	st := State{
		Connections: conn,
		Proxies:     proxies,
		System:      system,
		Settings:    settings,
		Unlock:      unlockSt,
		Unknown:     unknown,
	}
	return st.Normalize(), nil
}

// splitUnknown 收集除已知段以外的顶层字段。
func splitUnknown(raw map[string]json.RawMessage) map[string]json.RawMessage {
	unknown := make(map[string]json.RawMessage, len(raw))
	for k, v := range raw {
		if k != "connections" && k != "proxies" && k != "system" && k != "settings" && k != "unlock" {
			unknown[k] = append([]byte(nil), v...)
		}
	}
	return unknown
}

// decodeUnlock 解析 unlock 段；缺省时返回默认站点检测状态。
func decodeUnlock(path string, raw json.RawMessage) (UnlockState, error) {
	if len(raw) == 0 {
		return DefaultUnlock(), nil
	}
	var st UnlockState
	if err := json.Unmarshal(raw, &st); err != nil {
		slog.Warn("解析站点检测段失败，回退默认配置", "path", path, "err", err)
		return DefaultUnlock(), fmt.Errorf("解析 %s unlock: %w", filepath.Base(path), err)
	}
	return st, nil
}

// decodeSettings 解析 settings 段；缺省时返回默认设置状态。
func decodeSettings(path string, raw json.RawMessage) (SettingsState, error) {
	if len(raw) == 0 {
		return DefaultSettings(), nil
	}
	var settings SettingsState
	if err := json.Unmarshal(raw, &settings); err != nil {
		slog.Warn("解析设置段失败，回退默认配置", "path", path, "err", err)
		return DefaultSettings(), fmt.Errorf("解析 %s settings: %w", filepath.Base(path), err)
	}
	return settings, nil
}

// decodeSystem 解析 system 段；缺省时返回默认系统状态。
func decodeSystem(path string, raw json.RawMessage) (SystemState, error) {
	if len(raw) == 0 {
		return DefaultSystem(), nil
	}
	var system SystemState
	if err := json.Unmarshal(raw, &system); err != nil {
		slog.Warn("解析系统段失败，回退默认配置", "path", path, "err", err)
		return DefaultSystem(), fmt.Errorf("解析 %s system: %w", filepath.Base(path), err)
	}
	return system, nil
}

// Save 归一化并原子写入 ui_state.json（0600 权限 + .bak 备份），保留所有未知键。
func Save(path string, s State) error {
	norm := s.Normalize()
	out := make(map[string]json.RawMessage, len(norm.Unknown)+3)
	for k, v := range norm.Unknown {
		out[k] = append([]byte(nil), v...)
	}

	connBytes, err := json.Marshal(norm.Connections)
	if err != nil {
		return fmt.Errorf("编码 %s connections: %w", filepath.Base(path), err)
	}
	out["connections"] = connBytes

	proxyBytes, err := json.Marshal(norm.Proxies)
	if err != nil {
		return fmt.Errorf("编码 %s proxies: %w", filepath.Base(path), err)
	}
	out["proxies"] = proxyBytes

	sysBytes, err := json.Marshal(norm.System)
	if err != nil {
		return fmt.Errorf("编码 %s system: %w", filepath.Base(path), err)
	}
	out["system"] = sysBytes

	settingsBytes, err := json.Marshal(norm.Settings)
	if err != nil {
		return fmt.Errorf("编码 %s settings: %w", filepath.Base(path), err)
	}
	out["settings"] = settingsBytes

	unlockBytes, err := json.Marshal(norm.Unlock)
	if err != nil {
		return fmt.Errorf("编码 %s unlock: %w", filepath.Base(path), err)
	}
	out["unlock"] = unlockBytes

	data, err := json.MarshalIndent(out, "", "  ")
	if err != nil {
		return fmt.Errorf("编码 %s: %w", filepath.Base(path), err)
	}
	data = append(data, '\n')
	return store.WriteFileAtomic(path, data, 0o600)
}
